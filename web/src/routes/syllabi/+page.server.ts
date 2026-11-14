import { SYLLABI, SYLLABUS_REFERENCES, searchSyllabi } from '#lib/syllabi.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = ({ url }) => {
  const query = (url.searchParams.get('q') ?? '').slice(0, 200);
  const family = url.searchParams.get('family') ?? '';
  const entries = searchSyllabi(query, family);
  return { entries, query, family, families: [...new Set(SYLLABI.map((s) => s.family))],
    total: SYLLABI.length, pages: SYLLABI.reduce((sum, s) => sum + s.pageCount, 0),
    references: SYLLABUS_REFERENCES };
};
