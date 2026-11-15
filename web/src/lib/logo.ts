import companyDomains from '#lib/data/companyDomains.json';

// Company logos come from the employer's OWN domain through a free favicon service
// (no key, no account, no proxy of ours). The domain is looked up from the company name
// in `data/companyDomains.json`, built from the Bangladesh employer seed
// (cmd/seed-career-pages/bd-companies.txt). A name with no known domain returns null, so
// every consumer shows its monogram instead of a guessed — and possibly wrong — brand.
// Google's favicon service in its "real icon or 404" form: with fallback_opts=URL an
// unknown domain answers 404 instead of a generic globe, so the logo component falls back to
// the monogram rather than showing a fake brand mark.
const FAVICON_BASE = 'https://t1.gstatic.com/faviconV2';

// Employers whose seed name differs from how their postings spell them.
const EXTRA_DOMAINS: Record<string, string> = {
  walton: 'waltonbd.com',
  pran: 'pranfoods.net',
  squaregroup: 'squaregroup.com',
  square: 'squaregroup.com',
  aci: 'aci-bd.com',
};

const LEGAL_WORDS = /(the|limited|ltd|plc|pvt|private|company|co|inc|corporation|bangladesh|bd)/g;

/** The same fold the seed map was built with: lower-case, corporate words and
 *  punctuation removed. */
function nameKey(name: string): string {
  const folded = name.toLowerCase().replace(LEGAL_WORDS, '').replace(/[^a-z0-9]/g, '');
  // A name with no Latin letters or digits (a Bangla one) folds to nothing; key it by its own
  // text so the employer still finds its logo. cmd/enrich-bd-companies writes the same key.
  return folded || name.trim().toLowerCase();
}

const domains = companyDomains as Record<string, string>;

/** Shortest name key we will match by prefix. Shorter than this, "ab" would claim every
 *  employer starting with those letters. */
const MIN_PREFIX = 6;

/** The employer's domain, or null when none is known.
 *
 *  Exact fold first. Failing that, a posting that spells the employer more fully than the seed
 *  does ("Grameenphone Telecom Services" for "grameenphone") still matches by prefix — but
 *  only for names long enough that a prefix means something, and only when exactly one seed
 *  entry fits, so an ambiguous name stays a monogram rather than a guessed brand. */
export function companyDomain(name: string): string | null {
  const key = nameKey(name);
  if (!key) return null;
  const exact = domains[key] ?? EXTRA_DOMAINS[key];
  if (exact) return exact;
  // Prefix matching is for Latin names only: a short Bangla prefix is shared by many bodies.
  if (key.length < MIN_PREFIX || !/^[a-z0-9]+$/.test(key)) return null;
  let found: string | null = null;
  for (const [k, d] of Object.entries(domains)) {
    if (k.length >= MIN_PREFIX && (key.startsWith(k) || k.startsWith(key))) {
      if (found && found !== d) return null;
      found = d;
    }
  }
  return found;
}

/** The host of a company website, without scheme, "www." or path; null for anything that is
 *  not a plausible hostname. */
export function domainFromWebsite(website: string | null | undefined): string | null {
  if (!website) return null;
  try {
    const host = new URL(/^https?:\/\//i.test(website) ? website : `https://${website}`).hostname
      .toLowerCase()
      .replace(/^www\./, '');
    return /^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(host) ? host : null;
  } catch {
    return null;
  }
}

function faviconUrl(domain: string): string {
  return `${FAVICON_BASE}?client=SOCIAL&type=FAVICON&fallback_opts=TYPE,SIZE,URL&size=128&url=${encodeURIComponent(`https://${domain}`)}`;
}

/** The logo URL for a company, or null when there is no known domain. The company's own
 *  website, when the caller has one, outranks the name lookup — it is the employer stating its
 *  own domain. */
export function companyLogoUrl(name: string, website?: string | null): string | null {
  const domain = domainFromWebsite(website) ?? (name ? companyDomain(name) : null);
  return domain ? faviconUrl(domain) : null;
}

/** The logo URL for a SOURCE, from its own domain. Null without one, so the caller
 *  draws its monogram. */
export function sourceLogoUrl(_displayName: string, domain?: string): string | null {
  return domain ? faviconUrl(domain) : null;
}

/** A source's own domain, for the sources whose logo the proxy cannot find — or could find
 *  wrongly — from the name alone.
 *
 *  An OVERRIDE, not a registry: a source missing from here resolves by name exactly as it
 *  does today, so the map going stale costs a logo rather than breaking one. That is the
 *  deliberate difference from the posting-host sampling this replaced, which was wrong for
 *  every source it covered.
 *
 *  Measured against the live proxy 2026-09-17: of the 145 sources carrying 500+ jobs, these
 *  14 had no logo by name, and all 14 resolve with the domain. `successfactors` settles why
 *  a nicer name was never the whole fix — its label was already right and the proxy still
 *  had nothing. The domain also removes a doubt a 200 cannot: a name resolved WRONGLY
 *  answers 200 with somebody else's mark (see cmd/publish-logo-domains and the `g2i` case).
 *
 *  Add an entry when a source's card shows the wrong mark or none; verify it resolves before
 *  committing, the same way these were. */
export const SOURCE_LOGO_DOMAINS: Record<string, string> = {
  smartrecruiters: 'smartrecruiters.com',
  greenhouse: 'greenhouse.io',
  lever: 'lever.co',
  ashby: 'ashbyhq.com',
  workable: 'workable.com',
  successfactors: 'successfactors.com',
  zohorecruit: 'zoho.com',
  jazzhr: 'jazzhr.com',
  adpmyjobs: 'adp.com',
  applicantpro: 'applicantpro.com',
  '4dayweek': '4dayweek.io',
  isolvedhire: 'isolvedhcm.com',
  hrmdirect: 'hrmdirect.com',
  freshteam: 'freshworks.com',
  catsone: 'catsone.com',
  sber: 'sber.ru',
  alfabank: 'alfabank.ru',
  aijobs: 'aijobs.net',
  remotedotcom: 'remote.com',
  // By name the proxy answers 200 with another company's mark (checked 2026-10-30).
  arc: 'arc.dev',
};
