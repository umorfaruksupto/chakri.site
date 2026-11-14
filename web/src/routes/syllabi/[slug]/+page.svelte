<script lang="ts">
  import { asset, resolve } from '$app/paths';
  import { page } from '$app/state';
  import { ArrowLeft, Download, ExternalLink, FileText } from '@lucide/svelte';
  import Seo from '#lib/components/Seo.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let showPdf = $state(true);
  const syllabus = $derived(data.syllabus);
  const current = $derived(data.content.page);
  const pdfUrl = $derived(asset(syllabus.pdfPath.slice(1) as Parameters<typeof asset>[0]));
  const pageHref = (number: number) => `${resolve('/syllabi/[slug]', { slug: syllabus.slug })}?${new URLSearchParams({ page: String(number), ...(data.query ? { q: data.query } : {}) })}`;
</script>

<Seo title={`${syllabus.title} — Chakri.site`} description={syllabus.summary} canonical={`${page.url.origin}${resolve('/syllabi/[slug]', { slug: syllabus.slug })}`} robots={data.query ? 'noindex,follow' : undefined} />

<div class="mx-auto w-full max-w-5xl px-4 py-8 sm:px-6 sm:py-12">
  <a href={resolve('/syllabi')} class="mb-6 inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-primary"><ArrowLeft class="size-4" aria-hidden="true" />All syllabi</a>
  <header class="border-b border-border pb-7">
    <div class="mb-3 flex flex-wrap items-center gap-2 text-xs font-semibold"><span class="rounded-md bg-primary/10 px-2 py-1 text-primary">{syllabus.family}</span><span class="text-muted-foreground">{syllabus.stage}</span>{#if syllabus.kind === 'historical'}<span class="rounded-md bg-muted px-2 py-1">Historical edition</span>{/if}</div>
    <h1 class="max-w-3xl text-3xl font-bold tracking-tight sm:text-4xl">{syllabus.title}</h1>
    <p class="mt-3 text-sm font-medium text-muted-foreground">{syllabus.edition} · {syllabus.pageCount} pages</p>
    <p class="mt-4 max-w-3xl leading-relaxed text-muted-foreground">{syllabus.summary}</p>
    <div class="mt-6 flex flex-wrap gap-3">
      <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- generated static PDF asset, not an application route -->
      <a href={pdfUrl} download class="inline-flex items-center gap-2 rounded-lg bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground"><Download class="size-4" aria-hidden="true" />Download official PDF</a>
      <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external issuing authority URL -->
      <a href={syllabus.sourceUrl} target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-2 rounded-lg border border-border px-4 py-2.5 text-sm font-medium">Publisher’s page<ExternalLink class="size-4" aria-hidden="true" /><span class="sr-only"> (opens in a new tab)</span></a>
      <a href={resolve(`/jobs?q=${encodeURIComponent(syllabus.jobQuery)}`)} class="rounded-lg border border-border px-4 py-2.5 text-sm font-medium">Search related jobs</a>
    </div>
  </header>

  <section class="my-6 rounded-xl border border-border bg-muted/25 p-4 text-sm leading-relaxed" aria-label="Edition and source notes">
    <p><strong>Published by {syllabus.publisher}.</strong> Collected {syllabus.collectedAt.slice(0, 10)}. Confirm the edition and subject against your recruitment notice before studying.</p>
    <p class="mt-2 text-muted-foreground">Text below is extracted for search and may contain mistakes.{syllabus.reviewPages ? ` ${syllabus.reviewPages} pages were flagged for text-quality review.` : ''} Use the original PDF to check marks, formulas and Bangla spelling.</p>
  </section>

  <div class="flex flex-wrap gap-2" aria-label="Subjects">{#each syllabus.subjects as subject (subject)}<span class="rounded-full border border-border px-3 py-1 text-xs text-muted-foreground">{subject}</span>{/each}</div>

  <section class="mt-8" aria-label="Read the syllabus">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3"><h2 class="flex items-center gap-2 text-xl font-semibold"><FileText class="size-5 text-primary" aria-hidden="true" />Read the document</h2><button type="button" onclick={() => showPdf = !showPdf} aria-expanded={showPdf} aria-controls="syllabus-pdf" class="rounded-lg border border-border px-3 py-2 text-sm font-medium">{showPdf ? 'Hide PDF preview' : 'Show PDF preview'}</button></div>
    {#if showPdf}
      <div id="syllabus-pdf" class="mb-6">
        <iframe src={`${pdfUrl}#page=${current.page}`} title={`Official PDF: ${syllabus.title}`} class="h-[65vh] min-h-80 w-full rounded-lg border border-border"></iframe>
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- same-origin static PDF asset -->
      <a href={`${pdfUrl}#page=${current.page}`} target="_blank" rel="noopener" class="mt-2 inline-block text-sm text-primary hover:underline">Open PDF in a new tab if the preview is unavailable</a>
      </div>
    {/if}
    <form method="GET" action={resolve('/syllabi/[slug]', { slug: syllabus.slug })} class="flex flex-col gap-2 sm:flex-row">
      <label for="document-query" class="sr-only">Search within this document</label><input id="document-query" name="q" value={data.query} maxlength="200" placeholder="Search within this document…" class="h-11 flex-1 rounded-lg border border-input bg-background px-3 text-sm" /><button type="submit" class="rounded-lg bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground">Find pages</button>
    </form>
    {#if data.query}
      <div class="mt-4 rounded-lg bg-muted/30 p-4 text-sm" aria-live="polite"><p>{data.content.results.length} matching pages for “{data.query}”. Scanned or imperfect text may not appear in search.</p><div class="mt-3 flex flex-wrap gap-2">{#each data.content.results as number (number)}
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- pageHref resolves the route before appending query parameters -->
        <a class="rounded border border-border px-2 py-1 text-primary hover:bg-muted" aria-current={number === current.page ? 'page' : undefined} href={pageHref(number)}>Page {number}</a>{/each}</div></div>
    {/if}
    <div class="mt-5 flex flex-wrap items-center justify-between gap-3">
      <p class="text-sm font-semibold">Page {current.page} of {syllabus.pageCount}</p>
      <nav class="flex items-center gap-4 text-sm" aria-label="Document pages">{#if current.page > 1}
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- pageHref resolves the route before appending query parameters -->
        <a href={pageHref(current.page - 1)} class="text-primary hover:underline">Previous</a>{/if}{#if current.page < syllabus.pageCount}
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- pageHref resolves the route before appending query parameters -->
        <a href={pageHref(current.page + 1)} class="text-primary hover:underline">Next</a>{/if}</nav>
    </div>
    {#if current.quality !== 'extracted_unverified'}<p class="mt-3 text-sm font-medium text-muted-foreground">This page needs text-quality review. Read its original PDF page for reliable content.</p>{/if}
    <details class="mt-3 rounded-xl border border-border bg-card p-4 sm:p-6"><summary class="cursor-pointer text-sm font-medium">Searchable text (unverified)</summary><pre class="mt-4 whitespace-pre-wrap break-words font-sans text-sm leading-7">{current.text || 'No searchable text could be extracted from this page. Use the PDF preview or download above.'}</pre></details>
    <form method="GET" action={resolve('/syllabi/[slug]', { slug: syllabus.slug })} class="mt-4 flex items-center gap-3 text-sm"><label for="page-number">Go to page</label><input id="page-number" name="page" type="number" min="1" max={syllabus.pageCount} value={current.page} class="w-20 rounded border border-input bg-background px-2 py-1.5" />{#if data.query}<input type="hidden" name="q" value={data.query} />{/if}<button class="rounded border border-border px-3 py-1.5" type="submit">Go</button></form>
  </section>
</div>
