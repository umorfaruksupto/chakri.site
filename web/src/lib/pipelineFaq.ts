// How-it-works landing FAQ — the single source for both the visible section
// (HowItWorksLandingView.svelte) and the FAQPage JSON-LD (routes/how-it-works). Answers
// are written from docs/architecture.md and the root AGENTS.md.
import type { FaqItem } from './seo';

export const PIPELINE_FAQ: FaqItem[] = [
  {
    question: 'Where do the jobs on Chakri.site come from?',
    answer:
      'From Bangladesh employers and public bodies: careers pages and applicant systems, official Teletalk application portals, BPSC and ministry recruitment notices, and circular sites that carry government, bank, NGO and private-company hiring. Every listing links back to the original circular.',
  },
  {
    question: 'How fresh is a posting when I see it?',
    answer:
      'Each source is crawled on its own schedule, several times a day for most of them. A new circular typically clears collection, tagging and duplicate checks within the same day it is published.',
  },
  {
    question: 'Why do some postings have more detail than others?',
    answer:
      'Detail depends on how much the circular itself says. A one-line notice stays a one-line notice — nothing is invented to fill a gap, and an image-only circular points you to the original.',
  },
  {
    question: 'If a circular is repeated on several sites, which one do I see?',
    answer:
      "One listing, preferring the employer's or public body's own notice over a copy on a circular site. The listing still tells you where it is hosted, and you should always apply through the official notice.",
  },
  {
    question: 'Is there a syllabus for government job exams?',
    answer:
      'Yes, for the exams where an official document exists: BCS, non-cadre, NTRCA teacher registration, primary teaching and judicial service. Matching jobs link to the syllabus, and the library is searchable by exam, subject or any phrase in the document, in English or Bangla. Bank and private-company exams set their own papers, so no syllabus is shown for them.',
  },
  {
    question: 'Can I use Chakri.site inside ChatGPT or Claude?',
    answer:
      'Yes. Add the Chakri.site connector once on chatgpt.com or claude.ai, sign in with your Chakri.site account when asked, and it appears in the ChatGPT mobile app and the Claude desktop app on the same account. Then ask for jobs, employers, salaries or an exam syllabus in plain words.',
  },
  {
    question: 'Can search show a job that was already deleted?',
    answer:
      'No — the index is rebuilt from the current catalogue and swapped in as a whole, never patched in place, so a search can only return what was true at that rebuild.',
  },
];
