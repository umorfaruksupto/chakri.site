package main

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"

	"golang.org/x/net/publicsuffix"
)

type seedEvidence struct {
	CheckedOn string `json:"checked_on"`
	Records   []struct {
		Category        string   `json:"category"`
		Name            string   `json:"name"`
		Website         string   `json:"website"`
		CanonicalDomain string   `json:"canonical_domain"`
		AliasDomains    []string `json:"alias_domains"`
		Sources         []struct {
			URL       string `json:"url"`
			Publisher string `json:"publisher"`
		} `json:"sources"`
		WebsiteCheck struct {
			CheckedOn string `json:"checked_on"`
			Status    string `json:"status"`
		} `json:"website_check"`
	} `json:"records"`
}

func seedGroup(category string) string {
	switch category {
	case "company", "conglomerate", "ecommerce", "energy", "fintech", "hardware", "health", "pharma", "telecom":
		return "companies"
	case "bank", "finance", "insurance", "capital-market":
		return "financial_sector"
	case "ngo":
		return "ngos"
	default:
		return ""
	}
}

var legalNameWords = regexp.MustCompile(`\b(the|limited|ltd|plc|pvt|private|company|co|inc|corporation)\b`)

func seedNameKey(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), "&", " and ")
	name = legalNameWords.ReplaceAllString(name, "")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name)
}

func TestTargetSeedsHaveEvidenceAndNoEmployerAliases(t *testing.T) {
	data, err := os.ReadFile("bd-seed-evidence.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence seedEvidence
	if err := json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(time.DateOnly, evidence.CheckedOn); err != nil {
		t.Fatal(err)
	}
	rows, err := parseList(defaultList)
	if err != nil {
		t.Fatal(err)
	}
	byURL := make(map[string]row)
	counts := make(map[string]int)
	names := make(map[string]string)
	for _, r := range rows {
		group := seedGroup(r.category)
		if group == "" {
			continue
		}
		counts[group]++
		byURL[r.board] = r
		key := seedNameKey(r.company)
		if previous, ok := names[key]; ok {
			t.Errorf("same employer name: %q and %q", previous, r.company)
		}
		names[key] = r.company
	}
	for group, minimum := range map[string]int{"companies": 500, "financial_sector": 100, "ngos": 100} {
		if counts[group] < minimum {
			t.Errorf("%s has %d employers; need at least %d", group, counts[group], minimum)
		}
	}
	seen := make(map[string]bool)
	domains := make(map[string]string)
	for _, e := range evidence.Records {
		r, ok := byURL[e.Website]
		if !ok || r.company != e.Name || r.category != e.Category {
			t.Errorf("evidence does not match a target seed: %q", e.Name)
		}
		if seen[e.Website] {
			t.Errorf("duplicate evidence for %s", e.Website)
		}
		seen[e.Website] = true
		u, err := url.Parse(e.Website)
		if err != nil {
			t.Fatal(err)
		}
		_, registeredSuffix := publicsuffix.PublicSuffix(u.Hostname())
		if !registeredSuffix || (u.Scheme != "http" && u.Scheme != "https") {
			t.Errorf("invalid public website for %q: %s", e.Name, e.Website)
		}
		domain, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(u.Hostname()))
		if err != nil || domain != e.CanonicalDomain {
			t.Errorf("invalid canonical domain for %q: %q, %v", e.Name, domain, err)
		}
		for _, d := range append([]string{e.CanonicalDomain}, e.AliasDomains...) {
			if previous, ok := domains[d]; ok && previous != e.Name {
				t.Errorf("employers share domain/alias %s: %q and %q", d, previous, e.Name)
			}
			domains[d] = e.Name
		}
		if len(e.Sources) == 0 {
			t.Errorf("missing source for %q", e.Name)
		}
		for _, source := range e.Sources {
			u, err := url.Parse(source.URL)
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || source.Publisher == "" {
				t.Errorf("invalid source for %q: %+v", e.Name, source)
			}
		}
		if e.WebsiteCheck.CheckedOn != evidence.CheckedOn {
			t.Errorf("missing or stale website check for %q", e.Name)
		}
		switch e.WebsiteCheck.Status {
		case "response_received", "http_error", "network_error":
		default:
			t.Errorf("missing website result for %q", e.Name)
		}
	}
	for website := range byURL {
		if !seen[website] {
			t.Errorf("missing evidence for %s", website)
		}
	}
	// A target employer must not be counted again in a retained seed category.
	for _, r := range rows {
		if seedGroup(r.category) != "" {
			continue
		}
		website := r.board
		if !strings.Contains(website, "://") {
			website = "https://" + website
		}
		u, err := url.Parse(website)
		if err != nil {
			continue // Provider-specific board IDs are checked by catalog validation.
		}
		domain, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(u.Hostname()))
		if err == nil {
			if employer, ok := domains[domain]; ok {
				t.Errorf("target employer %q also appears as %q in %s", employer, r.company, r.category)
			}
		}
	}
}
