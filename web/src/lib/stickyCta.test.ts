import { describe, expect, it } from 'vitest';
import { ownsMobileStickyCta } from './stickyCta';

describe('ownsMobileStickyCta', () => {
  it('marks a job detail page as owning its sticky apply action', () => {
    expect(ownsMobileStickyCta('/jobs/senior-go-engineer-acme')).toBe(true);
  });

  it('does not mark listings or unrelated pages', () => {
    expect(ownsMobileStickyCta('/jobs')).toBe(false);
    expect(ownsMobileStickyCta('/companies/acme')).toBe(false);
  });
});
