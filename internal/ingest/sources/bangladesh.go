package sources

import (
	"regexp"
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

// bdNotJobTitle matches the titles of university and portal pages that are not vacancies:
// admission and course-registration circulars, scholarships, exam and holiday notices, and
// the generic page labels a career page's link list carries ("Details", "Online Apply"). A
// crawler that takes every circular link on a university site stored them as jobs, and they
// were most of the catalogue's "administration" category. A recruitment notice ("নিয়োগ
// বিজ্ঞপ্তি") is a vacancy and is not matched; neither is an Admission Officer.
var bdNotJobTitle = regexp.MustCompile(`(?i)admission\s+(?:circular|notice|test|result|schedule|form)|circular.*admission|(?:evening|executive)\s+mba|(?:phd|master'?s|m\.?phil)\s+admission|course\s+registration|registration\s+(?:notice|circular|schedule)|notice\s+for\s+new|scholarship|stipend|exam(?:ination)?\s+(?:routine|schedule|notice|result)|\bresults?\b.*(?:semester|session)|ভর্তি(?:\s|$|-|ও|র|\p{M})|রেজিস্ট্রেশন|রেজিষ্ট্রেশন|বৃত্তি|অনুদান|পরীক্ষা সংক্রান্ত|ফলাফল|শিক্ষাবর্ষ|বিশ্ববিদ্যালয় বন্ধ|ছুটি|^\s*\|\s*\w+\s*$|^\s*(?:career opportunities|details|online apply|further information|career portal|join the world.s biggest family|[a-z]+ career portal)\s*$|^\d{1,2}\s?[A-Za-z]{3}\s*বিজ্ঞপ্তি|^বিজ্ঞপ্তি\s*\(?\d*\)?\s*$`)

// bdLowSkillTitle reports a posting that section 1.1 of docs/bangladesh-sources.md leaves out,
// or whose title shows it is a notice and not a vacancy (bdNotJobTitle).
func bdLowSkillTitle(title, bangla string) bool {
	return bdgovtjobLowSkillTitle(strings.TrimSpace(title+" "+bangla)) || bdNotJobTitle.MatchString(strings.TrimSpace(title))
}
