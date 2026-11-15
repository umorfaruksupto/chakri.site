<script lang="ts">
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { ArrowUpRight, BookOpen, FileText, Search } from '@lucide/svelte';
  import Seo from '#lib/components/Seo.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
</script>

<Seo title="Job exam syllabi — Chakri.site" description="Find official Bangladesh recruitment syllabi, exam editions and original PDFs for BCS, NTRCA, primary teaching and judicial service." canonical={`${page.url.origin}/syllabi`} robots={data.query || data.family ? 'noindex,follow' : undefined} />

<div class="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6 sm:py-12">
  <header class="grid gap-6 border-b border-border pb-8 md:grid-cols-[1fr_auto] md:items-end">
    <div class="max-w-2xl">
      <p class="mb-3 flex items-center gap-2 text-sm font-semibold text-primary"><BookOpen class="size-4" aria-hidden="true" /> THE EXAM LIBRARY</p>
      <h1 class="text-3xl font-bold tracking-tight sm:text-4xl">Your next job. A clearer study plan.</h1>
      <p class="mt-4 text-base leading-relaxed text-muted-foreground">Find your exam syllabus, check the edition, and read the original document in one place. Relevant job pages link directly to these resources.</p>
    </div>
    <div class="flex gap-8 text-sm text-muted-foreground">
      <div><strong class="block text-3xl font-semibold text-foreground">{data.total}</strong>official documents</div>
      <div><strong class="block text-3xl font-semibold text-foreground">{data.pages}</strong>pages collected</div>
    </div>
  </header>

  <form method="GET" action={resolve('/syllabi')} class="my-7 flex flex-col gap-3 rounded-xl border border-border bg-muted/25 p-4 sm:flex-row sm:items-end" role="search" aria-label="Find a syllabus">
    <div class="flex-1"><label for="syllabus-query" class="mb-1.5 block text-sm font-medium">Exam, subject or any phrase in the syllabus</label><input id="syllabus-query" name="q" value={data.query} maxlength="200" placeholder="BCS, বিসিএস, mathematics, assistant judge…" class="h-11 w-full rounded-lg border border-input bg-background px-3 text-sm" /></div>
    <div><label for="syllabus-family" class="mb-1.5 block text-sm font-medium">Exam family</label><select id="syllabus-family" name="family" value={data.family} class="h-11 w-full rounded-lg border border-input bg-background px-3 text-sm sm:w-48"><option value="">All exams</option>{#each data.families as family (family)}<option value={family}>{family}</option>{/each}</select></div>
    <button type="submit" class="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-primary px-5 text-sm font-semibold text-primary-foreground hover:opacity-90"><Search class="size-4" aria-hidden="true" />Search</button>
  </form>

  <div class="mb-4 flex items-center justify-between gap-3"><h2 class="text-lg font-semibold">Official documents</h2><span class="text-sm text-muted-foreground">{data.entries.length} results</span></div>
  <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
    {#each data.entries as syllabus (syllabus.slug)}
      <article class="flex flex-col rounded-xl border border-border bg-card p-5 transition-colors hover:border-primary/40">
        <div class="mb-4 flex items-center justify-between gap-2"><span class="rounded-md bg-primary/10 px-2 py-1 text-xs font-semibold text-primary">{syllabus.family}</span><span class="text-xs text-muted-foreground">{syllabus.kind === 'historical' ? 'Historical edition' : syllabus.stage}</span></div>
        <h3 class="text-lg font-semibold leading-snug"><a href={resolve('/syllabi/[slug]', { slug: syllabus.slug })} class="hover:text-primary">{syllabus.title}</a></h3>
        <p class="mt-2 text-xs font-medium text-muted-foreground">{syllabus.edition}</p>
        <p class="mt-3 flex-1 text-sm leading-relaxed text-muted-foreground">{syllabus.summary}</p>
        {#if syllabus.textMatch}
          <div class="mt-4 rounded-lg bg-muted/40 p-3 text-xs">
            <p class="font-semibold">Found on {syllabus.textMatch.pages} {syllabus.textMatch.pages === 1 ? 'page' : 'pages'}</p>
            <ul class="mt-2 space-y-2">
              {#each syllabus.textMatch.hits as hit (hit.page)}
                <li><!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- resolve() path plus the page and query -->
                  <a href={`${resolve('/syllabi/[slug]', { slug: syllabus.slug })}?page=${hit.page}&q=${encodeURIComponent(data.query)}`} class="font-medium text-primary hover:underline">Page {hit.page}</a>
                  <span class="line-clamp-2 text-muted-foreground"> — {hit.snippet}</span></li>
              {/each}
            </ul>
          </div>
        {/if}
        <div class="mt-5 flex items-center justify-between gap-3 border-t border-border pt-4 text-sm"><span class="flex items-center gap-1.5 text-muted-foreground"><FileText class="size-4" aria-hidden="true" />{syllabus.pageCount} pages</span><a href={resolve('/syllabi/[slug]', { slug: syllabus.slug })} class="inline-flex items-center gap-1 font-semibold text-primary">Read syllabus<ArrowUpRight class="size-4" aria-hidden="true" /></a></div>
      </article>
    {:else}
      <div class="rounded-xl border border-dashed border-border p-8 md:col-span-2 xl:col-span-3"><h3 class="font-semibold">No syllabus found</h3><p class="mt-2 text-sm text-muted-foreground">Try an exam name or a broader subject. We may not yet have a document for this role.</p><a class="mt-3 inline-block text-sm text-primary hover:underline" href={resolve('/syllabi')}>Clear filters</a></div>
    {/each}
  </div>

  <section class="mt-10 rounded-xl border border-border bg-muted/20 p-5 sm:p-6" aria-label="Coverage and other references">
    <h2 class="text-lg font-semibold">A source for your preparation, with clear limits</h2>
    <p class="mt-2 max-w-3xl text-sm leading-relaxed text-muted-foreground">Bank and private-employer exams often have their own selection processes. We don’t yet have official syllabus documents for those roles. Historical editions and recruitment rules are labelled separately, and the latest exam circular always takes priority.</p>
    <details class="mt-5"><summary class="cursor-pointer text-sm font-semibold">Other syllabus references</summary><p class="my-3 text-sm text-muted-foreground">These links open the publishers’ websites. Their content is not hosted here.</p><ul class="grid gap-2 text-sm sm:grid-cols-2">
      {#each data.references as reference (reference.id)}
        <li><!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external publisher URL from the reviewed source manifest -->
        <a href={reference.url} target="_blank" rel="noopener noreferrer" class="text-primary hover:underline">{reference.title}<span class="sr-only"> (opens in a new tab)</span></a></li>
      {/each}
    </ul></details>
  </section>
</div>
