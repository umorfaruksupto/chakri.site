// Where hiring requests go. Chakri.site has two ways in: the sister platform chakri.ai, and
// a request form here. The form is a Formspree endpoint; its id is public by design (a form
// id can only RECEIVE submissions), so it lives in the frontend.
export const HIRE_FORM_URL = 'https://formspree.io/f/xeagazpo';
export const HIRE_AI_URL = 'https://chakri.ai/hiriing';

export type HireRequest = {
  company: string;
  name: string;
  email: string;
  phone: string;
  role: string;
  location: string;
  vacancies: string;
  details: string;
  /** Honeypot: a person leaves it empty. */
  _gotcha: string;
};

/** Send a hiring request. Resolves true when Formspree accepted it. */
export async function sendHireRequest(
  request: HireRequest,
  fetcher: typeof fetch = fetch,
): Promise<boolean> {
  try {
    const res = await fetcher(HIRE_FORM_URL, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...request, _subject: `Hiring request: ${request.role} at ${request.company}` }),
    });
    return res.ok;
  } catch {
    return false;
  }
}
