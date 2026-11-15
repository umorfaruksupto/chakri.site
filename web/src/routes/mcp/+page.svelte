<script lang="ts">
  import { page } from '$app/state';
  import { MCP_CATALOG_PITCH } from '#lib/mcpCopy.js';
  import McpView from '#lib/components/McpView.svelte';
  import Seo from '#lib/components/Seo.svelte';

  const canonical = $derived(`${page.url.origin}/mcp`);
</script>

<Seo
  title="Chakri.site MCP — Bangladesh jobs and exam syllabi inside ChatGPT and Claude"
  description={`${MCP_CATALOG_PITCH} Sign in with your Chakri.site account to use it in the ChatGPT mobile app and the Claude desktop app.`}
  {canonical}
/>

<div class="mx-auto w-full max-w-6xl px-4 py-6">
  <p class="sr-only">Connect Chakri.site's job catalogue, exam syllabi and your account tools to your AI assistant. Sign-in is required.</p>
  <McpView />
</div>
