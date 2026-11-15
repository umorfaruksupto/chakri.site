<script lang="ts">
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { reopen } from '#lib/consent.svelte.js';
  import { SOCIAL_LINKS } from '#lib/socialLinks.js';
  import { ProviderIcon } from '#lib/ui/index.js';

  // Grouped navigation over existing routes only — kept deliberately small so the
  // footer stays uncluttered. Internal links go through resolve() (base-path safe),
  // mirroring the header.
  const groups = [
    {
      title: 'Product',
      links: [
        { label: 'চাকরি', href: resolve('/jobs') },
        { label: 'প্রতিষ্ঠান', href: resolve('/companies') },
        { label: 'পেশা অনুযায়ী চাকরি', href: resolve('/roles') },
        { label: 'Exam syllabi', href: resolve('/syllabi') },
        { label: 'Collections', href: resolve('/collections') },
      ],
    },
    {
      title: 'Resources',
      links: [
        { label: 'How it works', href: resolve('/how-it-works') },
        { label: 'Blog', href: resolve('/blog') },
        { label: 'Insights', href: resolve('/insights') },
        { label: 'API docs', href: resolve('/docs/api') },
      ],
    },
    {
      title: 'Company',
      links: [
        { label: 'About', href: resolve('/about') },
        { label: 'চাকরির উৎস', href: resolve('/sources') },
        { label: 'Support', href: resolve('/support') },
        { label: 'Privacy', href: resolve('/privacy') },
        { label: 'Terms', href: resolve('/terms') },
        { label: 'Job removal', href: resolve('/job-removal') },
      ],
    },
  ];

  // Remaining social links are shared with the /signin brand panel.

  // A strip below the groups rather than another column. It lists the professions with
  // the most open postings right now, read from the live catalogue by the root layout
  // (see #lib/server/popularRoles) — never a hand-kept list.
  const popular = $derived(page.data.popular ?? []);

  const year = new Date().getFullYear();

  // Compact: the account shell (/my/*) is an app-like surface with its own sidebar
  // nav, so the link columns, the popular-professions strip
  // below are marketing chrome that doesn't belong there — only the
  // bottom bar (copyright, cookie settings, remaining social links, open-source note) still
  // applies. Full-bleed account routes (/my/assistant/*, /tailor/*) render no
  // footer at all, compact or otherwise — see routes/+layout.svelte's hideFooter.
  let { compact = false }: { compact?: boolean } = $props();
</script>

<footer class="border-t border-border">
  {#if !compact}
    <div class="mx-auto max-w-6xl px-4 py-8 sm:py-12">
      <div class="grid grid-cols-2 gap-x-6 gap-y-7 sm:grid-cols-3 sm:gap-6">
        <!-- Navigation groups. Each is a named landmark (aria-label) so screen readers
             get a title without adding headings to the page outline. -->
        {#each groups as group (group.title)}
          <nav class="flex flex-col gap-3" aria-label={group.title}>
            <p class="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              {group.title}
            </p>
            <ul class="flex flex-col gap-2">
              {#each group.links as link (link.href)}
                <li>
                  <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- internal route already passed through resolve() when building `groups`; the linter can't trace it via the variable -->
                  <a href={link.href}
                    class="text-sm text-muted-foreground transition-colors hover:text-foreground"
                  >
                    {link.label}
                  </a>
                </li>
              {/each}
            </ul>
          </nav>
        {/each}
      </div>

      <!-- Popular collections. Real <a href> in the server-rendered HTML: crawlers
           discover links by parsing markup, and these landing pages had none from the
           homepage at all. -->
      <nav class="mt-8 border-t border-border pt-6" aria-label="Popular professions" hidden={popular.length === 0}>
        <p class="text-xs font-medium uppercase tracking-wider text-muted-foreground">Popular</p>
        <ul class="mt-3 flex flex-wrap gap-x-4 gap-y-2">
          {#each popular as role (role.slug)}
            <li>
              <a href={resolve('/roles/[category]', { category: role.slug })}
                class="text-sm text-muted-foreground transition-colors hover:text-foreground"
              >
                {role.label}
              </a>
            </li>
          {/each}
        </ul>
      </nav>
    </div>
  {/if}

  <!-- Bottom bar: copyright + remaining social links on the left, open-source note on the
       right. Split off by its own top border only when it follows the link
       groups above — compact, the footer's own top border already does that job. -->
  <div class={compact ? undefined : 'border-t border-border'}>
    <div
      class="mx-auto flex max-w-6xl flex-col gap-3 px-4 py-4 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:gap-1"
    >
      <div class="flex items-center gap-4">
        <p>© {year}</p>
        <!-- Re-opens the consent banner so a prior cookie choice can be changed —
             withdrawal as easy as granting (GDPR). -->
        <button
          type="button"
          onclick={reopen}
          class="text-muted-foreground transition-colors hover:text-foreground"
        >
          Cookie settings
        </button>
        <div class="flex items-center gap-3">
          {#each SOCIAL_LINKS as social (social.provider)}
            <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external profile URL opened in a new tab; not an internal route -->
            <a href={social.href}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={social.label}
              class="text-muted-foreground transition-colors hover:text-foreground"
            >
              <ProviderIcon provider={social.provider} />
            </a>
          {/each}
        </div>
      </div>
      <p>Free &amp; open-source.</p>
    </div>
  </div>
</footer>
