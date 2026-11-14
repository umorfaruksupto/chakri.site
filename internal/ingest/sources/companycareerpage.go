package sources

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"log"
	"math/rand/v2"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/time/rate"

	"github.com/strelov1/freehire/internal/dict/location"
	"github.com/strelov1/freehire/internal/ingest/atsboard"
	"github.com/strelov1/freehire/internal/ingest/atsdetect"
)

// CompanyCareerPageProvider is the provider key of the company career page crawler.
const CompanyCareerPageProvider = "company_career_page_crawler"

// companyCareerPage crawls a company's OWN career page — no ATS, no aggregator. The board is
// the company's website or career-page URL; the crawler works out the rest:
//
//  1. read robots.txt and stay out of what it disallows, pacing to its Crawl-delay;
//  2. find the listing: the board URL itself, else the homepage link whose text or address
//     says careers/jobs/vacancies, else a handful of conventional paths;
//  3. take postings from the listing: inline schema.org JobPosting blocks first, then every
//     same-site link that looks like a single vacancy, following "next page" links;
//  4. read each new vacancy page: its JobPosting ld+json when there is one, otherwise the
//     page's own heading and body — accepted only if the page reads like a vacancy.
//
// A page whose vacancies sit behind an ATS is reported as such (the error names the provider
// and board to add instead), because the dedicated adapter reads that platform's API and is
// strictly better than scraping its widget. A page that renders its listing with JavaScript
// yields nothing here; the Scrapling tier is the route for those (scraplingtier.go).
type companyCareerPage struct {
	http   companyCareerPageHTTP
	render HTMLGetter
	maxNew int
	every  time.Duration
}

type companyCareerPageHTTP interface {
	HTMLGetter
	TextGetter
}

const (
	ccpMaxNew      = 120 // new vacancy pages read per run
	ccpMaxLinks    = 400 // vacancy links considered per run
	ccpMaxPages    = 5   // listing pages followed
	ccpMaxListings = 6   // listing pages started from, landing pages' lists included
	ccpWorkers     = 2
	ccpMinInterval = 1500 * time.Millisecond
	ccpMaxDelay    = 10 * time.Second // a larger Crawl-delay is capped, not obeyed to the hour
	ccpRobotsToken = "chakri"
)

// NewCompanyCareerPage builds the crawler over the shared HTTP client.
func NewCompanyCareerPage(c companyCareerPageHTTP) Source {
	return companyCareerPage{http: c, maxNew: ccpMaxNew, every: ccpMinInterval}
}

func (companyCareerPage) Provider() string { return CompanyCareerPageProvider }

// unknownOrigin: the board is any company's site.
func (companyCareerPage) unknownOrigin() {}

func (s companyCareerPage) Fetch(ctx context.Context, e CompanyEntry) ([]Job, error) {
	return s.crawl(ctx, e, func(string) bool { return false })
}

func (s companyCareerPage) FetchNew(ctx context.Context, e CompanyEntry, seen func(string) bool) ([]Job, error) {
	if seen == nil {
		seen = func(string) bool { return false }
	}
	return s.crawl(ctx, e, seen)
}

// ccpSite is one crawl's view of a company's site: where it is, what each of its hosts' robots.txt
// allows and the limiter that spaces requests. It is the only way this crawler fetches a page,
// which is what makes two rules hold everywhere: it never leaves the employer's site, and it
// never reads a host it has not asked. A site's careers subdomain has its own robots.txt.
type ccpSite struct {
	s       companyCareerPage
	base    *url.URL
	limiter *rate.Limiter

	mu     sync.Mutex
	robots map[string]robotsRules
}

func (st *ccpSite) html(ctx context.Context, raw string) (*html.Node, error) {
	if err := st.admit(ctx, raw); err != nil {
		return nil, err
	}
	return st.s.http.GetHTML(ctx, raw)
}

// text fetches a non-HTML document (a sitemap) under the same rules as html.
func (st *ccpSite) text(ctx context.Context, raw string) (string, error) {
	if err := st.admit(ctx, raw); err != nil {
		return "", err
	}
	return st.s.http.GetText(ctx, raw)
}

// admit is the gate every request passes: on the employer's site, open in robots.txt, paced.
func (st *ccpSite) admit(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", raw, err)
	}
	if !ccpSameSite(st.base, raw) {
		return fmt.Errorf("%s: off the employer's site", raw)
	}
	if rules := st.rulesFor(ctx, u); !rules.allowed(u.EscapedPath()) {
		return fmt.Errorf("%s: disallowed by robots.txt", raw)
	}
	return st.limiter.Wait(ctx)
}

func (s companyCareerPage) crawl(ctx context.Context, e CompanyEntry, seen func(string) bool) ([]Job, error) {
	base, err := ccpBoardURL(e.Board)
	if err != nil {
		return nil, err
	}
	st := &ccpSite{s: s, base: base, limiter: rate.NewLimiter(rate.Every(s.every), 1)}
	if base.Hostname() == "jobs.du.ac.bd" {
		return st.dhakaUniversity(ctx, e, seen)
	}
	if base.Hostname() == "career.modhumotibank.net" {
		return st.modhumotiBank(ctx, e)
	}

	listings, offsite, err := st.findListings(ctx)
	if err != nil && base.Scheme == "https" && ccpCertificateError(err) {
		// Many Bangladeshi sites serve a certificate for the wrong name or a chain nothing
		// trusts while still answering plain HTTP. These are public pages read without a
		// credential; verification is never turned off.
		base.Scheme = "http"
		listings, offsite, err = st.findListings(ctx)
	}
	// A site with no findable jobs page may still list its vacancies in its sitemap, which is
	// tried below before this is reported.
	noCareerPage := errors.Is(err, errCCPNoCareerPage)
	if err != nil && !noCareerPage {
		return nil, fmt.Errorf("%s: %w", CompanyCareerPageProvider, err)
	}
	findErr := err

	var (
		inline  []Job
		links   []string
		visited = map[string]bool{}
		atsHit  = ccpRecognizeAll(offsite)
	)
	for i := 0; i < len(listings); i++ {
		next := listings[i]
		for page := 0; page < ccpMaxPages && next != "" && !visited[next]; page++ {
			visited[next] = true
			root, err := st.html(ctx, next)
			if err != nil {
				if page == 0 {
					log.Printf("%s: listing %s: %v", CompanyCareerPageProvider, next, err)
				}
				break
			}
			pageURL, _ := url.Parse(next)
			if hit := ccpDetectATS(root); hit != "" && atsHit == "" {
				atsHit = hit
			}
			inline = append(inline, ccpInlinePostings(root, pageURL, e.Company)...)
			inline = append(inline, ccpPDFCirculars(root, pageURL, e.Company, time.Now())...)
			inline = append(inline, ccpLinkedOutVacancies(root, pageURL, e.Company)...)
			links = append(links, ccpVacancyLinks(pageURL, root, base)...)
			if page == 0 {
				// A careers landing page often points at the list one step further on.
				for _, sub := range ccpSubListings(pageURL, root, base) {
					if !ccpContains(listings, sub) && len(listings) < ccpMaxListings {
						listings = append(listings, sub)
					}
				}
			}
			next = ccpNextPage(pageURL, root)
		}
	}
	if len(links) == 0 && len(inline) == 0 {
		links = st.sitemapVacancies(ctx, time.Now())
	}
	if noCareerPage && len(links) == 0 {
		if s.render != nil {
			return s.renderedCrawl(ctx, e, seen)
		}
		return nil, fmt.Errorf("%s: %w", CompanyCareerPageProvider, findErr)
	}
	links = ccpDedupe(links)
	if len(links) > ccpMaxLinks {
		links = links[:ccpMaxLinks]
	}

	var refresh []Job
	var fresh []string
	for _, l := range links {
		id := ccpID(l)
		if seen(id) {
			refresh = append(refresh, Job{ExternalID: id, URL: l, Company: e.Company, SeenRefresh: true})
			continue
		}
		fresh = append(fresh, l)
	}
	rand.Shuffle(len(fresh), func(i, j int) { fresh[i], fresh[j] = fresh[j], fresh[i] })
	if deferred := len(fresh) - s.maxNew; deferred > 0 {
		log.Printf("%s: %s: %d new vacancy pages past this run's bound of %d, deferred", CompanyCareerPageProvider, e.Company, deferred, s.maxNew)
		fresh = fresh[:s.maxNew]
	}
	read := fetchDetails(fresh, ccpWorkers, func(l string) (Job, bool) { return st.detail(ctx, e, l) })
	var expanded []Job
	for _, j := range read {
		expanded = append(expanded, splitCircular(j, circularHTMLText(j.Description))...)
	}
	read = expanded
	inline = st.readCirculars(ctx, inline, seen)

	jobs := append(refresh, read...)
	for _, j := range inline {
		if !seen(j.ExternalID) {
			jobs = append(jobs, j)
		} else {
			jobs = append(jobs, Job{ExternalID: j.ExternalID, URL: j.URL, Company: e.Company, SeenRefresh: true})
		}
	}
	jobs, abroad := ccpKeepCountry(jobs, ccpCountry(e.Region))
	if abroad > 0 {
		log.Printf("%s: %s: %d postings located outside %s, dropped", CompanyCareerPageProvider, e.Company, abroad, strings.ToUpper(ccpCountry(e.Region)))
	}
	if err := ctx.Err(); err != nil {
		return jobs, err
	}
	if len(jobs) == 0 && atsHit != "" {
		return nil, fmt.Errorf("%s: %s hosts its vacancies on %s — add that board with its own provider instead", CompanyCareerPageProvider, e.Company, atsHit)
	}
	if len(jobs) == 0 {
		if s.render != nil {
			return s.renderedCrawl(ctx, e, seen)
		}
		// A crawl that finds nothing still counts as healthy, so this line is the only record
		// of the difference between "no vacancies today" and "cannot read this site".
		log.Printf("%s: %s: no postings: listings=%v offsite=%v vacancy-links=%d", CompanyCareerPageProvider, e.Company, listings, offsite, len(links))
	}
	return jobs, nil
}

// Only an accessible but empty HTML page reaches this fallback; HTTP refusals
// remain failures. Robots and pacing continue through ccpSite.
func (s companyCareerPage) renderedCrawl(ctx context.Context, e CompanyEntry, seen func(string) bool) ([]Job, error) {
	s.http = renderedCareerHTTP{HTMLGetter: s.render, TextGetter: s.http}
	s.render = nil
	return s.crawl(ctx, e, seen)
}

type renderedCareerHTTP struct {
	HTMLGetter
	TextGetter
}

func (st *ccpSite) readCirculars(ctx context.Context, jobs []Job, seen func(string) bool) []Job {
	var out []Job
	for _, j := range jobs {
		if !strings.Contains(strings.ToLower(j.URL), ".pdf") || seen(j.ExternalID) {
			out = append(out, j)
			continue
		}
		body, err := st.text(ctx, j.URL)
		if err != nil {
			log.Printf("%s: circular %s: %v", CompanyCareerPageProvider, j.URL, err)
			out = append(out, j)
			continue
		}
		text, err := circularText(ctx, []byte(body))
		if err != nil {
			log.Printf("%s: unreadable circular %s: %v", CompanyCareerPageProvider, j.URL, err)
			out = append(out, j)
			continue
		}
		j.Description += "<pre>" + stdhtml.EscapeString(text) + "</pre>"
		if deadline := ccpDeadline(text); deadline != nil {
			j.ApplicationDeadline = deadline
		}
		if j.ApplicationDeadline != nil && j.ApplicationDeadline.AddDate(0, 0, 1).Before(time.Now()) {
			continue
		}
		out = append(out, splitCircular(j, text)...)
	}
	return out
}

// rulesFor reads a host's robots.txt once. A missing or unreadable file allows everything, the
// convention; a Crawl-delay slows the limiter, capped so one site cannot stall the fleet.
func (st *ccpSite) rulesFor(ctx context.Context, u *url.URL) robotsRules {
	st.mu.Lock()
	defer st.mu.Unlock()
	host := strings.ToLower(u.Host)
	if rules, ok := st.robots[host]; ok {
		return rules
	}
	if st.robots == nil {
		st.robots = map[string]robotsRules{}
	}
	var rules robotsRules
	robotsURL := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/robots.txt"}).String()
	if body, err := st.s.http.GetText(ctx, robotsURL); err == nil {
		rules = parseRobots(body, ccpRobotsToken)
		if d := min(rules.delay, ccpMaxDelay); d > st.s.every {
			st.limiter.SetLimit(rate.Every(d))
		}
	}
	st.robots[host] = rules
	return rules
}

var (
	// ccpProbePaths are tried in order when the homepage links no careers page. The later ones
	// are how universities, banks and public bodies in Bangladesh name theirs, PHP sites included.
	ccpProbePaths = []string{"/careers", "/career", "/jobs", "/join-us", "/vacancies", "/career-opportunities", "/work-with-us", "/about/careers",
		"/job-circular", "/recruitment", "/vacancy", "/job-opportunities", "/employment", "/career.php", "/careers.php", "/jobs.php"}

	// ccpCareerHost is a host that exists to recruit: career.x, jobs.x, recruitment.x.
	ccpCareerHost = regexp.MustCompile(`(?i)^(?:www\.)?(?:e-?)?(?:careers?|jobs?|recruit(?:ment)?|hiring)\.`)
	// ccpCareerSegment is a path segment that names a jobs page.
	ccpCareerSegment = regexp.MustCompile(`(?i)(?:^|/)(?:careers?|jobs?|vacanc(?:y|ies)|recruitment|job[-_]?(?:list|circular|openings?)|current[-_]?(?:openings?|opportunities|vacanc(?:y|ies))|career[-_]?opportunit(?:y|ies)|join[-_]?us|work[-_]?with[-_]?us|nijog|niyog)(?:[./?]|$)`)
	// ccpCareerLabel is link text that says "jobs here", whole.
	ccpCareerLabel = regexp.MustCompile(`(?i)^(?:careers?|jobs?|vacanc(?:y|ies)|recruitment|job circulars?|available jobs|current (?:openings?|opportunities|vacanc(?:y|ies))|career opportunit(?:y|ies)|careers? at .+|join us|join our team|work with us|we.?re hiring|নিয়োগ(?: বিজ্ঞপ্তি)?|ক্যারিয়ার|চাকরি)$`)
	// ccpCareerWord finds the same in longer text, as a whole word: "opening" alone is also
	// how a bank says "account opening", and "circular" how it says "regulatory circular".
	ccpCareerWord = regexp.MustCompile(`(?i)\b(?:careers?|jobs?|vacanc(?:y|ies)|recruitment)\b|নিয়োগ|ক্যারিয়ার|চাকরি`)
	// ccpNotCareer is what a link is about when it merely shares a word with hiring.
	ccpNotCareer = regexp.MustCompile(`(?i)account|loan|deposit|credit|debit|\bcard\b|\bdps\b|\bfd\b|scheme|insurance|investor|shareholder|annual|report|\bcsr\b|/blog|/news|/press|/feedback|/notices?/|login|sign-?in|register`)
)

// ccpCareerScore says how much a link looks like the company's jobs page; 0 is not.
func ccpCareerScore(raw, text string) int {
	u, err := url.Parse(raw)
	if err != nil {
		return 0
	}
	text = ccpClean(text)
	if academicHost(u.Hostname()) && strings.Contains(strings.ToLower(u.Path+" "+text), "notice") {
		return 4
	}
	if ccpNotCareer.MatchString(u.Path + " " + text) {
		return 0
	}
	score := 0
	if ccpCareerHost.MatchString(u.Hostname()) {
		score += 5
	}
	if ccpCareerSegment.MatchString(u.Path) {
		score += 4
	}
	switch {
	case ccpCareerLabel.MatchString(text):
		score += 4
	case ccpCareerWord.MatchString(text):
		score += 2
	}
	return score
}

// findListings returns the pages to read postings from, best first, and any careers link that
// leaves the site, which is never read but can name the ATS behind it. A board that names a path
// is the listing; a recruiting host is one itself; a bare site is searched for its careers link
// and then probed at conventional paths.
func (st *ccpSite) findListings(ctx context.Context) (listings, offsite []string, err error) {
	if p := strings.Trim(st.base.Path, "/"); p != "" {
		return []string{st.base.String()}, nil, nil
	}
	root, err := st.html(ctx, st.base.String())
	if err != nil {
		return nil, nil, fmt.Errorf("homepage %s: %w", st.base, err)
	}
	listings, offsite = ccpCareerLinks(st.base, root)
	if ccpCareerHost.MatchString(st.base.Hostname()) {
		listings = append([]string{st.base.String()}, listings...)
	}
	if len(listings) > 0 {
		return listings, offsite, nil
	}
	home := ccpClean(teletalkVisibleText(root))
	for _, p := range ccpProbePaths {
		cand := (&url.URL{Scheme: st.base.Scheme, Host: st.base.Host, Path: p}).String()
		page, err := st.html(ctx, cand)
		if err == nil && ccpRealCareerPage(page, home) {
			return []string{cand}, offsite, nil
		}
	}
	if len(offsite) > 0 {
		return nil, offsite, nil
	}
	return nil, nil, fmt.Errorf("%w on %s", errCCPNoCareerPage, st.base.Host)
}

var errCCPNoCareerPage = errors.New("no career page found")

const (
	ccpMaxSitemaps   = 4                    // sitemap documents read per run, index included
	ccpSitemapMaxAge = 180 * 24 * time.Hour // a vacancy page last changed before this is not read
)

// ccpSitemapJobish is a sub-sitemap that holds vacancies (WordPress job plugins publish
// job_listing-sitemap.xml, others jobs-sitemap.xml), read before the rest of an index.
var ccpSitemapJobish = regexp.MustCompile(`(?i)job|career|vacanc|recruit|circular|position`)

// sitemapVacancies is the fallback for a site whose pages the crawler cannot find a listing
// in: the vacancy URLs its sitemap names. The sitemaps are those robots.txt declares, else
// /sitemap.xml; an index is followed job-ish sub-sitemaps first, within ccpMaxSitemaps.
// Every sitemap and every page found through one goes through the same robots/same-site gate.
// A URL whose lastmod is older than ccpSitemapMaxAge is skipped: a sitemap keeps every page
// the site ever had, and a plain vacancy page often states no deadline that would expire it.
func (st *ccpSite) sitemapVacancies(ctx context.Context, now time.Time) []string {
	queue := append([]string(nil), st.rulesFor(ctx, st.base).sitemaps...)
	if len(queue) == 0 {
		queue = []string{(&url.URL{Scheme: st.base.Scheme, Host: st.base.Host, Path: "/sitemap.xml"}).String()}
	}
	seen := map[string]bool{}
	var out []string
	for read := 0; len(queue) > 0 && read < ccpMaxSitemaps; {
		sm := strings.TrimSpace(queue[0])
		queue = queue[1:]
		if sm == "" || seen[sm] {
			continue
		}
		seen[sm] = true
		read++
		body, err := st.text(ctx, sm)
		if err != nil {
			continue
		}
		doc, err := decodeSitemapBody([]byte(body))
		if err != nil {
			continue
		}
		var jobish, other []string
		for _, s := range doc.Sitemaps {
			loc := strings.TrimSpace(s.Loc)
			switch {
			case loc == "" || seen[loc] || !ccpSameSite(st.base, loc):
			case ccpSitemapJobish.MatchString(loc):
				jobish = append(jobish, loc)
			default:
				other = append(other, loc)
			}
		}
		queue = append(append(jobish, queue...), other...)
		for _, entry := range doc.URLs {
			loc := strings.TrimSpace(entry.Loc)
			u, err := url.Parse(loc)
			if err != nil || u.Host == "" || ccpIsFile(loc) || !ccpSameSite(st.base, loc) {
				continue
			}
			if mod := parseRFC3339OrDate(strings.TrimSpace(entry.LastMod)); mod != nil && now.Sub(*mod) > ccpSitemapMaxAge {
				continue
			}
			// A disallowed entry is dropped here and not merely refused on fetch, so a sitemap
			// that names only closed paths counts as finding nothing.
			if ccpLooksLikeVacancy(u, u) && st.rulesFor(ctx, u).allowed(u.EscapedPath()) {
				out = append(out, loc)
			}
		}
	}
	return out
}

// ccpKeepCountry drops the postings that state a place outside the board's country. Several
// Bangladeshi software houses publish their Japan, Norway or Switzerland vacancies on the same
// careers page, and chakri.site carries jobs in Bangladesh only. A posting's countries are its
// structured ones, else what its location line names; one that names no country stays, under
// the board's fallback country. Liveness-only refreshes carry no location and always stay.
func ccpKeepCountry(jobs []Job, country string) ([]Job, int) {
	kept := jobs[:0]
	dropped := 0
	for _, j := range jobs {
		if j.SeenRefresh {
			kept = append(kept, j)
			continue
		}
		countries := j.Countries
		if len(countries) == 0 && j.Location != "" {
			countries = location.ParseIn(j.Location, []string{country}).Countries
		}
		if len(countries) > 0 && !ccpContains(countries, country) {
			dropped++
			continue
		}
		kept = append(kept, j)
	}
	return kept, dropped
}

// ccpRealCareerPage tells a jobs page from a site that answers every path with a 200: it must
// differ from the homepage and say in its title or main heading that it is about jobs.
func ccpRealCareerPage(root *html.Node, home string) bool {
	if ccpClean(teletalkVisibleText(root)) == home {
		return false
	}
	title, _, _ := ccpPageContent(root)
	return ccpCareerWord.MatchString(title) || ccpCareerWord.MatchString(pageTitle(root))
}

// ccpCareerLinks ranks the homepage's anchors that talk about careers. Links that leave the site
// come back apart: they are usually an ATS, which the detector names, and they are never read.
func ccpCareerLinks(base *url.URL, root *html.Node) (same, other []string) {
	scores := map[string]int{}
	var order []string
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(Attr(n, "href"))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "tel:") {
			return true
		}
		abs := ccpResolve(base, href)
		if abs == "" || ccpIsFile(abs) {
			return true
		}
		score := ccpCareerScore(abs, textContent(n))
		if score == 0 {
			return true
		}
		if !ccpSameSite(base, abs) {
			if !ccpContains(other, abs) {
				other = append(other, abs)
			}
			return true
		}
		if _, ok := scores[abs]; !ok {
			order = append(order, abs)
		}
		scores[abs] = max(scores[abs], score)
		return true
	})
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	if len(order) > 3 {
		order = order[:3]
	}
	return order, other
}

// ccpRecognizeAll names the first ATS among links the crawler will not read.
func ccpRecognizeAll(links []string) string {
	for _, l := range links {
		if src, board, _, ok := atsboard.Recognize(l); ok {
			return src + " board " + board
		}
	}
	return ""
}

// ccpCertificateError reports a certificate this client will not trust. A refused or timed-out
// connection is not one, so a site that is merely down is not retried over plain HTTP.
func ccpCertificateError(err error) bool {
	return strings.Contains(err.Error(), "x509:") || strings.Contains(err.Error(), "tls: failed to verify")
}

var (
	ccpJobPath = regexp.MustCompile(`(?i)/(jobs?|careers?|vacanc(y|ies)|positions?|openings?|opportunit(y|ies)|circulars?|recruitment|apply|job[-_]?details?|job[-_]?view|view[-_]?job|vacancy[-_]?(preview|details?)|current[-_]?openings)/[^/?#]+`)
	// ccpJobQuery needs a name that means a job: a bare id= is how any site addresses anything.
	ccpJobQuery = regexp.MustCompile(`(?i)[?&](job_?id|vacancy_?id|position_?id|jid|circular_?id)=\w+`)
	// ccpNeverVacancy is a page no vacancy lives at, wherever in the site it sits.
	ccpNeverVacancy = regexp.MustCompile(`(?i)/(category|tag|tags|page|login|log-in|register|registration|user-registration|signup|sign-up|sign-in|search|filter|faq|faqs|how[-_]?to[-_]?apply|reset-password|forgot-password|terms|privacy|contact)(/|$)`)
	// ccpNotAVacan is a section that only rules a link out when nothing in its path says job:
	// Pathao publishes its vacancies under /blog/jobs/.
	ccpNotAVacan  = regexp.MustCompile(`(?i)/(life-at|culture|benefits|why-|about|blog|news|events?)(/|$)`)
	ccpNumericEnd = regexp.MustCompile(`/\d+/?$`)
)

// ccpVacancyLinks returns the same-site links on a listing page that look like ONE vacancy: a
// path with a job-ish segment followed by a slug, a job id in the query, or a numbered page on a
// host that exists to recruit. The page is proven a vacancy only when it is read (see detail), so
// this errs toward including.
func ccpVacancyLinks(page *url.URL, root *html.Node, site *url.URL) []string {
	var out []string
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(Attr(n, "href"))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "javascript:") {
			return true
		}
		abs := ccpResolve(page, href)
		if abs == "" || ccpIsFile(abs) || !ccpSameSite(site, abs) {
			return true
		}
		u, _ := url.Parse(abs)
		if abs == page.String() || strings.TrimRight(u.Path, "/") == strings.TrimRight(page.Path, "/") && u.RawQuery == "" {
			return true
		}
		if ccpLooksLikeVacancy(u, page) {
			out = append(out, abs)
		}
		return true
	})
	return out
}

func ccpLooksLikeVacancy(u, page *url.URL) bool {
	if ccpNeverVacancy.MatchString(u.Path) {
		return false
	}
	if ccpJobPath.MatchString(u.Path) {
		return true
	}
	if ccpNotAVacan.MatchString(u.Path) {
		return false
	}
	careerSite := ccpCareerHost.MatchString(u.Hostname()) || ccpCareerSegment.MatchString(page.Path) || ccpCareerSegment.MatchString(u.Path)
	if careerSite && ccpJobQuery.MatchString("?"+u.RawQuery) {
		return true
	}
	return ccpCareerHost.MatchString(u.Hostname()) && ccpNumericEnd.MatchString(u.Path)
}

// ccpNextPage finds a pagination link: rel=next, or an anchor reading Next / ›  / ».
func ccpNextPage(page *url.URL, root *html.Node) string {
	var next string
	walk(root, func(n *html.Node) bool {
		if next != "" {
			return false
		}
		if n.Type != html.ElementNode || (n.Data != "a" && n.Data != "link") {
			return true
		}
		href := strings.TrimSpace(Attr(n, "href"))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "javascript:") {
			return true
		}
		label := strings.ToLower(strings.TrimSpace(textContent(n)))
		if strings.Contains(strings.ToLower(Attr(n, "rel")), "next") || label == "next" || label == "next »" ||
			label == "›" || label == "»" || label == "next page" || label == "older" {
			if abs := ccpResolve(page, href); abs != "" && abs != page.String() {
				next = abs
			}
		}
		return true
	})
	return next
}

// ccpInlinePostings reads schema.org JobPosting blocks a listing page carries itself.
func ccpInlinePostings(root *html.Node, page *url.URL, company string) []Job {
	var out []Job
	for _, raw := range LDJobPostings(root) {
		var p sitemapldjsonPosting
		if json.Unmarshal(raw, &p) != nil || strings.TrimSpace(p.Title) == "" {
			continue
		}
		out = append(out, ccpFromPosting(p, page.String(), company, ""))
	}
	return out
}

var (
	// ccpCircularWords: a PDF on a jobs page is a circular only if its label says so. The
	// same page also carries annual reports, leave forms and codes of conduct.
	ccpCircularWords = regexp.MustCompile(`(?i)circular|recruit|vacanc|\bjobs?\b|\bposts?\b|position|officer|manager|engineer|lecturer|professor|faculty|teacher|নিয়োগ|বিজ্ঞপ্তি|পদ|প্রভাষক|অধ্যাপক|শিক্ষক`)
	ccpNotCircular   = regexp.MustCompile(`(?i)\bform\b|report|policy|policies|code of|\bagm\b|annual|guideline|prospectus|result|admit|syllabus|ফরম|ফলাফল|প্রবেশপত্র`)
	ccpYear          = regexp.MustCompile(`20\d{2}`)
)

// ccpPDFCirculars reads the shape banks, NGOs and public bodies use most: a jobs page listing
// circulars as PDFs, with no vacancy page behind them. The link text is the title. A page keeps
// old circulars up for years and a PDF states no machine-readable last date, so one counts only
// when its label or address names this year or the next.
func ccpPDFCirculars(root *html.Node, page *url.URL, company string, now time.Time) []Job {
	if !ccpCareerHost.MatchString(page.Hostname()) && !ccpCareerSegment.MatchString(page.Path) && !academicHost(page.Hostname()) {
		return nil
	}
	out := ccpTableCirculars(root, page, company, now)
	seen := map[string]bool{}
	for _, j := range out {
		seen[j.URL] = true
	}
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := strings.TrimSpace(Attr(n, "href"))
		if !strings.Contains(strings.ToLower(href), ".pdf") {
			return true
		}
		label := ccpClean(textContent(n))
		abs := ccpResolve(page, href)
		if abs == "" || seen[abs] || len(label) < 8 || !ccpCircularWords.MatchString(label) ||
			ccpNotCircular.MatchString(label) || bdgpNotVacancy.MatchString(bnNormalize(label)) || bdLowSkillTitle(label, "") || (!ccpNamesYear(label+" "+abs, now) && !(academicHost(page.Hostname()) && academicTitle.MatchString(label))) {
			return true
		}
		seen[abs] = true
		out = append(out, Job{
			ExternalID: ccpID(abs),
			URL:        abs,
			Title:      label,
			Company:    company,
			Description: teletalkBody([][2]string{
				{"Organisation", company}, {"Circular", label}, {"Official circular", abs},
				{"How to apply", "Qualifications, deadline and the way to apply are stated in the official circular."},
			}),
			FallbackCountries: []string{"bd"},
			Category:          bdCategory(label, ""),
		})
		return true
	})
	return out
}

var (
	// ccpSubListing is link text pointing at the list of vacancies.
	ccpSubListing = regexp.MustCompile(`(?i)^(?:vacant positions?|job openings?|available jobs|current (?:openings?|opportunities|vacanc(?:y|ies)|jobs)|open positions?|job circulars?|all jobs|view (?:all )?jobs|browse jobs|see (?:all )?(?:jobs|openings))$`)
	// ccpGenericTitle is a heading that names a page and not a post, or a board's category.
	ccpGenericTitle = regexp.MustCompile(`(?i)^(?:.*\bjobs in bangladesh|job details?|job description|careers?|jobs?|vacanc(?:y|ies)|current openings?|apply now|apply|join us)$`)
)

// ccpSubListings returns a landing page's links to its vacancy list.
func ccpSubListings(page *url.URL, root *html.Node, site *url.URL) []string {
	var out []string
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" || !ccpSubListing.MatchString(ccpClean(textContent(n))) {
			return true
		}
		abs := ccpResolve(page, strings.TrimSpace(Attr(n, "href")))
		if abs != "" && abs != page.String() && ccpSameSite(site, abs) && !ccpContains(out, abs) {
			out = append(out, abs)
		}
		return true
	})
	return out
}

// ccpLinkedOutVacancies reads an employer's own list of vacancies when each one applies through
// bdjobs, as many banks' do. The vacancy is the employer's statement on its own page, and the
// link is only followed by the visitor: bdjobs.com forbids crawling and is never fetched here
// (ccpSite.html refuses it twice over).
func ccpLinkedOutVacancies(root *html.Node, page *url.URL, company string) []Job {
	if !ccpCareerHost.MatchString(page.Hostname()) && !ccpCareerSegment.MatchString(page.Path) {
		return nil
	}
	var out []Job
	seen := map[string]bool{}
	walk(root, func(n *html.Node) bool {
		// Some banks publish title and deadline on a card, with only "Apply now"
		// on its external link. Read those facts locally, never the portal itself.
		if n.Type == html.ElementNode && strings.Contains(" "+Attr(n, "class")+" ", " career-job-card ") {
			var title, apply string
			walk(n, func(child *html.Node) bool {
				classes := " " + Attr(child, "class") + " "
				if strings.Contains(classes, " career-job-card-title ") {
					title = ccpClean(textContent(child))
				}
				if child.Data == "a" && strings.Contains(classes, " career-apply-btn ") {
					apply = ccpResolve(page, Attr(child, "href"))
				}
				return true
			})
			deadline := ccpDeadline(ccpClean(textContent(n)))
			if title == "" || apply == "" || seen[apply] || deadline == nil || !time.Now().Before(deadline.AddDate(0, 0, 1)) || bdLowSkillTitle(title, "") {
				return false
			}
			seen[apply] = true
			end := deadline.AddDate(0, 0, 1).Add(-time.Second)
			out = append(out, Job{
				ExternalID: ccpID(apply), URL: apply, Title: title, Company: company,
				ApplicationDeadline: &end, FallbackCountries: []string{"bd"}, Category: bdCategory(title, ""),
				Description: teletalkBody([][2]string{{"Post", title}, {"Deadline", deadline.Format(time.DateOnly)}, {"Listed on", page.String()}}),
			})
			return false
		}
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		abs := ccpResolve(page, strings.TrimSpace(Attr(n, "href")))
		u, err := url.Parse(abs)
		if abs == "" || err != nil || seen[abs] {
			return true
		}
		host := strings.ToLower(u.Hostname())
		if host != "bdjobs.com" && !strings.HasSuffix(host, ".bdjobs.com") {
			return true
		}
		if strings.Trim(u.Path, "/") == "" {
			return true // A link to the job board itself does not identify a vacancy.
		}
		title := ccpClean(textContent(n))
		if len(title) < 6 || strings.Contains(title, "://") || strings.HasPrefix(strings.ToLower(title), "www.") ||
			strings.EqualFold(title, strings.TrimPrefix(host, "www.")) || ccpGenericTitle.MatchString(title) || bdLowSkillTitle(title, "") {
			return true
		}
		deadline := ccpTableRowDeadline(n)
		if deadline != nil && !time.Now().Before(deadline.AddDate(0, 0, 1)) {
			return true
		}
		seen[abs] = true
		out = append(out, Job{
			ExternalID:          ccpID(abs),
			URL:                 abs,
			Title:               title,
			Company:             company,
			ApplicationDeadline: deadline,
			Description: teletalkBody([][2]string{
				{"Organisation", company}, {"Post", title}, {"Listed on", page.String()},
				{"How to apply", "This vacancy is listed on the employer's own careers page, which sends applicants to the page linked here."},
			}),
			FallbackCountries: []string{"bd"},
			Category:          bdCategory(title, ""),
		})
		return true
	})
	return out
}

func ccpNamesYear(s string, now time.Time) bool {
	for _, y := range ccpYear.FindAllString(s, -1) {
		if y == fmt.Sprint(now.Year()) || y == fmt.Sprint(now.Year()+1) {
			return true
		}
	}
	return false
}

// detail reads one vacancy page.
func (st *ccpSite) detail(ctx context.Context, e CompanyEntry, link string) (Job, bool) {
	root, err := st.html(ctx, link)
	if err != nil {
		return Job{}, false
	}
	country := ccpCountry(e.Region)
	var p sitemapldjsonPosting
	if ldJobPosting(root, &p) && strings.TrimSpace(p.Title) != "" {
		return ccpFromPosting(p, link, e.Company, country), true
	}
	title, body, text := ccpPageContent(root)
	if title == "" || ccpGenericTitle.MatchString(title) || !ccpReadsLikeVacancy(text) || bdLowSkillTitle(title, "") {
		return Job{}, false
	}
	deadline := ccpDeadline(text)
	if deadline != nil && deadline.AddDate(0, 0, 1).Before(time.Now()) {
		return Job{}, false // a page left up after its last date is not an open vacancy
	}
	loc := ccpField(text, "location", "job location", "work location", "workplace", "place of work")
	job := Job{
		ExternalID:  ccpID(link),
		URL:         link,
		Title:       title,
		Company:     e.Company,
		Location:    loc,
		Description: sanitizeHTML(body),
		Remote:      isRemote(loc) || isRemote(title),
		Category:    bdCategory(title, ""),
	}
	if country != "" {
		job.FallbackCountries = []string{country}
	}
	job.ApplicationDeadline = deadline
	return job, true
}

func ccpFromPosting(p sitemapldjsonPosting, link, company, country string) Job {
	if org := strings.TrimSpace(p.HiringOrganization.Name); org != "" {
		company = org
	}
	remote := strings.EqualFold(strings.TrimSpace(p.JobLocationType), "TELECOMMUTE")
	loc := p.location()
	j := Job{
		ExternalID:     ccpID(link),
		URL:            link,
		Title:          strings.TrimSpace(p.Title),
		Company:        company,
		Location:       loc,
		Countries:      p.countries(),
		Description:    sanitizeHTML(stdhtml.UnescapeString(p.Description)),
		Remote:         remote || isRemote(loc),
		WorkMode:       workModeFromRemote(remote),
		EmploymentType: schemaEmploymentRaw(p.EmploymentType),
		PostedAt:       NotFuture(parseRFC3339OrDate(p.DatePosted)),
		Category:       bdCategory(p.Title, ""),
	}
	if j.Countries == nil && country != "" {
		j.FallbackCountries = []string{country}
	}
	return j
}

var ccpSkipTags = map[string]bool{
	"script": true, "style": true, "nav": true, "header": true, "footer": true,
	"aside": true, "form": true, "noscript": true, "svg": true, "iframe": true,
}

// ccpPageContent returns the page's title (its first h1, else og:title, else <title>), its
// body as simple HTML blocks and the same as plain text. Navigation, headers, footers and
// forms are left out so menu text does not read as a job description.
func ccpPageContent(root *html.Node) (title, body, text string) {
	var h1 string
	var b, t strings.Builder
	var visit func(n *html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if ccpSkipTags[n.Data] {
				return
			}
			switch n.Data {
			case "h1":
				if h1 == "" {
					h1 = ccpClean(textContent(n))
				}
				return
			case "tr":
				var cells []string
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
						cells = append(cells, ccpClean(textContent(c)))
					}
				}
				row := strings.Join(cells, "  ")
				fmt.Fprintf(&b, "<p>%s</p>", stdhtml.EscapeString(row))
				t.WriteString(row + "\n")
				return
			case "h2", "h3", "h4", "h5", "h6", "p", "li", "dt", "dd", "td", "th", "blockquote":
				s := ccpClean(textContent(n))
				if s != "" {
					fmt.Fprintf(&b, "<%s>%s</%s>", n.Data, stdhtml.EscapeString(s), n.Data)
					t.WriteString(s)
					t.WriteByte('\n')
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(root)
	if t.Len() < 300 {
		// A page built from bare <div>s holds no block element the walk above collects.
		if plain := ccpBodyText(root); len(plain) > t.Len() {
			t.Reset()
			t.WriteString(plain)
			b.Reset()
			fmt.Fprintf(&b, "<p>%s</p>", stdhtml.EscapeString(plain))
		}
	}
	title = h1
	if title == "" {
		title = ccpClean(metaProperty(root, "og:title"))
	}
	if title == "" {
		title = ccpClean(pageTitle(root))
	}
	if i := strings.IndexAny(title, "|–—"); i > 3 {
		title = strings.TrimSpace(title[:i])
	}
	return title, b.String(), t.String()
}

// ccpBodyText is the page's visible text, without what ccpSkipTags leaves out.
func ccpBodyText(root *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && (ccpSkipTags[n.Data] || n.Data == "h1" || n.Data == "title") {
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
	return ccpClean(b.String())
}

func pageTitle(root *html.Node) string {
	var t string
	walk(root, func(n *html.Node) bool {
		if t != "" {
			return false
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			t = textContent(n)
			return false
		}
		return true
	})
	return t
}

var (
	ccpVacancyWords      = regexp.MustCompile(`(?i)responsibilit|requirement|qualification|how to apply|apply (now|online|before|through|via)|deadline|job (description|summary|context|nature)|educational|experience|vacancy|salary|employment status|looking for an?\b|to join our|applications? (?:till|until)|apply here|যোগ্যতা|অভিজ্ঞতা|আবেদন|বেতন|শেষ তারিখ|পদের নাম`)
	ccpWS                = regexp.MustCompile(`\s+`)
	ccpVacancyField      = regexp.MustCompile(`(?im)(?:^|\n)\s*(?:(?:job|work) location|job description|employment status|application deadline|closing date|salary|position|পদের নাম|বেতন|আবেদনের শেষ তারিখ)\s*(?::|：|\n|$)`)
	ccpRoleSection       = regexp.MustCompile(`(?im)(?:^|\n)\s*(?:key |job |educational )?(responsibilities|requirements|qualifications)\s*(?::|：|\n|$)`)
	ccpActiveRecruitment = regexp.MustCompile(`(?i)(?:we are|we're|is) looking for an?\b[^.\n]{1,140}(?:to join|apply)|applications? (?:till|until)\b|apply before\b`)
)

// Careers marketing and hiring guides also mention experience, qualifications and
// applying. Require a posting field, distinct role sections or an active invitation
// before counting those broader cues as evidence of a vacancy.
func ccpReadsLikeVacancy(text string) bool {
	if len(text) < 300 {
		return false
	}
	sections := map[string]bool{}
	for _, m := range ccpRoleSection.FindAllStringSubmatch(text, -1) {
		sections[strings.ToLower(m[1])] = true
	}
	if !ccpVacancyField.MatchString(text) && len(sections) < 2 && !ccpActiveRecruitment.MatchString(text) {
		return false
	}
	seen := map[string]bool{}
	for _, m := range ccpVacancyWords.FindAllString(text, -1) {
		seen[strings.ToLower(m)] = true
	}
	return len(seen) >= 2
}

func ccpClean(s string) string { return strings.TrimSpace(ccpWS.ReplaceAllString(s, " ")) }

// ccpField reads "Label: value" from page text for the first label that matches.
func ccpField(text string, labels ...string) string {
	for _, line := range strings.Split(text, "\n") {
		l := strings.ToLower(line)
		for _, label := range labels {
			if strings.HasPrefix(l, label) {
				rest := strings.TrimSpace(strings.TrimLeft(line[len(label):], " :–-\t"))
				if rest != "" && len(rest) <= 120 {
					return rest
				}
			}
		}
	}
	return ""
}

var (
	ccpDeadlineRe = regexp.MustCompile(`(?i)(?:deadline|last date|closing date|apply before|application deadline|applications? (?:till|until))[^0-9A-Za-z]{0,12}(\d{4}-\d{2}-\d{2}|\d{1,2}(?:st|nd|rd|th)?[\s,/.-]+[A-Za-z]{3,9}[\s,/.-]+\d{2,4}|[A-Za-z]{3,9}\s+\d{1,2}(?:st|nd|rd|th)?,?\s+\d{4}|\d{1,2}[/.-]\d{1,2}[/.-]\d{4})`)
	ccpOrdinal    = regexp.MustCompile(`(?i)(\d)(st|nd|rd|th)\b`)
	ccpDateLayout = []string{"2 January 2006", "2 Jan 2006", "2 January, 2006", "2-Jan-2006", "2-Jan-06", "2 Jan, 2006",
		"January 2, 2006", "Jan 2, 2006", "January 2 2006", "2/1/2006", "2-1-2006", "2.1.2006", "2006-01-02"}
)

// ccpBanglaDeadlineRe finds a last date stated in Bangla, for parseBanglaDate to read.
var ccpBanglaDeadlineRe = regexp.MustCompile(`(?:আবেদনের\s*)?শেষ\s*(?:তারিখ|সময়)[^\n]{0,60}`)

// ccpDeadline reads an application deadline stated in prose, day-first as Bangladeshi
// circulars write it. It returns nil rather than guess when nothing parses.
func ccpDeadline(text string) *time.Time {
	text = banglaToASCII(text)
	m := ccpDeadlineRe.FindStringSubmatch(text)
	if m == nil {
		if bn := ccpBanglaDeadlineRe.FindString(text); bn != "" {
			if t := bdgpDate(bn); t != nil {
				return t
			}
			if t, ok := parseBanglaDate(bn); ok {
				local := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, bdTZ)
				return &local
			}
		}
		return nil
	}
	raw := ccpWS.ReplaceAllString(ccpOrdinal.ReplaceAllString(strings.TrimSpace(m[1]), "$1"), " ")
	raw = strings.ReplaceAll(raw, ",", ", ")
	raw = ccpWS.ReplaceAllString(raw, " ")
	for _, layout := range ccpDateLayout {
		if t, err := time.Parse(layout, raw); err == nil {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, bdTZ)
			return &t
		}
	}
	return nil
}

// ccpDetectATS looks for an ATS widget or link on a careers page and names it as
// "provider board".
func ccpDetectATS(root *html.Node) string {
	var buf bytes.Buffer
	if html.Render(&buf, root) == nil {
		if provider, board, ok := atsdetect.Detect(buf.String()); ok {
			return provider + " board " + board
		}
	}
	var hit string
	walk(root, func(n *html.Node) bool {
		if hit != "" {
			return false
		}
		if n.Type != html.ElementNode {
			return true
		}
		for _, attr := range []string{"href", "src", "data-src"} {
			if v := Attr(n, attr); strings.HasPrefix(v, "http") {
				if src, board, _, ok := atsboard.Recognize(v); ok {
					hit = src + " board " + board
					return false
				}
			}
		}
		return true
	})
	return hit
}

func ccpBoardURL(board string) (*url.URL, error) {
	board = strings.TrimSpace(board)
	if board == "" {
		return nil, fmt.Errorf("%s: empty board", CompanyCareerPageProvider)
	}
	if !strings.Contains(board, "://") {
		board = "https://" + board
	}
	u, err := url.Parse(board)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%s: board %q is not a website address", CompanyCareerPageProvider, board)
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func ccpResolve(base *url.URL, href string) string {
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	u := base.ResolveReference(ref)
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

func ccpHost(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }

// ccpSameSite: the link's host is the site's host or a subdomain of it.
func ccpSameSite(site *url.URL, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	a, b := ccpHost(site.Hostname()), ccpHost(u.Hostname())
	return a == b || strings.HasSuffix(b, "."+a) || strings.HasSuffix(a, "."+b)
}

var ccpFileExt = regexp.MustCompile(`(?i)\.(pdf|docx?|xlsx?|pptx?|zip|rar|jpe?g|png|gif|svg|webp|mp4|css|js)(\?|$)`)

func ccpIsFile(raw string) bool { return ccpFileExt.MatchString(raw) }

func ccpContains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func ccpDedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range in {
		k := ccpCanonical(l)
		if !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	return out
}

// ccpCanonical strips what does not identify a page: fragment, tracking parameters, a
// trailing slash and the case of the host.
func ccpCanonical(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(strings.ToLower(k), "utm_") || k == "fbclid" || k == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

// ccpID is a stable posting identity: the canonical URL, hashed. A vacancy has no native id
// on a page we do not control, and the URL is what the employer links applicants to.
func ccpID(raw string) string {
	sum := sha1.Sum([]byte(ccpCanonical(raw)))
	return "p" + hex.EncodeToString(sum[:])[:16]
}

// ccpCountry is the fallback country for a board: its region when that is a two-letter
// code, else Bangladesh, which this crawler was built to cover.
func ccpCountry(region string) string {
	if r := strings.ToLower(strings.TrimSpace(region)); len(r) == 2 {
		return r
	}
	return "bd"
}
