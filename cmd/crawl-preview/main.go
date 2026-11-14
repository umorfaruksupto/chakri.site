// Command crawl-preview runs one adapter against the live source with no database and reports
// what it would ingest. Hand-run and read-only: it is how an operator measures a board, or a
// whole seed list, before loading it into the catalog.
//
//	go run ./cmd/crawl-preview --provider=brac > brac.json
//	go run ./cmd/crawl-preview --provider=teletalk_portal --board=bcsl > bcsl.json
//	go run ./cmd/crawl-preview --seed=cmd/seed-career-pages/bd-companies.txt > audit.tsv
//
// With --seed each row is crawled through the provider its category names, and the output is a
// TSV of company, board, postings and error, so a dead or JavaScript-only site is visible.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

func main() {
	provider := flag.String("provider", sources.CompanyCareerPageProvider, "provider key")
	board := flag.String("board", "", "board to crawl")
	company := flag.String("company", "", "company name to crawl under")
	seed := flag.String("seed", "", "audit every row of a seed list (category | company | board) instead")
	workers := flag.Int("workers", 8, "boards crawled at once under --seed")
	perBoard := flag.Duration("per-board", 3*time.Minute, "time allowed per board under --seed")
	flag.Parse()

	registry := sources.All(sources.NewClient())
	// Use the same transports as ingest, including the optional JavaScript renderer.
	if err := sources.ApplyProxyEgress(registry); err != nil {
		fatal(err)
	}
	if err := sources.ApplyScraplingEgress(registry); err != nil {
		fatal(err)
	}
	if *seed != "" {
		if err := audit(registry, *seed, *workers, *perBoard); err != nil {
			fatal(err)
		}
		return
	}
	src, ok := registry[*provider]
	if !ok {
		fatal(fmt.Errorf("unknown provider %q", *provider))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	jobs, err := src.Fetch(ctx, sources.CompanyEntry{Provider: *provider, Board: *board, Company: *company})
	if err != nil {
		fatal(err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(jobs); err != nil {
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "crawl-preview: %d postings\n", len(jobs))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "crawl-preview:", err)
	os.Exit(1)
}

type seedRow struct{ category, company, board string }

func audit(registry map[string]sources.Source, path string, workers int, perBoard time.Duration) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var rows []seedRow
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.Split(line, "|")
		if len(p) != 3 {
			return fmt.Errorf("bad row %q", line)
		}
		rows = append(rows, seedRow{strings.TrimSpace(p[0]), strings.TrimSpace(p[1]), strings.TrimSpace(p[2])})
	}
	if err := sc.Err(); err != nil {
		return err
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		work = make(chan seedRow)
	)
	fmt.Println("category\tcompany\tboard\tpostings\tseconds\terror")
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range work {
				provider := sources.SeedProvider(r.category)
				start := time.Now()
				ctx, cancel := context.WithTimeout(context.Background(), perBoard)
				jobs, err := registry[provider].Fetch(ctx, sources.CompanyEntry{Provider: provider, Board: r.board, Company: r.company})
				if err == nil {
					err = ctx.Err()
				}
				cancel()
				msg := ""
				if err != nil {
					msg = strings.Join(strings.Fields(err.Error()), " ")
				}
				mu.Lock()
				fmt.Printf("%s\t%s\t%s\t%d\t%.0f\t%s\n", r.category, r.company, r.board, len(jobs), time.Since(start).Seconds(), msg)
				mu.Unlock()
			}
		}()
	}
	for _, r := range rows {
		work <- r
	}
	close(work)
	wg.Wait()
	return nil
}
