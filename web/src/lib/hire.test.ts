import { describe, expect, it, vi } from 'vitest';
import { HIRE_FORM_URL, sendHireRequest, type HireRequest } from './hire';

const request: HireRequest = {
  company: 'Acme BD', name: 'Rahim', email: 'r@acme.test', phone: '', role: 'Accountant',
  location: 'Dhaka', vacancies: '2', details: 'Full time', _gotcha: '',
};

describe('sendHireRequest', () => {
  it('posts JSON to the Formspree form and reports acceptance', async () => {
    const fetcher = vi.fn().mockResolvedValue({ ok: true });
    expect(await sendHireRequest(request, fetcher as unknown as typeof fetch)).toBe(true);
    const [url, init] = fetcher.mock.calls[0];
    expect(url).toBe(HIRE_FORM_URL);
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body)).toMatchObject({ company: 'Acme BD', _subject: 'Hiring request: Accountant at Acme BD' });
  });

  it('reports a refusal and a network failure as not sent', async () => {
    expect(await sendHireRequest(request, vi.fn().mockResolvedValue({ ok: false }) as unknown as typeof fetch)).toBe(false);
    expect(await sendHireRequest(request, vi.fn().mockRejectedValue(new Error('offline')) as unknown as typeof fetch)).toBe(false);
  });
});
