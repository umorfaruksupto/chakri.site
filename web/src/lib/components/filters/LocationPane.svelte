<script lang="ts">
  import { MapPin, Search } from '@lucide/svelte';
  import type { FacetStore } from '#lib/facets.js';
  import type { FacetCounts } from '#lib/types.js';
  import { bangladeshCityLabel } from '#lib/bangladesh.js';
  import { pillClass, pillPressed, pillTitle } from '../facets/pill';
  import PillMeta from '../facets/PillMeta.svelte';

  let { store, counts = null }: { store: FacetStore; counts?: FacetCounts | null } = $props();
  let query = $state('');
  const selected = $derived(store.facet('cities'));
  const cityCounts = $derived(counts?.facets?.cities ?? {});
  const cities = $derived.by(() => {
    const values = new Set([...Object.keys(cityCounts), ...selected.include, ...selected.exclude]);
    return [...values].sort((a, b) => (cityCounts[b] ?? 0) - (cityCounts[a] ?? 0))
      .filter((city) => bangladeshCityLabel(city).toLowerCase().includes(query.trim().toLowerCase()));
  });
</script>

<div class="mb-4 flex items-center gap-2 text-sm font-semibold">
  <MapPin class="size-4" aria-hidden="true" />
  <span lang="bn">বাংলাদেশ</span> · Bangladesh
</div>
<p class="mb-3 text-sm text-muted-foreground" lang="bn">শুধু বাংলাদেশের চাকরি। শহর অনুযায়ী খুঁজুন।</p>
<div class="mb-3 flex items-center gap-2 rounded-md border border-border px-3">
  <Search class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
  <input bind:value={query} placeholder="শহর খুঁজুন · Search cities" aria-label="শহর খুঁজুন · Search cities"
    class="h-9 w-full bg-transparent text-sm outline-none placeholder:text-muted-foreground" />
</div>
{#if selected.include.length || selected.exclude.length}
  <button type="button" class="mb-3 text-sm text-muted-foreground underline" onclick={() => store.clearFacet('cities')}>
    সব শহর · All cities
  </button>
{/if}
<div class="flex flex-wrap gap-2">
  {#each cities as city (city)}
    {@const included = selected.include.includes(city)}
    {@const excluded = selected.exclude.includes(city)}
    <button type="button" onclick={() => store.cycle('cities', city)}
      aria-pressed={pillPressed(included, excluded)} title={pillTitle(included, excluded, true)}
      class={pillClass(included || excluded, excluded, 'px-3 py-1.5 text-sm')}>
      {bangladeshCityLabel(city)}<PillMeta {included} {excluded} />
    </button>
  {:else}
    <p class="text-sm text-muted-foreground">কোনো শহর পাওয়া যায়নি · No matching cities</p>
  {/each}
</div>
