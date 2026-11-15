package descstructure

import (
	"strings"
	"testing"
)

const enSource = `<h2>About the role</h2><p>We are hiring a Backend Engineer to build our payments API.</p>
<h3>Responsibilities</h3><ul><li>Design and maintain REST services</li><li>Review code written by teammates</li></ul>
<h3>Requirements</h3><ul><li>3+ years of Go experience</li><li>Solid knowledge of PostgreSQL</li></ul>
<p>Send your CV to jobs@example.com before 30 June.</p>`

func goodStructured() Structured {
	return Structured{Sections: []Section{
		{Kind: KindSummary, Heading: "About the role", Paragraphs: []string{"We are hiring a Backend Engineer to build our payments API."}},
		{Kind: KindResponsibilities, Heading: "Responsibilities", Bullets: []string{"Design and maintain REST services", "Review code written by teammates"}},
		{Kind: KindRequirements, Heading: "Requirements", Bullets: []string{"3+ years of Go experience", "Solid knowledge of PostgreSQL"}},
		{Kind: KindHowToApply, Heading: "How to apply", Paragraphs: []string{"Send your CV to jobs@example.com before 30 June."}},
	}}
}

func TestPlainTextKeepsListStructure(t *testing.T) {
	got := PlainText(enSource)
	for _, want := range []string{"About the role", "- Design and maintain REST services", "- 3+ years of Go experience", "jobs@example.com"} {
		if !strings.Contains(got, want) {
			t.Errorf("PlainText missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<") {
		t.Errorf("tags left in:\n%s", got)
	}
}

func TestValidateAcceptsFaithfulRestructure(t *testing.T) {
	s := goodStructured()
	s.Sanitize()
	if err := s.Validate(PlainText(enSource)); err != nil {
		t.Fatalf("faithful restructure rejected: %v", err)
	}
}

func TestValidateRejectsInvention(t *testing.T) {
	src := PlainText(enSource)
	cases := map[string]func(*Structured){
		"invented number": func(s *Structured) { s.Sections[2].Bullets[0] = "7+ years of Go experience" },
		"invented email":  func(s *Structured) { s.Sections[3].Paragraphs[0] = "Send your CV to hr@elsewhere.com before 30 June." },
		"invented url": func(s *Structured) {
			s.Sections[3].Paragraphs[0] = "Apply at https://evil.example/apply before 30 June."
		},
		"invented duty": func(s *Structured) {
			s.Sections[1].Bullets = append(s.Sections[1].Bullets, "Mentor junior engineers and lead quarterly planning workshops")
		},
		"unknown kind": func(s *Structured) { s.Sections[0].Kind = "marketing" },
		"empty":        func(s *Structured) { s.Sections = nil },
		"no heading":   func(s *Structured) { s.Sections[0].Heading = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := goodStructured()
			mutate(&s)
			if err := s.Validate(src); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestValidateRejectsDroppingMostOfThePosting(t *testing.T) {
	long := strings.Repeat("The team builds reliable software for customers across the country. ", 20)
	s := Structured{Sections: []Section{{Kind: KindSummary, Heading: "Summary", Paragraphs: []string{"The team builds reliable software."}}}}
	if err := s.Validate(long); err == nil {
		t.Fatal("kept almost nothing of a long posting but was accepted")
	}
}

func TestValidateRejectsPadding(t *testing.T) {
	src := "Backend engineer wanted. Apply now."
	s := Structured{Sections: []Section{{Kind: KindSummary, Heading: "Summary", Paragraphs: []string{strings.Repeat("backend engineer wanted apply now ", 40)}}}}
	if err := s.Validate(src); err == nil {
		t.Fatal("padded output accepted")
	}
}

func TestValidateGroundsBangla(t *testing.T) {
	src := PlainText("<p>আমরা একজন হিসাবরক্ষক নিয়োগ দিতে চাই।</p><ul><li>স্নাতক ডিগ্রি থাকতে হবে</li><li>৩ বছরের অভিজ্ঞতা</li></ul>")
	ok := Structured{Sections: []Section{
		{Kind: KindSummary, Heading: "সারসংক্ষেপ", Paragraphs: []string{"আমরা একজন হিসাবরক্ষক নিয়োগ দিতে চাই।"}},
		{Kind: KindRequirements, Heading: "যোগ্যতা", Bullets: []string{"স্নাতক ডিগ্রি থাকতে হবে", "৩ বছরের অভিজ্ঞতা"}},
	}}
	if err := ok.Validate(src); err != nil {
		t.Fatalf("faithful Bangla rejected: %v", err)
	}
	bad := ok
	bad.Sections = []Section{ok.Sections[0], {Kind: KindRequirements, Heading: "যোগ্যতা", Bullets: []string{"৫ বছরের অভিজ্ঞতা"}}}
	if err := bad.Validate(src); err == nil {
		t.Fatal("changed Bangla number accepted")
	}
}

func TestSanitize(t *testing.T) {
	s := Structured{Sections: []Section{
		{Kind: " Requirements ", Heading: " Req\n ", Bullets: []string{"• Go", "- Go", "", "  PostgreSQL  "}},
		{Kind: "whatever", Heading: "X", Paragraphs: []string{"text"}},
		{Kind: KindBenefits, Heading: "Benefits"}, // empty: dropped
	}}
	s.Sanitize()
	if len(s.Sections) != 2 {
		t.Fatalf("sections = %d, want 2", len(s.Sections))
	}
	if s.Sections[0].Kind != KindRequirements || s.Sections[0].Heading != "Req" {
		t.Errorf("section 0 = %+v", s.Sections[0])
	}
	if got := strings.Join(s.Sections[0].Bullets, "|"); got != "Go|PostgreSQL" {
		t.Errorf("bullets = %q", got)
	}
	if s.Sections[1].Kind != KindOther {
		t.Errorf("unknown kind not folded: %q", s.Sections[1].Kind)
	}
}

func TestSchemaBuilds(t *testing.T) {
	if _, err := requestSchema(); err != nil {
		t.Fatal(err)
	}
}

func TestKeyFactsKindSurvivesSanitizeAndValidate(t *testing.T) {
	src := "Deadline: 30 November 2026\nSalary: Negotiable\nApply at hr@example.com"
	s := Structured{Sections: []Section{{
		Kind: "Key_Facts", Heading: "Key facts",
		Bullets: []string{"- Deadline: 30 November 2026", "Salary: Negotiable", "Apply at hr@example.com"},
	}}}
	s.Sanitize()
	if s.Sections[0].Kind != KindKeyFacts {
		t.Fatalf("kind = %q, want %q", s.Sections[0].Kind, KindKeyFacts)
	}
	if err := s.Validate(src); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateGroundsKeyFactValuesNotLabels(t *testing.T) {
	src := "পদের নাম: প্রভাষক\nবেতন: গ্রেড-০৩\nআবেদনের শেষ তারিখ ২২ নভেম্বর"
	s := Structured{Sections: []Section{{Kind: KindKeyFacts, Heading: "মূল তথ্য", Bullets: []string{
		"Job Type: প্রভাষক", "Deadline: 22 নভেম্বর",
	}}}}
	if err := s.Validate(src); err != nil {
		t.Fatalf("key fact with an English label over a Bangla source should pass: %v", err)
	}
	bad := Structured{Sections: []Section{{Kind: KindKeyFacts, Heading: "মূল তথ্য", Bullets: []string{"Deadline: 30 নভেম্বর"}}}}
	if err := bad.Validate(src); err == nil {
		t.Fatal("a number absent from the source must still be rejected")
	}
}

func TestValidateAcceptsDecodedURL(t *testing.T) {
	src := "Apply at https://ku.ac.bd/files/%E0%A6%85.pdf before the deadline today please"
	s := Structured{Sections: []Section{{Kind: KindHowToApply, Heading: "How to apply", Paragraphs: []string{"Apply at https://ku.ac.bd/files/অ.pdf before the deadline today"}}}}
	if err := s.Validate(src); err != nil {
		t.Fatalf("a percent-decoded link should match its encoded source: %v", err)
	}
}

func TestMaskAndRestoreLinks(t *testing.T) {
	text := "Apply: https://x.bd/a%20b.pdf, or see https://y.bd/z."
	masked, links := maskLinks(text)
	if strings.Contains(masked, "https://") || len(links) != 2 {
		t.Fatalf("links not masked: %q %v", masked, links)
	}
	s := Structured{Sections: []Section{{Kind: KindHowToApply, Heading: "h", Bullets: []string{"Go to [[LINK1]]", "Also [[LINK2]]"}}}}
	s.restoreLinks(links)
	if s.Sections[0].Bullets[0] != "Go to https://x.bd/a%20b.pdf" || s.Sections[0].Bullets[1] != "Also https://y.bd/z" {
		t.Fatalf("restore wrong: %v", s.Sections[0].Bullets)
	}
}
