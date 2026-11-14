// Command crawl-health reports every Bangladesh board, including never-crawled
// and empty sites, and the database footprint. It never changes source state.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/worker"
)

func main() { worker.Main(run) }

func run() int {
	ctx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()
	q := db.New(pool)
	boards, err := q.BangladeshCrawlHealth(ctx)
	if err != nil {
		log.Printf("crawl health: %v", err)
		return 1
	}
	storage, err := q.BangladeshStorageBytes(ctx)
	if err != nil {
		log.Printf("storage: %v", err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Boards  []db.BangladeshCrawlHealthRow `json:"boards"`
		Storage db.BangladeshStorageBytesRow  `json:"storage"`
	}{boards, storage}); err != nil {
		log.Printf("report: %v", err)
		return 1
	}
	return 0
}
