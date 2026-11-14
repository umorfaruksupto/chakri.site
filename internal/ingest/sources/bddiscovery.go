package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/time/rate"
)

// NewBDDiscoveryClient identifies the same product token whose robots rules
// discovery checks. No browser impersonation or external search credentials.
func NewBDDiscoveryClient() *Client {
	client := NewClient()
	client.userAgent = "chakri/0.1 (+https://chakri.site)"
	return client
}

// bdDiscoverySite confines discovery to a reviewed source, honours its robots
// rules, and spaces all reads. It never fetches the employer links it collects.
type bdDiscoverySite struct {
	http    TextGetter
	base    *url.URL
	rules   robotsRules
	limiter *rate.Limiter
}

func newBDDiscoverySite(ctx context.Context, c TextGetter, origin string) (*bdDiscoverySite, error) {
	base, err := url.Parse(origin)
	if err != nil {
		return nil, err
	}
	body, err := c.GetText(ctx, origin+"/robots.txt")
	if err != nil {
		var status *StatusError
		if !errors.As(err, &status) || (status.Code != http.StatusNotFound && status.Code != http.StatusGone) {
			return nil, fmt.Errorf("discovery robots: %w", err)
		}
	}
	rules := parseRobots(body, ccpRobotsToken)
	interval := max(1500*time.Millisecond, rules.delay)
	return &bdDiscoverySite{http: c, base: base, rules: rules, limiter: rate.NewLimiter(rate.Every(interval), 1)}, nil
}

func (s *bdDiscoverySite) text(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != s.base.Scheme || u.Host != s.base.Host {
		return "", fmt.Errorf("discovery URL outside reviewed source: %s", raw)
	}
	if !s.rules.allowed(u.RequestURI()) {
		return "", fmt.Errorf("discovery URL disallowed by robots.txt: %s", raw)
	}
	if err := s.limiter.Wait(ctx); err != nil {
		return "", err
	}
	return s.http.GetText(ctx, raw)
}

func (s *bdDiscoverySite) GetJSON(ctx context.Context, raw string, out any) error {
	body, err := s.text(ctx, raw)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(body), out)
}

// DiscoverBDUniversities reads the official UGC public and private registers.
// Only institution names and published website addresses become leads. The
// international register is excluded because it also lists institutions abroad.
func DiscoverBDUniversities(ctx context.Context, c TextGetter) ([]BoardLead, error) {
	site, err := newBDDiscoverySite(ctx, c, "https://ugc.gov.bd")
	if err != nil {
		return nil, err
	}
	var leads []BoardLead
	var failures []error
	for _, kind := range []string{"public", "private"} {
		raw := "https://ugc.gov.bd/universities/" + kind + "-universities"
		body, err := site.text(ctx, raw)
		if err == nil {
			var found []BoardLead
			found, err = bdUniversityLeads(body, raw)
			leads = append(leads, found...)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", raw, err))
		}
	}
	return MergeBoardLeads(leads), errors.Join(failures...)
}

func bdUniversityLeads(body, evidence string) ([]BoardLead, error) {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var page string
	bdgWalk(root, func(n *html.Node) {
		if value := bdgAttr(n, "data-page"); value != "" {
			page = value
		}
	})
	var data struct {
		Component string `json:"component"`
		Props     struct {
			Universities []struct {
				Name    string `json:"name_en"`
				Website string `json:"website"`
			} `json:"universities"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(page), &data); err != nil {
		return nil, fmt.Errorf("read UGC register: %w", err)
	}
	if data.Component != "Frontend/UniversityList" || len(data.Props.Universities) == 0 {
		return nil, errors.New("UGC register missing university records")
	}
	var leads []BoardLead
	for _, university := range data.Props.Universities {
		website := strings.TrimSpace(university.Website)
		if website == "" || strings.TrimSpace(university.Name) == "" {
			continue
		}
		if !strings.Contains(website, "://") {
			website = "https://" + strings.TrimPrefix(website, "//")
		}
		if board, ok := bdEmployerBoard(website); ok {
			leads = append(leads, BoardLead{Provider: CompanyCareerPageProvider, Board: board, Company: university.Name, EvidenceURL: evidence, Hits: 1})
		}
	}
	if len(leads) == 0 {
		return nil, errors.New("UGC register has no usable institution websites")
	}
	return leads, nil
}
