import type { CollectionKind, FilterCollectionGroup } from './collections';

// A section of the /collections hub: one card there, and its own page at
// /collections/group/:slug listing every collection in it. A filter collection
// names its section (`group`); a company collection's section follows from its
// `kind`, so a new tag lands in the right section without anyone listing it here.
//
// The page lives under `group/` rather than beside the collections themselves
// because /collections/:slug is already the collection namespace, and a section
// slug sharing it would one day shadow a collection of the same name.
export type CollectionSectionDef = {
  key: FilterCollectionGroup | CollectionKind;
  slug: string;
  title: string;
  description: string;
};

// In display order. The hub reads in three lenses, tech first:
//   1. the tech stack — layers, languages, frameworks, tooling, AI, roles, levels;
//   2. subjects — the department or profession a job belongs to, tech or not;
//   3. place and terms — Bangladesh's divisions, cities, remote, job types, employers.
// Slugs are URLs (and sitemap entries), so a section is retitled freely but its slug
// is not renamed once published.
const ALL_SECTIONS: CollectionSectionDef[] = [
  {
    key: 'field',
    slug: 'fields',
    title: 'Tech Layers',
    description:
      'Open tech roles by layer of the stack — frontend, backend, mobile, data, cloud, security, QA and more.',
  },
  {
    key: 'language',
    slug: 'languages',
    title: 'Programming Languages',
    description: 'Open roles by the programming language they are written in.',
  },
  {
    key: 'framework',
    slug: 'frameworks',
    title: 'Frameworks & Libraries',
    description: 'Open roles by the framework, library or runtime they build on.',
  },
  {
    key: 'infra',
    slug: 'cloud-infrastructure',
    title: 'Cloud, Data & DevOps Tools',
    description: 'Open roles by the cloud, database and tooling they run on.',
  },
  {
    key: 'ai',
    slug: 'ai-careers',
    title: 'AI & ML Careers',
    description: 'Open AI roles by the kind of AI work they actually are.',
  },
  {
    key: 'role',
    slug: 'roles',
    title: 'Tech Job Titles',
    description: 'Open tech roles by job title — a layer of the stack and a level together.',
  },
  {
    key: 'seniority',
    slug: 'seniority',
    title: 'Experience Level',
    description: 'Open roles by level, from internships to principal engineers.',
  },
  {
    key: 'department',
    slug: 'departments',
    title: 'Departments & Professions',
    description:
      'Beyond tech — jobs by department or profession: engineering, doctors and healthcare, teaching, banking, government, law and more.',
  },
  {
    key: 'division',
    slug: 'divisions',
    title: 'Bangladesh Divisions',
    description: 'Open roles by division — Dhaka, Chattogram, Rajshahi, Khulna, Barishal, Sylhet, Rangpur and Mymensingh.',
  },
  {
    key: 'city',
    slug: 'cities',
    title: 'Top Cities',
    description: 'Open tech roles in the cities with the most of them.',
  },
  {
    key: 'remote',
    slug: 'remote',
    title: 'Remote Work',
    description: 'Fully remote roles, by the region or country they are open to.',
  },
  {
    key: 'industry',
    slug: 'industries',
    title: 'Industries',
    description: 'Open tech roles by the market the employer is in.',
  },
  {
    key: 'job-type',
    slug: 'job-types',
    title: 'Job Types',
    description: 'Contract, part-time and relocation roles.',
  },
  {
    key: 'company-type',
    slug: 'company-types',
    title: 'Company Types',
    description: 'Open tech roles by the kind of company hiring — startups, product companies, agencies and more.',
  },
  {
    key: 'editorial',
    slug: 'company-lists',
    title: 'Company Lists',
    description: 'Open roles at hand-picked groups of companies — Big Tech, unicorns, AI labs and more.',
  },
  {
    key: 'backer',
    slug: 'investors',
    title: 'Investors',
    description: 'Open roles at companies backed by a given accelerator or venture firm.',
  },
  {
    key: 'credential',
    slug: 'visa-sponsors',
    title: 'Visa Sponsors',
    description: 'Open roles at employers on a public register of visa sponsors.',
  },
];

// Sections switched off for the Bangladesh general-jobs site: the tech-stack lenses (every card
// there costs a job-search call, which is what made the hub take ~30s), investors and visa
// registers. Delete a key here to bring its section back.
export const HIDDEN_SECTIONS = new Set<string>([
  'field', 'language', 'framework', 'infra', 'ai', 'role', 'company-type', 'editorial', 'backer', 'credential',
]);

export const COLLECTION_SECTIONS: CollectionSectionDef[] = ALL_SECTIONS.filter((s) => !HIDDEN_SECTIONS.has(s.key));

export function sectionBySlug(slug: string): CollectionSectionDef | undefined {
  return COLLECTION_SECTIONS.find((s) => s.slug === slug);
}
