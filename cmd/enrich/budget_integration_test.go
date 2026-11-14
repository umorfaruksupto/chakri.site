//go:build integration

package main

import (
	"context"
	"sync"
	"testing"

	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestDailyBudgetSharedAcrossWorkers(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO jobs (source, external_id, url, title, description, public_slug, countries)
		SELECT 'budget-test', n::text, 'https://example.test/jobs/' || n, 'Lecturer', 'Teach physics.', 'budget-' || n, ARRAY['bd']
		FROM generate_series(1, 10) n`)
	if err != nil {
		t.Fatal(err)
	}
	first, second := newDBStore(pool), newDBStore(pool)
	first.dailyJobLimit, second.dailyJobLimit = 3, 3
	if _, err := first.Enqueue(ctx, 3); err != nil {
		t.Fatal(err)
	}
	counts := make(chan int, 2)
	errors := make(chan error, 2)
	var wg sync.WaitGroup
	for _, store := range []*dbStore{first, second} {
		wg.Go(func() {
			rows, err := store.Claim(ctx, 10, 900)
			counts <- len(rows)
			errors <- err
		})
	}
	wg.Wait()
	if err := <-errors; err != nil {
		t.Fatal(err)
	}
	if err := <-errors; err != nil {
		t.Fatal(err)
	}
	if total := <-counts + <-counts; total != 3 {
		t.Fatalf("claimed %d jobs, want shared limit 3", total)
	}
	// Restarting a worker or expiring a claim cannot reset today's allowance.
	if _, err := pool.Exec(ctx, `UPDATE enrichment_outbox SET claimed_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	restarted := newDBStore(pool)
	restarted.dailyJobLimit = 3
	if rows, err := restarted.Claim(ctx, 10, 1); err != nil || len(rows) != 0 {
		t.Fatalf("restart bypassed budget: %d, %v", len(rows), err)
	}
}
