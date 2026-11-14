# Bangladesh job sources (chakri.site)

## Local daily operation (2026-11-14)

The local Windows deployment runs `Chakri-Daily` at 08:30 Bangladesh time and
`Chakri-Drain` every two minutes. It requires the computer to be on and the user
signed in. The runner is `.local/run-chakri.ps1`; logs are under
`.local/runtime-logs/`. Supabase's session pool permits 15 clients here, so each
local process is capped at four database connections through `pool_max_conns`.

Discovery reads up to 20 pages of recent circular links and both UGC registers.
Candidates enter the database as pending; a discovered address is not proof of
an open vacancy. The employer exclusion registry still applies. BRAC and the
reviewed bank, NGO and university pages run before the broad government and
company sweeps. The company sweep rotates by oldest crawl, so interrupted runs
do not repeatedly start at the same employer. Company counts are reconciled and
search is drained between stages. Ingest also expires source-stated deadlines,
using the existing atomic search-deletion queue.

Scheduled ingestion passes `--ignore-quiet`: an unchanged healthy board is still
checked on the next daily run instead of waiting out the default quiet backoff
of up to 72 hours. Failure cooldowns and source rate limits still apply.

The local Meilisearch instance must have `editDocumentsByFunction` enabled through
`PATCH /experimental-features`, and `is_closed` / `is_duplicate` must be filterable.
The removal worker marks archived documents instead of deleting their content.
Without that engine feature, removals retry while stale vacancies remain visible.
This setting was enabled and the outstanding removals replayed on 2026-11-14.

Verified first-party extraction improvements:

- [BRAC](https://careers.brac.net/jobs): its unauthenticated feed supplies current
  roles and deadlines; application URLs use `/jobs/`, not the retired `/job/` path.
- [University of Dhaka](https://jobs.du.ac.bd/): dated listing cards identify open
  posts before any detail or PDF request. Closed archive entries are skipped.
  Official PDF attachments use the installed local Bangla/English OCR tools.
- [NCC Bank](https://www.nccbank.com.bd/Career): title and deadline come from each
  bank-owned job card, including cards whose link says only “Apply now”. External
  application links are stored for the visitor; their destination is not crawled.
- [Modhumoti Bank](https://career.modhumotibank.net/): the bank's public job-card
  endpoint supplies descriptions without browser rendering or authentication.
- [POPI](https://popibd.org/career): dated table rows identify circular PDFs even
  when the download label and filename do not name the role or year.

No paid search, language-model, proxy, or OCR API is required by this daily flow.
Network failures remain recorded as failed crawls, not fabricated vacancies.

Status: **source registry; section 7 holds what is built and measured.** Sections 2 to 5 are the original plan, and COMPLIANCE.md overrides them where they differ.
Checked 2026-11-08. Every row says whether it was *verified* (opened or fetched on that date) or only
*reported* (named by a search result or a third-party page, not yet opened). Reported rows are leads,
not facts — verify each before it gets an adapter.

Companion rules: [COMPLIANCE.md](../COMPLIANCE.md) (a source stays off until its robots rules and terms
are read) and [DECISIONS.md](../DECISIONS.md) ("Bangladesh source enablement").

## 1. Scope

The public catalogue is Bangladesh-only. Search, facet counts and recommendations enforce
that market independently of URL filters. Company browsing focuses on local employers. The employer exclusion registry under
`internal/ingest/sources/bangladesh-excluded-employers.txt` also excludes listed
multinationals' Bangladesh subsidiaries. It is shared by source registration and ingestion
to prevent retired employers from returning through discovery or another board. The interface mixes Bangla navigation and search guidance with English
job titles and technical terms. Country pickers, overseas investor collections and global
remote controls are not offered. Run `recount-companies` after ingestion to refresh the
company directory's country tags and visible job counts.


chakri.site is for **jobs in Bangladesh, mostly engineering**. Foreign or remote-worldwide jobs are a
different product: that crawler lives apart, under its own name (`jobhub.si`), with its own provider
namespace and its own index, so a Bangladeshi visitor never sees it and it never dilutes this one.

Sectors we cover, in the order the product cares about:

1. **Software / IT industry** — product companies, software houses, IT-enabled services, fintech.
2. **Engineering outside software** — electrical, civil, mechanical, chemical, textile, telecom
   (power utilities, telcos, manufacturers, pharma plants, construction groups).
3. **Banks and financial institutions** — IT, risk, data, and officer-grade roles.
4. **Government and public bodies** — ministries, authorities, public universities, state utilities.
5. **NGOs and development organisations.**
6. **Pharmaceuticals.**
7. **Large groups of companies** (conglomerates) — only their professional and engineering roles.

### 1.1 What is out

Our clients are professionals. A posting is dropped, not ranked low, when its title is one of:

| Dropped (English) | Dropped (Bangla) |
| --- | --- |
| cleaner, sweeper, peon, office assistant, MLSS | পরিচ্ছন্নতাকর্মী, ঝাড়ুদার, পিয়ন, অফিস সহায়ক, এমএলএসএস |
| guard, security guard, ansar, watchman | নিরাপত্তা প্রহরী, গার্ড, আনসার, দারোয়ান |
| driver, helper, cook, bearer | ড্রাইভার, চালক, হেলপার, বাবুর্চি, বেয়ারা |
| labourer, loader, operator (unskilled), tailor, sewing operator | শ্রমিক, লোডার, দর্জি, সেলাই অপারেটর |
| delivery rider, sales boy | ডেলিভারি রাইডার, সেলসবয় |

This is a **title deny-list plus an allow-list by category**, not a keyword filter on the body. Rules:

- Allow by the existing category/specialization dictionaries (`internal/dict/classify`), then deny by
  the table above. A title that matches neither is held for review, never published by default.
- Government circulars are the hard case: one circular often lists 40 posts, a mix of engineer
  and MLSS posts. Split by post; keep the engineering/officer posts and drop the rest. A circular where
  no post survives is not published.
- Bangla numerals (০–৯) and Bangla month names appear in dates, salary grades and post counts. Parse
  them; do not assume ASCII digits.

## 2. Source tiers and the one rule that decides them

**A job is only as good as its apply link.** Tiers are ordered by how close the link is to the employer.

| Tier | What it is | Apply link | Use |
| --- | --- | --- | --- |
| **A. Employer-owned** | The company's or ministry's own careers page, or the ATS it hosts there | Direct, real | Preferred. Crawl it. |
| **B. Official government portal** | Teletalk application sites, BPSC, ministry/authority sites | Direct, real | Crawl; the circular is authoritative. |
| **C. Aggregator** | A site that re-posts circulars (bdgovtjob.net and the like) | **Not reliable** | **Discovery only.** Find the employer, then go to tier A/B. |
| **D. Large portal** | bdjobs.com and similar | Their own apply flow | **Not crawled** (see 4.2). |

### 2.1 What an aggregator post contains (verified on bdgovtjob.net)

An early check of three posts found no apply link, and that was too small a sample. Re-checked
2026-11-08 over the 40 newest posts through the REST API: **39 of 40 name an outside link** in the
body, and the one without is a walk-in circular (Jamuna Group: "direct interview", no portal).
What the links are, from that sample: Teletalk portals (`fri.teletalk.com.bd`, `tax17.teletalk.com.bd`),
university recruitment sites (`career.duetbd.org`, `jobs.du.ac.bd`, `jobs.juniv.edu`), the employer's
homepage, circular PDFs on government file hosts, and employer circular pages hosted on bdjobs
(`hotjobs1.bdjobs.com/...`). Every post also carries Facebook, Telegram and WhatsApp links of the
site itself, which are never application pages.

So the rule is: **the visitor's Apply button leaves for the employer**, using the best link in
the post (ranked: Teletalk portal, a careers/recruitment/apply URL, a bdjobs-hosted circular page,
other deep link, the employer's homepage, a circular PDF), and only when the post names none does
it fall back to the post itself. A walk-in circular is the case for that fallback.

The rest of a post is SEO prose around a **summary table** of labelled rows (employer, location,
vacancies, qualification, salary, last date, application method), which is the structured data we
read. The circular itself is an image.

What bdgovtjob.net offers technically (verified): WordPress, public REST (`/wp-json/wp/v2/posts`,
JSON with title/date/categories/slug), RSS (`/feed/`), a sitemap index, and a `robots.txt` that
disallows only `/wp-admin/`. Its terms of use were **not reviewed**, so under
[COMPLIANCE.md](../COMPLIANCE.md) it stays off until they are. The adapter in section 6 is built but **not scheduled** until the terms are read.

## 3. Registry

### 3.1 Verified on 2026-11-08

| Source | Tier | What we saw |
| --- | --- | --- |
| bdgovtjob.net | C | See 2.1. Robots allow. Terms unreviewed. |
| careers.brac.net | A (NGO) | Loads; "Search jobs" entry point; BRAC says applications go only through this portal (reported by a third party). Job listing endpoint not yet inspected. |
| careers.pathao.com | A (software/fintech) | Loads; lists jobs with a "More Details" link each and an "Apply Here" form. Mixes operations roles (drop) with engineering (keep). Older URLs seen as `career.pathao.com/?p=<id>` — a WordPress-style CMS. Listing endpoint not yet inspected. |
| bdjobs.com | D | `robots.txt` is readable and, for every agent not named (Googlebot, Bingbot, Slurp, LinkedInBot, Facebot…), says `Disallow: /`. **Not crawled.** |
| skill.jobs | D | `robots.txt` readable; it states content-signal terms ("as a condition of accessing this website you agree…"). Read the full terms before any use; off until then. |

### 3.2 Government portals (reported, verify each)

Application sites follow the pattern `<agency>.teletalk.com.bd`; each is opened for a circular's
window and then goes dark, so they are poor long-lived crawl targets. The durable pages are the
agency's own notices page. Reported by search results:

- **BPSC** — application `bpsc.teletalk.com.bd`; notices `www.bpsc.gov.bd`. (BCS and non-cadre.)
- Teletalk subdomains reported for: ICT Division (`ictd`), Cabinet Division (`cabinet`), Supreme Court
  (`supremecourt`), Planning Commission DPP (`dpp`), Establishment Division (`skh`), BPDB (`bpdb`),
  DTCA (`dtca`), GTCL (`gtcl`), BITAC (`bitac`), NTMC (`ntmc`), DMTCL (`dmtcl`), tax zones (`tax12`,
  `ctax6`), MOCHTA (`mochta`), Handloom Board (`bhb`), NTRCA (`ntrca`).
- Engineering-heavy public bodies to add (names only, URLs to find): BPDB, DESCO, DPDC, NESCO, WZPDCL,
  PGCB, REB and the Palli Bidyut Samitis, Titas/Petrobangla group, BTCL, BTRC, BCC, BHTPA (Hi-Tech
  Park), a2i, Bangladesh Railway, BIWTA, CAAB, Roads and Highways Dept, LGED, PWD, WASA (Dhaka,
  Chattogram), BUET/DUET/RUET/KUET/CUET and other public universities, Bangladesh Bank, NBR.

### 3.3 Software and IT (employer pages; URLs to verify)

Companies named in roundups as large Bangladeshi software/IT employers. Careers URLs are **not yet
verified** — do not guess them; find each on the company's own site.

Brain Station 23, BJIT, Cefalo, Therap (BD), Enosis Solutions, Selise, AKIJ iBOS, Pathao (verified
above), bKash, Nagad, ShopUp, Chaldal, Shohoz, ShareTrip, Tiger IT, Datasoft, Dhaka-based offices of
foreign software firms (Kaz Software, Vivasoft, Ollyo, Nascenia, Cloudly, REVE Systems, Dream71,
Hishab, Poridhi, Tigerhall, Grameenphone Digital, Robi Axiata, Banglalink, Teletalk itself).

### 3.4 Banks

Bangladesh Bank and the state-owned commercial banks (Sonali, Janata, Agrani, Rupali, BASIC, BDBL),
plus private banks: Dutch-Bangla (`app.dutchbanglabank.com/Online_Job`, reported), BRAC Bank, City,
Eastern, Prime, Islami, Mutual Trust, Standard Chartered BD, HSBC BD, Midland, Jamuna, Bank Asia,
Southeast, UCB, NCC, Pubali, Uttara, One. Most post circulars as newspaper ads plus an online form;
ATS vendor per bank unknown.

### 3.5 NGOs and development

BRAC / BRAC International (verified above), Grameen group, ASA, Save the Children, Plan, World Vision,
icddr,b, Oxfam, Care Bangladesh, WaterAid, UN agencies (UNDP, UNICEF, WFP) and development banks
(World Bank, ADB, AIIB) hiring in Dhaka. ReliefWeb carries many NGO/UN posts with a public API —
a candidate source that avoids scraping, to be checked for terms and an app name.

### 3.6 Pharmaceuticals

Square Pharmaceuticals, Beximco Pharma, Incepta, Renata, ACI, Eskayef, Opsonin, Beacon, Aristopharma,
Sk+f, Radiant, Healthcare Pharmaceuticals, Navana. Keep chemical, mechanical, electrical, IT and
quality engineering posts; drop sales-promotion and medical-representative posts unless the product
decides otherwise.

### 3.7 Groups of companies

BEXIMCO, Square, Bashundhara, Walton (large engineering hirer), ACI, PRAN-RFL, Akij, Meghna,
Jamuna (verified on bdgovtjob: `jamunagroup.com.bd`), Summit, Partex, Transcom, City, Navana, BSRM,
Rahimafrooz, Aamra, Unilever BD, British American Tobacco BD, Nestlé BD, Grameenphone, Robi, Banglalink.

## 4. How this fits the codebase

### 4.1 What already exists

- The pipeline, deduplication, lifecycle, search and UI are inherited from upstream and can be reused.
- Adapters live in `internal/ingest/sources` and are registered in a provider registry; boards (one
  company on one ATS) are rows in the `boards` table, added through `cmd/add-board`.
  See [internal/ingest/boardcatalog/AGENTS.md](../internal/ingest/boardcatalog/AGENTS.md).
- Location parsing already knows Bangladesh (`bd`) — `internal/dict/location`.
- A source-level crawl console and a scheduler already exist (see DECISIONS.md).

### 4.2 What does not fit and must be decided before building

1. **Employer careers pages that use a generic ATS** (Greenhouse, Lever, Workable, Recruitee, Ashby…)
   need only a board row, no code. First step of the next phase is to find which BD companies use
   one. None was found for the companies searched (Pathao uses its own site).
2. **Custom careers pages** (Pathao, BRAC, most banks) need either a small per-site adapter or a
   generic "career page" adapter driven by CSS selectors. Per-site adapters are cheap to write and
   brittle; the generic one is the idea to prototype first. **Not decided.**
3. **Government circulars** are PDFs or images in most cases. Extracting post lists needs OCR or
   a human step. Plan: a moderator queue fed by tier-C leads and tier-B notices pages, with a
   structured form (employer, posts, qualification, deadline, official link). Fully automatic
   extraction is not a goal for the first release.
4. **Closing.** Government circulars carry a deadline; the job must close on it, not on "unseen".
5. **Restricting the catalogue to Bangladesh.** The inherited crawl list is global. For chakri.site
   the global providers need to be disabled (or the index filtered to country `bd`) once the BD
   sources carry enough volume to stand alone. Foreign jobs go to `jobhub.si`.
6. **bdjobs.com** cannot be crawled. If that portal matters to clients, the route is an agreement
   with them, not scraping.

### 4.3 Compliance rules for every Bangladesh adapter

- Read robots and terms first; record the date in COMPLIANCE.md. Off until recorded.
- Identify the crawler honestly, rate-limit hard (one request in flight per host), honour `Crawl-delay`.
- Store the official apply URL, employer, deadline and source circular text. Keep the original separate from generated summaries; always link back to the official circular.
- No logins, CAPTCHAs, or bot-protection workarounds.

## 5. Original rollout plan (superseded by section 8)

1. Verify the careers URL, robots rules and ATS of each company in 3.3–3.7, starting with software
   and engineering; record them in this file as "verified <date>".
2. Review bdgovtjob.net's terms; if acceptable, build the lead reader (title, date, category only).
3. Prototype the generic career-page adapter on careers.pathao.com and careers.brac.net.
4. Add the title deny-list and the Bangladesh scope to the pipeline's admission step, with tests in
   Bangla and English.
5. Stand up the moderator queue for government circulars.
6. Only then schedule anything.

## 6. The bdgovtjob crawler (built)

Code: `internal/ingest/sources/bdgovtjob.go`, provider key `bdgovtjob`, tests in `bdgovtjob_test.go`.

- **Reads** the site's WordPress REST API (`/wp-json/wp/v2/posts`, 50 per page, at most 8 pages,
  stopping once a page is older than 60 days). No HTML scraping of rendered pages.
- **One job per circular.** A circular can list dozens of positions for one employer; splitting
  them needs the position table, which is an image or free text on most posts. Enrichment (below)
  is the place to extract positions.
- **Skips** posts in result, notice, admit-card, exam-date, assignment and career-tip categories, posts in no hiring
  category, posts with no employer, and circulars whose last date has passed.
- **Fields:** employer, location, last date (Bangla digits and month names parsed, deadline is the
  end of that day in Bangladesh time), posted date, country `bd`, description pruned of ratings, FAQ,
  related-post and circular-image sections.
- **Category:** a circular is a bundle, so the adapter sets one from the body — software terms give
  `software_engineering`, engineer terms `engineering_design`, bank circulars `finance`, the rest
  `administration` — because a post with no category is withheld from search. This is a hint,
  not a verdict; the deny-list of section 1.1 still has to be applied per position.
- **Rewriting.** The site's own prose is long and promotional. The repo's enrichment step (needs
  `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL`) is the rewrite point; it only runs on postings
  flagged technical (`software_engineering`), by design, to bound cost. Rewriting every circular
  would mean widening that gate, which is a product and cost decision. Note this uses an AI model
  beyond CV parsing.

### Running it on free infrastructure

`Dockerfile.crawler` builds only `ingest`, `migrate` and `add-board` into a small image that needs
`DATABASE_URL` and nothing else.

Render's free plan does not include cron jobs or background workers, and a free web service sleeps
after 15 minutes idle, so it cannot run a run-once crawl on a schedule. Two free options:

1. **GitHub Actions** (`.github/workflows/crawl-bdgovtjob.yml`, every 3 hours). Add a repository
   secret `DATABASE_URL` holding Supabase's **session pooler** string: runners are IPv4-only and
   Supabase's direct host is IPv6-only on the free plan.
2. Render free web service with an external pinger — works, but wastes the wake-up and kills runs
   that exceed the request window; not recommended.

One-time setup, from the repo root with `DATABASE_URL` set:

```
go run ./cmd/migrate
go run ./cmd/add-board --provider=bdgovtjob --company="BD Govt Job" --apply
```

Foreign-job crawlers are separate and must not share this database.

## 7. First-party crawl, measured 2026-11-08

Measured with `cmd/crawl-preview --seed`, one pass, no database. Zero postings is not always a fault: most portals are simply between recruitments.

| Group | Boards | Yielding | Postings |
| --- | --- | --- | --- |
| Government portals (`teletalk_portal`) | 99 | 28 | 152 |
| Employers found through circulars | 186 | 13 | 162 |
| Software, e-commerce, ATS | 35 | 6 | 39 |
| NGOs (plus `brac`, 28 postings, not in this table) | 22 | 3 | 12 |
| Banks | 32 | 3 | 8 |
| Conglomerates, telecom, hardware, fintech | 40 | 0 | 0 |

These totals count icddr,b's 10 postings twice and Prime Bank's 1 twice, through rows since merged.

Known gaps:

- **Sites that render their list with JavaScript** (Robi, City Bank, BJIT, Jahangirnagar University). Route them through the Scrapling tier.
- **`*.easy.jobs`** (Brain Station 23) needs its own adapter.
- **Banks mostly recruit on bdjobs**, which is not crawled. Only a list on the bank's own page is seen.
- **Portals whose post list is a POST flow** (BCIC, DGMS) yield one circular-level posting with its PDF, not one per post.
- **Banglalink** recruits on an Oracle board, which the crawler names but does not read.
- **Global employers** (Samsung, Ericsson, Huawei) were removed: they need a location filter.

### 7.1 National portal sites, measured 2026-11-13

Ministries, divisions, directorates, corporations, research institutes and the divisional and district commissioners' offices all run on one national-portal template at `<body>.gov.bd`. Each has a recruitment section (`/pages/jobs`) and a notice board (`/pages/notices`), both server-rendered, both showing their latest ten rows with a title, a PDF and a publish date, and no deadline. `bd_gov_portal` reads them; 223 such sites are seeded as `govt-site` (186 new, 37 moved off the career page crawler).

- **Most rows are not vacancies.** They are what follows one: results, exam schedules, appointment letters (নিয়োগপত্র), waiting lists. A row counts only when its title is none of those, and on the notice board only when it also says it is a circular. Procurement (EOI, tenders) is out too.
- **Fourth-class circulars and work abroad are dropped by title.** `৪র্থ শ্রেণি` is the grade of the posts section 1.1 leaves out; the government also announces overseas labour recruitment and posts at foreign institutions.
- **No deadline is stated on the list**, so a circular counts for 45 days after publication, unless its PDF text states a last date.
- **PDF text is kept only when readable.** English circulars extract cleanly. Bangla ones mostly do not: a Unicode font loses its conjuncts and reorders vowel signs, a legacy Bijoy-style font extracts to ASCII gibberish, and scans hold no text. Those keep the title and the PDF link. Reading them needs OCR or a vision model (the AI phase).
- **A sample of 30 sites yielded 5 circulars on 5 sites**, after the filters above. The yield per site is low and that is expected: a body recruits a few times a year.

Setup: `go run ./cmd/seed-career-pages --apply`, `go run ./cmd/add-board --provider=brac --company=BRAC --apply`, then `.github/workflows/crawl-bangladesh.yml`. Crawl with `GODEBUG=tlssha1=1`.

## 8. Roadmap implementation audit, 2026-11-14

Sections 6–7 describe earlier crawl measurements, not a new production run. The current implementation adds:

- Shared Bangladesh admission in `cmd/ingest` through `pipeline.Runner.Country`, including liveness refreshes. Foreign or unresolved ATS vacancies are rejected; an ATS default country alone cannot admit a vacancy. First-party Bangladesh sources retain their source-level country evidence. Low-skill titles are excluded after normalization.
- Employer sitemap discovery plus an accessible-page JavaScript fallback through Scrapling. The Bangladesh Compose stack disables Cloudflare solving; robots checks and per-site pacing also apply to rendered requests.
- PDF text extraction with Poppler, falling back to local Tesseract (`ben+eng`) for scans or unreadable embedded fonts. Limits: 8 MiB input, 20 pages, 256 KiB text, two minutes. Failed extraction logs the URL and retains the official circular link; it does not fabricate a post list.
- Academic categories and deterministic splitting of explicit post headings/tables, including Bangla digit counts, in employer and government circulars. Every child keeps its source circular. Ambiguous prose stays one circular. Complex tables and poor scans still need review.
- BPSC's [current non-cadre circular page](https://bpsc.gov.bd/pages/static-pages/6ad5e44f3c97e6c4ab675017), in addition to national portal notice boards and Teletalk.
- English and Bangla structured AI summaries: role, requirements, deadline, salary and application instructions. Enrichment version 3 accepts all open, nonduplicate Bangladesh jobs with source text. The job page shows a language switch above the unchanged original circular.
- A persisted daily claim allowance, `ENRICH_DAILY_JOB_LIMIT=100` by default, reset by Bangladesh calendar date. Claims reserve capacity inside the same database transaction as their leases, so restarts and concurrent workers cannot reset it. Failed claims and retries consume the allowance. This is a job-volume budget, not a currency cap; model pricing and any within-call retries determine the actual spend.
- `cmd/crawl-health` emits per-board JSON (never crawled, failed, stale, empty or healthy), timestamps, counts, errors, and database/job-table bytes. A zero result is visible rather than silently counted as useful coverage. The report includes paused boards, whose status explains why they are not running.

### Seed coverage

The completed seed audit has **1,267 categorized rows**, with no uncategorized rows. The three requested lists contain **700 distinct employer records**; software, universities and government portals are counted separately. This is a sourced employer catalogue, not a revenue-ranked list:

| Group | Seed rows | Target status |
| --- | ---: | --- |
| General companies | 500 | Target reached; a sourced employer list, not a revenue-ranked top-500 register |
| Software | 56 | Separate from the 500; includes Akij iBOS, corrected from conglomerate |
| Financial-sector employers | 61 banks + 26 finance companies + 9 insurers + 4 capital-market firms = 100 | Wider financial-sector scope confirmed by the user |
| NGOs | 100 | Target reached after alias and category corrections |
| Universities | 152 | Includes public universities and official UGC private-university sites |
| Colleges | 5 | Additional academic employers |
| Government / Teletalk / national portal | 30 + 99 + 221 | Includes the central bank, PKSF and SDF; the duplicate Krishi Bank portal was merged into its bank seed |
| ATS-specific employer boards | 2 | Pinpoint and Trakstar |
| Research and training institutions | 2 | BIBM and BIGD, corrected from bank/NGO categories |

The [official UGC private-university register](https://ugc.gov.bd/universities/private-universities) returned 116 records when checked on 2026-11-14. The register supplied 48 additional website entries; nine referred to institutions already present under another URL or name. After merging those aliases, 39 institutions were added. The pre-existing duplicate BRAC University row was also merged, preserving its careers URL. Eleven records have no website in the register; no URL was guessed. University coverage was retained during the subsequent company/finance/NGO audit.

The [per-employer evidence and duplicate audit](../cmd/seed-career-pages/bd-seed-evidence.json) records dated sources for all 700 target employers. Sources include [Bangladesh Bank's bank directory](https://www.bb.org.bd/en/index.php/links/links/9), its [finance-company directory](https://www.bb.org.bd/en/index.php/links/links/2), [BAPLC](https://baplc.org/all-members/), [FICCI](https://www.ficci.org.bd/page/member-list), individual [BGMEA member records](https://bgmea.com.bd/page/member-list), [PKSF partner organizations](https://pksf.org.bd/partner-organizations/), and official organization sites. After rechecking the original 171 failures and correcting verified addresses, the latest recorded observations are **591 successful HTTP responses, 31 HTTP errors, and 78 connection, TLS or timeout errors**. These are observations of the current seed addresses, not a simultaneous availability measurement. An HTTP success can still be a challenge, login page or empty JavaScript shell; it is not proof of a working career page. All newly loaded boards remain pending.

The audit merged 19 duplicate, brand or cross-category rows, preserved specific career URLs where appropriate, and counted the five legacy bank brands now forming Sammilito Islami Bank as one employer. Name, registered-domain, known-alias and successful-redirect checks were performed across the 700 records. Shared group endpoints are counted once; distinct subsidiaries with separate websites may remain. Similar names alone do not imply duplication: the bicycle-focused Meghna Group and Meghna Group of Industries are distinct. The old Minister, Data Edge, Ha-Meem, Nitol Niloy, Bangladesh Specialized Hospital and TARANGO URLs were corrected using source evidence. Compromised or unrelated endpoints without a verified replacement were excluded. The evidence file also lists financial institutions held out pending resolution/viability review, and Jubilee Bank's dissolution notice.

`go test ./cmd/seed-career-pages` checks minimum coverage, exact evidence-to-seed correspondence, canonical names/domains and known aliases. `go run ./cmd/seed-career-pages` validates and reports the complete file without a database write. Re-running `--apply` adds new pending boards; it does not retire old duplicate boards already in a database. No existing database boards were changed during this file audit.

### Rechecking failed websites

The [171-site repair report](../cmd/seed-career-pages/bd-seed-repairs.json) preserves every original failure, retry, replacement source and final disposition from 2026-11-14:

| Disposition | Original failed seeds |
| --- | ---: |
| Address corrected using an official source or verified redirect | 52 |
| Merged into an existing employer | 4 |
| Original address recovered on retry | 13 |
| Content answered on an HTTP or hostname variant; seed retained | 2 |
| No verified working replacement established | 100 |

Seven of the address corrections use the verified HTTP endpoint on the same official host where HTTPS failed. The two retained variants redirect to a retail country selector or an alternate publishing host rather than a confirmed careers address.

The four employer merges cover Banglalink, DIRD, Knit Asia/New Asia and Summit Power/Summit Group. Four employers verified through BGMEA and their own sites replace those duplicates: Tamishna, Team, Mahdeen and Coast To Coast. BBS Cables was also corrected outside the original 171: its directory address belonged to sister company Bangladesh Building Systems. Bangladesh Krishi Bank's duplicate government seed was removed.

The unresolved group comprises 71 network failures, 27 HTTP errors and two empty or JavaScript-only responses at the original addresses. This does not establish that the employers closed. A current official address can still fail due to DNS, TLS, access controls or temporary downtime. TLS verification remained enabled throughout. The report separates identity evidence, HTTP observations and read-only crawler results; a corrected address is not a promise of successful vacancy extraction.

`crawl-preview` now uses the same proxy and optional Scrapling transport setup as ingest. With `SCRAPLING_FETCH_URL` and `SCRAPLING_FETCH_TOKEN` configured, the career crawler can render JavaScript during a preview. Live testing also exposed careers marketing pages being returned as jobs; the plain-HTML vacancy check now requires posting-specific fields, distinct role sections or an active recruitment invitation before accepting general words such as experience and qualifications. PDF links also use the government parser's exclusions for selection lists and other notices that follow recruitment. Both the crawler and preview report an exhausted context as an error, retaining any partial candidates without calling the crawl complete.

The final-code preview covered **60 distinct sites** (corrected addresses, merged employers and replacements), with eight workers and a 90-second limit per site. It made no database writes:

| Final plain-HTTP result | Sites |
| --- | ---: |
| Candidate extracted | 1 |
| No candidates extracted | 30 |
| Listing fetch failed in the log despite no top-level error | 6 |
| Crawl error, including no career page found | 20 |
| Requires the employer's ATS adapter | 2 |
| Reached the time limit | 1 |

The two ATS handoffs are Banglalink (Oracle) and Fresenius Medical Care (Workday). The single candidate is BBS Cables' Executive, Sales & Marketing page: it names Bangladesh, but its publication date is March 2025 and it has no deadline, so this is not confirmation of a current opening. Generic links to the Bdjobs homepage are now excluded as well. A zero count never establishes that an employer has no vacancies.

The report also retains **44 completed earlier browser-assisted previews**, each limited to two minutes. Those ran while the last parsing fixes were being made and are kept as diagnostic observations, not final vacancy counts. The superseded browser batch was stopped after the final-code HTTP pass completed all 60 sites; local browser queueing contributed to its timeouts. A separate live Scrapling probe successfully rendered Team Group. The temporary local renderer was stopped after the audit.

### Running the three workers

`Dockerfile.bangladesh` produces one image used by `compose.bangladesh.yml` for the daily employer crawler, six-hour government crawler and optional hourly AI drain. The Scrapling renderer is a supporting service. Crawling writes to PostgreSQL and requires no search API or Meilisearch. Each crawler bypasses quiet-board backoff (failure cooldowns still apply) and refreshes company counts after ingestion.

For a Linux crawler-only deployment, set `.env` with `DATABASE_URL` and a private `SCRAPLING_FETCH_TOKEN`. Leave `MEILI_MASTER_KEY` unset to skip indexing. Use the Supabase **session pooler on port 5432**. The application rejects Supabase transaction-pooler port 6543, since these workers depend on session behavior. If the pool has a low connection limit, set `pool_max_conns` in the connection URL to fit concurrent workers within it.

Meilisearch is optional for crawling: configure `MEILI_URL` and `MEILI_MASTER_KEY` only when you want the workers to drain the search outbox. Without it, indexing work remains queued in PostgreSQL and the website's Meilisearch-backed search is unavailable. URLs must be reachable from inside the containers; `localhost` refers to each container itself.

AI enrichment is also opt-in. Set `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL` and the desired `ENRICH_DAILY_JOB_LIMIT`, then enable it with `docker compose -f compose.bangladesh.yml --profile ai up -d`. The default command below starts only the crawlers and renderer.

Run migrations and seeds before starting workers:

```sh
docker compose -f compose.bangladesh.yml build
docker compose -f compose.bangladesh.yml run --rm --no-deps --entrypoint /app/migrate employer-crawler
docker compose -f compose.bangladesh.yml run --rm --no-deps --entrypoint /app/seed-career-pages employer-crawler --apply
docker compose -f compose.bangladesh.yml run --rm --no-deps --entrypoint /app/add-board employer-crawler --provider=brac --company=BRAC --apply
docker compose -f compose.bangladesh.yml up -d
docker compose -f compose.bangladesh.yml exec employer-crawler /app/crawl-health
```

Migrations are deliberately not run automatically by three competing services. Do not also enable the GitHub crawl schedule against the same deployment. The image runs as a non-root user and includes local PDF/OCR tools.

For an existing global catalogue, run a deliberate `INGEST_REFETCH_ALL=1` repair per affected ATS provider to replace historical fallback-derived countries. The new gate governs future ingestion; it is not a destructive cleanup of existing Supabase rows. Existing employer/government bodies enter the bounded detail re-read policy after this parser change. Monitor storage with `crawl-health` and the Supabase dashboard before increasing volume: extracted source text and bilingual summaries add storage.

### Keyless discovery and bilingual keyword search

`discover-bd-boards` now reads both the UGC public/private university registers
and the permitted link-discovery path on bdgovtjob.net. It does not call a web
search service or an AI model. Missing websites are skipped, never guessed.
Circular discovery retains an employer's website alongside its Teletalk portal
and routes national-portal sites to `bd_gov_portal`. It ignores social links,
blocked portals, file hosts and incidental article links, and preserves nested
career-page paths. Results include a source URL and a count of supporting records.

Both readers check robots.txt, honour crawl delays, and have bounded runs.
An unreadable robots file (other than 404/410) stops that source. A failed source
or later page does not discard other discovered leads, but the process exits
nonzero and reports the failure. An unexpected university page is an error, not
an apparently successful discovery of zero employers. This worker discovers
candidates; a candidate is not evidence of an active vacancy.

Preview without a database or any API key:

```sh
go run ./cmd/discover-bd-boards --format=json
go run ./cmd/discover-bd-boards --source=universities --format=json
go run ./cmd/discover-bd-boards --source=circulars --pages=8
```

A live dry run on 2026-11-14 with `--pages=1 --format=json` returned 231 distinct
candidate boards: 190 employer/university websites, 17 national-portal sites and
24 Teletalk portals. The university registers supplied 158 leads and the first
circular page supplied 80, before merging overlaps. These are discovery results,
not 231 new employers or confirmed vacancies; the dry run does not consult the
database, and existing career boards are checked when applying.

Use `--apply` to add candidates through the existing catalog validation and
deduplication path. Directory homepages are skipped when a careers path or
subdomain is already known for that institution. It requires `DATABASE_URL`.
The employer container now runs
discovery before its daily crawl; the next government crawl picks up newly
discovered government boards. A discovery failure marks the run unhealthy while
the already-known boards continue to crawl.

Meilisearch keyword search now has explicit two-way Bangla/English equivalents
for common roles and Bangladesh place names, for example `lecturer` / `প্রভাষক`,
`engineer` / `প্রকৌশলী`, and `Chittagong` / `Chattogram` / `চট্টগ্রাম`.
This is a finite vocabulary, not automatic translation. Existing field
restrictions, country filters, and closed/duplicate exclusions still apply.
Full index rebuilds include it. For an existing index, apply it and drain pending
jobs with:

```sh
go run ./cmd/search-drain --sync-keywords
```

The daily employer worker uses this flag automatically. It patches only synonyms,
preserves existing custom synonyms, waits for completion, and does nothing when
the vocabulary is already present. A changed vocabulary can cause Meilisearch to
reindex internally; no full catalogue fetch or embedding API call is needed.
The index must already be initialized through the normal reindex setup.

`MEILI_MASTER_KEY` authenticates to your own Meilisearch instance; it is not a paid
web-search subscription. Hosting, crawling and storage still cost resources.
Optional AI enrichment uses its separately configured model and budget; neither
discovery nor ordinary keyword search requires it.

### Extension removal

The extension application, connect/autofill/browser-tool endpoints, relay packages, extension onboarding email, UI promotion, and extension build/CI configuration have been removed. Shared website assistant, CV, application and OAuth functionality remain. Applied database migrations are retained as history. Removing public extension endpoints is an intentional API break; a future commit should carry an `API-Break` trailer.

### Validation and remaining rollout work

Focused crawler, country-gate, enrichment (including bilingual JSON storage round trips), seed, job mapping, and handler tests pass. The changed Go packages also pass `go vet -tags=integration`. The frontend passes its production build and type check (with existing warnings); 32 focused frontend tests and the API documentation smoke checks pass. SQL generation, the new migration lint, documentation links, Compose configuration, and worker shell syntax were checked.

This is not an end-to-end deployment verification. The local Docker daemon was unavailable, so the image, OCR inside the image, and the database-backed concurrent budget test still need a runtime check. Whole-repository verification was not clean: concurrent edits interrupted broad Go runs, Windows PDF-handler timeouts remained, and the dead-code check reported an unlisted Windows Squawk path and two unrelated exported types. No production database migration, seed application, crawl, or deployment was performed in this pass. The seed counts are complete; live crawl validation remains separate.
