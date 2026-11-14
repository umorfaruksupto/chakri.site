// Command seed-career-pages loads the Bangladesh company list (bd-companies.txt) into the
// board catalog as boards of the company_career_page_crawler provider.
//
// It reports by default and writes only under --apply. Rows go in as `pending`, never
// `active`: source verification does not prove that a site publishes vacancies. The pipeline
// promotes a board the first time a crawl of it completes without a board-level error, so a
// wrong address or a JavaScript-only site stays visibly pending instead of looking proven.
// Re-running is safe; a row already in the catalog is counted and skipped.
//
// Usage:
//
//	go run ./cmd/seed-career-pages [--file=my.txt] [--category=bank] [--apply]
package main

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/strelov1/freehire/internal/ingest/boardcatalog"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/worker"
)

//go:embed bd-companies.txt
var defaultList string

type row struct {
	category, company, board string
}

func main() { worker.Main(run) }

func run() int {
	apply := flag.Bool("apply", false, "actually write; without it the run only reports")
	file := flag.String("file", "", "read this list instead of the embedded Bangladesh one")
	only := flag.String("category", "", "load only this category")
	flag.Parse()

	src := defaultList
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			log.Printf("seed-career-pages: %v", err)
			return 1
		}
		src = string(b)
	}
	rows, err := parseList(src)
	if err != nil {
		log.Printf("seed-career-pages: %v", err)
		return 1
	}
	if *only != "" {
		kept := rows[:0]
		for _, r := range rows {
			if r.category == *only {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	registry := sources.Taxonomy()
	counts := map[string]int{}
	for _, r := range rows {
		if err := boardcatalog.Validate(toInput(r), registry); err != nil {
			log.Printf("seed-career-pages: invalid row %q: %v", r.company, err)
			return 1
		}
		counts[r.category]++
	}
	log.Printf("seed-career-pages: %d companies %s", len(rows), summary(counts))
	if !*apply {
		log.Print("seed-career-pages: dry run, nothing written. Re-run with --apply to load them as pending boards.")
		return 0
	}

	ctx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()
	inserter := boardcatalog.NewInserter(boardcatalog.NewQueriesRepository(db.New(pool)), registry)

	var added, existing, failed int
	for _, r := range rows {
		if sources.ExcludedBangladeshEmployer(r.company, r.board) {
			continue
		}
		b, err := inserter.Insert(ctx, toInput(r), boardcatalog.StatusPending)
		switch {
		case errors.Is(err, boardcatalog.ErrDuplicateBoard):
			existing++
		case err != nil:
			log.Printf("seed-career-pages: %s: %v", r.company, err)
			failed++
		case b.Status == boardcatalog.StatusRejected:
			log.Printf("seed-career-pages: %s rejected by the catalog", r.company)
			failed++
		default:
			added++
		}
	}
	log.Printf("seed-career-pages: added=%d already-present=%d failed=%d", added, existing, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

func toInput(r row) boardcatalog.InsertInput {
	return boardcatalog.InsertInput{Provider: sources.SeedProvider(r.category), Board: r.board, Company: r.company}
}

func summary(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}
	return "(" + strings.Join(parts, " ") + ")"
}

// parseList reads `category | company | website` lines, ignoring blanks and # comments.
func parseList(src string) ([]row, error) {
	var rows []row
	sc := bufio.NewScanner(strings.NewReader(src))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) != 3 {
			return nil, fmt.Errorf("line %d: want category | company | website, got %q", n, line)
		}
		r := row{strings.TrimSpace(f[0]), strings.TrimSpace(f[1]), strings.TrimSpace(f[2])}
		if r.category == "" || r.company == "" || r.board == "" {
			return nil, fmt.Errorf("line %d: empty field in %q", n, line)
		}
		rows = append(rows, r)
	}
	return rows, sc.Err()
}
