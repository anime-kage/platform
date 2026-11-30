<script lang="ts">
  /*
    The Halloween theme's decorations: cobwebs in the left corners with a spider
    on a thread, ghosts and a bat that keep crossing the page, a carved pumpkin.
    Mounted by the root layout only while data-theme="halloween" is on, so no
    other theme pays for any of it.

    Everything here is decoration: aria-hidden, pointer-events off, and pinned
    to the viewport so it never moves the page or covers a click. Kept faint
    enough that text under a ghost stays readable. With reduced motion asked
    for, nothing moves.

    There is no web in the right-hand corners: that edge belongs to the chat,
    open or closed, and a web there lay across its header or its launcher.

    still: the anime and episode pages, where moving things beside the player
    and the episode list were a distraction. The webs and the pumpkin stay; the
    spider, ghosts and bats are left out.
  */
  let { still = false }: { still?: boolean } = $props();

  // A corner cobweb, drawn rather than shipped as an image: radial threads from
  // the corner, and rings that sag between them the way silk does.
  function cobweb(size: number, spokes: number, rings: number): string {
    const pts = (r: number) =>
      Array.from({ length: spokes + 1 }, (_, i) => {
        const a = (Math.PI / 2) * (i / spokes);
        return [r * Math.cos(a), r * Math.sin(a)] as const;
      });
    const parts: string[] = [];
    for (const [x, y] of pts(size)) parts.push(`M0 0L${x.toFixed(1)} ${y.toFixed(1)}`);
    for (let k = 1; k <= rings; k++) {
      const r = (size * k) / (rings + 0.6);
      const p = pts(r);
      let d = `M${p[0][0].toFixed(1)} ${p[0][1].toFixed(1)}`;
      for (let i = 1; i < p.length; i++) {
        // control point pulled toward the corner: the sag
        const mx = ((p[i - 1][0] + p[i][0]) / 2) * 0.86;
        const my = ((p[i - 1][1] + p[i][1]) / 2) * 0.86;
        d += `Q${mx.toFixed(1)} ${my.toFixed(1)} ${p[i][0].toFixed(1)} ${p[i][1].toFixed(1)}`;
      }
      parts.push(d);
    }
    return parts.join('');
  }
  const web = cobweb(150, 6, 5);

  // ── wanderers ─────────────────────────────────────────────────────────────
  // Each ghost and the bat crosses the page from a random point just off one
  // edge to a random point off another, bending through a random middle, then
  // is gone for about 3-4 seconds and comes back in from somewhere else. Driven from
  // script because a CSS keyframe path is the same every time.
  type Kind = 'ghost' | 'bat';
  // speed in px per second along the path
  const SPEED: Record<Kind, number> = { ghost: 90, bat: 220 };
  // The rest between crossings, chosen so the whole time out of sight (the
  // rest plus leaving and re-entering past the edge) comes to about 3-4 s.
  // A ghost is slower, so more of its absence is spent just past the edge.
  const REST: Record<Kind, [number, number]> = { ghost: [1500, 2500], bat: [2600, 3400] };
  const PAD = 60; // how far off screen a crossing starts and ends: just past the sprite
  const rand = (a: number, b: number) => a + Math.random() * (b - a);

  // A point just outside the viewport on an edge: 0 top, 1 right, 2 bottom, 3 left.
  function offEdge(edge: number): [number, number] {
    const w = window.innerWidth, h = window.innerHeight;
    switch (edge) {
      case 0: return [rand(0, w), -PAD];
      case 1: return [w + PAD, rand(0, h)];
      case 2: return [rand(0, w), h + PAD];
      default: return [-PAD, rand(0, h)];
    }
  }

  // Svelte action: the element keeps crossing until it is removed.
  function wander(el: HTMLElement, kind: Kind) {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    let anim: Animation | null = null;
    let rest: ReturnType<typeof setTimeout> | undefined;
    let gone = false;

    function cross(first: boolean) {
      if (gone) return;
      const from = Math.floor(rand(0, 4));
      // never back out the side it came in: one of the other three edges
      const to = (from + 1 + Math.floor(rand(0, 3))) % 4;
      const [x0, y0] = offEdge(from);
      const [x1, y1] = offEdge(to);
      // a bend through the middle of the screen, so paths curve and cross
      const xm = rand(window.innerWidth * 0.2, window.innerWidth * 0.8);
      const ym = rand(window.innerHeight * 0.2, window.innerHeight * 0.8);
      const face = x1 < x0 ? -1 : 1; // look where it is going
      const length = Math.hypot(xm - x0, ym - y0) + Math.hypot(x1 - xm, y1 - ym);
      const duration = (length / SPEED[kind]) * 1000;
      anim = el.animate(
        [
          { transform: `translate(${x0}px, ${y0}px) scaleX(${face})`, opacity: 0 },
          { opacity: 1, offset: 0.02 },
          { transform: `translate(${xm}px, ${ym}px) scaleX(${face})`, offset: 0.5 },
          { opacity: 1, offset: 0.98 },
          { transform: `translate(${x1}px, ${y1}px) scaleX(${face})`, opacity: 0 }
        ],
        { duration, easing: 'linear', fill: 'forwards' }
      );
      // The first crossing starts part-way along, so the page does not open
      // empty for the length of a rest.
      if (first) anim.currentTime = rand(0.1, 0.5) * duration;
      anim.onfinish = () => {
        rest = setTimeout(() => cross(false), rand(REST[kind][0], REST[kind][1]));
      };
    }
    cross(true);
    return {
      destroy() {
        gone = true;
        anim?.cancel();
        clearTimeout(rest);
      }
    };
  }

  // two ghosts and one bat; a single ghost on a phone
  const small = typeof window !== 'undefined' && window.innerWidth < 720;
  const ghosts = small ? [1] : [1, 2];
  const bats = [1];
</script>

<div class="hw" aria-hidden="true">
  <!-- cobwebs, left side only: the right edge is the chat's -->
  <svg class="web tl" viewBox="0 0 150 150"><path d={web} /></svg>
  <svg class="web bl" viewBox="0 0 150 150"><path d={web} /></svg>

  {#if !still}
    <!-- a spider lowering itself from the top-left web -->
    <div class="spider">
      <span class="thread"></span>
      <svg viewBox="0 0 40 34">
        <g class="legs">
          <path d="M14 15 Q6 8 1 12 M14 18 Q5 16 1 21 M15 21 Q7 24 3 30 M16 23 Q11 29 9 33" />
          <path d="M26 15 Q34 8 39 12 M26 18 Q35 16 39 21 M25 21 Q33 24 37 30 M24 23 Q29 29 31 33" />
        </g>
        <ellipse cx="20" cy="20" rx="7" ry="8" class="body" />
        <circle cx="20" cy="11" r="4.5" class="body" />
        <circle cx="18.3" cy="10.5" r="1.1" class="eye" /><circle cx="21.7" cy="10.5" r="1.1" class="eye" />
      </svg>
    </div>

    {#each ghosts as g (g)}
      <div class="flyer" use:wander={'ghost'}>
        <svg class="ghost g{g}" viewBox="0 0 60 70">
          <path class="sheet" d="M6 32C6 16 17 5 30 5S54 16 54 32V64L48 58 42 64 36 58 30 64 24 58 18 64 12 58 6 64Z" />
          <ellipse cx="22" cy="30" rx="3.6" ry="5" class="face" />
          <ellipse cx="38" cy="30" rx="3.6" ry="5" class="face" />
          <ellipse cx="30" cy="43" rx="4" ry="5" class="face" />
        </svg>
      </div>
    {/each}

    {#each bats as b (b)}
      <div class="flyer b{b}" use:wander={'bat'}>
        <svg class="bat" viewBox="0 0 64 28">
          <path class="wings" d="M32 12C26 3 15 2 2 8C9 9 12 13 12 18C16 14 21 15 24 19C26 15 29 14 32 16C35 14 38 15 40 19C43 15 48 14 52 18C52 13 55 9 62 8C49 2 38 3 32 12Z" />
        </svg>
      </div>
    {/each}
  {/if}

  <!-- a carved pumpkin, bottom left -->
  <svg class="pumpkin" viewBox="0 0 80 70">
    <path class="stem" d="M38 14C38 8 40 4 45 2L47 5C43 7 42 10 42 14Z" />
    <ellipse cx="24" cy="40" rx="18" ry="24" class="skin d" />
    <ellipse cx="56" cy="40" rx="18" ry="24" class="skin d" />
    <ellipse cx="40" cy="40" rx="20" ry="26" class="skin" />
    <path class="glow" d="M24 32L31 26 33 35ZM56 32L49 26 47 35ZM40 38L36 45H44ZM24 50Q40 62 56 50L52 54 48 51 44 56 40 52 36 56 32 51 28 54Z" />
  </svg>
</div>

<style>
  .hw {
    position: fixed; inset: 0; pointer-events: none; overflow: hidden;
    /* above the page content, below the header (40) and every dialog */
    z-index: 30;
  }
  .web { position: absolute; width: 118px; height: 118px; }
  .web path { fill: none; stroke: rgba(253, 240, 227, 0.24); stroke-width: 1; stroke-linecap: round; }
  .web.tl { top: var(--header-h, 64px); left: 0; }
  .web.bl { bottom: 0; left: 0; transform: scaleY(-1); }

  .spider { position: absolute; top: var(--header-h, 64px); left: 6px; width: 22px; animation: lower 9s ease-in-out infinite alternate; }
  .thread { display: block; width: 1px; height: 90px; margin: 0 auto; background: rgba(253, 240, 227, 0.35); }
  .spider svg { display: block; width: 22px; height: 19px; margin-top: -1px; }
  .spider .body { fill: #0b0610; stroke: rgba(255, 138, 31, 0.55); stroke-width: 0.8; }
  .spider .legs path { fill: none; stroke: #0b0610; stroke-width: 1.6; stroke-linecap: round; }
  .spider .eye { fill: #ff8a1f; }
  @keyframes lower { from { transform: translateY(-40px); } to { transform: translateY(30px); } }

  /* moved by wander(); out of sight until its first crossing */
  .flyer { position: absolute; left: 0; top: 0; opacity: 0; will-change: transform; }

  .ghost { display: block; width: 54px; height: 63px; opacity: 0.5; filter: drop-shadow(0 0 10px rgba(253, 240, 227, 0.35)); animation: bob 3.4s ease-in-out infinite alternate; }
  .ghost.g2 { width: 40px; height: 47px; opacity: 0.38; animation-duration: 4.1s; }
  .ghost .sheet { fill: #fdf0e3; }
  .ghost .face { fill: #1c1124; }
  @keyframes bob { from { transform: translateY(-10px); } to { transform: translateY(10px); } }

  /* Black on a near-black page would be invisible, so the bats carry an orange
     rim and glow, the way a silhouette catches the light of a lantern. */
  .bat { display: block; width: 62px; height: 27px; filter: drop-shadow(0 0 6px rgba(255, 138, 31, 0.55)); }
  .bat .wings { fill: #0b0610; stroke: #ff8a1f; stroke-width: 1.6; stroke-linejoin: round; transform-origin: 32px 14px; animation: flap 0.34s ease-in-out infinite alternate; }
  @keyframes flap { from { transform: scaleY(1); } to { transform: scaleY(0.35); } }

  .pumpkin { position: absolute; left: 6px; bottom: 6px; width: 46px; height: 40px; opacity: 0.9; }
  .pumpkin .skin { fill: #e8701a; }
  .pumpkin .skin.d { fill: #c95a10; }
  .pumpkin .stem { fill: #4c7a2e; }
  .pumpkin .glow { fill: #ffd27a; filter: drop-shadow(0 0 4px #ffb23e); animation: flicker 2.6s ease-in-out infinite; }
  @keyframes flicker { 0%, 100% { opacity: 1; } 40% { opacity: 0.75; } 55% { opacity: 0.95; } 70% { opacity: 0.7; } }

  @media (max-width: 720px) {
    .web { width: 96px; height: 96px; }
    .spider { left: 4px; }
    .bat { width: 46px; height: 20px; }
    .pumpkin { width: 36px; height: 31px; }
  }
  @media (prefers-reduced-motion: reduce) {
    .spider, .ghost, .bat .wings, .pumpkin .glow { animation: none; }
    .flyer { display: none; }
  }
</style>
