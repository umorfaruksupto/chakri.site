<script lang="ts">
  import { resolve } from '$app/paths';
  import { BookOpen, ArrowUpRight } from '@lucide/svelte';
  import type { Job } from '#lib/types.js';
  import { matchJobSyllabi } from '#lib/syllabi.js';

  let { job }: { job: Job } = $props();
  const matches = $derived(matchJobSyllabi(job));
</script>

<section class="rounded-xl border border-border bg-muted/20 p-4 sm:p-5" aria-label="Exam syllabus">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h2 class="flex items-center gap-2 text-base font-semibold"><BookOpen class="size-4 text-primary" aria-hidden="true" /> Exam syllabus</h2>
    <a href={resolve('/syllabi')} class="text-sm font-medium text-primary hover:underline">Browse all syllabi</a>
  </div>
  {#if matches.length}
    <ul class="mt-4 grid gap-3">
      {#each matches as match (match.syllabus.slug)}
        <li class="rounded-lg border border-border bg-background p-3">
          <div class="mb-1 text-xs font-medium text-muted-foreground">{match.relation} · {match.syllabus.stage}</div>
          <a class="inline-flex items-center gap-1 font-semibold text-primary hover:underline" href={resolve('/syllabi/[slug]', { slug: match.syllabus.slug })}>
            {match.syllabus.title}<ArrowUpRight class="size-4 shrink-0" aria-hidden="true" />
          </a>
          <p class="mt-1 text-sm text-muted-foreground">{match.reason}</p>
          <p class="mt-2 text-xs text-muted-foreground">{match.syllabus.edition} · {match.syllabus.pageCount} pages</p>
        </li>
      {/each}
    </ul>
    <p class="mt-3 text-xs text-muted-foreground">Read the official PDF and the job circular together. The recruitment notice takes priority if requirements differ.</p>
  {:else}
    <p class="mt-2 text-sm text-muted-foreground">We haven’t matched an official syllabus to this job yet. Check the employer’s circular for its selection process.</p>
  {/if}
</section>
