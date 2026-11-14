<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError } from '#lib/api.js';
  import { announce } from '#lib/announce.svelte.js';
  import { AsyncData } from '#lib/asyncData.svelte.js';
  import { currentUser } from '#lib/auth.svelte.js';
  import type { AdInput, AdPlacement, AdStatus, AdminAd, TrafficSummary } from '#lib/types.js';
  import { Button, cn } from '#lib/ui/index.js';
  import { locale } from '#lib/i18n/currentLocale.svelte.js';
  import States from './States.svelte';

  // Visitors, Apply clicks and ads (internal/engage/traffic, internal/engage/ads). The server
  // enforces the role on every call; this check only decides whether to draw the page.
  const allowed = $derived(['moderator', 'admin'].includes(currentUser()?.role ?? ''));

  let days = $state(30);
  const traffic = new AsyncData<TrafficSummary | null>(null);
  const adList = new AsyncData<{ ads: AdminAd[]; trackingEnabled: boolean }>({ ads: [], trackingEnabled: true });

  function reload() {
    void traffic.run(() => api.adminTraffic(days));
    void adList.run(() => api.adminListAds(days));
  }
  onMount(reload);

  const fmt = (n: number | undefined) => (n ?? 0).toLocaleString(locale());
  const pct = (r: number) => `${(r * 100).toFixed(2)}%`;
  const peak = $derived(Math.max(1, ...(traffic.value?.daily.map((d) => d.unique_visitors) ?? [0])));

  const placements: { value: AdPlacement; label: string }[] = [
    { value: 'job_detail_top', label: 'Job page — above the description' },
    { value: 'job_detail_sidebar', label: 'Job page — sidebar' },
    { value: 'job_detail_bottom', label: 'Job page — below the description' },
  ];
  const statusClass: Record<AdStatus, string> = {
    active: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400',
    draft: 'bg-muted text-muted-foreground',
    paused: 'bg-amber-500/15 text-amber-700 dark:text-amber-400',
    archived: 'bg-muted text-muted-foreground',
  };

  // ── the ad form ──────────────────────────────────────────────────────────
  type Form = {
    name: string;
    placement: AdPlacement;
    sponsor: string;
    headline: string;
    body: string;
    cta_label: string;
    target_url: string;
    categories: string;
    countries: string;
    weight: number;
    starts_at: string;
    ends_at: string;
  };
  const blank = (): Form => ({
    name: '',
    placement: 'job_detail_sidebar',
    sponsor: '',
    headline: '',
    body: '',
    cta_label: 'Learn more',
    target_url: 'https://',
    categories: '',
    countries: '',
    weight: 1,
    starts_at: '',
    ends_at: '',
  });

  let form = $state<Form>(blank());
  let editing = $state<number | null>(null);
  let formOpen = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);

  // <input type="datetime-local"> speaks local time without a zone; the API takes RFC 3339.
  const toLocalInput = (iso: string | null) => {
    if (!iso) return '';
    const d = new Date(iso);
    const p = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
  };
  const toIso = (local: string) => (local ? new Date(local).toISOString() : null);
  const list = (s: string) => s.split(',').map((v) => v.trim()).filter(Boolean);

  function startNew() {
    form = blank();
    editing = null;
    formOpen = true;
    error = null;
  }
  function startEdit(a: AdminAd) {
    form = {
      name: a.name,
      placement: a.placement,
      sponsor: a.sponsor,
      headline: a.headline,
      body: a.body,
      cta_label: a.cta_label,
      target_url: a.target_url,
      categories: a.categories.join(', '),
      countries: a.countries.join(', '),
      weight: a.weight,
      starts_at: toLocalInput(a.starts_at),
      ends_at: toLocalInput(a.ends_at),
    };
    editing = a.id;
    formOpen = true;
    error = null;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = null;
    const input: AdInput = {
      name: form.name,
      placement: form.placement,
      sponsor: form.sponsor,
      headline: form.headline,
      body: form.body,
      cta_label: form.cta_label,
      target_url: form.target_url,
      categories: list(form.categories),
      countries: list(form.countries),
      weight: Number(form.weight) || 1,
      starts_at: toIso(form.starts_at),
      ends_at: toIso(form.ends_at),
    };
    try {
      if (editing === null) await api.adminCreateAd(input);
      else await api.adminUpdateAd(editing, input);
      announce(editing === null ? 'Ad created as a draft' : 'Ad saved');
      formOpen = false;
      reload();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong. Please try again.';
      announce(error, 'assertive');
    } finally {
      busy = false;
    }
  }

  async function setStatus(a: AdminAd, status: AdStatus) {
    busy = true;
    error = null;
    try {
      await api.adminSetAdStatus(a.id, status);
      announce(`${a.name}: ${status}`);
      reload();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong. Please try again.';
      announce(error, 'assertive');
    } finally {
      busy = false;
    }
  }

  const field = 'w-full rounded-md border border-border bg-background px-3 py-1.5 text-sm';
</script>

{#if !allowed}
  <States state="empty" message="This page is for moderators and admins." />
{:else}
  <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
    <h1 class="text-xl font-semibold">Traffic &amp; ads</h1>
    <label class="flex items-center gap-2 text-sm">
      Last
      <select
        class="rounded-md border border-border bg-background px-2 py-1"
        bind:value={days}
        onchange={reload}
        aria-label="Reporting window in days"
      >
        {#each [7, 30, 90] as d (d)}
          <option value={d}>{d} days</option>
        {/each}
      </select>
    </label>
  </div>

  <!-- ── Traffic ─────────────────────────────────────────────────────────── -->
  {#if traffic.status === 'loading' && !traffic.value}
    <States state="loading" />
  {:else if traffic.status === 'error'}
    <States state="error" message="Couldn't load traffic." />
  {:else if traffic.value}
    {@const t = traffic.value}
    {#if !t.tracking_enabled}
      <p role="status" class="mb-4 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
        Visitor and ad counting is off. Set <code>STATS_SALT</code> (16+ characters) on the server to turn it on.
        Page views below still come from the access-log rollup.
      </p>
    {/if}
    <dl class="mb-4 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
      <div class="rounded-lg border border-border p-3">
        <dt class="text-xs text-muted-foreground">Unique visitors (daily, summed)</dt>
        <dd class="text-lg font-semibold">{fmt(t.totals.unique_visitors)}</dd>
      </div>
      <div class="rounded-lg border border-border p-3">
        <dt class="text-xs text-muted-foreground">Job page views</dt>
        <dd class="text-lg font-semibold">{fmt(t.totals.job_page_views)}</dd>
      </div>
      <div class="rounded-lg border border-border p-3">
        <dt class="text-xs text-muted-foreground">Apply clicks (unique per job/day)</dt>
        <dd class="text-lg font-semibold">{fmt(t.totals.apply_clicks)}</dd>
      </div>
      <div class="rounded-lg border border-border p-3">
        <dt class="text-xs text-muted-foreground">Apply clicks (all)</dt>
        <dd class="text-lg font-semibold">{fmt(t.totals.apply_click_hits)}</dd>
      </div>
    </dl>
    <p class="mb-3 text-xs text-muted-foreground">
      A visitor is identified by a hash that changes every day, so a returning person counts once per day. Totals add
      the days up; they are not a count of distinct people. Job page views trail real time by the log rotation.
    </p>

    <div class="mb-6 overflow-x-auto rounded-lg border border-border">
      <table class="w-full text-left text-sm">
        <thead class="bg-muted/50 text-xs text-muted-foreground">
          <tr>
            <th class="px-3 py-2">Day (UTC)</th>
            <th class="px-3 py-2">Visitors</th>
            <th class="px-3 py-2">Job page views</th>
            <th class="px-3 py-2">Apply clicks</th>
          </tr>
        </thead>
        <tbody>
          {#each [...t.daily].reverse() as d (d.day)}
            <tr class="border-t border-border">
              <td class="px-3 py-1.5">{d.day}</td>
              <td class="px-3 py-1.5">
                <span class="inline-block h-2 rounded bg-primary/60 align-middle" style:width={`${(d.unique_visitors / peak) * 80}px`}></span>
                <span class="ml-2">{fmt(d.unique_visitors)}</span>
              </td>
              <td class="px-3 py-1.5">{fmt(d.job_page_views)}</td>
              <td class="px-3 py-1.5">{fmt(d.apply_clicks)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    <h2 class="mb-2 text-sm font-medium">Most-applied jobs</h2>
    {#if t.top_applied.length === 0}
      <States state="empty" message="No Apply clicks in this window." />
    {:else}
      <ul class="mb-8 flex flex-col divide-y divide-border rounded-lg border border-border">
        {#each t.top_applied as j (j.slug)}
          <li class="flex items-center justify-between gap-3 px-4 py-2 text-sm">
            <span class="min-w-0 truncate"><span class="font-medium">{j.title}</span> · {j.company}</span>
            <span class="shrink-0 text-muted-foreground">{fmt(j.apply_clicks)} clicks</span>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}

  <!-- ── Ads ─────────────────────────────────────────────────────────────── -->
  <div class="mb-3 flex items-center justify-between gap-3">
    <h2 class="text-sm font-medium">Ads</h2>
    <Button variant="primary" size="sm" onclick={startNew}>New ad</Button>
  </div>
  <p class="mb-3 text-xs text-muted-foreground">
    Text only, shown on job pages as “Sponsored”. A new ad is a draft until you activate it. Leave categories and
    countries empty to show on every job; otherwise the job must match (categories like <code>backend</code>,
    countries like <code>BD, US</code>).
  </p>

  {#if error && !formOpen}
    <p role="alert" class="mb-3 text-sm text-destructive">{error}</p>
  {/if}

  {#if formOpen}
    <form class="mb-6 grid gap-3 rounded-lg border border-border p-4 sm:grid-cols-2" onsubmit={save}>
      <h3 class="text-sm font-medium sm:col-span-2">{editing === null ? 'New ad' : 'Edit ad'}</h3>
      <label class="text-sm">Internal name
        <input class={field} bind:value={form.name} required maxlength="120" />
      </label>
      <label class="text-sm">Placement
        <select class={field} bind:value={form.placement}>
          {#each placements as p (p.value)}<option value={p.value}>{p.label}</option>{/each}
        </select>
      </label>
      <label class="text-sm">Sponsor name
        <input class={field} bind:value={form.sponsor} required maxlength="60" />
      </label>
      <label class="text-sm">Button label
        <input class={field} bind:value={form.cta_label} required maxlength="30" />
      </label>
      <label class="text-sm sm:col-span-2">Headline ({form.headline.length}/90)
        <input class={field} bind:value={form.headline} required maxlength="90" />
      </label>
      <label class="text-sm sm:col-span-2">Body ({form.body.length}/240)
        <textarea class={field} rows="2" bind:value={form.body} maxlength="240"></textarea>
      </label>
      <label class="text-sm sm:col-span-2">Destination (https only)
        <input class={field} type="url" bind:value={form.target_url} required pattern="https://.+" />
      </label>
      <label class="text-sm">Categories (comma separated, optional)
        <input class={field} bind:value={form.categories} placeholder="backend, data-science" />
      </label>
      <label class="text-sm">Countries (comma separated, optional)
        <input class={field} bind:value={form.countries} placeholder="BD, US" />
      </label>
      <label class="text-sm">Starts (optional)
        <input class={field} type="datetime-local" bind:value={form.starts_at} />
      </label>
      <label class="text-sm">Ends (optional)
        <input class={field} type="datetime-local" bind:value={form.ends_at} />
      </label>
      <label class="text-sm">Weight (1–100, higher shows more often)
        <input class={field} type="number" min="1" max="100" bind:value={form.weight} />
      </label>
      {#if error}
        <p role="alert" class="text-sm text-destructive sm:col-span-2">{error}</p>
      {/if}
      <div class="flex gap-2 sm:col-span-2">
        <Button type="submit" variant="primary" size="sm" disabled={busy}>{editing === null ? 'Create draft' : 'Save'}</Button>
        <Button type="button" variant="ghost" size="sm" onclick={() => (formOpen = false)}>Cancel</Button>
      </div>
    </form>
  {/if}

  {#if adList.status === 'loading' && adList.value.ads.length === 0}
    <States state="loading" />
  {:else if adList.status === 'error'}
    <States state="error" message="Couldn't load ads." />
  {:else if adList.value.ads.length === 0}
    <States state="empty" message="No ads yet." />
  {:else}
    <ul class="flex flex-col divide-y divide-border rounded-lg border border-border">
      {#each adList.value.ads as a (a.id)}
        <li class="flex flex-col gap-2 px-4 py-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2">
              <span class="font-medium">{a.name}</span>
              <span class={cn('rounded px-1.5 py-0.5 text-xs', statusClass[a.status])}>{a.status}</span>
              <span class="text-xs text-muted-foreground">{placements.find((p) => p.value === a.placement)?.label}</span>
            </div>
            <div class="flex shrink-0 flex-wrap gap-2">
              {#if a.status !== 'active' && a.status !== 'archived'}
                <Button variant="primary" size="sm" disabled={busy} onclick={() => setStatus(a, 'active')}>Activate</Button>
              {/if}
              {#if a.status === 'active'}
                <Button variant="ghost" size="sm" disabled={busy} onclick={() => setStatus(a, 'paused')}>Pause</Button>
              {/if}
              {#if a.status !== 'archived'}
                <Button variant="ghost" size="sm" disabled={busy} onclick={() => startEdit(a)}>Edit</Button>
                <Button variant="ghost" size="sm" disabled={busy} onclick={() => setStatus(a, 'archived')}>Archive</Button>
              {:else}
                <Button variant="ghost" size="sm" disabled={busy} onclick={() => setStatus(a, 'draft')}>Restore</Button>
              {/if}
            </div>
          </div>
          <p class="text-sm"><span class="font-medium">{a.sponsor}</span> — {a.headline}</p>
          <p class="text-xs text-muted-foreground">
            {fmt(a.stats.unique_impressions)} impressions · {fmt(a.stats.unique_clicks)} clicks · CTR {pct(a.stats.ctr)}
            · weight {a.weight}
            {#if a.categories.length}· {a.categories.join(', ')}{/if}
            {#if a.countries.length}· {a.countries.join(', ')}{/if}
          </p>
        </li>
      {/each}
    </ul>
    {#if !adList.value.trackingEnabled}
      <p class="mt-2 text-xs text-muted-foreground">Impressions and clicks are not counted while STATS_SALT is unset.</p>
    {/if}
  {/if}
{/if}
