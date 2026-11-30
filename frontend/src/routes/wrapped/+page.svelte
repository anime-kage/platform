<script lang="ts">
  // Wrapped is a story over the page (WrappedStory.svelte). This address is
  // kept for links shared before that: it opens the story over /home.
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { wrappedStoryOpen } from '$lib/wrapped';

  onMount(() => {
    goto('/home', { replaceState: true }).then(() => wrappedStoryOpen.set(true));
  });
</script>
