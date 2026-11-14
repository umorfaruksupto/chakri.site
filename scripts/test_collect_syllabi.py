"""Offline regression tests for access boundaries and syllabus extraction."""

import io
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock

from pypdf import PdfWriter

from collect_syllabi import (
    Fetcher, FetchError, collect, coverage, html_content, normalized_url,
    pdf_content, permitted,
)


class SyllabusTests(unittest.TestCase):
    def source(self):
        return {"id": "test", "title": "Exam syllabus", "family": "bcs",
                "publisher": "Commission", "url": "https://exam.gov.bd/syllabus",
                "mode": "collect", "version": "Test edition", "review": "Test source",
                "selector": "main", "allowed_prefixes": ["https://exam.gov.bd/"],
                "max_documents": 3}

    def fetcher(self, responses):
        fetcher = Fetcher(1, 2)
        fetcher.request = Mock(side_effect=responses)
        return fetcher

    def test_url_scope_and_bangla(self):
        self.assertEqual(normalized_url("https://exam.gov.bd/বাংলা#top"),
                         "https://exam.gov.bd/%E0%A6%AC%E0%A6%BE%E0%A6%82%E0%A6%B2%E0%A6%BE")
        for url in ["http://exam.gov.bd/", "file:///secret", "https://user:pass@exam.gov.bd/"]:
            with self.assertRaises(ValueError):
                normalized_url(url)
        self.assertTrue(permitted("https://exam.gov.bd/files/a.pdf", ["https://exam.gov.bd/files/"]))
        self.assertFalse(permitted("https://exam.gov.bd.evil.org/files/a.pdf", ["https://exam.gov.bd/"]))
        self.assertFalse(permitted("https://exam.gov.bd/files-other/a.pdf", ["https://exam.gov.bd/files/"]))

    def test_robots_disallow_stops_content_request(self):
        f = self.fetcher([(200, {}, b"User-agent: *\nDisallow: /\n")])
        with self.assertRaisesRegex(FetchError, "Disallowed"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        self.assertEqual(f.request.call_count, 1)

    def test_robots_unavailable_fails_closed(self):
        f = self.fetcher([(503, {}, b"")])
        with self.assertRaisesRegex(FetchError, "robots.txt unavailable"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])

    def test_robots_404_and_html_fallback(self):
        for robots in [(404, {}, b""), (200, {"Content-Type": "text/html"}, b"<html>Home</html>")]:
            f = self.fetcher([robots, (200, {}, b"syllabus")])
            self.assertEqual(f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])[2], b"syllabus")

    def test_cross_host_redirect_rejected_before_fetch(self):
        f = self.fetcher([(404, {}, b""), (302, {"Location": "https://other.org/secret"}, b"")])
        with self.assertRaisesRegex(FetchError, "outside reviewed"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        self.assertEqual(f.request.call_count, 2)

    def test_same_origin_robots_redirect_to_html(self):
        f = self.fetcher([(307, {"Location": "https://exam.gov.bd"}, b""),
                         (200, {"Content-Type": "text/html"}, b"<html>Homepage</html>"),
                         (200, {}, b"syllabus")])
        result = f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        self.assertEqual(result[3], "html_not_robots")
        self.assertEqual(f.request.call_count, 3)

    def test_cross_origin_robots_redirect_is_refused(self):
        f = self.fetcher([(307, {"Location": "https://other.org/robots.txt"}, b"")])
        with self.assertRaisesRegex(FetchError, "outside its origin"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        self.assertEqual(f.request.call_count, 1)

    def test_redirect_target_checks_robots(self):
        f = self.fetcher([(200, {}, b"User-agent: *\nDisallow: /private\n"),
                          (302, {"Location": "/private"}, b"")])
        with self.assertRaisesRegex(FetchError, "Disallowed"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])

    def test_429_stops_host(self):
        f = self.fetcher([(404, {}, b""), (429, {}, b"")])
        with self.assertRaisesRegex(FetchError, "HTTP 429"):
            f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        with self.assertRaisesRegex(FetchError, "Host stopped"):
            f.fetch("https://exam.gov.bd/b", ["https://exam.gov.bd/"])
        self.assertEqual(f.request.call_count, 2)

    def test_crawl_delay(self):
        f = self.fetcher([(200, {}, b"User-agent: *\nCrawl-delay: 8\n"), (200, {}, b"ok")])
        f.fetch("https://exam.gov.bd/a", ["https://exam.gov.bd/"])
        self.assertEqual(f.request.call_args.args[1], 8)

    def test_html_preserves_bangla_tables_and_deduplicates_pdf_links(self):
        body = '''<nav>Unrelated syllabus</nav><main><h1>Exam</h1><h2>বাংলা</h2>
        <p>ব্যাকরণ</p><table><tr><th>Subject</th><th>Marks</th></tr>
        <tr><td>বাংলা</td><td>৩০</td></tr></table><object data="/syllabus.pdf"></object>
        <a href="/syllabus.pdf#view">Download</a><script>Bad content</script></main>'''
        result = html_content(body.encode(), "https://exam.gov.bd/a", "main")
        self.assertEqual(result["tables"][0][1], ["বাংলা", "৩০"])
        self.assertEqual(len(result["links"]), 1)
        self.assertEqual(result["sections"][0]["heading"], "বাংলা")
        self.assertNotIn("Unrelated", result["text"])
        self.assertNotIn("Bad content", result["text"])

    def test_layout_change_is_failure(self):
        with self.assertRaisesRegex(FetchError, "no longer matches"):
            html_content(b"<body>Homepage</body>", "https://exam.gov.bd/a", "main")

    def test_blank_pdf_needs_ocr(self):
        writer = PdfWriter()
        writer.add_blank_page(width=100, height=100)
        out = io.BytesIO()
        writer.write(out)
        result = pdf_content(out.getvalue())
        self.assertEqual(result["pages"][0]["quality"], "needs_ocr")
        self.assertEqual(result["pages"][0]["page"], 1)

    def test_reference_only_never_fetches(self):
        s = self.source()
        s["mode"] = "reference_only"
        with tempfile.TemporaryDirectory() as directory:
            r = collect(s, None, Path(directory), {})
        self.assertEqual(r["status"], "reference_only")
        self.assertEqual(r["documents"], [])

    def test_failed_pdf_keeps_successful_page_and_error(self):
        s = self.source()
        f = self.fetcher([(404, {}, b""),
                         (200, {"Content-Type": "text/html"}, b'<main><h1>Exam</h1><a href="/a.pdf">PDF</a></main>'),
                         (404, {}, b"")])
        with tempfile.TemporaryDirectory() as directory:
            r = collect(s, f, Path(directory), {})
        self.assertEqual(r["status"], "partial")
        self.assertEqual(len(r["documents"]), 1)
        self.assertIn("404", r["errors"][0]["message"])

    def test_malformed_pdf_is_reported(self):
        s = self.source()
        f = self.fetcher([(404, {}, b""),
                         (200, {"Content-Type": "text/html"}, b'<main><a href="/a.pdf">PDF</a></main>'),
                         (200, {"Content-Type": "application/pdf"}, b"%PDF-1.7\ninvalid")])
        with tempfile.TemporaryDirectory() as directory:
            r = collect(s, f, Path(directory), {})
        self.assertEqual(r["status"], "partial")
        self.assertEqual(len(r["errors"]), 1)

    def test_external_pdf_is_linked_but_not_fetched(self):
        s = self.source()
        f = self.fetcher([(404, {}, b""),
                         (200, {"Content-Type": "text/html"}, b'<main><a href="https://other.org/a.pdf">PDF</a></main>')])
        with tempfile.TemporaryDirectory() as directory:
            r = collect(s, f, Path(directory), {})
        self.assertEqual(r["status"], "collected")
        self.assertEqual(f.request.call_count, 2)
        self.assertEqual(r["documents"][0]["links"][0]["url"], "https://other.org/a.pdf")

    def test_bound_reports_pending_pdf(self):
        s = self.source()
        s["max_documents"] = 1
        f = self.fetcher([(404, {}, b""),
                         (200, {"Content-Type": "text/html"}, b'<main><a href="/a.pdf">PDF</a></main>')])
        with tempfile.TemporaryDirectory() as directory:
            r = collect(s, f, Path(directory), {})
        self.assertEqual(r["status"], "partial")
        self.assertEqual(r["pending_urls"], ["https://exam.gov.bd/a.pdf"])

    def test_coverage_does_not_claim_complete(self):
        result = coverage({"families": [{"id": "bcs"}, {"id": "bank"}]}, [])
        self.assertTrue(all(r["status"] == "gap" and not r["complete"] for r in result))


if __name__ == "__main__":
    unittest.main()
