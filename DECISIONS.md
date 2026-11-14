# Decisions

## Reuse upstream aggregation platform

- **Decision:** Build Chakri.site from the existing MIT-licensed `strelov1/freehire` application already checked out here.
- **Alternatives:** Rebuild the aggregation pipeline or introduce a second service and job schema.
- **Reason:** The repository already contains the requested adapter registry, normalization, deduplication, lifecycle, search and job UI. Reuse preserves its tested integration and avoids competing schemas/services.

## Bangladesh source enablement

- **Decision:** Do not enable Bangladesh job portals until their current terms and robots rules clearly permit automated access and redistribution.
- **Alternatives:** Add adapters based on public visibility alone.
- **Reason:** Publicly readable pages do not establish permission to crawl or republish. Existing public ATS endpoints can still supply Bangladesh-located jobs.

## Product naming

- **Decision:** Use Chakri.site in visible product branding and retain the upstream license/copyright notices.
- **Alternatives:** Replace the entire upstream history and every internal identifier in one bulk rename.
- **Reason:** Internal module names and marketplace links are coupled to upstream build/deployment integrations; broad replacement could break consumers and falsely imply ownership of upstream accounts.

## Crawl console is source-level, driven through the existing scheduler

- **Decision:** Add `internal/ingest/crawladmin` and a moderator-only "Crawl sources" tab. A manual crawl makes the provider's run state due; it never launches a process.
- **Alternatives:** A new admin role and separate admin app; a direct "run now" endpoint that spawns `cmd/ingest`; new `crawl_runs`/`crawl_errors` tables.
- **Reason:** The repo already has a `moderator` role and a tabbed moderation page. The scheduler's claim is what stops two runs crawling one provider, so a second launch path would reintroduce the race. `board_health`, `ingest_run_state` and `ingest_schedule` already hold last success/failure/exit code, so new tables would duplicate state. Per-run history is therefore limited to the latest outcome per board and per shard.
- **SQL:** written as plain pgx in the new package, not sqlc, because `sqlc` is not available in this environment and the generated `internal/platform/db` must not be hand-edited.

## Job-level hide/approve/reject deferred

- **Decision:** Not implemented. Source-level disable and board retire are the available levers.
- **Alternatives:** Reuse `jobs.is_private` as a hide flag.
- **Reason:** `is_private` means "visible to its creator" and the search outbox queries skip private rows, so a hidden aggregated job would stay in the index. A correct hide needs a new column, the search-withheld predicate, the outbox queries and a reindex path, all of which need a real Postgres to verify.

## Daily-rotating first-party counting, not a new analytics service

- **Decision:** Count visitors and Apply clicks in two small Postgres tables, keyed by an HMAC of day|ip|user-agent. Report "daily unique visitors" and say totals are daily uniques added up.
- **Alternatives:** Read GA4/PostHog; a persistent cookie or fingerprint for true cross-day uniques; log parsing for everything.
- **Reason:** GA/PostHog load only after consent and miss most visitors (the repo's own notes put GA at roughly a third of sign-ups). A persistent identifier would need a consent banner decision and is exactly the profile the privacy page promises not to build. A daily hash is cookieless, cannot be reversed to an address, and bounds storage to visitors x days. Job page views still come from the log rollup, which is already bot-filtered.

## Ads are text-only, served through a click redirect

- **Decision:** Ads hold sponsor/headline/body/button text and an https URL. The page renders them as text and links to `/api/v1/ads/:id/click`, which redirects to the stored URL.
- **Alternatives:** Allow an image URL or HTML snippet; embed an ad network tag.
- **Reason:** The CSP `img-src` allowlist and script policy are what stop a model-written or attacker-written string becoming a request or script. HTML/ad-network tags would need `script-src` widened. A server-side redirect also makes clicks countable and means the destination cannot be chosen by a query param.

## Operator consoles admit moderator and admin

- **Decision:** Added `auth.RequireAnyRole` and gate the ads/traffic routes with it. `RequireRole` is now a one-role wrapper over it.
- **Reason:** `RequireRole` matched one role exactly, so an `admin` could not use a `moderator` route. The crawl console is still moderator-only; widening it is a one-line change to its gate if admins should run it.

## Company career page crawler is robots-aware and seeded as `pending`

- **Decision:** Added the `company_career_page_crawler` provider (`internal/ingest/sources/companycareerpage.go`) and `cmd/seed-career-pages` with 824 Bangladesh company and portal targets across software, commerce, banks and finance, government, universities and colleges, NGOs, pharma, health, energy, telecom and industry. Every row carries a sector from a closed list (a test enforces it), so `--category=university` and the like load one sector at a time. A row can name a company's website or a supported ATS board; the generic crawler finds the listing, reads JSON-LD or plain vacancy pages, and obeys robots.txt (including Crawl-delay, capped at 10s).
- **Alternatives:** Per-company scraping rules; scraping Bangladesh job portals; marking seeded rows `active`.
- **Reason:** Company sites are the employer's own publication, unlike the portals DECISIONS.md holds back, but robots.txt is still honoured. The seed mixes hand-compiled candidates with employer pages found through circulars; rows load `pending` and the pipeline promotes a board only after a crawl completes cleanly, which makes wrong or JavaScript-only sites visible instead of looking proven. A page that fronts a supported ATS is represented by that provider's board so the dedicated adapter reads its public API.
- **Sitemap fallback and country filter:** A site whose pages yield no listing is read through the sitemaps its robots.txt declares (else `/sitemap.xml`), job-ish sub-sitemaps first, at most four documents, skipping entries last modified over 180 days ago and entries robots.txt closes. A posting whose structured country or location line names a country other than the board's (Bangladesh unless the board says otherwise) is dropped, because several software houses publish their Japan and Europe vacancies on the same page.
- **Limits:** No JavaScript rendering (route those through the Scrapling tier), and plain-page extraction is heuristic (a page needs two vacancy cues such as requirements/deadline to count). A PDF circular is read from its link text only, and only when that names this year or the next.

## Government coverage comes from the agencies' portals, not from a portal of portals

- **Decision:** Added `teletalk_portal`, one board per `<agency>.teletalk.com.bd`, yielding one posting per post. New portals are found by `cmd/discover-bd-boards`, which reads recent circulars on bdgovtjob.net for their links only.
- **Alternatives:** Alljobs by Teletalk's public JSON list, which is one request and strictly better data; the `bdgovtjob` adapter as written.
- **Reason:** Both alternatives' terms bar reuse without permission (COMPLIANCE.md), and this project does not enable a source on public visibility alone. The agency portals are the government's own notices. If Alljobs grants written consent, an adapter over its list replaces most of this.

## Low-skill posts stay out, per post

- **Decision:** The deny-list of `docs/bangladesh-sources.md` section 1.1 applies to every Bangladesh adapter, per post where a source gives posts.
- **Reason:** It is the product rule already written down: the clients are professionals. It is one predicate (`bdLowSkillTitle`), so widening the catalogue later is a one-line change.

## Legacy TLS is allowed per crawl step, not per application

- **Decision:** `GODEBUG=tlssha1=1` is set on the workflow steps that crawl Bangladeshi sites and nowhere else.
- **Alternatives:** `//go:debug` in `cmd/ingest`, which would apply to every provider; `InsecureSkipVerify`, which is refused outright; leaving these portals out.
- **Reason:** 57 of 98 portals sign their TLS 1.2 handshake with SHA-1, which Go refuses by default. Their certificates are valid and are still verified. The pages are public and read with no credential, so the exposure is a forged public page, and a step's environment keeps that exposure off everything else. An ordinary certificate failure falls back to plain HTTP for the same reason, never to skipping verification.

## Government websites are read through the national portal's own lists

- **Decision:** Added `bd_gov_portal` (`internal/ingest/sources/bdgovportal.go`): one board per public body's `<body>.gov.bd` site, reading `/pages/jobs` and `/pages/notices`, one posting per circular. 223 sites are seeded as `govt-site`, each checked for the portal template on 2026-11-13.
- **Alternatives:** Crawling these sites with the career page crawler (it finds no careers link on them and its vacancy-page heuristics do not fit a notice table); a portal-wide search or office directory (none is public); reading Bangla PDFs as text anyway.
- **Reason:** Every ministry, directorate and district office shares one server-rendered template, so one small adapter reads all of them exactly. The lists hold far more aftermath than vacancies, so the title rules are the adapter. Bangla PDF text is shown only when it extracts correctly, because a description with broken conjuncts reads as broken data; those circulars carry the title and the official PDF link until the AI phase can read them.
- **Limits:** Only the latest ten rows of each list are visible, which a six-hourly crawl keeps up with. One circular is one posting: the posts inside a PDF are not split out the way `teletalk_portal` splits them, though most of these bodies also open a Teletalk portal for the same recruitment, where they are.
