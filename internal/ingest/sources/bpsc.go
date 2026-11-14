package sources

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// BPSC's current non-cadre circulars are linked from a static page, separately
// from the secretariat's own recruitment table. Do not crawl results or exams.
func bpscCircularRows(root *html.Node, page *url.URL) []bdgpRow {
	var rows []bdgpRow
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		label := ccpClean(textContent(n))
		link := ccpResolve(page, Attr(n, "href"))
		if strings.Contains(strings.ToLower(link), ".pdf") && strings.Contains(label, "বিজ্ঞপ্তির ক্রমিক") {
			rows = append(rows, bdgpRow{title: label, pdf: link, detail: page.String()})
		}
		return true
	})
	return rows
}
