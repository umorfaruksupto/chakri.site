<script lang="ts">
  import AdminConsole from '#lib/components/AdminConsole.svelte';
</script>

<svelte:head>
  <title>Admin — Chakri.site</title>
  <!-- Operator-only page: keep it out of search results. -->
  <meta name="robots" content="noindex" />
</svelte:head>

<div class="mx-auto w-full max-w-6xl px-4 py-6">
  <AdminConsole />
</div>
