package sources

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// ccpFake serves canned pages by absolute URL and records which were requested.
type ccpFake struct {
	pages map[string]string
	hits  []string
}

func (f *ccpFake) GetHTML(_ context.Context, u string) (*html.Node, error) {
	f.hits = append(f.hits, u)
	body, ok := f.pages[u]
	if !ok {
		return nil, fmt.Errorf("404 %s", u)
	}
	return html.Parse(strings.NewReader(body))
}

func (f *ccpFake) GetText(_ context.Context, u string) (string, error) {
	f.hits = append(f.hits, u)
	body, ok := f.pages[u]
	if !ok {
		return "", fmt.Errorf("404 %s", u)
	}
	return body, nil
}

// PostFormWithHeaders serves the page stored under "POST <url>".
func (f *ccpFake) PostFormWithHeaders(_ context.Context, u string, _ map[string]string, _ url.Values) (*html.Node, error) {
	f.hits = append(f.hits, "POST "+u)
	body, ok := f.pages["POST "+u]
	if !ok {
		return nil, fmt.Errorf("404 POST %s", u)
	}
	return html.Parse(strings.NewReader(body))
}

func (f *ccpFake) fetched(u string) bool {
	for _, h := range f.hits {
		if h == u {
			return true
		}
	}
	return false
}

func ccpTestSource(f *ccpFake) Source {
	return companyCareerPage{http: f, maxNew: 50, every: time.Millisecond}
}

type ccpCancelDetail struct {
	*ccpFake
	cancel context.CancelFunc
}

func (f ccpCancelDetail) GetHTML(ctx context.Context, raw string) (*html.Node, error) {
	root, err := f.ccpFake.GetHTML(ctx, raw)
	if strings.HasSuffix(raw, "/jobs/engineer") {
		f.cancel()
	}
	return root, err
}

func TestCompanyCareerPageReportsCancellationAfterDetail(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := ccpCancelDetail{ccpFake: &ccpFake{pages: map[string]string{
		"https://example.bd/careers/":      "<a href='/jobs/engineer'>Software Engineer</a>",
		"https://example.bd/jobs/engineer": ccpVacancyBody,
	}}, cancel: cancel}
	s := companyCareerPage{http: f, maxNew: 50, every: time.Millisecond}
	_, err := s.Fetch(ctx, CompanyEntry{Board: "https://example.bd/careers/", Company: "Example"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("incomplete crawl reported as success: %v", err)
	}
}

func TestCompanyCareerPageRejectsCareersMarketing(t *testing.T) {
	// Regression cases from live BASF and Siemens Energy crawls: general careers
	// copy and its application links are not individual job descriptions.
	for _, text := range []string{
		"We value diverse experiences and qualifications. Our leaders take responsibility for an inclusive culture. How to apply. Search open roles. ",
		"Our hiring process considers your qualifications and experience. Visit our job search to find positions and apply now. Read our interview preparation guide. ",
		"Requirements\nOur graduate program provides international experience. Explore the program, learn about employee responsibilities and search open roles to apply online. ",
	} {
		f := &ccpFake{pages: map[string]string{
			"https://example.bd/careers/":                "<a href='/careers/working-with-us'>Working with us</a>",
			"https://example.bd/careers/working-with-us": "<h1>Working with us</h1><p>" + strings.Repeat(text, 4) + "</p>",
		}}
		jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://example.bd/careers/", Company: "Example"})
		if err != nil || len(jobs) != 0 {
			t.Fatalf("marketing returned as vacancy: jobs=%d err=%v", len(jobs), err)
		}
		if !f.fetched("https://example.bd/careers/working-with-us") {
			t.Fatal("test did not reach the detail page")
		}
	}
}

const ccpVacancyBody = `<html><head><title>Software Engineer | Acme BD</title></head><body>
<nav><a href="/">Home</a></nav>
<h1>Software Engineer</h1>
<p>Job Location: Dhaka</p>
<p>Responsibilities: build and maintain our payment platform, review code and mentor juniors across the team in Dhaka and beyond.</p>
<p>Requirements: BSc in CSE, two years of experience with Go or Java, strong problem solving and communication skills in English.</p>
<p>Application Deadline: 30 December 2026. How to apply: send your CV through the portal.</p>
<footer>Copyright Acme</footer></body></html>`

func TestCompanyCareerPageDiscoversListingAndReadsPlainVacancies(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://acme.com.bd/robots.txt": "User-agent: *\nDisallow: /private\n",
		"https://acme.com.bd/":           `<html><body><a href="/about">About</a><a href="/careers">Join us</a></body></html>`,
		"https://acme.com.bd/careers": `<html><body>
			<a href="/careers/software-engineer">Software Engineer</a>
			<a href="/careers/category/tech">Tech</a>
			<a href="/careers">Careers</a>
			<a href="/blog/news">News</a>
			<a href="https://other.com/careers/x">External</a></body></html>`,
		"https://acme.com.bd/careers/software-engineer": ccpVacancyBody,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Acme BD", Provider: CompanyCareerPageProvider, Board: "https://acme.com.bd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1: %+v", len(jobs), jobs)
	}
	j := jobs[0]
	if j.Title != "Software Engineer" || j.Company != "Acme BD" || j.Location != "Dhaka" {
		t.Errorf("job = %+v", j)
	}
	if len(j.FallbackCountries) != 1 || j.FallbackCountries[0] != "bd" {
		t.Errorf("fallback country = %v, want [bd]", j.FallbackCountries)
	}
	if j.ApplicationDeadline == nil || j.ApplicationDeadline.Format("2006-01-02") != "2026-12-30" {
		t.Errorf("deadline = %v", j.ApplicationDeadline)
	}
	if strings.Contains(j.Description, "Copyright") || strings.Contains(j.Description, "Home") {
		t.Errorf("description kept chrome: %q", j.Description)
	}
	if f.fetched("https://other.com/careers/x") {
		t.Error("followed an off-site link")
	}
}

func TestCompanyCareerPageObeysRobots(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://acme.com.bd/robots.txt":          "User-agent: *\nDisallow: /careers/\nAllow: /careers/open-\n",
		"https://acme.com.bd/jobs":                `<html><body><a href="/careers/secret-role">x</a><a href="/careers/open-role">y</a></body></html>`,
		"https://acme.com.bd/careers/secret-role": ccpVacancyBody,
		"https://acme.com.bd/careers/open-role":   ccpVacancyBody,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: "acme.com.bd/jobs"})
	if err != nil {
		t.Fatal(err)
	}
	if f.fetched("https://acme.com.bd/careers/secret-role") {
		t.Error("fetched a disallowed page")
	}
	if len(jobs) != 1 || !strings.HasSuffix(jobs[0].URL, "open-role") {
		t.Errorf("jobs = %+v", jobs)
	}
}

func TestCompanyCareerPagePrefersJSONLD(t *testing.T) {
	ld := `<html><head><script type="application/ld+json">{"@type":"JobPosting","title":"Data Analyst",
	"description":"<p>Analyse things.</p>","datePosted":"2026-10-01","hiringOrganization":{"name":"Acme Bank"},
	"jobLocation":{"address":{"addressLocality":"Chattogram","addressCountry":"BD"}}}</script></head><body></body></html>`
	f := &ccpFake{pages: map[string]string{
		"https://bank.bd/careers":              `<html><body><a href="/careers/data-analyst">Data Analyst</a></body></html>`,
		"https://bank.bd/careers/data-analyst": ld,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Bank", Board: "https://bank.bd/careers"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
	if jobs[0].Company != "Acme Bank" || jobs[0].Location != "Chattogram, BD" && !strings.Contains(jobs[0].Location, "Chattogram") {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestCompanyCareerPageSkipsNonVacancyPagesAndSeen(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://acme.com/careers":               `<html><body><a href="/careers/culture-story">Our culture</a><a href="/careers/engineer">Engineer</a></body></html>`,
		"https://acme.com/careers/culture-story": `<html><body><h1>Our culture</h1><p>We love people. ` + strings.Repeat("Fun times. ", 40) + `</p></body></html>`,
		"https://acme.com/careers/engineer":      ccpVacancyBody,
	}}
	src := ccpTestSource(f).(HydratingSource)
	jobs, err := src.FetchNew(context.Background(), CompanyEntry{Company: "Acme", Board: "https://acme.com/careers"}, func(id string) bool { return id == ccpID("https://acme.com/careers/engineer") })
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !jobs[0].SeenRefresh {
		t.Fatalf("want one SeenRefresh job, got %+v", jobs)
	}
	if f.fetched("https://acme.com/careers/engineer") {
		t.Error("re-fetched a posting already stored")
	}
}

func TestCompanyCareerPageNamesATSWhenListingIsAWidget(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://startup.io/careers": `<html><body><iframe src="https://boards.greenhouse.io/embed/job_board?for=startup"></iframe></body></html>`,
	}}
	_, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Startup", Board: "https://startup.io/careers"})
	if err == nil || !strings.Contains(err.Error(), "greenhouse") {
		t.Fatalf("err = %v, want a message naming greenhouse", err)
	}
}

func TestCompanyCareerPageNoCareerPageIsAnError(t *testing.T) {
	f := &ccpFake{pages: map[string]string{"https://nowhere.bd/": `<html><body>hello</body></html>`}}
	if _, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "N", Board: "nowhere.bd"}); err == nil {
		t.Fatal("expected an error when no career page exists")
	}
}

func TestParseRobots(t *testing.T) {
	r := parseRobots("User-agent: *\nDisallow: /a\nCrawl-delay: 4\n\nUser-agent: chakri\nDisallow: /b\nAllow: /b/ok\n", "chakri")
	if r.allowed("/b/x") || !r.allowed("/b/ok") || !r.allowed("/a") {
		t.Errorf("named group not preferred: %+v", r)
	}
	r = parseRobots("User-agent: *\nDisallow: /a\nCrawl-delay: 4\n", "chakri")
	if r.allowed("/a/1") || !r.allowed("/b") || r.delay != 4*time.Second {
		t.Errorf("star group: %+v", r)
	}
	if !parseRobots("", "chakri").allowed("/anything") {
		t.Error("empty robots must allow")
	}
	if parseRobots("User-agent: *\nDisallow: /*.json$\n", "chakri").allowed("/x.json") {
		t.Error("wildcard/anchor rule ignored")
	}
}

func TestCCPDeadlineFormats(t *testing.T) {
	for in, want := range map[string]string{
		"Application Deadline: 5th January 2027": "2027-01-05",
		"Last date: 12 Dec, 2026":                "2026-12-12",
		"Deadline - December 3, 2026":            "2026-12-03",
		"closing date 15/01/2027":                "2027-01-15",
	} {
		got := ccpDeadline(in)
		if got == nil || got.Format("2006-01-02") != want {
			t.Errorf("%q -> %v, want %s", in, got, want)
		}
	}
	if ccpDeadline("no date here") != nil {
		t.Error("invented a deadline")
	}
}

func TestCompanyCareerPageFallsBackToSitemap(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://uni.ac.bd/robots.txt": "User-agent: *\nDisallow: /admin\nSitemap: https://uni.ac.bd/sitemap_index.xml\n",
		"https://uni.ac.bd/":           `<html><body><a href="/about">About</a><a href="/admission">Admission</a></body></html>`,
		"https://uni.ac.bd/sitemap_index.xml": `<?xml version="1.0"?><sitemapindex>
			<sitemap><loc>https://uni.ac.bd/post-sitemap.xml</loc></sitemap>
			<sitemap><loc>https://uni.ac.bd/job_listing-sitemap.xml</loc></sitemap></sitemapindex>`,
		"https://uni.ac.bd/job_listing-sitemap.xml": `<?xml version="1.0"?><urlset>
			<url><loc>https://uni.ac.bd/jobs/lecturer-cse</loc><lastmod>` + time.Now().AddDate(0, 0, -3).Format("2006-01-02") + `</lastmod></url>
			<url><loc>https://uni.ac.bd/jobs/lecturer-2019</loc><lastmod>2019-05-01</lastmod></url>
			<url><loc>https://uni.ac.bd/about</loc></url>
			<url><loc>https://elsewhere.com/jobs/x</loc></url></urlset>`,
		"https://uni.ac.bd/jobs/lecturer-cse":  ccpVacancyBody,
		"https://uni.ac.bd/jobs/lecturer-2019": ccpVacancyBody,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Uni", Board: "https://uni.ac.bd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !strings.HasSuffix(jobs[0].URL, "/jobs/lecturer-cse") {
		t.Fatalf("jobs = %+v, want the one recent vacancy from the sitemap", jobs)
	}
	if !f.fetched("https://uni.ac.bd/job_listing-sitemap.xml") || f.fetched("https://uni.ac.bd/post-sitemap.xml") && !f.fetched("https://uni.ac.bd/job_listing-sitemap.xml") {
		t.Error("the job sub-sitemap was not read first")
	}
	if f.fetched("https://uni.ac.bd/jobs/lecturer-2019") || f.fetched("https://elsewhere.com/jobs/x") {
		t.Error("read a stale or off-site sitemap entry")
	}
}

func TestCompanyCareerPageSitemapObeysRobots(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://acme.bd/robots.txt":  "User-agent: *\nDisallow: /jobs/\n",
		"https://acme.bd/":            `<html><body>hello</body></html>`,
		"https://acme.bd/sitemap.xml": `<urlset><url><loc>https://acme.bd/jobs/secret</loc></url></urlset>`,
		"https://acme.bd/jobs/secret": ccpVacancyBody,
	}}
	_, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: "acme.bd"})
	if err == nil {
		t.Error("expected the no-career-page error when the sitemap yields nothing readable")
	}
	if f.fetched("https://acme.bd/jobs/secret") {
		t.Error("fetched a sitemap entry robots.txt disallows")
	}
}

func TestCompanyCareerPageDropsPostingsOutsideBangladesh(t *testing.T) {
	ld := func(title, country string) string {
		return `<html><head><script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `",
		"description":"<p>Build things.</p>","jobLocation":{"address":{"addressLocality":"X","addressCountry":"` + country + `"}}}</script></head><body></body></html>`
	}
	tokyo := strings.Replace(ccpVacancyBody, "Job Location: Dhaka", "Job Location: Tokyo, Japan", 1)
	f := &ccpFake{pages: map[string]string{
		"https://soft.bd/careers":          `<html><body><a href="/careers/go-dhaka">a</a><a href="/careers/go-japan">b</a><a href="/careers/go-tokyo">c</a></body></html>`,
		"https://soft.bd/careers/go-dhaka": ld("Go Engineer", "BD"),
		"https://soft.bd/careers/go-japan": ld("Go Engineer Japan", "JP"),
		"https://soft.bd/careers/go-tokyo": tokyo,
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Company: "Soft", Board: "https://soft.bd/careers"})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Title != "Go Engineer" {
		t.Fatalf("jobs = %+v, want only the Bangladesh posting", jobs)
	}
}

func TestParseRobotsKeepsSitemaps(t *testing.T) {
	r := parseRobots("Sitemap: https://a.bd/s1.xml\nUser-agent: *\nSitemap: https://a.bd/s2.xml\nDisallow: /x\n", "chakri")
	if len(r.sitemaps) != 2 || r.allowed("/x") {
		t.Errorf("rules = %+v", r)
	}
	if got := parseRobots("Sitemap: https://a.bd/s.xml\n", "chakri").sitemaps; len(got) != 1 {
		t.Errorf("sitemaps without any group = %v", got)
	}
}

func TestBDCategoryFilesTeachingPosts(t *testing.T) {
	for _, title := range []string{"প্রভাষক (কম্পিউটার সায়েন্স)", "সহকারী অধ্যাপক", "সহকারী শিক্ষক"} {
		if got := bdCategory(title, ""); got != "education" {
			t.Errorf("bdCategory(%q) = %q, want education", title, got)
		}
	}
}
