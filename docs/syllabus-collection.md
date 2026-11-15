# Bangladesh syllabus collection

The [collector](../scripts/collect_syllabi.py) produces a local, auditable corpus of
official exam documents. The [source manifest](../scripts/syllabus-sources.json)
also records reference-only sources and gaps across the Bangladesh job catalogue.
It does not write job rows, publish a syllabus page, or schedule a production crawl.

## Run

Requires Python 3.10 or newer. From the repository root:

```sh
python -m pip install -r scripts/syllabus-requirements.txt
python scripts/collect_syllabi.py --output data/syllabi
python -m unittest discover -s scripts -p test_collect_syllabi.py
```

Refresh selected sources without removing other records in the same output directory:

```sh
python scripts/collect_syllabi.py --source bpsc-50-preliminary --source ntrca-college --output data/syllabi
```

An unrestricted run replaces the corpus snapshot with the configured sources. A
selected run preserves other records with their original retrieval timestamps.
The collector checkpoints JSON after each source. An interrupted run has
`run_complete: false`; rerun it to finish. An HTTP or extraction failure returns
exit code 1 after writing all available results. Reference-only sources do not
count as request failures. `run_complete` means the configured pass finished,
not that every source succeeded or that every job has a syllabus.

## Output contract

- `syllabi.json`: source IDs, exam family, publisher, source URL, edition notes,
  collection status, retrieval timestamps, errors, and documents. HTML documents
  retain headings, text, tables, and source links. PDF documents retain page-numbered
  text and a path to the exact downloaded PDF.
- `documents/<sha256>.pdf`: original official PDFs, deduplicated by content hash.
- `coverage.json`: coverage and unresolved gaps for each configured job/exam family.
- `run-summary.json`: collection totals, unique document/PDF counts, and page counts.

All records start with `publication_status: needs_review`. A successful HTTP
request does not verify that a syllabus applies to a current job. Attach a record
to a vacancy only after checking the issuing authority, exam number, post or
subject, grade, and stage against that vacancy's notice. A BCS engineering syllabus
does not automatically apply to private engineering recruitment.

PDF quality values are `extracted_unverified`, `needs_ocr`, and
`needs_encoding_review`. These are extraction diagnostics, not accuracy scores.
Readable-looking Unicode can still be wrong; Bengali font mappings and existing
OCR layers can corrupt words, marks, and subject codes. Always retain the PDF as
the source of truth. The collector does not silently invent or repair text with
an LLM. HTML tables preserve source cells and are not interpreted as universally
applicable marks distributions.

## Website library and job matching

The website serves 12 explicitly selected official PDF editions (612 pages) at
`/syllabi`, with individual readers at `/syllabi/<slug>`. Each reader retains the
publisher, source link, collection date, edition notes, original PDF download,
and searchable page text. PDF previews are the primary reading view; extracted
text is unverified and cannot reliably reproduce every Bangla font or scan.
Chakri Bangla and other reference-only sources remain outbound links.

After collecting or reviewing an update, run from the repository root:

```sh
python scripts/publish_syllabi.py
```

[The publication manifest](../scripts/syllabus-publication.json) selects exact
source IDs and SHA-256 hashes. A changed or missing PDF fails publication until
its edition is reviewed. The script verifies file hashes and page counts before
writing the compact website catalog, server-only page text, and static PDFs.
Commit these generated assets with the manifest: ordinary website builds do not
need the ignored raw collection directory or network access to the publishers.

`/syllabi` searches the edition descriptions and the text of every page (Bangla exam words
and digits are folded), and lists the pages that match. The same publication is served to AI
assistants by the `search_syllabi` and `get_syllabus` MCP tools: `publish_syllabi.py` also
writes `internal/api/mcpapp/syllabusdata/`, which the Go server embeds, so the site and the
MCP cannot drift. Commit those two files with the rest.

[Job matching](../web/src/lib/syllabi.ts) runs when the job detail page or drawer
renders, so both existing and newly ingested jobs use the same rules without a
database backfill. It checks the title, issuing authority, exam number, level,
stage and available date. Shared subjects such as English or mathematics, and
mentions in job descriptions, are not sufficient matching evidence.

The 50th preliminary and 51st special BCS editions get exam-specific labels.
General written BCS, NTRCA levels, BPSC non-cadre grades 9–13, DPE teaching rules,
and judicial service documents are related references requiring notice-level
confirmation. The archived general BCS preliminary is never auto-attached; the
15th NTRCA preliminary matches only an explicitly named historical examination.
No match is displayed for unsupported roles rather than inventing a syllabus.
The reader's "Search related jobs" link performs a regular catalog search; it
does not certify every search result as a syllabus match.

Adding coverage requires adding a reviewed publication entry and matching rules
with positive and negative cases in
[the matching tests](../web/src/lib/syllabi.test.ts). No recurring crawl or
deployment is configured by this integration.

## Sources and boundaries

Reviewed on 2026-11-14 under [COMPLIANCE.md](../COMPLIANCE.md):

| Source | Collection decision |
| --- | --- |
| BPSC | Collect the commission's public exam pages and their own linked PDF attachments. Sampled pages expose no source-specific terms link; robots returns 404. Keep the general guidance, 50th preliminary, 51st special, technical supplement, and non-cadre policy separate. |
| NTRCA | Collect official school, school-2, college, and historical preliminary documents. Sampled pages expose no source-specific terms link; robots returns 404. The 15th registration preliminary file is historical, not a claim about a current examination. |
| DPE | Collect the official 2025 recruitment rules. Rules and marks distribution do not establish a complete topic syllabus. |
| BJSC | Collect its public syllabus pages and its own PDF attachments. [Terms](https://bjsc.gov.bd/terms_and_conditions) were read; preserve attribution and original documents, exclude third-party material. Its robots path serves HTML rather than robot directives. Publication remains subject to review. |
| Chakri Bangla | Six syllabus URLs discovered from its homepage. Its [terms](https://www.chakribangla.com/terms-and-conditions.html) require written permission for commercial reuse, explicitly including preparation syllabi. Reference URLs only; the collector does not fetch their article bodies. |
| Bangladesh Bar Council | Official enrolment syllabus URL identified; direct page and robots requests returned 403. Reference only. |
| Bangladesh Bank e-recruitment | Reference only; the repository's compliance register records `Disallow: /`. |

No source in this corpus establishes a single universal syllabus for banks,
software companies, NGOs, pharmaceutical companies, or conglomerates. Those gaps
remain explicit. BCS, judicial service, teacher registration, primary recruitment,
and professional enrolment are separate exam families rather than interchangeable
job requirements.

## Adding a source

First review its public-access rules and reuse terms. Add an explicit source entry
with an English ID/title, exam family, publisher, exact verified URL, edition,
review note, mode, and (for collection) content selector and allowed URL prefixes.
Use `reference_only` when collection is unavailable or reuse needs permission.

The crawler follows only PDF attachments inside the selected content container.
It does not recursively crawl an entire domain, collect paid books or question
banks, or fetch arbitrary external links. New exam editions require a manifest
entry; this is a repeatable collector for reviewed sources, not an automatic claim
to discover every future syllabus.

HTTPS verification stays enabled. Redirects must stay within reviewed prefixes and
pass the destination's robots rules. Network requests are globally spaced by at
least two seconds by default, including across national-portal hosts, with longer
published crawl delays respected. Missing robots (404/410) and an HTML fallback
are distinguished from unavailable robots; other robots failures stop collection.
HTTP 401/403/429 stops that host for the run. Each response is bounded to 30 MiB
and a ten-minute download budget (plus at most one socket timeout),
PDFs to 600 pages, and each source to its configured document limit. Errors and
unvisited attachments remain in the output instead of being counted as success.
