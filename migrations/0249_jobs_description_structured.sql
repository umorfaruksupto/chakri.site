-- jobs.description_structured: the posting's description restructured by an LLM into
-- headed sections (summary, responsibilities, requirements, benefits, how to apply),
-- for people to read. The scraped body in jobs.description stays canonical and is what
-- every other consumer (search, derivation, reality signals) keeps reading; this column
-- is a display copy, and the page falls back to the raw body whenever it is empty.
--
-- description_structured_version is the stamp-and-compare half: cmd/structure-descriptions
-- picks the rows whose stamp differs from descstructure.Version, so a prompt change
-- re-queues the catalogue by bumping one constant. 0 means "never structured", and the
-- column is also what the write paths reset to 0 when a posting's description changes, so
-- an edited body is never served beside the structure of the body it replaced.
--
-- The remaining three columns bound spend. A claim stamps attempted_at and counts an
-- attempt BEFORE the model is called (a call may already be billed when a worker dies),
-- which also doubles as the lease an overlapping run honours. attempts_version scopes the
-- attempt count to one prompt version, so a bump gives a posting that exhausted its
-- attempts under the old prompt a fresh budget.
--
-- All five are ADD COLUMN with a constant default or none, which PostgreSQL 11+ stores in
-- the catalogue without rewriting the table.
ALTER TABLE public.jobs
    ADD COLUMN IF NOT EXISTS description_structured jsonb,
    ADD COLUMN IF NOT EXISTS description_structured_version integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS description_structure_attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS description_structure_attempts_version integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS description_structure_attempted_at timestamptz;
