package sources

import (
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/classify"
)

// seedCategoryGovtPortal names the seed-list rows that are official Teletalk application
// portals; every other category is an employer's site.
const seedCategoryGovtPortal = "govt-portal"

// seedCategoryGovtSite names the rows that are a public body's own national-portal site,
// <body>.gov.bd, whose recruitment notices bd_gov_portal reads.
const seedCategoryGovtSite = "govt-site"

// seedCategoryATS prefixes a row whose employer recruits through an ATS with its own adapter,
// as in "ats:trakstar | Therap | therap": that adapter reads the platform's API.
const seedCategoryATS = "ats:"

// SeedProvider is the provider a row of the Bangladesh seed list is crawled through.
func SeedProvider(category string) string {
	switch category {
	case seedCategoryGovtPortal:
		return TeletalkPortalProvider
	case seedCategoryGovtSite:
		return BDGovPortalProvider
	}
	if provider, ok := strings.CutPrefix(category, seedCategoryATS); ok {
		return provider
	}
	return CompanyCareerPageProvider
}

// bdTZ is Bangladesh Standard Time. Circulars state local times and last dates.
var bdTZ = time.FixedZone("BST", 6*3600)

// bdCategory is the category of a Bangladeshi posting whose title the English dictionary
// cannot file: Bangla titles and local job names ("Upper Division Assistant", "Officer,
// Accounts"). Search withholds a posting with no category, so without this fallback they are
// stored and never shown. It answers "" when the dictionary reaches the title, because
// a set value would override a more exact answer than this one.
func bdCategory(title, bangla string) string {
	if academicTitle.MatchString(title + " " + bangla) {
		return "education"
	}
	if classify.Parse(title).Category != "" {
		return ""
	}
	var j Job
	bdgovtjobClassify(&j, strings.TrimSpace(title+" "+bangla), "")
	return j.Category
}

// ExcludedBangladeshTitle is the shared professional-catalogue title gate.
// It inspects the title only: a circular can mention an excluded role in its body.
func ExcludedBangladeshTitle(title string) bool { return bdLowSkillTitle(title, "") }

// bdLowSkillTitle reports a post section 1.1 of docs/bangladesh-sources.md leaves out.
func bdLowSkillTitle(title, bangla string) bool {
	return bdgovtjobLowSkillTitle(strings.TrimSpace(title + " " + bangla))
}
