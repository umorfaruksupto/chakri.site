/** First-party visit and Apply-click beacons (internal/engage/traffic).
 *
 *  Cookieless: the server derives a daily-rotating identifier from the request itself, so
 *  nothing is stored in the browser and no consent banner decides it. A visitor who sends
 *  Do Not Track or Global Privacy Control is respected anyway and sends nothing. The server
 *  answers 204 whether or not it counted, and a failure here is never shown. */
type Kind = 'visit' | 'apply_click';

function optedOut(): boolean {
  if (typeof navigator === 'undefined') return true;
  const nav = navigator as Navigator & { globalPrivacyControl?: boolean };
  return navigator.doNotTrack === '1' || nav.globalPrivacyControl === true;
}

function send(kind: Kind, slug?: string): void {
  if (optedOut()) return;
  try {
    void fetch('/api/v1/track', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(slug ? { kind, slug } : { kind }),
      // Survives the navigation an Apply click starts.
      keepalive: true,
      credentials: 'same-origin',
    }).catch(() => {});
  } catch {
    // Counting is best effort.
  }
}

export const trackVisit = (): void => send('visit');
export const trackApplyClick = (slug: string): void => send('apply_click', slug);
