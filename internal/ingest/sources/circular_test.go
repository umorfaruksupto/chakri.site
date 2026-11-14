package sources

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func TestCircularSplitsPostsPreservingOriginal(t *testing.T) {
	parent := Job{ExternalID: "circular-42", URL: "https://example.edu.bd/notice.pdf", Title: "Recruitment circular", Description: "<p>Original circular</p>"}
	text := "1  Lecturer, CSE  ০২\n2  Assistant Professor, EEE  ১\n3  Cleaner  ৩"
	jobs := splitCircular(parent, text)
	if len(jobs) != 2 {
		t.Fatalf("jobs = %+v", jobs)
	}
	for _, j := range jobs {
		if j.Category != "education" || j.URL != parent.URL || !strings.Contains(j.Description, parent.Description) {
			t.Fatalf("lost original or academic category: %+v", j)
		}
	}
	reordered := splitCircular(parent, "2  Assistant Professor, EEE  ১\n1  Lecturer, CSE  ০২")
	if jobs[0].ExternalID != reordered[1].ExternalID || jobs[1].ExternalID != reordered[0].ExternalID {
		t.Fatal("post identity depends on row order")
	}
	if !strings.Contains(jobs[0].Description, "Vacancies for this post: 2") {
		t.Fatal("Bangla count not parsed")
	}
}

func TestCircularDoesNotInventPostsFromProse(t *testing.T) {
	p := Job{ExternalID: "circular", Title: "Lecturer in Chemistry"}
	jobs := splitCircular(p, "The lecturer reports to the Professor of Chemistry.\nApplicants need 2 years of experience.")
	if len(jobs) != 1 || jobs[0].ExternalID != p.ExternalID {
		t.Fatalf("prose split into posts: %+v", jobs)
	}
}

func TestAcademicHTMLTablePreservesPosts(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(`<h1>Faculty recruitment</h1><table><tr><th>Post</th><th>Vacancies</th></tr><tr><td>Lecturer, CSE</td><td>০২</td></tr><tr><td>Assistant Professor</td><td>১</td></tr></table>` + strings.Repeat(`<p>Applicants must apply with qualifications by the deadline.</p>`, 8)))
	_, body, _ := ccpPageContent(root)
	jobs := splitCircular(Job{ExternalID: "faculty", Description: body}, circularHTMLText(body))
	if len(jobs) != 2 || jobs[0].Title != "Lecturer, CSE" || jobs[1].Category != "education" {
		t.Fatalf("jobs=%+v", jobs)
	}
}

func TestCircularRejectsMalformedAndOversizedDocuments(t *testing.T) {
	for _, data := range [][]byte{[]byte("not a PDF"), make([]byte, circularPDFLimit+1)} {
		if _, err := circularText(context.Background(), data); err == nil {
			t.Fatal("invalid circular accepted")
		}
	}
}

func TestBPSCCurrentCircularsExcludeInstructions(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(`<a href="https://files.gov.bd/a.pdf">বিজ্ঞপ্তির ক্রমিক নম্বর ৭৮-৮২</a><a href="https://files.gov.bd/b.pdf">বিজ্ঞপ্তির ক্রমিক নম্বর ৮৩-৯৬</a><a href="guide.pdf">আবেদনপত্র পূরণের নির্দেশনা</a>`))
	u, _ := url.Parse("https://bpsc.gov.bd/pages/static-pages/current")
	rows := bpscCircularRows(root, u)
	if len(rows) != 2 || rows[0].pdf == rows[1].pdf {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestBanglaNumericDeadlineUsesBangladeshDay(t *testing.T) {
	d := ccpDeadline("আবেদনের শেষ তারিখ: ৩০/১১/২০২৬")
	want := time.Date(2026, 11, 30, 0, 0, 0, 0, bdTZ)
	if d == nil || !d.Equal(want) {
		t.Fatalf("deadline = %v, want %v", d, want)
	}
}

func TestCareerPageRendersEmptyAccessibleListing(t *testing.T) {
	plain := &ccpFake{pages: map[string]string{"https://example.edu.bd/jobs": `<html><body><div id="app"></div><script src="app.js"></script></body></html>`}}
	rendered := &ccpFake{pages: map[string]string{
		"https://example.edu.bd/jobs":          `<a href="/jobs/lecturer">Lecturer, CSE</a>`,
		"https://example.edu.bd/jobs/lecturer": strings.ReplaceAll(ccpVacancyBody, "Software Engineer", "Lecturer, CSE"),
	}}
	s := companyCareerPage{http: plain, render: rendered, maxNew: 10, every: time.Millisecond}
	jobs, err := s.Fetch(context.Background(), CompanyEntry{Board: "https://example.edu.bd/jobs", Company: "Example University"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	if jobs[0].Category != "education" {
		t.Fatalf("academic category = %q", jobs[0].Category)
	}
}
