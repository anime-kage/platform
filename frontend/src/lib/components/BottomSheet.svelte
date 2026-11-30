<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fly, fade } from 'svelte/transition';

  // A panel that slides up from the bottom edge, the phone pattern for menus
  // and pickers: within thumb reach, and closed by a swipe down, a tap on the
  // dimmed page, or Escape. The page behind does not scroll while it is open.

  let {
    open = $bindable(false),
    title,
    children
  }: { open?: boolean; title: string; children: Snippet } = $props();

  const still =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

  // drag to close: follows the finger down, closes past a threshold
  let dragY = $state(0);
  let startY: number | null = null;
  function down(e: PointerEvent) {
    startY = e.clientY;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (startY === null) return;
    dragY = Math.max(0, e.clientY - startY);
  }
  function up() {
    if (startY === null) return;
    if (dragY > 80) open = false;
    startY = null;
    dragY = 0;
  }

  $effect(() => {
    if (typeof document === 'undefined') return;
    document.documentElement.classList.toggle('sheet-locked', open);
    return () => document.documentElement.classList.remove('sheet-locked');
  });
</script>

<svelte:window
  onkeydown={(e) => {
    if (open && e.key === 'Escape') open = false;
  }}
/>

{#if open}
  <button
    class="sheet-scrim"
    aria-label="Închide"
    onclick={() => (open = false)}
    transition:fade={{ duration: still ? 0 : 160 }}
  ></button>
  <div
    class="sheet"
    role="dialog"
    aria-modal="true"
    aria-label={title}
    style:transform={dragY ? `translateY(${dragY}px)` : undefined}
    style:transition={dragY ? 'none' : undefined}
    transition:fly={{ y: still ? 0 : 320, duration: still ? 0 : 220, opacity: 1 }}
  >
    <div
      class="grab"
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
    >
      <span class="handle" aria-hidden="true"></span>
      <span class="title">{title}</span>
    </div>
    <div class="body">
      {@render children()}
    </div>
  </div>
{/if}

<style>
  .sheet-scrim {
    position: fixed;
    inset: 0;
    z-index: 200;
    border: none;
    padding: 0;
    background: rgba(0, 0, 0, 0.55);
    cursor: default;
  }
  .sheet {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 201;
    max-height: 85dvh;
    display: flex;
    flex-direction: column;
    background: var(--surface-raised);
    border-top: 1px solid var(--border-default);
    border-radius: 18px 18px 0 0;
    box-shadow: 0 -12px 40px rgba(0, 0, 0, 0.45);
    padding-bottom: env(safe-area-inset-bottom);
    transition: transform 160ms var(--ease);
  }
  .grab {
    flex: none;
    display: grid;
    justify-items: center;
    gap: 10px;
    padding: 10px var(--space-4) var(--space-3);
    touch-action: none;
    cursor: grab;
  }
  .handle {
    width: 40px;
    height: 4px;
    border-radius: 999px;
    background: var(--border-default);
  }
  .title {
    justify-self: start;
    font-family: var(--font-display);
    font-size: 1.0625rem;
    font-weight: var(--fw-semibold);
  }
  .body {
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 0 var(--space-4) var(--space-4);
  }
  :global(html.sheet-locked),
  :global(html.sheet-locked body) {
    overflow: hidden;
  }
</style>
