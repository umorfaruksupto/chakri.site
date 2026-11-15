package main

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// notEmployerHosts are hosts a posting URL may carry that say nothing about who the employer
// is: the portals that publish circulars for hundreds of bodies, and the file and form hosts a
// circular links to. A logo or website taken from one would put the portal's brand on every
// body that uses it.
var notEmployerHosts = []string{
	"teletalk.com.bd", "bdjobs.com", "jobs.gov.bd", "bpsc.teletalk.com.bd",
	"facebook.com", "fb.com", "linkedin.com", "twitter.com", "x.com", "youtube.com", "t.me",
	"google.com", "forms.gle", "goo.gl", "bit.ly", "drive.google.com", "docs.google.com",
	"wa.me", "whatsapp.com", "instagram.com",
	"greenhouse.io", "lever.co", "workable.com", "smartrecruiters.com", "ashbyhq.com",
	"trakstar.com", "recruitee.com", "bamboohr.com", "myworkdayjobs.com",
	"amazonaws.com", "cloudfront.net", "blob.core.windows.net", "storage.googleapis.com",
	"wixsite.com", "blogspot.com", "wordpress.com", "github.io",
}

// careerLabels are leading labels that name a company's recruiting site, not the company:
// careers.pathao.com is Pathao's, and the logo and website belong to pathao.com.
var careerLabels = map[string]bool{
	"career": true, "careers": true, "job": true, "jobs": true, "recruitment": true,
	"apply": true, "hr": true, "recruit": true,
}

// employerHost returns the registrable-looking host of a posting URL, or "" when the host
// belongs to a portal, a file host or an ATS rather than to the employer.
func employerHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if !strings.Contains(host, ".") {
		return ""
	}
	for _, bad := range notEmployerHosts {
		if host == bad || strings.HasSuffix(host, "."+bad) {
			return ""
		}
	}
	if label, rest, ok := strings.Cut(host, "."); ok && careerLabels[label] && strings.Contains(rest, ".") {
		host = rest
	}
	return host
}

// mostCommonHost picks the host most of a company's postings sit on, ties broken
// alphabetically so a re-run never flips the answer.
func mostCommonHost(urls []string) string {
	counts := map[string]int{}
	for _, raw := range urls {
		if h := employerHost(raw); h != "" {
			counts[h]++
		}
	}
	hosts := make([]string, 0, len(counts))
	for h := range counts {
		hosts = append(hosts, h)
	}
	sort.Slice(hosts, func(i, j int) bool {
		if counts[hosts[i]] != counts[hosts[j]] {
			return counts[hosts[i]] > counts[hosts[j]]
		}
		return hosts[i] < hosts[j]
	})
	if len(hosts) == 0 {
		return ""
	}
	return hosts[0]
}

var legalWords = regexp.MustCompile(`(the|limited|ltd|plc|pvt|private|company|co|inc|corporation|bangladesh|bd)`)
var nonAlnum = regexp.MustCompile(`[^a-z0-9]`)

// nameKey is the fold web/src/lib/logo.ts applies to a company name, so the map written here is
// the map that file looks names up in.
//
// A name with no Latin letters or digits (a Bangla one) folds to nothing, so it is keyed by its
// own trimmed text instead and a Bangla employer still finds its logo.
func nameKey(name string) string {
	if key := nonAlnum.ReplaceAllString(legalWords.ReplaceAllString(strings.ToLower(name), ""), ""); key != "" {
		return key
	}
	return strings.ToLower(strings.TrimSpace(name))
}
