package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// Pages shaped like the live Teletalk template (bcsl.teletalk.com.bd, 2026-11-08).
const (
	ttHome = `<html><head><title>Bangladesh Cable Shilpa Ltd - BCSL | Powered By Teletalk</title></head><body>
	<!-- <h6>Application Deadline: 25/11/2020, 05:00 PM</h6> -->
	<a href="docs/circular.pdf">Advertisement <span>[Deadline: 10 Dec 2099 04:59:59 PM]</span></a>
	<a href="circulars.php">Application Form</a>
	<a class="mainlink" href="http://www.bcsl.gov.bd">www.bcsl.gov.bd</a></body></html>`
	ttCirculars = `<html><body><ul id="circulars">
	<li title="Circular No: 14.37.2580, Dated: 04 November 2026"><label><input type="radio" name="circular_id" value="abc+/=">14.37.2580</label><a href="docs/2026.pdf"></a></li>
	<li><button>Next</button></li></ul></body></html>`
	ttPosts = `<html><body><ul id="posts">
	<li title="Circular No: 14.37.2580, Dated: 04 November 2026"><label><input type="radio" name="post_code" value="x1">Assistant Manager (Production) <span class="bangla_font">[সহকারী ব্যবস্থাপক (উৎপাদন)]</span></label></li>
	<li title="Circular No: 14.37.2580, Dated: 04 November 2026"><label><input type="radio" name="post_code" value="x2">Upper Division Assistant <span class="bangla_font">[উচ্চমান সহকারী]</span></label></li>
	<li title="Circular No: 14.37.2580, Dated: 04 November 2026"><label><input type="radio" name="post_code" value="x3">Security Guard <span class="bangla_font">[নিরাপত্তা প্রহরী]</span></label></li>
	<li title="Circular No: 14.37.2580, Dated: 04 November 2026"><label><input type="radio" name="post_code" value="x4">Office Sohayok <span class="bangla_font">[অফিস সহায়ক]</span></label></li>
	</ul></body></html>`
)

func ttFake(home string) *ccpFake {
	base := "https://bcsl.teletalk.com.bd/"
	posts := base + "posts.php?" + url.Values{"circular_id": {"abc+/="}, "submitCircular": {""}}.Encode()
	return &ccpFake{pages: map[string]string{base: home, base + "circulars.php": ttCirculars, posts: ttPosts}}
}

func ttFetch(t *testing.T, f *ccpFake, board string) []Job {
	t.Helper()
	jobs, err := teletalkPortal{http: f, every: time.Millisecond}.Fetch(context.Background(), CompanyEntry{Provider: TeletalkPortalProvider, Board: board, Company: "fallback"})
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestTeletalkPortalYieldsOnePostingPerPost(t *testing.T) {
	jobs := ttFetch(t, ttFake(ttHome), "bcsl")
	if len(jobs) != 2 {
		t.Fatalf("want the 2 professional posts, the guard and the sohayok left out; got %d: %+v", len(jobs), jobs)
	}
	j := jobs[1]
	if j.Title != "Upper Division Assistant" || j.Company != "Bangladesh Cable Shilpa Ltd" {
		t.Errorf("title/company: %q %q", j.Title, j.Company)
	}
	if j.Countries[0] != "bd" || j.CompanyWebsite != "http://www.bcsl.gov.bd" {
		t.Errorf("countries/website: %v %q", j.Countries, j.CompanyWebsite)
	}
	if j.ApplicationDeadline == nil || j.ApplicationDeadline.Year() != 2099 || j.ApplicationDeadline.Hour() != 16 {
		t.Errorf("deadline must come from the live text, not the commented-out line: %v", j.ApplicationDeadline)
	}
	if j.PostedAt == nil || j.PostedAt.Day() != 4 || j.PostedAt.Month() != time.November {
		t.Errorf("posted: %v", j.PostedAt)
	}
	if j.Category == "" {
		t.Error("a title the dictionary cannot file still needs a category, or search withholds it")
	}
	if !strings.Contains(j.Description, "উচ্চমান সহকারী") || !strings.Contains(j.Description, "14.37.2580") || !strings.Contains(j.Description, "docs/2026.pdf") {
		t.Errorf("body misses a fact: %s", j.Description)
	}
	if !strings.Contains(j.URL, "posts.php") {
		t.Errorf("url: %s", j.URL)
	}
}

func TestTeletalkPortalIDsAreStable(t *testing.T) {
	a := ttFetch(t, ttFake(ttHome), "bcsl")
	// The portal's opaque post codes change; the published number and name do not.
	f := ttFake(ttHome)
	for k, v := range f.pages {
		f.pages[k] = strings.ReplaceAll(v, `value="x1"`, `value="zz"`)
	}
	b := ttFetch(t, f, "bcsl")
	if a[0].ExternalID != b[0].ExternalID || a[0].ExternalID == a[1].ExternalID {
		t.Errorf("ids: %q %q %q", a[0].ExternalID, b[0].ExternalID, a[1].ExternalID)
	}
}

func TestTeletalkPortalClosedWindowYieldsNothing(t *testing.T) {
	home := strings.ReplaceAll(ttHome, "10 Dec 2099", "10 Dec 2020")
	if jobs := ttFetch(t, ttFake(home), "bcsl"); len(jobs) != 0 {
		t.Errorf("closed portal yielded %d", len(jobs))
	}
}

func TestTeletalkPortalAnnouncedCircularBeforeWindowOpens(t *testing.T) {
	f := ttFake(ttHome)
	f.pages["https://bcsl.teletalk.com.bd/circulars.php"] = `<html><body><div>Online Application will start on 10/11/2099, 10:00 AM</div></body></html>`
	jobs := ttFetch(t, f, "bcsl")
	if len(jobs) != 1 || !strings.HasPrefix(jobs[0].Title, "Recruitment circular") || jobs[0].Category == "" {
		t.Fatalf("got %+v", jobs)
	}
	if !strings.Contains(jobs[0].Description, "docs/circular.pdf") {
		t.Errorf("the circular PDF is the whole point of this posting: %s", jobs[0].Description)
	}
}

func TestTeletalkPortalRefusesWhatIsNotAPortal(t *testing.T) {
	// alljobs is the operator's own portal, whose terms bar reuse; a board is also spliced
	// into a host name, so it must not be able to name any other host.
	for _, b := range []string{"alljobs", "bpsc", "www", "evil.example.com/", "a.b", ""} {
		_, err := teletalkPortal{http: &ccpFake{}, every: time.Millisecond}.Fetch(context.Background(), CompanyEntry{Board: b})
		if err == nil {
			t.Errorf("accepted board %q", b)
		}
	}
}

func TestTeletalkBoard(t *testing.T) {
	cases := map[string]string{
		"https://fri.teletalk.com.bd/":          "fri",
		"http://TAX17.teletalk.com.bd/x?y=1":    "tax17",
		"https://alljobs.teletalk.com.bd/":      "",
		"https://www.teletalk.com.bd/":          "",
		"https://teletalk.com.bd/":              "",
		"https://fri.teletalk.com.bd.evil.com/": "",
		"https://a.b.teletalk.com.bd/":          "",
	}
	for in, want := range cases {
		if got, ok := TeletalkBoard(in); got != want || ok != (want != "") {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
}

// bracFake answers the one endpoint from canned JSON.
type bracFake struct {
	body string
	err  error
}

func (f bracFake) GetJSON(_ context.Context, _ string, v any) error {
	if f.err != nil {
		return f.err
	}
	return json.Unmarshal([]byte(f.body), v)
}

func TestBRACMapsLivePostsAndDropsTheRest(t *testing.T) {
	post := func(id int, title, deadline, status string, external bool) string {
		return fmt.Sprintf(`{"id":%d,"job_title":%q,"slug":"s-%d","employee_type":"REGULAR","job_purpose":"<p>Purpose</p>","key_responsibilities":"<ul><li>Do</li></ul>","experience_details":"6","job_location_details":"Head Office","application_deadline":%q,"published_date":"2026-11-08 00:00:00","status":%q,"is_external_job":%v,"is_intern":false}`, id, title, id, deadline, status, external)
	}
	body := `{"count":4,"next":null,"results":[` + strings.Join([]string{
		post(1, "Executive Engineer, Plumbing Design", "2099-11-18 00:00:00", "Live", true),
		post(2, "Past Deadline Officer", "2020-11-18 00:00:00", "Live", true),
		post(3, "Internal Only Officer", "2099-11-18 00:00:00", "Live", false),
		post(4, "Driver", "2099-11-18 00:00:00", "Live", true),
	}, ",") + `]}`
	jobs, err := NewBRAC(bracFake{body: body}).Fetch(context.Background(), CompanyEntry{})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("got %d, err %v: %+v", len(jobs), err, jobs)
	}
	j := jobs[0]
	if j.URL != "https://careers.brac.net/jobs/s-1" || j.Company != "BRAC" || j.EmploymentType != "full_time" {
		t.Errorf("%+v", j)
	}
	if j.ExperienceYearsMin == nil || *j.ExperienceYearsMin != 6 || len(j.FallbackCountries) != 1 {
		t.Errorf("%+v", j)
	}
	if !strings.Contains(j.Description, "Purpose") || j.ApplicationDeadline == nil || j.ApplicationDeadline.Hour() != 23 {
		t.Errorf("%+v", j)
	}
}

func TestBRACFailedPageFailsTheRun(t *testing.T) {
	if _, err := NewBRAC(bracFake{err: fmt.Errorf("boom")}).Fetch(context.Background(), CompanyEntry{}); err == nil {
		t.Error("a failed page must not read as an empty catalogue")
	}
}

func TestSeedProvider(t *testing.T) {
	cases := map[string]string{"govt-portal": TeletalkPortalProvider, "ats:trakstar": "trakstar", "bank": CompanyCareerPageProvider, "discovered": CompanyCareerPageProvider}
	for in, want := range cases {
		if got := SeedProvider(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestBDCategoryLeavesKnownTitlesToTheDictionary(t *testing.T) {
	if got := bdCategory("Senior Software Engineer", ""); got != "" {
		t.Errorf("the dictionary files this title more exactly: %q", got)
	}
	if got := bdCategory("Upper Division Assistant", "উচ্চমান সহকারী"); got != "administration" {
		t.Errorf("got %q", got)
	}
	if got := bdCategory("সহকারী প্রকৌশলী", ""); got != "engineering_design" {
		t.Errorf("got %q", got)
	}
}

func TestBDEmployerBoard(t *testing.T) {
	cases := map[string]string{
		"https://career.duetbd.org/":                  "https://career.duetbd.org/",
		"https://www.acmeglobal.com/career":           "https://www.acmeglobal.com/career",
		"https://www.icddrb.org/files/circular.pdf":   "https://www.icddrb.org/",
		"https://x.gov.bd/site/notice/abc/nijog":      "https://x.gov.bd/",
		"https://hotjobs1.bdjobs.com/jobs/2026/x.htm": "",
		"https://bdjobs.com/h/details/1":              "",
		"https://forms.gle/abc":                       "",
		"https://bdgovtjob.net/some-post/":            "",
		"https://fri.teletalk.com.bd/":                "",
	}
	for in, want := range cases {
		if got, ok := bdEmployerBoard(in); got != want || ok != (want != "") {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestBDLeadCompanyNeverTakesAHeadline(t *testing.T) {
	if got := bdLeadCompany("", "https://www.burobd.org/"); got != "burobd.org" {
		t.Errorf("got %q", got)
	}
	if got := bdLeadCompany("BURO Bangladesh", "https://www.burobd.org/"); got != "BURO Bangladesh" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("নিয়োগ বিজ্ঞপ্তি ", 8)
	if got := bdLeadCompany(long, "https://x.org/"); got != "x.org" {
		t.Errorf("got %q", got)
	}
}

func TestPostLeadsCarryNoProseAndKeepEmployerAlongsidePortal(t *testing.T) {
	slugs := map[int]string{1: "government-jobs-circular", 2: "results"}
	post := bdgovtjobPost{ID: 9, Link: "https://bdgovtjob.net/p/", Categories: []int{1}}
	post.Title.Rendered = "৫ পদে নিয়োগ বিজ্ঞপ্তি ২০২৬ – SEO headline"
	post.Content.Rendered = `<p><a href="https://fri.teletalk.com.bd/">apply</a> <a href="https://facebook.com/x">share</a> <a href="https://www.fri.gov.bd/">site</a></p>`
	leads := post.leads(slugs)
	if len(leads) != 2 || leads[0].Provider != TeletalkPortalProvider || leads[0].Board != "fri" || leads[0].Company != "FRI" {
		t.Fatalf("%+v", leads)
	}
	if leads[1].Provider != BDGovPortalProvider || leads[1].Board != "fri.gov.bd" || leads[1].EvidenceURL != post.Link {
		t.Fatalf("employer lead: %+v", leads[1])
	}
	post.Categories = []int{1, 2}
	if got := post.leads(slugs); got != nil {
		t.Errorf("a result post is no lead: %+v", got)
	}
}

// ---- career crawler regressions, each one a site measured live on 2026-11-08 ----

func ccpParse(t *testing.T, s string) *html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCCPCareerLinksRanksAndRejectsLookalikes(t *testing.T) {
	base, _ := url.Parse("https://www.primebank.com.bd/")
	root := ccpParse(t, `<a href="/fd-dps-opening-feature">Open an FD or DPS</a>
	<a href="/account-opening">Account opening opportunities</a>
	<a href="/news/recruitment-drive">Recruitment drive in the news</a>
	<a href="/career">Careers</a>
	<a href="https://career.primebank.com.bd/career/joblist.html">Available Jobs</a>
	<a href="https://ebl.bdjobs.com/">Jobs</a>
	<a href="https://www.tbsnews.net/career-women">Career women at the bank</a>`)
	same, other := ccpCareerLinks(base, root)
	if len(same) != 2 || same[0] != "https://career.primebank.com.bd/career/joblist.html" || same[1] != "https://www.primebank.com.bd/career" {
		t.Errorf("same-site: %v", same)
	}
	if len(other) != 2 {
		t.Errorf("offsite: %v", other)
	}
}

func TestCCPNeverFetchesOffSite(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://bank.example.bd/": `<a href="https://ebl.bdjobs.com/">Jobs</a>`,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://bank.example.bd", Company: "Bank"})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 0 {
		t.Errorf("jobs: %+v", jobs)
	}
	for _, h := range f.hits {
		if strings.Contains(h, "bdjobs") {
			t.Errorf("crawled a host that forbids it: %s", h)
		}
	}
}

func TestCCPReadsRobotsOfACareersSubdomain(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://x.example.bd/":                   `<a href="https://careers.x.example.bd/jobs">Careers</a>`,
		"https://careers.x.example.bd/robots.txt": "User-agent: *\nDisallow: /",
		"https://careers.x.example.bd/jobs":       `<a href="/jobs/1">One</a>`,
	}}
	_, _ = ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://x.example.bd", Company: "X"})
	if f.fetched("https://careers.x.example.bd/jobs") {
		t.Error("the subdomain's robots.txt forbids this page")
	}
}

func TestCCPSoftNotFoundIsNotACareerPage(t *testing.T) {
	home := `<html><head><title>Acme</title></head><body><div id="root">Loading</div></body></html>`
	pages := map[string]string{"https://acme.example.bd/": home}
	for _, p := range ccpProbePaths {
		pages["https://acme.example.bd"+p] = home
	}
	_, err := ccpTestSource(&ccpFake{pages: pages}).Fetch(context.Background(), CompanyEntry{Board: "https://acme.example.bd", Company: "Acme"})
	if err == nil || !strings.Contains(err.Error(), "no career page") {
		t.Errorf("a site answering every path with its shell has no career page: %v", err)
	}
}

func TestCCPLooksLikeVacancy(t *testing.T) {
	cases := []struct {
		page, link string
		want       bool
	}{
		{"https://careers.pathao.com/", "https://careers.pathao.com/blog/jobs/executive-hub-operations/", true},
		{"https://jobs.du.ac.bd/", "https://jobs.du.ac.bd/job_details/376", true},
		{"https://career.icddrb.org/get-current-opportunities", "https://career.icddrb.org/vacancy-preview/32292", true},
		{"http://career.squarepharma.com.bd/", "http://career.squarepharma.com.bd/?src=dtlsjob&jid=783", true},
		{"https://recruit.example.bd/", "https://recruit.example.bd/post/12", true},
		{"https://acme.example.bd/career", "https://acme.example.bd/career/login", false},
		{"https://acme.example.bd/career", "https://acme.example.bd/blog/our-culture", false},
		{"https://career.icddrb.org/", "https://career.icddrb.org/user-registration", false},
		{"https://acme.example.bd/", "https://acme.example.bd/product?id=9", false},
	}
	for _, c := range cases {
		page, _ := url.Parse(c.page)
		u, _ := url.Parse(c.link)
		if got := ccpLooksLikeVacancy(u, page); got != c.want {
			t.Errorf("%s: got %v", c.link, got)
		}
	}
}

func TestCCPPDFCirculars(t *testing.T) {
	page, _ := url.Parse("https://x.example.bd/career")
	now := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)
	root := ccpParse(t, `<a href="/d/officer-2026.pdf">Recruitment circular for Officer 2026</a>
	<a href="/d/nijog.pdf?y=2027">নিয়োগ বিজ্ঞপ্তি ২০২৬ 2027</a>
	<a href="/d/old.pdf">Recruitment circular 2019</a>
	<a href="/d/report-2026.pdf">Annual report 2026</a>
	<a href="/d/form-2026.pdf">Application form for officer 2026</a>
	<a href="/d/selection-2026.pdf">সহকারী প্রকৌশলী (সিভিল) এর শুন্য পদে অপেক্ষমান তালিকা হতে চূড়ান্তভাবে নিয়োগের জন্য নির্বাচিত প্রার্থীর তালিকা</a>
	<a href="/d/shortlist-2026.pdf">Shortlisted candidates for Engineer recruitment 2026</a>
	<a href="/d/x-2026.pdf">Download</a>
	<a href="/d/guard-2026.pdf">Security guard recruitment 2026</a>`)
	jobs := ccpPDFCirculars(root, page, "X", now)
	if len(jobs) != 2 || jobs[0].Title != "Recruitment circular for Officer 2026" {
		t.Fatalf("%+v", jobs)
	}
	if jobs[0].Description == "" || jobs[0].URL != "https://x.example.bd/d/officer-2026.pdf" {
		t.Errorf("%+v", jobs[0])
	}
	other, _ := url.Parse("https://x.example.bd/about")
	if got := ccpPDFCirculars(root, other, "X", now); got != nil {
		t.Errorf("a PDF off a jobs page is not a circular: %+v", got)
	}
}

func TestCCPDetailReadsBanglaVacancy(t *testing.T) {
	body := strings.Repeat("প্রার্থীর শিক্ষাগত যোগ্যতা ও অভিজ্ঞতা বিজ্ঞপ্তিতে বর্ণিত আছে। ", 12)
	f := &ccpFake{pages: map[string]string{
		"https://jobs.example.bd/":           `<a href="/jobs/5">সহকারী প্রকৌশলী</a>`,
		"https://jobs.example.bd/jobs/5":     `<html><body><h1>সহকারী প্রকৌশলী</h1><p>` + body + `</p><p>আবেদনের শেষ তারিখ: ১০ ডিসেম্বর ২০৯৯</p></body></html>`,
		"https://jobs.example.bd/robots.txt": "",
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://jobs.example.bd", Company: "Acme"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("got %+v err %v", jobs, err)
	}
	if jobs[0].Category != "engineering_design" {
		t.Errorf("category %q", jobs[0].Category)
	}
	if d := jobs[0].ApplicationDeadline; d == nil || d.Year() != 2099 {
		t.Errorf("deadline %v", d)
	}
}

func TestTeletalkPortalFollowsOngoingFoldersOnly(t *testing.T) {
	base := "https://bcic.teletalk.com.bd/"
	sub := base + "bcic202606/"
	posts := sub + "posts.php?" + url.Values{"circular_id": {"abc+/="}, "submitCircular": {""}}.Encode()
	f := &ccpFake{pages: map[string]string{
		base: `<html><head><title>Bangladesh Chemical Industries Corporation - BCIC | Powered By Teletalk</title></head><body>
		<fieldset><legend>Ongoing Circular</legend><a href="bcic202606/">Circular Ref: 36.01, Dated: 11 October 2026</a></fieldset>
		<fieldset><legend>Previous Circulars</legend><a href="bcic2024/">Old</a></fieldset></body></html>`,
		sub:                   strings.ReplaceAll(ttHome, "Bangladesh Cable Shilpa Ltd - BCSL", "BCIC"),
		sub + "circulars.php": ttCirculars,
		posts:                 ttPosts,
		base + "bcic2024/":    ttHome,
	}}
	jobs := ttFetch(t, f, "bcic")
	if len(jobs) != 2 {
		t.Fatalf("got %d: %+v", len(jobs), jobs)
	}
	if !strings.Contains(jobs[0].URL, "bcic202606/posts.php") {
		t.Errorf("url %s", jobs[0].URL)
	}
	if f.fetched(base + "bcic2024/") {
		t.Error("a previous circular is closed and must not be read")
	}
}

func TestCCPLinkedOutVacanciesAreNeverFetched(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://career.bank.example.bd/": `<a href="/career/joblist.html">Job Opening</a>`,
		"https://career.bank.example.bd/career/joblist.html": `
		<a href="https://bdjobs.com/h/details/1539829?ln=1">Law Officer, Warrant Execution</a>
		<a href="https://bdjobs.com/h/details/2">Apply Now</a>
		<a href="https://bdjobs.com/h/details/3">https://bdjobs.com/h/details/3</a>
		<a href="http://www.bdjobs.com">bdjobs.com</a>
		<a href="https://jobs.bdjobs.com/">View available positions</a>
		<a href="https://bdjobs.com/jobsearch.asp">bdjobs.com</a>
		<a href="https://bdjobs.com/h/details/4">Security Guard</a>`,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://career.bank.example.bd/", Company: "Bank"})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Title != "Law Officer, Warrant Execution" || !strings.Contains(jobs[0].URL, "bdjobs.com/h/details/1539829") {
		t.Fatalf("%+v", jobs)
	}
	for _, h := range f.hits {
		if strings.Contains(h, "bdjobs") {
			t.Errorf("fetched %s", h)
		}
	}
}

func TestCCPFollowsALandingPageToItsList(t *testing.T) {
	body := "Job Location: Dhaka</p><p>Responsibilities: Serve customers, review account documents and maintain accurate transaction records.</p><p>Requirements: A bachelor's degree, clear communication and experience handling financial records. Candidates should be comfortable working with a team and meeting customers in person."
	f := &ccpFake{pages: map[string]string{
		"https://career.bank.example.bd/career/":               `<a href="/career/VacantPos.aspx">Vacant Position</a>`,
		"https://career.bank.example.bd/career/VacantPos.aspx": `<a href="/jobs/12">Officer</a>`,
		"https://career.bank.example.bd/jobs/12":               `<html><body><h1>Trainee Officer</h1><p>` + body + `</p></body></html>`,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://career.bank.example.bd/career/", Company: "Bank"})
	if err != nil || len(jobs) != 1 || jobs[0].Title != "Trainee Officer" {
		t.Fatalf("%+v %v", jobs, err)
	}
}

func TestCCPShortVacancyPageReadsAsOne(t *testing.T) {
	// careers.pathao.com: a short body that names no "responsibilities" section.
	text := "Pathao is looking for an Executive, Hub Operations to join our Couriertech department and maintain the supply chain smoothly for our hubs. This role offers the opportunity to manage daily hub activities, coordinate with field and delivery teams and contribute to improving delivery efficiency across our courier network. Apply Here. We will be accepting applications till November 15, 2099."
	if !ccpReadsLikeVacancy(text) {
		t.Error("not read as a vacancy")
	}
	if d := ccpDeadline(text); d == nil || d.Year() != 2099 {
		t.Errorf("deadline %v", d)
	}
}

func TestTeletalkPortalPostForm(t *testing.T) {
	base := "https://bcsl.teletalk.com.bd/"
	f := &ccpFake{pages: map[string]string{
		base:                         ttHome,
		base + "circulars.php":       `<html><body><form id="circularForm" action="posts.php" method="post">` + ttCirculars + `</form></body></html>`,
		"POST " + base + "posts.php": ttPosts,
	}}
	jobs := ttFetch(t, f, "bcsl")
	if len(jobs) != 2 || jobs[0].URL != base+"circulars.php" {
		t.Fatalf("%+v", jobs)
	}
}

func TestTeletalkPortalUnreadablePostListStillYieldsTheCircular(t *testing.T) {
	base := "https://bcsl.teletalk.com.bd/"
	f := &ccpFake{pages: map[string]string{base: ttHome, base + "circulars.php": ttCirculars}}
	jobs := ttFetch(t, f, "bcsl")
	if len(jobs) != 1 || !strings.HasPrefix(jobs[0].Title, "Recruitment circular") {
		t.Fatalf("%+v", jobs)
	}
}
