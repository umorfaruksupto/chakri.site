-- name: ClaimDescriptionStructureBatch :many
-- Claim up to batch_size open, canonical postings whose structured description is older than
-- target_version (0 = never made), freshest first, and COUNT one attempt on each before any
-- model call: a worker that dies mid-call may already have been billed, so the attempt is
-- spent at claim time rather than on a result that never arrives.
--
-- The same stamp is the lease: a posting claimed within lease_seconds is skipped by an
-- overlapping run, and one whose worker died becomes claimable again when it lapses, so there is
-- no separate reaper. attempts_version scopes the count to one prompt version, so bumping
-- descstructure.Version gives a posting that exhausted its attempts under the old prompt a
-- fresh budget (the CASE restarts the count at 1 on the first claim under a new version).
--
-- is_private postings are a single user's pasted text and never leave for a model here. The
-- length bound is on the RAW body: the plain text the model reads is always shorter, so this
-- only spares the gateway postings that cannot fit (descstructure refuses them anyway).
WITH claimable AS (
    SELECT j.id
    FROM jobs j
    WHERE j.closed_at IS NULL
      AND j.duplicate_of IS NULL
      AND NOT j.is_private
      AND j.description <> ''
      AND length(j.description) <= sqlc.arg(max_chars)::int
      AND j.description_structured_version < sqlc.arg(target_version)::int
      AND (j.description_structure_attempts_version <> sqlc.arg(target_version)::int
           OR j.description_structure_attempts < sqlc.arg(max_attempts)::int)
      AND (j.description_structure_attempted_at IS NULL
           OR j.description_structure_attempted_at < now() - make_interval(secs => sqlc.arg(lease_seconds)::int))
    ORDER BY COALESCE(j.posted_at, j.created_at) DESC, j.id DESC
    FOR UPDATE OF j SKIP LOCKED
    LIMIT sqlc.arg(batch_size)
)
UPDATE jobs j
SET description_structure_attempted_at = now(),
    description_structure_attempts = CASE
        WHEN j.description_structure_attempts_version = sqlc.arg(target_version)::int
        THEN j.description_structure_attempts + 1 ELSE 1 END,
    description_structure_attempts_version = sqlc.arg(target_version)::int
FROM claimable c
WHERE j.id = c.id
RETURNING j.id, j.title, j.company, j.description;

-- name: CompleteDescriptionStructure :execrows
-- Store a structured description and stamp it, only if the posting still carries the exact
-- description the model read. An ingest that edited the body meanwhile has reset the stamp to 0
-- (see UpsertJob), and writing the result then would serve a structure of text that no longer
-- exists. Zero rows means the result was discarded and the posting stays queued.
UPDATE jobs
SET description_structured = sqlc.arg(structured)::jsonb,
    description_structured_version = sqlc.arg(target_version)::int,
    description_structure_attempts = 0,
    description_structure_attempted_at = NULL
WHERE id = sqlc.arg(id)
  AND description = sqlc.arg(source_description)
  AND description_structured_version < sqlc.arg(target_version)::int;

-- name: RefundDescriptionStructureAttempt :exec
-- Give back the attempt a claim counted, for a failure the posting did not cause (a gateway
-- error, a timeout). The lease stamp is kept on purpose: clearing it would hand the same
-- posting straight back to the next wave of a run that is talking to a dead gateway.
UPDATE jobs
SET description_structure_attempts = GREATEST(description_structure_attempts - 1, 0)
WHERE id = sqlc.arg(id);

-- name: DescriptionStructureBacklog :one
-- How many postings the next runs still have to restructure for target_version, for the run's
-- closing log line. Counts the same population the claim draws on, minus the exhausted ones.
SELECT count(*)::bigint
FROM jobs j
WHERE j.closed_at IS NULL
  AND j.duplicate_of IS NULL
  AND NOT j.is_private
  AND j.description <> ''
  AND length(j.description) <= sqlc.arg(max_chars)::int
  AND j.description_structured_version < sqlc.arg(target_version)::int
  AND (j.description_structure_attempts_version <> sqlc.arg(target_version)::int
       OR j.description_structure_attempts < sqlc.arg(max_attempts)::int);
