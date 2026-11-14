<script lang="ts">
  // The tour's matches step: the jobs the picks from the CV and the feed step find, ranked
  // by the profile-match sort. No model is involved — a CV is the only thing the site
  // spends AI on; everything here is the catalogue's own filters and ranking.
  import { LoaderCircle } from '@lucide/svelte';
  import { api } from '#lib/api.js';
  import { filtersFromProfile, filtersToParams } from '#lib/filters.js';
  import { profileStore } from '#lib/profile.svelte.js';
  import type { Job, LocationPreferences } from '#lib/types.js';
  import JobRow from '#lib/components/JobRow.svelte';

  let {
    specializations,
    seniorities,
    skills,
    location,
    fromCv,
  }: {
    specializations: string[];
    seniorities: string[];
    skills: string[];
    location: LocationPreferences | null;
    fromCv: boolean;
  } = $props();

  const LIMIT = 8;
  let jobs = $state.raw<Job[]>([]);
  let total = $state<number | null>(null);
  let status = $state<'loading' | 'ready' | 'failed'>('loading');

  $effect(() => {
    const params = filtersToParams({
      ...filtersFromProfile({
        excluded_skills: [],
        excluded_sources: [],
        excluded_companies: [],
        derived_location: null,
        cv: null,
        created_at: null,
        updated_at: null,
        ...profileStore.profile,
        specializations,
        seniorities,
        skills,
        location_preferences: location,
      }),
      sort: 'match',
    });
    const ctrl = new AbortController();
    status = 'loading';
    // The match sort needs the saved profile; if the server will not rank by it, the same
    // filters still give the newest matching jobs.
    api
      .searchJobs(params, LIMIT, 0, ctrl.signal)
      .catch(() => {
        const plain = new URLSearchParams(params);
        plain.delete('sort');
        return api.searchJobs(plain, LIMIT, 0, ctrl.signal);
      })
      .then((slice) => {
        jobs = slice.items;
        total = slice.total ?? null;
        status = 'ready';
      })
      .catch(() => {
        if (!ctrl.signal.aborted) status = 'failed';
      });
    return () => ctrl.abort();
  });
</script>

<h2 class="text-xl font-semibold tracking-tight text-balance">Jobs picked for you</h2>
<p class="mt-1 text-sm text-muted-foreground text-pretty">
  {#if fromCv}
    Read from your CV, then matched against the catalogue by your skills, level and location.
  {:else}
    Matched against the catalogue by your skills, level and location.
  {/if}
  {#if total !== null && status === 'ready'}
    <span class="tabular-nums">{total.toLocaleString()}</span> open jobs fit.
  {/if}
</p>

<div class="mt-5" aria-live="polite">
  {#if status === 'loading'}
    <div class="flex items-center gap-2 py-6 text-sm text-muted-foreground">
      <LoaderCircle class="size-4 animate-spin" aria-hidden="true" /> Finding your best matches…
    </div>
  {:else if status === 'failed'}
    <p class="py-6 text-sm text-muted-foreground">Couldn't load matches just now. Your feed has them.</p>
  {:else if jobs.length === 0}
    <p class="py-6 text-sm text-muted-foreground">
      Nothing fits yet. Go back and add a skill or a specialization, or skip ahead.
    </p>
  {:else}
    <ul class="space-y-3">
      {#each jobs as job (job.public_slug)}
        <li><JobRow {job} dimViewed={false} newTab /></li>
      {/each}
    </ul>
  {/if}
</div>
