# Chakri.site

Chakri.site is a job discovery platform built from the MIT-licensed
[`strelov1/freehire`](https://github.com/strelov1/freehire) application. The existing
platform includes public ATS/feed ingestion, normalized job storage, deduplication,
job lifecycle handling, full-text/faceted search, and a server-rendered job discovery UI.
Bangladesh-located roles are supported by the existing location and job-search model.

This fork retains the upstream copyright and license notice in [`LICENSE`](LICENSE).
The upstream repository's domains, hosted service, credentials and marketplace accounts
are not part of this fork.

## Stack

- Go and Fiber API; PostgreSQL and sqlc
- Meilisearch for full-text and faceted search
- SvelteKit 3, Svelte 5 and Tailwind 4 web application
- Existing run-once ingestion and indexing workers

## Quick start

Use the existing local development flow:

```bash
cp .env.example .env
make up
curl http://localhost:8080/health
```

The server requires `JWT_SECRET`; optional integrations remain disabled when their
credentials are not configured. See [RUNBOOK.md](RUNBOOK.md) for worker operation and
source compliance requirements.

## Development checks

```bash
go test ./...
go vet ./...
go build ./...
```

The web app and shared design system are separate pnpm packages. Install each package's
dependencies before running its scripts; see `web/package.json` and
`design-system/package.json`.

## Architecture and sources

- [Design and discovery summary](DESIGN.md)
- [Decision log](DECISIONS.md)
- [Source compliance status](COMPLIANCE.md)
- [Runbook](RUNBOOK.md)
- [Upstream architecture](docs/architecture.md)
- [Upstream feature reference](docs/features.md)

The ingestion registry contains many adapters, but an adapter's presence is not blanket
permission to crawl or redistribute its data. Bangladesh portals remain disabled until
their source-specific terms and robots rules are reviewed; see `COMPLIANCE.md`.
