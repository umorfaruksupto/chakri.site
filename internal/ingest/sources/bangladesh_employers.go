package sources

import (
	_ "embed"
	"net/url"
	"strings"
	"unicode"
)

//go:embed bangladesh-excluded-employers.txt
var excludedBangladeshEmployers string

// ExcludedBangladeshEmployer applies the local catalogue's employer policy.
// Match identities and domain boundaries, never arbitrary words such as "global".
func ExcludedBangladeshEmployer(name, website string) bool {
	normalized := employerIdentity(name)
	u, _ := url.Parse(website)
	host := ""
	if u != nil {
		host = strings.ToLower(u.Hostname())
	}
	for line := range strings.SplitSeq(excludedBangladeshEmployers, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		n, domain, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		domain = strings.TrimSpace(domain)
		if (normalized != "" && normalized == employerIdentity(n)) || host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func employerIdentity(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}
