// Keep the market constraint when filters are cleared or restored from an old link.
export function bangladeshParams(input?: URLSearchParams): URLSearchParams {
  const params = new URLSearchParams(input);
  for (const key of ['countries', 'countries_exclude', 'countries_mode', 'regions', 'regions_exclude', 'regions_mode', 'remote_regions', 'remote_anywhere', 'work_mode_remote_anywhere']) params.delete(key);
  params.set('countries', 'bd');
  return params;
}

const CITY_NAMES: Record<string, string> = {
  dhaka: 'ঢাকা', chattogram: 'চট্টগ্রাম', chittagong: 'চট্টগ্রাম',
  sylhet: 'সিলেট', khulna: 'খুলনা', rajshahi: 'রাজশাহী',
  barishal: 'বরিশাল', barisal: 'বরিশাল', rangpur: 'রংপুর',
  mymensingh: 'ময়মনসিংহ', gazipur: 'গাজীপুর', narayanganj: 'নারায়ণগঞ্জ',
  cumilla: 'কুমিল্লা', comilla: 'কুমিল্লা', "cox's bazar": 'কক্সবাজার',
};

export function bangladeshCityLabel(city: string): string {
  const bangla = CITY_NAMES[city.toLowerCase()];
  return bangla ? `${bangla} · ${city}` : city;
}
