// The stages a posting passes through before it's searchable, roughly in the order a
// reader should follow them — "roughly" because it isn't a strict single-pass pipeline:
// deduplicate (below) actually runs at two different points, which is why the page
// doesn't number these. Written from docs/architecture.md and the root AGENTS.md; kept
// in one file so the page's copy and its illustration registry
// (pipeline/StageIllustration.svelte) cannot name a stage that has no picture, or draw
// one nothing describes.
export type StageKey = 'ingest' | 'derive' | 'enrich' | 'deduplicate' | 'reindex';

export type Stage = {
  key: StageKey;
  title: string;
  blurb: string;
  detail: string;
};

export const PIPELINE_STAGES: Stage[] = [
  {
    key: 'ingest',
    title: 'Ingest',
    blurb: 'Collected from Bangladesh employers and public bodies, several times a day.',
    detail:
      "Chakri.site reads Bangladesh job circulars where they are first published: employers' own careers pages and applicant systems, official Teletalk application portals, BPSC and ministry recruitment notices, and the circular sites that carry bank, NGO, pharma and group-of-company hiring. Each source runs on its own schedule so one slow site never holds up the rest, and a source that keeps failing backs off instead of being hammered every run.",
  },
  {
    key: 'derive',
    title: 'Derive',
    blurb: 'Tagged from fixed Bangladesh dictionaries — never guessed.',
    detail:
      'This step never invents a value: it looks a term up in a closed dictionary (job category, seniority, Bangladesh divisions and districts, skills) and tags the posting if it finds a match, and emits nothing for anything it doesn\'t recognize. Bengali digits and Bangla titles are read the same way as English ones. That is deliberate — a facet built on a guess degrades quietly, and quietly is the one way a filter is allowed to fail here.',
  },
  {
    key: 'enrich',
    title: 'Enrich',
    blurb: "An LLM reads what a dictionary can't tag.",
    detail:
      'This runs from a queue, not inline with the crawl, so a slow model call never holds up ingest. Every result is validated against a fixed schema before it reaches you; one that fails validation is dropped rather than shown half-formed.',
  },
  {
    key: 'deduplicate',
    title: 'Deduplicate',
    blurb: 'One circular, one listing, even when ten sites repeat it.',
    detail:
      "This actually runs twice. Ingest itself never stores the same posting from the same source twice; separately, a later pass clusters near-duplicate postings by role and company across different boards and collapses them into one — including the aggregator's copy of a job we already have straight from the source. You see one listing, and the original circular link is still there for you to check — always apply on the official notice.",
  },
  {
    key: 'reindex',
    title: 'Reindex',
    blurb: 'Rebuilt and swapped in — search never goes down.',
    detail:
      'The index is rebuilt from scratch and swapped in atomically, so a search you run mid-rebuild reads the old, complete index or the new one — never a half-written one in between.',
  },
];
