import { error } from '@sveltejs/kit';
import { SYLLABI } from '#lib/syllabi.js';
import { readSyllabus } from '#lib/server/syllabi.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = ({ params, url }) => {
  const syllabus = SYLLABI.find((s) => s.slug === params.slug);
  if (!syllabus) error(404, 'Syllabus not found');
  const rawPage = url.searchParams.get('page');
  if (rawPage !== null && !/^[1-9]\d*$/.test(rawPage)) error(400, 'Invalid page number');
  const query = (url.searchParams.get('q') ?? '').slice(0, 200);
  const content = readSyllabus(syllabus.slug, rawPage === null ? undefined : Number(rawPage), query);
  if (!content) error(404, 'Syllabus page not found');
  return { syllabus, content, query };
};
