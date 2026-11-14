package sources

import (
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Read a link's deadline from its own table row, using the labelled column.
// This also keeps bank tables with external application links from advertising
// a stale role merely because the bank has not removed its row yet.
func ccpTableRowDeadline(link *html.Node) *time.Time {
	var row, table *html.Node
	for parent := link.Parent; parent != nil; parent = parent.Parent {
		if parent.Data == "tr" && row == nil {
			row = parent
		}
		if parent.Data == "table" {
			table = parent
			break
		}
	}
	if row == nil || table == nil {
		return nil
	}
	column := -1
	walk(table, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "tr" {
			return true
		}
		i := 0
		for cell := n.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != html.ElementNode || (cell.Data != "th" && cell.Data != "td") {
				continue
			}
			switch strings.ToLower(ccpClean(textContent(cell))) {
			case "closing date", "deadline", "application deadline":
				column = i
			}
			i++
		}
		return false
	})
	if column < 0 {
		return nil
	}
	i := 0
	for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
		if cell.Type != html.ElementNode || (cell.Data != "th" && cell.Data != "td") {
			continue
		}
		if i == column {
			return ccpDeadline("Deadline: " + ccpClean(textContent(cell)))
		}
		i++
	}
	return nil
}

// NGO and university career pages often put the title and dates in table cells
// beside a PDF labelled only "Download". Those dated rows are stronger evidence
// than the PDF's opaque filename; don't require a year in the download label.
func ccpTableCirculars(root *html.Node, page *url.URL, company string, now time.Time) []Job {
	var jobs []Job
	walk(root, func(table *html.Node) bool {
		if table.Type != html.ElementNode || table.Data != "table" {
			return true
		}
		titleCol, deadlineCol, publishedCol := -1, -1, -1
		seen := map[string]bool{}
		walk(table, func(row *html.Node) bool {
			if row.Type != html.ElementNode || row.Data != "tr" {
				return true
			}
			var cells []*html.Node
			for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type == html.ElementNode && (cell.Data == "th" || cell.Data == "td") {
					cells = append(cells, cell)
				}
			}
			for i, cell := range cells {
				if cell.Data != "th" {
					continue
				}
				switch strings.ToLower(ccpClean(textContent(cell))) {
				case "job title", "position", "post name":
					titleCol = i
				case "deadline", "closing date", "application deadline":
					deadlineCol = i
				case "publication date", "published date", "opening date":
					publishedCol = i
				}
			}
			if titleCol < 0 || deadlineCol < 0 || titleCol >= len(cells) || deadlineCol >= len(cells) {
				return false
			}
			title := ccpClean(textContent(cells[titleCol]))
			deadline := ccpDeadline("Deadline: " + ccpClean(textContent(cells[deadlineCol])))
			if deadline == nil || !now.Before(deadline.AddDate(0, 0, 1)) || title == "" || bdLowSkillTitle(title, "") {
				return false
			}
			var pdf string
			walk(row, func(n *html.Node) bool {
				if n.Type == html.ElementNode && n.Data == "a" {
					link := ccpResolve(page, Attr(n, "href"))
					if u, err := url.Parse(link); err == nil && strings.HasSuffix(strings.ToLower(u.Path), ".pdf") && ccpSameSite(page, link) {
						pdf = link
					}
				}
				return true
			})
			if pdf == "" || seen[pdf] {
				return false
			}
			seen[pdf] = true
			end := deadline.AddDate(0, 0, 1).Add(-time.Second)
			j := Job{
				ExternalID: ccpID(pdf), URL: pdf, Title: title, Company: company,
				ApplicationDeadline: &end, FallbackCountries: []string{"bd"}, Category: bdCategory(title, ""),
				Description: teletalkBody([][2]string{{"Post", title}, {"Deadline", deadline.Format(time.DateOnly)}, {"Official circular", pdf}}),
			}
			if publishedCol >= 0 && publishedCol < len(cells) {
				j.PostedAt = NotFuture(parseRFC3339OrDate(ccpClean(textContent(cells[publishedCol]))))
			}
			jobs = append(jobs, j)
			return false
		})
		return false
	})
	return jobs
}
