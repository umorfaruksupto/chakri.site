import { describe, expect, it } from 'vitest';
import { matchJobSyllabi, searchSyllabi, SYLLABI, syllabusSearchText } from './syllabi';
import { readSyllabus } from './server/syllabi';

const job = (title: string, company = 'Bangladesh Public Service Commission', url = 'https://bpsc.gov.bd/notice') =>
  ({ title, company, url, source: 'bd_gov_portal', countries: ['bd'], posted_at: '2026-11-14T00:00:00Z' });
const slugs = (value: ReturnType<typeof job>) => matchJobSyllabi(value).map((m) => m.syllabus.slug);

describe('syllabus matching', () => {
  it.each(['50th BCS preliminary examination', '৫০তম বি.সি.এস. প্রিলিমিনারি পরীক্ষা'])('matches the exact 50th edition: %s', (title) => {
    expect(slugs(job(title))).toEqual(['bcs-50-preliminary']);
    expect(matchJobSyllabi(job(title))[0]?.relation).toBe('Exam-specific');
  });
  it('does not offer the 50th preliminary syllabus for a written examination', () => {
    expect(slugs(job('50th BCS written examination'))).toEqual(['bcs-written']);
  });
  it('keeps special BCS examinations separate', () => {
    expect(slugs(job('৫১তম বিসিএস (বিশেষ) পরীক্ষা'))).toEqual(['bcs-51-special']);
    expect(slugs(job('49th special BCS examination'))).toEqual([]);
    expect(slugs(job('51st BCS special written examination'))).toEqual(['bcs-51-special']);
  });
  it('does not give an unknown preliminary exam an old or wrong edition', () => {
    expect(slugs(job('52nd BCS preliminary examination'))).toEqual([]);
  });
  it('includes the engineering supplement only for its subjects', () => {
    expect(slugs(job('BCS Food Engineering written examination'))).toEqual(['bcs-written', 'bcs-technical-supplement']);
    expect(slugs(job('BCS civil engineering written examination'))).toEqual(['bcs-written']);
  });
  it('requires BPSC context for the non-cadre policy and respects grades', () => {
    expect(slugs(job('Non-cadre grade 9 engineer'))).toEqual(['non-cadre-policy-2023']);
    expect(slugs(job('Non-cadre grade 16 clerk'))).toEqual([]);
    expect(slugs(job('Non-cadre grade 9 engineer', 'Private Limited', 'https://example.com'))).toEqual([]);
  });
  it.each([
    ['NTRCA college lecturer', 'ntrca-college-written'],
    ['NTRCA school teacher', 'ntrca-school-written'],
    ['NTRCA School-2 teacher registration', 'ntrca-school-2-written'],
    ['এনটিআরসিএ স্কুল পর্যায়-২ শিক্ষক নিবন্ধন', 'ntrca-school-2-written'],
  ])('selects the teacher-registration level: %s', (title, expected) => {
    expect(slugs(job(title, 'NTRCA', 'https://ntrca.gov.bd/notice'))).toEqual([expected]);
  });
  it('labels unspecified NTRCA levels as references, not exact matches', () => {
    const result = matchJobSyllabi(job('NTRCA teacher registration', 'NTRCA'));
    expect(result).toHaveLength(3);
    expect(result.every((m) => m.relation === 'Related reference')).toBe(true);
  });
  it('does not apply historical NTRCA preliminary material to later exams', () => {
    expect(slugs(job('18th NTRCA teacher registration preliminary', 'NTRCA'))).toEqual([]);
    expect(slugs(job('15th NTRCA teacher registration preliminary', 'NTRCA'))).toEqual(['ntrca-15-preliminary']);
  });
  it('limits primary rules to DPE teaching vacancies after their publication', () => {
    const primary = job('Assistant teacher', 'Directorate of Primary Education', 'https://dpe.gov.bd/notice');
    expect(slugs(primary)).toEqual(['primary-teacher-rules-2025']);
    expect(slugs({ ...primary, posted_at: '2024-01-01' })).toEqual([]);
    expect(slugs(job('Assistant teacher', 'Private primary school', 'https://example.com'))).toEqual([]);
  });
  it('matches judicial recruitment but not court administrative staff', () => {
    expect(slugs(job('Assistant judge', 'Bangladesh Judicial Service Commission', 'https://bjsc.gov.bd/notice'))).toEqual(['bjs-detailed']);
    expect(slugs(job('Court clerk', 'Bangladesh Judicial Service Commission', 'https://bjsc.gov.bd/notice'))).toEqual([]);
  });
  it.each(['Software engineer', 'Bank officer', 'English and Mathematics specialist', 'BSc developer', 'BCS trainer', '50th BCS preliminary trainer', 'NTRCA certified school teacher', '18th BJS examination trainer'])('leaves unrelated private jobs unmatched: %s', (title) => {
    expect(slugs(job(title, 'Private Company', 'https://example.com/bpsc.gov.bd'))).toEqual([]);
  });
  it('leaves authority office staff and foreign jobs unmatched', () => {
    expect(slugs(job('Office assistant'))).toEqual([]);
    expect(slugs(job('NTRCA accountant', 'NTRCA'))).toEqual([]);
    expect(slugs({ ...job('50th BCS preliminary'), countries: ['in'] })).toEqual([]);
  });
});

describe('syllabus library content', () => {
  it('searches exam names and stages in English and Bangla', () => {
    expect(searchSyllabi('bcs 50 preliminary')[0]?.slug).toBe('bcs-50-preliminary');
    expect(searchSyllabi('বিসিএস ৫০ প্রিলিমিনারি')[0]?.slug).toBe('bcs-50-preliminary');
    expect(searchSyllabi('এনটিআরসিএ কলেজ').map((s) => s.slug)).toEqual(['ntrca-college-written']);
    expect(searchSyllabi('no-such-exam')).toEqual([]);
  });
  it('includes each collected PDF once and serves every page', () => {
    expect(new Set(SYLLABI.map((s) => s.sha256)).size).toBe(12);
    expect(SYLLABI.reduce((sum, s) => sum + s.pageCount, 0)).toBe(612);
    for (const syllabus of SYLLABI) {
      expect(readSyllabus(syllabus.slug, 1, '')?.page.page).toBe(1);
      expect(readSyllabus(syllabus.slug, syllabus.pageCount, '')?.page.page).toBe(syllabus.pageCount);
    }
  });
  it('searches the full document and opens its first matching page', () => {
    const result = readSyllabus('bcs-written', undefined, 'thermodynamics');
    expect(result?.results.length).toBeGreaterThan(0);
    expect(result?.page.page).toBe(result?.results[0]);
  });
  it('retains empty scan pages and handles unknown documents or pages', () => {
    expect(readSyllabus('ntrca-school-written', 1, '')?.page.quality).toBe('needs_ocr');
    expect(readSyllabus('missing', 1, '')).toBeNull();
    expect(readSyllabus('bcs-written', 999, '')).toBeNull();
    expect(syllabusSearchText('৫০তম বি.সি.এস.')).toBe('50তম বিসিএস');
  });
});
