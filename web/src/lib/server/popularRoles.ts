import type { serverApi } from './api';
import { categorySlug, landingCategories } from '../roleLandings';

// The footer's "Popular" strip: the professions with the most open postings right now,
// read from the live catalogue rather than from a hand-kept list. One unfiltered
// category distribution answers it, the same read the /roles hub makes.
export interface PopularRole {
  slug: string;
  label: string;
}

const LIMIT = 10;
const TTL_MS = 60 * 60 * 1000;

// The footer renders on every page, so the answer is held in memory for an hour per
// server instance: a request never waits on it twice, and a failed read leaves the
// strip empty rather than breaking the page.
let cached: { at: number; roles: PopularRole[] } | null = null;

export async function loadPopularRoles(api: ReturnType<typeof serverApi>): Promise<PopularRole[]> {
  if (cached && Date.now() - cached.at < TTL_MS) return cached.roles;
  try {
    const counts = await api.facetCounts(new URLSearchParams(), { facets: ['category'] });
    const byCategory = counts.facets.category ?? {};
    const roles = landingCategories()
      .map((c) => ({ slug: categorySlug(c.category), label: c.label, open: byCategory[c.category] ?? 0 }))
      .filter((c) => c.open > 0)
      .sort((a, b) => b.open - a.open)
      .slice(0, LIMIT)
      .map(({ slug, label }) => ({ slug, label }));
    cached = { at: Date.now(), roles };
    return roles;
  } catch {
    return cached?.roles ?? [];
  }
}
