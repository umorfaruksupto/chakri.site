package sources

import (
	"context"
	"fmt"
	stdhtml "html"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// The university keeps its entire archive on the home page. Read the dated
// cards before fetching details; a random slice of its archive misses live jobs.
func (st *ccpSite) dhakaUniversity(ctx context.Context, e CompanyEntry, seen func(string) bool) ([]Job, error) {
	root, err := st.html(ctx, st.base.String())
	if err != nil {
		return nil, err
	}
	jobs, cards := dhakaUniversityCards(root, time.Now())
	if cards == 0 {
		return nil, fmt.Errorf("Dhaka University: listing has no dated job cards")
	}
	for i := range jobs {
		j := &jobs[i]
		j.Company = e.Company
		if seen(j.ExternalID) {
			j.SeenRefresh = true
			continue
		}
		root, err := st.html(ctx, j.URL)
		if err != nil {
			continue // The listing still supplies the title, deadline and official link.
		}
		var attachment string
		walk(root, func(n *html.Node) bool {
			if n.Type == html.ElementNode && n.Data == "div" && strings.Contains(" "+Attr(n, "class")+" ", " content-single ") {
				_, body, _ := ccpPageContent(n)
				j.Description += body
			}
			if n.Type == html.ElementNode && n.Data == "a" && strings.Contains(Attr(n, "href"), "/storage/circular/") {
				attachment = ccpResolve(st.base, Attr(n, "href"))
			}
			return true
		})
		if attachment != "" {
			j.Description += `<p><a href="` + stdhtml.EscapeString(attachment) + `">Official circular</a></p>`
			if data, err := st.text(ctx, attachment); err == nil {
				if text, err := circularText(ctx, []byte(data)); err == nil {
					j.Description += "<pre>" + stdhtml.EscapeString(text) + "</pre>"
				}
			}
		}
		j.Description = sanitizeHTML(j.Description)
	}
	return jobs, ctx.Err()
}

func dhakaUniversityCards(root *html.Node, now time.Time) ([]Job, int) {
	var jobs []Job
	seen := map[string]bool{}
	cards := 0
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "div" || !strings.Contains(" "+Attr(n, "class")+" ", " card-block-info ") {
			return true
		}
		var title, link, published string
		var deadline *time.Time
		closed := false
		walk(n, func(child *html.Node) bool {
			if child.Type != html.ElementNode {
				return true
			}
			if child.Data == "a" && title == "" && strings.HasPrefix(Attr(child, "href"), "https://jobs.du.ac.bd/job_details/") {
				title, link = ccpClean(textContent(child)), Attr(child, "href")
			}
			if child.Data == "li" {
				text := ccpClean(textContent(child))
				if strings.HasPrefix(text, "Deadline:") {
					deadline = ccpDeadline(text)
					closed = strings.Contains(text, "(Closed)")
				}
				if strings.HasPrefix(text, "Posted on:") {
					published = strings.TrimSpace(strings.TrimPrefix(text, "Posted on:"))
				}
			}
			return true
		})
		if link == "" || deadline == nil {
			return false
		}
		cards++
		if closed || !now.Before(deadline.AddDate(0, 0, 1)) || bdLowSkillTitle(title, "") || seen[link] {
			return false
		}
		seen[link] = true
		end := deadline.AddDate(0, 0, 1).Add(-time.Second)
		jobs = append(jobs, Job{
			ExternalID: ccpID(link), URL: link, Title: title,
			Location: "Dhaka, Bangladesh", FallbackCountries: []string{"bd"},
			Category: bdCategory(title, ""), EmploymentType: "full_time",
			ApplicationDeadline: &end, PostedAt: NotFuture(parseRFC3339OrDate(published)),
			Description: teletalkBody([][2]string{{"Post", title}, {"Deadline", deadline.Format(time.DateOnly)}, {"Official vacancy", link}}),
		})
		return false
	})
	return jobs, cards
}
