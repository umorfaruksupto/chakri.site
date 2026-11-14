package crawladmin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ingest/ingestsched"
)

type fakeStore struct {
	sched    []ingestsched.ProviderReport
	health   []ProviderHealth
	counts   map[string]int
	failed   int
	errs     []BoardError
	shards   int
	queued   int
	retired  bool
	saved    []saveCall
	gotLimit int
	gotOff   int
}

type saveCall struct {
	provider string
	enabled  bool
	reason   string
}

func (f *fakeStore) Schedule(context.Context) ([]ingestsched.ProviderReport, error) {
	return f.sched, nil
}
func (f *fakeStore) HealthByProvider(context.Context, int) ([]ProviderHealth, error) {
	return f.health, nil
}
func (f *fakeStore) BoardCounts(context.Context) (map[string]int, error) { return f.counts, nil }
func (f *fakeStore) FailuresSince(context.Context, time.Time) (int, error) {
	return f.failed, nil
}
func (f *fakeStore) RecentErrors(_ context.Context, limit, offset int) ([]BoardError, error) {
	f.gotLimit, f.gotOff = limit, offset
	return f.errs, nil
}
func (f *fakeStore) Boards(_ context.Context, _, _ string, limit, offset int) ([]Board, error) {
	f.gotLimit, f.gotOff = limit, offset
	return nil, nil
}
func (f *fakeStore) SaveEnabled(_ context.Context, p string, e bool, r string) error {
	f.saved = append(f.saved, saveCall{p, e, r})
	return nil
}
func (f *fakeStore) MakeDue(context.Context, string) (int, int, error) {
	return f.shards, f.queued, nil
}
func (f *fakeStore) RetireBoard(context.Context, int64) (bool, error) { return f.retired, nil }

func report(name string, enabled bool) ingestsched.ProviderReport {
	s := ingestsched.Effective(name, nil)
	s.Enabled = enabled
	return ingestsched.ProviderReport{Settings: s}
}

func TestRollup(t *testing.T) {
	cases := []struct {
		name string
		h    ProviderHealth
		want Health
	}{
		{"never crawled is unknown, not healthy", ProviderHealth{ActiveBoards: 3}, HealthUnknown},
		{"all clean", ProviderHealth{ReportedBoards: 4}, HealthHealthy},
		{"one broken board among many is degraded", ProviderHealth{ReportedBoards: 4, FailingBoards: 1}, HealthDegraded},
		{"a retrying board is degraded", ProviderHealth{ReportedBoards: 2, DegradedBoards: 1}, HealthDegraded},
		{"every board failing is failing", ProviderHealth{ReportedBoards: 3, FailingBoards: 3}, HealthFailing},
		{"failing plus retrying is degraded", ProviderHealth{ReportedBoards: 2, FailingBoards: 1, DegradedBoards: 1}, HealthDegraded},
	}
	for _, c := range cases {
		if got := Rollup(c.h); got != c.want {
			t.Errorf("%s: Rollup = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestProvidersJoinSortAndKeepHealthOnlyProviders(t *testing.T) {
	st := &fakeStore{
		sched: []ingestsched.ProviderReport{report("zeta", true), report("alpha", true), report("mid", true)},
		health: []ProviderHealth{
			{Provider: "zeta", ReportedBoards: 1},
			{Provider: "alpha", ReportedBoards: 1, FailingBoards: 1},
			{Provider: "mid", ReportedBoards: 2, FailingBoards: 1},
			{Provider: "orphan", ReportedBoards: 1},
		},
	}
	got, err := New(st, nil).Providers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, p := range got {
		order = append(order, p.Provider)
	}
	// failing, degraded, then healthy by name; the health-only provider is kept.
	want := []string{"alpha", "mid", "orphan", "zeta"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestOverviewCountsHealthAndDisabled(t *testing.T) {
	st := &fakeStore{
		sched:  []ingestsched.ProviderReport{report("a", true), report("b", false)},
		health: []ProviderHealth{{Provider: "a", ReportedBoards: 1}, {Provider: "b", ReportedBoards: 1, FailingBoards: 1}},
		counts: map[string]int{"active": 7, "retired": 2},
		failed: 3,
	}
	o, err := New(st, func(context.Context) (int64, bool) { return 1234, true }).Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if o.OpenJobs != 1234 || !o.OpenJobsExact {
		t.Errorf("open jobs = %d exact=%v", o.OpenJobs, o.OpenJobsExact)
	}
	if o.ActiveProviders != 1 || o.DisabledProviders != 1 {
		t.Errorf("active/disabled = %d/%d, want 1/1", o.ActiveProviders, o.DisabledProviders)
	}
	if o.Providers[HealthHealthy] != 1 || o.Providers[HealthFailing] != 1 {
		t.Errorf("health counts = %v", o.Providers)
	}
	if o.BoardsFailedLast24h != 3 || o.BoardsByStatus["active"] != 7 {
		t.Errorf("overview = %+v", o)
	}
}

func TestSetEnabledRules(t *testing.T) {
	st := &fakeStore{}
	svc := New(st, nil)
	ctx := context.Background()

	if err := svc.SetEnabled(ctx, "greenhouse", false, "   "); !errors.Is(err, ErrInvalid) {
		t.Errorf("disable without reason: err = %v, want ErrInvalid", err)
	}
	if err := svc.SetEnabled(ctx, "Bad Name;DROP", true, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad provider: err = %v, want ErrInvalid", err)
	}
	if err := svc.SetEnabled(ctx, "greenhouse", false, strings.Repeat("x", 501)); !errors.Is(err, ErrInvalid) {
		t.Errorf("long reason: err = %v, want ErrInvalid", err)
	}
	if len(st.saved) != 0 {
		t.Fatalf("rejected requests reached the store: %v", st.saved)
	}
	if err := svc.SetEnabled(ctx, "greenhouse", false, "  robots changed  "); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetEnabled(ctx, "greenhouse", true, ""); err != nil {
		t.Fatal(err)
	}
	if len(st.saved) != 2 || st.saved[0].reason != "robots changed" || st.saved[1].enabled != true {
		t.Errorf("saved = %+v", st.saved)
	}
}

func TestTriggerCrawlOutcomes(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name           string
		shards, queued int
		want           error
		wantQueued     int
	}{
		{"queued", 3, 2, nil, 2},
		{"not scheduled", 0, 0, ErrNotScheduled, 0},
		{"all shards already running", 2, 0, ErrRunning, 0},
	}
	for _, c := range cases {
		n, err := New(&fakeStore{shards: c.shards, queued: c.queued}, nil).TriggerCrawl(ctx, "lever")
		if !errors.Is(err, c.want) || n != c.wantQueued {
			t.Errorf("%s: got (%d, %v), want (%d, %v)", c.name, n, err, c.wantQueued, c.want)
		}
	}
	if _, err := New(&fakeStore{}, nil).TriggerCrawl(ctx, "../etc"); !errors.Is(err, ErrInvalid) {
		t.Errorf("invalid provider: err = %v", err)
	}
}

func TestRetireBoard(t *testing.T) {
	ctx := context.Background()
	if err := New(&fakeStore{retired: true}, nil).RetireBoard(ctx, 5); err != nil {
		t.Errorf("retire existing: %v", err)
	}
	if err := New(&fakeStore{}, nil).RetireBoard(ctx, 5); !errors.Is(err, ErrNotFound) {
		t.Errorf("retire missing: err = %v, want ErrNotFound", err)
	}
	if err := New(&fakeStore{}, nil).RetireBoard(ctx, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("retire id 0: err = %v, want ErrInvalid", err)
	}
}

func TestPaginationIsBounded(t *testing.T) {
	st := &fakeStore{}
	svc := New(st, nil)
	_, _ = svc.RecentErrors(context.Background(), 1_000_000, -5)
	if st.gotLimit != MaxLimit || st.gotOff != 0 {
		t.Errorf("limit/offset = %d/%d, want %d/0", st.gotLimit, st.gotOff, MaxLimit)
	}
	_, _ = svc.RecentErrors(context.Background(), 0, 10)
	if st.gotLimit != DefaultLimit || st.gotOff != 10 {
		t.Errorf("limit/offset = %d/%d, want %d/10", st.gotLimit, st.gotOff, DefaultLimit)
	}
}

func TestBoardsRejectsUnknownFilters(t *testing.T) {
	svc := New(&fakeStore{}, nil)
	if _, err := svc.Boards(context.Background(), "", "bogus", 10, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad status: err = %v", err)
	}
	if _, err := svc.Boards(context.Background(), "A B", "", 10, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad provider: err = %v", err)
	}
}

func TestRecentErrorsTruncatesOnRuneBoundary(t *testing.T) {
	long := strings.Repeat("é", 800) // 2 bytes each: a byte cut would split a rune
	st := &fakeStore{errs: []BoardError{{Provider: "p", LastError: long}}}
	got, err := New(st, nil).RecentErrors(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	msg := got[0].LastError
	if !strings.HasSuffix(msg, "…") || len([]rune(msg)) != maxErrorLen+1 {
		t.Errorf("truncated to %d runes, want %d", len([]rune(msg)), maxErrorLen+1)
	}
	for _, r := range msg {
		if r == '�' {
			t.Fatal("truncation split a multi-byte character")
		}
	}
}
