import pages from './syllabusPages.json';
import { syllabusSearchText, syllabusTerms } from '../syllabi';

type TextPage = { page: number; text: string; quality: string };
const content: Record<string, TextPage[]> = pages;

export function readSyllabus(slug: string, pageNumber: number | undefined, query: string) {
  const document = content[slug];
  if (!document) return null;
  const needle = syllabusSearchText(query);
  const results = needle ? document.filter((p) => syllabusSearchText(p.text).includes(needle)) : [];
  const selected = pageNumber ?? results[0]?.page ?? 1;
  const page = Number.isInteger(selected) ? document[selected - 1] : undefined;
  if (!page) return null;
  return { page, results: results.map((p) => p.page) };
}

export type PageHit = { page: number; snippet: string };

function snippetAround(text: string, terms: string[]): string {
  const lower = text.toLowerCase();
  const at = Math.max(0, terms.map((t) => lower.indexOf(t)).find((i) => i >= 0) ?? 0);
  const start = Math.max(0, at - 80);
  return text.slice(start, start + 240).replace(/\s+/g, ' ').trim();
}

/** Pages whose text holds every word of the query, per edition. The text is extracted from
 *  the official PDFs, so a hit says where to look, not that the extraction is faultless. */
export function searchSyllabusText(query: string): Map<string, { pages: number; hits: PageHit[] }> {
  const terms = syllabusTerms(query);
  const found = new Map<string, { pages: number; hits: PageHit[] }>();
  if (!terms.length) return found;
  for (const [slug, document] of Object.entries(content)) {
    let pages = 0;
    const hits: PageHit[] = [];
    for (const p of document) {
      const folded = syllabusSearchText(p.text);
      if (!terms.every((t) => folded.includes(t))) continue;
      pages++;
      if (hits.length < 3) hits.push({ page: p.page, snippet: snippetAround(p.text, terms) });
    }
    if (pages) found.set(slug, { pages, hits });
  }
  return found;
}
