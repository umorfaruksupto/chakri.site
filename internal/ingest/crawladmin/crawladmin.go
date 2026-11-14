// Package crawladmin is the operator's view of, and hand on, the crawl fleet: which
// providers are healthy, what the last errors were, and the few switches a moderator may
// throw (disable a provider, retire a board, ask for a crawl now).
//
// It reads and writes the tables the scheduler and the pipeline already own
// (boards, board_health, ingest_schedule, ingest_run_state) and adds no state of its own.
// A manual crawl is therefore not a second launch path: it makes the provider's run state
// due, and the one scheduler that already claims runs exactly once picks it up on its next
// tick. Two paths launching one provider is the failure the claim exists to prevent.
package crawladmin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/ingest/ingestsched"
)

var (
	// ErrInvalid marks a request the caller can fix (bad provider name, missing reason).
	ErrInvalid = errors.New("crawladmin: invalid request")
	// ErrNotScheduled means the provider has no run state: it has no live board, is
	// disabled, or is not managed by the scheduler. Nothing can be made due.
	ErrNotScheduled = errors.New("crawladmin: provider is not scheduled")
	// ErrRunning means every shard of the provider is already claimed by a run.
	ErrRunning = errors.New("crawladmin: provider is already running")
	// ErrNotFound is an unknown or already-retired board.
	ErrNotFound = errors.New("crawladmin: board not found")
)

// FailingThreshold is the number of consecutive failed crawls at which a board is called
// failing rather than degraded. A board in cooldown is failing regardless: the pipeline
// has already decided to stop hammering it.
const FailingThreshold = 5

// Health is a provider's rolled-up state.
type Health string

const (
	HealthHealthy  Health = "healthy"
	HealthDegraded Health = "degraded"
	HealthFailing  Health = "failing"
	// HealthUnknown is a provider no crawl has reported on yet. It is not "healthy":
	// claiming so would hide a provider that has never once run.
	HealthUnknown Health = "unknown"
)

// ProviderHealth is the per-provider aggregate of its boards' health rows.
type ProviderHealth struct {
	Provider      string
	ActiveBoards  int
	PendingBoards int
	// ReportedBoards counts boards that have a board_health row at all.
	ReportedBoards int
	FailingBoards  int
	DegradedBoards int
	LastSuccessAt  *time.Time
	LastErrorAt    *time.Time
	LastRunAt      *time.Time
}

// Rollup turns the board counts into one provider verdict. A provider is failing only when
// no reporting board is clean: one broken board among many does not make a provider
// failing, it makes it degraded.
func Rollup(h ProviderHealth) Health {
	if h.ReportedBoards == 0 {
		return HealthUnknown
	}
	clean := h.ReportedBoards - h.FailingBoards - h.DegradedBoards
	switch {
	case h.FailingBoards > 0 && clean <= 0 && h.DegradedBoards == 0:
		return HealthFailing
	case h.FailingBoards > 0 || h.DegradedBoards > 0:
		return HealthDegraded
	}
	return HealthHealthy
}

// BoardError is one board's most recent crawl error.
type BoardError struct {
	Provider            string
	Board               string
	ConsecutiveFailures int
	CooldownUntil       *time.Time
	LastError           string
	LastErrorAt         *time.Time
}

// Board is a catalog row as the console lists it.
type Board struct {
	ID        int64
	Provider  string
	Board     string
	Region    string
	Company   string
	Status    string
	CreatedAt time.Time
}

// Store is what the service needs from Postgres. It is an interface so the rules below
// are tested without a database; PgStore is the one implementation.
type Store interface {
	Schedule(ctx context.Context) ([]ingestsched.ProviderReport, error)
	HealthByProvider(ctx context.Context, failingThreshold int) ([]ProviderHealth, error)
	BoardCounts(ctx context.Context) (map[string]int, error)
	FailuresSince(ctx context.Context, since time.Time) (int, error)
	RecentErrors(ctx context.Context, limit, offset int) ([]BoardError, error)
	Boards(ctx context.Context, provider, status string, limit, offset int) ([]Board, error)
	SaveEnabled(ctx context.Context, provider string, enabled bool, reason string) error
	// MakeDue makes every unclaimed shard of the provider due now. It reports how many
	// shards the provider has and how many it queued.
	MakeDue(ctx context.Context, provider string) (shards, queued int, err error)
	// RetireBoard retires a pending or active board; false when there was none.
	RetireBoard(ctx context.Context, id int64) (bool, error)
}

// Service holds the console's rules.
type Service struct {
	store Store
	// OpenJobs reports the open-posting count and whether it is exact. It is injected
	// because the count at catalogue scale comes from a published snapshot, never from
	// counting the jobs table on a request.
	openJobs func(ctx context.Context) (total int64, exact bool)
	now      func() time.Time
}

// New builds the service. openJobs may be nil, which reports zero and inexact.
func New(store Store, openJobs func(ctx context.Context) (int64, bool)) *Service {
	if openJobs == nil {
		openJobs = func(context.Context) (int64, bool) { return 0, false }
	}
	return &Service{store: store, openJobs: openJobs, now: time.Now}
}

// Overview is the dashboard's headline block.
type Overview struct {
	OpenJobs       int64          `json:"open_jobs"`
	OpenJobsExact  bool           `json:"open_jobs_exact"`
	BoardsByStatus map[string]int `json:"boards_by_status"`
	Providers      map[Health]int `json:"providers_by_health"`
	// ActiveProviders counts providers the scheduler will currently launch.
	ActiveProviders int `json:"active_providers"`
	// DisabledProviders counts providers someone turned off, each with a written reason.
	DisabledProviders int `json:"disabled_providers"`
	// BoardsFailedLast24h counts boards whose latest recorded error is under a day old.
	BoardsFailedLast24h int `json:"boards_failed_last_24h"`
}

// Overview aggregates the fleet into the dashboard's numbers.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	providers, err := s.Providers(ctx)
	if err != nil {
		return Overview{}, err
	}
	counts, err := s.store.BoardCounts(ctx)
	if err != nil {
		return Overview{}, fmt.Errorf("board counts: %w", err)
	}
	failed, err := s.store.FailuresSince(ctx, s.now().Add(-24*time.Hour))
	if err != nil {
		return Overview{}, fmt.Errorf("recent failures: %w", err)
	}
	total, exact := s.openJobs(ctx)

	o := Overview{
		OpenJobs:            total,
		OpenJobsExact:       exact,
		BoardsByStatus:      counts,
		Providers:           map[Health]int{},
		BoardsFailedLast24h: failed,
	}
	for _, p := range providers {
		o.Providers[p.Health]++
		if p.Enabled {
			o.ActiveProviders++
		} else {
			o.DisabledProviders++
		}
	}
	return o, nil
}

// Provider is one row of the source-management table.
type Provider struct {
	Provider       string     `json:"provider"`
	Health         Health     `json:"health"`
	Enabled        bool       `json:"enabled"`
	DisabledReason string     `json:"disabled_reason,omitempty"`
	Managed        bool       `json:"managed"`
	CadenceSec     int64      `json:"cadence_sec"`
	Shards         int        `json:"shards"`
	ActiveBoards   int        `json:"active_boards"`
	PendingBoards  int        `json:"pending_boards"`
	FailingBoards  int        `json:"failing_boards"`
	DegradedBoards int        `json:"degraded_boards"`
	InFlight       int        `json:"in_flight"`
	LastSuccessAt  *time.Time `json:"last_success_at,omitempty"`
	LastErrorAt    *time.Time `json:"last_error_at,omitempty"`
	LastRunAt      *time.Time `json:"last_run_at,omitempty"`
	NextDueAt      *time.Time `json:"next_due_at,omitempty"`
	LastFinishedAt *time.Time `json:"last_finished_at,omitempty"`
}

// Providers lists every provider with a live board: its schedule, its health, its last
// run. The two reads are joined here by provider name; a provider present in one and not
// the other still appears, with the missing half zero.
func (s *Service) Providers(ctx context.Context) ([]Provider, error) {
	sched, err := s.store.Schedule(ctx)
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	health, err := s.store.HealthByProvider(ctx, FailingThreshold)
	if err != nil {
		return nil, fmt.Errorf("health: %w", err)
	}
	byName := make(map[string]ProviderHealth, len(health))
	for _, h := range health {
		byName[h.Provider] = h
	}

	out := make([]Provider, 0, len(sched))
	for _, r := range sched {
		h := byName[r.Provider]
		delete(byName, r.Provider)
		out = append(out, build(r, h))
	}
	// A provider with boards but no schedule row is still scheduled on defaults, and
	// Schedule lists those. One that only the health read knows is shown, not dropped.
	for name, h := range byName {
		out = append(out, build(ingestsched.ProviderReport{Settings: ingestsched.Effective(name, nil)}, h))
	}
	sortProviders(out)
	return out, nil
}

func build(r ingestsched.ProviderReport, h ProviderHealth) Provider {
	return Provider{
		Provider:       r.Provider,
		Health:         Rollup(h),
		Enabled:        r.Enabled,
		DisabledReason: r.DisabledReason,
		Managed:        r.Managed,
		CadenceSec:     int64(r.Cadence.Seconds()),
		Shards:         r.Shards,
		ActiveBoards:   h.ActiveBoards,
		PendingBoards:  h.PendingBoards,
		FailingBoards:  h.FailingBoards,
		DegradedBoards: h.DegradedBoards,
		InFlight:       r.InFlight,
		LastSuccessAt:  h.LastSuccessAt,
		LastErrorAt:    h.LastErrorAt,
		LastRunAt:      h.LastRunAt,
		NextDueAt:      r.NextDueAt,
		LastFinishedAt: r.LastFinishedAt,
	}
}

// providerPattern is every provider key in the registry: lowercase letters, digits,
// underscore and hyphen. Checked before the name reaches SQL or a log line.
var providerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidProvider reports whether s could be a provider key.
func ValidProvider(s string) bool { return providerPattern.MatchString(s) }

// SetEnabled turns a provider on or off. Turning one off needs a written reason: the
// table refuses a bare disable, and checking here turns that into a 400 rather than a 500.
func (s *Service) SetEnabled(ctx context.Context, provider string, enabled bool, reason string) error {
	if !ValidProvider(provider) {
		return fmt.Errorf("%w: provider name", ErrInvalid)
	}
	reason = strings.TrimSpace(reason)
	if !enabled && reason == "" {
		return fmt.Errorf("%w: a reason is required to disable a provider", ErrInvalid)
	}
	if len(reason) > 500 {
		return fmt.Errorf("%w: reason is longer than 500 characters", ErrInvalid)
	}
	return s.store.SaveEnabled(ctx, provider, enabled, reason)
}

// TriggerCrawl asks for a provider to be crawled on the scheduler's next tick.
func (s *Service) TriggerCrawl(ctx context.Context, provider string) (queued int, err error) {
	if !ValidProvider(provider) {
		return 0, fmt.Errorf("%w: provider name", ErrInvalid)
	}
	shards, queued, err := s.store.MakeDue(ctx, provider)
	if err != nil {
		return 0, err
	}
	switch {
	case shards == 0:
		return 0, ErrNotScheduled
	case queued == 0:
		return 0, ErrRunning
	}
	return queued, nil
}

// RetireBoard takes a board out of the crawl.
func (s *Service) RetireBoard(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: board id", ErrInvalid)
	}
	ok, err := s.store.RetireBoard(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// Page bounds. A console page never needs more than a few hundred rows, and an unbounded
// limit is a way to ask for the whole table.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// ClampPage normalises limit and offset from a query string.
func ClampPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// maxErrorLen bounds a stored crawl error before it is shown. The text is produced by
// source responses and our own errors, so it is cut and never trusted to be short.
const maxErrorLen = 500

// RecentErrors lists the boards' latest errors, newest first.
func (s *Service) RecentErrors(ctx context.Context, limit, offset int) ([]BoardError, error) {
	limit, offset = ClampPage(limit, offset)
	rows, err := s.store.RecentErrors(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].LastError = truncate(rows[i].LastError, maxErrorLen)
	}
	return rows, nil
}

// boardStatuses is the boards.status CHECK set.
var boardStatuses = map[string]bool{"pending": true, "active": true, "rejected": true, "retired": true}

// Boards lists catalog rows, optionally narrowed by provider and status.
func (s *Service) Boards(ctx context.Context, provider, status string, limit, offset int) ([]Board, error) {
	if provider != "" && !ValidProvider(provider) {
		return nil, fmt.Errorf("%w: provider name", ErrInvalid)
	}
	if status != "" && !boardStatuses[status] {
		return nil, fmt.Errorf("%w: status", ErrInvalid)
	}
	limit, offset = ClampPage(limit, offset)
	return s.store.Boards(ctx, provider, status, limit, offset)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Cut on a rune boundary: a split multi-byte character is invalid UTF-8 in the JSON.
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func sortProviders(p []Provider) {
	// Failing first, then degraded: the console exists to show what needs attention.
	rank := map[Health]int{HealthFailing: 0, HealthDegraded: 1, HealthUnknown: 2, HealthHealthy: 3}
	sort.Slice(p, func(i, j int) bool {
		if rank[p[i].Health] != rank[p[j].Health] {
			return rank[p[i].Health] < rank[p[j].Health]
		}
		return p[i].Provider < p[j].Provider
	})
}
