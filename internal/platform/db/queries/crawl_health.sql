-- name: BangladeshCrawlHealth :many
SELECT b.provider, b.board, b.company, b.status,
       h.last_run_at, h.last_success_at, h.last_yield_at,
       COALESCE(h.last_ingested_count, 0)::integer AS last_ingested_count,
       COALESCE(h.consecutive_failures, 0)::integer AS consecutive_failures,
       COALESCE(h.last_error, '')::text AS last_error,
       CASE WHEN h.last_run_at IS NULL THEN 'never_crawled'
            WHEN h.consecutive_failures > 0 THEN 'failed'
            WHEN h.last_run_at < now() - CASE WHEN b.provider IN ('teletalk_portal', 'bd_gov_portal')
                 THEN interval '12 hours' ELSE interval '2 days' END THEN 'stale'
            WHEN h.last_ingested_count = 0 THEN 'empty'
            ELSE 'healthy' END::text AS health
FROM boards b
LEFT JOIN board_health h ON h.provider = b.provider
    AND lower(h.board) = lower(b.board) AND h.region = b.region
WHERE b.provider IN ('company_career_page_crawler', 'teletalk_portal', 'bd_gov_portal', 'brac', 'trakstar', 'pinpoint')
ORDER BY b.provider, b.company, b.board;

-- name: BangladeshStorageBytes :one
SELECT pg_database_size(current_database())::bigint AS database_bytes,
       pg_total_relation_size('jobs')::bigint AS jobs_bytes;
