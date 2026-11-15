import { describe, expect, it } from 'vitest';
import { companyDomain, companyLogoUrl, domainFromWebsite } from './logo';

describe('domainFromWebsite', () => {
  it('reduces a website to its bare host', () => {
    expect(domainFromWebsite('https://www.example.com/careers')).toBe('example.com');
    expect(domainFromWebsite('example.org')).toBe('example.org');
  });
  it('rejects non-hosts', () => {
    expect(domainFromWebsite('')).toBeNull();
    expect(domainFromWebsite(null)).toBeNull();
    expect(domainFromWebsite('not a host')).toBeNull();
  });
});

describe('companyLogoUrl', () => {
  it('prefers the company website over the name lookup', () => {
    expect(companyLogoUrl('Whatever Ltd', 'https://acme.example')).toContain(encodeURIComponent('https://acme.example'));
  });
  it('is null for an unknown name with no website', () => {
    expect(companyLogoUrl('Zzzz Unknown Co')).toBeNull();
  });
  it('matches the seed name by exact fold', () => {
    expect(companyDomain('10 Minute School Ltd')).toBe('10minuteschool.com');
  });
});
