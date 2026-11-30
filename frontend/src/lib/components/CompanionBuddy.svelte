<script lang="ts">
  /*
    The member's active Pokémon, walking along the bottom of the page.

    It strolls about the bottom-left corner, never towards the middle of the
    page, rests a few seconds between walks, and faces the way it is going. Clicking it pets it: a hop, hearts, its name, and the first pet of
    the day is the day's care point, the same as Mângâie on its card. A sad one
    (three days without care) looks it, and says so now and then. Hovering
    shows a button to tuck it away; the Pokémoni page in the arcade brings it
    back.

    still: the anime and episode pages, where something walking beside the
    player was a distraction. It sits in its corner there, as it does for
    anyone who asked for reduced motion.
  */
  import { onMount } from 'svelte';
  import { setBuddyHidden, activeCompanion } from '$lib/stores/companion';
  import { api } from '$lib/api';
  import { toast } from '$lib/stores/toast';
  import type { Companion } from '$shared/types';

  let { companion, still = false }: { companion: Companion; still?: boolean } = $props();

  const SPEED = 45; // px per second
  // left edge of its walk: clear of the Halloween pumpkin, and further out for
  // the larger Christmas tree. Read once at mount; a theme switch remounts it.
  const HOME =
    typeof document !== 'undefined' && document.documentElement.getAttribute('data-theme') === 'christmas' ? 92 : 60;
  let el: HTMLButtonElement | undefined = $state();
  let x = HOME;
  let facingRight = $state(false);
  let walking = $state(false);
  let hop = $state(false);
  let hearts = $state<number[]>([]);
  let showName = $state(false);
  let bubble = $state('');
  let petting = false;
  let walk: Animation | null = null;
  let rest: ReturnType<typeof setTimeout> | undefined;
  let alive = true;

  const size = () => (window.innerWidth < 720 ? 56 : 76);
  // its corner: about four of its own widths, never into the middle of the page
  const ROAM = 200;
  const maxX = () => Math.max(HOME, Math.min(HOME + ROAM, window.innerWidth * 0.35));
  const place = () => el && (el.style.transform = `translateX(${x}px)`);

  function stroll() {
    if (!alive || !el) return;
    const to = HOME + Math.random() * (maxX() - HOME);
    const dist = Math.abs(to - x);
    if (dist < 30) {
      rest = setTimeout(stroll, 1500);
      return;
    }
    // Sugimori's artwork mostly faces left: mirror it to walk right
    facingRight = to > x;
    walking = true;
    walk = el.animate([{ transform: `translateX(${x}px)` }, { transform: `translateX(${to}px)` }], {
      duration: (dist / SPEED) * 1000,
      easing: 'ease-in-out',
      fill: 'forwards'
    });
    walk.onfinish = () => {
      if (!walk) return;
      x = to;
      place();
      walk?.cancel();
      walk = null;
      walking = false;
      rest = setTimeout(stroll, 3000 + Math.random() * 6000);
    };
  }

  // The component outlives a page change, so still is followed as it changes:
  // arriving on an anime page mid-walk stops it where it stands, and leaving
  // sets it off again.
  const reduced = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  $effect(() => {
    if (still || reduced) {
      clearTimeout(rest);
      if (walk && el) {
        // freeze where it is: read the current position before dropping the walk
        const m = new DOMMatrixReadOnly(getComputedStyle(el).transform);
        x = m.m41;
        walk.cancel();
        walk = null;
        place();
      }
      walking = false;
      return;
    }
    rest = setTimeout(stroll, 2500);
    return () => clearTimeout(rest);
  });

  onMount(() => {
    place();
    const onResize = () => {
      if (x > maxX()) {
        x = maxX();
        if (!walking) place();
      }
    };
    window.addEventListener('resize', onResize);
    return () => {
      alive = false;
      walk?.cancel();
      clearTimeout(rest);
      window.removeEventListener('resize', onResize);
    };
  });

  let heartId = 0;
  function say(text: string, ms = 2200) {
    bubble = text;
    showName = true;
    setTimeout(() => (showName = false), ms);
  }

  async function pet() {
    hop = false;
    requestAnimationFrame(() => (hop = true));
    const burst = [heartId++, heartId++, heartId++];
    hearts = [...hearts, ...burst];
    setTimeout(() => (hearts = hearts.filter((h) => !burst.includes(h))), 1200);
    say(`${companion.shown.name} ♥`);
    // the day's petting, once: later clicks are just for fun
    if (companion.pettedToday || petting) return;
    petting = true;
    try {
      const { data } = await api.careCompanion(companion.line, 'pet');
      activeCompanion.set(data);
      say(`${companion.shown.name} ♥ +1 grijă`);
    } catch {
      /* already petted elsewhere today, or offline: nothing to show */
    } finally {
      petting = false;
    }
  }

  // A sad one says so every so often, so a member notices before opening the arcade.
  $effect(() => {
    if (companion.mood !== 'trist') return;
    const t = setInterval(() => say('Mi-e dor de tine…', 3000), 45000);
    const first = setTimeout(() => say('Mi-e dor de tine…', 3000), 4000);
    return () => {
      clearInterval(t);
      clearTimeout(first);
    };
  });

  function hide(e: MouseEvent) {
    e.stopPropagation();
    setBuddyHidden(true);
    toast.info(`L-ai ascuns pe ${companion.shown.name}. Îl readuci din Arcade, la Pokémoni.`);
  }
</script>

<div class="buddy-lane" aria-live="polite">
  <button
    bind:this={el}
    type="button"
    class="buddy"
    class:walking
    class:hop
    aria-label={`Mângâie-l pe ${companion.shown.name}`}
    title={companion.shown.name}
    onclick={pet}
    onanimationend={() => (hop = false)}
  >
    {#if showName}<span class="bubble">{bubble}</span>{/if}
    {#each hearts as h (h)}<span class="heart" style={`--dx:${((h % 3) - 1) * 18}px`}>♥</span>{/each}
    <img class:flip={facingRight} class:sad={companion.mood === 'trist'} src={`/companions/${companion.shown.id}.webp`} alt="" draggable="false" />
    <span class="shadow" aria-hidden="true"></span>
    <span class="hide" role="presentation" title="Ascunde" onclick={hide}>×</span>
  </button>
</div>

<style>
  /* The lane is the width of the screen and lets clicks through; only the
     Pokémon itself takes them. Above the Halloween layer (30), under the header
     (40) and the chat (80). */
  .buddy-lane { position: fixed; left: 0; right: 0; bottom: calc(6px + var(--tabbar-h, 0px)); height: 0; z-index: 35; pointer-events: none; }
  .buddy {
    position: absolute; left: 0; bottom: 0; width: 76px; height: 76px; padding: 0;
    border: 0; background: none; cursor: pointer; pointer-events: auto;
    -webkit-tap-highlight-color: transparent;
  }
  .buddy img {
    width: 100%; height: 100%; object-fit: contain; display: block;
    filter: drop-shadow(0 3px 4px rgba(0, 0, 0, 0.35));
    animation: breathe 2.8s ease-in-out infinite;
    transform-origin: 50% 100%;
    user-select: none;
  }
  .buddy img.flip { scale: -1 1; }
  .buddy img.sad { filter: grayscale(0.55) brightness(0.85) drop-shadow(0 3px 4px rgba(0, 0, 0, 0.35)); }
  .buddy.walking img { animation: step 0.42s ease-in-out infinite alternate; }
  .buddy.hop img { animation: hop 0.6s cubic-bezier(0.3, 0.7, 0.4, 1); }
  .shadow {
    position: absolute; left: 50%; bottom: -2px; width: 54%; height: 7px; translate: -50% 0;
    border-radius: 50%; background: rgba(0, 0, 0, 0.28); filter: blur(2px); z-index: -1;
  }
  @keyframes breathe { 0%, 100% { transform: scaleY(1); } 50% { transform: scaleY(0.97); } }
  @keyframes step { from { transform: translateY(0) rotate(-2deg); } to { transform: translateY(-5px) rotate(2deg); } }
  @keyframes hop { 0% { transform: translateY(0); } 40% { transform: translateY(-26px) scale(1.05); } 100% { transform: translateY(0); } }

  .heart {
    position: absolute; left: 50%; top: 10px; color: #ff5c8a; font-size: 18px; pointer-events: none;
    animation: rise 1.2s ease-out forwards;
  }
  @keyframes rise { from { transform: translate(-50%, 0) scale(0.6); opacity: 1; } to { transform: translate(calc(-50% + var(--dx)), -60px) scale(1.2); opacity: 0; } }
  .bubble {
    position: absolute; left: 50%; bottom: calc(100% + 6px); translate: -50% 0; white-space: nowrap;
    padding: 4px 10px; border-radius: 999px; font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    background: var(--surface-raised); color: var(--text-primary); border: 1px solid var(--border-default);
    box-shadow: var(--shadow-2);
  }
  .hide {
    position: absolute; top: -4px; right: -4px; width: 20px; height: 20px; border-radius: 50%;
    display: grid; place-items: center; font-size: 14px; line-height: 1;
    background: var(--surface-overlay); color: var(--text-muted); border: 1px solid var(--border-default);
    opacity: 0; transition: opacity var(--motion-fast) var(--ease);
  }
  .buddy:hover .hide, .buddy:focus-visible .hide { opacity: 1; }
  .hide:hover { color: var(--text-primary); }
  .buddy:focus-visible { outline: var(--focus-ring); outline-offset: 4px; border-radius: 12px; }

  @media (max-width: 720px) {
    .buddy { width: 56px; height: 56px; }
    .hide { opacity: 1; width: 18px; height: 18px; }
  }
  @media (prefers-reduced-motion: reduce) {
    .buddy img, .buddy.walking img, .buddy.hop img, .heart { animation: none; }
  }
</style>
