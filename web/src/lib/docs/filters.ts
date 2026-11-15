// The job-search filter vocabulary, for the docs. The bulk of the facet rows are
// DERIVED from the live FACETS registry (web/src/lib/facets.ts) — itself driven
// by the generated contracts mirrored from the Go StringFacets map — so a facet
// the SPA renders documents itself. A few StringFacets keys the SPA does not
// surface (company_size, education_level, salary_period) are added by hand so the
// docs cover the FULL API vocabulary, not just the SPA subset. The numeric/boolean
// filters and recipes are hand-written; they live in query_filter.go with no
// generated counterpart.
//
// Note on modifiers: query_filter.go applies repeat-OR, `_mode=and`, and
// `_exclude` UNIFORMLY to every string facet, so the docs state that once in
// FILTER_MODIFIERS rather than per row (the per-facet AND/OR toggle in facets.ts
// is a SPA UI choice, not an API limit).

import { FACETS } from '../facets';

/** One documented filter parameter. */
export interface FilterRow {
  param: string;
  label: string;
  /** Human summary of the accepted values. */
  values: string;
}

// A facet with no static option list is an open vocabulary (skills, countries,
// company_slug): its values come from the live distribution, so we point readers
// at /jobs/facets instead of enumerating them.
const OPEN_VOCAB = 'Open vocabulary — call /jobs/facets for live values';

function valuesOf(options?: { value: string }[]): string {
  if (!options || options.length === 0) return OPEN_VOCAB;
  return options.map((o) => o.value).join(', ');
}

// StringFacets keys the SPA registry (facets.ts) does not render, kept in sync by
// hand. Values mirror the Go vocabularies (internal/dict/vocab).
const API_ONLY_FACETS: FilterRow[] = [
  { param: 'company_size', label: 'Company size', values: '1-10, 11-50, 51-200, 201-500, 501-1000, 1000+' },
  { param: 'education_level', label: 'Education level', values: 'none, bachelor, master, phd' },
  { param: 'salary_period', label: 'Salary period', values: 'year, month, day, hour' },
];

// A facet whose value list needs saying more than enumerating. Keyed by param, this
// replaces the derived `values` text for that row only — the row itself still comes
// from the FACETS registry, so the facet cannot be documented twice or go missing.
const VALUES_OVERRIDE: Record<string, string> = {
  cities:
    'Open vocabulary — call /jobs/facets for live values. Recognized dictionary aliases such as München and Köln resolve to their canonical city names.',
  // The one-sided vocabulary. An integrator who reads `role_type_exclude` as a
  // positive individual-contributor filter is building on a claim the catalogue
  // cannot support, so the caveat has to ride with the row rather than be inferred.
  role_type:
    'people_manager — the title names a people-management role. One value only: carrying nothing means no management marker was found, NOT that the posting is individual-contributor work, so role_type_exclude means "no marker", not "IC"',
};

// A note appended to a facet's value list rather than replacing it. `management` is no
// longer a category, but an integration built before its retirement still sends it, and
// the filter answers it rather than matching nothing (search.retiredCategory).
const VALUES_NOTE: Record<string, string> = {
  clearance_levels:
    '. none = no detected clearance requirement (the same postings as requires_clearance=false); other = a non-US scheme (UK SC/DV, AU NV1, NATO) or a clearance stated with no level; interim is stated beside a level, not instead of one',
  category: '. The retired value management is still accepted and answered as role_type=people_manager',
  perks: ' — matched from the description; a posting without one does not mention it, which is not the same as not offering it',
  equity: ' — not_stated means none was read, not that the job offers no equity',
  engagement:
    ' — employee or own business, in each market\'s own term (UK IR35, US W-2/1099/C2C, Polish B2B and umowy, Brazilian CLT/PJ, Russian ТК/ГПХ/самозанятость/ИП, German, Dutch, French, Spanish and Argentine freelance statuses), as the title, the description or a source\'s own contract-type field states it; a posting offering several carries each, one that does not say carries none. Separate from employment_type',
};

// The facets the reference documents. The API accepts more (regions, countries, relocation,
// clearance, perks…); they are left out because they say nothing useful about a Bangladesh
// board. Add a param here to document it again.
const DOCUMENTED = new Set([
  'category', 'cities', 'work_mode', 'seniority', 'employment_type', 'domains', 'company_slug',
  'company_type', 'skills', 'posting_language', 'salary_currency', 'collections',
]);
const DOCUMENTED_API_ONLY = new Set(['company_size', 'education_level', 'salary_period']);

/** Every documented string facet: the SPA-derived rows plus the API-only ones. */
export const FILTER_FACETS: FilterRow[] = [
  ...FACETS.filter((f) => DOCUMENTED.has(f.param)).map((f) => ({
    param: f.param,
    label: f.label,
    values: (VALUES_OVERRIDE[f.param] ?? valuesOf(f.options)) + (VALUES_NOTE[f.param] ?? ''),
  })),
  ...API_ONLY_FACETS.filter((f) => DOCUMENTED_API_ONLY.has(f.param)),
];

/** Non-facet filters: numeric ranges and posting age. These live in
 *  query_filter.go outside StringFacets, so they are documented by hand. */
export const FILTER_EXTRAS: FilterRow[] = [
  {
    param: 'salary_min',
    label: 'Minimum salary',
    values: 'integer — jobs whose minimum salary is at least this (pair with salary_currency)',
  },
  {
    param: 'salary_max',
    label: 'Maximum salary',
    values: 'integer — jobs whose maximum salary is at most this (pair with salary_currency)',
  },
  {
    param: 'experience_years_min',
    label: 'Minimum experience',
    values: 'integer — jobs requiring at least this many years',
  },
  {
    param: 'experience_years_max',
    label: 'Maximum experience',
    values:
      'integer — jobs requiring at most this many years, the same figure experience_years_min bounds from below. Use 0 for jobs stating no prior experience is required. Jobs that state no requirement are excluded when a bound is set',
  },
  {
    param: 'posted_within_days',
    label: 'Posted within',
    values:
      'integer — jobs whose SOURCE states a posting date in the last N days. Some boards restate that date on every crawl, so a job open for months can satisfy a narrow bound here; open_within_days is the one that cannot be rewritten from outside',
  },
  {
    param: 'open_within_days',
    label: 'Open within',
    values:
      'integer — jobs first recorded by Chakri.site in the last N days, i.e. how long the posting has been in the catalogue regardless of the date its source states. Independent of posted_within_days; both may be set and they narrow together',
  },
];

/** How the cross-facet modifiers behave — they apply to every string facet. */
export const FILTER_MODIFIERS = [
  'Pass multiple values as a comma-separated list to OR them: `skills=go,rust` matches either. Repeating the param (`skills=go&skills=rust`) also works.',
  'Add `<param>_mode=and` to require all selected values: `skills=go,rust&skills_mode=and` matches both.',
  'Add `<param>_exclude=<value>` to exclude matches: `company_type_exclude=outstaff` drops outstaff jobs.',
  'Different facets are ANDed together; numeric filters are ANDed too.',
  'A param no filter reads is ignored rather than refused, so old links keep working, and comes back in `meta.ignored_params`. Check it: a dropped filter otherwise looks like a genuinely broad result.',
];

/** Worked filter recipes shown as ready-to-run examples. */
export interface Recipe {
  title: string;
  query: string;
}

export const RECIPES: Recipe[] = [
  { title: 'Banking and finance jobs in Dhaka', query: 'category=finance&cities=dhaka' },
  { title: 'Software jobs, newest first', query: 'category=software_engineering&sort=posted_at&order=desc' },
  { title: 'Remote jobs', query: 'work_mode=remote' },
  { title: 'Jobs posted in Bangla', query: 'posting_language=bn' },
  { title: 'Entry level: at most one year of experience', query: 'experience_years_max=1' },
  { title: 'Posted in the last 7 days', query: 'posted_within_days=7' },
  { title: 'Search a company by name', query: 'q=Grameenphone' },
];
