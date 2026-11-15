// Paid and per-use-costly features that are switched off. A request for one of these is sent
// to a page that still exists, so old links, bookmarks and search results do not 404.
//
// To bring a feature back: delete its prefix here and from DISABLED_NAV_HREFS in accountNav.ts.

// Hiring (posting vacancies, employer accounts) lives on our other platform.
const HIRING = "https://chakri.ai/hiriing";

const RETIRED: readonly { prefix: string; to: string }[] = [
  { prefix: "/for-companies", to: HIRING },
  { prefix: "/submit", to: HIRING },
  { prefix: "/my/employer", to: HIRING },
  // PRO: CV tailoring (costs an LLM run per job)
  { prefix: '/tailor', to: '/jobs' },
  { prefix: '/features/tailor', to: '/jobs' },
  { prefix: '/my/cvs', to: '/my' },
  // PRO: plans, pricing and billing
  { prefix: '/pricing', to: '/jobs' },
  { prefix: '/my/plan', to: '/my' },
  // PRO: AI agent
  { prefix: '/my/assistant', to: '/my' },
  { prefix: '/agents', to: '/jobs' },
  // Switched off to keep the product small
  { prefix: '/buddies', to: '/my' },
  { prefix: '/mentors', to: '/my' },
  { prefix: '/my/mentorship', to: '/my' },
  { prefix: '/my/buddies', to: '/my' },
  { prefix: '/referrals', to: '/my' },
  { prefix: '/my/referrals', to: '/my' },
  { prefix: '/my/talent-network', to: '/my' },
  { prefix: '/my/market-pulse', to: '/my' },
  { prefix: '/my/activity', to: '/my' },
  { prefix: '/my/integrations', to: '/my' },
  // Switched off: the site serves general (non-IT) Bangladesh jobs, not a tech audience
  { prefix: '/skills', to: '/jobs' },
  { prefix: '/roles', to: '/jobs' },
  { prefix: '/insights', to: '/jobs' },
  { prefix: '/dictionary', to: '/jobs' },
  { prefix: '/talent', to: '/jobs' },
  { prefix: '/cli', to: '/jobs' },
  { prefix: '/mcp', to: '/jobs' },
  { prefix: '/chatgpt', to: '/jobs' },
  { prefix: '/jobs-api', to: '/jobs' },
  { prefix: '/docs', to: '/jobs' },
  { prefix: '/api-reference', to: '/jobs' },
  { prefix: '/github-stars', to: '/jobs' },
  { prefix: '/contribute', to: '/jobs' },
  { prefix: '/contributors', to: '/jobs' },
  { prefix: '/features', to: '/jobs' },
  { prefix: '/blog', to: '/jobs' },
];

/** Where a retired path should go, or null when the path is live. A prefix matches only on a
 *  segment boundary, so `/tailoring-tips` is not caught by `/tailor`. */
export function retiredRedirect(pathname: string): string | null {
  for (const { prefix, to } of RETIRED) {
    if (pathname === prefix || pathname.startsWith(prefix + '/')) return to;
  }
  return null;
}
