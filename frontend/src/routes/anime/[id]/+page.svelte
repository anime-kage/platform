<script lang="ts">
  import AnimeDetail from './AnimeDetail.svelte';
  import PublicSeries from '$lib/components/PublicSeries.svelte';

  // Members always get the full page. A guest only reaches this route for a
  // series with a public page (see +page.server.ts), and gets that version.
  let { data } = $props();
</script>

{#if data.guest}
  <PublicSeries series={data.series} />
{:else}
  <AnimeDetail {data} />
{/if}
