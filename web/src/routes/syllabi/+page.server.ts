import { SYLLABI, SYLLABUS_REFERENCES, searchSyllabi } from '#lib/syllabi.js';
import { searchSyllabusText } from '#lib/server/syllabi.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = ({ url }) => {
  const query = (url.searchParams.get('q') ?? '').slice(0, 200);
  const family = url.searchParams.get('family') ?? '';
  // An edition is a result when its description names the query OR any page of it does, so
  // a subject such as "mathematics" finds the editions that actually examine it.
  const described = new Set(searchSyllabi(query, family).map((s) => s.slug));
  const inText = searchSyllabusText(query);
  const entries = SYLLABI.filter((s) => (!family || s.family === family) &&
    (!query.trim() || described.has(s.slug) || inText.has(s.slug)))
    .map((s) => ({ ...s, textMatch: inText.get(s.slug) ?? null }))
    .sort((a, b) => Number(described.has(b.slug)) - Number(described.has(a.slug)) ||
      (b.textMatch?.pages ?? 0) - (a.textMatch?.pages ?? 0));
  return { entries, query, family, families: [...new Set(SYLLABI.map((s) => s.family))],
    total: SYLLABI.length, pages: SYLLABI.reduce((sum, s) => sum + s.pageCount, 0),
    references: SYLLABUS_REFERENCES };
};
