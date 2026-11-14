# Collected syllabus data

Local collection output for the Bangladesh syllabus scraper. See the
[collection guide](../../docs/syllabus-collection.md) for source policies, commands,
schema details, and the verification needed before publication.

Run `python scripts/collect_syllabi.py --output data/syllabi` from the repository
root to generate or refresh:

- `syllabi.json`: extracted HTML and page-numbered PDF text with provenance.
- `documents/`: original official PDFs, named by SHA-256.
- `coverage.json`: explicit coverage gaps by job/exam family.
- `run-summary.json`: measured totals and source outcomes.

Generated documents and JSON are ignored by Git. They are local data artifacts,
not bundled into the public website. The scraper, source manifest, requirements,
and tests are repository source files. Preserve attribution and the original
documents if the data is transferred to another system.

Every collected record needs review for exam applicability and extraction
accuracy. `coverage_complete` remains false. Reference-only URLs are not counted
as extracted syllabus documents.
