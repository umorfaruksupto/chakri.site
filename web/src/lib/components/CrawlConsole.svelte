<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError } from '#lib/api.js';
  import { announce } from '#lib/announce.svelte.js';
  import { AsyncData } from '#lib/asyncData.svelte.js';
  import type { CrawlBoardError, CrawlHealth, CrawlOverview, CrawlProvider } from '#lib/types.js';
  import { Button, cn } from '#lib/ui/index.js';
  import { locale } from '#lib/i18n/currentLocale.svelte.js';
  import { timeAgo } from '#lib/utils.js';
  import States from './States.svelte';

  // The crawl fleet as the scheduler and the pipeline see it (internal/ingest/crawladmin).
  // Nothing here launches a crawl directly: "Crawl now" makes the provider due and the one
  // scheduler that already claims runs picks it up on its next tick.
  const overview = new AsyncData<CrawlOverview | null>(null);
  const providers = new AsyncData<CrawlProvider[]>([]);
  const errors = new AsyncData<CrawlBoardError[]>([]);

  let busy = $state<string | null>(null);
  let message = $state<string | null>(null);
  let failure = $state<string | null>(null);
  let filter = $state<'attention' | 'all'>('attention');

  // The provider whose disable form is open, and the reason typed into it.
  let disabling = $state<string | null>(null);
  let reason = $state('');

  function reload() {
    void overview.run(() => api.crawlOverview());
    void providers.run(() => api.crawlProviders());
    void errors.run(() => api.crawlErrors(25, 0));
  }
  onMount(reload);

  const healthClass: Record<CrawlHealth, string> = {
    healthy: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400',
    degraded: 'bg-amber-500/15 text-amber-700 dark:text-amber-400',
    failing: 'bg-destructive/15 text-destructive',
    unknown: 'bg-muted text-muted-foreground',
  };

  const shown = $derived(
    filter === 'all'
      ? providers.value
      : providers.value.filter((p) => !p.enabled || p.health === 'failing' || p.health === 'degraded'),
  );

  async function run(provider: string, action: () => Promise<string>) {
    busy = provider;
    message = null;
    failure = null;
    try {
      message = await action();
      announce(message);
      reload();
    } catch (err) {
      failure = err instanceof ApiError ? err.message : 'Something went wrong. Please try again.';
      announce(failure, 'assertive');
    } finally {
      busy = null;
    }
  }

  const crawlNow = (p: CrawlProvider) =>
    run(p.provider, async () => {
      const res = await api.triggerCrawl(p.provider);
      return `${p.provider}: ${res.shards_queued} shard(s) queued for the next scheduler tick`;
    });

  const enable = (p: CrawlProvider) =>
    run(p.provider, async () => {
      await api.setCrawlProviderEnabled(p.provider, true);
      return `${p.provider} enabled`;
    });

  async function confirmDisable(p: CrawlProvider) {
    const why = reason.trim();
    if (!why) {
      failure = 'A reason is required to disable a provider.';
      return;
    }
    await run(p.provider, async () => {
      await api.setCrawlProviderEnabled(p.provider, false, why);
      return `${p.provider} disabled`;
    });
    if (!failure) {
      disabling = null;
      reason = '';
    }
  }

  const fmt = (n: number | undefined) => (n ?? 0).toLocaleString(locale());
</script>

{#if overview.status === 'loading' && !overview.value}
  <States state="loading" />
{:else if overview.status === 'error'}
  <States state="error" message="Couldn't load the crawl console." />
{:else if overview.value}
  {@const o = overview.value}
  <dl class="mb-6 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
    <div class="rounded-lg border border-border p-3">
      <dt class="text-xs text-muted-foreground">Open jobs{o.open_jobs_exact ? '' : ' (estimate)'}</dt>
      <dd class="text-lg font-semibold">{fmt(o.open_jobs)}</dd>
    </div>
    <div class="rounded-lg border border-border p-3">
      <dt class="text-xs text-muted-foreground">Active sources</dt>
      <dd class="text-lg font-semibold">{fmt(o.active_providers)}</dd>
      <dd class="text-xs text-muted-foreground">{fmt(o.disabled_providers)} disabled</dd>
    </div>
    <div class="rounded-lg border border-border p-3">
      <dt class="text-xs text-muted-foreground">Failing / degraded</dt>
      <dd class="text-lg font-semibold">
        {fmt(o.providers_by_health.failing)} / {fmt(o.providers_by_health.degraded)}
      </dd>
    </div>
    <div class="rounded-lg border border-border p-3">
      <dt class="text-xs text-muted-foreground">Boards with an error in 24h</dt>
      <dd class="text-lg font-semibold">{fmt(o.boards_failed_last_24h)}</dd>
      <dd class="text-xs text-muted-foreground">{fmt(o.boards_by_status.active)} active boards</dd>
    </div>
  </dl>
{/if}

{#if message}
  <p role="status" class="mb-3 text-sm text-emerald-700 dark:text-emerald-400">{message}</p>
{/if}
{#if failure}
  <p role="alert" class="mb-3 text-sm text-destructive">{failure}</p>
{/if}

<div class="mb-3 flex items-center justify-between gap-3">
  <h2 class="text-sm font-medium">Sources</h2>
  <div class="flex gap-2">
    <Button variant={filter === 'attention' ? 'primary' : 'ghost'} size="sm" onclick={() => (filter = 'attention')}>
      Needs attention
    </Button>
    <Button variant={filter === 'all' ? 'primary' : 'ghost'} size="sm" onclick={() => (filter = 'all')}>All</Button>
  </div>
</div>

{#if providers.status === 'loading' && providers.value.length === 0}
  <States state="loading" />
{:else if providers.status === 'error'}
  <States state="error" message="Couldn't load the sources." />
{:else if shown.length === 0}
  <States state="empty" message="Nothing needs attention." />
{:else}
  <ul class="flex flex-col divide-y divide-border rounded-lg border border-border">
    {#each shown as p (p.provider)}
      <li class="flex flex-col gap-2 px-4 py-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-2">
            <span class="font-medium">{p.provider}</span>
            <span class={cn('rounded px-1.5 py-0.5 text-xs', healthClass[p.health])}>{p.health}</span>
            {#if !p.enabled}
              <span class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">disabled</span>
            {/if}
            {#if p.in_flight > 0}
              <span class="rounded bg-primary/15 px-1.5 py-0.5 text-xs text-primary">running</span>
            {/if}
          </div>
          <div class="flex shrink-0 gap-2">
            <Button
              variant="primary"
              size="sm"
              disabled={busy !== null || !p.enabled || p.in_flight > 0}
              onclick={() => crawlNow(p)}
            >
              Crawl now
            </Button>
            {#if p.enabled}
              <Button
                variant="ghost"
                size="sm"
                disabled={busy !== null}
                onclick={() => {
                  disabling = disabling === p.provider ? null : p.provider;
                  reason = '';
                }}
              >
                Disable
              </Button>
            {:else}
              <Button variant="ghost" size="sm" disabled={busy !== null} onclick={() => enable(p)}>Enable</Button>
            {/if}
          </div>
        </div>
        <p class="text-xs text-muted-foreground">
          {fmt(p.active_boards)} active, {fmt(p.pending_boards)} pending boards
          {#if p.failing_boards || p.degraded_boards}
            · {fmt(p.failing_boards)} failing, {fmt(p.degraded_boards)} retrying
          {/if}
          · every {Math.round(p.cadence_sec / 60)} min
          {#if p.last_success_at}· last success {timeAgo(p.last_success_at, locale())}{/if}
          {#if p.next_due_at}· next {timeAgo(p.next_due_at, locale())}{/if}
        </p>
        {#if !p.enabled && p.disabled_reason}
          <p class="text-xs text-muted-foreground">Disabled: {p.disabled_reason}</p>
        {/if}
        {#if disabling === p.provider}
          <form
            class="flex flex-col gap-2 sm:flex-row"
            onsubmit={(e) => {
              e.preventDefault();
              void confirmDisable(p);
            }}
          >
            <input
              class="min-w-0 flex-1 rounded-md border border-border bg-background px-3 py-1.5 text-sm"
              placeholder="Why is this source being disabled?"
              aria-label={`Reason for disabling ${p.provider}`}
              maxlength="500"
              bind:value={reason}
            />
            <Button type="submit" variant="primary" size="sm" disabled={busy !== null}>Confirm disable</Button>
          </form>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<h2 class="mb-3 mt-8 text-sm font-medium">Recent crawl errors</h2>
{#if errors.status === 'loading' && errors.value.length === 0}
  <States state="loading" />
{:else if errors.status === 'error'}
  <States state="error" message="Couldn't load the error log." />
{:else if errors.value.length === 0}
  <States state="empty" message="No recorded crawl errors." />
{:else}
  <ul class="flex flex-col divide-y divide-border rounded-lg border border-border">
    {#each errors.value as e (e.provider + '/' + e.board)}
      <li class="flex flex-col gap-1 px-4 py-3 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-medium">{e.provider}</span>
          {#if e.board}<span class="text-muted-foreground">{e.board}</span>{/if}
          <span class="text-xs text-muted-foreground">
            {e.consecutive_failures} in a row{e.last_error_at ? ` · ${timeAgo(e.last_error_at, locale())}` : ''}
          </span>
        </div>
        <!-- Rendered as text, never as HTML: the message can contain source-controlled text. -->
        <p class="break-words text-xs text-muted-foreground">{e.last_error}</p>
      </li>
    {/each}
  </ul>
{/if}

<p class="mt-4 text-xs text-muted-foreground">
  "Crawl now" takes effect on the scheduler's next tick. Disabling a source stops its crawls and needs a written
  reason; its existing postings stay until the usual expiry rules close them.
</p>
