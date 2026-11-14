// Package traffic counts what the admin console reports about visitors: daily unique
// visitors and clicks on a job's external Apply link.
//
// It is first-party and keeps no address. A visitor is a truncated HMAC of
// day|ip|user-agent keyed with STATS_SALT, so the identifier changes every UTC day: a
// person cannot be followed across days, and the stored value cannot be reversed to an
// IP. The price is that "unique visitors" is a DAILY figure; summing days counts a
// returning person once per day and is labelled that way everywhere it is shown.
//
// Without STATS_SALT the whole package is inert (FromEnv returns nil) and nothing is
// written, which is also how it is switched off.
package traffic

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/application/viewlog"
)

// Kind is what happened.
type Kind string

const (
	KindVisit      Kind = "visit"
	KindApplyClick Kind = "apply_click"
)

// ErrInvalid is a request the caller can fix.
var ErrInvalid = errors.New("traffic: invalid request")

const visitorBytes = 16

// minSaltLen refuses a guessable key: a short salt would make the identifiers
// brute-forceable back to addresses.
const minSaltLen = 16

// Hasher derives the daily visitor identifier.
type Hasher struct{ key []byte }

// FromEnv returns a Hasher when STATS_SALT is set and long enough, else nil (tracking off).
func FromEnv(getenv func(string) string) *Hasher {
	salt := strings.TrimSpace(getenv("STATS_SALT"))
	if len(salt) < minSaltLen {
		return nil
	}
	return &Hasher{key: []byte(salt)}
}

// Visitor is the identifier for one (day, address, user-agent). It is deterministic within
// a UTC day and unrelated across days.
func (h *Hasher) Visitor(day time.Time, ip, ua string) []byte {
	m := hmac.New(sha256.New, h.key)
	m.Write([]byte(day.UTC().Format("2006-01-02")))
	m.Write([]byte{0})
	m.Write([]byte(ip))
	m.Write([]byte{0})
	m.Write([]byte(ua))
	return m.Sum(nil)[:visitorBytes]
}

// DayStat is one UTC day.
type DayStat struct {
	Day            string `json:"day"`
	UniqueVisitors int    `json:"unique_visitors"`
	// JobPageViews is the access-log rollup's bot-filtered page opens
	// (job_daily_views.page_uniques). It trails real time by the log rotation, so today is
	// usually low.
	JobPageViews int `json:"job_page_views"`
	// ApplyClicks counts distinct (visitor, job) pairs that clicked Apply that day.
	ApplyClicks    int `json:"apply_clicks"`
	ApplyClickHits int `json:"apply_click_hits"`
}

// TopJob is a job ranked by apply clicks.
type TopJob struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Company     string `json:"company"`
	ApplyClicks int    `json:"apply_clicks"`
}

// Summary is the console's traffic report.
type Summary struct {
	TrackingEnabled bool      `json:"tracking_enabled"`
	From            string    `json:"from"`
	To              string    `json:"to"`
	Daily           []DayStat `json:"daily"`
	// Totals sum the daily figures; see the package comment for why that is not a count of
	// distinct people.
	Totals     DayStat  `json:"totals"`
	TopApplied []TopJob `json:"top_applied"`
}

// Store is what the service needs from Postgres.
type Store interface {
	Record(ctx context.Context, day time.Time, kind Kind, jobID int64, visitor []byte) error
	// JobID resolves a public slug to a job id; false when there is none.
	JobID(ctx context.Context, slug string) (int64, bool, error)
	Daily(ctx context.Context, from, to time.Time) (map[string]DayStat, error)
	TopApplied(ctx context.Context, from, to time.Time, limit int) ([]TopJob, error)
}

// Service records and reports.
type Service struct {
	store  Store
	hasher *Hasher
	now    func() time.Time
}

// New builds the service. A nil hasher turns recording off but keeps reporting.
func New(store Store, hasher *Hasher) *Service {
	return &Service{store: store, hasher: hasher, now: time.Now}
}

// Enabled reports whether events are recorded.
func (s *Service) Enabled() bool { return s.hasher != nil }

const maxSlugLen = 200

// Track records one event. Bots and a disabled service are a silent no-op, so the caller
// answers every beacon identically and a crawler learns nothing from the response.
func (s *Service) Track(ctx context.Context, kind Kind, slug, ip, ua string) error {
	switch kind {
	case KindVisit:
	case KindApplyClick:
		if slug == "" || len(slug) > maxSlugLen {
			return fmt.Errorf("%w: slug", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: kind", ErrInvalid)
	}
	if s.hasher == nil || ua == "" || viewlog.IsBot(ua) {
		return nil
	}
	now := s.now().UTC()
	var jobID int64
	if kind == KindApplyClick {
		id, ok, err := s.store.JobID(ctx, slug)
		if err != nil {
			return err
		}
		if !ok {
			return nil // an unknown slug is not worth telling the caller about
		}
		jobID = id
	}
	return s.store.Record(ctx, now, kind, jobID, s.hasher.Visitor(now, ip, ua))
}

// Bounds on the reporting window.
const (
	DefaultDays = 30
	MaxDays     = 90
	topLimit    = 10
)

// ClampDays normalises a requested window.
func ClampDays(days int) int {
	if days <= 0 {
		return DefaultDays
	}
	return min(days, MaxDays)
}

// Summary reports the last `days` UTC days ending today, with a row for every day so a
// quiet day shows as zero rather than being missing from the chart.
func (s *Service) Summary(ctx context.Context, days int) (Summary, error) {
	days = ClampDays(days)
	to := s.now().UTC().Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -(days - 1))

	have, err := s.store.Daily(ctx, from, to)
	if err != nil {
		return Summary{}, err
	}
	top, err := s.store.TopApplied(ctx, from, to, topLimit)
	if err != nil {
		return Summary{}, err
	}
	out := Summary{
		TrackingEnabled: s.Enabled(),
		From:            from.Format("2006-01-02"),
		To:              to.Format("2006-01-02"),
		Daily:           FillDays(from, days, have),
		TopApplied:      top,
	}
	for _, d := range out.Daily {
		out.Totals.UniqueVisitors += d.UniqueVisitors
		out.Totals.JobPageViews += d.JobPageViews
		out.Totals.ApplyClicks += d.ApplyClicks
		out.Totals.ApplyClickHits += d.ApplyClickHits
	}
	if out.TopApplied == nil {
		out.TopApplied = []TopJob{}
	}
	return out, nil
}

// FillDays returns `days` consecutive days from `from`, taking each from `have` or zero.
func FillDays(from time.Time, days int, have map[string]DayStat) []DayStat {
	out := make([]DayStat, 0, days)
	for i := 0; i < days; i++ {
		key := from.AddDate(0, 0, i).Format("2006-01-02")
		d := have[key]
		d.Day = key
		out = append(out, d)
	}
	return out
}
