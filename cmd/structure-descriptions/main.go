// Command structure-descriptions restructures scraped job descriptions into headed sections
// (summary, responsibilities, requirements, benefits, how to apply) with an LLM, so the job
// page can show something a person can read. It is a run-once-and-exit worker: each run claims
// at most STRUCTURE_MAX_PER_RUN open postings whose structured copy is missing or older than
// descstructure.Version, freshest first, and exits. The queue is the stamp on jobs itself, so
// the backlog of the whole existing catalogue drains over successive runs with no separate
// backfill step, and bumping descstructure.Version re-queues everything.
//
// The model only restructures; descstructure.Validate rejects output that carries a fact the
// posting does not, and a posting that fails stays on its raw body.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/strelov1/freehire/internal/ai/descstructure"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/worker"
)

// maxRawChars is the longest raw body a claim takes. The plain text the model reads is shorter
// than the markup it came from, and descstructure refuses what still will not fit.
const maxRawChars = 120_000

// knobs are the run's tuning values. Every one is read through worker.EnvInt64, which fails the
// run on a set-but-invalid value: a mistyped spend bound that quietly fell back to its default
// would look like a normal run.
type knobs struct {
	maxPerRun, concurrency, maxAttempts, leaseSeconds, upstreamBreaker int64
}

func readKnobs() (knobs, error) {
	var k knobs
	var err error
	for _, f := range []struct {
		dst      *int64
		name     string
		fallback int64
	}{
		// 200 postings a run: the spend ceiling. Run it on a timer to drain a backlog at a
		// rate the bill can follow, or raise it for a deliberate catch-up.
		{&k.maxPerRun, "STRUCTURE_MAX_PER_RUN", 200},
		{&k.concurrency, "STRUCTURE_CONCURRENCY", 4},
		{&k.maxAttempts, "STRUCTURE_MAX_ATTEMPTS", 3},
		// Longer than one model call can take, so an overlapping run never re-claims a posting
		// that is still in flight.
		{&k.leaseSeconds, "STRUCTURE_LEASE_SECONDS", 900},
		{&k.upstreamBreaker, "STRUCTURE_UPSTREAM_BREAKER", 8},
	} {
		if *f.dst, err = worker.EnvInt64(f.name, f.fallback); err != nil {
			return knobs{}, err
		}
	}
	return k, nil
}

func main() { worker.Main(run) }

func run() int {
	k, err := readKnobs()
	if err != nil {
		log.Printf("config: %v", err)
		return 1
	}
	// LLM config is checked before the pool opens, so a misconfigured worker fails at once.
	// STRUCTURE_MODEL points this worker at a different model than enrichment uses (the
	// restructuring wants a stronger one); unset, it follows LLM_MODEL.
	cfg := config.LoadLLM()
	if m := os.Getenv("STRUCTURE_MODEL"); m != "" {
		cfg.Model = m
	}
	if err := cfg.Require(); err != nil {
		log.Printf("config: %v", err)
		return 1
	}
	client, flush, err := llm.NewClient(cfg.Settings(cfg.Model), "structure-descriptions")
	if err != nil {
		log.Printf("llm: %v", err)
		return 1
	}
	defer flush()

	ctx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()

	store := newDBStore(db.New(pool), descstructure.Version, int32(k.maxAttempts), maxRawChars)
	runner := descstructure.Runner{Provider: descstructure.NewLangChainProvider(client), Store: store}

	stats, err := runner.Run(ctx, descstructure.RunOptions{
		Concurrency:            int(k.concurrency),
		LeaseSeconds:           int(k.leaseSeconds),
		MaxPerRun:              int(k.maxPerRun),
		MaxConsecutiveUpstream: int(k.upstreamBreaker),
	})
	worker.ReportWork(int64(stats.Structured+stats.Rejected+stats.Upstream), int64(stats.Structured))

	if backlog, berr := store.backlog(context.WithoutCancel(ctx)); berr == nil {
		log.Printf("structure-descriptions: backlog=%d remaining for version %d", backlog, descstructure.Version)
	}
	// A stop is not a failure: a deploy's SIGTERM ends a run, and whatever it left claimed
	// becomes claimable again when its lease lapses.
	if ctx.Err() != nil && (err == nil || errors.Is(err, context.Canceled)) {
		log.Printf("structure-descriptions: stopped: %+v: %v", stats, ctx.Err())
		return 0
	}
	if err != nil {
		log.Printf("structure-descriptions: %v", err)
		return 1
	}
	log.Printf("structure-descriptions: done structured=%d rejected=%d upstream=%d stale=%d (budget %d, %s)",
		stats.Structured, stats.Rejected, stats.Upstream, stats.Stale, k.maxPerRun, time.Now().UTC().Format(time.RFC3339))
	// A rejected posting is the model or the text, not the run; only transport trouble fails it.
	return worker.ExitCode(stats.Upstream, 0)
}
