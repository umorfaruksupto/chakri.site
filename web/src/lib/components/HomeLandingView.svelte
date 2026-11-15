<script lang="ts">
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { ArrowRight } from '@lucide/svelte';
  import FilterModal from './filters/FilterModal.svelte';
  import HeaderSearch from './HeaderSearch.svelte';
  import JobRow from './JobRow.svelte';
  import { ROLE_PLACEHOLDER } from '#lib/placeholderRoles.js';
  import { api } from '#lib/api.js';
  import { browseQuery, planForSuggestion } from '#lib/browseTarget.js';
  import type { ApplyPlan } from '#lib/apiSuggestions.js';
  import { companyLogoUrl } from '#lib/logo.js';
  import { filtersFromParams, filtersToParams } from '#lib/facetModel.js';
  import type { StagedFilters } from '#lib/stagedFilters.svelte.js';
  import { starterSuggestions } from '#lib/suggestions.js';
  import { Button, EntityLogo, SectionLabel } from '#lib/ui/index.js';
  import McpSetup from './McpSetup.svelte';
  import ChatExample from './ChatExample.svelte';
  import type { FacetCounts, Job } from '#lib/types.js';

  // The homepage. One search box, three suggestions, a moving strip of known employers,
  // then the newest jobs.
  //
  // The box is the header's own search component at hero size. On a page with no list
  // registered, that component already drives a target that turns every pick into a
  // link to the feed (see browseTarget) — so the dropdown, its three sections, the
  // keyboard walk, the composed picks and the hotkeys all arrive here unchanged, and
  // the landing owns none of that behaviour. The header renders no box on this route
  // (see TopBar): one screen, one field.
  //
  // Everything below the fold points into the Bangladesh catalogue or the tools that
  // help candidates search it.
  let {
    counts,
    jobs = [],
  }: {
    /** The newest postings, loaded on the server. Shown right under the search box. */
    jobs?: Job[];
    /** The Bangladesh-scoped category and country distributions, or null when the call
     *  failed. Feeds the suggestions below and — handed to the box — the empty
     *  dropdown's starting points, so the two cannot disagree about what the catalogue
     *  holds. */
    counts: FacetCounts | null;
  } = $props();

  /** How many search suggestions sit under the box. Three: enough to show what the catalogue
   *  holds, few enough to stay out of the way of the box and the jobs below it. */
  const CHIP_LIMIT = 3;

  type Chip = { href: string; label: string; count?: number };

  /** Where a chip goes, serialized by the same `browseQuery` a pick in the dropdown
   *  navigates through — so the link and the control that offers it cannot come to
   *  filter differently. A chip always names exactly one facet, so the query is never
   *  empty and needs no fallback to the bare feed.
   *
   *  Rendered as a real `<a href>` rather than a click handler: these are the
   *  homepage's only outgoing links into the catalogue, so they are what a crawler
   *  follows to reach the feed at all. */
  function planHref(plan: ApplyPlan): string {
    const params = new URLSearchParams(browseQuery(plan));
    params.set('countries', 'bd');
    return `${resolve('/jobs')}?${params}`;
  }

  /** What, rather than where: the starting points in the curated group order the filter
   *  modal uses — Engineering first, the consumer industries last. Built by the same
   *  function the dropdown's empty state uses, from the same distribution, and turned
   *  into a link by the same `planForSuggestion` the dropdown applies — so which facet
   *  a craft means is answered in one place, not two. */
  const crafts = $derived<Chip[]>(
    starterSuggestions(counts, CHIP_LIMIT).map((s) => ({
      href: planHref(planForSuggestion(s)),
      label: s.label,
      count: s.count,
    })),
  );

  /** Employers shown in the moving strip. Each links to a search for its name; the logo
   *  comes from the same name→domain map as everywhere else, so a name without a known
   *  domain simply shows its initials. */
  const COMPANIES = [
    'BRAC', 'bKash', 'Grameenphone', 'Walton', 'PRAN', 'Square', 'ACI', 'Brain Station 23',
    'Prime Bank', 'BRAC Bank', 'Pathao', 'Daraz', 'Nagad', 'Unilever',
  ];

  /** The All-filters modal, hosted here rather than by a list — there is no list.
   *
   *  Everywhere else this modal NARROWS what is already on screen, so it writes into
   *  that page's URL-synced store as you pick. Here it COMPOSES a search: it is seeded
   *  empty, edits nothing, and its footer hands back the staged selection, which
   *  becomes the query the feed opens with. `seed` and `onApply` are the modal's own
   *  provisions for exactly this — the same pair the profile editor uses. */
  let filtersOpen = $state(false);

  /** The distribution behind the modal's controls, recomputed as the selection moves.
   *
   *  Not optional decoration: a DYNAMIC facet — Skills, City, Job language, Source —
   *  has no compiled option list at all. FacetSection builds its entire list from this
   *  map (see its `def.dynamic` branch), so without it those four panes are empty
   *  selects with nothing to pick. The page's own `counts` cannot serve: the SSR call
   *  asks for `category` and `countries` alone, which is all the chips need.
   *
   *  `disjunctive` so each facet's numbers ignore its own selection — the same call
   *  every other host of this modal makes. */
  const stagedCounts = (params: URLSearchParams) => {
    const bangladesh = new URLSearchParams(params);
    bangladesh.set('countries', 'bd');
    return api.facetCounts(bangladesh, { disjunctive: true });
  };

  /** How many postings the staged selection would open, for the footer's Apply — read
   *  off the same count call rather than a one-row search, the way /analytics does. */
  const previewCount = (params: URLSearchParams) => {
    const bangladesh = new URLSearchParams(params);
    bangladesh.set('countries', 'bd');
    return api.facetCounts(bangladesh).then((c) => c.total);
  };

  function searchWithFilters(staged: StagedFilters) {
    filtersOpen = false;
    const query = filtersToParams(staged.value).toString();
    // eslint-disable-next-line svelte/no-navigation-without-resolve -- query appended to a resolved path
    void goto(query ? `${resolve('/jobs')}?${query}` : resolve('/jobs'));
  }
</script>

<!-- One row of search suggestions: each is a real link into the catalogue. -->
{#snippet chipRow(label: string, chips: Chip[])}
  <div class="flex flex-col items-center gap-2">
  <p class="text-xs uppercase tracking-wide text-muted-foreground/80" aria-hidden="true">{label}</p>
  <nav aria-label={label} class="flex flex-wrap justify-center gap-2">
    {#each chips as chip (chip.href)}
      <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- planHref resolves /jobs and appends the serialized filter -->
      <a href={chip.href}
        class="rounded-full border border-border px-3 py-1.5 text-sm text-muted-foreground transition-colors hover:border-brand-strong hover:text-foreground"
      >
        {chip.label}
        {#if chip.count !== undefined}
          <span class="ml-1 text-xs tabular-nums"
            >{chip.count.toLocaleString('en-US')}</span
          >
        {/if}
      </a>
    {/each}
  </nav>
  </div>
{/snippet}

<!-- Hero: the search box and three suggestions. `svh` rather than `vh`: on mobile Safari
     `100vh` counts browser chrome that is not there. `dot-grid` / `dot-grid-centred` are the
     shared backdrop from app.css. -->
<section
  class="dot-grid dot-grid-centred -mx-4 flex min-h-[calc(100svh-24rem)] flex-col items-center justify-center px-4 pb-10 pt-10"
>
  <div class="flex w-full max-w-2xl flex-col items-center gap-6">
    <!-- No mark or wordmark here: the header carries both, three centimetres above and
         on the same screen. Repeating them made the page introduce itself twice before
         it said anything. -->
    <div class="flex flex-col items-center gap-5 text-center">
      <h1 lang="bn" class="text-balance text-3xl font-semibold tracking-tight sm:text-4xl">
        আপনার পরবর্তী চাকরি, বাংলাদেশেই।
      </h1>
      <p class="text-balance text-base leading-relaxed text-muted-foreground">
        সরকারি, ব্যাংক, শিক্ষা, এনজিও ও প্রযুক্তি খাতের চাকরি খুঁজুন এক জায়গায়।
        Search Bangladesh jobs in Bangla or English, directly from employer career pages.
      </p>
    </div>

    <!-- The box's root is `min-w-0 flex-1`, so this wrapper is what sets its width.
         `relative z-30` makes it the layer every panel the box opens (suggestions, the
         Location popover, the link panel — each `z-50` inside it) is drawn in: above
         the suggestions that follow it in the page, and below the sticky header
         (`z-40`), so a panel left open while the page scrolls slides under the header
         instead of over it. -->
    <div class="relative z-30 flex w-full">
      <!-- The visible examples are roles; the accessible name is the broad one, because
           this box does search companies and skills too. An example is a starting point
           rather than a boundary, and a role is what people actually type first.

           `autofocus` stays, deliberately: this box is the page's one task, it takes the
           caret only at `sm` and up (HeaderSearch's WIDE_QUERY), and it opens no panel
           when it does. What a screen-reader user loses is the h1 and one sentence, and
           both precede the box in the DOM, so reading backwards from the field reaches
           them; the field announces itself by the descriptive name below rather than by
           an example role. -->
      <HeaderSearch
        placeholder={ROLE_PLACEHOLDER}
        label="Search jobs, companies and skills"
        size="hero"
        autofocus
        {counts}
        onOpenFilters={() => (filtersOpen = true)}
      />
    </div>

    {#if crafts.length > 0}
      {@render chipRow('Popular searches', crafts)}
    {/if}
  </div>
</section>

<section class="border-t border-border py-8" aria-label="Employers">
  <p class="mb-4 text-center text-xs uppercase tracking-wide text-muted-foreground/80" lang="bn">
    পরিচিত প্রতিষ্ঠান · Known employers
  </p>
  <!-- Two identical runs side by side, the strip slides by exactly one run, so the loop has
       no seam. The second run is decorative duplication and is hidden from assistive tech. -->
  <div class="marquee-mask overflow-hidden">
    <div class="marquee-track flex w-max gap-3">
      {#each [0, 1] as run (run)}
        <ul class="flex shrink-0 gap-3" aria-hidden={run === 1 ? 'true' : undefined}>
          {#each COMPANIES as company (company)}
            <li>
              <a
                href={`${resolve('/jobs')}?q=${encodeURIComponent(company)}`}
                tabindex={run === 1 ? -1 : undefined}
                class="flex items-center gap-2 rounded-full border border-border px-4 py-2 text-sm transition-colors hover:bg-secondary"
              >
                <EntityLogo name={company} src={companyLogoUrl(company) ?? undefined} shape="square" size="sm" />
                {company}
              </a>
            </li>
          {/each}
        </ul>
      {/each}
    </div>
  </div>
</section>

{#if jobs.length > 0}
  <!-- The feed itself, on the first screens: a visitor who does not want to type sees
       jobs at once. Server-rendered, so it needs no script. -->
  <section class="border-t border-border py-10" aria-labelledby="latest-jobs">
    <h2 id="latest-jobs" lang="bn" class="text-xl font-semibold">সর্বশেষ চাকরি · Latest jobs</h2>
    <ul class="mt-5 flex flex-col gap-2">
      {#each jobs as job (job.public_slug)}
        <li><JobRow {job} dimViewed={false} /></li>
      {/each}
    </ul>
    <div class="mt-6 flex justify-center">
      <Button href={`${resolve('/jobs')}?countries=bd`} variant="cta" size="md" class="group">
        আরও চাকরি দেখুন · Browse more jobs
        <ArrowRight class="size-4 transition-transform group-hover:translate-x-1" />
      </Button>
    </div>
  </section>
{/if}

<!-- The two places Chakri.site runs that are not a web page. Side by side because they
     are the same offer twice — the catalogue where you already work — and stacking
     them would make the second read as an afterthought. Each card carries its own
     evidence: the CLI its install line, the extension what the panel actually does. -->
<section class="border-t border-border py-12 sm:py-16">
  <SectionLabel as="h2" text="take it with you" />
  <!-- `grid-cols-1` is load-bearing, not the default written out: with no column template
       the single track below `lg` is `auto`, which sizes to its widest content — the
       install line in the `pre`, which does not wrap. That took the track to 416px on a
       390px phone and gave the whole page a horizontal scrollbar. Tailwind's `grid-cols-*`
       are `repeat(N, minmax(0, 1fr))` for exactly this, and the `pre` scrolls itself. -->
  <div class="mt-8 grid grid-cols-1 gap-6 lg:grid-cols-2">
    <div class="flex flex-col gap-5 rounded-xl border border-border p-6 sm:p-8">
      <h3 class="text-2xl font-semibold tracking-tight">Search and track from your AI assistant.</h3>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Add Chakri.site to your assistant and ask for jobs in plain words.
      </p>
      <div class="[zoom:0.8]"><ChatExample /></div>
      <McpSetup iconsOnly />

      <div class="mt-auto flex flex-wrap items-center justify-end gap-3">
        <Button href={resolve('/mcp')} variant="cta" size="md" class="group">
          Connect your assistant
          <ArrowRight class="size-4 transition-transform group-hover:translate-x-1" />
        </Button>
        <Button href={resolve('/cli')} variant="ghost" size="md">CLI docs</Button>
      </div>
    </div>

  </div>
</section>

<!-- Seeded empty and applied by navigating: see `searchWithFilters`. `savedSearches`
     is off — that tab manages the alerts a signed-in visitor saved from a list, and
     this modal has no list behind it. `counts` seeds the controls before the first
     staged fetch answers; `stagedCounts` is what keeps them right, and what gives the
     dynamic facets any options at all. -->
<FilterModal
  seed={filtersFromParams(new URLSearchParams('countries=bd'))}
  {counts}
  {stagedCounts}
  {previewCount}
  open={filtersOpen}
  onClose={() => (filtersOpen = false)}
  applyLabel="চাকরি খুঁজুন · Search jobs"
  onApply={searchWithFilters}
/>

<style>
  .marquee-track {
    animation: marquee 40s linear infinite;
  }
  .marquee-track:hover {
    animation-play-state: paused;
  }
  .marquee-mask {
    mask-image: linear-gradient(to right, transparent, black 8%, black 92%, transparent);
  }
  @keyframes marquee {
    to {
      transform: translateX(-50%);
    }
  }
  /* No motion: show a static, scrollable row instead of a sliding one. */
  @media (prefers-reduced-motion: reduce) {
    .marquee-track {
      animation: none;
    }
    .marquee-mask {
      overflow-x: auto;
    }
  }
</style>
