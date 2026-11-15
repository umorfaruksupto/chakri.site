// What the header search box offers, and what an EMPTY box offers in particular.
//
// The dropdown used to hold one kind of thing (roles) and so needed no vocabulary for
// "what sort of suggestion is this". It now holds two, and will hold more once the
// suggestions index lands — so `Suggestion` is the shape the dropdown renders and
// applies, independent of where the rows came from.
//
// Pure by design: no Svelte, no DOM, no network. The caller passes the facet
// distribution it has already fetched.

import { CATEGORY_GROUPS } from './filterSections';
import type { FacetCounts } from './types';

/** One row of the dropdown. `kind` is the vocabulary the row comes from, which decides
 *  its glyph — and, for the locally-built starter rows, which facet a pick applies.
 *  Rows from the suggestions endpoint carry their own parts and are applied from
 *  those, so there `kind` is presentation only. */
export interface Suggestion {
  kind: 'title' | 'skill' | 'category' | 'company';
  slug: string;
  label: string;
  /** Open postings behind it. Absent when the distribution has not been measured yet
   *  — an absent measurement must not render as a zero. */
  count?: number;
}

/** How many rows an empty box offers. Ten is what a visitor will actually read. */
const maxStarters = 10;

/** The most rows any one group may contribute to the starter list, so a sector with
 *  many sub-categories (Engineering has 15) cannot crowd out the rest of the country's
 *  job market. */
const perGroup = 2;

/** The catch-all category. A real facet value and a useless suggestion: it names no
 *  craft, so it cannot answer the question an empty box is asking. */
const catchAll = 'other';

/** What to offer when the box is empty and the visitor does not know what they may
 *  type: the busiest categories of the whole catalogue, capped per group so the list
 *  spans every sector rather than one. */
export function starterSuggestions(
  counts: FacetCounts | null,
  limit: number = maxStarters,
): Suggestion[] {
  const dist = counts?.facets?.category;
  if (!dist) return [];

  // Each group's own options, busiest first. A category the distribution does not
  // carry is dropped rather than offered with a zero: it would lead to an empty page.
  //
  // Absence is read off the value, not with `Object.hasOwn`: the distribution is
  // decoded JSON, so a key that is present always holds a number and the two say the
  // same thing — but `Object.hasOwn` is a runtime method no build target polyfills,
  // and Safari only grew it in 15.4. It threw for the browsers below that, which
  // takes the header search's whole derived chain down rather than one dropdown.
  // Every measured category, busiest first across the WHOLE catalogue — this board
  // covers the full country and every sector (government, banking, education, NGO,
  // healthcare, tech…), so no group is privileged. A group still contributes at most
  // `perGroup` rows so one sector with many sub-categories cannot fill the list.
  const ranked = CATEGORY_GROUPS.flatMap((section) =>
    section.options
      .filter((o) => o.value !== catchAll && dist[o.value] !== undefined)
      .map((o) => ({ group: section.name, option: o })),
  ).sort((a, b) => (dist[b.option.value] ?? 0) - (dist[a.option.value] ?? 0));

  const taken = new Map<string, number>();
  const out: Suggestion[] = [];
  for (const { group, option } of ranked) {
    const used = taken.get(group) ?? 0;
    if (used >= perGroup) continue;
    taken.set(group, used + 1);
    out.push({
      kind: 'category',
      slug: option.value,
      label: option.label,
      count: dist[option.value],
    });
    if (out.length === limit) break;
  }
  return out;
}
