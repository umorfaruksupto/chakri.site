import { describe, expect, it } from 'vitest';
import { COLLECTIONS, FILTER_COLLECTIONS } from './collections';
import { COLLECTION_SECTIONS, HIDDEN_SECTIONS, sectionBySlug } from './collectionSections';

describe('COLLECTION_SECTIONS', () => {
  // A collection whose group or kind names no section is dropped from the hub
  // without a word, so every one of them must land somewhere.
  it('gives every collection a section', () => {
    const keys = new Set<string>(COLLECTION_SECTIONS.map((s) => s.key));
    // Sections switched off on purpose (HIDDEN_SECTIONS) are exempt.
    for (const fc of FILTER_COLLECTIONS) if (!HIDDEN_SECTIONS.has(fc.group)) expect(keys, fc.slug).toContain(fc.group);
    for (const c of COLLECTIONS) if (!HIDDEN_SECTIONS.has(c.kind)) expect(keys, c.slug).toContain(c.kind);
  });

  it('has unique keys and slugs', () => {
    expect(new Set(COLLECTION_SECTIONS.map((s) => s.key)).size).toBe(COLLECTION_SECTIONS.length);
    expect(new Set(COLLECTION_SECTIONS.map((s) => s.slug)).size).toBe(COLLECTION_SECTIONS.length);
  });

  it('resolves a section by its slug', () => {
    expect(sectionBySlug('visa-sponsors')).toBeUndefined(); // hidden
    expect(sectionBySlug('departments')?.key).toBe('department');
    expect(sectionBySlug('nope')).toBeUndefined();
  });
});
