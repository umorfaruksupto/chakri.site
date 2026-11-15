<script lang="ts">
  // A posting's description laid out as headed sections (summary, responsibilities,
  // requirements, benefits, how to apply) by internal/ai/descstructure, which only
  // restructures what the posting says. Everything is rendered as TEXT, never as HTML: the
  // model's output is not trusted markup, and Svelte escapes it.
  //
  // Headings are in the posting's own language, and the section order is the order the server
  // stored — the model was told the order a reader needs. `lang` marks the block as a
  // foreign-language subtree of an English page, as JobDescription does.
  import type { DescriptionSection } from '#lib/descriptionStructured.js';

  let { sections, lang }: { sections: DescriptionSection[]; lang?: string } = $props();
</script>

<div class="structured-description space-y-5 text-sm leading-relaxed" {lang}>
  {#each sections as section, i (i)}
    <section data-kind={section.kind}>
      <!-- h3: the block sits under the host page's own h1 and the "Job details" h2. -->
      <h3 class="mb-2 text-base font-semibold">{section.heading}</h3>
      {#each section.paragraphs as paragraph, p (p)}
        <p class="mb-2 whitespace-pre-line wrap-anywhere">{paragraph}</p>
      {/each}
      {#if section.bullets.length > 0}
        <ul class="list-disc space-y-1 pl-5">
          {#each section.bullets as bullet, b (b)}
            <li class="wrap-anywhere">{bullet}</li>
          {/each}
        </ul>
      {/if}
    </section>
  {/each}
</div>
