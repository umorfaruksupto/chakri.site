import { describe, expect, it } from 'vitest';
import { searchSyllabusText } from './syllabi';
import { searchSyllabi, syllabusTerms } from '../syllabi';

describe('syllabus search', () => {
  it('reads Bangla exam words as the catalog spells them', () => {
    expect(syllabusTerms('বিসিএস প্রিলিমিনারি')).toEqual(['bcs', 'preliminary']);
    expect(searchSyllabi('বিসিএস').some((s) => s.family === 'BCS')).toBe(true);
  });

  it('finds pages that mention every word and says which page', () => {
    const found = searchSyllabusText('mathematics');
    expect(found.size).toBeGreaterThan(0);
    for (const { pages, hits } of found.values()) {
      expect(pages).toBeGreaterThan(0);
      expect(hits.length).toBeLessThanOrEqual(3);
      expect(hits[0]?.page ?? 0).toBeGreaterThan(0);
    }
  });

  it('matches nothing for an empty or absent phrase', () => {
    expect(searchSyllabusText('').size).toBe(0);
    expect(searchSyllabusText('zzqxj no such phrase').size).toBe(0);
  });
});
