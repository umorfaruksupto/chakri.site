// Command discover-bd-boards finds employer websites in Bangladesh's official
// university registers and recent circulars, then loads new ones into the board
// catalog. It needs no search API or AI provider.
//
// It reports by default and writes only under --apply. Rows go in as `pending`, so a lead that
// never yields a posting stays visibly unproven in board_health. Re-running is safe: a board
// already in the catalog is counted and skipped.
//
//	go run ./cmd/discover-bd-boards              # prints seed-list rows, needs no database
//	go run ./cmd/discover-bd-boards --apply      # needs DATABASE_URL
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/ingest/boardcatalog"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/worker"
)

func main() { worker.Main(run) }

func run() int {
	apply := flag.Bool("apply", false, "actually write; without it the run only reports")
	pages := flag.Int("pages", 20, "pages of 50 circulars to read")
	source := flag.String("source", "all", "discovery source: all, circulars, or universities")
	format := flag.String("format", "text", "report format: text or json")
	flag.Parse()
	if *pages < 1 || *pages > 40 || (*source != "all" && *source != "circulars" && *source != "universities") || (*format != "text" && *format != "json") {
		log.Print("discover-bd-boards: pages must be 1..40, source must be all/circulars/universities, format must be text/json")
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	leads, err := discover(ctx, sources.NewBDDiscoveryClient(), *source, *pages)
	discoveryFailed := err != nil
	if err != nil {
		log.Printf("discover-bd-boards: %v", err)
	}
	if *format == "json" {
		if err := json.NewEncoder(os.Stdout).Encode(leads); err != nil {
			log.Printf("discover-bd-boards: report: %v", err)
			return 1
		}
	} else {
		for _, l := range leads {
			fmt.Printf("%s | %s | %s\n", category(l.Provider), oneLine(l.Company), l.Board)
		}
	}
	log.Printf("discover-bd-boards: %d leads", len(leads))
	if !*apply {
		log.Print("discover-bd-boards: dry run, nothing written. Re-run with --apply to load them as pending boards.")
		if discoveryFailed {
			return 1
		}
		return 0
	}

	bgCtx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()
	repo := boardcatalog.NewQueriesRepository(db.New(pool))
	known, err := repo.ListActiveForProvider(bgCtx, sources.CompanyCareerPageProvider)
	if err != nil {
		log.Printf("discover-bd-boards: read existing employer boards: %v", err)
		return 1
	}
	covered := append([]sources.BoardLead(nil), leads...)
	for _, board := range known {
		covered = append(covered, sources.BoardLead{Provider: board.Provider, Board: board.Board})
	}
	inserter := boardcatalog.NewInserter(repo, sources.Taxonomy())

	var added, existing, failed int
	for _, l := range leads {
		if sources.ExcludedBangladeshEmployer(l.Company, l.Board) {
			continue
		}
		if coveredHomepage(l, covered) {
			existing++
			continue
		}
		b, err := inserter.Insert(bgCtx, boardcatalog.InsertInput{Provider: l.Provider, Board: l.Board, Company: oneLine(l.Company)}, boardcatalog.StatusPending)
		switch {
		case errors.Is(err, boardcatalog.ErrDuplicateBoard):
			existing++
		case err != nil:
			log.Printf("discover-bd-boards: %s: %v", l.Board, err)
			failed++
		case b.Status == boardcatalog.StatusRejected:
			log.Printf("discover-bd-boards: %s rejected by the catalog", l.Board)
			failed++
		default:
			added++
		}
	}
	log.Printf("discover-bd-boards: added=%d already-present=%d failed=%d", added, existing, failed)
	if failed > 0 || discoveryFailed {
		return 1
	}
	return 0
}

// A directory homepage adds no coverage when we already crawl that institution's
// own careers path/subdomain. Keep distinct deep boards and unrelated employers
// on shared hosts; the normal catalog identity check still handles exact matches.
func coveredHomepage(lead sources.BoardLead, others []sources.BoardLead) bool {
	if lead.Provider != sources.CompanyCareerPageProvider {
		return false
	}
	u, err := url.Parse(lead.Board)
	if err != nil || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, other := range others {
		if other.Provider != lead.Provider || other.Board == lead.Board {
			continue
		}
		v, err := url.Parse(other.Board)
		if err != nil {
			continue
		}
		otherHost := strings.TrimPrefix(strings.ToLower(v.Hostname()), "www.")
		if otherHost == host || strings.HasSuffix(otherHost, "."+host) {
			return true
		}
	}
	return false
}

// Each source gets its own deadline: a broken feed cannot consume the time
// allotted to the other. Successful leads survive a partial failure, but the
// command exits nonzero so the scheduler reports incomplete discovery.
func discover(ctx context.Context, client sources.TextGetter, source string, pages int) ([]sources.BoardLead, error) {
	var all []sources.BoardLead
	var failures []error
	readers := []struct {
		name string
		read func(context.Context) ([]sources.BoardLead, error)
	}{
		{"circulars", func(ctx context.Context) ([]sources.BoardLead, error) {
			return sources.DiscoverBDBoards(ctx, client, pages)
		}},
		{"universities", func(ctx context.Context) ([]sources.BoardLead, error) {
			return sources.DiscoverBDUniversities(ctx, client)
		}},
	}
	for _, reader := range readers {
		if source != "all" && source != reader.name {
			continue
		}
		sourceCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		leads, err := reader.read(sourceCtx)
		cancel()
		log.Printf("discover-bd-boards: source=%s leads=%d", reader.name, len(leads))
		all = append(all, leads...)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", reader.name, err))
		}
	}
	return sources.MergeBoardLeads(all), errors.Join(failures...)
}

func category(provider string) string {
	if provider == sources.TeletalkPortalProvider {
		return "govt-portal"
	}
	if provider == sources.BDGovPortalProvider {
		return "govt-site"
	}
	return "discovered"
}

// oneLine keeps a company name from breaking the seed-list format it is printed in.
func oneLine(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "|", "/"))
}
