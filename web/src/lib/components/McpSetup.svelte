<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import { MCP_PATH } from '#lib/appLinks.js';
  import { sourceLogoUrl } from '#lib/logo.js';
  import { announce } from '#lib/announce.svelte.js';
  import { EntityLogo } from '#lib/ui/index.js';

  // One hosted connection for public search and optional OAuth account access.
  let { compact = false, iconsOnly = false }: { compact?: boolean; iconsOnly?: boolean } = $props();
  const url = $derived(`${page.url.origin}${MCP_PATH}`);

  // One tile per host. `domain` is what the logo proxy resolves the mark from — by
  // name alone "Cursor" or "Grok" is ambiguous.
  type Host = {
    id: string;
    label: string;
    domain: string;
    // Our own copy of the mark, where the logo proxy resolves the wrong one: for Grok it
    // returns xAI's wordmark rather than Grok Bot's round mark.
    logo?: string;
    // A black-on-transparent mark, inverted on the dark theme where it would vanish.
    mono?: boolean;
    steps: string[];
    file?: string;
    snippet?: (url: string) => string;
  };
  const hosts: Host[] = [
    {
      id: 'claude',
      label: 'Claude',
      domain: 'claude.ai',
      steps: [
        'Open Settings, then Connectors.',
        'Choose Add custom connector.',
        'Name it Chakri.site, paste the address, and choose Add.',
        'Start a new chat, turn the Chakri.site connector on, and ask a job question.',
        'Claude phone and desktop apps: add it once on claude.ai in a browser. It then syncs to the mobile and desktop apps on the same account.',
      ],
    },
    {
      id: 'chatgpt',
      label: 'ChatGPT',
      domain: 'chatgpt.com',
      mono: true,
      steps: [
        'Custom connections require your ChatGPT workspace to allow adding MCP servers and using the tools you need.',
        'Open Plugins and choose Add, then Add custom MCP server.',
        'Name it Chakri.site and paste the address.',
        'Choose OAuth or no authentication, then connect with or without an account.',
        'In a new chat, pick Chakri.site from the + menu and ask a job question.',
        'On the ChatGPT phone app and desktop app: add it once on chatgpt.com in a browser. The same connection then appears in the mobile and desktop apps — sign in to Chakri.site there if it asks.',
      ],
    },
    {
      id: 'grok',
      label: 'Grok Bot',
      domain: 'grok.com',
      logo: '/brands/grok.png',
      mono: true,
      steps: [
        'Open Connect apps in the sidebar.',
        'Add a custom app, name it Chakri.site, and paste the address.',
        'If Grok Bot asks you to authorize, finish the sign-in in your browser.',
        'In a chat, type @ and pick Chakri.site, then ask a job question.',
      ],
    },
    {
      id: 'claude-code',
      label: 'Claude Code',
      domain: 'claude.ai',
      logo: '/brands/claude-code.svg',
      steps: ['Run this once in your terminal, then ask Claude Code a job question.'],
      snippet: (u) => `claude mcp add --transport http chakri-site ${u}`,
    },
    {
      id: 'codex',
      label: 'Codex',
      domain: 'openai.com',
      logo: '/brands/codex.svg',
      mono: true,
      steps: [
        'Run the command below in your terminal to add Chakri.site to Codex.',
        'Run codex mcp list to verify the server is configured, then start a new Codex session and ask a job question.',
      ],
      snippet: (u) => `codex mcp add chakri-site --url ${u}`,
    },
    {
      // Gemini's own web app has no way to add an MCP server; its CLI does.
      id: 'gemini-cli',
      label: 'Gemini CLI',
      domain: 'gemini.google.com',
      steps: ['Run this once in your terminal, then ask Gemini CLI a job question.'],
      snippet: (u) => `gemini mcp add --transport http chakri-site ${u}`,
    },
    {
      id: 'cursor',
      label: 'Cursor',
      domain: 'cursor.com',
      steps: ['Add this to your MCP config, then ask the agent a job question.'],
      file: '~/.cursor/mcp.json',
      snippet: (u) => `{
  "mcpServers": {
  "chakri-site": { "url": "${u}" }
  }
}`,
    },
  ];
  // A link from elsewhere (the homepage icons) names the host to open on; anything unknown falls back to Claude.
  const requestedHost = page.url.searchParams.get('host');
  let host = $state(hosts.find((h) => h.id === requestedHost)?.id ?? 'claude');
  const selected = $derived(hosts.find((h) => h.id === host));

  // One copy confirmation at a time, keyed by the text that was copied.
  let copied = $state<string | null>(null);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
      announce('Copied to the clipboard');
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => (copied = null), 1600);
    } catch {
      // Clipboard can be blocked (no permission / insecure context) — the text is
      // plainly visible to select by hand, so a failed copy needs no fallback.
    }
  }
</script>

{#snippet copyButton(text: string, label: string)}
  <button
    type="button"
    onclick={() => copy(text)}
    aria-label={copied === text ? `Copied ${label}` : `Copy ${label}`}
    class="shrink-0 rounded-md border border-border px-2 py-0.5 font-sans text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
  >
    {copied === text ? 'copied ✓' : 'copy'}
  </button>
{/snippet}

{#if iconsOnly}
  <!-- Just the marks, each a way into the full setup on /mcp. -->
  <nav class="flex gap-5 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden" aria-label="Assistants">
    {#each hosts as h (h.id)}
      <!-- eslint-disable svelte/no-navigation-without-resolve -- resolve() path plus the host query -->
      <a
        href={`${resolve('/mcp')}?host=${h.id}`}
        class="flex shrink-0 items-center gap-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <EntityLogo
          name={h.label}
          src={h.logo ?? sourceLogoUrl(h.label, h.domain) ?? undefined}
          size="xs"
          shape="square"
          class={h.mono ? 'dark:invert' : undefined}
        />
        {h.label}
      </a>
      <!-- eslint-enable svelte/no-navigation-without-resolve -->
    {/each}
  </nav>
{:else}
<!-- Setup: one address, with instructions for each assistant. Every host's panel stays in the
     HTML, `hidden` when unselected, so crawlers and agents read all of them. -->
<section class={compact ? '' : 'rounded-2xl border border-border bg-secondary/20 p-5 sm:p-8'}>
  <div class={['flex flex-wrap items-end justify-between gap-3', compact && 'min-h-14']}>
    <h2 class="text-sm text-muted-foreground">Pick your assistant</h2>
  </div>
  <div
    class="mt-4 flex gap-1 overflow-x-auto p-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
    role="group"
    aria-label="Assistant"
  >
    {#each hosts as h (h.id)}
      <button
        type="button"
        aria-pressed={host === h.id}
        onclick={() => (host = h.id)}
        class={[
          'flex shrink-0 items-center gap-2 rounded-full border px-4 py-2 text-sm font-medium transition-colors',
          host === h.id
            ? 'border-border bg-background text-foreground shadow-sm'
            : 'border-transparent text-muted-foreground hover:text-foreground',
        ]}
      >
        <EntityLogo
          name={h.label}
          src={h.logo ?? sourceLogoUrl(h.label, h.domain) ?? undefined}
          size="xs"
          shape="square"
          class={h.mono ? 'dark:invert' : undefined}
        />
        {h.label}
      </button>
    {/each}
  </div>

  {#each hosts as h (h.id)}
    <div hidden={h.id !== host} class={compact ? 'mt-6' : 'mt-8'}>
      <div class="flex flex-wrap items-start justify-between gap-4">
        <h3 class={['font-semibold tracking-tight', compact ? 'text-base' : 'text-xl']}>Add it to {h.label}</h3>
      </div>

      <div class="max-w-2xl">
      <p class="mt-4 text-sm leading-relaxed text-muted-foreground">
        One connection for jobs, employers, salaries, exam syllabi and your own account. Signing in to Chakri.site is required:
        your assistant opens the Chakri.site sign-in the first time you use it.
      </p>

      <div class="mt-4 flex items-center gap-3 rounded-lg border border-border bg-background px-3 py-2">
        <code class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-sm">{url}</code>
        {@render copyButton(url, 'connector address')}
      </div>
      <p class="mt-2 text-xs text-muted-foreground">
        No API key needed. Sign in and approve access in your browser; you can disconnect it at any time.
      </p>

      <div class="mt-5">
        <ol class="space-y-3">
          {#each h.steps as step, i (i)}
            <li class="flex gap-4">
              <span
                class="flex size-6 shrink-0 items-center justify-center rounded-full bg-foreground text-xs font-semibold text-background"
                >{i + 1}</span
              >
              <span class={['leading-relaxed text-muted-foreground', compact && 'text-sm']}>{step}</span>
            </li>
          {/each}
        </ol>
        {#if h.snippet}
          {@const text = h.snippet(url)}
          <figure class="mt-5 overflow-hidden rounded-xl border border-border bg-secondary/60 shadow-sm">
            <figcaption
              class="flex items-center gap-2 border-b border-border px-4 py-2.5 text-xs text-muted-foreground"
            >
              <span class="font-mono">{h.file ?? 'terminal'}</span>
              <span class="ml-auto">{@render copyButton(text, `${h.label} setup`)}</span>
            </figcaption>
            <pre class="overflow-x-auto p-4 font-mono text-sm leading-relaxed">{text}</pre>
          </figure>
        {/if}
        <p class="mt-5 text-sm leading-relaxed text-muted-foreground">
          {#if h.id === 'codex'}
            Then run <code>codex mcp login chakri-site</code> and approve the connection in your browser.
          {:else if h.id === 'claude-code'}
            Then run <code>claude mcp login chakri-site</code>, or use <code>/mcp</code> inside Claude Code
            and choose Authenticate for Chakri.site.
          {:else}
            When your assistant asks you to sign in, log in to Chakri.site and approve the connection in your browser. Keep the same server address.
          {/if}
        </p>
      </div>
      </div>
    </div>
  {/each}

  {#if selected}
  {@const agentPrompt = `Add the Chakri.site MCP server to ${selected.label}. Its address is ${url} (streamable HTTP transport). Signing in to Chakri.site is required: start the OAuth sign-in and let me approve access in my browser. Keep this same server address. When it is connected, run one job search to confirm it works, then tell me it is ready. After that, help me find jobs: ask what role, skills, level and location I want (or read my profile once I have signed in), search the Chakri.site catalogue, and show me the best matches with links.`}
    <div class="mt-8 max-w-2xl">
      <h3 class="text-sm font-medium">Or copy this and send it to your agent</h3>
      <figure class="mt-3 overflow-hidden rounded-xl border border-border bg-secondary/60 shadow-sm">
        <figcaption class="flex items-center gap-2 border-b border-border px-4 py-2.5 text-xs text-muted-foreground">
          <span>prompt</span>
          <span class="ml-auto">{@render copyButton(agentPrompt, 'agent prompt')}</span>
        </figcaption>
        <p class="p-4 text-sm leading-relaxed">{agentPrompt}</p>
      </figure>
    </div>
  {/if}
</section>
{/if}
