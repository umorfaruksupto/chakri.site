package sources

import (
	"context"
	"fmt"
	"net"
	"net/url"
	pathpkg "path"
	"sort"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

// BoardLead is an employer's own hiring page found through a circular that links to it.
type BoardLead struct {
	Provider    string `json:"provider"`
	Board       string `json:"board"`
	Company     string `json:"company"`
	Hits        int    `json:"hits"` // source records that linked to it
	EvidenceURL string `json:"evidence_url"`
}

// bdLeadSkip lists hosts that are linked from circulars but are no employer's hiring page.
// bdjobs.com disallows crawling (COMPLIANCE.md), so an employer's page hosted there stays a
// link for the visitor and never becomes a board.
var bdLeadSkip = []string{
	"bdjobs.com", "forms.gle", "docs.google.com", "drive.google.com", "dropbox.com",
	"bit.ly", "tinyurl.com", "wikipedia.org",
	"erecruitment.bb.org.bd", "alljobs.teletalk.com.bd", "unjobs.org",
	"chakri.com", "skill.jobs", "jobsbd.net", "reliefweb.int",
}

// DiscoverBDBoards walks recent circulars on bdgovtjob.net and returns the employer pages they
// link to. It reads a circular only for where it points and who it names: nothing of the
// site's text leaves this function, which is the difference between using an aggregator for
// discovery and republishing it (see COMPLIANCE.md).
func DiscoverBDBoards(ctx context.Context, c TextGetter, pages int) ([]BoardLead, error) {
	if pages < 1 || pages > 40 {
		return nil, fmt.Errorf("discovery pages must be between 1 and 40")
	}
	site, err := newBDDiscoverySite(ctx, c, "https://bdgovtjob.net")
	if err != nil {
		return nil, err
	}
	return discoverBDCirculars(ctx, site, pages)
}

func discoverBDCirculars(ctx context.Context, c JSONGetter, pages int) ([]BoardLead, error) {
	var cats []struct {
		ID   int    `json:"id"`
		Slug string `json:"slug"`
	}
	if err := c.GetJSON(ctx, bdgovtjobAPI+"/categories?per_page=100&_fields=id,slug", &cats); err != nil {
		return nil, fmt.Errorf("discover: categories: %w", err)
	}
	slugs := make(map[int]string, len(cats))
	for _, cat := range cats {
		slugs[cat.ID] = cat.Slug
	}

	var leads []BoardLead
	for page := 1; page <= pages; page++ {
		var posts []bdgovtjobPost
		u := fmt.Sprintf("%s/posts?per_page=%d&page=%d&_fields=id,link,title,content,categories", bdgovtjobAPI, bdgovtjobPerPage, page)
		if err := c.GetJSON(ctx, u, &posts); err != nil {
			return MergeBoardLeads(leads), fmt.Errorf("discover: page %d: %w", page, err)
		}
		for _, p := range posts {
			leads = append(leads, p.leads(slugs)...)
		}
		if len(posts) < bdgovtjobPerPage {
			break
		}
	}
	return MergeBoardLeads(leads), nil
}

// MergeBoardLeads combines source evidence and equivalent website addresses,
// preferring HTTPS when both schemes were published. Distinct paths survive.
func MergeBoardLeads(leads []BoardLead) []BoardLead {
	byBoard := map[string]BoardLead{}
	for _, lead := range leads {
		key, _ := BoardDedupeKey(CompanyEntry{Provider: lead.Provider, Board: lead.Board})
		if lead.Provider == CompanyCareerPageProvider {
			if u, err := url.Parse(lead.Board); err == nil {
				key = lead.Provider + "\x00" + ccpHost(u.Hostname()) + strings.TrimRight(u.Path, "/")
			}
		}
		if have, ok := byBoard[key]; ok {
			have.Hits += lead.Hits
			if have.Company == "" && lead.Company != "" {
				have.Company = lead.Company
			}
			if strings.HasPrefix(lead.Board, "https://") {
				have.Board = lead.Board
			}
			byBoard[key] = have
		} else {
			byBoard[key] = lead
		}
	}
	out := make([]BoardLead, 0, len(byBoard))
	for _, lead := range byBoard {
		out = append(out, lead)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Hits != out[j].Hits {
			return out[i].Hits > out[j].Hits
		}
		if out[i].Board != out[j].Board {
			return out[i].Board < out[j].Board
		}
		return out[i].Provider < out[j].Provider
	})
	return out
}

// leads keeps both the application portal and the employer's website. A portal
// opening for one recruitment must not hide the employer's other vacancies.
func (p bdgovtjobPost) leads(slugs map[int]string) []BoardLead {
	hiring := false
	for _, id := range p.Categories {
		if bdgovtjobNotJobs[slugs[id]] {
			return nil
		}
		hiring = hiring || bdgovtjobHiring[slugs[id]]
	}
	if !hiring {
		return nil
	}
	root, err := xhtml.Parse(strings.NewReader("<body>" + p.Content.Rendered + "</body>"))
	if err != nil {
		return nil
	}
	company := bdgovtjobSummary(root)["প্রতিষ্ঠানের নাম"]

	var out []BoardLead
	seen := map[string]bool{}
	base, err := url.Parse(p.Link)
	if err != nil {
		return nil
	}
	bdgWalk(root, func(n *xhtml.Node) {
		if !bdgIsElem(n, "a") {
			return
		}
		href := ccpResolve(base, strings.TrimSpace(bdgAttr(n, "href")))
		if slug, ok := TeletalkBoard(href); ok && !seen[slug] {
			seen[slug] = true
			// The adapter reads the body's real name from its own portal.
			out = append(out, BoardLead{Provider: TeletalkPortalProvider, Board: slug, Company: strings.ToUpper(slug), Hits: 1, EvidenceURL: p.Link})
			return
		}
		board, ok := bdEmployerBoard(href)
		if !ok || seen[board] {
			return
		}
		u, _ := url.Parse(href)
		// Ignore incidental links to news articles and file/CDN hosts. An
		// employer homepage or recognisable careers link is a discovery lead.
		if strings.Trim(u.Path, "/") != "" && ccpCareerScore(href, teletalkVisibleText(n)) == 0 {
			return
		}
		seen[board] = true
		provider := CompanyCareerPageProvider
		if govtBoard, ok := BDGovPortalBoard(board); ok {
			provider, board = BDGovPortalProvider, govtBoard
		}
		out = append(out, BoardLead{Provider: provider, Board: board, Company: bdLeadCompany(company, board), Hits: 1, EvidenceURL: p.Link})
	})
	// Roundup circulars can link several unrelated institutions. Their shared
	// summary heading is not each institution's name; retain the factual host
	// until its own crawler can read the employer's name.
	domains := map[string]bool{}
	for _, lead := range out {
		if lead.Provider != CompanyCareerPageProvider {
			continue
		}
		u, _ := url.Parse(lead.Board)
		domain, err := publicsuffix.EffectiveTLDPlusOne(u.Hostname())
		if err == nil {
			domains[domain] = true
		}
	}
	if len(domains) > 1 {
		for i := range out {
			if out[i].Provider == CompanyCareerPageProvider {
				out[i].Company = bdLeadCompany("", out[i].Board)
			}
		}
	}
	out = MergeBoardLeads(out)
	for i := range out {
		out[i].Hits = 1
	}
	return out
}

// bdEmployerBoard turns an apply link into a career-crawler board. A recruitment page keeps its
// path, so the crawler reads it as the listing; anything else (a PDF, one vacancy, a notice)
// falls back to the site, whose careers link the crawler finds itself.
func bdEmployerBoard(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Port() != "" || !strings.Contains(u.Hostname(), ".") || net.ParseIP(u.Hostname()) != nil {
		return "", false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for _, bad := range append(bdLeadSkip, bdgovtjobNotApply...) {
		if host == bad || strings.HasSuffix(host, "."+bad) {
			return "", false
		}
	}
	if strings.HasSuffix(host, ".teletalk.com.bd") {
		return "", false // a Teletalk host that is not a portal
	}
	if strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return "", false
	}
	site := url.URL{Scheme: u.Scheme, Host: host, Path: "/"}
	path := strings.TrimRight(u.Path, "/")
	if ccpCareerSegment.MatchString("/"+pathpkg.Base(path)) && !ccpNotCareer.MatchString(path) && !ccpIsFile(raw) {
		site.Path = path
	}
	return site.String(), true
}

// bdLeadCompany is the employer's name when the circular states one in its structured field, and
// otherwise the employer's own host: never the post's headline, which is the site's prose.
func bdLeadCompany(stated, board string) string {
	if n := utf8.RuneCountInString(stated); n > 1 && n <= 60 {
		return stated
	}
	raw := board
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return board
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
