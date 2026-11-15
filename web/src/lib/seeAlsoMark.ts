import { FAMILY_MARKS, type FamilyIconName } from './familymarks';
import { TECH_MARKS } from './techmarks';
import type { SeeAlsoMark } from './collections';

function familyMark(icon: FamilyIconName): SeeAlsoMark {
  return { kind: 'family', icon, color: FAMILY_MARKS[icon].color };
}

// Resolves the one visual mark a "See also" card renders, given the card's
// underlying collection params (undefined for a backer-only collection, which
// carries no facet params) and any brand image a backer lookup already found.
// Precedence: backer image > curated tech logo > country flag > family icon —
// see design.md's "Resolution order in buildSeeAlso()".
export function resolveSeeAlsoMark(
  params: Record<string, string | string[]> | null,
  backerImageSrc: string | null
): SeeAlsoMark {
  if (backerImageSrc) return { kind: 'image', src: backerImageSrc };
  if (!params) return familyMark('tech');

  // A list-valued pin is a set of values for one facet; the mark names the first.
  const skill = [params.skills].flat()[0];
  const country = [params.countries].flat()[0];
  if (skill) {
    const tech = TECH_MARKS[skill];
    if (tech) return { kind: 'logo', title: tech.title, path: tech.path, hex: tech.hex };
    return familyMark('tech');
  }
  if (country) return { kind: 'flag', countryCode: country };
  if (params.ai_archetype || params.employment_type || params.relocation) return familyMark('role');
  if (params.domains || params.company_type) return familyMark('company');
  if (params.seniority) return familyMark('seniority');
  if (params.category) return familyMark('role');
  if (params.work_mode) return familyMark('remote');
  // An editorial or credential company-membership collection (e.g. "Unicorns",
  // "H-1B sponsor history") — the backer ones already returned above via
  // backerImageSrc, so reaching here means there's no real mark for it.
  if (params.collections) return familyMark('company');

  return familyMark('tech');
}
