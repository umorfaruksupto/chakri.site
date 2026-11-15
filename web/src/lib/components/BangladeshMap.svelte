<script lang="ts">
  import { resolve } from '$app/paths';
  import MAP from '#lib/data/bangladeshMap.json';

  // The eight divisions drawn from their real outlines (scripts/build-bd-map.mjs), shaded by
  // their open jobs. `counts` maps a division collection slug to that count, or null when it
  // could not be fetched — an unknown count is drawn unshaded, never as zero.
  //
  // Two modes. Without `onselect` each division is a link to its collection (the collections
  // index). With it each division is a button that reports its slug, so the /map page can
  // search within the chosen one. `size="full"` draws the map at the full height of its column.
  let {
    counts,
    selected = null,
    onselect,
    size = 'compact',
  }: {
    counts: Record<string, number | null>;
    selected?: string | null;
    onselect?: (slug: string) => void;
    size?: 'compact' | 'full';
  } = $props();

  const [vx, vy, vw, vh] = MAP.viewBox;
  const max = $derived(Math.max(1, ...Object.values(counts).map((n) => n ?? 0)));
  const fmt = (n: number | null | undefined) => (n == null ? '' : n.toLocaleString('en'));
  // 0.15 floor so a division with few jobs is still visibly a link.
  const shade = (n: number | null | undefined) => (n == null ? 0.08 : 0.15 + 0.7 * (n / max));
  const label = (name: string, slug: string) =>
    `${name}${counts[slug] != null ? `, ${fmt(counts[slug])} jobs` : ''}`;
</script>

<figure class="mb-8 rounded-xl border border-border bg-background p-4 sm:p-6">
  <figcaption class="mb-3">
    <h2 class="text-lg font-semibold tracking-tight">বিভাগ অনুযায়ী চাকরি · Jobs by division</h2>
    <p class="text-sm text-muted-foreground">কোনো বিভাগে ক্লিক করে সেখানকার চাকরি দেখুন।</p>
  </figcaption>
  <svg
    viewBox="{vx} {vy} {vw} {vh}"
    class={['mx-auto block w-full', size === 'full' ? 'max-h-[44rem]' : 'max-h-[28rem]']}
    role="group"
    aria-label="Map of Bangladesh by division"
  >
    {#each MAP.divisions as div (div.slug)}
      {#snippet shape()}
        <path
          d={div.d}
          class={[
            'fill-brand transition-[fill-opacity] group-hover:stroke-foreground group-focus-visible:stroke-foreground',
            selected === div.slug ? 'stroke-foreground' : 'stroke-background',
          ]}
          fill-opacity={selected && selected !== div.slug ? shade(counts[div.slug]) * 0.5 : shade(counts[div.slug])}
          stroke-width={selected === div.slug ? 3 : 1.5}
          stroke-linejoin="round"
          vector-effect="non-scaling-stroke"
        />
        <text x={div.cx} y={div.cy} text-anchor="middle" class="pointer-events-none fill-foreground text-[11px] font-medium">{div.name}</text>
        {#if counts[div.slug] != null}
          <text x={div.cx} y={div.cy + 12} text-anchor="middle" class="pointer-events-none fill-muted-foreground text-[10px]">{fmt(counts[div.slug])}</text>
        {/if}
      {/snippet}
      {#if onselect}
        <g
          role="button"
          tabindex="0"
          aria-pressed={selected === div.slug}
          aria-label={label(div.name, div.slug)}
          class="group cursor-pointer outline-none"
          onclick={() => onselect(div.slug)}
          onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onselect(div.slug))}
        >
          {@render shape()}
        </g>
      {:else}
        <a href={resolve('/collections/[slug]', { slug: div.slug })} aria-label={label(div.name, div.slug)} class="group outline-none">
          {@render shape()}
        </a>
      {/if}
    {/each}
  </svg>
</figure>
