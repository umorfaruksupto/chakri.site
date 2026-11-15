<script lang="ts">
  // A posting's description laid out as headed sections (key facts, what you will do, what you
  // need, benefits, how to apply) by internal/ai/descstructure, which only restructures what the
  // posting says. Everything is rendered as TEXT, never as HTML: the model's output is not
  // trusted markup, and Svelte escapes it. The only elements built from the text are links, and
  // only for an https URL or an email address that the server already proved occurs in the
  // posting (descstructure.Validate).
  //
  // Headings are in the posting's own language, and the section order is the order the server
  // stored. `lang` marks the block as a foreign-language subtree of an English page, as
  // JobDescription does.
  import type { DescriptionSection } from '#lib/descriptionStructured.js';

  let { sections, lang }: { sections: DescriptionSection[]; lang?: string } = $props();

  type Part = { text: string; href?: string };

  const LINK = /(https?:\/\/[^\s<>"')\]]+|[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.\p{L}{2,})/gu;

  /** Splits a line into plain text and tappable links (web address or email). */
  function parts(text: string): Part[] {
    const out: Part[] = [];
    let last = 0;
    for (const m of text.matchAll(LINK)) {
      const raw = m[0];
      const url = raw.replace(/[.,;:]+$/, '');
      if (m.index > last) out.push({ text: text.slice(last, m.index) });
      out.push({ text: url, href: url.includes('@') && !url.startsWith('http') ? `mailto:${url}` : url });
      last = m.index + url.length;
    }
    if (last < text.length) out.push({ text: text.slice(last) });
    return out;
  }
</script>

{#snippet line(text: string)}
  {#each parts(text) as p, i (i)}
    {#if p.href}
      <a
        href={p.href}
        class="font-medium text-brand-ring underline underline-offset-2 wrap-anywhere"
        target={p.href.startsWith('http') ? '_blank' : undefined}
        rel="noopener noreferrer nofollow">{p.text}</a>
    {:else}{p.text}{/if}
  {/each}
{/snippet}

<div class="structured-description space-y-5 text-sm leading-relaxed" {lang}>
  {#each sections as section, i (i)}
    {@const facts = section.kind === 'key_facts'}
    {@const apply = section.kind === 'how_to_apply'}
    <section
      data-kind={section.kind}
      class={facts || apply ? 'rounded-lg border border-border bg-muted/40 p-4' : undefined}
    >
      <!-- h3: the block sits under the host page's own h1 and the "Job details" h2. -->
      <h3 class="mb-2 text-base font-semibold">{section.heading}</h3>
      {#each section.paragraphs as paragraph, p (p)}
        <p class="mb-2 whitespace-pre-line wrap-anywhere">{@render line(paragraph)}</p>
      {/each}
      {#if section.bullets.length > 0}
        <ul class={facts ? 'space-y-1.5' : 'list-disc space-y-1 pl-5'}>
          {#each section.bullets as bullet, b (b)}
            <li class="wrap-anywhere">{@render line(bullet)}</li>
          {/each}
        </ul>
      {/if}
    </section>
  {/each}
</div>
