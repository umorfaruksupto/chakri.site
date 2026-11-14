package sources

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func universityCard(id int, title, deadline, state string) string {
	return fmt.Sprintf(`<div class="card-block-info"><h6><a href="https://jobs.du.ac.bd/job_details/%d">%s</a></h6><ul><li>Posted on: 2026-11-08</li><li>Deadline: <span>%s (%s)</span></li></ul></div>`, id, title, deadline, state)
}

func TestDhakaUniversityOnlyCurrentPosts(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(
		universityCard(1, "Lecturer, Japanese Studies", "2026-11-29", "Open") +
			universityCard(1, "Lecturer, Japanese Studies", "2026-11-29", "Open") +
			universityCard(2, "Lecturer, Economics", "2026-11-13", "Open") +
			universityCard(3, "Lecturer, History", "2026-12-01", "Closed") +
			universityCard(4, "Driver", "2026-11-29", "Open")))
	jobs, cards := dhakaUniversityCards(root, time.Date(2026, 11, 14, 12, 0, 0, 0, bdTZ))
	if cards != 5 || len(jobs) != 1 {
		t.Fatalf("cards=%d jobs=%+v", cards, jobs)
	}
	j := jobs[0]
	if j.Category != "education" || j.ApplicationDeadline.Hour() != 23 || j.PostedAt == nil || j.Location != "Dhaka, Bangladesh" {
		t.Fatalf("incomplete metadata: %+v", j)
	}
}

func TestDhakaUniversitySkipsArchiveAndSeenDetails(t *testing.T) {
	f := &ccpFake{pages: map[string]string{
		"https://jobs.du.ac.bd/": universityCard(1, "Lecturer", "2099-11-29", "Open") + universityCard(2, "Lecturer", "2020-11-29", "Closed"),
	}}
	s := ccpTestSource(f).(companyCareerPage)
	jobs, err := s.FetchNew(context.Background(), CompanyEntry{Board: "https://jobs.du.ac.bd/", Company: "University of Dhaka"}, func(string) bool { return true })
	if err != nil || len(jobs) != 1 || !jobs[0].SeenRefresh {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	for _, hit := range f.hits {
		if strings.Contains(hit, "/job_details/") {
			t.Fatalf("unnecessary detail fetch: %s", hit)
		}
	}
}

func TestCareerISODeadline(t *testing.T) {
	for _, label := range []string{"Deadline: 2026-11-29", "Application deadline: ২০২৬-১১-২৯"} {
		date := ccpDeadline(label)
		if date == nil || date.Format(time.DateOnly) != "2026-11-29" {
			t.Fatalf("deadline %q = %v", label, date)
		}
	}
}

func TestBankCardsUseLocalTitleAndDeadline(t *testing.T) {
	card := func(title, date, link string) string {
		return `<div class="career-job-card"><div class="career-job-card-title">` + title + `</div><a class="career-apply-btn" href="` + link + `">Apply now</a><p>Application Deadline: ` + date + `</p></div>`
	}
	root, _ := html.Parse(strings.NewReader(card("Islamic Banking Officer", "18 November 2099", "https://bdjobs.com/h/details/123") + card("Former Officer", "18 November 2020", "https://bdjobs.com/h/details/456")))
	page, _ := ccpBoardURL("https://bank.example.bd/Career")
	jobs := ccpLinkedOutVacancies(root, page, "Local Bank")
	if len(jobs) != 1 || jobs[0].Title != "Islamic Banking Officer" || jobs[0].ApplicationDeadline == nil {
		t.Fatalf("bank cards = %+v", jobs)
	}
}

func TestDatedCircularTable(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(`<table><thead><tr><th>Job Title</th><th>Publication Date</th><th>Deadline</th><th>PDF</th></tr></thead><tbody>
<tr><td>Microfinance circular</td><td>2026-11-05</td><td>2026-11-19</td><td><a href="/upload/123.pdf">Download</a><a href="/upload/123.pdf">View</a></td></tr>
<tr><td>Expired circular</td><td>2026-01-01</td><td>2026-02-01</td><td><a href="/upload/old.pdf">Download</a></td></tr>
</tbody></table>`))
	page, _ := ccpBoardURL("https://ngo.example.bd/career")
	jobs := ccpPDFCirculars(root, page, "Local NGO", time.Date(2026, 11, 14, 0, 0, 0, 0, bdTZ))
	if len(jobs) != 1 || jobs[0].Title != "Microfinance circular" || jobs[0].PostedAt == nil || jobs[0].ApplicationDeadline.Hour() != 23 {
		t.Fatalf("circular table = %+v", jobs)
	}
}

func TestGovernmentLeadWithNoSummaryName(t *testing.T) {
	if name := bdLeadCompany("", "education.gov.bd"); name != "education.gov.bd" {
		t.Fatalf("government host lost its fallback identity: %q", name)
	}
}

func TestModhumotiPublicFeed(t *testing.T) {
	expires := time.Date(2099, 11, 18, 0, 0, 0, 0, bdTZ).UnixMilli()
	f := &ccpFake{pages: map[string]string{
		"https://career.modhumotibank.net/JobCircular/GetAllJobCircular/": fmt.Sprintf(`[{"JobDetailsList":[{"JobPostedId":214,"JobPostedIdEncypt":"a+b/c==","PurposeOfJob":"Teller","JobResponsibilities_a":"<p>Cash management</p>","JobExpireDate":"/Date(%d)/","ExperienceMinimum":2},{"JobPostedId":215,"JobPostedIdEncypt":"old","PurposeOfJob":"Expired Officer","JobExpireDate":"/Date(1000000000000)/"}]}]`, expires),
	}}
	jobs, err := ccpTestSource(f).Fetch(context.Background(), CompanyEntry{Board: "https://career.modhumotibank.net/", Company: "Modhumoti Bank PLC"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	if !strings.Contains(jobs[0].URL, "a%2Bb%2Fc%3D%3D") || jobs[0].ApplicationDeadline.Hour() != 23 || jobs[0].Category != "finance" {
		t.Fatalf("invalid bank metadata: %+v", jobs[0])
	}
}

func TestBankTableDoesNotRepublishExpiredApplication(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(`<table><tr><td>Job Title</td><td>Closing Date</td></tr>
<tr><td><a href="https://bdjobs.com/h/details/1">Law Officer</a></td><td>14-Oct-2020</td></tr>
<tr><td><a href="https://bdjobs.com/h/details/2">Senior Officer</a></td><td>18-Nov-2099</td></tr></table>`))
	page, _ := ccpBoardURL("https://bank.example.bd/career/joblist.html")
	jobs := ccpLinkedOutVacancies(root, page, "Local Bank")
	if len(jobs) != 1 || jobs[0].Title != "Senior Officer" || jobs[0].ApplicationDeadline == nil {
		t.Fatalf("bank table = %+v", jobs)
	}
}

func TestTeletalkISODeadline(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(`<p>Application Deadline: 2026-11-18 4PM</p>`))
	base, _ := ccpBoardURL("https://tzg.teletalk.com.bd/")
	home := teletalkReadHome(root, base, "Taxes Zone - Gazipur")
	if home.deadline == nil || home.deadline.Format("2006-01-02 15:04") != "2026-11-18 16:00" {
		t.Fatalf("ISO portal deadline = %v", home.deadline)
	}
}
