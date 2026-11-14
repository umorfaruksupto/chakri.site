package ads

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func valid() Input {
	return Input{
		Name: "Spring campaign", Placement: PlacementSidebar, Sponsor: "Acme",
		Headline: "Hire faster", Body: "Post jobs in minutes.", CTALabel: "Try it",
		TargetURL: "https://acme.example/jobs?utm_source=chakri", Weight: 5,
	}
}

func TestNormalizeAcceptsAValidAd(t *testing.T) {
	in := valid()
	in.Categories = []string{" Backend ", "backend", "data-science"}
	in.Countries = []string{"bd", " US"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(in.Categories, ",") != "backend,data-science" {
		t.Errorf("categories = %v (want folded and de-duplicated)", in.Categories)
	}
	if strings.Join(in.Countries, ",") != "BD,US" {
		t.Errorf("countries = %v", in.Countries)
	}
}

func TestNormalizeDefaults(t *testing.T) {
	in := valid()
	in.CTALabel, in.Weight = "  ", 0
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if in.CTALabel != "Learn more" || in.Weight != MinWeight {
		t.Errorf("defaults = %q / %d", in.CTALabel, in.Weight)
	}
}

func TestNormalizeRejects(t *testing.T) {
	long := strings.Repeat("x", 500)
	soon := time.Now()
	cases := map[string]func(*Input){
		"http target":           func(i *Input) { i.TargetURL = "http://acme.example" },
		"javascript target":     func(i *Input) { i.TargetURL = "javascript:alert(1)" },
		"protocol-relative":     func(i *Input) { i.TargetURL = "//acme.example" },
		"credentials in target": func(i *Input) { i.TargetURL = "https://user:pw@acme.example" },
		"space in target":       func(i *Input) { i.TargetURL = "https://acme.example/a b" },
		"newline in target":     func(i *Input) { i.TargetURL = "https://acme.example/\nx" },
		"localhost target":      func(i *Input) { i.TargetURL = "https://localhost/admin" },
		"no host":               func(i *Input) { i.TargetURL = "https:///path" },
		"empty target":          func(i *Input) { i.TargetURL = "" },
		"unknown placement":     func(i *Input) { i.Placement = "footer" },
		"missing sponsor":       func(i *Input) { i.Sponsor = " " },
		"missing headline":      func(i *Input) { i.Headline = "" },
		"missing name":          func(i *Input) { i.Name = "" },
		"long headline":         func(i *Input) { i.Headline = long },
		"long body":             func(i *Input) { i.Body = long },
		"newline in headline":   func(i *Input) { i.Headline = "line one\nline two" },
		"weight too high":       func(i *Input) { i.Weight = 101 },
		"negative weight":       func(i *Input) { i.Weight = -1 },
		"bad category":          func(i *Input) { i.Categories = []string{"Back End!"} },
		"bad country":           func(i *Input) { i.Countries = []string{"BGD"} },
		"too many categories":   func(i *Input) { i.Categories = make([]string, 51); fill(i.Categories) },
		"window reversed":       func(i *Input) { i.StartsAt, i.EndsAt = &soon, &soon },
	}
	for name, mutate := range cases {
		in := valid()
		mutate(&in)
		if err := in.Normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func fill(s []string) {
	for i := range s {
		s[i] = "c" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
}

func TestPickIsProportionalToWeight(t *testing.T) {
	cands := []Candidate{{ID: 1, Weight: 1}, {ID: 2, Weight: 3}}
	counts := map[int64]int{}
	for r := 0; r < 4; r++ { // every roll in [0, total) exactly once
		c := Pick(cands, func(int) int { return r })
		counts[c.ID]++
	}
	if counts[1] != 1 || counts[2] != 3 {
		t.Errorf("counts = %v, want ad 1 once and ad 2 three times", counts)
	}
	if Pick(nil, func(int) int { return 0 }) != nil {
		t.Error("no candidates must pick nothing")
	}
	// A zero or negative weight still counts as one: it must never make an ad unservable
	// by an arithmetic accident.
	if c := Pick([]Candidate{{ID: 9, Weight: 0}}, func(int) int { return 0 }); c == nil || c.ID != 9 {
		t.Errorf("zero weight pick = %v", c)
	}
}

type fakeStore struct {
	cands       []Candidate
	gotCategory string
	gotCountry  []string
	jobKnown    bool
	jobCategory string
	jobCountry  []string
	live        map[int64]string
	events      []EventKind
	recordErr   error
	statusOK    bool
}

func (f *fakeStore) List(context.Context, time.Time) ([]AdWithStats, error) {
	return []AdWithStats{{Stats: Stats{UniqueImpressions: 200, UniqueClicks: 5}}, {}}, nil
}
func (f *fakeStore) Create(_ context.Context, in Input, _ int64) (Ad, error) {
	return Ad{Name: in.Name, Status: StatusDraft}, nil
}
func (f *fakeStore) Update(context.Context, int64, Input) (Ad, error) { return Ad{}, nil }
func (f *fakeStore) SetStatus(context.Context, int64, Status) (bool, error) {
	return f.statusOK, nil
}
func (f *fakeStore) Candidates(_ context.Context, _ Placement, category string, countries []string, _ time.Time) ([]Candidate, error) {
	f.gotCategory, f.gotCountry = category, countries
	return f.cands, nil
}
func (f *fakeStore) JobTargeting(context.Context, string) (string, []string, bool, error) {
	return f.jobCategory, f.jobCountry, f.jobKnown, nil
}
func (f *fakeStore) LiveTarget(_ context.Context, id int64, _ time.Time) (string, bool, error) {
	u, ok := f.live[id]
	return u, ok, nil
}
func (f *fakeStore) RecordEvent(_ context.Context, _ int64, k EventKind, _ time.Time, _ []byte) error {
	f.events = append(f.events, k)
	return f.recordErr
}

func newSvc(f *fakeStore) *Service {
	s := New(f)
	s.roll = func(int) int { return 0 }
	return s
}

func TestServeUsesTheJobsFacetsAndCountsOneImpression(t *testing.T) {
	f := &fakeStore{jobKnown: true, jobCategory: "backend", jobCountry: []string{"BD"},
		cands: []Candidate{{ID: 7, Headline: "h", Weight: 1}}}
	got, err := newSvc(f).Serve(context.Background(), ServeRequest{
		Placement: PlacementTop, JobSlug: "abc", Visitor: []byte{1},
	})
	if err != nil || got == nil {
		t.Fatalf("Serve = %v, %v", got, err)
	}
	if f.gotCategory != "backend" || len(f.gotCountry) != 1 || f.gotCountry[0] != "BD" {
		t.Errorf("targeting = %q %v", f.gotCategory, f.gotCountry)
	}
	if got.ClickPath != "/api/v1/ads/7/click" {
		t.Errorf("click path = %q", got.ClickPath)
	}
	if len(f.events) != 1 || f.events[0] != EventImpression {
		t.Errorf("events = %v, want one impression", f.events)
	}
}

func TestServeForAnUnknownJobUsesNoTargeting(t *testing.T) {
	f := &fakeStore{jobKnown: false, jobCategory: "leak", jobCountry: []string{"XX"}}
	_, err := newSvc(f).Serve(context.Background(), ServeRequest{Placement: PlacementTop, JobSlug: "nope"})
	if err != nil {
		t.Fatal(err)
	}
	if f.gotCategory != "" || f.gotCountry != nil {
		t.Errorf("an unknown job must query with empty targeting, got %q %v", f.gotCategory, f.gotCountry)
	}
}

func TestServeWithoutAVisitorServesButDoesNotCount(t *testing.T) {
	f := &fakeStore{cands: []Candidate{{ID: 1, Weight: 1}}}
	got, err := newSvc(f).Serve(context.Background(), ServeRequest{Placement: PlacementTop})
	if err != nil || got == nil {
		t.Fatalf("Serve = %v, %v", got, err)
	}
	if len(f.events) != 0 {
		t.Errorf("a bot or untracked reader must not be counted, got %v", f.events)
	}
}

func TestACountingFailureNeverStopsAnAd(t *testing.T) {
	f := &fakeStore{cands: []Candidate{{ID: 1, Weight: 1}}, recordErr: errors.New("db down"),
		live: map[int64]string{1: "https://acme.example"}}
	svc := newSvc(f)
	if got, err := svc.Serve(context.Background(), ServeRequest{Placement: PlacementTop, Visitor: []byte{1}}); err != nil || got == nil {
		t.Errorf("Serve = %v, %v", got, err)
	}
	if url, err := svc.Click(context.Background(), 1, []byte{1}); err != nil || url != "https://acme.example" {
		t.Errorf("Click = %q, %v", url, err)
	}
}

func TestServeRejectsAnUnknownPlacement(t *testing.T) {
	if _, err := newSvc(&fakeStore{}).Serve(context.Background(), ServeRequest{Placement: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v", err)
	}
}

func TestClickOnlyFollowsALiveAd(t *testing.T) {
	f := &fakeStore{live: map[int64]string{1: "https://acme.example/x"}}
	svc := newSvc(f)
	if url, err := svc.Click(context.Background(), 1, []byte{1}); err != nil || url != "https://acme.example/x" {
		t.Fatalf("live click = %q, %v", url, err)
	}
	if len(f.events) != 1 || f.events[0] != EventClick {
		t.Errorf("events = %v, want one click", f.events)
	}
	f.events = nil
	if _, err := svc.Click(context.Background(), 2, []byte{1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("paused or unknown ad: err = %v, want ErrNotFound", err)
	}
	if len(f.events) != 0 {
		t.Errorf("a click on a dead ad must not be counted, got %v", f.events)
	}
}

func TestListComputesCTAFromUniques(t *testing.T) {
	rows, err := newSvc(&fakeStore{}).List(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Stats.CTR != 0.025 {
		t.Errorf("CTR = %v, want 0.025", rows[0].Stats.CTR)
	}
	if rows[1].Stats.CTR != 0 {
		t.Errorf("no impressions must give CTR 0, got %v", rows[1].Stats.CTR)
	}
}

func TestCreateValidatesBeforeStoring(t *testing.T) {
	in := valid()
	in.TargetURL = "http://insecure.example"
	if _, err := newSvc(&fakeStore{}).Create(context.Background(), in, 1); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v", err)
	}
}

func TestSetStatus(t *testing.T) {
	svc := newSvc(&fakeStore{statusOK: true})
	if err := svc.SetStatus(context.Background(), 1, StatusActive); err != nil {
		t.Error(err)
	}
	if err := svc.SetStatus(context.Background(), 1, "live"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad status: %v", err)
	}
	if err := newSvc(&fakeStore{}).SetStatus(context.Background(), 1, StatusPaused); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing ad: %v", err)
	}
}
