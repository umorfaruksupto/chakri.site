import { serverApi } from '#lib/server/api.js';
import { loadCollectionSections } from '#lib/server/collectionSections.js';
import { COLLECTION_SECTIONS } from '#lib/collectionSections.js';
import type { PageServerLoad } from './$types';

// The division counts that shade the map: the same open-job totals the collections page shows.
export const load: PageServerLoad = async ({ fetch, setHeaders }) => {
  setHeaders({ 'cache-control': 'public, max-age=300' });
  const sections = await loadCollectionSections(
    serverApi(fetch),
    COLLECTION_SECTIONS.filter((section) => section.key === 'division'),
  );
  const rows = sections.find((section) => section.key === 'division')?.rows ?? [];
  return { divisions: rows.map((row) => ({ slug: row.slug, title: row.title, count: row.count })) };
};
