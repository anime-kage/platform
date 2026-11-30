<script lang="ts">
  /*
    The Christmas theme's decorations, a frozen winter night, built the way
    HalloweenDecor is: a string of lights under the header, snow falling across
    the page and a frosted tree on a snow drift in the bottom-left.

    Mounted by the root layout only while data-theme="christmas" is on, so no
    other theme pays for any of it. All of it is aria-hidden and ignores the
    pointer. With reduced motion asked for, nothing moves and no snow falls.

    The right-hand edge belongs to the chat, as for Halloween: the lights stop
    where the docked chat begins (chatDocked), and nothing sits in the right
    corners over the page.

    still: the anime and episode pages. The snow stops and the lights hold
    still; the tree stays.
  */
  import { onMount } from 'svelte';

  let { still = false, chatDocked = false }: { still?: boolean; chatDocked?: boolean } = $props();

  const reduced =
    typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // ── the string of lights ──────────────────────────────────────────────────
  // A wire that sags between hooks, with a bulb hanging at each low point.
  // Rebuilt on resize, because the number of bulbs follows the width.
  const GAP = 52; // px between hooks
  const COLORS = ['#6cc4ff', '#f2d27a', '#ff6b81', '#b9a7ff', '#eaf4ff'];
  let width = $state(0);
  const bulbs = $derived(Math.max(0, Math.floor(width / GAP)));
  const wire = $derived.by(() => {
    let d = 'M0 2';
    for (let i = 0; i < bulbs; i++) {
      const x0 = i * GAP, x1 = (i + 1) * GAP;
      d += ` Q${x0 + GAP / 2} 14 ${x1} 2`;
    }
    return d;
  });

  // ── snow ──────────────────────────────────────────────────────────────────
  // A canvas rather than a few hundred DOM nodes. Flakes fall slowly and sway;
  // the count follows the screen area, capped, so a phone gets a light dusting.
  let canvas: HTMLCanvasElement | undefined = $state();

  function snow(el: HTMLCanvasElement) {
    const ctx = el.getContext('2d');
    if (!ctx || reduced) return;
    type Flake = { x: number; y: number; r: number; v: number; sway: number; phase: number; a: number };
    let flakes: Flake[] = [];
    let w = 0, h = 0, raf = 0, last = 0;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    const make = (anywhere: boolean): Flake => ({
      x: Math.random() * w,
      y: anywhere ? Math.random() * h : -6,
      r: 0.8 + Math.random() * 2.2,
      v: 18 + Math.random() * 32, // px per second
      sway: 8 + Math.random() * 18,
      phase: Math.random() * Math.PI * 2,
      a: 0.35 + Math.random() * 0.45
    });

    function size() {
      w = window.innerWidth;
      h = window.innerHeight;
      el.width = w * dpr;
      el.height = h * dpr;
      ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
      const want = Math.min(90, Math.round((w * h) / 22000));
      flakes = Array.from({ length: want }, () => make(true));
    }

    function frame(t: number) {
      const dt = Math.min(0.05, (t - (last || t)) / 1000);
      last = t;
      ctx!.clearRect(0, 0, w, h);
      // set every frame: resizing the canvas resets its state to black
      ctx!.fillStyle = '#eaf4ff';
      for (const f of flakes) {
        f.y += f.v * dt;
        f.phase += dt * 0.8;
        if (f.y > h + 6) Object.assign(f, make(false));
        const x = f.x + Math.sin(f.phase) * f.sway;
        ctx!.globalAlpha = f.a;
        ctx!.beginPath();
        ctx!.arc(x, f.y, f.r, 0, Math.PI * 2);
        ctx!.fill();
      }
      raf = requestAnimationFrame(frame);
    }

    // a hidden tab gets no frames anyway; restart cleanly when it comes back
    function vis() {
      cancelAnimationFrame(raf);
      last = 0;
      if (!document.hidden) raf = requestAnimationFrame(frame);
    }

    size();
    raf = requestAnimationFrame(frame);
    window.addEventListener('resize', size);
    document.addEventListener('visibilitychange', vis);
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener('resize', size);
      document.removeEventListener('visibilitychange', vis);
    };
  }

  $effect(() => {
    if (!canvas || still) return;
    return snow(canvas);
  });

  // ── the gnome ─────────────────────────────────────────────────────────────
  // Every so often he rises from behind the bottom edge, throws a snowball in
  // an arc toward the left of the page, it bursts into a puff of snow, and he
  // ducks back down. Svelte action: runs until the element is removed.
  function gnome(node: HTMLElement) {
    const arm = node.querySelector<SVGGElement>('.arm')!;
    const held = node.querySelector<SVGCircleElement>('.held')!;
    const layer = node.parentElement!;
    const ball = layer.querySelector<HTMLElement>('.ball')!;
    const puff = layer.querySelector<HTMLElement>('.puff')!;
    let gone = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const running: Animation[] = [];
    const rand = (a: number, b: number) => a + Math.random() * (b - a);
    const play = (el: Element, k: Keyframe[], o: KeyframeAnimationOptions) => {
      const a = el.animate(k, { fill: 'forwards', ...o });
      running.push(a);
      return a.finished.catch(() => {});
    };
    const wait = (ms: number) => new Promise<void>((r) => (timer = setTimeout(r, ms)));

    async function round() {
      if (gone) return;
      // rise
      held.style.opacity = '1';
      await play(node, [{ transform: 'translateY(105%)' }, { transform: 'translateY(0)' }], { duration: 650, easing: 'cubic-bezier(.2,.8,.3,1.15)' });
      if (gone) return;
      await wait(500);
      // wind up, then throw
      await play(arm, [{ transform: 'rotate(0deg)' }, { transform: 'rotate(55deg)' }], { duration: 260, easing: 'ease-out' });
      play(arm, [{ transform: 'rotate(55deg)' }, { transform: 'rotate(-70deg)' }], { duration: 170, easing: 'ease-in' });
      await wait(110);
      if (gone) return;
      held.style.opacity = '0';

      // the snowball's arc, from the hand to a point on the left of the page
      const h = held.getBoundingClientRect();
      const x0 = h.left + h.width / 2, y0 = h.top + h.height / 2;
      const x1 = rand(window.innerWidth * 0.12, Math.max(window.innerWidth * 0.12, x0 - 220));
      const y1 = rand(window.innerHeight * 0.3, window.innerHeight * 0.75);
      const peak = Math.min(y0, y1) - rand(120, 220);
      const steps = 16;
      const frames: Keyframe[] = [];
      for (let i = 0; i <= steps; i++) {
        const t = i / steps;
        // quadratic Bezier through a high control point
        const cx = (x0 + x1) / 2, cy = 2 * peak - (y0 + y1) / 2;
        const x = (1 - t) ** 2 * x0 + 2 * (1 - t) * t * cx + t ** 2 * x1;
        const y = (1 - t) ** 2 * y0 + 2 * (1 - t) * t * cy + t ** 2 * y1;
        frames.push({ transform: `translate(${x}px, ${y}px) rotate(${t * 540}deg)`, opacity: 1 });
      }
      const dist = Math.hypot(x1 - x0, y1 - y0);
      await play(ball, frames, { duration: 650 + dist * 0.9, easing: 'linear' });
      if (gone) return;
      ball.getAnimations().forEach((a) => a.cancel());
      ball.style.opacity = '0';

      // the burst where it lands, and a happy bounce from the thrower
      puff.style.transform = `translate(${x1}px, ${y1}px)`;
      for (const [i, bit] of [...puff.children].entries()) {
        const a = (i / puff.children.length) * Math.PI * 2 + rand(-0.2, 0.2);
        const r = rand(22, 46);
        play(bit, [
          { transform: 'translate(0, 0) scale(1)', opacity: 0.95 },
          { transform: `translate(${Math.cos(a) * r}px, ${Math.sin(a) * r + 10}px) scale(0.5)`, opacity: 0 }
        ], { duration: rand(650, 950), easing: 'cubic-bezier(.1,.7,.3,1)' });
      }
      play(arm, [{ transform: 'rotate(-70deg)' }, { transform: 'rotate(0deg)' }], { duration: 300 });
      await play(node, [
        { transform: 'translateY(0)' }, { transform: 'translateY(-10%)' },
        { transform: 'translateY(0)' }, { transform: 'translateY(-6%)' }, { transform: 'translateY(0)' }
      ], { duration: 700 });
      await wait(900);
      if (gone) return;
      // duck back down, then wait for the next round
      await play(node, [{ transform: 'translateY(0)' }, { transform: 'translateY(105%)' }], { duration: 500, easing: 'ease-in' });
      running.length = 0;
      timer = setTimeout(round, rand(40_000, 75_000));
    }

    node.style.transform = 'translateY(105%)';
    timer = setTimeout(round, rand(8_000, 14_000));
    return {
      destroy() {
        gone = true;
        clearTimeout(timer);
        running.forEach((a) => a.cancel());
      }
    };
  }

  let lights: HTMLDivElement | undefined = $state();
  onMount(() => {
    if (!lights) return;
    const ro = new ResizeObserver(([e]) => (width = e.contentRect.width));
    ro.observe(lights);
    return () => ro.disconnect();
  });
</script>

<div class="xm" class:still aria-hidden="true">
  {#if !still}<canvas class="snow" bind:this={canvas}></canvas>{/if}

  <!-- lights under the header, stopping where the docked chat begins -->
  <div class="lights" class:docked={chatDocked} bind:this={lights}>
    <svg width={width} height="30" viewBox={`0 0 ${width || 1} 30`}>
      <path class="wire" d={wire} />
      {#each Array(bulbs) as _, i (i)}
        {@const x = i * GAP + GAP / 2}
        <g class="bulb" style={`--c:${COLORS[i % COLORS.length]};--d:${((i * 7) % 11) * 0.23}s`}>
          <rect class="cap" x={x - 2.5} y="8" width="5" height="4" rx="1" />
          <ellipse class="glass" cx={x} cy="17" rx="4.2" ry="6" />
        </g>
      {/each}
    </svg>
  </div>

  {#if !still && !reduced}
    <!-- the snowball and its burst live in this layer's own coordinates -->
    <div class="ball"></div>
    <div class="puff">{#each Array(9) as _, i (i)}<span></span>{/each}</div>

    <!-- a gnome who pops up in the bottom-right corner to throw a snowball -->
    <div class="gnome" class:docked={chatDocked} use:gnome>
      <svg viewBox="0 0 64 84">
        <path class="boot" d="M17 79h12v5H14q0-5 3-5ZM35 79h12q3 0 3 5H35Z" />
        <path class="coat" d="M14 80Q14 52 32 50Q50 52 50 80Z" />
        <!-- the throwing arm, pivoting at the shoulder -->
        <g class="arm">
          <path class="sleeve" d="M19 58Q10 56 6 48" />
          <circle class="held" cx="6" cy="45" r="5" />
          <circle class="mitt" cx="7" cy="49" r="3.4" />
        </g>
        <path class="beard" d="M16 40Q16 66 32 70Q48 66 48 40Q40 46 32 45Q24 46 16 40Z" />
        <circle class="nose" cx="32" cy="41" r="5" />
        <path class="hat" d="M13 38Q14 22 26 12Q34 4 46 2Q38 10 44 24Q49 32 51 38Z" />
        <path class="trim" d="M11 38Q32 31 53 38Q53 43 51 44Q32 37 13 44Q11 43 11 38Z" />
        <circle class="pom" cx="47" cy="3" r="4.2" />
      </svg>
    </div>
  {/if}

  <!-- a frosted tree on a snow drift, bottom left -->
  <svg class="tree" viewBox="0 0 100 110">
    <path class="drift" d="M-8 110 Q14 86 46 96 Q76 86 108 110Z" />
    <rect class="trunk" x="45" y="86" width="9" height="11" rx="1.5" />
    <path class="pine" d="M50 16 L68 40 H59 L76 62 H65 L84 86 H16 L35 62 H24 L41 40 H32Z" />
    <!-- snow resting on each tier -->
    <path class="cap" d="M32 40 Q41 44 50 40 Q59 44 68 40 L65 37 Q50 41 35 37Z" />
    <path class="cap" d="M24 62 Q37 67 50 62 Q63 67 76 62 L72 58 Q50 64 28 58Z" />
    <path class="cap" d="M16 86 Q33 91 50 86 Q67 91 84 86 L80 82 Q50 88 20 82Z" />
    <path class="tinsel" d="M37 50 Q50 57 63 48 M29 73 Q50 82 71 71" />
    <circle class="orn ice-b" cx="42" cy="54" r="3" /><circle class="orn silver" cx="58" cy="50" r="2.7" />
    <circle class="orn silver" cx="33" cy="76" r="2.8" /><circle class="orn ice-b" cx="50" cy="78" r="3" />
    <circle class="orn violet" cx="66" cy="75" r="2.8" />
    <path class="star" d="M50 3l2.9 5.9 6.5.9-4.7 4.6 1.1 6.5-5.8-3.1-5.8 3.1 1.1-6.5-4.7-4.6 6.5-.9Z" />
  </svg>
</div>

<style>
  .xm {
    position: fixed; inset: 0; pointer-events: none; overflow: hidden;
    /* above the page content, below the header (40) and every dialog */
    z-index: 30;
  }
  .snow { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0.8; }

  .lights { position: absolute; top: calc(var(--header-h, 64px) - 3px); left: 0; right: 0; height: 30px; }
  /* the docked chat owns the right edge on wide screens (see +layout.svelte) */
  @media (min-width: 1100px) { .lights.docked { right: var(--chat-w); } }
  .lights svg { display: block; overflow: visible; }
  .wire { fill: none; stroke: #33435e; stroke-width: 1.4; }
  .bulb .cap { fill: #4a5a75; }
  .bulb .glass { fill: var(--c); filter: drop-shadow(0 0 5px var(--c)); animation: twinkle 2.4s ease-in-out var(--d) infinite; }
  @keyframes twinkle { 0%, 100% { opacity: 1; } 50% { opacity: 0.45; } }

  .tree { position: absolute; left: 2px; bottom: 0; width: 84px; height: 92px; }
  .tree .drift { fill: #e6f2ff; opacity: 0.9; }
  .tree .trunk { fill: #4a3a33; }
  .tree .pine { fill: #2a5a63; }
  .tree .cap { fill: #f2f8ff; }
  .tree .tinsel { fill: none; stroke: #cfe7ff; stroke-width: 1.3; opacity: 0.8; stroke-dasharray: 2 2.4; }
  .tree .orn.ice-b { fill: #6cc4ff; }
  .tree .orn.silver { fill: #dfe8f2; }
  .tree .orn.violet { fill: #b9a7ff; }
  .tree .star { fill: #fff6d6; filter: drop-shadow(0 0 5px #fff1b8); animation: glow 3s ease-in-out infinite; }
  @keyframes glow { 0%, 100% { opacity: 1; } 50% { opacity: 0.65; } }

  /* the gnome: bottom-right, clear of the chat (docked panel or its launcher) */
  .gnome { position: absolute; bottom: 0; right: 170px; width: 58px; height: 76px; will-change: transform; }
  @media (min-width: 1100px) { .gnome.docked { right: calc(var(--chat-w) + 24px); } }
  .gnome svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .gnome .hat { fill: #3a74c4; }
  .gnome .trim, .gnome .pom, .gnome .beard { fill: #f2f8ff; }
  .gnome .nose { fill: #f2a7a0; }
  .gnome .coat { fill: #2a4f7d; }
  .gnome .boot { fill: #1b2a3f; }
  .gnome .sleeve { fill: none; stroke: #2a4f7d; stroke-width: 7; stroke-linecap: round; }
  .gnome .mitt { fill: #f2f8ff; }
  .gnome .held { fill: #f7fbff; }
  .gnome .arm { transform-box: view-box; transform-origin: 19px 58px; }

  .ball {
    position: absolute; left: -6px; top: -6px; width: 12px; height: 12px; border-radius: 50%; opacity: 0;
    background: radial-gradient(circle at 35% 35%, #ffffff, #d9e9f8 70%);
    box-shadow: 0 0 6px rgba(234, 244, 255, 0.6);
  }
  .puff { position: absolute; left: 0; top: 0; }
  .puff span {
    position: absolute; left: -4px; top: -4px; width: 8px; height: 8px; border-radius: 50%; opacity: 0;
    background: #f2f8ff;
  }

  /* the anime and episode pages: nothing moves beside the player */
  .still .bulb .glass, .still .tree .star { animation: none; }

  @media (max-width: 720px) {
    .tree { width: 62px; height: 68px; }
    .gnome { right: 130px; width: 44px; height: 58px; }
  }
  @media (prefers-reduced-motion: reduce) {
    .bulb .glass, .tree .star { animation: none; }
    .snow { display: none; }
  }
</style>
