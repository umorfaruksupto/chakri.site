package descstructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/strelov1/freehire/internal/platform/outbox"
)

// Claimed is one posting leased to this run. It carries everything the model needs, so a run
// does one read per wave, not one per posting.
type Claimed struct {
	JobID       int64
	Title       string
	Company     string
	Description string
}

// Store is the persistence the runner needs, in domain terms so tests use a fake.
type Store interface {
	// Claim leases up to batch postings whose stamp is below version and whose attempts under
	// this version are below maxAttempts, freshest first, counting one attempt on each.
	Claim(ctx context.Context, batch, leaseSeconds int) ([]Claimed, error)
	// Complete stores the payload and stamps the posting with the version — only when its
	// description is still the one the model read, reporting whether it applied.
	Complete(ctx context.Context, c Claimed, payload json.RawMessage) (applied bool, err error)
	// Refund gives back the attempt a claim counted, for a failure that was not the
	// posting's.
	Refund(ctx context.Context, jobID int64) error
}

// RunOptions are the per-run knobs. MaxPerRun is the spend bound.
type RunOptions struct {
	Concurrency  int
	LeaseSeconds int
	// MaxPerRun bounds how many postings one run claims, and so how many model calls it makes.
	MaxPerRun int
	// MaxConsecutiveUpstream stops the run after that many gateway-side failures in a row: a
	// dead gateway would otherwise burn the whole MaxPerRun budget on instant failures.
	MaxConsecutiveUpstream int
}

// Stats reports what a run did.
type Stats struct {
	Structured int // written
	Rejected   int // the model's output failed validation, or the posting is unusable
	Upstream   int // gateway or transport failures, attempt refunded
	Stale      int // posting changed while the model worked; result discarded
}

// Runner drives one run.
type Runner struct {
	Provider Provider
	Store    Store
}

// Run drains up to MaxPerRun postings. A failure on one posting is recorded and never aborts
// the run.
func (r Runner) Run(ctx context.Context, opt RunOptions) (Stats, error) {
	var (
		structured, rejected, upstream, stale atomic.Int64
		consecutive                           atomic.Int64
	)
	claimer := claimFunc(func(ctx context.Context, batch, lease int) ([]Claimed, error) {
		if opt.MaxConsecutiveUpstream > 0 && consecutive.Load() >= int64(opt.MaxConsecutiveUpstream) {
			log.Printf("descstructure: %d consecutive upstream failures, stopping", consecutive.Load())
			return nil, nil
		}
		if ctx.Err() != nil {
			return nil, nil
		}
		return r.Store.Claim(ctx, batch, lease)
	})

	process := func(ctx context.Context, c Claimed) outbox.Outcome {
		start := time.Now()
		payload, err := r.structure(ctx, c)
		if err != nil {
			if PostingAtFault(err) {
				rejected.Add(1)
				consecutive.Store(0)
				log.Printf("descstructure: job=%d rejected in %s: %v", c.JobID, time.Since(start).Round(time.Millisecond), err)
				return outbox.Failed
			}
			upstream.Add(1)
			consecutive.Add(1)
			if rerr := r.Store.Refund(context.WithoutCancel(ctx), c.JobID); rerr != nil {
				log.Printf("descstructure: job=%d refund failed: %v", c.JobID, rerr)
			}
			log.Printf("descstructure: job=%d upstream failure in %s: %v", c.JobID, time.Since(start).Round(time.Millisecond), err)
			return outbox.Failed
		}
		consecutive.Store(0)
		applied, err := r.Store.Complete(ctx, c, payload)
		if err != nil {
			upstream.Add(1)
			log.Printf("descstructure: job=%d write-back failed: %v", c.JobID, err)
			return outbox.Failed
		}
		if !applied {
			stale.Add(1)
			return outbox.Discarded
		}
		structured.Add(1)
		log.Printf("descstructure: job=%d ok in %s", c.JobID, time.Since(start).Round(time.Millisecond))
		return outbox.Succeeded
	}

	_, err := outbox.RunPool[Claimed](ctx, claimer, outbox.RunOptions{
		BatchSize:    opt.Concurrency,
		LeaseSeconds: opt.LeaseSeconds,
		Concurrency:  opt.Concurrency,
		MaxPerRun:    opt.MaxPerRun,
		OnWave: func(outbox.Stats) {
			log.Printf("descstructure: progress structured=%d rejected=%d upstream=%d", structured.Load(), rejected.Load(), upstream.Load())
		},
	}, process)
	st := Stats{
		Structured: int(structured.Load()), Rejected: int(rejected.Load()),
		Upstream: int(upstream.Load()), Stale: int(stale.Load()),
	}
	if err != nil {
		return st, fmt.Errorf("claim: %w", err)
	}
	return st, nil
}

type claimFunc func(ctx context.Context, batch, lease int) ([]Claimed, error)

func (f claimFunc) Claim(ctx context.Context, batch, lease int) ([]Claimed, error) {
	return f(ctx, batch, lease)
}

// structure calls the model and gates the answer. A transport failure retries once in-process;
// an unparseable or invalid answer does not (an identical call would reproduce it — the next
// run draws a fresh sample, within the attempt bound).
func (r Runner) structure(ctx context.Context, c Claimed) (json.RawMessage, error) {
	in := Input{Title: c.Title, Company: c.Company, Description: c.Description}
	source := PlainText(c.Description)
	var lastErr error
	for range 2 {
		s, err := r.Provider.Structure(ctx, in)
		if err != nil {
			lastErr = err
			if PostingAtFault(err) || ctx.Err() != nil {
				break
			}
			continue
		}
		s.Sanitize()
		if err := s.Validate(source); err != nil {
			return nil, fmt.Errorf("%w: %v", errInvalid, err)
		}
		payload, err := json.Marshal(s)
		if err != nil {
			return nil, fmt.Errorf("%w: marshal: %v", errInvalid, err)
		}
		return payload, nil
	}
	if lastErr == nil {
		lastErr = errors.New("descstructure: no result")
	}
	return nil, lastErr
}
