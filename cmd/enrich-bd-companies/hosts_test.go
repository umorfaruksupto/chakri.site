package main

import "testing"

func TestEmployerHost(t *testing.T) {
	cases := map[string]string{
		"https://www.bpsc.gov.bd/pages/x?utm_source=a": "bpsc.gov.bd",
		"https://nactar.teletalk.com.bd/nactar2026/":   "",
		"https://forms.gle/abc":                        "",
		"https://jobs.lever.co/acme/1":                 "",
		"https://career.aibl.com.bd/":                  "aibl.com.bd",
		"https://x.s3.us-east-2.amazonaws.com/a.pdf":   "",
		"not a url": "",
	}
	for in, want := range cases {
		if got := employerHost(in); got != want {
			t.Errorf("employerHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMostCommonHostIsStable(t *testing.T) {
	got := mostCommonHost([]string{"https://b.com/1", "https://a.com/1", "https://b.com/2", "https://a.com/2", "https://t.me/x"})
	if got != "a.com" {
		t.Fatalf("got %q, want a.com (tie breaks alphabetically)", got)
	}
	if mostCommonHost([]string{"https://forms.gle/x"}) != "" {
		t.Fatal("a form host must not count")
	}
}

func TestNameKeyMatchesLogoFold(t *testing.T) {
	if got := nameKey("Pridesys IT Ltd."); got != "pridesysit" {
		t.Fatalf("got %q", got)
	}
	if got := nameKey(" জাতীয় বিশ্ববিদ্যালয় "); got != "জাতীয় বিশ্ববিদ্যালয়" {
		t.Fatalf("a non-Latin name is keyed by its own text, got %q", got)
	}
}
