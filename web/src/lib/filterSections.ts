// Presentation groupings for the filter modal.
//
// - RAIL_SECTIONS: the three headings the modal's left rail groups facets under.
// - CATEGORY_GROUP / CATEGORY_GROUPS: the Specialization (category) facet's values
//   grouped into collapsible sections — the modal's "Departments"-style hierarchy.
//
// CATEGORY_GROUP is a Record keyed by every Category value, so a category missing a
// group is a compile error (svelte-check): a newly added backend category can't
// silently fall out of the modal.

import { CATEGORY_VALUES, FACET_ALIASES, type Category } from './generated/contracts';
import { optionMatches } from './facets';
import { categoryLabel } from './labels';

// `SAVED` heads the job modal's "My filters" tab; `FILTERS` heads the (single-section)
// company modal rail. Both ride the same shell as the job sections below.
export type RailSection = 'SAVED' | 'ROLE' | 'PAY & BENEFITS' | 'REQUIREMENTS & ELIGIBILITY' | 'FILTERS';

/** Display order of the specialization section headings. Shaped for the Bangladesh job
 *  market (administration, education, engineering, banking, NGO, sales, IT), not for a
 *  software-only board. 'Other' holds the postings no category describes, so every posting
 *  stays reachable from the picker. */
const CATEGORY_GROUP_ORDER = [
  'IT & Software',
  'Engineering & Technical',
  'Business & Finance',
  'Sales & Marketing',
  'Administration & HR',
  'Education & Health',
  'Design & Media',
  'Services & Retail',
  'Other',
] as const;

type CategoryGroup = (typeof CATEGORY_GROUP_ORDER)[number];

/** Each category → its section. Keyed by the full Category union: a missing key
 *  fails the type-check, keeping the grouping exhaustive as the vocabulary grows. */
const CATEGORY_GROUP: Record<Category, CategoryGroup> = {
  software_engineering: 'IT & Software',
  backend: 'IT & Software',
  frontend: 'IT & Software',
  fullstack: 'IT & Software',
  mobile: 'IT & Software',
  devops: 'IT & Software',
  it_support: 'IT & Software',
  network_engineering: 'IT & Software',
  data_analytics: 'IT & Software',
  qa: 'IT & Software',
  engineering_design: 'Engineering & Technical',
  industrial_engineering: 'Engineering & Technical',
  architecture: 'Engineering & Technical',
  science: 'Engineering & Technical',
  manufacturing: 'Engineering & Technical',
  skilled_trades: 'Engineering & Technical',
  occupational_safety: 'Engineering & Technical',
  finance: 'Business & Finance',
  operations: 'Business & Finance',
  project_management: 'Business & Finance',
  business_analysis: 'Business & Finance',
  legal: 'Business & Finance',
  marketing: 'Sales & Marketing',
  sales: 'Sales & Marketing',
  support: 'Sales & Marketing',
  customer_success: 'Sales & Marketing',
  administration: 'Administration & HR',
  hr: 'Administration & HR',
  recruiting: 'Administration & HR',
  education: 'Education & Health',
  healthcare: 'Education & Health',
  social_services: 'Education & Health',
  public_safety: 'Education & Health',
  design: 'Design & Media',
  creative: 'Design & Media',
  logistics: 'Services & Retail',
  hospitality: 'Services & Retail',
  retail: 'Services & Retail',
  personal_services: 'Services & Retail',
  // Every category has a home, so a posting is never findable only by editing the URL. The
  // pane lists a category only when it has Bangladesh listings (CategoryPane), so a wide
  // vocabulary costs the visitor nothing.
  security: 'IT & Software',
  sre: 'IT & Software',
  data_engineering: 'IT & Software',
  data_science: 'IT & Software',
  ml_ai: 'IT & Software',
  ai_engineering: 'IT & Software',
  blockchain: 'IT & Software',
  solutions_engineering: 'IT & Software',
  hardware: 'Engineering & Technical',
  embedded: 'Engineering & Technical',
  product: 'Business & Finance',
  technical_writing: 'Design & Media',
  developer_relations: 'Sales & Marketing',
  other: 'Other',
};

interface CategorySectionOption {
  value: Category;
  label: string;
}

export interface CategorySection {
  name: CategoryGroup;
  options: CategorySectionOption[];
}

/** The category options grouped into ordered, non-empty sections — the source the
 *  Specialization pane renders. Order within a section follows CATEGORY_VALUES. */
export const CATEGORY_GROUPS: CategorySection[] = CATEGORY_GROUP_ORDER.map((name) => ({
  name,
  options: CATEGORY_VALUES.filter((v) => CATEGORY_GROUP[v] === name).map((value) => ({
    value,
    label: categoryLabel(value),
  })),
})).filter((s) => s.options.length > 0);

/** CATEGORY_GROUPS narrowed to the specializations a search matches — by label with
 *  typo tolerance, or by any curated alias ("react developer", "фронтенд"), the same
 *  match the select facets use. Empty groups drop out; an empty search keeps them all. */
export function searchCategoryGroups(query: string, available?: readonly string[]): CategorySection[] {
  const allowed = available ? new Set(available) : null;
  if (!query.trim() && !allowed) return CATEGORY_GROUPS;
  return CATEGORY_GROUPS.map((g) => ({
    ...g,
    options: g.options.filter(
      (o) => (!allowed || allowed.has(o.value)) && (!query.trim() || optionMatches(o, query, FACET_ALIASES)),
    ),
  })).filter((g) => g.options.length > 0);
}

// ---- Rail registry ----------------------------------------------------------
//
// The modal's left rail is a presentation grouping over the underlying param
// facets, not 1:1 with them. Composite entries fold several params or specials into
// one pane: `location` covers regions+countries+cities as a tree; `salary` covers
// the currency facet + the min-salary special (so there's no standalone Currency
// entry — that is the salary/currency merge). `kind` selects which pane renders.

export const RAIL_SECTIONS: RailSection[] = ['ROLE', 'PAY & BENEFITS'];

type RailKind =
  | 'facet'
  | 'category'
  | 'location'
  | 'salary'
  | 'work'
  | 'industry'
  | 'language'
  | 'relocation'
  | 'posted'
  | 'experience'
  // The job modal's "My filters" (saved searches) tab — renders SavedSearches, not a facet control.
  | 'saved';

export interface RailEntry {
  /** Stable pane id (also the URL-hashable key). */
  key: string;
  label: string;
  section: RailSection;
  kind: RailKind;
  /** For kind 'facet': the FacetDef param whose control this entry renders. */
  facetParam?: string;
}

/** One pane of a filter modal's rail: the FacetSections it stacks, in order. Named for the
 *  shape rather than for its first caller — the company and Talent Network rails are both
 *  built from it, and a third consumer of a type called CompanyRailGroup reads as a
 *  mistake. */
export interface RailGroup {
  key: string;
  label: string;
  params: string[];
}

// The company modal's rail. Unlike RAIL every pane is plain facet controls, so a
// group is just its params — related facets fold into one pane so the geography,
// company-shape and YC-directory facets read as three panes instead of nine rows.
//
// A COMPANY_FACETS param missing here is unreachable in the UI, not merely
// ungrouped, so companyRailGroups.test.ts asserts the two sets match.
/** The Talent Network catalogue's rail. Same shape as the company one — a presentation
 *  grouping over TALENT_FACETS, with each param staying a distinct query param.
 *
 *  Specialization leads because it is the question a recruiter arrives with; the derived
 *  category sits beside it in its own pane rather than folded in, because the two ask
 *  different things of the same vocabulary and one pane would suggest they are the same
 *  filter spelled twice. */
export const TALENT_RAIL_GROUPS: RailGroup[] = [
  { key: 'specializations', label: 'Open to', params: ['specializations'] },
  { key: 'skills', label: 'Skills', params: ['skills'] },
  { key: 'seniorities', label: 'Grade', params: ['seniorities'] },
  { key: 'categories', label: 'Has worked in', params: ['categories'] },
  { key: 'location', label: 'Location', params: ['tz', 'cities'] },
];

export const COMPANY_RAIL_GROUPS: RailGroup[] = [
  { key: 'collections', label: 'Collection', params: ['collections'] },
  { key: 'countries', label: 'Country', params: ['countries'] },
  { key: 'industries', label: 'Industry', params: ['industries'] },
  { key: 'company', label: 'Company', params: ['company_type', 'company_size', 'maturity'] },
];

// The rail is deliberately short: what a Bangladeshi job seeker filters by. Entries marked
// DISABLED are kept as comments so they can come back; their facets are recorded in
// filterSections.test.ts (NOT_OFFERED).
export const RAIL: RailEntry[] = [
  // One pane holds the whole "what job" concept: the specialization chips and
  // the AI Specialization facet. It once also held a `role` picker, whose values were
  // specialization × seniority; that facet is retired and its two axes are these.
  //
  // Seniority sits under Experience rather than here: a grade states how much
  // experience a posting wants, which is the question that pane answers, and it sits
  // next to the years ceiling that qualifies it.
  // Labelled "Specialization", the word its pane heading and its summary chip already use.
  { key: 'category', label: 'Specialization', section: 'ROLE', kind: 'category' },
  { key: 'experience', label: 'Experience', section: 'ROLE', kind: 'experience' },
  // How old a posting is, and whether it looks permanently open, both describe the
  // POSTING rather than anything asked of the candidate — so neither belongs under
  // REQUIREMENTS & ELIGIBILITY, where `posted` sat as the rail's last row. They sit
  // beside Experience, the other "how does this posting stand relative to me" question.
  //
  // ONE pane holds both: the age bound and the `reality` classes answer the same
  // question, and the age is most of what makes a posting read as evergreen in the
  // first place. `reality` was once reachable only by hand-editing the URL — declared
  // in FACETS, filterable on the index, absent from the rail. filterSections.test.ts
  // asserts the cover so the next facet cannot go the same way.
  { key: 'posted', label: 'Posted', section: 'ROLE', kind: 'posted' },
  { key: 'location', label: 'Location', section: 'ROLE', kind: 'location' },
  { key: 'work', label: 'Work & employment', section: 'ROLE', kind: 'work' },
  // DISABLED (kept small for Bangladesh): { key: 'skills', label: 'Skills', section: 'ROLE', kind: 'facet', facetParam: 'skills' },
  { key: 'industry', label: 'Industry & collection', section: 'ROLE', kind: 'industry' },
  { key: 'company_slug', label: 'Company', section: 'ROLE', kind: 'facet', facetParam: 'company_slug' },
  // DISABLED (kept small for Bangladesh): { key: 'source', label: 'Source', section: 'ROLE', kind: 'facet', facetParam: 'source' },
  { key: 'salary', label: 'Salary', section: 'PAY & BENEFITS', kind: 'salary' },
  // DISABLED (kept small for Bangladesh): { key: 'perks', label: 'Benefits & Perks', section: 'PAY & BENEFITS', kind: 'facet', facetParam: 'perks' },
  // DISABLED (kept small for Bangladesh): { key: 'language', label: 'Language', section: 'REQUIREMENTS & ELIGIBILITY', kind: 'language' },
  // DISABLED (kept small for Bangladesh): { key: 'relocation', label: 'Relocation', section: 'REQUIREMENTS & ELIGIBILITY', kind: 'relocation' },
];
