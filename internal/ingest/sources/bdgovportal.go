package sources

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"io"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"golang.org/x/net/html"
	"golang.org/x/time/rate"

	"github.com/strelov1/freehire/internal/dict/location"
)

// BDGovPortalProvider is the provider key of the Bangladesh national portal notice boards.
const BDGovPortalProvider = "bd_gov_portal"

// bdGovPortal reads the recruitment notices of a public body's own website on Bangladesh's
// national portal: ministries, divisions, directorates, authorities and district offices, all
// at <body>.gov.bd on one server-rendered template. The board is that host.
//
// Each site has two lists of the same shape (title, PDF, publish date, a "দেখুন" page):
//
//	/pages/jobs     the body's recruitment section
//	/pages/notices  everything else it announces, recruitment sometimes among it
//
// Both mostly carry what FOLLOWS a recruitment — results, exam schedules, appointment
// letters (নিয়োগপত্র), waiting lists — so a row is a vacancy only when its title is not one of
// those, and on the general notice board only when its title also says it is a circular.
// Both lists show their latest ten rows and no deadline, so a circular counts while it was
// published within bdgpMaxAge; the unseen sweep retires it once it drops off the list.
//
// The PDF remains the authority. Readable text and OCR feed explicit post splitting;
// an unreadable document keeps the circular title and official link.
type bdGovPortal struct {
	http   companyCareerPageHTTP
	every  time.Duration
	maxPDF int
	// shared paces every site together: they are thousands of hosts on a few national
	// portal servers, the reason teletalkPortal shares one limiter too.
	shared *rate.Limiter
	now    func() time.Time
}

const (
	bdgpMaxAge      = 45 * 24 * time.Hour
	bdgpMaxPDF      = 8 // circular PDFs read per site per run
	bdgpPDFLimit    = circularPDFLimit
	bdgpJobsPath    = "/pages/jobs"
	bdgpNoticesPath = "/pages/notices"
)

// NewBDGovPortal builds the adapter over the shared HTTP client.
func NewBDGovPortal(c companyCareerPageHTTP) Source {
	return bdGovPortal{http: c, every: ccpMinInterval, maxPDF: bdgpMaxPDF, shared: rate.NewLimiter(rate.Every(ccpMinInterval), 1), now: time.Now}
}

func (bdGovPortal) Provider() string { return BDGovPortalProvider }

var bdgpHost = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*\.)+gov\.bd$`)

// BDGovPortalBoard returns the board for an address on a national portal site: its host,
// lowercased and without www. ok=false for anything not under gov.bd.
func BDGovPortalBoard(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if !bdgpHost.MatchString(host) {
		return "", false
	}
	return host, true
}

func (s bdGovPortal) Fetch(ctx context.Context, e CompanyEntry) ([]Job, error) {
	return s.FetchNew(ctx, e, func(string) bool { return false })
}

func (s bdGovPortal) FetchNew(ctx context.Context, e CompanyEntry, seen func(string) bool) ([]Job, error) {
	host, ok := BDGovPortalBoard(e.Board)
	if !ok {
		return nil, fmt.Errorf("%s: board %q is not a gov.bd site", BDGovPortalProvider, e.Board)
	}
	if seen == nil {
		seen = func(string) bool { return false }
	}
	limiter := s.shared
	if limiter == nil {
		limiter = rate.NewLimiter(rate.Every(s.every), 1)
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	base := &url.URL{Scheme: "https", Host: host, Path: "/"}
	st := &ccpSite{s: companyCareerPage{http: s.http, every: s.every}, base: base, limiter: limiter}
	company := strings.TrimSpace(e.Company)
	if company == "" {
		company = host
	}

	var rows []bdgpRow
	var firstErr error
	read := 0
	for _, section := range []struct {
		path   string
		strict bool
	}{{bdgpJobsPath, false}, {bdgpNoticesPath, true}} {
		page := base.ResolveReference(&url.URL{Path: section.path})
		root, err := st.html(ctx, page.String())
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		read++
		for _, r := range bdgpReadRows(root, page) {
			if bdgpIsVacancy(r.title, section.strict) {
				rows = append(rows, r)
			}
		}
	}
	if strings.TrimPrefix(host, "www.") == "bpsc.gov.bd" {
		page := base.ResolveReference(&url.URL{Path: "/pages/static-pages/6ad5e44f3c97e6c4ab675017"})
		root, err := st.html(ctx, page.String())
		if err != nil {
			return nil, fmt.Errorf("BPSC current recruitment: %w", err)
		}
		rows = append(rows, bpscCircularRows(root, page)...)
		read++
	}
	if read == 0 {
		return nil, fmt.Errorf("%s: %s: %w", BDGovPortalProvider, host, firstErr)
	}

	var jobs []Job
	pdfs := 0
	added := map[string]bool{}
	for _, r := range rows {
		if (r.published == nil && strings.TrimPrefix(host, "www.") != "bpsc.gov.bd") || (r.published != nil && now().Sub(*r.published) > bdgpMaxAge) || bdgovtjobLowSkillOnly(r.title) {
			continue
		}
		id := bdgpID(host, r)
		if strings.Contains(r.detail, "/static-pages/") && r.pdf != "" {
			id = ccpID(r.pdf)
		}
		// The same circular is often posted to both lists, as two pages with two ids, and
		// sometimes with the PDF uploaded twice; one title published on one day is one circular.
		same := r.title
		if r.published != nil {
			same += "|" + r.published.Format("2006-01-02")
		}
		if added[id] || r.pdf != "" && added[r.pdf] || added[same] {
			continue
		}
		added[id], added[same] = true, true
		if r.pdf != "" {
			added[r.pdf] = true
		}
		link := r.detail
		if link == "" {
			link = r.pdf
		}
		if seen(id) {
			jobs = append(jobs, Job{ExternalID: id, URL: link, Company: company, SeenRefresh: true})
			continue
		}
		var text string
		if r.pdf != "" && pdfs < s.maxPDF {
			pdfs++
			text = s.pdfText(ctx, limiter, r.pdf)
		}
		job, ok := bdgpJob(r, id, link, company, text, now())
		if ok {
			jobs = append(jobs, splitCircular(job, text)...)
		}
	}
	return jobs, nil
}

type bdgpRow struct {
	title, pdf, detail string
	published          *time.Time
}

// bdgpReadRows reads the notice table: one <tr class="table-tr"> per notice, its cells named
// by data-column. The template keeps an older copy of the title and date in HTML comments,
// which the parser drops.
func bdgpReadRows(root *html.Node, page *url.URL) []bdgpRow {
	var rows []bdgpRow
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "tr" || !strings.Contains(Attr(n, "class"), "table-tr") {
			return true
		}
		var r bdgpRow
		walk(n, func(c *html.Node) bool {
			if c.Type != html.ElementNode {
				return true
			}
			switch {
			case c.Data == "td" && Attr(c, "data-column") == "title":
				r.title = ccpClean(textContent(c))
				return false
			case c.Data == "td" && Attr(c, "data-column") == "publish_date":
				r.published = bdgpDate(textContent(c))
				return false
			case c.Data == "a":
				href := strings.TrimSpace(Attr(c, "href"))
				abs := ccpResolve(page, href)
				switch {
				case abs == "":
				case strings.Contains(strings.ToLower(href), ".pdf"):
					if r.pdf == "" {
						r.pdf = abs
					}
				case strings.HasPrefix(href, "/pages/"):
					r.detail = abs
				}
			}
			return true
		})
		if r.title != "" {
			rows = append(rows, r)
		}
		return false
	})
	return rows
}

var bdgpDateRe = regexp.MustCompile(`(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})`)

// bdgpDate reads the template's publish date, "০১-০৩-২০২৬", day first.
func bdgpDate(s string) *time.Time {
	m := bdgpDateRe.FindStringSubmatch(banglaToASCII(s))
	if m == nil {
		return nil
	}
	t, err := time.ParseInLocation("2-1-2006", m[1]+"-"+m[2]+"-"+m[3], bdTZ)
	if err != nil {
		return nil
	}
	return &t
}

// bnNormalize composes the nukta letters (য়, ড়, ঢ়), which Bangla text writes either as one
// code point or as the base letter plus ় — both appear on these sites, sometimes in one title.
// Patterns are compiled through it as well, so either spelling in the source matches.
func bnNormalize(s string) string {
	return strings.NewReplacer("য়", "য়", "ড়", "ড়", "ঢ়", "ঢ়").Replace(s)
}

func bdgpRe(p string) *regexp.Regexp { return regexp.MustCompile(bnNormalize(p)) }

var (
	// bdgpNotVacancy is what follows a recruitment: results, schedules, admit cards,
	// appointment letters, waiting and selection lists, the staff notices that share the word
	// নিয়োগ (posting, transfer, promotion, release), and procurement: an Expression of Interest
	// on these boards invites research or consultancy firms, not job applicants.
	bdgpNotVacancy = bdgpRe(`(?i)ফলাফল|সময়সূচ|প্রবেশপত্র|নিয়োগপত্র|অপেক্ষমা[ণন]|সুপারিশ|পদোন্নতি|মৌখিক|লিখিত|ব্যবহারিক|পরীক্ষার|উত্তীর্ণ|যোগদান|পদায়ন|বদলি|ছাড়পত্র|মতামত|বাছাই|তালিকা|স্থগিত|বাতিল|প্রজ্ঞাপন|বিধিমালা|নিয়োগ বিধি|\bresults?\b|admit|\bviva\b|written|\bexam|schedule|appointment letter|promotion|shortlist|selected|\blist of\b|postpone|cancel|দরপত্র|কোটেশন|ক্রয়|tender|quotation|procurement|expression of interest|\beoi\b`)
	// bdgpVacancy is a title that says it is a circular, required on the general notice board.
	bdgpVacancy = bdgpRe(`(?i)নিয়োগ\s*বিজ্ঞপ্তি|নিয়োগের\s*বিজ্ঞপ্তি|চাকু?রির\s*বিজ্ঞপ্তি|জনবল\s*নিয়োগ|পদে\s*নিয়োগ|শূন্য\s*পদ|recruitment|job circular|vacanc|public announcement|call for applications?|position of`)
)

// bdgpIsVacancy: never a notice of what follows a recruitment; on the general board also a
// title that names a circular. The jobs section is the body's own word that a row is about
// hiring, so there the exclusion alone decides.
func bdgpIsVacancy(title string, strict bool) bool {
	t := bnNormalize(title)
	if bdgpNotVacancy.MatchString(t) || bdgpFourthClass.MatchString(t) || bdgpAbroad(t) {
		return false
	}
	return !strict || bdgpVacancy.MatchString(t)
}

var (
	// bdgpFourthClass is a fourth-class (grade 17-20) circular: office assistant, guard,
	// cleaner and the like, the posts section 1.1 of docs/bangladesh-sources.md leaves out.
	// The class is all a circular's title often says about its posts.
	bdgpFourthClass = bdgpRe(`(?i)(?:৪র্থ|চতুর্থ)\s*শ্রেণ[িী]|4th[\s-]*class|class[\s-]*iv\b`)
	// bdgpAbroadWords names work outside Bangladesh, which the government also announces:
	// overseas labour recruitment (BMET, district offices) and posts at foreign institutions.
	bdgpAbroadWords = bdgpRe(`(?i)বিদেশ|অভিবাসন|মালয়েশিয়া|সৌদি|ফিলিপাইন|জাপানে|কোরিয়া|সিঙ্গাপুর|কাতার|কুয়েত|ওমান|দুবাই|আমিরাত|ইতালি|রোমানিয়া|জর্ডান|মালদ্বীপ|ব্রুনাই|\boverseas\b|\babroad\b`)
)

// bdgpAbroad reports a title naming a post outside Bangladesh, in Bangla or in a country the
// location dictionary reads from the English.
func bdgpAbroad(title string) bool {
	if bdgpAbroadWords.MatchString(title) {
		return true
	}
	for _, c := range location.Parse(title).Countries {
		if c != "bd" {
			return true
		}
	}
	return false
}

var bdgpNoticeID = regexp.MustCompile(`-([0-9a-f]{24})/?$`)

// bdgpID is the circular's identity: the portal's own 24-hex id at the end of its page
// address, which survives a retitled slug; else the page or PDF address, hashed.
func bdgpID(host string, r bdgpRow) string {
	key := r.detail
	if u, err := url.Parse(r.detail); err == nil {
		if m := bdgpNoticeID.FindStringSubmatch(u.Path); m != nil {
			key = m[1]
		}
	}
	if key == "" {
		key = r.pdf
	}
	sum := sha1.Sum([]byte(host + "|" + key))
	return "g" + hex.EncodeToString(sum[:])[:16]
}

func bdgpJob(r bdgpRow, id, link, company, text string, now time.Time) (Job, bool) {
	facts := [][2]string{{"Organisation", company}, {"Circular", r.title}}
	if r.published != nil {
		facts = append(facts, [2]string{"Published", r.published.Format("2 January 2006")})
	}
	if r.pdf != "" {
		facts = append(facts, [2]string{"Official circular (PDF)", r.pdf})
	}
	if r.detail != "" {
		facts = append(facts, [2]string{"Notice page", r.detail})
	}
	desc := teletalkBody(append(facts, [2]string{"How to apply", "Posts, qualifications, the last date and the way to apply are stated in the official circular."}))
	j := Job{
		ExternalID: id,
		URL:        link,
		Title:      r.title,
		Company:    company,
		PostedAt:   NotFuture(r.published),
		Countries:  []string{"bd"},
		Category:   bdCategory(r.title, ""),
	}
	if text != "" {
		if d := ccpDeadline(text); d != nil {
			if d.AddDate(0, 0, 1).Before(now) {
				return Job{}, false // the circular's own last date has passed
			}
			j.ApplicationDeadline = d
		}
		desc += sanitizeHTML("<p>" + stdhtml.EscapeString(text) + "</p>")
	}
	j.Description = desc
	return j, true
}

// pdfText fetches a circular PDF and returns its text when it extracted cleanly, else "".
func (s bdGovPortal) pdfText(ctx context.Context, limiter *rate.Limiter, link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	st := &ccpSite{s: companyCareerPage{http: s.http, every: s.every}, base: u, limiter: limiter}
	body, err := st.text(ctx, link)
	if err != nil || len(body) > bdgpPDFLimit {
		if err != nil {
			log.Printf("%s: pdf %s: %v", BDGovPortalProvider, link, err)
		}
		return ""
	}
	text, err := circularText(ctx, []byte(body))
	if err != nil {
		log.Printf("%s: unreadable circular %s: %v", BDGovPortalProvider, link, err)
		return ""
	}
	return text
}

// pdfPlainText extracts a PDF's text and reports whether it is fit to show: long enough to be
// a document rather than a scanned image's stray marks, with almost no replacement characters
// (what a Bangla font without a Unicode map extracts to) and none of the Latin-1 punctuation a
// legacy Bijoy/SutonnyMJ font produces in place of Bangla letters.
func pdfPlainText(data []byte) (string, bool) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", false
	}
	var text string
	func() {
		defer func() { _ = recover() }() // the library panics on some malformed streams
		rd, err := r.GetPlainText()
		if err != nil {
			return
		}
		b, _ := io.ReadAll(io.LimitReader(rd, 512<<10))
		text = strings.TrimSpace(string(b))
	}()
	return text, pdfTextReadable(text)
}

// pdfTextReadable is pdfPlainText's judgement on extracted text, apart for testing.
func pdfTextReadable(text string) bool {
	if utf8.RuneCountInString(text) < 200 {
		return false
	}
	var total, bad, letters, bangla, latin int
	for _, c := range text {
		total++
		switch {
		case c == utf8.RuneError:
			bad++
		case c >= 0x80 && c <= 0xFF && !unicode.IsLetter(c) && !unicode.IsSpace(c), strings.ContainsRune("‡ˆ‰ŠŒŽšœžŸ†", c):
			bad++
		case unicode.IsLetter(c), unicode.IsMark(c): // Bangla vowel signs are marks
			letters++
			if c >= 0x0980 && c <= 0x09FF {
				bangla++
			} else if c < 0x80 {
				latin++
			}
		}
	}
	if bad*200 > total || letters*2 < total {
		return false
	}
	words := strings.Fields(text)
	if bangla > latin {
		// Extraction that loses the glyph order puts a pre-base vowel sign before its
		// consonant ("িবভাগ" for "বিভাগ"), so words start with a mark. Correct text never does.
		marked := 0
		for _, w := range words {
			if r, _ := utf8.DecodeRuneInString(w); unicode.IsMark(r) {
				marked++
			}
		}
		return marked*100 <= len(words)
	}
	// Latin letters are English only if English reads in them: a legacy Bangla font
	// extracts to ASCII letters too ("{fjro Tt-f qtflE?3c"), and never to these words.
	common := 0
	for _, w := range words {
		if bdgpEnglishWords[strings.ToLower(strings.Trim(w, ".,;:()\"'"))] {
			common++
		}
	}
	return common*25 >= len(words)
}

var bdgpEnglishWords = map[string]bool{"the": true, "and": true, "of": true, "to": true, "for": true, "in": true, "with": true, "is": true, "be": true, "will": true, "a": true, "an": true, "on": true, "by": true, "or": true, "are": true}
