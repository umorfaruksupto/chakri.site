# Future features

Code parked here is **not built, not routed and not tested**. It was taken out of the live
site so chakri.site stays small and fast while it focuses on one job: helping people in
Bangladesh find every kind of job (private, government, software and everything else).

Nothing in `future/` is imported by `web/` or the Go server. To bring a feature back:

1. `git mv future/web-routes/<name> web/src/routes/<name>`
2. Re-add its link where it used to appear (see "Where it was linked" below).
3. Run `node_modules/.bin/svelte-kit sync`, then `svelte-check` and `vitest run` in `web/`.

The Go API endpoints behind these pages were left in place, so most of them only need the
page back.

## Parked web routes (`future/web-routes/`)

| Folder | What it was | Needs before it returns | Where it was linked |
|---|---|---|---|
| `analytics/` | Catalogue analytics dashboard | Real traffic data (`rollup-stats`) | Header menu |
| `trends/` | Market trends over time | Weeks of crawl history | Header menu |
| `discussions/` | Public discussion threads | Moderation plan | Header menu |
| `open/` | "Open startup" live numbers | Enough data to be worth publishing | Header menu, footer, home and How it works pages |
| `extension/` | Browser extension connect flow | The extension itself (removed from this deployment) | Extension |
| `roast/` | Public CV roast | Paid LLM key | Home |
| `match/` | CV-vs-job match score | Paid LLM key | Job page |
| `semantic-search/` | Meaning-based search page | Embeddings (pgvector) | Search |
| `embeddings/` | Embeddings explorer | pgvector + embedder | - |
| `geo/` | Geography explorer | - | Insights |
| `recruiters/` | Recruiter landing page | Employer accounts | Footer |

`sitemap-insights.xml` is still live because `insights/` still is.

## Still live but not promoted

`insights/`, `tailor/`, `pricing/`, `buddies/`, `mentors/`, `referrals/`, `talent/`,
`mcp/`, `agents/`, `chatgpt/`, `dictionary/`, `for-companies/` stay routed because job
pages, the account area or the CLI page link to them. They are not in the footer or the
header menu (Insights was removed from the footer). Move them here the same way once those
inbound links are cut.

## Kept on purpose

CLI (`/cli`), GitHub stars (`/github-stars`) and the API docs (`/docs`, `/jobs-api`) stay.
The API docs still describe the upstream project and need rewriting for chakri.site.

## Backend

Meilisearch is gone; search runs on Postgres (`internal/search/pgsearch`). The LLM-backed
features (enrichment, embeddings, tailoring, assistant) need `LLM_*` keys that the Render
free plan does not carry.
