package traffic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgStore is the Postgres Store.
type PgStore struct{ pool *pgxpool.Pool }

// NewPgStore builds the store over the shared pool.
func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// Record upserts one event: a repeat by the same visitor the same day adds to hits and
// leaves the row count, which is the unique figure, unchanged.
func (s *PgStore) Record(ctx context.Context, day time.Time, kind Kind, jobID int64, visitor []byte) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO traffic_events_daily (day, kind, job_id, visitor) VALUES ($1, $2, $3, $4)
ON CONFLICT (day, kind, job_id, visitor) DO UPDATE SET hits = traffic_events_daily.hits + 1`,
		day.UTC().Format("2006-01-02"), string(kind), jobID, visitor)
	if err != nil {
		return fmt.Errorf("record %s: %w", kind, err)
	}
	return nil
}

func (s *PgStore) JobID(ctx context.Context, slug string) (int64, bool, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM jobs WHERE public_slug = $1 AND NOT is_private`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("resolve job slug: %w", err)
	}
	return id, true, nil
}

// Daily merges the first-party events with the log rollup's page views by day.
func (s *PgStore) Daily(ctx context.Context, from, to time.Time) (map[string]DayStat, error) {
	out := map[string]DayStat{}
	rows, err := s.pool.Query(ctx, `
SELECT day::text,
       count(*) FILTER (WHERE kind = 'visit'),
       count(*) FILTER (WHERE kind = 'apply_click'),
       coalesce(sum(hits) FILTER (WHERE kind = 'apply_click'), 0)
FROM traffic_events_daily
WHERE day BETWEEN $1 AND $2
GROUP BY day`, from, to)
	if err != nil {
		return nil, fmt.Errorf("daily traffic: %w", err)
	}
	for rows.Next() {
		var day string
		var d DayStat
		if err := rows.Scan(&day, &d.UniqueVisitors, &d.ApplyClicks, &d.ApplyClickHits); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan daily traffic: %w", err)
		}
		out[day] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	views, err := s.pool.Query(ctx, `
SELECT day::text, coalesce(sum(page_uniques), 0)
FROM job_daily_views WHERE day BETWEEN $1 AND $2 GROUP BY day`, from, to)
	if err != nil {
		return nil, fmt.Errorf("daily job views: %w", err)
	}
	defer views.Close()
	for views.Next() {
		var day string
		var n int
		if err := views.Scan(&day, &n); err != nil {
			return nil, fmt.Errorf("scan daily job views: %w", err)
		}
		d := out[day]
		d.JobPageViews = n
		out[day] = d
	}
	return out, views.Err()
}

func (s *PgStore) TopApplied(ctx context.Context, from, to time.Time, limit int) ([]TopJob, error) {
	rows, err := s.pool.Query(ctx, `
SELECT j.public_slug, j.title, j.company, count(*) AS clicks
FROM traffic_events_daily t
JOIN jobs j ON j.id = t.job_id
WHERE t.kind = 'apply_click' AND t.day BETWEEN $1 AND $2 AND NOT j.is_private
GROUP BY j.id
ORDER BY clicks DESC, j.id
LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("top applied: %w", err)
	}
	defer rows.Close()
	var out []TopJob
	for rows.Next() {
		var t TopJob
		if err := rows.Scan(&t.Slug, &t.Title, &t.Company, &t.ApplyClicks); err != nil {
			return nil, fmt.Errorf("scan top applied: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
