import { defineMessages } from '#lib/i18n/t.js';
import type { Locale } from '#lib/locale.js';

export const messages = defineMessages(
  {
    heading: 'Language',
    description:
      'The language of these account pages and of the assistant’s replies. CVs and cover letters follow each vacancy’s own language. The account interface is available in English and Bengali.',
    saving: 'Saving…',
    saved: 'Saved',
    saveFailed: 'Could not save.',
    searchPlaceholder: 'Search a language…',
    noMatches: 'No matches',
    // Spoken after the saved language's name; the check mark beside it is visual only.
    currentChoice: '(current)',
    // Display names for the picker's entries — a language CODE (`ru`, `es`, …)
    // stays a wire token, but the name a reader sees in the combobox is prose.
    // Typed as `Record<Locale, string>` so adding a locale to `SUPPORTED_LOCALES`
    // without a matching entry here is a compile error, not a silent `tokenLabel`
    // fallback to the raw code in the picker.
    languageNames: {
      en: 'English',
      ru: 'Russian',
      es: 'Spanish',
      pt: 'Portuguese',
      de: 'German',
      fr: 'French',
      bn: 'Bengali',
    } satisfies Record<Locale, string>,
  },
  {
    bn: {
      heading: 'ভাষা',
      description:
        'অ্যাকাউন্ট পেজ এবং সহকারীর উত্তরের ভাষা। সিভি ও কভার লেটার প্রতিটি চাকরির নিজস্ব ভাষায় লেখা হয়। অ্যাকাউন্টের ইন্টারফেস ইংরেজি ও বাংলায় পাওয়া যায়।',
      saving: 'সংরক্ষণ হচ্ছে…',
      saved: 'সংরক্ষিত হয়েছে',
      saveFailed: 'সংরক্ষণ করা যায়নি।',
      searchPlaceholder: 'ভাষা খুঁজুন…',
      noMatches: 'কিছু পাওয়া যায়নি',
      currentChoice: '(বর্তমান)',
      languageNames: {
        en: 'ইংরেজি',
        bn: 'বাংলা',
      },
    },
    ru: {
      heading: 'Язык',
      description:
        'Язык страниц аккаунта и ответов ассистента. Резюме и сопроводительные письма пишутся на языке вакансии. Интерфейс аккаунта доступен на английском и русском.',
      saving: 'Сохраняем…',
      saved: 'Сохранено',
      saveFailed: 'Не удалось сохранить.',
      searchPlaceholder: 'Поиск языка…',
      noMatches: 'Совпадений нет',
      currentChoice: '(текущий)',
      languageNames: {
        en: 'Английский',
        ru: 'Русский',
        es: 'Испанский',
        pt: 'Португальский',
        de: 'Немецкий',
        fr: 'Французский',
      },
    },
  },
);
