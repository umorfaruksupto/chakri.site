<script lang="ts">
  import { api } from '#lib/api.js';
  import type { AdPlacement, ServedAd } from '#lib/types.js';

  // One ad placement on a job page (internal/engage/ads). It asks for an ad only once the
  // slot is actually on screen. A copy that is display:none (the page renders some content
  // for both layouts) never intersects, so it never fetches and never counts an impression.
  //
  // Everything is rendered as text. The destination is not in the payload: the link is
  // /api/v1/ads/:id/click, which counts the click and redirects to the stored URL.
  let { placement, slug }: { placement: AdPlacement; slug: string } = $props();

  let el: HTMLDivElement | undefined = $state();
  let ad = $state<ServedAd | null>(null);

  $effect(() => {
    const currentSlug = slug;
    const currentPlacement = placement;
    ad = null;
    if (!el || typeof IntersectionObserver === 'undefined') return;

    let cancelled = false;
    const observer = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      observer.disconnect();
      api
        .serveAd(currentPlacement, currentSlug)
        .then((served) => {
          if (!cancelled) ad = served;
        })
        .catch(() => {
          // An ad that cannot load leaves the slot empty; it must never break the page.
        });
    });
    observer.observe(el);
    return () => {
      cancelled = true;
      observer.disconnect();
    };
  });
</script>

<div bind:this={el} data-ad-placement={placement}>
  {#if ad}
    <aside aria-label="Sponsored" class="my-4 rounded-lg border border-border bg-card p-4">
      <p class="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">Sponsored · {ad.sponsor}</p>
      <p class="mt-1 text-sm font-semibold">{ad.headline}</p>
      {#if ad.body}
        <p class="mt-1 text-sm text-muted-foreground">{ad.body}</p>
      {/if}
      <!-- eslint-disable svelte/no-navigation-without-resolve -- an API redirect URL, not a route -->
      <a
        class="mt-3 inline-flex rounded-md bg-primary px-3 py-1.5 text-sm font-medium text-primary-foreground hover:opacity-90"
        href={ad.click_path}
        target="_blank"
        rel="sponsored nofollow noopener noreferrer"
      >
        {ad.cta_label}
      </a>
      <!-- eslint-enable svelte/no-navigation-without-resolve -->
    </aside>
  {/if}
</div>
