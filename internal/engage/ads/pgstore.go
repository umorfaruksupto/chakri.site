package ads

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

const adCols = `id, name, placement, status, sponsor, headline, body, cta_label, target_url,
categories, countries, weight, starts_at, ends_at, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

// scanAd reads adCols. placement and status come through plain strings: the table's CHECKs
// keep them in the known set, and converting here keeps the driver out of the type names.
func scanAd(r scanner, extra ...any) (Ad, error) {
	var a Ad
	var placement, status string
	dest := append([]any{&a.ID, &a.Name, &placement, &status, &a.Sponsor, &a.Headline, &a.Body,
		&a.CTALabel, &a.TargetURL, &a.Categories, &a.Countries, &a.Weight, &a.StartsAt, &a.EndsAt,
		&a.CreatedAt, &a.UpdatedAt}, extra...)
	if err := r.Scan(dest...); err != nil {
		return Ad{}, err
	}
	a.Placement, a.Status = Placement(placement), Status(status)
	if a.Categories == nil {
		a.Categories = []string{}
	}
	if a.Countries == nil {
		a.Countries = []string{}
	}
	return a, nil
}

func (s *PgStore) List(ctx context.Context, since time.Time) ([]AdWithStats, error) {
	rows, err := s.pool.Query(ctx, `
SELECT a.id, a.name, a.placement, a.status, a.sponsor, a.headline, a.body, a.cta_label, a.target_url,
       a.categories, a.countries, a.weight, a.starts_at, a.ends_at, a.created_at, a.updated_at,
       coalesce(sum(e.hits) FILTER (WHERE e.kind = 'impression'), 0),
       count(*) FILTER (WHERE e.kind = 'impression'),
       coalesce(sum(e.hits) FILTER (WHERE e.kind = 'click'), 0),
       count(*) FILTER (WHERE e.kind = 'click')
FROM ads a
LEFT JOIN ad_events_daily e ON e.ad_id = a.id AND e.day >= $1
GROUP BY a.id
ORDER BY (a.status = 'archived'), a.id DESC`, since.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("list ads: %w", err)
	}
	defer rows.Close()

	out := []AdWithStats{}
	for rows.Next() {
		var st Stats
		a, err := scanAd(rows, &st.Impressions, &st.UniqueImpressions, &st.Clicks, &st.UniqueClicks)
		if err != nil {
			return nil, fmt.Errorf("scan ad: %w", err)
		}
		out = append(out, AdWithStats{Ad: a, Stats: st})
	}
	return out, rows.Err()
}

func (s *PgStore) Create(ctx context.Context, in Input, createdBy int64) (Ad, error) {
	row := s.pool.QueryRow(ctx, `
INSERT INTO ads (name, placement, sponsor, headline, body, cta_label, target_url,
                 categories, countries, weight, starts_at, ends_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING `+adCols,
		in.Name, string(in.Placement), in.Sponsor, in.Headline, in.Body, in.CTALabel, in.TargetURL,
		in.Categories, in.Countries, in.Weight, in.StartsAt, in.EndsAt, createdBy)
	a, err := scanAd(row)
	if err != nil {
		return Ad{}, fmt.Errorf("create ad: %w", err)
	}
	return a, nil
}

func (s *PgStore) Update(ctx context.Context, id int64, in Input) (Ad, error) {
	row := s.pool.QueryRow(ctx, `
UPDATE ads SET name = $2, placement = $3, sponsor = $4, headline = $5, body = $6, cta_label = $7,
               target_url = $8, categories = $9, countries = $10, weight = $11,
               starts_at = $12, ends_at = $13, updated_at = now()
WHERE id = $1
RETURNING `+adCols,
		id, in.Name, string(in.Placement), in.Sponsor, in.Headline, in.Body, in.CTALabel, in.TargetURL,
		in.Categories, in.Countries, in.Weight, in.StartsAt, in.EndsAt)
	a, err := scanAd(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ad{}, ErrNotFound
	}
	if err != nil {
		return Ad{}, fmt.Errorf("update ad %d: %w", id, err)
	}
	return a, nil
}

func (s *PgStore) SetStatus(ctx context.Context, id int64, status Status) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE ads SET status = $2, updated_at = now() WHERE id = $1`, id, string(status))
	if err != nil {
		return false, fmt.Errorf("set ad %d status: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}

// liveWhere is "this ad may be shown right now". One predicate, used by both the serving
// query and the click redirect, so an ad cannot be servable but unclickable or the reverse.
const liveWhere = `status = 'active'
  AND (starts_at IS NULL OR starts_at <= $1)
  AND (ends_at IS NULL OR ends_at > $1)`

func (s *PgStore) Candidates(ctx context.Context, p Placement, category string, countries []string, now time.Time) ([]Candidate, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, sponsor, headline, body, cta_label, weight
FROM ads
WHERE `+liveWhere+`
  AND placement = $2
  AND (cardinality(categories) = 0 OR $3 = ANY(categories))
  AND (cardinality(countries) = 0 OR countries && $4::text[])`,
		now, string(p), category, countries)
	if err != nil {
		return nil, fmt.Errorf("ad candidates: %w", err)
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.ID, &c.Sponsor, &c.Headline, &c.Body, &c.CTALabel, &c.Weight); err != nil {
			return nil, fmt.Errorf("scan candidate: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PgStore) JobTargeting(ctx context.Context, slug string) (string, []string, bool, error) {
	var category string
	var countries []string
	err := s.pool.QueryRow(ctx,
		`SELECT category, countries FROM jobs WHERE public_slug = $1 AND NOT is_private`, slug).
		Scan(&category, &countries)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, fmt.Errorf("job targeting: %w", err)
	}
	return category, countries, true, nil
}

func (s *PgStore) LiveTarget(ctx context.Context, id int64, now time.Time) (string, bool, error) {
	var target string
	err := s.pool.QueryRow(ctx,
		`SELECT target_url FROM ads WHERE `+liveWhere+` AND id = $2`, now, id).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("ad target: %w", err)
	}
	return target, true, nil
}

func (s *PgStore) RecordEvent(ctx context.Context, adID int64, kind EventKind, day time.Time, visitor []byte) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO ad_events_daily (ad_id, day, kind, visitor) VALUES ($1, $2, $3, $4)
ON CONFLICT (ad_id, day, kind, visitor) DO UPDATE SET hits = ad_events_daily.hits + 1`,
		adID, day.UTC().Format("2006-01-02"), string(kind), visitor)
	if err != nil {
		return fmt.Errorf("record ad %s: %w", kind, err)
	}
	return nil
}
