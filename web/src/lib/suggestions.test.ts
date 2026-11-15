import { describe, it, expect } from 'vitest';
import { starterSuggestions } from './suggestions';
import type { FacetCounts } from './types';

// What an empty search box offers. This board covers the whole country and every
// sector, so the list is the busiest categories of the catalogue — not a tech-first
// curated order — capped per group so one sector cannot fill it.

const counts = (category: Record<string, number>): FacetCounts =>
  ({ total: 0, facets: { category } }) as unknown as FacetCounts;

describe('starterSuggestions', () => {
  it('leads with the busiest category, whatever its sector', () => {
    const got = starterSuggestions(
      counts({ healthcare: 266883, sales: 179993, backend: 8000, software_engineering: 89465 }),
    );
    expect(got[0]?.slug).toBe('healthcare');
  });

  it('reaches non-tech sectors', () => {
    const got = starterSuggestions(
      counts({ education: 900, finance: 800, healthcare: 700, banking: 1, backend: 10, qa: 5 }),
    );
    const slugs = got.map((s) => s.slug);
    expect(slugs).toContain('education');
    expect(slugs).toContain('finance');
    expect(slugs).toContain('healthcare');
  });

  it('lets one group contribute at most two rows', () => {
    const got = starterSuggestions(
      counts({
        backend: 9000, frontend: 8000, fullstack: 7000, devops: 6000,
        education: 100, finance: 90,
      }),
    );
    expect(got.map((s) => s.slug)).toEqual(['backend', 'frontend', 'education', 'finance']);
  });

  it('offers a category no measurement covers not at all', () => {
    const got = starterSuggestions(counts({ backend: 8000 }));
    expect(got.map((s) => s.slug)).toEqual(['backend']);
  });

  it('carries the open-posting count so a row says how big it is', () => {
    const got = starterSuggestions(counts({ backend: 8000 }));
    expect(got[0]?.count).toBe(8000);
  });

  it('names each row the way the filter modal names it', () => {
    const got = starterSuggestions(counts({ education: 1000 }));
    expect(got[0]?.label).toBe('Education');
  });

  it('applies the category facet, not the role facet', () => {
    const got = starterSuggestions(counts({ backend: 8000 }));
    expect(got[0]?.kind).toBe('category');
  });

  it('never offers the catch-all category', () => {
    const got = starterSuggestions(counts({ other: 500000, backend: 8000 }));
    expect(got.map((s) => s.slug)).not.toContain('other');
  });

  it('stops at the limit', () => {
    const got = starterSuggestions(
      counts({
        education: 9, finance: 8, healthcare: 7, sales: 6, marketing: 5, hr: 4,
        design: 3, product: 2, qa: 1, backend: 1, logistics: 1, retail: 1,
      }),
    );
    expect(got).toHaveLength(10);
  });

  it('offers nothing at all when nothing has been measured yet', () => {
    expect(starterSuggestions(null)).toEqual([]);
  });
});
