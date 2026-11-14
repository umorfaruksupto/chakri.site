// Package ads is the admin-managed text advertising shown on job pages.
//
// What an ad can be is deliberately narrow. It is plain text (sponsor, headline, body,
// button label) plus an https destination, rendered as text and never as markup, so an ad
// cannot carry script or an image from someone else's host (the site's img-src policy is
// an allowlist that exists to protect the assistant's output; ads do not get to widen it).
// The destination is never put into an href by the browser: a reader follows
// /api/v1/ads/:id/click, which counts the click and redirects, so the stored URL is the
// only one that is ever followed and a spoofed id cannot choose a destination.
package ads

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	// ErrInvalid is a request the caller can fix.
	ErrInvalid = errors.New("ads: invalid request")
	// ErrNotFound is an unknown ad, or one that is not live when only a live ad will do.
	ErrNotFound = errors.New("ads: ad not found")
)

// Placement is where on a job page an ad sits.
type Placement string

const (
	PlacementTop     Placement = "job_detail_top"
	PlacementSidebar Placement = "job_detail_sidebar"
	PlacementBottom  Placement = "job_detail_bottom"
)

// Placements lists the valid placements, in display order.
var Placements = []Placement{PlacementTop, PlacementSidebar, PlacementBottom}

// ValidPlacement reports whether p is a known placement.
func ValidPlacement(p Placement) bool {
	for _, v := range Placements {
		if v == p {
			return true
		}
	}
	return false
}

// Status is an ad's lifecycle state. Only active ads inside their window are served.
type Status string

const (
	StatusDraft    Status = "draft"
	StatusActive   Status = "active"
	StatusPaused   Status = "paused"
	StatusArchived Status = "archived"
)

// ValidStatus reports whether s is a known status.
func ValidStatus(s Status) bool {
	switch s {
	case StatusDraft, StatusActive, StatusPaused, StatusArchived:
		return true
	}
	return false
}

// Field limits, mirrored by the table's CHECKs so psql cannot write what this refuses.
const (
	maxName     = 120
	maxSponsor  = 60
	maxHeadline = 90
	maxBody     = 240
	maxCTA      = 30
	maxURL      = 2000
	maxTargets  = 50
	MinWeight   = 1
	MaxWeight   = 100
)

// Ad is a stored ad.
type Ad struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Placement  Placement  `json:"placement"`
	Status     Status     `json:"status"`
	Sponsor    string     `json:"sponsor"`
	Headline   string     `json:"headline"`
	Body       string     `json:"body"`
	CTALabel   string     `json:"cta_label"`
	TargetURL  string     `json:"target_url"`
	Categories []string   `json:"categories"`
	Countries  []string   `json:"countries"`
	Weight     int        `json:"weight"`
	StartsAt   *time.Time `json:"starts_at,omitempty"`
	EndsAt     *time.Time `json:"ends_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Stats is an ad's measured performance over a window. Uniques are summed daily uniques
// (visitor identifiers rotate every day), so they read as "unique per day, added up".
type Stats struct {
	Impressions       int     `json:"impressions"`
	UniqueImpressions int     `json:"unique_impressions"`
	Clicks            int     `json:"clicks"`
	UniqueClicks      int     `json:"unique_clicks"`
	CTR               float64 `json:"ctr"` // unique clicks / unique impressions, 0 when none
}

// AdWithStats is the console's row.
type AdWithStats struct {
	Ad
	Stats Stats `json:"stats"`
}

// Input is the editable part of an ad.
type Input struct {
	Name       string     `json:"name"`
	Placement  Placement  `json:"placement"`
	Sponsor    string     `json:"sponsor"`
	Headline   string     `json:"headline"`
	Body       string     `json:"body"`
	CTALabel   string     `json:"cta_label"`
	TargetURL  string     `json:"target_url"`
	Categories []string   `json:"categories"`
	Countries  []string   `json:"countries"`
	Weight     int        `json:"weight"`
	StartsAt   *time.Time `json:"starts_at"`
	EndsAt     *time.Time `json:"ends_at"`
}

var (
	categoryPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	countryPattern  = regexp.MustCompile(`^[A-Z]{2}$`)
)

// Normalize trims and validates the input in place. It is the only gate between an admin's
// form and the table, so every rule the CHECKs hold is held here first, as a 400.
func (in *Input) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Sponsor = strings.TrimSpace(in.Sponsor)
	in.Headline = strings.TrimSpace(in.Headline)
	in.Body = strings.TrimSpace(in.Body)
	in.CTALabel = strings.TrimSpace(in.CTALabel)
	in.TargetURL = strings.TrimSpace(in.TargetURL)
	if in.CTALabel == "" {
		in.CTALabel = "Learn more"
	}
	if in.Weight == 0 {
		in.Weight = MinWeight
	}

	for _, f := range []struct {
		name, v  string
		max      int
		required bool
	}{
		{"name", in.Name, maxName, true},
		{"sponsor", in.Sponsor, maxSponsor, true},
		{"headline", in.Headline, maxHeadline, true},
		{"body", in.Body, maxBody, false},
		{"cta_label", in.CTALabel, maxCTA, true},
	} {
		if f.required && f.v == "" {
			return fmt.Errorf("%w: %s is required", ErrInvalid, f.name)
		}
		if n := len([]rune(f.v)); n > f.max {
			return fmt.Errorf("%w: %s is longer than %d characters", ErrInvalid, f.name, f.max)
		}
		if hasControl(f.v) {
			return fmt.Errorf("%w: %s contains control characters", ErrInvalid, f.name)
		}
	}
	if !ValidPlacement(in.Placement) {
		return fmt.Errorf("%w: placement", ErrInvalid)
	}
	if in.Weight < MinWeight || in.Weight > MaxWeight {
		return fmt.Errorf("%w: weight must be %d-%d", ErrInvalid, MinWeight, MaxWeight)
	}
	if err := validateTarget(in.TargetURL); err != nil {
		return err
	}
	var err error
	if in.Categories, err = normalizeList("categories", in.Categories, strings.ToLower, categoryPattern); err != nil {
		return err
	}
	if in.Countries, err = normalizeList("countries", in.Countries, strings.ToUpper, countryPattern); err != nil {
		return err
	}
	if in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt) {
		return fmt.Errorf("%w: ends_at must be after starts_at", ErrInvalid)
	}
	return nil
}

// hasControl reports whether s holds a control character. A newline in a headline is not
// formatting, it is a way to fake a second line of ad copy.
func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// validateTarget accepts only an absolute https URL with a host and no credentials. The
// browser never sees it (clicks redirect server-side), but it is still a destination every
// reader is sent to, so it is held to what a link should be.
func validateTarget(raw string) error {
	if raw == "" || len(raw) > maxURL {
		return fmt.Errorf("%w: target_url is required and at most %d characters", ErrInvalid, maxURL)
	}
	if strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return fmt.Errorf("%w: target_url must not contain spaces or control characters", ErrInvalid)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return fmt.Errorf("%w: target_url must be an https URL", ErrInvalid)
	}
	if u.User != nil {
		return fmt.Errorf("%w: target_url must not contain credentials", ErrInvalid)
	}
	if h := strings.ToLower(u.Hostname()); h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return fmt.Errorf("%w: target_url must be a public address", ErrInvalid)
	}
	return nil
}

func normalizeList(name string, in []string, fold func(string) string, valid *regexp.Regexp) ([]string, error) {
	if len(in) > maxTargets {
		return nil, fmt.Errorf("%w: at most %d %s", ErrInvalid, maxTargets, name)
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = fold(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		if !valid.MatchString(v) {
			return nil, fmt.Errorf("%w: %s contains an invalid value %q", ErrInvalid, name, v)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}

// Candidate is an ad eligible to be shown, with only what the page may see.
type Candidate struct {
	ID       int64  `json:"id"`
	Sponsor  string `json:"sponsor"`
	Headline string `json:"headline"`
	Body     string `json:"body"`
	CTALabel string `json:"cta_label"`
	Weight   int    `json:"-"`
	// ClickPath is the only link the page renders.
	ClickPath string `json:"click_path"`
}

// EventKind is what a visitor did with an ad.
type EventKind string

const (
	EventImpression EventKind = "impression"
	EventClick      EventKind = "click"
)

// Store is what the service needs from Postgres.
type Store interface {
	List(ctx context.Context, since time.Time) ([]AdWithStats, error)
	Create(ctx context.Context, in Input, createdBy int64) (Ad, error)
	// Update replaces the editable fields; ErrNotFound when there is no such ad.
	Update(ctx context.Context, id int64, in Input) (Ad, error)
	SetStatus(ctx context.Context, id int64, status Status) (bool, error)
	// Candidates are the live ads of a placement whose targeting admits the job.
	Candidates(ctx context.Context, p Placement, category string, countries []string, now time.Time) ([]Candidate, error)
	// JobTargeting reads the facets ads are matched on; false when the job is unknown or private.
	JobTargeting(ctx context.Context, slug string) (category string, countries []string, ok bool, err error)
	// LiveTarget is the destination of an ad that is currently being served.
	LiveTarget(ctx context.Context, id int64, now time.Time) (string, bool, error)
	RecordEvent(ctx context.Context, adID int64, kind EventKind, day time.Time, visitor []byte) error
}

// Service holds the rules.
type Service struct {
	store Store
	now   func() time.Time
	// roll picks a number in [0, n). Injected so the weighted choice is testable.
	roll func(n int) int
}

// New builds the service.
func New(store Store) *Service {
	return &Service{store: store, now: time.Now, roll: rand.IntN}
}

// ListWindow bounds the stats window the console can ask for.
const (
	DefaultDays = 30
	MaxDays     = 365
)

// List returns every ad with its stats over the last `days` days.
func (s *Service) List(ctx context.Context, days int) ([]AdWithStats, error) {
	if days <= 0 {
		days = DefaultDays
	}
	days = min(days, MaxDays)
	rows, err := s.store.List(ctx, s.now().UTC().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	for i := range rows {
		st := &rows[i].Stats
		if st.UniqueImpressions > 0 {
			st.CTR = float64(st.UniqueClicks) / float64(st.UniqueImpressions)
		}
	}
	return rows, nil
}

// Create validates and stores a new ad. It starts as a draft: nothing is served until an
// admin turns it on, so a half-finished ad is never public.
func (s *Service) Create(ctx context.Context, in Input, createdBy int64) (Ad, error) {
	if err := in.Normalize(); err != nil {
		return Ad{}, err
	}
	return s.store.Create(ctx, in, createdBy)
}

// Update validates and replaces an ad's editable fields.
func (s *Service) Update(ctx context.Context, id int64, in Input) (Ad, error) {
	if id <= 0 {
		return Ad{}, fmt.Errorf("%w: ad id", ErrInvalid)
	}
	if err := in.Normalize(); err != nil {
		return Ad{}, err
	}
	return s.store.Update(ctx, id, in)
}

// SetStatus moves an ad between states.
func (s *Service) SetStatus(ctx context.Context, id int64, status Status) error {
	if id <= 0 || !ValidStatus(status) {
		return fmt.Errorf("%w: id or status", ErrInvalid)
	}
	ok, err := s.store.SetStatus(ctx, id, status)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// ServeRequest is one page asking for an ad.
type ServeRequest struct {
	Placement Placement
	JobSlug   string
	// Visitor is the daily identifier, nil when tracking is off or the reader is a bot;
	// the ad is still served, it is just not counted.
	Visitor []byte
}

// Serve picks the ad to show, or nil. Targeting comes from the job being viewed; for an
// unknown job only untargeted ads qualify, so a bad slug cannot unlock a targeted ad.
func (s *Service) Serve(ctx context.Context, req ServeRequest) (*Candidate, error) {
	if !ValidPlacement(req.Placement) {
		return nil, fmt.Errorf("%w: placement", ErrInvalid)
	}
	var category string
	var countries []string
	if req.JobSlug != "" {
		c, cs, ok, err := s.store.JobTargeting(ctx, req.JobSlug)
		if err != nil {
			return nil, err
		}
		if ok {
			category, countries = c, cs
		}
	}
	now := s.now().UTC()
	cands, err := s.store.Candidates(ctx, req.Placement, category, countries, now)
	if err != nil {
		return nil, err
	}
	pick := Pick(cands, s.roll)
	if pick == nil {
		return nil, nil
	}
	pick.ClickPath = fmt.Sprintf("/api/v1/ads/%d/click", pick.ID)
	s.record(ctx, pick.ID, EventImpression, now, req.Visitor)
	return pick, nil
}

// Click resolves a click to its destination and counts it. A paused, ended or unknown ad
// is ErrNotFound: a stale page must not keep sending traffic to an ad that was switched off.
func (s *Service) Click(ctx context.Context, id int64, visitor []byte) (string, error) {
	if id <= 0 {
		return "", fmt.Errorf("%w: ad id", ErrInvalid)
	}
	now := s.now().UTC()
	target, ok, err := s.store.LiveTarget(ctx, id, now)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotFound
	}
	s.record(ctx, id, EventClick, now, visitor)
	return target, nil
}

// record is best effort: failing to count must never stop an ad from showing or a reader
// from reaching its destination.
func (s *Service) record(ctx context.Context, id int64, kind EventKind, now time.Time, visitor []byte) {
	if len(visitor) == 0 {
		return
	}
	if err := s.store.RecordEvent(ctx, id, kind, now, visitor); err != nil {
		log.Printf("ads: record %s for ad %d: %v", kind, id, err)
	}
}

// Pick chooses one candidate with probability proportional to its weight, or nil when
// there are none. roll(n) must return a value in [0, n).
func Pick(cands []Candidate, roll func(n int) int) *Candidate {
	total := 0
	for _, c := range cands {
		total += max(c.Weight, 1)
	}
	if total == 0 {
		return nil
	}
	r := roll(total)
	for i := range cands {
		r -= max(cands[i].Weight, 1)
		if r < 0 {
			c := cands[i]
			return &c
		}
	}
	return nil
}
