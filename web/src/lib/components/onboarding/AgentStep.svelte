<script lang="ts">
  // The tour shares the canonical MCP setup and its optional OAuth sign-in instructions.
  import McpSetup from '#lib/components/McpSetup.svelte';
</script>

<h2 class="text-xl font-semibold tracking-tight text-balance">Let your AI assistant find jobs with MCP</h2>
<p class="mt-1 text-sm text-muted-foreground text-pretty">
  Copy the prompt below and paste it into your AI assistant: it connects itself to Chakri.site and then helps you
  find jobs in plain words. Free, no API key.
</p>

<div class="mt-5">
  <McpSetup compact />
</div>
<p class="mt-6 text-sm text-muted-foreground">
  Then ask it, for example: “Find jobs that fit my profile and save the best three.”
</p>
