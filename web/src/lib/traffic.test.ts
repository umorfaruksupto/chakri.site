import { afterEach, describe, expect, it, vi } from 'vitest';
import { trackApplyClick, trackVisit } from './traffic.js';

function stubBrowser(nav: Record<string, unknown>) {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal('fetch', fetchMock);
  vi.stubGlobal('navigator', nav);
  return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

describe('first-party beacons', () => {
  it('posts a visit with no identifier of any kind', () => {
    const fetchMock = stubBrowser({ doNotTrack: null });
    trackVisit();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/track');
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body as string)).toEqual({ kind: 'visit' });
    expect(init.keepalive).toBe(true);
  });

  it('posts an apply click with the slug', () => {
    const fetchMock = stubBrowser({ doNotTrack: null });
    trackApplyClick('swe-123');
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(JSON.parse(init.body as string)).toEqual({ kind: 'apply_click', slug: 'swe-123' });
  });

  it('sends nothing when Do Not Track is on', () => {
    const fetchMock = stubBrowser({ doNotTrack: '1' });
    trackVisit();
    trackApplyClick('swe-123');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('sends nothing when Global Privacy Control is on', () => {
    const fetchMock = stubBrowser({ doNotTrack: null, globalPrivacyControl: true });
    trackVisit();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('never throws when the network fails', () => {
    vi.stubGlobal('navigator', { doNotTrack: null });
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')));
    expect(() => trackVisit()).not.toThrow();
  });
});
