package traffic

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

const salt = "a-long-enough-test-salt-value"

func hasher() *Hasher {
	return FromEnv(func(string) string { return salt })
}

func TestFromEnvRefusesAMissingOrShortSalt(t *testing.T) {
	for _, v := range []string{"", "   ", "short"} {
		if FromEnv(func(string) string { return v }) != nil {
			t.Errorf("salt %q must leave tracking off", v)
		}
	}
	if hasher() == nil {
		t.Fatal("a long salt must enable tracking")
	}
}

func TestVisitorIsStableWithinADayAndUnrelatedAcrossDays(t *testing.T) {
	h := hasher()
	d1 := time.Date(2026, 11, 8, 3, 0, 0, 0, time.UTC)
	d1late := time.Date(2026, 11, 8, 23, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 11, 9, 3, 0, 0, 0, time.UTC)

	a := h.Visitor(d1, "203.0.113.5", "Mozilla/5.0")
	if len(a) != visitorBytes {
		t.Fatalf("len = %d", len(a))
	}
	if !bytes.Equal(a, h.Visitor(d1late, "203.0.113.5", "Mozilla/5.0")) {
		t.Error("the same visitor on the same UTC day must hash the same")
	}
	if bytes.Equal(a, h.Visitor(d2, "203.0.113.5", "Mozilla/5.0")) {
		t.Error("the identifier must rotate daily so a visitor cannot be followed across days")
	}
	if bytes.Equal(a, h.Visitor(d1, "203.0.113.6", "Mozilla/5.0")) {
		t.Error("a different address must be a different visitor")
	}
	if bytes.Equal(a, h.Visitor(d1, "203.0.113.5", "Other/1.0")) {
		t.Error("a different user agent must be a different visitor")
	}
	other := FromEnv(func(string) string { return "a-different-long-salt-value-xyz" })
	if bytes.Equal(a, other.Visitor(d1, "203.0.113.5", "Mozilla/5.0")) {
		t.Error("the key must matter")
	}
}

type recorded struct {
	kind  Kind
	jobID int64
}

type fakeStore struct {
	jobs    map[string]int64
	records []recorded
	daily   map[string]DayStat
	top     []TopJob
}

func (f *fakeStore) Record(_ context.Context, _ time.Time, k Kind, jobID int64, _ []byte) error {
	f.records = append(f.records, recorded{k, jobID})
	return nil
}
func (f *fakeStore) JobID(_ context.Context, slug string) (int64, bool, error) {
	id, ok := f.jobs[slug]
	return id, ok, nil
}
func (f *fakeStore) Daily(context.Context, time.Time, time.Time) (map[string]DayStat, error) {
	return f.daily, nil
}
func (f *fakeStore) TopApplied(context.Context, time.Time, time.Time, int) ([]TopJob, error) {
	return f.top, nil
}

const browser = "Mozilla/5.0 (X11; Linux x86_64) Firefox/130.0"

func TestTrackRecords(t *testing.T) {
	f := &fakeStore{jobs: map[string]int64{"swe-1": 42}}
	svc := New(f, hasher())
	ctx := context.Background()

	if err := svc.Track(ctx, KindVisit, "", "198.51.100.1", browser); err != nil {
		t.Fatal(err)
	}
	if err := svc.Track(ctx, KindApplyClick, "swe-1", "198.51.100.1", browser); err != nil {
		t.Fatal(err)
	}
	want := []recorded{{KindVisit, 0}, {KindApplyClick, 42}}
	if len(f.records) != 2 || f.records[0] != want[0] || f.records[1] != want[1] {
		t.Errorf("records = %v, want %v", f.records, want)
	}
}

func TestTrackIsASilentNoOpWhenItShouldNotCount(t *testing.T) {
	ctx := context.Background()
	f := &fakeStore{jobs: map[string]int64{"swe-1": 42}}

	// Disabled (no salt).
	if err := New(f, nil).Track(ctx, KindVisit, "", "198.51.100.1", browser); err != nil {
		t.Error(err)
	}
	// Crawler and empty user agent.
	svc := New(f, hasher())
	for _, ua := range []string{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", ""} {
		if err := svc.Track(ctx, KindVisit, "", "198.51.100.1", ua); err != nil {
			t.Error(err)
		}
	}
	// A slug that is not a job.
	if err := svc.Track(ctx, KindApplyClick, "ghost", "198.51.100.1", browser); err != nil {
		t.Error(err)
	}
	if len(f.records) != 0 {
		t.Errorf("nothing should have been recorded, got %v", f.records)
	}
}

func TestTrackValidatesBeforeAnythingElse(t *testing.T) {
	svc := New(&fakeStore{}, nil) // even disabled, a malformed beacon is a client error
	ctx := context.Background()
	if err := svc.Track(ctx, "purchase", "", "1.1.1.1", browser); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown kind: %v", err)
	}
	if err := svc.Track(ctx, KindApplyClick, "", "1.1.1.1", browser); !errors.Is(err, ErrInvalid) {
		t.Errorf("missing slug: %v", err)
	}
	long := make([]byte, maxSlugLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if err := svc.Track(ctx, KindApplyClick, string(long), "1.1.1.1", browser); !errors.Is(err, ErrInvalid) {
		t.Errorf("long slug: %v", err)
	}
}

func TestSummaryFillsEveryDayAndTotals(t *testing.T) {
	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	f := &fakeStore{daily: map[string]DayStat{
		"2026-11-08": {UniqueVisitors: 10, ApplyClicks: 2, ApplyClickHits: 3, JobPageViews: 7},
		"2026-11-06": {UniqueVisitors: 5, JobPageViews: 4},
	}}
	svc := New(f, nil)
	svc.now = func() time.Time { return now }

	s, err := svc.Summary(context.Background(), 4)
	if err != nil {
		t.Fatal(err)
	}
	if s.TrackingEnabled {
		t.Error("tracking is off without a salt and the report must say so")
	}
	if len(s.Daily) != 4 || s.Daily[0].Day != "2026-11-05" || s.Daily[3].Day != "2026-11-08" {
		t.Fatalf("daily = %+v", s.Daily)
	}
	if s.Daily[1].UniqueVisitors != 5 || s.Daily[2].UniqueVisitors != 0 {
		t.Errorf("a quiet day must be zero, not missing: %+v", s.Daily)
	}
	if s.Totals.UniqueVisitors != 15 || s.Totals.ApplyClicks != 2 || s.Totals.ApplyClickHits != 3 || s.Totals.JobPageViews != 11 {
		t.Errorf("totals = %+v", s.Totals)
	}
	if s.TopApplied == nil {
		t.Error("top_applied must serialise as [], not null")
	}
}

func TestClampDays(t *testing.T) {
	for in, want := range map[int]int{-3: DefaultDays, 0: DefaultDays, 7: 7, 5000: MaxDays} {
		if got := ClampDays(in); got != want {
			t.Errorf("ClampDays(%d) = %d, want %d", in, got, want)
		}
	}
}
