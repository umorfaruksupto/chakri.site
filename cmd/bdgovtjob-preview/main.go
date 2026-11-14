// Command bdgovtjob-preview runs the bdgovtjob adapter once against the live site and prints
// what it would ingest as JSON. Read-only and database-free: it is how an operator looks at
// the data before a board is added. Hand-run; it is not a scheduled worker.
//
//	go run ./cmd/bdgovtjob-preview > bdgovtjob.json
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	src := sources.NewBDGovtJob(sources.NewClient())
	jobs, err := src.Fetch(ctx, sources.CompanyEntry{Provider: "bdgovtjob"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "bdgovtjob-preview:", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(jobs); err != nil {
		fmt.Fprintln(os.Stderr, "bdgovtjob-preview:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "bdgovtjob-preview: %d circulars\n", len(jobs))
}
