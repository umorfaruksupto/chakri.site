package main

import (
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/ingest/boardcatalog"
	"github.com/strelov1/freehire/internal/ingest/sources"
)

func TestEmbeddedListIsValidAndUnique(t *testing.T) {
	rows, err := parseList(defaultList)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 100 {
		t.Fatalf("only %d rows", len(rows))
	}
	registry := sources.Taxonomy()
	boards, names := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if err := boardcatalog.Validate(toInput(r), registry); err != nil {
			t.Errorf("%s: %v", r.company, err)
		}
		if boards[r.board] {
			t.Errorf("duplicate board %s", r.board)
		}
		if names[r.company] {
			t.Errorf("duplicate company %s", r.company)
		}
		boards[r.board], names[r.company] = true, true
	}
}

// knownCategories is the sector vocabulary of the list. A category is only a label (it picks
// no provider except govt-portal, govt-site and ats:*), so a typo would silently start a new sector and
// fall out of every --category=... run; this keeps the labels closed.
var knownCategories = map[string]bool{
	"software": true, "ecommerce": true, "fintech": true, "telecom": true, "hardware": true,
	"bank": true, "finance": true, "ngo": true, "conglomerate": true, "pharma": true,
	"health": true, "energy": true, "university": true, "college": true, "govt": true,
	"company": true, "insurance": true, "capital-market": true, "research": true,
	"govt-portal": true, "govt-site": true,
}

func TestEmbeddedListUsesKnownCategories(t *testing.T) {
	rows, err := parseList(defaultList)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if !knownCategories[r.category] && !strings.HasPrefix(r.category, "ats:") {
			t.Errorf("%s: unknown category %q", r.company, r.category)
		}
	}
}

func TestParseListRejectsMalformedRows(t *testing.T) {
	for _, bad := range []string{"bank | only two", "bank | | https://x.bd", "a | b | c | d"} {
		if _, err := parseList(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
