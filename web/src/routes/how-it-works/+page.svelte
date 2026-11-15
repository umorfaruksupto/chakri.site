<script lang="ts">
  import { page } from '$app/state';
  import Seo from '#lib/components/Seo.svelte';
  import HowItWorksLandingView from '#lib/components/HowItWorksLandingView.svelte';
  import { breadcrumbJsonLd, faqPageJsonLd, jsonLdScript } from '#lib/seo.js';
  import { PIPELINE_FAQ } from '#lib/pipelineFaq.js';
  import type { PageData } from './$types';

  const { data }: { data: PageData } = $props();

  const origin = $derived(page.url.origin);
  const canonical = $derived(`${origin}/how-it-works`);
  const jsonLd = $derived(
    jsonLdScript([
      faqPageJsonLd(PIPELINE_FAQ),
      breadcrumbJsonLd([
        { name: 'Chakri.site', url: `${origin}/` },
        { name: 'How it works', url: canonical },
      ]),
    ])
  );
</script>

<Seo
  title="How Chakri.site works — Bangladesh job circulars to your search | Chakri.site"
  description="How a Bangladesh job circular becomes searchable on Chakri.site: collected from employers and public bodies, tagged with Bangladesh dictionaries, checked for duplicates and rebuilt into the live search index, plus exam syllabi and ChatGPT and Claude access."
  {canonical}
/>

<svelte:head>
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- non-executable JSON-LD built by jsonLdScript, which escapes `<`; raw injection is the only way to emit a structured-data <script> -->
  {@html jsonLd}
</svelte:head>

<div class="mx-auto w-full max-w-6xl px-4 py-6">
  <HowItWorksLandingView scale={data.scale} />
</div>
