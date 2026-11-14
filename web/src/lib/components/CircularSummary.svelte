<script lang="ts">
  import type { CircularSummary } from '#lib/generated/contracts.js';

  let { english, bangla }: { english?: CircularSummary; bangla?: CircularSummary } = $props();
  let language = $state<'en' | 'bn'>('en');
  const activeLanguage = $derived((language === 'bn' && bangla) || !english ? 'bn' : 'en');
  const summary = $derived(activeLanguage === 'bn' ? bangla : english);
  const labels = $derived(activeLanguage === 'bn'
    ? { role: 'পদের বিবরণ', requirements: 'যোগ্যতা', deadline: 'আবেদনের শেষ তারিখ', salary: 'বেতন', apply: 'আবেদনের নিয়ম' }
    : { role: 'Role', requirements: 'Requirements', deadline: 'Deadline', salary: 'Salary', apply: 'How to apply' });
</script>

<section class="flex flex-col gap-3 rounded-lg border border-border p-4" aria-label="AI summary">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h2 class="text-base font-semibold">AI summary</h2>
    <div class="flex gap-2" aria-label="Summary language">
      <button type="button" class="rounded border border-border px-3 py-1 text-sm" aria-pressed={activeLanguage === 'en'} disabled={!english} onclick={() => language = 'en'}>English</button>
      <button type="button" class="rounded border border-border px-3 py-1 text-sm" aria-pressed={activeLanguage === 'bn'} disabled={!bangla} onclick={() => language = 'bn'}>বাংলা</button>
    </div>
  </div>
  {#if summary}
    <dl class="flex flex-col gap-3 text-sm leading-relaxed" lang={activeLanguage}>
      {#if summary.role}<div><dt class="font-semibold">{labels.role}</dt><dd>{summary.role}</dd></div>{/if}
      {#if summary.requirements?.length}
        <div><dt class="font-semibold">{labels.requirements}</dt><dd><ul class="list-disc pl-5">{#each summary.requirements as requirement}<li>{requirement}</li>{/each}</ul></dd></div>
      {/if}
      {#if summary.deadline}<div><dt class="font-semibold">{labels.deadline}</dt><dd>{summary.deadline}</dd></div>{/if}
      {#if summary.salary}<div><dt class="font-semibold">{labels.salary}</dt><dd>{summary.salary}</dd></div>{/if}
      {#if summary.how_to_apply}<div><dt class="font-semibold">{labels.apply}</dt><dd>{summary.how_to_apply}</dd></div>{/if}
    </dl>
  {/if}
  <p class="text-xs text-muted-foreground">Check the original circular below for the official requirements, deadline and application instructions.</p>
</section>
