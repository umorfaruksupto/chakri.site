<script lang="ts">
  // The landing page after sign-in. Deliberately small: where the account stands (applications,
  // saved jobs) and the few places people actually go next. Everything else in the old account
  // area is switched off for now (see DISABLED_NAV_HREFS in #lib/accountNav).
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { Bookmark, BriefcaseBusiness, Search, UserRound, Bell, LayoutList } from '@lucide/svelte';
  import { api } from '#lib/api.js';
  import { currentUser } from '#lib/auth.svelte.js';
  import { companyLogoUrl } from '#lib/logo.js';
  import { EntityLogo } from '#lib/ui/index.js';
  import type { Job } from '#lib/types.js';

  const user = $derived(currentUser());
  const name = $derived(user?.email?.split('@')[0] ?? '');

  let applications = $state<number | null>(null);
  let saved = $state<number | null>(null);
  let latest = $state<Job[]>([]);
  let loadingJobs = $state(true);

  onMount(() => {
    // Each read is independent and best-effort: a failed one leaves its tile blank, never the page.
    api.getMyPipeline().then((p) => (applications = p.applications)).catch(() => {});
    api.listSavedSlugs().then((s) => (saved = s.length)).catch(() => {});
    api
      .listJobs(8, 0)
      .then((s) => (latest = s.items))
      .catch(() => {})
      .finally(() => (loadingJobs = false));
  });
</script>

<svelte:head>
  <title>Dashboard</title>
</svelte:head>

<div class="space-y-8">
  <header>
    <h1 class="text-2xl font-semibold tracking-tight">স্বাগতম{name ? `, ${name}` : ''}</h1>
    <p class="mt-1 text-sm text-muted-foreground">Your job search at a glance.</p>
  </header>

  <section class="grid grid-cols-2 gap-3 sm:grid-cols-4" aria-label="Summary">
    <a href={resolve('/my/tracking')} class="rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <LayoutList class="size-5 text-muted-foreground" aria-hidden="true" />
      <p class="mt-2 text-2xl font-semibold">{applications ?? '–'}</p>
      <p class="text-xs text-muted-foreground">Applications</p>
    </a>
    <a href={resolve('/my/tracking')} class="rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <Bookmark class="size-5 text-muted-foreground" aria-hidden="true" />
      <p class="mt-2 text-2xl font-semibold">{saved ?? '–'}</p>
      <p class="text-xs text-muted-foreground">Saved jobs</p>
    </a>
    <a href={resolve('/jobs')} class="rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <Search class="size-5 text-muted-foreground" aria-hidden="true" />
      <p class="mt-2 text-sm font-medium">Browse jobs</p>
      <p class="text-xs text-muted-foreground">Search and filter</p>
    </a>
    <a href={resolve('/my/notifications')} class="rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <Bell class="size-5 text-muted-foreground" aria-hidden="true" />
      <p class="mt-2 text-sm font-medium">Job alerts</p>
      <p class="text-xs text-muted-foreground">Get new matches</p>
    </a>
  </section>

  <section aria-labelledby="latest-h">
    <div class="mb-3 flex items-baseline justify-between">
      <h2 id="latest-h" class="text-base font-semibold">Latest jobs</h2>
      <a href={resolve('/jobs')} class="text-sm text-brand hover:underline">See all</a>
    </div>
    {#if loadingJobs}
      <p class="text-sm text-muted-foreground">Loading…</p>
    {:else if latest.length === 0}
      <p class="text-sm text-muted-foreground">No jobs to show yet.</p>
    {:else}
      <ul class="divide-y divide-border rounded-xl border border-border">
        {#each latest as job (job.public_slug)}
          <li>
            <a
              href={resolve('/jobs/[slug]', { slug: job.public_slug })}
              class="flex items-center gap-3 px-4 py-3 transition hover:bg-muted/50"
            >
              <EntityLogo name={job.company} src={companyLogoUrl(job.company) ?? undefined} shape="square" size="sm" />
              <span class="min-w-0 flex-1">
                <span class="block truncate text-sm font-medium">{job.title}</span>
                <span class="block truncate text-xs text-muted-foreground">{job.company}</span>
              </span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <section class="grid gap-3 sm:grid-cols-2" aria-label="Shortcuts">
    <a href={resolve('/my/profile')} class="flex items-center gap-3 rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <UserRound class="size-5 text-muted-foreground" aria-hidden="true" />
      <span>
        <span class="block text-sm font-medium">Complete your profile</span>
        <span class="block text-xs text-muted-foreground">Skills and preferences improve your matches.</span>
      </span>
    </a>
    <a href={resolve('/my/tracking')} class="flex items-center gap-3 rounded-xl border border-border p-4 transition hover:bg-muted/50">
      <BriefcaseBusiness class="size-5 text-muted-foreground" aria-hidden="true" />
      <span>
        <span class="block text-sm font-medium">Track your applications</span>
        <span class="block text-xs text-muted-foreground">Move jobs from saved to offer.</span>
      </span>
    </a>
  </section>
</div>
