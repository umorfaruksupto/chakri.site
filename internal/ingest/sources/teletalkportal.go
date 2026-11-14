package sources

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/time/rate"
)

// TeletalkPortalProvider is the provider key of the official government application portals.
const TeletalkPortalProvider = "teletalk_portal"

// teletalkPortal reads a government body's application portal, <agency>.teletalk.com.bd.
// Teletalk, the state operator, hosts most public-sector recruitment on one template, so this
// one adapter covers ministries, directorates, corporations, tax zones and district offices.
// The board is the agency's subdomain.
//
// The walk is the one an applicant takes, over public GET pages:
//
//	/               the body's name, its deadline and its circular PDFs
//	/circulars.php  the open circulars
//	/posts.php      each circular's POSTS, in English and Bangla
//
// So one Job is one post, not one circular: a circular's engineer and its cleaner are told
// apart, which is what section 1.1 of docs/bangladesh-sources.md asks for and what no reader of
// the circular PDF could do. A portal goes dark when its window closes, and the unseen sweep
// retires its postings. Before the window opens no post list exists yet, so the circular itself
// is yielded, with its PDF, and is replaced by its posts once they appear.
type teletalkPortal struct {
	http  teletalkHTTP
	every time.Duration
	// shared paces every portal together: they are many hosts on a few Teletalk servers. On
	// 2026-11-08, 37 of 98 portals timed out at ten parallel workers and none did when paced.
	shared *rate.Limiter
}

// teletalkHTTP adds the form post: some portals submit the circular choice by POST.
type teletalkHTTP interface {
	companyCareerPageHTTP
	HeaderFormPoster
}

// NewTeletalkPortal builds the adapter over the shared HTTP client.
func NewTeletalkPortal(c teletalkHTTP) Source {
	return teletalkPortal{http: c, every: ccpMinInterval, shared: rate.NewLimiter(rate.Every(ccpMinInterval), 1)}
}

func (teletalkPortal) Provider() string { return TeletalkPortalProvider }

// A portal belongs to one body, but a posting's employer is read from the portal itself.
func (teletalkPortal) aggregator() {}

var teletalkSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// TeletalkBoard returns the board for a URL on an agency portal, ok=false when it is not one.
// The operator's own hosts are not application portals.
func TeletalkBoard(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	slug, found := strings.CutSuffix(host, ".teletalk.com.bd")
	if !found || !teletalkSlug.MatchString(slug) || teletalkNotPortal[slug] {
		return "", false
	}
	return slug, true
}

// alljobs is the operator's own job portal, whose terms bar reuse (see COMPLIANCE.md); card
// and tbl serve admit cards and payments; bpsc runs a different site with no post list.
var teletalkNotPortal = map[string]bool{"www": true, "alljobs": true, "card": true, "tbl": true, "bpsc": true}

func (s teletalkPortal) Fetch(ctx context.Context, e CompanyEntry) ([]Job, error) {
	if !teletalkSlug.MatchString(e.Board) || teletalkNotPortal[e.Board] {
		return nil, fmt.Errorf("%s: board %q is not an agency portal", TeletalkPortalProvider, e.Board)
	}
	base := &url.URL{Scheme: "https", Host: e.Board + ".teletalk.com.bd", Path: "/"}
	limiter := s.shared
	if limiter == nil {
		limiter = rate.NewLimiter(rate.Every(s.every), 1)
	}
	st := &ccpSite{s: companyCareerPage{http: s.http, every: s.every}, base: base, limiter: limiter}

	home, err := st.html(ctx, base.String())
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", TeletalkPortalProvider, e.Board, err)
	}
	portal := teletalkReadHome(home, base, e.Company)
	if len(portal.ongoing) == 0 {
		return s.readPortal(ctx, st, base, portal, e.Board), nil
	}
	// A body that recruits repeatedly keeps each circular's portal in a folder of its own and
	// lists them here, ongoing apart from previous.
	var jobs []Job
	for _, sub := range portal.ongoing {
		page, err := st.html(ctx, sub.String())
		if err != nil {
			log.Printf("%s: %s: %s: %v", TeletalkPortalProvider, e.Board, sub, err)
			continue
		}
		jobs = append(jobs, s.readPortal(ctx, st, sub, teletalkReadHome(page, sub, portal.org), e.Board)...)
	}
	return jobs, nil
}

// readPortal walks one portal, the root of the host or one circular's folder.
func (s teletalkPortal) readPortal(ctx context.Context, st *ccpSite, base *url.URL, portal teletalkHome, board string) []Job {
	if portal.deadline != nil && portal.deadline.Before(time.Now()) {
		return nil // the window has closed; the sweep retires what was listed
	}

	var circulars []teletalkCircular
	if page, err := st.html(ctx, base.ResolveReference(&url.URL{Path: "circulars.php"}).String()); err == nil {
		circulars = teletalkReadCirculars(page, base)
	} else {
		log.Printf("%s: %s: circulars: %v", TeletalkPortalProvider, board, err)
	}

	var jobs []Job
	postsRead := 0
	for _, c := range circulars {
		page, link, err := s.readPostsPage(ctx, st, base, c)
		if err != nil {
			log.Printf("%s: %s: posts: %v", TeletalkPortalProvider, board, err)
			continue
		}
		posts := teletalkReadPosts(page)
		postsRead += len(posts)
		for _, p := range posts {
			if bdLowSkillTitle(p.title, p.bangla) {
				continue
			}
			jobs = append(jobs, portal.job(c, p, link))
		}
	}
	if postsRead == 0 && portal.deadline != nil {
		// Announced but not open, or a list this adapter could not read: either way the
		// recruitment is live and its PDF names the posts, so it is not left out.
		jobs = append(jobs, portal.notYetOpen(base.String())...)
	}
	return jobs
}

// readPostsPage submits the circular choice the way that portal's own form does, and returns
// the page with the address a visitor can open. A POST has no address of its own.
func (s teletalkPortal) readPostsPage(ctx context.Context, st *ccpSite, base *url.URL, c teletalkCircular) (*html.Node, string, error) {
	values := url.Values{"circular_id": {c.id}, "submitCircular": {""}}
	if !c.post {
		link := base.ResolveReference(&url.URL{Path: "posts.php", RawQuery: values.Encode()}).String()
		page, err := st.html(ctx, link)
		return page, link, err
	}
	target := base.ResolveReference(&url.URL{Path: "posts.php"})
	if rules := st.rulesFor(ctx, target); !rules.allowed(target.EscapedPath()) {
		return nil, "", fmt.Errorf("%s: disallowed by robots.txt", target)
	}
	if err := st.limiter.Wait(ctx); err != nil {
		return nil, "", err
	}
	page, err := s.http.PostFormWithHeaders(ctx, target.String(), nil, values)
	return page, base.ResolveReference(&url.URL{Path: "circulars.php"}).String(), err
}

type teletalkHome struct {
	org      string
	website  string
	deadline *time.Time
	pdfs     []teletalkPDF
	ongoing  []*url.URL
}

type teletalkPDF struct{ label, url string }

type teletalkCircular struct {
	id, no, pdf string
	dated       *time.Time
	post        bool // the portal's form submits by POST
}

type teletalkPost struct {
	title, bangla, circularNo string
	dated                     *time.Time
}

var (
	// teletalkDeadlineRe covers the three wordings of the template: "[Deadline: 10 Dec 2026
	// 04:59:59 PM]", "[Online Application Deadline: 25-Nov-2026 16:00:00]" and "Application
	// Deadline: 24/11/2024, 05:00 PM".
	teletalkDeadlineRe = regexp.MustCompile(`(?i)deadline\s*:\s*((?:\d{4}-\d{2}-\d{2}|\d{1,2}[ /-](?:[a-z]{3,9}|\d{1,2})[ /-]\d{4})(?:,?\s*(?:\d{1,2}:\d{2}(?::\d{2})?(?:\s*[AP]M)?|\d{1,2}\s*[AP]M))?)`)
	// A date with a named month, as the circular's own line writes it: "Dated: 04 November
	// 2026", "Dated:29 October 2026", "Dated 05 November 2026".
	teletalkDatedRe  = regexp.MustCompile(`(?i)dated\s*:?\s*(\d{1,2}[ /-](?:[a-z]{3,9}|\d{1,2})[ /-]\d{4})`)
	teletalkTitleRe  = regexp.MustCompile(`(?i)\s*[-|]\s*[^-|]*\|?\s*powered by.*$`)
	teletalkStartMsg = regexp.MustCompile(`(?i)\s*Circular No:\s*`)
	teletalkLayouts  = []string{
		"2 Jan 2006 03:04:05 PM", "2 January 2006 03:04:05 PM", "2-Jan-2006 15:04:05", "2-Jan-2006 15:04",
		"2/1/2006, 03:04 PM", "2/1/2006 03:04 PM", "2/1/2006, 15:04", "2 Jan 2006", "2 January 2006", "2-Jan-2006",
		"2/1/2006", "2-1-2006", "2006-01-02 3PM", "2006-01-02 3 PM",
		"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02",
	}
)

func teletalkParseDate(s string) (time.Time, bool) {
	s = ccpClean(s)
	for _, layout := range teletalkLayouts {
		if t, err := time.ParseInLocation(layout, s, bdTZ); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// teletalkDated reads a "Dated: ..." date as a pointer, nil when absent or in the future.
func teletalkDated(s string) *time.Time {
	m := teletalkDatedRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	t, ok := teletalkParseDate(m[1])
	if !ok {
		return nil
	}
	return NotFuture(&t)
}

func teletalkReadHome(root *html.Node, base *url.URL, fallback string) teletalkHome {
	h := teletalkHome{org: teletalkOrg(root, fallback)}
	text := teletalkVisibleText(root)
	for _, m := range teletalkDeadlineRe.FindAllStringSubmatch(text, -1) {
		if t, ok := teletalkParseDate(m[1]); ok && (h.deadline == nil || t.After(*h.deadline)) {
			end := t
			h.deadline = &end
		}
	}
	h.ongoing = teletalkOngoing(root, base)
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(Attr(n, "href"))
		switch {
		case strings.Contains(strings.ToLower(href), ".pdf"):
			if abs := ccpResolve(base, href); abs != "" {
				h.pdfs = append(h.pdfs, teletalkPDF{label: ccpClean(textContent(n)), url: abs})
			}
		case h.website == "" && strings.Contains(Attr(n, "class"), "mainlink"):
			h.website = href
		}
		return true
	})
	return h
}

// teletalkOngoing returns the folders under the page's "Ongoing Circular" legend. The
// "Previous Circular" fieldset beside it is the recruitment that has closed.
func teletalkOngoing(root *html.Node, base *url.URL) []*url.URL {
	var out []*url.URL
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "fieldset" {
			return true
		}
		var legend string
		walk(n, func(c *html.Node) bool {
			if c.Type == html.ElementNode && c.Data == "legend" {
				legend = textContent(c)
			}
			return legend == ""
		})
		if !strings.Contains(strings.ToLower(legend), "ongoing") {
			return false
		}
		walk(n, func(a *html.Node) bool {
			if a.Type != html.ElementNode || a.Data != "a" {
				return true
			}
			href := strings.TrimSpace(Attr(a, "href"))
			ref, err := url.Parse(href)
			if err != nil || href == "" || ref.Host != "" || strings.Contains(strings.ToLower(href), ".pdf") {
				return true
			}
			if !strings.HasSuffix(ref.Path, "/") {
				ref.Path += "/"
			}
			out = append(out, base.ResolveReference(ref))
			return true
		})
		return false
	})
	return out
}

// teletalkOrg reads the body's name from "Bangladesh Cable Shilpa Ltd - BCSL | Powered By
// Teletalk". A portal whose title does not name it keeps the catalog's company.
func teletalkOrg(root *html.Node, fallback string) string {
	if t := ccpClean(teletalkTitleRe.ReplaceAllString(pageTitle(root), "")); len(t) > 4 {
		return t
	}
	return fallback
}

// teletalkVisibleText is the page's text without its scripts and styles. The template keeps
// last year's dates in HTML comments, which a text walk never sees.
func teletalkVisibleText(root *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(root)
	return b.String()
}

func teletalkReadCirculars(root *html.Node, base *url.URL) []teletalkCircular {
	var out []teletalkCircular
	post := false
	walk(root, func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "form" && Attr(n, "id") == "circularForm" {
			post = strings.EqualFold(Attr(n, "method"), "post")
		}
		return true
	})
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "li" {
			return true
		}
		id := teletalkRadio(n, "circular_id")
		if id == "" {
			return true
		}
		c := teletalkCircular{id: id, no: teletalkCircularNo(Attr(n, "title")), dated: teletalkDated(Attr(n, "title")), post: post}
		walk(n, func(a *html.Node) bool {
			if a.Type == html.ElementNode && a.Data == "a" && strings.Contains(strings.ToLower(Attr(a, "href")), ".pdf") {
				c.pdf = ccpResolve(base, Attr(a, "href"))
			}
			return true
		})
		out = append(out, c)
		return false
	})
	return out
}

func teletalkReadPosts(root *html.Node) []teletalkPost {
	var out []teletalkPost
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "li" || teletalkRadio(n, "post_code") == "" {
			return true
		}
		p := teletalkPost{circularNo: teletalkCircularNo(Attr(n, "title")), dated: teletalkDated(Attr(n, "title"))}
		var english strings.Builder
		var visit func(*html.Node)
		visit = func(c *html.Node) {
			if c.Type == html.ElementNode && strings.Contains(Attr(c, "class"), "bangla_font") {
				p.bangla = strings.Trim(ccpClean(textContent(c)), "[] ")
				return
			}
			if c.Type == html.TextNode {
				english.WriteString(c.Data)
			}
			for k := c.FirstChild; k != nil; k = k.NextSibling {
				visit(k)
			}
		}
		visit(n)
		p.title = ccpClean(english.String())
		if p.title == "" {
			p.title = p.bangla
		}
		if p.title != "" {
			out = append(out, p)
		}
		return false
	})
	return out
}

// teletalkRadio returns the value of a radio input of that name under n.
func teletalkRadio(n *html.Node, name string) string {
	var v string
	walk(n, func(c *html.Node) bool {
		if v == "" && c.Type == html.ElementNode && c.Data == "input" && Attr(c, "name") == name {
			v = Attr(c, "value")
		}
		return v == ""
	})
	return v
}

// teletalkCircularNo reads "14.37...2580" from "Circular No: 14.37...2580, Dated: 04 November 2026".
func teletalkCircularNo(title string) string {
	s := teletalkStartMsg.ReplaceAllString(title, "")
	if i := strings.Index(strings.ToLower(s), ", dated"); i >= 0 {
		s = s[:i]
	}
	return ccpClean(s)
}

// teletalkID is stable across crawls. The portal's own circular and post codes are not
// trusted to be: they are opaque encrypted strings, while a circular's number and a post's
// name are what the government published.
func teletalkID(parts ...string) string {
	sum := sha1.Sum([]byte(strings.ToLower(strings.Join(parts, "\x00"))))
	return "t" + hex.EncodeToString(sum[:])[:16]
}

func (h teletalkHome) job(c teletalkCircular, p teletalkPost, link string) Job {
	no := p.circularNo
	if no == "" {
		no = c.no
	}
	dated := p.dated
	if dated == nil {
		dated = c.dated
	}
	var facts [][2]string
	facts = append(facts, [2]string{"Organisation", h.org}, [2]string{"Post", p.title})
	if p.bangla != "" && p.bangla != p.title {
		facts = append(facts, [2]string{"Post (Bangla)", p.bangla})
	}
	facts = h.commonFacts(facts, no, c.pdf)
	return Job{
		ExternalID:          teletalkID(no, p.title),
		URL:                 link,
		Title:               p.title,
		Company:             h.org,
		Countries:           []string{"bd"},
		Description:         teletalkBody(facts),
		PostedAt:            dated,
		ApplicationDeadline: h.deadline,
		Category:            bdCategory(p.title, p.bangla),
		CompanyWebsite:      teletalkWebsite(h.website),
	}
}

// notYetOpen yields one posting per announced circular; ids follow the PDF, so a portal that
// publishes a second circular adds a posting and does not rewrite the first.
func (h teletalkHome) notYetOpen(link string) []Job {
	pdfs := h.pdfs
	if len(pdfs) == 0 {
		pdfs = []teletalkPDF{{}}
	}
	out := make([]Job, 0, len(pdfs))
	for _, pdf := range pdfs {
		facts := h.commonFacts([][2]string{{"Organisation", h.org}}, "", pdf.url)
		facts = append(facts, [2]string{"Posts", "Named in the official circular."})
		out = append(out, Job{
			ExternalID:          teletalkID("announced", pdf.url),
			URL:                 link,
			Title:               "Recruitment circular: " + h.org,
			Company:             h.org,
			Countries:           []string{"bd"},
			Description:         teletalkBody(facts),
			PostedAt:            teletalkDated(pdf.label),
			ApplicationDeadline: h.deadline,
			Category:            "administration",
			CompanyWebsite:      teletalkWebsite(h.website),
		})
	}
	return out
}

func (h teletalkHome) commonFacts(facts [][2]string, circularNo, pdf string) [][2]string {
	if circularNo != "" {
		facts = append(facts, [2]string{"Circular", circularNo})
	}
	if h.deadline != nil {
		facts = append(facts, [2]string{"Application deadline", h.deadline.Format("2 January 2006, 3:04 PM") + " (Bangladesh time)"})
	}
	if pdf != "" {
		facts = append(facts, [2]string{"Official circular", pdf})
	}
	return append(facts, [2]string{"How to apply", "Apply online through this body's official Teletalk application portal. Qualifications, age limits and vacancies are stated in the official circular."})
}

// teletalkBody writes the facts as a body of our own: the portal has no job description, only
// a name and a PDF, and a posting with no body is withheld from search.
func teletalkBody(facts [][2]string) string {
	var b strings.Builder
	b.WriteString("<ul>")
	for _, f := range facts {
		fmt.Fprintf(&b, "<li><strong>%s:</strong> %s</li>", stdhtml.EscapeString(f[0]), stdhtml.EscapeString(f[1]))
	}
	b.WriteString("</ul>")
	return sanitizeHTML(b.String())
}

// teletalkWebsite keeps the body's own site from the portal's footer, never a Teletalk host.
func teletalkWebsite(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || strings.HasSuffix(strings.ToLower(u.Hostname()), "teletalk.com.bd") {
		return ""
	}
	return raw
}
