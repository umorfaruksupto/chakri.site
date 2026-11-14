import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import CircularSummary from './CircularSummary.svelte';

const english = { role: 'Lecturer', requirements: ['Masters in Physics'], deadline: '30 November 2026', salary: '', how_to_apply: 'Apply through the university.' };
const bangla = { role: 'প্রভাষক', requirements: ['পদার্থবিজ্ঞানে স্নাতকোত্তর'], deadline: '৩০ নভেম্বর ২০২৬', salary: '', how_to_apply: 'বিশ্ববিদ্যালয়ে আবেদন করুন।' };

it('switches all summary fields to Bangla and keeps the original-circular reminder', async () => {
  render(CircularSummary, { english, bangla });
  expect(screen.getByText(english.deadline)).toBeTruthy();
  await fireEvent.click(screen.getByRole('button', { name: 'বাংলা' }));
  expect(screen.getByText(bangla.role)).toBeTruthy();
  expect(screen.getByText(bangla.deadline)).toBeTruthy();
  expect(screen.queryByText(english.deadline)).toBeNull();
  expect(screen.getByText(/Check the original circular/)).toBeTruthy();
});

it('shows a Bangla-only summary instead of an empty panel', () => {
  render(CircularSummary, { bangla });
  expect(screen.getByText(bangla.role)).toBeTruthy();
});
