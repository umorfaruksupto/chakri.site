package sources

import (
	"context"
	"strings"
	"testing"
	"time"
)

// bdgpTable renders rows in the national portal's notice-table shape (captured from
// bcc.gov.bd/pages/jobs on 2026-11-13), including the commented-out duplicate cells.
func bdgpTable(rows ...[4]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><table><tr><th class="table-th" data-column="title">শিরোনাম</th></tr>`)
	for i, r := range rows {
		title, pdf, date, detail := r[0], r[1], r[2], r[3]
		b.WriteString(`<tr class="table-tr"><td class="table-td" data-column="id">` + string(rune('১'+i)) + `</td>`)
		b.WriteString(`<!-- <td class="table-td">` + title + ` (old copy)</td>-->`)
		b.WriteString(`<td class="table-td" data-column="title"> ` + title + ` </td>`)
		b.WriteString(`<td class="table-td" data-column="files">`)
		if pdf != "" {
			b.WriteString(`<a class="table-td-icon" href="` + pdf + `" target="_blank"><i class="ph ph-file-pdf"></i></a>`)
		}
		b.WriteString(`</td><td class="table-td" data-column="publish_date"><span>` + date + `</span></td>`)
		b.WriteString(`<td class="table-td centered print-none"><a href="` + detail + `">দেখুন</a></td></tr>`)
	}
	b.WriteString(`</table></body></html>`)
	return b.String()
}

func bdgpTestSource(f *ccpFake, now time.Time) bdGovPortal {
	return bdGovPortal{http: f, every: time.Millisecond, maxPDF: 4, now: func() time.Time { return now }}
}

func TestBDGovPortalReadsCircularsAndSkipsWhatFollows(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, bdTZ)
	const store = "https://objectstorage.example.gov.bd/office-bcc/2026/"
	f := &ccpFake{pages: map[string]string{
		"https://bcc.gov.bd/pages/jobs": bdgpTable(
			[4]string{"Public Announcement: Training Operations Assistant – ICT Engineers Development Project", store + "a.pdf", "০২-১১-২০২৬", "/pages/jobs/public-announcement-training-operations-assistant-2ukfv1-6996aefc0326173aa89b2827"},
			[4]string{"প্রোগ্রামার পদের লিখিত পরীক্ষার ফলাফল প্রকাশ", store + "b.pdf", "০৩-১১-২০২৬", "/pages/jobs/result-x1-6996aefc0326173aa89b2828"},
			[4]string{"অপেক্ষমাণ তালিকা হতে নিয়োগের জন্য সুপারিশকৃত প্রার্থীদের তালিকা", store + "c.pdf", "০৪-১১-২০২৬", "/pages/jobs/list-x2-6996aefc0326173aa89b2829"},
			[4]string{"সহকারী প্রোগ্রামার পদে নিয়োগ বিজ্ঞপ্তি", "", "০১-০৮-২০২৬", "/pages/jobs/old-x3-6996aefc0326173aa89b2830"},
			[4]string{"অফিস সহায়ক ও পরিচ্ছন্নতাকর্মী পদে নিয়োগ বিজ্ঞপ্তি", "", "০৫-১১-২০২৬", "/pages/jobs/peon-x4-6996aefc0326173aa89b2831"},
		),
		"https://bcc.gov.bd/pages/notices": bdgpTable(
			[4]string{"সফটওয়্যার ইঞ্জিনিয়ার পদে জনবল নিয়োগ বিজ্ঞপ্তি", "", "১০-১১-২০২৬", "/pages/notices/se-x5-6996aefc0326173aa89b2832"},
			[4]string{"বার্ষিক কর্মসম্পাদন চুক্তি ২০২৬-২৭", "", "১০-১১-২০২৬", "/pages/notices/apa-x6-6996aefc0326173aa89b2833"},
			[4]string{"Public Announcement: Training Operations Assistant – ICT Engineers Development Project", store + "a.pdf", "০২-১১-২০২৬", "/pages/jobs/public-announcement-training-operations-assistant-2ukfv1-6996aefc0326173aa89b2827"},
		),
	}}
	jobs, err := bdgpTestSource(f, now).Fetch(context.Background(), CompanyEntry{Company: "Bangladesh Computer Council", Board: "bcc.gov.bd"})
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]Job{}
	for _, j := range jobs {
		titles[j.Title] = j
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs %v, want the announcement and the notice-board circular", len(jobs), keys(titles))
	}
	pa, ok := titles["Public Announcement: Training Operations Assistant – ICT Engineers Development Project"]
	if !ok {
		t.Fatalf("announcement missing: %v", keys(titles))
	}
	if !strings.HasPrefix(pa.URL, "https://bcc.gov.bd/pages/jobs/") || pa.Company != "Bangladesh Computer Council" {
		t.Errorf("announcement = %+v", pa)
	}
	if pa.PostedAt == nil || pa.PostedAt.Format("2006-01-02") != "2026-11-02" {
		t.Errorf("posted = %v, want 2026-11-02", pa.PostedAt)
	}
	if !strings.Contains(pa.Description, store+"a.pdf") || len(pa.Countries) != 1 || pa.Countries[0] != "bd" {
		t.Errorf("description/country = %q %v", pa.Description, pa.Countries)
	}
	if _, ok := titles["সফটওয়্যার ইঞ্জিনিয়ার পদে জনবল নিয়োগ বিজ্ঞপ্তি"]; !ok {
		t.Errorf("notice-board circular missing: %v", keys(titles))
	}
}

func TestBDGovPortalSeenCircularIsRefreshedWithoutReadingItsPDF(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, bdTZ)
	detail := "/pages/jobs/x-6996aefc0326173aa89b2827"
	f := &ccpFake{pages: map[string]string{
		"https://dshe.gov.bd/pages/jobs":    bdgpTable([4]string{"প্রভাষক পদে নিয়োগ বিজ্ঞপ্তি", "https://dshe.gov.bd/files/c.pdf", "১০-১১-২০২৬", detail}),
		"https://dshe.gov.bd/pages/notices": bdgpTable(),
	}}
	id := bdgpID("dshe.gov.bd", bdgpRow{detail: "https://dshe.gov.bd" + detail})
	jobs, err := bdgpTestSource(f, now).FetchNew(context.Background(), CompanyEntry{Company: "DSHE", Board: "https://www.dshe.gov.bd/"}, func(s string) bool { return s == id })
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !jobs[0].SeenRefresh {
		t.Fatalf("jobs = %+v, want one refresh", jobs)
	}
	if f.fetched("https://dshe.gov.bd/files/c.pdf") {
		t.Error("read the PDF of a circular already stored")
	}
}

func TestBDGovPortalRejectsNonGovBoards(t *testing.T) {
	if _, err := bdgpTestSource(&ccpFake{}, time.Now()).Fetch(context.Background(), CompanyEntry{Board: "example.com"}); err == nil {
		t.Error("accepted a board outside gov.bd")
	}
	for raw, want := range map[string]string{"https://www.MoPA.gov.bd/pages/jobs": "mopa.gov.bd", "dhaka.gov.bd": "dhaka.gov.bd"} {
		if got, ok := BDGovPortalBoard(raw); !ok || got != want {
			t.Errorf("BDGovPortalBoard(%q) = %q, %v", raw, got, ok)
		}
	}
}

func TestBDGovPortalFailsWhenNoListAnswers(t *testing.T) {
	if _, err := bdgpTestSource(&ccpFake{}, time.Now()).Fetch(context.Background(), CompanyEntry{Board: "gone.gov.bd"}); err == nil {
		t.Error("a site whose lists both fail must report it, not look empty")
	}
}

func TestBDGovPortalVacancyTitles(t *testing.T) {
	decomposed := "নিয়োগ বিজ্ঞপ্তি" // য + nukta, as some sites type it
	for _, c := range []struct {
		title  string
		strict bool
		want   bool
	}{
		{"সহকারী প্রকৌশলী পদে " + decomposed, true, true},
		{"Recruitment Circular for Assistant Director", true, true},
		{"জনাব মোঃ সাকিল হোসেন, হিসাব সহকারী এর নিয়োগপত্র।", false, false},
		{"মৌখিক পরীক্ষার সময়সূচী", false, false},
		{"৪৫তম বিসিএস স্বাস্থ্য ক্যাডারে নবনিয়োগপ্রাপ্ত কর্মকর্তাদের পদায়ন", false, false},
		{"Public Announcement: Training Operations Assistant", false, true},
		{"Invitation for Expression of Interest (EOI) for Research (FY 2027-28)", false, false},
		// Seen live on 2026-11-13 (bagerhat, erd, thakurgaon .gov.bd).
		{"নিয়োগ বিজ্ঞপ্তি(৪র্থ শ্রেণি)", false, false},
		{"নিয়োগ বিজ্ঞপ্তি(৩য় শ্রেণি)", false, true},
		{"নিয়োগ বিজ্ঞপ্তি: Colombo Plan Staff College (CPSC), ফিলিপাইন-এ 'Faculty Specialist' পদে নিয়োগ ।", false, false},
		{"সরকারিভাবে শূন্য অভিবাসন ব্যয়ে মালয়েশিয়ায় দক্ষ কর্মী নিয়োগ বিজ্ঞপ্তি", false, false},
		{"Recruitment of Research Officer, Kathmandu, Nepal", false, false},
		{"সরবরাহ কাজের দরপত্র বিজ্ঞপ্তি", false, false},
		{"বার্ষিক কর্মসম্পাদন চুক্তি", true, false},
		{"বার্ষিক কর্মসম্পাদন চুক্তি", false, true}, // the jobs section's own word suffices there
	} {
		if got := bdgpIsVacancy(c.title, c.strict); got != c.want {
			t.Errorf("bdgpIsVacancy(%q, strict=%v) = %v, want %v", c.title, c.strict, got, c.want)
		}
	}
}

func TestPDFTextReadable(t *testing.T) {
	english := strings.Repeat("The Project is currently seeking applications for the position of Training Operations Assistant. ", 4)
	if !pdfTextReadable(english) {
		t.Error("clean English text judged unreadable")
	}
	bangla := strings.Repeat("বাংলাদেশ কম্পিউটার কাউন্সিল প্রোগ্রামার পদে নিয়োগের জন্য দরখাস্ত আহ্বান করছে। ", 4)
	if !pdfTextReadable(bangla) {
		t.Error("clean Unicode Bangla judged unreadable")
	}
	broken := strings.Repeat("আগার�াও , ঢাকা ( জন�শাসন পদক �া� এক� �িত�ান ) বাংলােদশ কি�উটার ", 4)
	if pdfTextReadable(broken) {
		t.Error("Bangla that lost its conjuncts in extraction judged readable")
	}
	bijoy := strings.Repeat("MYcÖRvZš¿x evsjv‡`k miKvi ‡¯^v‡¯’¨ wPwKrmv ", 6)
	if pdfTextReadable(bijoy) {
		t.Error("legacy Bijoy-font text judged readable")
	}
	// A legacy-font Bangla circular (jamalpur.gov.bd, 2026-11-13) extracts to ASCII letters.
	ascii := strings.Repeat("{fjro Tt-f -oC.8C.sboo.o5o FiAqI fr EIrrIf q3rc tTffiEI qtflE?3c qlrr{ tPowww Frll tReft ffi T'16S Sa e rqqm ", 3)
	if pdfTextReadable(ascii) {
		t.Error("legacy-font gibberish in ASCII letters judged readable English")
	}
	reordered := strings.Repeat("বাংলা কম্পিউটার কাউন্সিল ের িবভাগ েথেক িনেয়াগ িবজ্ঞিপ্ত প্রকাশ ", 5)
	if pdfTextReadable(reordered) {
		t.Error("Bangla whose vowel signs came out before their consonants judged readable")
	}
	if pdfTextReadable("Page 1 of 2") {
		t.Error("a scan's stray marks judged a document")
	}
}

func keys(m map[string]Job) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
