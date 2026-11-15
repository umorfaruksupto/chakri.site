package descstructure

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

type fakeProvider struct {
	mu    sync.Mutex
	calls int
	fn    func(in Input) (Structured, error)
}

func (p *fakeProvider) Structure(_ context.Context, in Input) (Structured, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return p.fn(in)
}

type fakeStore struct {
	mu        sync.Mutex
	queue     []Claimed
	completed map[int64]json.RawMessage
	refunded  []int64
	stale     map[int64]bool
}

func (s *fakeStore) Claim(_ context.Context, batch, _ int) ([]Claimed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := min(batch, len(s.queue))
	out := s.queue[:n]
	s.queue = s.queue[n:]
	return out, nil
}

func (s *fakeStore) Complete(_ context.Context, c Claimed, p json.RawMessage) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stale[c.JobID] {
		return false, nil
	}
	if s.completed == nil {
		s.completed = map[int64]json.RawMessage{}
	}
	s.completed[c.JobID] = p
	return true, nil
}

func (s *fakeStore) Refund(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refunded = append(s.refunded, id)
	return nil
}

func posting(id int64) Claimed {
	return Claimed{JobID: id, Title: "Backend Engineer", Company: "Acme", Description: enSource}
}

func TestRunnerWritesValidAndRejectsInvented(t *testing.T) {
	st := &fakeStore{queue: []Claimed{posting(1), posting(2)}}
	p := &fakeProvider{fn: func(in Input) (Structured, error) {
		s := goodStructured()
		if len(st.completed) == 0 && p0(in) { // first call good, later ones invent
			return s, nil
		}
		s.Sections[2].Bullets[0] = "9+ years of Go experience"
		return s, nil
	}}
	stats, err := Runner{Provider: p, Store: st}.Run(context.Background(), RunOptions{Concurrency: 1, MaxPerRun: 10})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Structured != 1 || stats.Rejected != 1 {
		t.Fatalf("stats = %+v, want 1 structured, 1 rejected", stats)
	}
	if len(st.refunded) != 0 {
		t.Fatalf("a posting-at-fault failure was refunded: %v", st.refunded)
	}
}

func p0(Input) bool { return true }

func TestRunnerRefundsUpstreamFailureAndTripsBreaker(t *testing.T) {
	q := make([]Claimed, 20)
	for i := range q {
		q[i] = posting(int64(i + 1))
	}
	st := &fakeStore{queue: q}
	p := &fakeProvider{fn: func(Input) (Structured, error) { return Structured{}, errors.New("502 bad gateway") }}
	stats, err := Runner{Provider: p, Store: st}.Run(context.Background(),
		RunOptions{Concurrency: 1, MaxPerRun: 20, MaxConsecutiveUpstream: 3})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Upstream != 3 || len(st.refunded) != 3 {
		t.Fatalf("stats=%+v refunded=%v, want the breaker to stop after 3", stats, st.refunded)
	}
	if p.calls != 6 { // each posting is tried twice in-process before it counts
		t.Fatalf("calls = %d, want 6", p.calls)
	}
}

func TestRunnerHonoursMaxPerRun(t *testing.T) {
	q := make([]Claimed, 10)
	for i := range q {
		q[i] = posting(int64(i + 1))
	}
	st := &fakeStore{queue: q}
	p := &fakeProvider{fn: func(Input) (Structured, error) { return goodStructured(), nil }}
	stats, err := Runner{Provider: p, Store: st}.Run(context.Background(), RunOptions{Concurrency: 2, MaxPerRun: 4})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Structured != 4 {
		t.Fatalf("structured = %d, want exactly the 4-posting budget", stats.Structured)
	}
}

func TestRunnerDiscardsResultForPostingThatChanged(t *testing.T) {
	st := &fakeStore{queue: []Claimed{posting(1)}, stale: map[int64]bool{1: true}}
	p := &fakeProvider{fn: func(Input) (Structured, error) { return goodStructured(), nil }}
	stats, _ := Runner{Provider: p, Store: st}.Run(context.Background(), RunOptions{Concurrency: 1, MaxPerRun: 5})
	if stats.Stale != 1 || stats.Structured != 0 {
		t.Fatalf("stats = %+v", stats)
	}
}
