import pages from './syllabusPages.json';
import { syllabusSearchText } from '../syllabi';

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
