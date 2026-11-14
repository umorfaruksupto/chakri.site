package sources

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	xhtml "golang.org/x/net/html"
)

// bdgPost builds the REST payload for one post: a summary table, a prunable FAQ section, and
// the links the apply-URL picker chooses between.
func bdgPost(id int, title, body string, cats ...int) map[string]any {
	return map[string]any{
		"id": id, "date_gmt": time.Now().UTC().Format("2006-01-02T15:04:05"),
		"link":       "https://bdgovtjob.net/post-" + title + "/",
		"title":      map[string]string{"rendered": title},
		"content":    map[string]string{"rendered": body},
		"categories": cats,
	}
}

const bdgTable = `<article class="jc-wrap"><section class="jc-summary-section"><table>
<tr><td>প্রতিষ্ঠানের নাম</td><td>ঢাকা প্রকৌশল ও প্রযুক্তি বিশ্ববিদ্যালয়</td></tr>
<tr><td>জব লোকেশন</td><td>গাজীপুর</td></tr>
<tr><td>চাকরির ধরন</td><td>বিশ্ববিদ্যালয় চাকরি</td></tr>
<tr><td>আবেদনের শেষ তারিখ</td><td>৩১ ডিসেম্বর ২০৯৯</td></tr>
</table></section>
<section class="jc-qualification-section"><h2>পদের বিবরণ</h2><p>সহকারী প্রকৌশলী (সিভিল) ১ জন</p></section>
<section class="jc-faq-section"><h2>FAQ</h2><p>noise to drop</p></section>
%s</article>`

func bdgFake(t *testing.T, posts ...map[string]any) *routedHTTP {
	t.Helper()
	cats := `[{"id":5,"slug":"government-jobs-circular"},{"id":193,"slug":"results"},{"id":6,"slug":"private-jobs"}]`
	b, err := json.Marshal(posts)
	if err != nil {
		t.Fatal(err)
	}
	return (&routedHTTP{}).route("/categories", cats).route("/posts", string(b))
}

func TestBDGovtJobRegistered(t *testing.T) {
	s := NewBDGovtJob(nil)
	if s.Provider() != "bdgovtjob" {
		t.Errorf("Provider() = %q", s.Provider())
	}
	if _, ok := s.(boardless); !ok {
		t.Error("bdgovtjob should be boardless")
	}
	if _, ok := All(nil)["bdgovtjob"]; !ok {
		t.Error("All() should register bdgovtjob")
	}
}

func TestBDGovtJobMapsACircular(t *testing.T) {
	body := strings.Replace(bdgTable, "%s", `<p><a href="https://www.facebook.com/x">fb</a>
<a href="https://www.duet.ac.bd">site</a>
<a href="https://career.duetbd.org/">apply</a> <a href="https://career.duetbd.org/">apply</a></p>`, 1)
	jobs, err := NewBDGovtJob(bdgFake(t, bdgPost(3416, "৩৭ পদে ঢাকা প্রকৌশল ও প্রযুক্তি বিশ্ববিদ্যালয় (DUET) নিয়োগ বিজ্ঞপ্তি ২০২৬", body, 5))).
		Fetch(context.Background(), CompanyEntry{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	j := jobs[0]
	if j.ExternalID != "3416" || j.Company != "ঢাকা প্রকৌশল ও প্রযুক্তি বিশ্ববিদ্যালয়" || j.Location != "গাজীপুর" {
		t.Errorf("bad mapping: %+v", j)
	}
	if j.URL != "https://career.duetbd.org/" {
		t.Errorf("URL = %q, want the employer's application page, not the post or the homepage", j.URL)
	}
	if j.ApplicationDeadline == nil || j.ApplicationDeadline.Year() != 2099 {
		t.Errorf("ApplicationDeadline = %v, want 2099-12-31", j.ApplicationDeadline)
	}
	if len(j.Countries) != 1 || j.Countries[0] != "bd" {
		t.Errorf("Countries = %v, want [bd]", j.Countries)
	}
	if j.Category != "engineering_design" {
		t.Errorf("Category = %q, want engineering_design (post names প্রকৌশলী)", j.Category)
	}
	if strings.Contains(j.Description, "noise to drop") {
		t.Errorf("FAQ section should be pruned: %q", j.Description)
	}
	if !strings.Contains(j.Description, "সহকারী প্রকৌশলী") {
		t.Errorf("position section lost: %q", j.Description)
	}
}

func TestBDGovtJobSkipsNonJobsAndExpired(t *testing.T) {
	live := strings.Replace(bdgTable, "%s", "", 1)
	expired := strings.Replace(live, "২০৯৯", "২০২০", 1)
	jobs, err := NewBDGovtJob(bdgFake(t,
		bdgPost(1, "ফলাফল", live, 5, 193),        // also in "results": not a vacancy
		bdgPost(2, "মেয়াদোত্তীর্ণ", expired, 5), // last date passed
		bdgPost(3, "ভালো", live, 6),
	)).Fetch(context.Background(), CompanyEntry{})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].ExternalID != "3" {
		t.Fatalf("got %+v, want only post 3", jobs)
	}
}

func TestBDGovtJobApplyURLFallbacks(t *testing.T) {
	cases := []struct{ name, links, want string }{
		{"teletalk wins over a careers link", `<a href="https://x.teletalk.com.bd">a</a><a href="https://emp.example/careers">b</a>`, "https://x.teletalk.com.bd"},
		{"homepage when nothing better", `<a href="https://emp.example/">a</a>`, "https://emp.example/"},
		{"social links are ignored", `<a href="https://t.me/x">a</a><a href="https://wa.me/1">b</a>`, "POST"},
		{"no links keeps the post", ``, "POST"},
	}
	for _, c := range cases {
		root, _ := bdgParse(c.links)
		got := bdgovtjobApplyURL(root, "POST")
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseBanglaDate(t *testing.T) {
	d, ok := parseBanglaDate("০২ ডিসেম্বর ২০২৬")
	if !ok || d.Year() != 2026 || d.Month() != time.December || d.Day() != 2 {
		t.Errorf("got %v ok=%v", d, ok)
	}
	if _, ok := parseBanglaDate("সারাবছর"); ok {
		t.Error("non-date should not parse")
	}
}

func TestBDGovtJobCompanyFromTitle(t *testing.T) {
	got := bdgovtjobCompanyFromTitle("৮১ পদে বাংলাদেশ মৎস্য গবেষণা ইনস্টিটিউট নিয়োগ বিজ্ঞপ্তি ২০২৬ FRI Job Circular 2026")
	if got != "বাংলাদেশ মৎস্য গবেষণা ইনস্টিটিউট" {
		t.Errorf("got %q", got)
	}
}

func bdgParse(s string) (*xhtml.Node, error) {
	return xhtml.Parse(strings.NewReader("<body>" + s + "</body>"))
}

func TestParseBanglaDateLists(t *testing.T) {
	d, ok := parseBanglaDate("১০, ১৫, ১৯ ও ৩০ নভেম্বর ২০২৬।")
	if !ok || d.Day() != 30 || d.Month() != time.November {
		t.Errorf("list: got %v ok=%v, want 30 Nov", d, ok)
	}
	d, ok = parseBanglaDate("পদভেদে ১৪ নভেম্বর ২০২৬ (সরাসরি সাক্ষাৎকার) এবং ০১, ০২ এবং ০৫ ডিসেম্বর ২০২৬")
	if !ok || d.Day() != 5 || d.Month() != time.December {
		t.Errorf("two groups: got %v ok=%v, want 5 Dec (latest)", d, ok)
	}
}

func TestBDGovtJobDeadlineFromInterviewDate(t *testing.T) {
	d, ok := bdgovtjobDeadline(map[string]string{"সরাসরি সাক্ষাৎকারের তারিখ": "১০ নভেম্বর ২০৯৯"})
	if !ok || d.Year() != 2099 {
		t.Errorf("got %v ok=%v", d, ok)
	}
}

func TestBDGovtJobLowSkillOnly(t *testing.T) {
	if !bdgovtjobLowSkillOnly("অফিস সহায়ক, পরিচ্ছন্নতাকর্মী ও নিরাপত্তা প্রহরী") {
		t.Error("cleaner/peon/guard-only circular should be dropped")
	}
	if bdgovtjobLowSkillOnly("সহকারী প্রকৌশলী ১ জন, ড্রাইভার ১ জন") {
		t.Error("mixed circular naming an engineer must be kept")
	}
	if bdgovtjobLowSkillOnly("কর্মকর্তা, পিয়ন") {
		t.Error("mixed circular naming an officer must be kept")
	}
}

func TestBDGovtJobClassifyUsesPositionEvidence(t *testing.T) {
	j := Job{}
	bdgovtjobClassify(&j, "ব্র্যাক এনজিও প্রোগ্রাম অফিসার", "এনজিও")
	if j.Category != "administration" {
		t.Errorf("an NGO program officer is not software: %q", j.Category)
	}
	bdgovtjobClassify(&j, "সফটওয়্যার ইঞ্জিনিয়ার ২ জন", "প্রাইভেট")
	if j.Category != "software_engineering" || !j.IsTechHint {
		t.Errorf("got %q hint=%v", j.Category, j.IsTechHint)
	}
}
