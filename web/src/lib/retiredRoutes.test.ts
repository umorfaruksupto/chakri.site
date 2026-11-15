import { describe, expect, it } from 'vitest';
import { retiredRedirect } from './retiredRoutes';

describe('retiredRedirect', () => {
  it('redirects switched-off features, including nested paths', () => {
    expect(retiredRedirect('/pricing')).toBe('/jobs');
    expect(retiredRedirect('/tailor/some-job')).toBe('/jobs');
    expect(retiredRedirect('/my/cvs/12')).toBe('/my');
    expect(retiredRedirect('/my/plan')).toBe('/my');
  });

  it('sends hiring pages to chakri.ai/hiriing', () => {
    expect(retiredRedirect('/for-companies')).toBe('/hire');
    expect(retiredRedirect('/submit')).toBe('/hire');
    expect(retiredRedirect('/my/employer/vacancies')).toBe('/hire');
  });

  it('leaves live pages and look-alike prefixes alone', () => {
    expect(retiredRedirect('/jobs')).toBeNull();
    expect(retiredRedirect('/my')).toBeNull();
    expect(retiredRedirect('/my/tracking')).toBeNull();
    expect(retiredRedirect('/tailoring-tips')).toBeNull();
  });
});
