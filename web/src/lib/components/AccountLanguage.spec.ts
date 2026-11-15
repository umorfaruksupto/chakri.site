import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import AccountLanguage from './AccountLanguage.svelte';

vi.mock('$app/state', () => ({
  page: { data: { locale: 'bn' }, url: new URL('http://localhost/') },
}));

const { updateLanguage } = vi.hoisted(() => ({ updateLanguage: vi.fn() }));

vi.mock('#lib/auth.svelte.js', () => ({
  currentUser: () => ({ email: 'a@b.co', language: 'bn' }),
  updateLanguage,
}));

beforeEach(() => {
  updateLanguage.mockReset();
});

describe('AccountLanguage — Bengali locale', () => {
  it('renders its heading, description, and the selected language name in Bengali', () => {
    render(AccountLanguage);

    expect(screen.getByText('ভাষা')).toBeTruthy();
    expect(screen.getByText(/ইংরেজি ও বাংলায় পাওয়া যায়/)).toBeTruthy();
    expect(screen.getByDisplayValue('বাংলা')).toBeTruthy();
    expect(screen.getByRole('combobox', { name: 'ভাষা' })).toBeTruthy();
  });

  it('offers only English and Bengali, and the search placeholder', async () => {
    render(AccountLanguage);

    await fireEvent.focus(screen.getByRole('combobox'));

    expect(screen.getByText('ইংরেজি')).toBeTruthy();
    expect(screen.getAllByText('বাংলা').length).toBeGreaterThan(0);
    expect(screen.queryByText('Russian')).toBeNull();
    expect(screen.getByPlaceholderText('ভাষা খুঁজুন…')).toBeTruthy();
  });

  it('renders "no matches" in Bengali for a query nothing matches', async () => {
    render(AccountLanguage);

    const input = screen.getByRole('combobox');
    await fireEvent.focus(input);
    await fireEvent.input(input, { target: { value: 'zzz' } });

    expect(screen.getByText('কিছু পাওয়া যায়নি')).toBeTruthy();
  });

  it('renders the saving and saved states in Bengali when picking a different language', async () => {
    let resolveSave: () => void = () => {};
    updateLanguage.mockImplementation(() => new Promise<void>((resolve) => (resolveSave = resolve)));
    render(AccountLanguage);

    await fireEvent.focus(screen.getByRole('combobox'));
    await fireEvent.mouseDown(screen.getByText('ইংরেজি'));

    expect(screen.getByText('সংরক্ষণ হচ্ছে…')).toBeTruthy();

    resolveSave();
    await vi.waitFor(() => expect(screen.getByText('সংরক্ষিত হয়েছে')).toBeTruthy());
  });
});
