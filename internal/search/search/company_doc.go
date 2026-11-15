package search

import (
	"net/url"
	"time"

	"github.com/strelov1/freehire/internal/platform/db"
)

const (
	// companyIndexUID is the production companies search index — separate from the
	// jobs index, so building it cannot regress jobs search. companyRebuildUID is the
	// throwaway index a full rebuild streams into before the atomic swap (see
	// CompanyRebuild). companyPrimaryKey is `slug` (the natural company key), not the
	// jobs index's numeric `id`; the shared ensure/create helpers are parameterized on
	// the primary key, so both index families share one code path.
	companyIndexUID   = "companies"
	companyRebuildUID = "companies_rebuild"
	companyPrimaryKey = "slug"
)

// CompanyDocument is a company as stored in the Meilisearch companies index,
// separate from the jobs index. It is keyed by `slug` (the natural company key,
// used as this index's primary key). It carries both the fields the list endpoint
// serves — `name`, `tagline`, `industries`, `hq_country`, `job_count` (the
// db.ListCompaniesRow wire shape) — and the denormalized facet arrays/scalars the
// list filters on. Meilisearch returns the whole document on a hit regardless of
// which attributes are searchable/filterable, so the handler projects a hit back
// onto db.ListCompaniesRow and the response contract is unchanged.
//
// pgtype scalars are unwrapped to plain strings (empty when NULL): a Meili document
// is plain JSON, and the handler re-wraps them into pgtype.Text when projecting the
// response so byte-for-byte parity with the Postgres path is preserved.
type CompanyDocument struct {
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Tagline    string   `json:"tagline"`
	Industries []string `json:"industries"`
	// IndustriesDerived is RefreshCompanyFacets' materialized translation of the
	// company's own domains into industries — already empty for a company with a
	// curated Industries or with more than two domains (see the change design).
	// CompanyFilterFromValues ORs it into the same group as Industries; it is never
	// served in the API response, only queried.
	IndustriesDerived []string `json:"industries_derived"`
	HqCountry         string   `json:"hq_country"`
	JobCount          int32    `json:"job_count"`
	Collections       []string `json:"collections"`
	Regions           []string `json:"regions"`
	Countries         []string `json:"countries"`
	Domains           []string `json:"domains"`
	CompanyTypes      []string `json:"company_types"`
	CompanySizes      []string `json:"company_sizes"`
	RemoteRegions     []string `json:"remote_regions"`
	YcBatch           []string `json:"yc_batch"`
	YcStatus          []string `json:"yc_status"`
	YcStage           []string `json:"yc_stage"`
	YcFlags           []string `json:"yc_flags"`
	Maturity          string   `json:"maturity"`
	Subindustry       string   `json:"subindustry"`
	// FeedbackCount/FeedbackRatingAvg mirror companies.feedback_count/
	// feedback_rating_avg (internal/engage/companyfeedback) — display-only here.
	// FeedbackRatingAvg 0 means "no rating" (an average is never really 0:
	// ratings are 1-5), the same absent-is-zero-value convention JobCount uses;
	// neither is a Meili-sortable attribute yet, so "sort by rating" only
	// works on the Postgres path (see ListCompanies in
	// internal/platform/db/queries/companies.sql) until that's added deliberately,
	// alongside the reindex it requires.
	FeedbackCount     int32   `json:"feedback_count"`
	FeedbackRatingAvg float32 `json:"feedback_rating_avg"`
	// UpdatedAt is the row's last write, carried solely so the company sitemap —
	// which pages this index (see sitemap.go) — can emit a <lastmod>. Neither
	// searchable, filterable, nor sortable: a crawler hint, not a query surface.
	UpdatedAt time.Time `json:"updated_at"`
}

// FromCompany maps a stored company row to its index document. The pgtype.Text
// scalars (tagline, hq_country, maturity, subindustry) unwrap to their string
// value — empty when NULL, since pgtype.Text's zero value has an empty String. The
// facet arrays pass through as-is; an empty array simply matches no facet filter.
func FromCompany(c db.Company) CompanyDocument {
	return CompanyDocument{
		Slug:              c.Slug,
		Name:              c.Name,
		Tagline:           c.Tagline.String,
		Industries:        c.Industries,
		IndustriesDerived: c.IndustriesDerived,
		HqCountry:         c.HqCountry.String,
		JobCount:          c.JobCount,
		Collections:       c.Collections,
		Regions:           c.Regions,
		Countries:         c.Countries,
		Domains:           c.Domains,
		CompanyTypes:      c.CompanyTypes,
		CompanySizes:      c.CompanySizes,
		RemoteRegions:     c.RemoteRegions,
		YcBatch:           c.YcBatch,
		YcStatus:          c.YcStatus,
		YcStage:           c.YcStage,
		YcFlags:           c.YcFlags,
		Maturity:          c.Maturity.String,
		Subindustry:       c.Subindustry.String,
		FeedbackCount:     c.FeedbackCount,
		// pgtype.Float4's zero value is {Valid: false}, whose .Float32 is 0 —
		// exactly the "no rating" sentinel this document already wants, so no
		// explicit NULL handling is needed here.
		FeedbackRatingAvg: c.FeedbackRatingAvg.Float32,
		// companies.updated_at is NOT NULL, so .Time is always a real instant.
		UpdatedAt: c.UpdatedAt.Time,
	}
}

// companySettings is the companies index configuration. Search is relevance-first:
// the default ranking rules (words → typo → proximity → attribute → exactness) put
// an exact name match ahead of a mere substring, `sort` keeps an explicit sort
// honoured, and `job_count:desc` is appended as the final tiebreaker so among
// equally-relevant matches the most active company surfaces first — reproducing the
// Postgres path's `job_count DESC` secondary order under a relevance primary.
// Searchable attributes are ordered name → slug → tagline so `attribute` rank
// favours a name hit. The facet arrays/scalars are filterable; `job_count` is
// sortable so the tiebreaker rule can read it. The hiring scope (`job_count > 0`)
// is enforced at index-build time (see reindex-companies), so no query filter is

// its own meta.total.
func CompanyFilterFromValues(v url.Values) any {
	var g [][]string
	for _, f := range companyFacets {
		// splitFacetValues, not nonEmpty: a comma-joined value and a repeated key must mean
		// the same thing, as they always have on the job-search path. Taken literally,
		// `countries=DE,BR` became `countries = "DE,BR"` — a value no company carries, so
		// the request answered ZERO while each code alone answered thousands (measured
		// against production on 2026-09-18: 16,586 and 3,897). That is the worst shape of
		// failure available: not an error, but an empty answer that reads as "no such
		// companies". No facet here holds a value containing a comma — every one is a slug
		// or a code — so splitting cannot take a legitimate value apart.
		included := splitFacetValues(v[f.param])
		if len(included) == 0 {
			continue
		}
		group := make([]string, 0, len(included))
		for _, val := range included {
			group = append(group, Eq(f.attr, val))
		}
		// An industry reaches a company from two ORDERED sources: the curated
		// `industries` an importer wrote, and `industries_derived` — RefreshCompanyFacets'
		// materialized translation of the company's own domains, already empty for a
		// company with a curated industry or with more than two domains (a domains union
		// that wide describes hiring range, not business; see the change design). Both
		// arms join the SAME group, so they OR, with no runtime emptiness/count check
		// needed here — precedence and the domain-count threshold are baked in at
		// materialization time.
		if f.param == "industries" {
			for _, val := range included {
				group = append(group, Eq("industries_derived", val))
			}
		}
		g = append(g, group)
	}
	return Filter(g...)
}

// CompanySearchParams is a company search request against the companies index.
// Filter is the value built by CompanyFilterFromValues (nil for none).
type CompanySearchParams struct {
	Query  string
	Filter any
	Limit  int
	Offset int
}

// CompanyResult holds the matched company documents and Meilisearch's estimated
// total (the filtered count that backs the list's meta.total on the Meili path).
type CompanyResult struct {
	Hits  []CompanyDocument
	Total int64
}

// SearchCompanies runs a ranked query against the companies index and decodes the
// hits. The index binding is taken lazily from the shared manager, so this adds no
// state to Client and never touches the jobs index fields. Error mapping mirrors
// Search: a cancelled context re-raises the sentinel, and a Meili 400 (a malformed
