# Operations runbook

## Local setup

1. Copy `.env.example` to `.env` and set `JWT_SECRET` to a local-only random value.
2. Start the stack with `make up` and confirm `curl http://localhost:8080/health` succeeds.
3. Apply pending migrations with `go run ./cmd/migrate` when working against an existing database.

Never point development ingestion or tests at production data. Keep credentials in the
existing environment/secrets mechanism; do not commit `.env` files.

## Ingestion and indexing

The existing worker model is run-once-and-exit. The operator's scheduler launches
`cmd/ingest-scheduler` and provider-specific `cmd/ingest <provider>` workers according to
the deployed schedule. Follow the root `AGENTS.md` worker notes: the provider argument is
a registry/catalog key, not a path. A provider with no active board rows has nothing to
crawl. Provider health and crawl outcomes are recorded in Postgres and surfaced by the
status endpoints.

After ingest, the existing outbox workers update derived data and search. Typical local
commands are:

```bash
go run ./cmd/ingest greenhouse
go run ./cmd/search-drain
go run ./cmd/reindex
```

Run these only against a local or staging database. A full reindex is not necessary for
every crawl; the search drain handles incremental writes.

## Adding a source

1. Review the source's current terms of service, robots rules and API terms. Record the
   date and result in `COMPLIANCE.md`.
2. Prefer an official public API, ATS endpoint or feed. Never bypass authentication,
   CAPTCHA, paywalls or bot protections.
3. If permission is clear, implement the existing `internal/ingest/sources.Source`
   contract and register it in `sources.All`; add fixture-backed tests following the
   package conventions.
4. Add boards through `cmd/add-board` and verify one conservative crawl against staging.
5. Confirm idempotent re-crawl, health reporting, lifecycle behavior and indexing before
   enabling the source's production schedule.

## Bangladesh coverage

The location model supports Bangladesh, and public ATS boards can contain Bangladesh
jobs. Bangladesh job portals are not enabled in this fork until their individual terms
and robots rules clearly permit automated access and redistribution. See
`COMPLIANCE.md`.

## Crawl console

Moderators get a **Crawl sources** tab on `/moderation`. It shows fleet totals, every
provider's rolled-up health (healthy / degraded / failing / unknown), the latest crawl
errors, and three switches: **Crawl now**, **Disable** (a written reason is required) and
**Enable**. The API behind it is `/api/v1/admin/crawl/*` (`overview`, `providers`,
`errors`, `boards`, `POST providers/:p/trigger`, `PATCH providers/:p`,
`POST boards/:id/retire`), all behind the cookie session and the `moderator` role, with
no API-key access. Every write is logged with the acting user id.

- *Crawl now* does not launch anything itself. It sets the provider's unclaimed
  `ingest_run_state.next_due_at` to now, and the scheduler (`cmd/ingest-scheduler`, which
  claims runs exactly once) starts it on its next tick. A provider that is disabled,
  not managed, or has no live board has no run state and answers 409.
- *Disable* writes `ingest_schedule.enabled=false` plus the reason. Already-stored
  postings stay until the normal expiry rules (see `docs/agents/job-lifecycle.md`) close
  them.
- Health comes from `board_health`: a board is *failing* at 5 consecutive failures or
  while in cooldown, *degraded* at 1-4. A provider is *failing* only when no reporting
  board is clean. A provider no crawl has reported on is *unknown*, never healthy.

Not in the console: per-job hide/approve/reject of aggregated postings. See
`DECISIONS.md` for why. Moderators can still create and edit hand-curated vacancies.

## Traffic and ads

`/admin` ("Traffic & ads" in the account menu) is open to the `moderator` and `admin` roles.
It reports daily unique visitors, job page views, Apply clicks (external and on-site) and
the most-applied jobs, and manages the ads shown on job pages.

**Turn counting on:** set `STATS_SALT` (16+ characters, `openssl rand -hex 32`) in the
server environment, keep it stable, and restart. Unset, nothing is recorded and the page
says so. Apply the migration first: `0246_ads_and_traffic.sql` (rollback in
`deploy/rollback/`), then run `make sqlc` so `internal/platform/db/models.go` picks up the
three new tables.

- **What "unique visitor" means.** A visitor is a hash of day + address + browser, keyed
  with `STATS_SALT`. It changes every UTC day, so a returning person counts once per day
  and the range total is *daily uniques added up*, never distinct people. No address is
  stored. Crawlers, empty user agents, and visitors sending Do Not Track / Global Privacy
  Control are not counted.
- **Job page views** come from the existing access-log rollup (`job_daily_views`), not the
  new beacon, so they trail real time by the log rotation.
- **Ads** are text only (sponsor, headline, body, button) with an https destination. A new
  ad is a draft; Activate makes it live inside its optional start/end window. Optional
  category and country targeting matches the job being viewed. Several live ads in one
  placement rotate by weight. The page only ever receives `/api/v1/ads/:id/click`, which
  counts the click and redirects to the stored URL.
- **Why no images:** an ad image would load from the advertiser's host, and the site's
  `img-src` policy is a deliberate allowlist. Widening it for ads weakens a security
  control; add images only through a proxy or upload path that keeps that policy intact.
- **Retention:** `ad_events_daily` and `traffic_events_daily` hold one row per visitor per
  day and are not pruned automatically. Delete old days by hand
  (`DELETE ... WHERE day < now() - interval '180 days'`) until a worker exists.

## Verification

Use the commands in root `AGENTS.md`, including Go tests, vet, build, SQL checks and the
web package's own checks. Integration tests that require a database or Docker should only
run when their documented local test environment is available. Record the exact command
and observed result; do not report a source or scheduled crawl as verified unless it was
actually run against a permitted source.
