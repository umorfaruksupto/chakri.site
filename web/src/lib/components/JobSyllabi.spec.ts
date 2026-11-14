import { render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import type { Job } from '#lib/types.js';
import JobSyllabi from './JobSyllabi.svelte';

vi.mock('$app/paths', () => ({ resolve: (path: string, params?: { slug: string }) => path.replace('[slug]', params?.slug ?? '') }));

const posting = { title: '50th BCS preliminary examination', company: 'BPSC', source: 'bpsc', url: 'https://bpsc.gov.bd', countries: ['bd'] } as Job;

it('shows the exam match and a working link to the specific syllabus', () => {
  render(JobSyllabi, { job: posting });
  expect(screen.getByRole('link', { name: '50th BCS preliminary syllabus' }).getAttribute('href')).toBe('/syllabi/bcs-50-preliminary');
  expect(screen.getByText(/Exam-specific/)).toBeTruthy();
});

it('shows the coverage gap rather than inventing a syllabus', () => {
  render(JobSyllabi, { job: { ...posting, title: 'Software engineer', company: 'Private Company', source: 'company_career_page_crawler', url: 'https://example.com' } });
  expect(screen.getByText(/haven’t matched an official syllabus/)).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Browse all syllabi' }).getAttribute('href')).toBe('/syllabi');
  expect(screen.queryByText(/50th BCS preliminary syllabus/)).toBeNull();
});
