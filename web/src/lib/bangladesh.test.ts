import { describe, expect, it } from 'vitest';
import { bangladeshCityLabel, bangladeshParams } from './bangladesh';

describe('Bangladesh catalogue boundary', () => {
  it('keeps search and pagination while removing stale global location choices', () => {
    const original = new URLSearchParams('q=শিক্ষক&countries=us&countries=bd&countries_exclude=bd&regions=global&work_mode_remote_anywhere=true&cities=Dhaka&page=2');
    const scoped = bangladeshParams(original);
    expect(scoped.getAll('countries')).toEqual(['bd']);
    expect(scoped.has('countries_exclude')).toBe(false);
    expect(scoped.has('regions')).toBe(false);
    expect(scoped.has('work_mode_remote_anywhere')).toBe(false);
    expect(scoped.get('q')).toBe('শিক্ষক');
    expect(scoped.get('cities')).toBe('Dhaka');
    expect(scoped.get('page')).toBe('2');
    expect(original.getAll('countries')).toEqual(['us', 'bd']);
    expect(bangladeshParams(scoped).toString()).toBe(scoped.toString());
  });

  it('starts in Bangladesh after clearing filters', () => {
    expect(bangladeshParams().toString()).toBe('countries=bd');
  });

  it('labels local cities in both scripts without changing unknown place names', () => {
    expect(bangladeshCityLabel('Dhaka')).toBe('ঢাকা · Dhaka');
    expect(bangladeshCityLabel('Chittagong')).toContain('চট্টগ্রাম');
    expect(bangladeshCityLabel('Savar')).toBe('Savar');
  });
});
