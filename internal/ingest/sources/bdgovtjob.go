package sources

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// bdgovtjob adapts bdgovtjob.net, a Bangladeshi job-circular site (government, bank, NGO,
// pharma, group-of-company and private circulars). It is a WordPress site, so the adapter
// reads its public REST API (/wp-json/wp/v2) rather than scraping pages.
//
// One post is one CIRCULAR, which can carry dozens of posts (positions) for one employer; the
// adapter yields one Job per circular. Each post opens with a summary table of labelled
// rows (employer, location, vacancies, last date...), which is where the structured fields
// come from; the rest of the body is SEO prose the adapter prunes by section.
//
// The apply link is NOT the post's own URL. A post names the employer's application page
// (a Teletalk portal, a university recruitment site, an employer careers page) somewhere in
// its body, and Job.URL is set to that, falling back to the employer's homepage, a circular
// PDF, and last of all the post itself (walk-in and hard-copy circulars name no portal).
// The visitor's Apply button therefore leaves for the employer, never for bdgovtjob.net.
//
// Terms of use were NOT reviewed when this was written (see COMPLIANCE.md); the operator
// decides whether to schedule it.
type bdgovtjob struct {
	http JSONGetter
}

const (
	bdgovtjobAPI = "https://bdgovtjob.net/wp-json/wp/v2"
	// bdgovtjobPerPage is the REST API's page size; each post carries ~20-60 KB of HTML, so
	// a page is a few MB and the page count stays small.
	bdgovtjobPerPage = 50
	// bdgovtjobMaxPages bounds pagination whatever the site answers.
	bdgovtjobMaxPages = 8
	// bdgovtjobWindow stops the walk once a whole page is older than this: an old circular
	// is past its last date, and the unseen sweep retires what falls out of the window.
	bdgovtjobWindow = 60 * 24 * time.Hour
)

// NewBDGovtJob builds the bdgovtjob adapter over the given HTTP client.
func NewBDGovtJob(c JSONGetter) Source { return bdgovtjob{http: c} }

func (bdgovtjob) Provider() string { return "bdgovtjob" }

// bdgovtjob has one site and no per-tenant board, so its config carries no board.
func (bdgovtjob) boardless() {}

// bdgovtjob lists many employers, so it stays in the source facet.
func (bdgovtjob) aggregator() {}

type bdgovtjobPost struct {
	ID      int    `json:"id"`
	DateGMT string `json:"date_gmt"`
	Link    string `json:"link"`
	Title   struct {
		Rendered string `json:"rendered"`
	} `json:"title"`
	Content struct {
		Rendered string `json:"rendered"`
	} `json:"content"`
	Categories []int `json:"categories"`
}

// Category slugs, matched by slug (not id) so the adapter survives the site being rebuilt.
// A post is a job circular when it sits in a hiring category and in none of the others.
var (
	bdgovtjobHiring = map[string]bool{
		"government-jobs-circular": true, "private-jobs": true, "bank-jobs": true,
		"ngo-job-circular": true, "group-of-company-job-circular": true,
		"pharmaceuticals-job-circular": true, "university-job-circular": true,
		"educational-institution-jobs": true, "defence-job-circular": true,
		"medical-college-hospital-jobs": true, "employer-job-posting": true,
		"teletalk-application": true, "newspaper-jobs": true,
	}
	// Results, admit cards, exam dates, notices, class assignments and career tips are the
	// site's other content and are not vacancies.
	bdgovtjobNotJobs = map[string]bool{
		"results": true, "notice": true, "admit-card": true, "exam-date": true,
		"appointment-letter": true, "preliminary-examination": true, "written-examination": true,
		"practical-examination": true, "viva-voce": true, "career-tips": true, "download": true,
		"assignment": true, "class-6-assignment": true, "class-7-assignment": true,
		"class-8-assignment": true, "class-9-assignment": true, "class-10-assignment": true,
		"class-11-assignment": true, "hsc-assignment": true,
	}
)

func (b bdgovtjob) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	var cats []struct {
		ID   int    `json:"id"`
		Slug string `json:"slug"`
	}
	if err := b.http.GetJSON(ctx, bdgovtjobAPI+"/categories?per_page=100&_fields=id,slug", &cats); err != nil {
		return nil, fmt.Errorf("bdgovtjob: categories: %w", err)
	}
	slugs := make(map[int]string, len(cats))
	for _, c := range cats {
		slugs[c.ID] = c.Slug
	}

	now := time.Now()
	var jobs []Job
	for page := 1; page <= bdgovtjobMaxPages; page++ {
		var posts []bdgovtjobPost
		u := fmt.Sprintf("%s/posts?per_page=%d&page=%d&_fields=id,date_gmt,link,title,content,categories",
			bdgovtjobAPI, bdgovtjobPerPage, page)
		if err := b.http.GetJSON(ctx, u, &posts); err != nil {
			if page > 1 && len(jobs) > 0 {
				// A page past the end answers 400; what was read is still good.
				break
			}
			return nil, fmt.Errorf("bdgovtjob: page %d: %w", page, err)
		}
		oldest := now
		for _, p := range posts {
			if t, ok := parseWPGMT(p.DateGMT); ok && t.Before(oldest) {
				oldest = t
			}
			if job, ok := p.toJob(slugs, now); ok {
				jobs = append(jobs, job)
			}
		}
		if len(posts) < bdgovtjobPerPage || now.Sub(oldest) > bdgovtjobWindow {
			break
		}
	}
	return jobs, nil
}

func parseWPGMT(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02T15:04:05", s)
	return t, err == nil
}

// toJob maps a post to a Job, ok=false for a post that is not a live vacancy circular: not in
// a hiring category, no employer, or past its last date.
func (p bdgovtjobPost) toJob(slugs map[int]string, now time.Time) (Job, bool) {
	hiring := false
	for _, id := range p.Categories {
		s := slugs[id]
		if bdgovtjobNotJobs[s] {
			return Job{}, false
		}
		if bdgovtjobHiring[s] {
			hiring = true
		}
	}
	if !hiring || p.ID == 0 {
		return Job{}, false
	}

	title := strings.TrimSpace(xhtml.UnescapeString(p.Title.Rendered))
	root, err := xhtml.Parse(strings.NewReader("<body>" + p.Content.Rendered + "</body>"))
	if err != nil {
		return Job{}, false
	}
	fields := bdgovtjobSummary(root)

	company := fields["প্রতিষ্ঠানের নাম"]
	if company == "" {
		company = bdgovtjobCompanyFromTitle(title)
	}
	if company == "" || title == "" {
		return Job{}, false
	}

	job := Job{
		ExternalID: strconv.Itoa(p.ID),
		URL:        bdgovtjobApplyURL(root, p.Link),
		Title:      title,
		Company:    company,
		Location:   fields["জব লোকেশন"],
		Countries:  []string{"bd"},
	}
	if t, ok := parseWPGMT(p.DateGMT); ok {
		job.PostedAt = &t
	}
	if d, ok := bdgovtjobDeadline(fields); ok {
		// The last date is a calendar day in Bangladesh (UTC+6); the application stays open
		// until it ends.
		end := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 0, 0, time.FixedZone("BST", 6*3600))
		if end.Before(now) {
			return Job{}, false
		}
		job.ApplicationDeadline = &end
	}

	// The category is read from the posts the circular names, not from its whole body, where
	// an NGO's "software" training programme would make its programme officer a developer.
	positions := bdgovtjobPositions(root)
	bdgovtjobPrune(root)
	job.Description = sanitizeHTML(bdgRender(root))
	bdgovtjobClassify(&job, job.Title+" "+positions, fields["চাকরির ধরন"])
	return job, true
}

// bdgovtjobSummary reads the first table's label/value rows. Labels vary by a trailing
// colon or visarga on older posts, so they are normalized.
func bdgovtjobSummary(root *xhtml.Node) map[string]string {
	out := map[string]string{}
	table := bdgFind(root, func(n *xhtml.Node) bool { return bdgIsElem(n, "table") })
	if table == nil {
		return out
	}
	bdgWalk(table, func(n *xhtml.Node) {
		if !bdgIsElem(n, "tr") {
			return
		}
		var cells []string
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if bdgIsElem(c, "td") || bdgIsElem(c, "th") {
				cells = append(cells, bdgCollapse(bdgText(c)))
			}
		}
		if len(cells) >= 2 {
			key := strings.TrimRight(strings.TrimSpace(cells[0]), "ঃ:： ")
			if _, dup := out[key]; !dup {
				out[key] = cells[1]
			}
		}
	})
	return out
}

// bdgovtjobTitleTail removes the "<n> পদে" prefix and the "নিয়োগ বিজ্ঞপ্তি <year> ..." suffix
// of a circular's title, leaving the employer.
var (
	bdgovtjobTitleHead = regexp.MustCompile(`^[\d০-৯]+\s*(?:টি\s*)?পদে\s*`)
	bdgovtjobTitleTail = regexp.MustCompile(`\s*(?:সকল\s*)?(?:নিয়োগ|চাকরির|চাকরি)\s.*$`)
)

func bdgovtjobCompanyFromTitle(title string) string {
	t := bdgovtjobTitleHead.ReplaceAllString(title, "")
	t = bdgovtjobTitleTail.ReplaceAllString(t, "")
	return strings.TrimSpace(t)
}

// Sections of the post that are navigation, ratings, FAQs, related-post lists or the
// circular's picture, none of which describes the vacancy.
var bdgovtjobDropClass = []string{
	"kk-star-ratings", "jc-faq-section", "jc-category-hub-section", "jc-media-section",
	"jc-post-app-section", "jc-target-audience-section", "bdg-",
}

func bdgovtjobPrune(root *xhtml.Node) {
	var drop []*xhtml.Node
	bdgWalk(root, func(n *xhtml.Node) {
		if n.Type != xhtml.ElementNode {
			return
		}
		class := bdgAttr(n, "class")
		for _, c := range bdgovtjobDropClass {
			if strings.Contains(class, c) {
				drop = append(drop, n)
				return
			}
		}
	})
	for _, n := range drop {
		if n.Parent != nil {
			n.Parent.RemoveChild(n)
		}
	}
}

var (
	// Hosts that are never an application page: social shares and the site itself.
	bdgovtjobNotApply = []string{
		"bdgovtjob.net", "bdgovtjob.today", "facebook.com", "fb.com", "fb.me", "t.me",
		"wa.me", "whatsapp.com", "youtube.com", "youtu.be", "twitter.com", "x.com",
		"linkedin.com", "instagram.com", "google.com", "goo.gl", "messenger.com",
	}
	bdgovtjobApplyHint = regexp.MustCompile(`(?i)career|recruit|apply|application|admission|nijog|/jobs?\b|\bjobs?\.`)
)

// bdgovtjobApplyURL picks where Apply should send the visitor. Candidates are every outside
// link in the post; the best-scoring wins, and a post that names none keeps its own URL.
func bdgovtjobApplyURL(root *xhtml.Node, postURL string) string {
	count := map[string]int{}
	var order []string
	bdgWalk(root, func(n *xhtml.Node) {
		if !bdgIsElem(n, "a") {
			return
		}
		href := strings.TrimSpace(bdgAttr(n, "href"))
		u, err := url.Parse(href)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return
		}
		host := strings.ToLower(u.Hostname())
		for _, bad := range bdgovtjobNotApply {
			if host == bad || strings.HasSuffix(host, "."+bad) {
				return
			}
		}
		if count[href] == 0 {
			order = append(order, href)
		}
		count[href]++
	})
	best, bestScore := "", -1
	for _, href := range order {
		if s := bdgovtjobScore(href) + min(count[href], 3); s > bestScore {
			best, bestScore = href, s
		}
	}
	if best == "" {
		return postURL
	}
	return best
}

func bdgovtjobScore(href string) int {
	u, _ := url.Parse(href)
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.Path)
	switch {
	case strings.HasSuffix(host, ".teletalk.com.bd") || host == "teletalk.com.bd":
		return 100
	case bdgovtjobApplyHint.MatchString(host + path):
		return 60
	case strings.Contains(host, "bdjobs.com"):
		// An employer's circular hosted by bdjobs (hotjobs*.bdjobs.com) is a real page to
		// apply from. We link to it; we never crawl it (robots disallows).
		return 40
	case strings.HasSuffix(path, ".pdf"):
		return 5
	case path == "" || path == "/":
		return 10
	}
	return 20
}

// bdgovtjobIT and bdgovtjobEng are circular-level evidence read from the body: a circular
// that names software or engineering posts. They set a category so the circular is not
// withheld from search for lacking one; a circular is a bundle, so this is a hint at the
// circular's character, refined later by enrichment.
var (
	bdgovtjobIT  = regexp.MustCompile(`(?i)সফটওয়্যার|সফ্টওয়্যার|প্রোগ্রামার|ডেভেলপার|সিস্টেম\s*(?:অ্যানালিস্ট|এনালিস্ট)|ডাটাবেজ|নেটওয়ার্ক\s*ইঞ্জি|আইসিটি|software|developer|programmer|system analyst`)
	bdgovtjobEng = regexp.MustCompile(`(?i)প্রকৌশলী|ইঞ্জিনিয়ার|ইঞ্জিনিয়ার|engineer`)
	// bdgovtjobTeaching is a teaching post, the vacancies universities and colleges publish.
	bdgovtjobTeaching = regexp.MustCompile(`(?i)\blecturer\b|professor|\bteacher\b|\bfaculty\b|\binstructor\b|প্রভাষক|অধ্যাপক|শিক্ষক|ইন্সট্রাক্টর`)
)

func bdgovtjobClassify(j *Job, title, kind string) {
	text := title + " " + kind
	switch {
	case bdgovtjobTeaching.MatchString(text):
		// Checked first: a "Lecturer, Department of CSE" teaches; it is not a developer post.
		j.Category = "education"
	case bdgovtjobIT.MatchString(text):
		j.Category = "software_engineering"
		j.IsTechHint = true
	case bdgovtjobEng.MatchString(text):
		j.Category = "engineering_design"
	case strings.Contains(kind, "ব্যাংক"):
		j.Category = "finance"
	default:
		j.Category = "administration"
	}
}

var (
	bdgovtjobLowSkill     = regexp.MustCompile(`(?i)পরিচ্ছন্নতাকর্মী|ঝাড়ুদার|ঝাড়ুদার|পিয়ন|পিওন|অফিস সহায়ক|অফিস সহায়ক|এমএলএসএস|নিরাপত্তা প্রহরী|গার্ড|আনসার|দারোয়ান|দারোয়ান|ড্রাইভার|চালক|হেলপার|বাবুর্চি|বেয়ারা|শ্রমিক|লোডার|দর্জি|সেলাই অপারেটর|ডেলিভারি রাইডার|সেলসবয়|নৈশ প্রহরী|প্রহরী|পরিচ্ছন্নতা কর্মী|পরিচ্ছন্নকর্মী|সুইপার|ক্লিনার|ওয়ার্ড বয়|মেসেঞ্জার|ডেসপাচ রাইডার|লস্কর|(?:^|\s)(?:মালী|আয়া|কুক)(?:\s|$)|cleaner|sweeper|\bpeon\b|office assistant|mlss|security guard|\bguard\b|\bansar\b|watchman|\bdriver\b|\bhelper\b|\bcook\b|bearer|labou?rer|loader|unskilled operator|tailor|sewing operator|delivery rider|sales boy|night guard|ward boy|\bayah?\b|gardener|\bmali\b|messenger|despatch rider|dispatch rider|\blascar\b|cleaning staff|house\s?keeper|office sohayok`)
	bdgovtjobProfessional = regexp.MustCompile(`(?i)\bengineer\b|প্রকৌশলী|ইঞ্জিনিয়ার|ইঞ্জিনিয়ার|officer|কর্মকর্তা|manager|ব্যবস্থাপক|assistant manager|সহকারী ব্যবস্থাপক|teacher|শিক্ষক|doctor|চিকিৎসক|nurse|নার্স|accountant|হিসাবরক্ষক|technician|টেকনিশিয়ান|টেকনিশিয়ান|analyst|অ্যানালিস্ট|developer|ডেভেলপার|programmer|প্রোগ্রামার|scientist|বিজ্ঞানী|supervisor|তত্ত্বাবধায়ক`)
)

// bdgovtjobLowSkillOnly drops circulars naming only roles outside the professional scope.
// A mixed circular remains eligible; adapters that expose individual posts apply the same
// words directly to each posting title.
func bdgovtjobLowSkillOnly(s string) bool {
	return bdgovtjobLowSkill.MatchString(s) && !bdgovtjobProfessional.MatchString(s)
}

// bdgovtjobLowSkillTitle applies the title-level deny-list to an individual posting.
func bdgovtjobLowSkillTitle(s string) bool {
	return bdgovtjobLowSkill.MatchString(s)
}

// ---- Bangla dates ----

var banglaMonths = map[string]time.Month{
	"জানুয়ারি": time.January, "জানুয়ারী": time.January, "ফেব্রুয়ারি": time.February,
	"ফেব্রুয়ারী": time.February, "মার্চ": time.March, "এপ্রিল": time.April, "মে": time.May,
	"জুন": time.June, "জুলাই": time.July, "আগস্ট": time.August, "আগষ্ট": time.August,
	"সেপ্টেম্বর": time.September, "অক্টোবর": time.October, "নভেম্বর": time.November,
	"ডিসেম্বর": time.December,
}

var banglaDate = regexp.MustCompile(`(\d{1,2})\s+(\S+)\s+(\d{4})`)

// parseBanglaDate reads "০২ ডিসেম্বর ২০২৬" (Bangla digits, Bangla month name). A circular
// that states several dates ("পদভেদে ১৪ নভেম্বর ২০২৬ ... এবং ০৫ ডিসেম্বর ২০২৬", one per post)
// is open until the latest of them, so that is the one returned. A list sharing one month
// ("১০, ১৫ ও ৩০ নভেম্বর ২০২৬") ends on its last day, the one written beside the month.
func parseBanglaDate(s string) (time.Time, bool) {
	var latest time.Time
	for _, m := range banglaDate.FindAllStringSubmatch(banglaToASCII(s), -1) {
		month, ok := banglaMonths[strings.TrimRight(m[2], ",।")]
		if !ok {
			continue
		}
		day, _ := strconv.Atoi(m[1])
		year, _ := strconv.Atoi(m[3])
		if day < 1 || day > 31 {
			continue
		}
		if d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC); d.After(latest) {
			latest = d
		}
	}
	return latest, !latest.IsZero()
}

// bdgovtjobPositions is the text of a circular's position section (the theme's
// jc-qualification-section, headed "পদের বিবরণ"), where each post is named with its count.
func bdgovtjobPositions(root *xhtml.Node) string {
	var b strings.Builder
	bdgWalk(root, func(n *xhtml.Node) {
		if bdgIsElem(n, "section") && strings.Contains(bdgAttr(n, "class"), "jc-qualification-section") {
			b.WriteString(textContent(n))
			b.WriteByte(' ')
		}
	})
	return strings.TrimSpace(b.String())
}

// bdgovtjobDeadline is a circular's last day: its application deadline, else the date of the
// walk-in interview it calls instead, which is the last day a candidate can turn up.
func bdgovtjobDeadline(fields map[string]string) (time.Time, bool) {
	for _, key := range []string{"আবেদনের শেষ তারিখ", "সরাসরি সাক্ষাৎকারের তারিখ"} {
		if d, ok := parseBanglaDate(fields[key]); ok {
			return d, true
		}
	}
	return time.Time{}, false
}

func banglaToASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '০' && r <= '৯' {
			return '0' + (r - '০')
		}
		return r
	}, s)
}

// ---- small HTML helpers (golang.org/x/net/html) ----

func bdgIsElem(n *xhtml.Node, tag string) bool {
	return n != nil && n.Type == xhtml.ElementNode && n.Data == tag
}

func bdgAttr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// walk visits n and every descendant in document order. The callback must not detach nodes
// during the walk; collect them and detach afterwards.
func bdgWalk(n *xhtml.Node, f func(*xhtml.Node)) {
	f(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		bdgWalk(c, f)
	}
}

func bdgFind(n *xhtml.Node, pred func(*xhtml.Node) bool) *xhtml.Node {
	var found *xhtml.Node
	bdgWalk(n, func(c *xhtml.Node) {
		if found == nil && pred(c) {
			found = c
		}
	})
	return found
}

func bdgText(n *xhtml.Node) string {
	var sb strings.Builder
	bdgWalk(n, func(c *xhtml.Node) {
		if c.Type == xhtml.TextNode {
			sb.WriteString(c.Data)
		}
	})
	return sb.String()
}

func bdgCollapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func bdgRender(root *xhtml.Node) string {
	body := bdgFind(root, func(n *xhtml.Node) bool { return bdgIsElem(n, "body") })
	if body == nil {
		return ""
	}
	var sb strings.Builder
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		_ = xhtml.Render(&sb, c)
	}
	return sb.String()
}
