#!/usr/bin/env python3
"""Build website syllabus assets from the collected corpus and reviewed editions.

Run from the repository root: python scripts/publish_syllabi.py
No network or database access. A changed source PDF requires reviewing and updating
syllabus-publication.json before it can replace the published edition.
"""

import hashlib
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parent.parent


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def main():
    corpus = json.loads((ROOT / "data/syllabi/syllabi.json").read_text(encoding="utf-8"))
    editions = json.loads((ROOT / "scripts/syllabus-publication.json").read_text(encoding="utf-8"))
    sources = {s["id"]: s for s in corpus["records"]}
    catalog, content, files = [], {}, {}
    for edition in editions:
        slug = edition["slug"]
        if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", slug) or slug in content:
            raise ValueError(f"Invalid or duplicate syllabus slug: {slug}")
        source = sources[edition["sourceId"]]
        if source["mode"] != "collect" or source["status"] != "collected":
            raise ValueError(f"Source is not collected: {source['id']}")
        documents = [d for d in source["documents"] if d["sha256"] == edition["sha256"]]
        if len(documents) != 1 or documents[0]["format"] != "pdf":
            raise ValueError(f"Review the changed PDF for {slug} before publishing")
        document = documents[0]
        raw = (ROOT / "data/syllabi" / document["local_file"]).read_bytes()
        if hashlib.sha256(raw).hexdigest() != edition["sha256"] or not raw.startswith(b"%PDF-"):
            raise ValueError(f"Corrupt PDF: {slug}")
        pages = document["pages"]
        if len(pages) != document["page_count"]:
            raise ValueError(f"Incomplete extraction: {slug}")
        catalog.append({**edition, "publisher": source["publisher"],
                        "sourceUrl": source["url"], "originalPdfUrl": document["url"],
                        "collectedAt": document["retrieved_at"], "pageCount": len(pages),
                        "reviewPages": sum(p["quality"] != "extracted_unverified" for p in pages),
                        "pdfPath": f"/syllabi/files/{slug}-{edition['sha256'][:12]}.pdf"})
        content[slug] = pages
        files[catalog[-1]["pdfPath"].lstrip("/")] = raw
    # Validate everything before changing any generated assets.
    for relative, raw in files.items():
        target = ROOT / "web/static" / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(raw)
    references = [{"id": s["id"], "title": s["title"], "family": s["family"],
                   "publisher": s["publisher"], "url": s["url"]}
                  for s in corpus["records"] if s["mode"] == "reference_only"]
    write_json(ROOT / "web/src/lib/data/syllabi.json", {"editions": catalog, "references": references})
    write_json(ROOT / "web/src/lib/server/syllabusPages.json", content)
    # The MCP server (internal/api/mcpapp) embeds the same reviewed catalog and page text,
    # so an agent and the website can never disagree about what is published.
    mcp = ROOT / "internal/api/mcpapp/syllabusdata"
    write_json(mcp / "catalog.json", {"editions": catalog})
    write_json(mcp / "pages.json", content)
    print(f"Published {len(catalog)} syllabus editions, {sum(len(p) for p in content.values())} PDF pages")


if __name__ == "__main__":
    main()
