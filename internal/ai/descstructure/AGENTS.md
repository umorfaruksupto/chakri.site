# Description structuring conventions

## Scope
Restructures a scraped job description into headed sections for people to read, with an LLM
that is only allowed to typeset. `cmd/structure-descriptions` is the worker; `internal/job/jobview`
serves the result; `web/` renders it.

## Always true
- **The model restructures, never authors.** `Structured.Validate(source)` is the guard, not the
  prompt: every item's words must occur in the source (`minGroundedShare`), every number, URL and
  email in the output must occur in it, the output may not pad (`maxGrowth`) or drop most of the
  posting (`minCoverage`). A rejection leaves the posting on its raw body. Loosen these only
  against measured false rejections — they are what stops an invented duty or a wrong email
  reaching a page a candidate acts on.
- **`jobs.description` stays canonical.** `jobs.description_structured` is a display copy; search,
  derivation and reality signals keep reading the raw body, and the page falls back to it.
- **The queue is the stamp on `jobs`, not an outbox.** A posting is queued while
  `description_structured_version < descstructure.Version`; bumping `Version` re-queues the whole
  catalogue, and the backlog of the existing catalogue drains the same way (`STRUCTURE_MAX_PER_RUN`
  at a time, freshest first). No separate backfill command exists because none is needed.
- **A changed body resets the stamp to 0** in every query that writes `jobs.description`
  (`UpsertJob`, the manual upsert/update paths), so a structure is never served beside the text it
  was not made from, and the write-back (`CompleteDescriptionStructure`) only applies while the
  description still equals the one the model read. A new description writer must do the same.
- **Spend is bounded three ways.** `STRUCTURE_MAX_PER_RUN` caps claims (hence model calls) per run;
  a claim counts an attempt BEFORE the call (`STRUCTURE_MAX_ATTEMPTS`, scoped to the prompt version
  so a bump gives a fresh budget); and `STRUCTURE_UPSTREAM_BREAKER` consecutive gateway failures stop
  the run. A failure that is not the posting's (`PostingAtFault`) refunds its attempt, so an outage
  costs nothing permanent — the lesson `internal/ai/enrich/AGENTS.md` records for dead letters.
- **Private postings are never sent** (`is_private`), and a body too long to fit the model whole is
  refused rather than truncated: a page that silently loses the end of a posting loses how to apply.
- Model and endpoint are configuration: `LLM_BASE_URL`/`LLM_API_KEY`/`LLM_MODEL`, with
  `STRUCTURE_MODEL` pointing this worker at a stronger model than enrichment uses.
- Rendered as text only on the page. The model's output is never `{@html}`.
