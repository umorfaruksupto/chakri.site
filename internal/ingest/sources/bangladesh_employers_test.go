package sources

import "testing"

func TestExcludedBangladeshEmployer(t *testing.T) {
	for _, tc := range []struct {
		name, website string
		want          bool
	}{
		{"Gildan", "", true},
		{"Therap (BD)", "", true},
		{"Local subsidiary", "https://jobs.ey.com/careers", true},
		{"PRIME BANK PLC", "https://career.primebank.com.bd", false},
		{"Global Heavy Chemicals Ltd.", "https://www.opsoglobal.com", false},
		{"BRAC", "https://careers.brac.net", false},
		{"Not Google", "https://notgoogle.com", false},
	} {
		if got := ExcludedBangladeshEmployer(tc.name, tc.website); got != tc.want {
			t.Errorf("ExcludedBangladeshEmployer(%q, %q) = %v, want %v", tc.name, tc.website, got, tc.want)
		}
	}
}
