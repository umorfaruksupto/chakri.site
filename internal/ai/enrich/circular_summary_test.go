package enrich

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBilingualSummarySurvivesStorageRoundTrip(t *testing.T) {
	want := Enrichment{
		SummaryEN: &CircularSummary{Role: "Lecturer", Requirements: []string{"Master's degree"}, Deadline: "30 November 2026", Salary: "Grade 9", HowToApply: "Submit the official form"},
		SummaryBN: &CircularSummary{Role: "প্রভাষক", Requirements: []string{"স্নাতকোত্তর ডিগ্রি"}, Deadline: "৩০ নভেম্বর ২০২৬", Salary: "গ্রেড ৯", HowToApply: "নির্ধারিত ফরম জমা দিন"},
	}
	stored, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got Enrichment
	if err := json.Unmarshal(stored, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored summaries changed: got %+v, want %+v", got, want)
	}
}

func TestBilingualSummarySurvivesSanitizationWithBounds(t *testing.T) {
	e := Enrichment{SummaryEN: &CircularSummary{Role: strings.Repeat("a", 900), Requirements: []string{"Degree", "Experience"}}, SummaryBN: &CircularSummary{Role: "প্রভাষক", Deadline: "৩০ নভেম্বর ২০২৬"}}
	e.Sanitize()
	if len(e.SummaryEN.Role) > 600 || e.SummaryBN.Role != "প্রভাষক" || e.SummaryBN.Deadline != "৩০ নভেম্বর ২০২৬" {
		t.Fatalf("summary = %+v / %+v", e.SummaryEN, e.SummaryBN)
	}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
}
