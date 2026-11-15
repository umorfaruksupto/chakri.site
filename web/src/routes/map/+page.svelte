<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import { Search } from '@lucide/svelte';
  import Seo from '#lib/components/Seo.svelte';
  import BangladeshMap from '#lib/components/BangladeshMap.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  // Map-wise search: pick a division on the map (or in the list), add keywords, and the
  // search opens that division's job list with the keywords applied.
  let selected = $state<string | null>(null);
  let query = $state('');
  const counts = $derived(Object.fromEntries(data.divisions.map((d) => [d.slug, d.count])));
  const current = $derived(data.divisions.find((d) => d.slug === selected));
  const fmt = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en'));
  const target = $derived(selected ? `${resolve('/collections/[slug]', { slug: selected })}` : resolve('/jobs'));
  const href = $derived(query.trim() ? `${target}?q=${encodeURIComponent(query.trim())}` : target);
</script>

<Seo
  title="বাংলাদেশের মানচিত্রে চাকরি · Jobs on the Bangladesh map | Chakri.site"
  description="Bangladesh's full map by division. Pick a division to see its open jobs, or search by keyword within it."
  canonical={`${page.url.origin}/map`}
/>

<div class="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6">
  <header class="mb-6">
    <h1 class="text-3xl font-bold tracking-tight">মানচিত্রে চাকরি · Jobs on the map</h1>
    <p class="mt-2 max-w-2xl text-sm text-muted-foreground">বিভাগ বেছে নিন, তারপর সেখানকার চাকরি খুঁজুন। Pick a division, then search its jobs.</p>
  </header>

  <div class="grid gap-6 lg:grid-cols-[1.4fr_1fr]">
    <BangladeshMap {counts} {selected} onselect={(slug) => (selected = slug)} size="full" />

    <div class="flex flex-col gap-4">
      <form
        role="search"
        class="rounded-xl border border-border p-4"
        onsubmit={(e) => {
          e.preventDefault();
          window.location.assign(href);
        }}
      >
        <p class="text-sm font-semibold">{current ? `${current.title} · ${fmt(current.count)} jobs` : 'All Bangladesh'}</p>
        <label class="mt-3 block text-sm font-medium" for="map-q">Keywords (optional)</label>
        <input id="map-q" class="mt-1.5 h-11 w-full rounded-lg border border-input bg-background px-3 text-sm" placeholder="accountant, teacher, driver, engineer…" bind:value={query} />
        <button type="submit" class="mt-3 inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-primary px-5 text-sm font-semibold text-primary-foreground hover:opacity-90">
          <Search class="size-4" aria-hidden="true" />{current ? `Search in ${current.title}` : 'Search all Bangladesh'}
        </button>
      </form>

      <ul class="grid gap-2" aria-label="Divisions">
        {#each data.divisions as d (d.slug)}
          <li>
            <button
              type="button"
              aria-pressed={selected === d.slug}
              onclick={() => (selected = selected === d.slug ? null : d.slug)}
              class={[
                'flex w-full items-center justify-between rounded-lg border px-3 py-2 text-left text-sm transition-colors hover:border-primary/40',
                selected === d.slug ? 'border-primary bg-primary/5' : 'border-border',
              ]}
            >
              <span class="font-medium">{d.title}</span>
              <span class="tabular-nums text-muted-foreground">{fmt(d.count)}</span>
            </button>
          </li>
        {/each}
      </ul>
    </div>
  </div>
</div>
