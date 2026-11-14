package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/time/rate"
)

type bdDiscoveryFake struct {
	read func(string) (string, error)
	urls []string
}

func (f *bdDiscoveryFake) GetText(_ context.Context, raw string) (string, error) {
	f.urls = append(f.urls, raw)
	return f.read(raw)
}

func ugcDiscoveryPage(records string) string {
	return `<div data-page="` + stdhtml.EscapeString(`{"component":"Frontend/UniversityList","props":{"universities":`+records+`}}`) + `"></div>`
}

func TestBDUniversityLeads(t *testing.T) {
	page := ugcDiscoveryPage(`[
		{"name_en":"An Engineering University","website":"www.engineering.edu.bd"},
		{"name_en":"Missing Site","website":null},
		{"name_en":"Invalid Site","website":"javascript:alert(1)"},
		{"name_en":"Social Page","website":"https://facebook.com/example"},
		{"name_en":"Private Host","website":"https://127.0.0.1/"},
		{"name_en":"Credential URL","website":"https://user:pass@example.edu.bd/"},
		{"name_en":"Nested Careers","website":"https://example.edu.bd/about/careers"}
	]`)
	leads, err := bdUniversityLeads(page, "https://ugc.gov.bd/universities/public-universities")
	if err != nil {
		t.Fatal(err)
	}
	if len(leads) != 2 || leads[0].Board != "https://www.engineering.edu.bd/" || leads[1].Board != "https://example.edu.bd/about/careers" {
		t.Fatalf("leads = %+v", leads)
	}
	if leads[0].Company != "An Engineering University" || leads[0].EvidenceURL == "" || leads[0].Hits != 1 {
		t.Fatalf("missing provenance: %+v", leads[0])
	}
	for _, body := range []string{`<html>maintenance</html>`, ugcDiscoveryPage(`[]`), ugcDiscoveryPage(`[{"name_en":"No website"}]`)} {
		if _, err := bdUniversityLeads(body, "source"); err == nil {
			t.Errorf("unreadable register passed: %s", body)
		}
	}
}

func TestBDDiscoveryRobotsAndPacing(t *testing.T) {
	fake := &bdDiscoveryFake{read: func(raw string) (string, error) {
		if strings.HasSuffix(raw, "/robots.txt") {
			return "User-agent: *\nDisallow: /private\nCrawl-delay: 12", nil
		}
		return "public", nil
	}}
	site, err := newBDDiscoverySite(context.Background(), fake, "https://example.org")
	if err != nil {
		t.Fatal(err)
	}
	if site.limiter.Limit() != rate.Limit(1.0/12) {
		t.Fatalf("crawl delay capped: %v", site.limiter.Limit())
	}
	for _, raw := range []string{"https://example.org/private?x=1", "https://elsewhere.org/", "http://example.org/"} {
		if _, err := site.text(context.Background(), raw); err == nil {
			t.Errorf("admitted %s", raw)
		}
	}
	if len(fake.urls) != 1 {
		t.Fatalf("fetched forbidden URLs: %v", fake.urls)
	}
}

func TestBDDiscoveryRobotsFailureStopsReads(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		fake := &bdDiscoveryFake{read: func(raw string) (string, error) { return "", &StatusError{Code: code, URL: raw} }}
		if _, err := DiscoverBDBoards(context.Background(), fake, 1); err == nil {
			t.Errorf("robots status %d admitted crawl", code)
		}
		if len(fake.urls) != 1 {
			t.Fatalf("unexpected reads: %v", fake.urls)
		}
	}
	fake := &bdDiscoveryFake{}
	for _, pages := range []int{0, -1, 41} {
		if _, err := DiscoverBDBoards(context.Background(), fake, pages); err == nil {
			t.Errorf("admitted %d pages", pages)
		}
	}
}

type bdCircularJSONFake struct{ page int }

func (f *bdCircularJSONFake) GetJSON(_ context.Context, raw string, out any) error {
	if strings.Contains(raw, "/categories?") {
		return json.Unmarshal([]byte(`[{"id":1,"slug":"private-jobs"}]`), out)
	}
	f.page++
	if f.page == 2 {
		return errors.New("source unavailable")
	}
	posts := make([]bdgovtjobPost, bdgovtjobPerPage)
	for i := range posts {
		posts[i].Categories = []int{1}
		posts[i].Link = fmt.Sprintf("https://bdgovtjob.net/circular-%d", i)
		posts[i].Content.Rendered = `<a href="https://example.com/careers">Careers</a><a href="https://example.com/careers">Apply</a>`
	}
	body, _ := json.Marshal(posts)
	return json.Unmarshal(body, out)
}

func TestBDDiscoveryKeepsPartialResultsAndReportsFailure(t *testing.T) {
	leads, err := discoverBDCirculars(context.Background(), &bdCircularJSONFake{}, 2)
	if err == nil || !strings.Contains(err.Error(), "page 2") {
		t.Fatalf("err = %v", err)
	}
	if len(leads) != 1 || leads[0].Hits != bdgovtjobPerPage {
		t.Fatalf("leads = %+v", leads)
	}
}

func TestBDUniversitiesKeepsHealthyRegister(t *testing.T) {
	fake := &bdDiscoveryFake{read: func(raw string) (string, error) {
		switch {
		case strings.HasSuffix(raw, "robots.txt"):
			return "", &StatusError{Code: 404}
		case strings.Contains(raw, "public-universities"):
			return "", errors.New("down")
		case strings.Contains(raw, "private-universities"):
			return ugcDiscoveryPage(`[{"name_en":"University","website":"example.edu.bd"}]`), nil
		default:
			t.Fatalf("unplanned request: %s", raw)
			return "", nil
		}
	}}
	leads, err := DiscoverBDUniversities(context.Background(), fake)
	if err == nil || len(leads) != 1 {
		t.Fatalf("got %+v, %v", leads, err)
	}
}

func TestBDLeadsExcludeIncidentalAndForbiddenLinks(t *testing.T) {
	post := bdgovtjobPost{Link: "https://bdgovtjob.net/post", Categories: []int{1}}
	post.Content.Rendered = `<a href="//example.com/about/careers">Careers</a>
	<a href="https://example.com/about/careers">Apply</a>
	<a href="http://www.example.com/about/careers">Apply</a>
	<a href="https://newspaper.com/news/story">Read news</a>
	<a href="https://files.example.net/notice.pdf">Circular</a>
	<a href="https://erecruitment.bb.org.bd/">Apply</a>
	<a href="https://bdjobs.com/">Apply</a>`
	leads := post.leads(map[int]string{1: "private-jobs"})
	if len(leads) != 1 || leads[0].Board != "https://example.com/about/careers" || leads[0].Hits != 1 {
		t.Fatalf("leads = %+v", leads)
	}
}

func TestMergeBoardLeadsCollapsesSchemeAndWWW(t *testing.T) {
	leads := MergeBoardLeads([]BoardLead{
		{Provider: CompanyCareerPageProvider, Board: "http://www.example.edu.bd/", Company: "University", Hits: 1},
		{Provider: CompanyCareerPageProvider, Board: "https://example.edu.bd/", Company: "University", Hits: 1},
		{Provider: CompanyCareerPageProvider, Board: "https://example.edu.bd/jobs", Company: "University", Hits: 1},
	})
	if len(leads) != 2 || leads[0].Board != "https://example.edu.bd/" || leads[0].Hits != 2 || leads[0].Company != "University" {
		t.Fatalf("merged = %+v", leads)
	}
}

func TestBDRoundupDoesNotAssignOneCompanyToUnrelatedEmployers(t *testing.T) {
	post := bdgovtjobPost{Link: "https://bdgovtjob.net/post", Categories: []int{1}}
	post.Content.Rendered = `<a href="https://school-one.edu.bd/">School one</a><a href="https://school-two.edu.bd/">School two</a>`
	leads := post.leads(map[int]string{1: "private-jobs"})
	if len(leads) != 2 || leads[0].Company != "school-one.edu.bd" || leads[1].Company != "school-two.edu.bd" {
		t.Fatalf("roundup = %+v", leads)
	}
	if board, _ := bdEmployerBoard("https://example.org/jobs/123"); board != "https://example.org/" {
		t.Fatalf("job detail became listing: %s", board)
	}
}
