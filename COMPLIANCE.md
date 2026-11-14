# Source compliance

The source registry is large and each adapter has different terms, access methods and permitted uses. Do not treat registration in the code as a blanket legal approval to crawl or republish a source. Before scheduling an adapter, the operator must confirm its source-specific terms and applicable robots rules, configure credentials only through environment variables, and respect the adapter's request pacing and access boundaries.

## Bangladesh portals

| Source | State | Reason |
| --- | --- | --- |
| BDJobs | Disabled / no adapter | Re-checked 2026-11-08 from a browser: `https://bdjobs.com/robots.txt` is readable and says `Disallow: /` for every agent not named (Googlebot, Bingbot, Slurp, LinkedInBot, Facebot…). Automated access is not permitted; do not crawl. The earlier "did not answer" result was a network failure on the development machine. |
| Chakri.com | Disabled / no adapter | Checked 2026-11-08: `https://www.chakri.com/robots.txt` did not answer (connection failed, HTTP 000). Same outcome as BDJobs. |
| Skill.Jobs | Disabled / no adapter | Checked 2026-11-08: robots.txt answered 301 (redirect, not followed); terms not reviewed. |
| JobsBD.net | Disabled / no adapter | Checked 2026-11-08: robots.txt is `User-agent: *` / `Disallow:` (nothing disallowed). That covers crawling only; its terms on redistribution were not reviewed, so it stays off. |
| bdgovtjob.net | Adapter built (`bdgovtjob`), do NOT enable as written. Link discovery only (`cmd/discover-bd-boards`) | Terms read 2026-11-08 (updated by the site 2026-03-02). Section 3 prohibits copying, republishing or commercial use of the site's content without permission, and states that official circular information belongs to the issuing authorities. The `bdgovtjob` adapter stores the post's text as `Description`, which is republishing: it needs the site's permission, or a change to carry facts only, before its board is added. Discovery reads a post only for the official link and the employer's name, and stores none of the site's text. robots.txt disallows only `/wp-admin/`. |
| Alljobs by Teletalk (`alljobs.teletalk.com.bd`) | Disabled / no adapter | Terms read 2026-11-08. Clause 6.2: users "may not use, reproduce, or distribute any content from the Website without prior written consent". Its JSON list is public and is the best single government feed there is (230 posts, 2026-11-08), so written consent from contact@alljobs.teletalk.com.bd is worth asking for. Until then it is not read. The agencies' own portals below are a different source. |
| Bangladesh Bank e-recruitment (`erecruitment.bb.org.bd`) | Disabled / no adapter | Checked 2026-11-08: robots.txt is `Disallow: /`. |
| UNjobs (`unjobs.org`) | Disabled / no adapter | Checked 2026-11-08: robots.txt is `Disallow: /` for unnamed agents, and the site sits behind a challenge. |
| ReliefWeb | Disabled / no adapter | Checked 2026-11-08: its API requires an approved `appname`, and answers 403 without one; the website and RSS answer a bot challenge. The route is to request an appname from ReliefWeb, then write the adapter. |
| Other Bangladesh job portals | Disabled / no adapter | Each portal requires an individual terms and robots review before implementation or scheduling. |

## Bangladesh first-party sources

The discovery worker also reads UGC's public and private university registers at
`ugc.gov.bd/universities/`. Checked 2026-11-14: the registers publish institution
names and official website addresses; `/robots.txt` returns 404 and the register
page exposes no terms link. Discovery retains only those names, URLs, and the
register URL as evidence, not university profiles or contact details. Each
employer site still passes its own crawler's access checks. The international
register is excluded because it includes institutions outside Bangladesh.

These publish their own vacancies, which is what makes them first-party. The crawler obeys each host's robots.txt, never leaves the site it was given, and sends no credential.

| Source | State | Reason |
| --- | --- | --- |
| Government application portals (`<agency>.teletalk.com.bd`) | Adapter `teletalk_portal` | Public government recruitment pages, with no terms page of their own, and robots.txt 404s on the portals sampled 2026-11-08. The adapter stores the post's name and the circular's number, date and deadline, which are facts of the government's notice, plus a link to it. It refuses the `alljobs` host. These servers need `GODEBUG=tlssha1=1` (see `docs/bangladesh-sources.md`). |
| Public bodies' own sites on the national portal (`<body>.gov.bd`) | Adapter `bd_gov_portal` | The government's own notices, on its own sites. robots.txt is not served (the portal answers that path with its HTML page), so nothing is closed to crawlers; the adapter still asks and obeys. It reads two list pages and, for a new circular only, the circular's PDF from the portal's own file store, at most eight a site a run, every site paced through one shared limiter because they share servers. It stores the circular's title, date and PDF link, and the PDF's text only when that extracts as readable English or Bangla. Checked 2026-11-13. |
| BRAC (`er-api.brac.net`) | Adapter `brac` | The public API behind BRAC's own careers site, unauthenticated, for its external vacancies. robots.txt 404s. Terms were not found on the site; the visitor is sent to careers.brac.net to apply. |
| Employers' own sites | Adapter `company_career_page_crawler` | See DECISIONS.md. An employer's list may link to bdjobs.com to apply. That link is stored for the visitor, and bdjobs.com is never fetched. |

Bangladesh-located jobs from public ATS endpoints or company feeds may be indexed through existing adapters when the source permits it. Do not use logins, CAPTCHAs, paywalled content or bot-protection workarounds.

## Upstream code

This project is based on `https://github.com/strelov1/freehire`, distributed under the MIT License. The upstream copyright and license notice in `LICENSE` must be retained. Reusing source code does not transfer ownership of upstream domains, service accounts, marketplace listings, or deployment credentials.
