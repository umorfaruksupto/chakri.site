import { describe, expect, it } from 'vitest';
import { sectionsOf } from './descriptionStructured.js';

describe('sectionsOf', () => {
  it('returns nothing when the job has no structured description', () => {
    expect(sectionsOf(undefined)).toEqual([]);
    expect(sectionsOf(null)).toEqual([]);
    expect(sectionsOf({})).toEqual([]);
    expect(sectionsOf({ sections: 'nope' })).toEqual([]);
  });

  it('keeps well-formed sections in order', () => {
    const got = sectionsOf({
      sections: [
        { kind: 'summary', heading: 'About', paragraphs: ['Hello'], bullets: [] },
        { kind: 'requirements', heading: 'Requirements', paragraphs: [], bullets: ['Go', 'SQL'] }
      ]
    });
    expect(got.map((s) => s.heading)).toEqual(['About', 'Requirements']);
    expect(got[1].bullets).toEqual(['Go', 'SQL']);
  });

  it('drops sections with no heading or no content, and blank items', () => {
    const got = sectionsOf({
      sections: [
        { kind: 'summary', heading: '', paragraphs: ['x'], bullets: [] },
        { kind: 'benefits', heading: 'Benefits', paragraphs: [], bullets: [] },
        { kind: 'other', heading: 'More', paragraphs: ['  ', 'text'], bullets: null }
      ]
    });
    expect(got).toEqual([{ kind: 'other', heading: 'More', paragraphs: ['text'], bullets: [] }]);
  });
});
