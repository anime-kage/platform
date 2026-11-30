<script lang="ts">
  import { toast as toastStore, type Toast } from '$lib/stores/toast';
  import { fly } from 'svelte/transition';

  // Notifications as a small card, centred under the header (November 2026).
  //
  // They used to be box-less outlined text in the top-right corner, styled as a
  // subtitle cue. Members missed them: on a wide screen the corner is far from
  // where anyone is looking, and coloured text with no ground behind it read
  // poorly on the light themes and over busy pages. A card in the middle of the
  // top edge is where the eye already goes after an action, and drawing it from
  // the theme's own surface tokens makes it legible on every theme.

  let toasts = $state<Toast[]>([]);
  $effect(() => toastStore.subscribe((value) => (toasts = value)));

  /**
   * The message in runs, so a word joined by a hyphen never breaks across
   * lines. Romanian leans on them ("Autentifică-te", "într-un", "s-a") and a
   * browser may break after any hyphen, which left "Autentifică-" on one line
   * and "te" on the next. Each such word becomes a no-wrap run.
   */
  function runs(message: string): { text: string; keep: boolean }[] {
    return message
      .split(/(\S*\p{L}-\p{L}\S*)/u)
      .filter(Boolean)
      .map((text) => ({ text, keep: /\p{L}-\p{L}/u.test(text) }));
  }

  const LABEL: Record<Toast['type'], string> = {
    success: 'Reușit',
    error: 'Eroare',
    warning: 'Atenție',
    info: 'Info'
  };

  const still =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
</script>

<div class="toasts" aria-live="polite" aria-relevant="additions">
  {#each toasts as t (t.id)}
    <div
      class="toast t-{t.type}"
      role={t.type === 'error' ? 'alert' : 'status'}
      in:fly={{ y: still ? 0 : -12, duration: still ? 0 : 180 }}
      out:fly={{ y: still ? 0 : -8, duration: still ? 0 : 140 }}
    >
      <span class="icon" aria-hidden="true">
        {#if t.type === 'success'}
          <svg viewBox="0 0 20 20"><path d="M5 10.5l3.2 3.2L15 7" /></svg>
        {:else if t.type === 'error'}
          <svg viewBox="0 0 20 20"><path d="M10 5.5v5.5M10 14.2v.3" /></svg>
        {:else if t.type === 'warning'}
          <svg viewBox="0 0 20 20"><path d="M10 6v5M10 14v.3" /></svg>
        {:else}
          <svg viewBox="0 0 20 20"><path d="M10 9v5M10 6v.3" /></svg>
        {/if}
      </span>

      <p class="msg">
        <span class="sr">{LABEL[t.type]}: </span>
        {#each runs(t.message) as r, i (i)}{#if r.keep}<span class="keep">{r.text}</span>{:else}{r.text}{/if}{/each}
      </p>

      {#if t.action}
        <a class="act" href={t.action.href} onclick={() => toastStore.remove(t.id)}>{t.action.label}</a>
      {/if}

      <button class="x" onclick={() => toastStore.remove(t.id)} aria-label="Închide">
        <svg viewBox="0 0 12 12" aria-hidden="true">
          <path d="M3 3l6 6M9 3l-6 6" />
        </svg>
      </button>

      {#if t.duration}
        <span class="time" style={`animation-duration:${t.duration}ms`} aria-hidden="true"></span>
      {/if}
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    top: calc(var(--header-h) + var(--space-3));
    /* Centred in the space the chat leaves free: ChatPanel publishes
       --chat-rail (the launcher when closed, the drawer when open), and 0px
       is the fallback for pages without a chat. */
    left: var(--space-4);
    right: calc(var(--space-4) + var(--chat-rail, 0px));
    transition: right var(--motion-base) var(--ease);
    z-index: var(--z-toast);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-2);
    pointer-events: none;
  }

  .toast {
    --tone: var(--accent);
    pointer-events: auto;
    position: relative;
    overflow: hidden;
    width: min(34rem, 100%);
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: 0.75rem 0.75rem 0.8rem 1rem;
    background: var(--surface-overlay);
    color: var(--text-primary);
    border: 1px solid var(--border-default);
    border-left: 3px solid var(--tone);
    border-radius: var(--radius-md);
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.35), 0 2px 6px rgba(0, 0, 0, 0.2);
  }
  .t-success { --tone: var(--success); }
  .t-error   { --tone: var(--danger); }
  .t-warning { --tone: var(--warning); }
  .t-info    { --tone: var(--accent); }

  .icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--tone) 18%, transparent);
    color: var(--tone);
  }
  .icon svg {
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .msg {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: var(--fs-small);
    line-height: 1.45;
    text-wrap: pretty;
  }
  .keep { white-space: nowrap; }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }

  .act {
    flex: none;
    padding: 0.4rem 0.75rem;
    border-radius: 999px;
    /* a tint, not a fill: the tone colours range from dark green to light
       amber across the themes, and no single text colour reads on all of them */
    background: color-mix(in srgb, var(--tone) 20%, transparent);
    border: 1px solid color-mix(in srgb, var(--tone) 55%, transparent);
    color: var(--text-primary);
    font-size: var(--fs-micro);
    font-weight: var(--fw-semibold);
    text-decoration: none;
    white-space: nowrap;
  }
  .act:hover { background: color-mix(in srgb, var(--tone) 32%, transparent); }
  .act:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; }

  .x {
    flex: none;
    display: grid;
    place-items: center;
    width: 1.75rem;
    height: 1.75rem;
    padding: 0;
    background: none;
    border: none;
    border-radius: var(--radius-sm);
    color: var(--text-faint);
    cursor: pointer;
    transition: color var(--motion-fast) var(--ease), background var(--motion-fast) var(--ease);
  }
  .x:hover { color: var(--text-primary); background: color-mix(in srgb, var(--text-primary) 8%, transparent); }
  .x:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; }
  .x svg { width: 0.75rem; height: 0.75rem; fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; }

  /* Time left, as a bar along the bottom edge that runs out with the toast. */
  .time {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 2px;
    background: var(--tone);
    opacity: 0.55;
    transform-origin: left;
    animation-name: drain;
    animation-timing-function: linear;
    animation-fill-mode: forwards;
  }
  @keyframes drain {
    from { transform: scaleX(1); }
    to { transform: scaleX(0); }
  }
  @media (prefers-reduced-motion: reduce) {
    .time { display: none; }
  }

  @media (max-width: 640px) {
    .toasts {
      top: calc(var(--header-h) + var(--space-2));
      left: var(--space-3);
      /* No rail here on purpose. On a phone the open chat is a full-bleed
         sheet, so there is no "beside it" to move to. */
      right: var(--space-3);
    }
    .toast { width: 100%; flex-wrap: wrap; row-gap: var(--space-2); }
    /* the button drops under the text and lines up with it, the close stays
       top right */
    .msg { flex-basis: calc(100% - 5rem); }
    .act { order: 3; margin-left: calc(1.5rem + var(--space-3)); }
    .x { align-self: flex-start; }
  }
</style>
