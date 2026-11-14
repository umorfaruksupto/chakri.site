# Chakri.site design and implementation notes

## Discovery summary

- The project is an existing production-scale Go 1.27 / Fiber API, PostgreSQL with sqlc, Meilisearch, SvelteKit 3 and Tailwind 4 application. The repository's MIT license permits reuse with its copyright and notice retained.
- The existing ingestion system already provides a shared source registry, hundreds of public ATS/feed adapters, a Postgres board catalog, normalization, idempotent upserts, role deduplication, health/backoff, liveness/expiry, incremental search indexing and run-once workers.
- The existing job discovery interface already provides search, facets, newest-first behavior, detail pages and source/application links. Existing authenticated moderation and submission flows are present.
- Bangladesh is represented in the location dictionaries, but this checkout has no dedicated Bangladesh-portal adapter. No portal is enabled without a source-specific permission review. Existing public ATS adapters remain usable for companies in Bangladesh.
- The upstream system is broader than the requested aggregation engine. Keep its stack and service boundaries; do not add Redis, a scheduler service, or a second job schema.

## Decisions

1. Keep the Go/Postgres/sqlc/Meilisearch/SvelteKit stack and existing ingestion and job models. The requested pipeline maps directly to working code, so replacing it would increase risk and duplicate mature behavior.
2. Keep scheduled ingestion as the existing run-once provider workers coordinated by Postgres. This matches current deployment and health/backoff mechanisms without new infrastructure.
3. Reuse the existing `jobs` identity, source IDs, canonical URL/content fingerprints, soft-close lifecycle and search outbox. New tables are not justified until a concrete missing capability is identified.
4. Do not crawl Bangladesh portals on assumption. Public ATS endpoints and feeds may be used only under their published terms; portals with unclear redistribution or automation rights stay disabled and documented in `COMPLIANCE.md`.
5. Rebrand the visible product to Chakri.site while retaining the upstream MIT license and contributor copyright. Keep upstream module/package identifiers until a full, validated module rename is separately justified; they are internal identifiers, not the product UI.

## Risks and limits

- This fork does not yet have a verified Bangladesh portal source or dedicated Bangladesh-specific source inventory.
- Upstream production deployment configuration and secrets live outside this public repository. A source schedule is only active where the operator deploys its worker schedule.
- A large upstream change surface makes a full automated textual rename unsafe. Visible product identity should be changed surgically; upstream attribution and external marketplace integrations must not be misrepresented as Chakri.site-owned.
- The current fork does not contain the requested crawler administration dashboard (source enable/disable/configuration, run trigger, error logs, and moderation controls for aggregated jobs). The existing public status pages and general moderation queues do not satisfy that requirement.
- No Bangladesh portal terms were reviewed live during this implementation, no portal adapters were added, and no permitted production/staging source crawl was performed.

## Verification approach

Use the repository's existing commands and checks. Do not claim a crawler, schedule, external source, database migration, or deployment works unless it was run against the available local environment and the output was observed. Do not run bulk ingestion against a production database.
