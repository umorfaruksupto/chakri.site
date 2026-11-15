<script lang="ts">
  import { resolve } from '$app/paths';
  import MAP from '#lib/data/bangladeshMap.json';

  // The eight divisions drawn from their real outlines (scripts/build-bd-map.mjs), each a link
  // to its collection and shaded by its open jobs. `counts` maps a division collection slug to
  // that count, or null when it could not be fetched — an unknown count is drawn unshaded,
  // never as zero.
  let { counts }: { counts: Record<string, number | null> } = $props();

  const [vx, vy, vw, vh] = MAP.viewBox;
  const max = $derived(Math.max(1, ...Object.values(counts).map((n) => n ?? 0)));
  const fmt = (n: number | null | undefined) => (n == null ? '' : n.toLocaleString('en'));
  // 0.15 floor so a division with few jobs is still visibly a link.
  const shade = (n: number | null | undefined) => (n == null ? 0.08 : 0.15 + 0.7 * (n / max));
</script>

<figure class="mb-8 rounded-xl border border-border bg-background p-4 sm:p-6">
  <figcaption class="mb-3">
    <h2 class="text-lg font-semibold tracking-tight">বিভাগ অনুযায়ী চাকরি · Jobs by division</h2>
    <p class="text-sm text-muted-foreground">কোনো বিভাগে ক্লিক করে সেখানকার চাকরি দেখুন।</p>
  </figcaption>
  <svg viewBox="{vx} {vy} {vw} {vh}" class="mx-auto block max-h-[28rem] w-full" role="group" aria-label="Map of Bangladesh by division">
    {#each MAP.divisions as div (div.slug)}
      <a href={resolve('/collections/[slug]', { slug: div.slug })} aria-label="{div.name}{counts[div.slug] != null ? `, ${fmt(counts[div.slug])} jobs` : ''}" class="group outline-none">
        <path
          d={div.d}
          class="stroke-background fill-brand transition-[fill-opacity] group-hover:stroke-foreground group-focus-visible:stroke-foreground"
          fill-opacity={shade(counts[div.slug])}
          stroke-width="1.5"
          stroke-linejoin="round"
          vector-effect="non-scaling-stroke"
        />
        <text x={div.cx} y={div.cy} text-anchor="middle" class="pointer-events-none fill-foreground text-[11px] font-medium">{div.name}</text>
        {#if counts[div.slug] != null}
          <text x={div.cx} y={div.cy + 12} text-anchor="middle" class="pointer-events-none fill-muted-foreground text-[10px]">{fmt(counts[div.slug])}</text>
        {/if}
      </a>
    {/each}
  </svg>
</figure>
