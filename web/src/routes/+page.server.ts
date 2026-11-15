import { redirect } from '@sveltejs/kit';
import { serverApi } from '#lib/server/api.js';
import { isLegacyFeedUrl } from '#lib/legacyFeedUrl.js';
import type { PageServerLoad } from './$types';

// The homepage is the landing page: one search box, and under it the shortcuts into
// the catalogue that are worth naming out loud. The feed moved to /jobs.
//
// The page renders without counts if the aggregate endpoint is cold or down; the
// search box remains available. This stays a cheap SSR on the site's busiest URL.
/** How many jobs the homepage lists before "browse more". */
const HOME_JOB_COUNT = 48;

export const load: PageServerLoad = async ({ url, fetch }) => {
  // 301, query string carried through verbatim, so /?q=go&work_mode=remote still lands
  // on the same filtered feed.
  if (isLegacyFeedUrl(url.searchParams)) redirect(301, `/jobs${url.search}`);

  const api = serverApi(fetch);
  // The Bangladesh-scoped category distribution drives the starter searches; the
  // country facet supplies the location shortcut.
  const counts = await api
    .facetCounts(new URLSearchParams('countries=bd'), { facets: ['category', 'countries'] })
    .catch(() => null);

  // The first screen of the feed, rendered on the server so it is there before any
  // script runs: most visitors want to see jobs, not to type into a box. A failed call
  // leaves the page without the list rather than failing it.
  const jobs = await api
    .searchJobs(new URLSearchParams(), HOME_JOB_COUNT, 0)
    .then((slice) => slice.items)
    .catch(() => []);

  return { counts, jobs };
};
