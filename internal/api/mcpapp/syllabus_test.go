package mcpapp

import (
	"strings"
	"testing"
)

func TestSearchSyllabiFindsAnEditionByExamAndByPhraseInsideIt(t *testing.T) {
	for _, query := range []string{"50th BCS", "বিসিএস", "NTRCA college", "assistant judge"} {
		res, err := SearchSyllabi(SyllabusSearchInput{Query: query}, "https://chakri.site")
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		if res.Total == 0 || len(res.Editions) == 0 {
			t.Errorf("%q matched no edition", query)
			continue
		}
		if !strings.HasPrefix(res.Editions[0].URL, "https://chakri.site/syllabi/") {
			t.Errorf("%q: url = %q", query, res.Editions[0].URL)
		}
	}
}

func TestSearchSyllabiNarrowsByFamilyAndNeverInventsAnEdition(t *testing.T) {
	res, err := SearchSyllabi(SyllabusSearchInput{Family: "ntrca"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Editions) == 0 {
		t.Fatal("no NTRCA edition")
	}
	for _, e := range res.Editions {
		if e.Family != "NTRCA" {
			t.Errorf("edition %s is %s, want NTRCA", e.Slug, e.Family)
		}
	}
	none, err := SearchSyllabi(SyllabusSearchInput{Query: "zzqxj-no-such-phrase"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if none.Total != 0 || none.Editions == nil {
		t.Errorf("a phrase nothing contains answered %+v", none)
	}
}

func TestReadSyllabusReturnsAPageAndRefusesAnUnknownOne(t *testing.T) {
	page, err := ReadSyllabus(SyllabusReadInput{Slug: "bcs-50-preliminary"}, "https://chakri.site")
	if err != nil {
		t.Fatal(err)
	}
	if page.Page != 1 || page.Text == "" || page.PageCount == 0 {
		t.Errorf("page = %+v", page)
	}
	if _, err := ReadSyllabus(SyllabusReadInput{Slug: "bcs-50-preliminary", Page: 9999}, ""); err == nil {
		t.Error("a page past the end was served")
	}
	if _, err := ReadSyllabus(SyllabusReadInput{Slug: "nope"}, ""); err == nil {
		t.Error("an unknown edition was served")
	}
}
