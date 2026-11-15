import catalog from './data/syllabi.json';
import type { Job } from './types';

export const SYLLABI = catalog.editions;
export const SYLLABUS_REFERENCES = catalog.references;
type Syllabus = (typeof SYLLABI)[number];

type SyllabusJob = Pick<Job, 'title' | 'company' | 'url' | 'source'> &
  Partial<Pick<Job, 'countries' | 'posted_at'>>;
type Match = { syllabus: Syllabus; reason: string; relation: 'Exam-specific' | 'Related reference' };

export function syllabusSearchText(value: string): string {
  return value.normalize('NFKC').toLowerCase()
    .replace(/[০-৯]/g, (digit) => String('০১২৩৪৫৬৭৮৯'.indexOf(digit)))
    .replace(/\./g, '').replace(/[()[\]–—-]/g, ' ').replace(/\s+/g, ' ').trim();
}

const BANGLA_TERMS: [string, string][] = [
  ['বিসিএস', 'bcs'], ['এনটিআরসিএ', 'ntrca'], ['প্রিলিমিনারি', 'preliminary'], ['লিখিত', 'written'],
  ['প্রাথমিক', 'primary'], ['শিক্ষক', 'teacher'], ['কলেজ', 'college'], ['স্কুল', 'school'],
  ['বিশেষ', 'special'], ['বিজেএস', 'bjs'], ['বিচার', 'judicial'], ['জজ', 'judge'],
  ['গণিত', 'mathematics'], ['ইংরেজি', 'english'], ['বাংলা', 'bangla'], ['বিজ্ঞান', 'science'],
];

/** Localized search words map to catalog wording without changing the source text. */
export function syllabusTerms(query: string): string[] {
  let text = syllabusSearchText(query);
  for (const [bangla, english] of BANGLA_TERMS) text = text.replaceAll(bangla, english);
  return text.split(/\s+/).filter(Boolean);
}

/** Every word of the query must appear in the edition's description or subjects. */
export function searchSyllabi(query: string, family = ''): Syllabus[] {
  const terms = syllabusTerms(query);
  return SYLLABI.filter((entry) => {
    if (family && entry.family !== family) return false;
    const text = syllabusSearchText([entry.title, entry.family, entry.stage, entry.edition,
      entry.summary, ...entry.subjects].join(' '));
    return terms.every((term) => text.includes(term));
  });
}

/** Match recruitment identity, never shared study subjects or eligibility prose. */
export function matchJobSyllabi(job: SyllabusJob): Match[] {
  if (job.countries?.length && !job.countries.includes('bd')) return [];
  const title = syllabusSearchText(job.title);
  const company = syllabusSearchText(job.company);
  let host = '';
  try { host = new URL(job.url).hostname.toLowerCase(); } catch { /* A manual job may have no URL. */ }
  const isHost = (domain: string) => host === domain || host.endsWith(`.${domain}`);
  const bpsc = job.source === 'bpsc' || isHost('bpsc.gov.bd') || isHost('bpsc.teletalk.com.bd') ||
    /\bbpsc\b|bangladesh (?:public|civil) service commission|বাংলাদেশ সরকার[িী] কর্ম কমিশন/.test(company);
  const matches: Match[] = [];
  const add = (slug: string, reason: string, exact = false) => {
    const syllabus = SYLLABI.find((entry) => entry.slug === slug);
    if (syllabus) matches.push({ syllabus, reason, relation: exact ? 'Exam-specific' : 'Related reference' });
  };

  const bcs = /\bbcs\b|বিসিএস|bangladesh civil service/.test(title);
  const ordinal = title.match(/(?:^|\s)(\d{1,2})(?:st|nd|rd|th|তম|ম)?\s*(?:(?:special|বিশেষ)\s+)?(?:bcs\b|বিসিএস)/)?.[1] ??
    title.match(/(?:\bbcs|বিসিএস)\s*(?:(?:special|বিশেষ)\s+)?(\d{1,2})(?:st|nd|rd|th|তম|ম)?(?:\s|$)/)?.[1];
  if (bcs && bpsc) {
    const special = /\bspecial\b|বিশেষ/.test(title);
    const written = /\bwritten\b|লিখিত/.test(title);
    const preliminary = /\bprelim(?:inary)?\b|প্রিলিমিনারি/.test(title);
    if (ordinal === '51' && special) {
      add('bcs-51-special', 'The posting names the 51st special BCS examination.', true);
    } else if (!special) {
      if (ordinal === '50' && !written) {
        add('bcs-50-preliminary', 'The posting names the 50th BCS examination.', true);
      }
      if (!preliminary) {
        add('bcs-written', 'General BCS written reference. Check the notice for the applicable subject and edition.');
        if (/ceramic|glass|food engineer|সিরামিক|গ্লাস|ফুড ইঞ্জিনিয়ার/.test(title)) {
          add('bcs-technical-supplement', 'The BCS post names a subject covered by the technical supplement.');
        }
      }
    }
    return matches;
  }

  if (bpsc && /\bnon cadre\b|নন ক্যাডার/.test(title)) {
    const grade = title.match(/(?:\bgrade\s*|গ্রেড\s*)(\d{1,2})\b/)?.[1] ??
      title.match(/(\d{1,2})(?:তম|ম|th|st|nd|rd)?\s*গ্রেড/)?.[1];
    if (!grade || (Number(grade) >= 9 && Number(grade) <= 13)) {
      add('non-cadre-policy-2023', 'BPSC non-cadre recruitment reference for grades 9–13; confirm the grade and post type.');
    }
    return matches;
  }

  const ntrca = /\bntrca\b|এনটিআরসিএ/.test(company) ||
    /বেসরকারি শিক্ষক নিবন্ধন/.test(company) || isHost('ntrca.gov.bd') || isHost('ntrca.teletalk.com.bd');
  if (ntrca && /teacher|lecturer|registration|শিক্ষক|প্রভাষক|নিবন্ধন/.test(title)) {
    if (/15(?:th|তম)?\s*(?:ntrca|registration|শিক্ষক নিবন্ধন)|পঞ্চদশ/.test(title) &&
      /prelim|প্রিলিমিনারি/.test(title)) {
      add('ntrca-15-preliminary', 'The posting names the historical 15th registration preliminary examination.', true);
    } else if (!/prelim|প্রিলিমিনারি/.test(title)) {
      const reason = 'Teacher-registration reference; confirm the level, subject and current exam notice.';
      if (/school\s*(?:level\s*)?2|স্কুল\s*(?:পর্যায়|পর্যায়)?\s*2/.test(title)) add('ntrca-school-2-written', reason);
      else if (/college|lecturer|কলেজ|প্রভাষক/.test(title)) add('ntrca-college-written', reason);
      else if (/school|স্কুল|বিদ্যালয়|বিদ্যালয়/.test(title)) add('ntrca-school-written', reason);
      else {
        add('ntrca-college-written', 'The posting does not specify a level. Use this only for college-level registration.');
        add('ntrca-school-written', 'The posting does not specify a level. Use this only for school-level registration.');
        add('ntrca-school-2-written', 'The posting does not specify a level. Use this only for School-2 registration.');
      }
    }
    return matches;
  }

  const dpe = isHost('dpe.gov.bd') || isHost('dpe.teletalk.com.bd') ||
    /directorate of primary education|প্রাথমিক শিক্ষা অধিদপ্তর|^dpe$/.test(company);
  if (dpe && /assistant teacher|সহকারী শিক্ষক/.test(title)) {
    if (!job.posted_at || job.posted_at.slice(0, 10) >= '2025-08-28') {
      add('primary-teacher-rules-2025', 'DPE assistant-teacher recruitment rules. These cover exam structure, not a complete topic syllabus.');
    }
    return matches;
  }

  const bjsc = isHost('bjsc.gov.bd') || /\bbjsc\b|bangladesh judicial service commission|বাংলাদেশ জুডি[সশ][^\s]* সার্ভিস কমিশন/.test(company);
  if (bjsc && /assistant judge|civil judge|সহকারী জজ|সিভিল জজ|\bbjs\b|বিজেএস/.test(title)) {
    add('bjs-detailed', 'Judicial Service recruitment reference; confirm the syllabus against this examination notice.');
  }
  return matches;
}
