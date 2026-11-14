package main

import (
	"context"
	"errors"
	"html"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

type discoveryReader struct{ urls []string }

func (r *discoveryReader) GetText(_ context.Context, raw string) (string, error) {
	r.urls = append(r.urls, raw)
	if strings.Contains(raw, "bdgovtjob.net") {
		return "", errors.New("feed unavailable")
	}
	if strings.HasSuffix(raw, "robots.txt") {
		return "User-agent: *\nAllow: /", nil
	}
	return `<div data-page="` + html.EscapeString(`{"component":"Frontend/UniversityList","props":{"universities":[{"name_en":"A University","website":"www.example.edu.bd"}]}}`) + `"></div>`, nil
}

func TestDiscoverSourcesAreIndependentAndDeduplicated(t *testing.T) {
	reader := &discoveryReader{}
	leads, err := discover(context.Background(), reader, "all", 1)
	if err == nil || !strings.Contains(err.Error(), "circulars") {
		t.Fatalf("missing partial failure: %v", err)
	}
	if len(leads) != 1 || leads[0].Hits != 2 || leads[0].Board != "https://www.example.edu.bd/" {
		t.Fatalf("leads = %+v", leads)
	}
}

func TestDiscoverSelectedSourceAndReportCategories(t *testing.T) {
	reader := &discoveryReader{}
	if _, err := discover(context.Background(), reader, "universities", 1); err != nil {
		t.Fatal(err)
	}
	for _, raw := range reader.urls {
		if strings.Contains(raw, "bdgovtjob.net") {
			t.Fatalf("unselected source requested: %s", raw)
		}
	}
	if category(sources.BDGovPortalProvider) != "govt-site" || category(sources.TeletalkPortalProvider) != "govt-portal" {
		t.Fatal("report cannot be passed to seed-career-pages")
	}
}

func TestCoveredHomepagePreservesExistingCareerBoard(t *testing.T) {
	lead := sources.BoardLead{Provider: sources.CompanyCareerPageProvider, Board: "https://www.example.edu.bd/"}
	for _, board := range []string{"https://career.example.edu.bd/", "https://example.edu.bd/about/careers"} {
		if !coveredHomepage(lead, []sources.BoardLead{{Provider: lead.Provider, Board: board}}) {
			t.Errorf("homepage duplicates %s", board)
		}
	}
	for _, board := range []string{"https://another.edu.bd/", "https://notexample.edu.bd/", "https://example.edu.bd.evil.org/"} {
		if coveredHomepage(lead, []sources.BoardLead{{Provider: lead.Provider, Board: board}}) {
			t.Errorf("unrelated board suppressed discovery: %s", board)
		}
	}
	lead.Board = "https://example.edu.bd/recruitment"
	if coveredHomepage(lead, []sources.BoardLead{{Provider: lead.Provider, Board: "https://career.example.edu.bd/"}}) {
		t.Fatal("distinct recruiting page suppressed")
	}
}
