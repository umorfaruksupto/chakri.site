package crawladmin

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/ingest/ingestsched"
	"github.com/strelov1/freehire/internal/platform/db"
)

// PgStore is the Postgres Store. Schedule reads and override writes go through
// ingestsched's repository so the two never disagree about what a schedule row means;
// everything else is plain SQL over tables this package does not own.
type PgStore struct {
	pool  *pgxpool.Pool
	sched *ingestsched.QueriesRepository
}

// NewPgStore builds the store over the shared pool.
func NewPgStore(pool *pgxpool.Pool, q *db.Queries) *PgStore {
	return &PgStore{pool: pool, sched: ingestsched.NewQueriesRepository(q)}
}

func (s *PgStore) Schedule(ctx context.Context) ([]ingestsched.ProviderReport, error) {
	return s.sched.Report(ctx)
}

// HealthByProvider aggregates boards LEFT JOIN board_health. A board with no health row
// has not been crawled since the table began tracking it; it counts as active but not as
// reported, so it cannot make a provider look healthy.
func (s *PgStore) HealthByProvider(ctx context.Context, failingThreshold int) ([]ProviderHealth, error) {
	const q = `
SELECT b.provider,
       count(*) FILTER (WHERE b.status = 'active'),
       count(*) FILTER (WHERE b.status = 'pending'),
       count(h.board),
       count(*) FILTER (WHERE h.consecutive_failures >= $1 OR h.cooldown_until > now()),
       count(*) FILTER (WHERE h.consecutive_failures > 0
                          AND h.consecutive_failures < $1
                          AND NOT (h.cooldown_until > now())),
       max(h.last_success_at), max(h.last_error_at), max(h.last_run_at)
FROM boards b
LEFT JOIN board_health h ON h.provider = b.provider AND h.board = b.board
WHERE b.status IN ('active', 'pending')
GROUP BY b.provider`
	rows, err := s.pool.Query(ctx, q, failingThreshold)
	if err != nil {
		return nil, fmt.Errorf("health by provider: %w", err)
	}
	defer rows.Close()

	var out []ProviderHealth
	for rows.Next() {
		var h ProviderHealth
		if err := rows.Scan(&h.Provider, &h.ActiveBoards, &h.PendingBoards, &h.ReportedBoards,
			&h.FailingBoards, &h.DegradedBoards, &h.LastSuccessAt, &h.LastErrorAt, &h.LastRunAt); err != nil {
			return nil, fmt.Errorf("scan health: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *PgStore) BoardCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT status, count(*) FROM boards GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("board counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("scan board count: %w", err)
		}
		out[status] = n
	}
	return out, rows.Err()
}

func (s *PgStore) FailuresSince(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM board_health WHERE last_error_at >= $1`, since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("failures since: %w", err)
	}
	return n, nil
}

func (s *PgStore) RecentErrors(ctx context.Context, limit, offset int) ([]BoardError, error) {
	const q = `
SELECT provider, board, consecutive_failures, cooldown_until, coalesce(last_error, ''), last_error_at
FROM board_health
WHERE last_error IS NOT NULL AND last_error <> ''
ORDER BY last_error_at DESC NULLS LAST, provider, board
LIMIT $1 OFFSET $2`
	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("recent errors: %w", err)
	}
	defer rows.Close()
	var out []BoardError
	for rows.Next() {
		var e BoardError
		if err := rows.Scan(&e.Provider, &e.Board, &e.ConsecutiveFailures, &e.CooldownUntil,
			&e.LastError, &e.LastErrorAt); err != nil {
			return nil, fmt.Errorf("scan error row: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PgStore) Boards(ctx context.Context, provider, status string, limit, offset int) ([]Board, error) {
	const q = `
SELECT id, provider, board, region, company, status, created_at
FROM boards
WHERE ($1 = '' OR provider = $1) AND ($2 = '' OR status = $2)
ORDER BY provider, board, id
LIMIT $3 OFFSET $4`
	rows, err := s.pool.Query(ctx, q, provider, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("boards: %w", err)
	}
	defer rows.Close()
	var out []Board
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.ID, &b.Provider, &b.Board, &b.Region, &b.Company, &b.Status, &b.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan board: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SaveEnabled writes only the enabled flag and its reason; every other field of the
// override is left as the curator set it. Enabling clears the reason.
func (s *PgStore) SaveEnabled(ctx context.Context, provider string, enabled bool, reason string) error {
	return s.sched.SaveOverride(ctx, ingestsched.OverrideInput{
		Provider:       provider,
		Enabled:        &enabled,
		DisabledReason: &reason,
	})
}

// MakeDue locks the provider's run-state rows and makes the unclaimed ones due now, in
// one statement. A claimed row is left alone: its run is in flight, and overwriting its
// next_due_at would not stop it.
func (s *PgStore) MakeDue(ctx context.Context, provider string) (shards, queued int, err error) {
	const q = `
WITH t AS (
    SELECT shard, claimed_at FROM ingest_run_state WHERE provider = $1 FOR UPDATE
), u AS (
    UPDATE ingest_run_state s SET next_due_at = now()
    FROM t
    WHERE s.provider = $1 AND s.shard = t.shard AND t.claimed_at IS NULL
    RETURNING 1
)
SELECT (SELECT count(*) FROM t), (SELECT count(*) FROM u)`
	if err := s.pool.QueryRow(ctx, q, provider).Scan(&shards, &queued); err != nil {
		return 0, 0, fmt.Errorf("make %s due: %w", provider, err)
	}
	return shards, queued, nil
}

func (s *PgStore) RetireBoard(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE boards SET status = 'retired' WHERE id = $1 AND status IN ('pending', 'active')`, id)
	if err != nil {
		return false, fmt.Errorf("retire board %d: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}
