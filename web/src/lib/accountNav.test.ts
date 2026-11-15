import { describe, expect, it } from 'vitest';
import {
  accountNav,
  activeSection,
  isSectionActive,
  visibleAccountNav,
  visibleWorkspaces,
  workspaceFor,
  workspaceNav,
} from './accountNav';

// The account area is trimmed to the basics (see DISABLED_NAV_HREFS). The full catalogue of
// sections stays in `accountNav`; these tests cover what a member actually sees now.
const VISIBLE = ['/my', '/my/profile', '/my/tracking', '/my/notifications', '/my/account'];

describe('accountNav config', () => {
  it('keeps every section under /my/ or at a named space, each with a label', () => {
    for (const i of accountNav) {
      expect(i.href === '/my' || i.href.startsWith('/my/') || i.href === '/buddies').toBe(true);
      expect(i.label.length).toBeGreaterThan(0);
    }
  });
});

describe('visibleAccountNav', () => {
  it('shows only the basics, in order, to everyone', () => {
    for (const [mod, beta] of [
      [false, false],
      [true, true],
    ] as const) {
      expect(visibleAccountNav(mod, beta).map((i) => i.href)).toEqual(VISIBLE);
    }
  });

  it('hides the paid and switched-off sections', () => {
    const hrefs = visibleAccountNav(true, true).map((i) => i.href);
    for (const gone of ['/my/cvs', '/my/assistant', '/my/plan', '/my/inbox', '/my/mentorship']) {
      expect(hrefs).not.toContain(gone);
    }
  });
});

describe('workspaces', () => {
  it('offers only the job-seeker workspace', () => {
    expect(visibleWorkspaces(true).map((w) => w.id)).toEqual(['seeker']);
  });

  it('groups the seeker sections without empty groups', () => {
    const groups = workspaceNav('seeker', false, false);
    expect(groups.every((g) => g.items.length > 0)).toBe(true);
    expect(groups.flatMap((g) => g.items.map((i) => i.href))).toEqual(VISIBLE);
  });

  it('falls back to the seeker workspace for unknown paths', () => {
    expect(workspaceFor('/my/anything-else')).toBe('seeker');
  });
});

describe('active section', () => {
  it('matches a section and its descendants only on a segment boundary', () => {
    expect(isSectionActive('/my/tracking/list', '/my/tracking')).toBe(true);
    expect(isSectionActive('/my/tracking-extra', '/my/tracking')).toBe(false);
  });

  it('picks the most specific section', () => {
    const items = visibleAccountNav(false, false);
    expect(activeSection('/my/tracking/list', items)?.href).toBe('/my/tracking');
    expect(activeSection('/my', items)?.href).toBe('/my');
  });
});
