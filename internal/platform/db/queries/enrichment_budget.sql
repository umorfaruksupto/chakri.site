-- name: EnsureEnrichmentBudget :exec
INSERT INTO enrichment_daily_budget (day)
VALUES ((now() AT TIME ZONE 'Asia/Dhaka')::date)
ON CONFLICT (day) DO NOTHING;

-- name: LockEnrichmentBudget :one
SELECT day, reserved FROM enrichment_daily_budget
WHERE day = (now() AT TIME ZONE 'Asia/Dhaka')::date
FOR UPDATE;

-- name: ReserveEnrichmentBudget :exec
UPDATE enrichment_daily_budget
SET reserved = reserved + sqlc.arg(amount)::integer
WHERE day = sqlc.arg(day)::date;

-- name: GetStoredJobCountries :one
SELECT countries FROM jobs WHERE source = $1 AND external_id = $2;
