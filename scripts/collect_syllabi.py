#!/usr/bin/env python3
"""Collect reviewed Bangladesh exam sources into a provenance-preserving dataset.

Run: python scripts/collect_syllabi.py --output data/syllabi
Dependencies: python -m pip install -r scripts/syllabus-requirements.txt
"""

from __future__ import annotations

import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import io
import json
from pathlib import Path
import re
import ssl
import time
import urllib.error
import urllib.parse
import urllib.request
import urllib.robotparser

from bs4 import BeautifulSoup
from pypdf import PdfReader

USER_AGENT = "ChakriSyllabusBot/1.0 (+https://chakri.site)"
BOT = "ChakriSyllabusBot"
DEFAULT_MANIFEST = Path(__file__).with_name("syllabus-sources.json")
MAX_BYTES = 30 * 1024 * 1024


def normalized_url(url: str) -> str:
    parts = urllib.parse.urlsplit(url)
    if parts.scheme != "https" or not parts.hostname or parts.username or parts.password:
        raise ValueError("Only HTTPS URLs without credentials are supported")
    return urllib.parse.urlunsplit((
        "https", parts.netloc.lower(),
        urllib.parse.quote(urllib.parse.unquote(parts.path or "/"), safe="/:@"),
        parts.query, "",
    ))


def permitted(url: str, prefixes: list[str]) -> bool:
    try:
        url = normalized_url(url)
        parsed = urllib.parse.urlsplit(url)
        for prefix in prefixes:
            base = urllib.parse.urlsplit(normalized_url(prefix))
            if parsed.netloc == base.netloc and (
                parsed.path == base.path or
                parsed.path.startswith(base.path.rstrip("/") + "/")
            ):
                return True
    except ValueError:
        pass
    return False


class FetchError(Exception):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Fetcher:
    """Bounded requests; redirects re-enter scope, pacing, and robots checks."""

    def __init__(self, delay: float, timeout: float):
        self.delay = delay
        self.timeout = timeout
        self.last_request = 0.0
        self.robots = {}
        self.blocked_hosts = set()
        self.opener = urllib.request.build_opener(
            NoRedirect(), urllib.request.HTTPSHandler(context=ssl.create_default_context())
        )

    def request(self, url: str, delay: float):
        time.sleep(max(0, self.last_request + delay - time.monotonic()))
        self.last_request = time.monotonic()
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        try:
            with self.opener.open(req, timeout=self.timeout) as response:
                chunks, size = [], 0
                deadline = time.monotonic() + 600
                while True:
                    chunk = response.read(64 * 1024)
                    if not chunk:
                        break
                    size += len(chunk)
                    if size > MAX_BYTES:
                        raise FetchError("Response exceeds 30 MiB")
                    if time.monotonic() > deadline:
                        raise FetchError("Response download exceeded its time budget")
                    chunks.append(chunk)
                body = b"".join(chunks)
                return response.status, response.headers, body
        except urllib.error.HTTPError as exc:
            with exc:
                return exc.code, exc.headers, b""
        except (urllib.error.URLError, TimeoutError, OSError) as exc:
            raise FetchError(str(exc)) from exc

    def robot_rules(self, origin: str):
        if origin in self.robots:
            return self.robots[origin]
        robots_url = origin + "/robots.txt"
        for _ in range(6):
            status, headers, body = self.request(robots_url, self.delay)
            if status not in (301, 302, 303, 307, 308):
                break
            robots_url = normalized_url(urllib.parse.urljoin(robots_url, headers.get("Location", "")))
            parts = urllib.parse.urlsplit(robots_url)
            if f"{parts.scheme}://{parts.netloc}" != origin:
                raise FetchError("robots.txt redirected outside its origin")
        else:
            raise FetchError("Too many robots.txt redirects")
        parser = urllib.robotparser.RobotFileParser()
        if status in (404, 410):
            parser.parse([])
            state = "absent"
        elif status == 200:
            text = body.decode("utf-8", errors="replace")
            # Several national portals return their homepage for unknown paths.
            if "text/html" in headers.get("Content-Type", "") and not re.search(
                r"(?im)^\s*user-agent\s*:", text
            ):
                parser.parse([])
                state = "html_not_robots"
            else:
                parser.parse(text.splitlines())
                state = "parsed"
        else:
            raise FetchError(f"robots.txt unavailable: HTTP {status}")
        self.robots[origin] = (parser, state)
        return parser, state

    def fetch(self, url: str, prefixes: list[str]):
        for _ in range(6):
            url = normalized_url(url)
            if not permitted(url, prefixes):
                raise FetchError("URL/redirect outside reviewed source prefixes")
            p = urllib.parse.urlsplit(url)
            origin = f"{p.scheme}://{p.netloc}"
            if origin in self.blocked_hosts:
                raise FetchError("Host stopped after HTTP 401/403/429")
            rules, robots_state = self.robot_rules(origin)
            if not rules.can_fetch(BOT, url):
                raise FetchError("Disallowed by robots.txt")
            delay = max(self.delay, rules.crawl_delay(BOT) or 0)
            rate = rules.request_rate(BOT)
            if rate and rate.requests:
                delay = max(delay, rate.seconds / rate.requests)
            status, headers, body = self.request(url, delay)
            if status in (301, 302, 303, 307, 308):
                url = urllib.parse.urljoin(url, headers.get("Location", ""))
                continue
            if status in (401, 403, 429):
                self.blocked_hosts.add(origin)
            if status != 200:
                raise FetchError(f"HTTP {status}")
            return url, headers, body, robots_state
        raise FetchError("Too many redirects")


def clean(text: str) -> str:
    return re.sub(r"\s+", " ", text).strip()


def html_content(body: bytes, url: str, selector: str) -> dict:
    soup = BeautifulSoup(body, "html.parser")
    root = soup.select_one(selector)
    if root is None:
        raise FetchError(f"Content selector no longer matches: {selector}")
    for node in root.select("script, style, nav, footer, form, .eps-opinion-modal"):
        node.decompose()
    heading = root.select_one("h1, h2, h3, h4")
    title = clean((heading or soup.title or root).get_text(" "))
    links = {}
    for node in root.select("a[href], iframe[src], object[data], embed[src]"):
        raw = node.get("href") or node.get("src") or node.get("data")
        try:
            target = normalized_url(urllib.parse.urljoin(url, raw))
        except ValueError:
            continue
        label = clean(node.get_text(" ")) if node.name == "a" else ""
        if target not in links or len(label) > len(links[target]):
            links[target] = label
    sections = []
    section = {"heading": title, "items": []}
    for node in root.select("h1,h2,h3,h4,h5,h6,p,li"):
        text = clean(node.get_text(" "))
        if not text:
            continue
        if node.name.startswith("h"):
            if section["items"]:
                sections.append(section)
            section = {"heading": text, "items": []}
        elif not node.find_parent(["li", "p"]):
            section["items"].append(text)
    if section["items"]:
        sections.append(section)
    tables = []
    for table in root.select("table"):
        rows = [[clean(cell.get_text(" ")) for cell in row.find_all(["td", "th"], recursive=False)]
                for row in table.select("tr")]
        tables.append([row for row in rows if row])
    return {
        "title": title,
        "text": root.get_text("\n", strip=True),
        "sections": sections,
        "tables": tables,
        "links": [{"url": target, "label": label} for target, label in links.items()],
    }


def pdf_content(body: bytes) -> dict:
    reader = PdfReader(io.BytesIO(body))
    if reader.is_encrypted:
        raise FetchError("Encrypted PDF")
    if len(reader.pages) > 600:
        raise FetchError("PDF exceeds 600-page extraction limit")
    pages = []
    for number, page in enumerate(reader.pages, 1):
        if number % 25 == 0:
            print(f"  Extracting PDF page {number}/{len(reader.pages)}", flush=True)
        text = (page.extract_text() or "").strip()
        letters = sum(c.isalpha() for c in text)
        # Legacy Bijoy fonts often yield Latin extended glyphs instead of Bangla.
        bad = sum(c == "\ufffd" or "\ue000" <= c <= "\uf8ff" or "\u0080" <= c <= "\u00ff" for c in text)
        quality = "needs_ocr" if letters < 40 else (
            "needs_encoding_review" if bad / max(len(text), 1) > 0.025 else "extracted_unverified"
        )
        pages.append({"page": number, "text": text, "quality": quality})
    return {"pages": pages, "page_count": len(pages)}


def atomic_json(path: Path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    temporary.replace(path)


def collect(source: dict, fetcher: Fetcher, output: Path, cache: dict) -> dict:
    record = {key: source[key] for key in (
        "id", "title", "family", "publisher", "url", "mode", "version", "review"
    )}
    record.update({"checked_at": datetime.now(timezone.utc).isoformat(),
                   "publication_status": "needs_review", "documents": [], "errors": []})
    if source["mode"] == "reference_only":
        record["status"] = "reference_only"
        return record
    if source["mode"] != "collect":
        raise ValueError(f"Unknown source mode: {source['mode']}")
    prefixes = source["allowed_prefixes"]
    queue = [(source["url"], source["title"], None)]
    seen = set()
    while queue and len(seen) < source.get("max_documents", 10):
        url, title, discovered_from = queue.pop(0)
        url = normalized_url(url)
        if url in seen:
            continue
        seen.add(url)
        print(f"  Fetching {urllib.parse.urlsplit(url).netloc} ({len(seen)})", flush=True)
        try:
            if url not in cache:
                cache[url] = fetcher.fetch(url, prefixes)
            final_url, headers, body, robots_state = cache[url]
            if not permitted(final_url, prefixes):
                raise FetchError("Cached redirect outside reviewed source prefixes")
            digest = hashlib.sha256(body).hexdigest()
            document = {"url": final_url, "requested_url": url, "title": title,
                        "discovered_from": discovered_from, "sha256": digest,
                        "source_last_modified": headers.get("Last-Modified"),
                        "robots": robots_state, "retrieved_at": datetime.now(timezone.utc).isoformat()}
            if body.startswith(b"%PDF-"):
                target = output / "documents" / f"{digest}.pdf"
                target.parent.mkdir(parents=True, exist_ok=True)
                if not target.exists() or hashlib.sha256(target.read_bytes()).hexdigest() != digest:
                    temporary = target.with_suffix(".pdf.tmp")
                    temporary.write_bytes(body)
                    temporary.replace(target)
                document.update({"format": "pdf", "local_file": f"documents/{digest}.pdf"})
                try:
                    document.update(pdf_content(body))
                except Exception as exc:
                    document["extraction_error"] = f"{type(exc).__name__}: {exc}"
                    record["errors"].append({"url": url, "message": document["extraction_error"]})
            elif "html" in headers.get("Content-Type", "").lower():
                content = html_content(body, final_url, source["selector"])
                document.update({"format": "html", **content})
                for link in content["links"]:
                    is_pdf = urllib.parse.urlsplit(link["url"]).path.lower().endswith(".pdf")
                    if is_pdf and permitted(link["url"], prefixes):
                        queue.append((link["url"], link["label"] or title, final_url))
            else:
                raise FetchError("Expected syllabus HTML or a PDF signature")
            record["documents"].append(document)
        except (FetchError, ValueError, OSError) as exc:
            record["errors"].append({"url": url, "message": str(exc)})
    remaining = sorted({url for url, _, _ in queue} - seen)
    record["pending_urls"] = remaining
    record["status"] = ("failed" if not record["documents"] else
                        "partial" if record["errors"] or remaining else "collected")
    return record


def coverage(manifest: dict, records: list[dict]) -> list[dict]:
    result = []
    for family in manifest["families"]:
        sources = [r for r in records if r["family"] == family["id"]]
        docs = [d for r in sources for d in r["documents"]]
        pages = [p for d in docs for p in d.get("pages", [])]
        result.append({**family, "source_count": len(sources),
                       "document_count": len(docs), "pdf_pages": len(pages),
                       "pages_requiring_ocr_or_encoding_review": sum(
                           p["quality"] != "extracted_unverified" for p in pages),
                       "status": "collected_needs_review" if docs else "gap",
                       "complete": False})
    return result


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--output", type=Path, default=Path("data/syllabi"))
    parser.add_argument("--source", action="append", help="Collect only these source IDs (repeatable)")
    parser.add_argument("--delay", type=float, default=2.0)
    parser.add_argument("--timeout", type=float, default=30.0)
    args = parser.parse_args()
    if not 1 <= args.delay <= 60 or not 1 <= args.timeout <= 120:
        parser.error("delay must be 1..60 seconds; timeout must be 1..120 seconds")
    manifest = json.loads(args.manifest.read_text(encoding="utf-8"))
    sources = manifest["sources"]
    if args.source:
        unknown = set(args.source) - {s["id"] for s in sources}
        if unknown:
            parser.error(f"Unknown source IDs: {sorted(unknown)}")
        sources = [s for s in sources if s["id"] in args.source]
    args.output.mkdir(parents=True, exist_ok=True)
    fetcher = Fetcher(args.delay, args.timeout)
    records, cache = [], {}
    previous = args.output / "syllabi.json"
    if args.source and previous.exists():
        records = [r for r in json.loads(previous.read_text(encoding="utf-8"))["records"]
                   if r["id"] not in args.source]
    for source in sources:
        record = collect(source, fetcher, args.output, cache)
        records.append(record)
        # Checkpoint every source; rerunning refreshes records without duplicating PDFs.
        atomic_json(args.output / "syllabi.json", {
            "schema_version": 1, "run_complete": False, "records": records,
        })
        print(f"{source['id']}: {record['status']} ({len(record['documents'])} documents)", flush=True)
    report = coverage(manifest, records)
    data = {"schema_version": 1, "generated_at": datetime.now(timezone.utc).isoformat(),
            "run_complete": True, "selected_sources": args.source,
            "coverage_complete": False, "records": records}
    atomic_json(args.output / "syllabi.json", data)
    atomic_json(args.output / "coverage.json", report)
    summary = {"sources": len(records), "statuses": dict(Counter(r["status"] for r in records)),
               "documents": sum(len(r["documents"]) for r in records),
               "pdf_pages": sum(r["pdf_pages"] for r in report),
               "coverage_complete": False}
    unique = {d["sha256"]: d for r in records for d in r["documents"]}
    summary["unique_documents"] = len(unique)
    summary["unique_pdf_files"] = sum(d["format"] == "pdf" for d in unique.values())
    summary["unique_pdf_pages"] = sum(d.get("page_count", 0) for d in unique.values())
    atomic_json(args.output / "run-summary.json", summary)
    print(json.dumps(summary), flush=True)
    return 1 if any(r["status"] in ("failed", "partial") for r in records) else 0


if __name__ == "__main__":
    raise SystemExit(main())
