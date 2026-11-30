<script lang="ts">
  /*
    Anime-Kage Wrapped: a member's year on the site, told as stories over the
    page they are on (the platform stays visible behind, dimmed), one slide at
    a time, the Instagram / Spotify Wrapped way. Mounted by the root layout
    while wrappedStoryOpen is set.

    Slides advance by themselves; the arrow buttons, a tap on the right or left
    of the card, a swipe, or the keyboard arrows move between them; holding
    pauses; Esc or the cross closes. The colours come from whichever site theme
    the member wears (--accent and friends), so it looks at home in all of
    them. With reduced motion asked for, slides do not advance by themselves and
    nothing animates.

    Everything on it happened here: episodes are the ones opened on Anime-Kage
    (never list progress, which imports and hand edits move by hundreds), hours
    are an estimate built from those (see repo/wrapped.go), and the rest are
    things written or earned on the site.
  */
  import { onMount } from 'svelte';
  import api from '$lib/api';
  import { mediaUrl } from '$lib/media';
  import { authStore } from '$lib/stores/auth';
  import { toast } from '$lib/stores/toast';
  import type { Wrapped } from '$shared/types';
  import { markWrappedSeen, wrappedStoryOpen } from '$lib/wrapped';
  import { genreRo } from '$lib/types';
  import { renderWrappedCard } from '$lib/wrappedCard';

  const auth = $derived($authStore);

  let w = $state<Wrapped | null>(null);
  let preview = $state(false);
  let closedMsg = $state('');
  let loading = $state(true);

  onMount(() => {
    // opened by hand counts as seen too: it will not open by itself after this
    if ($authStore.user) markWrappedSeen($authStore.user.id);
    // the page behind stays where it is
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    api
      .getWrapped()
      .then((res) => {
        w = res.data;
        preview = res.preview;
      })
      .catch((e) => {
        closedMsg = (e as { error?: string })?.error ?? 'Nu am putut încărca Wrapped-ul tău.';
      })
      .finally(() => (loading = false));
    return () => {
      document.body.style.overflow = prevOverflow;
    };
  });

  // ── wording helpers ──────────────────────────────────────────────────────
  const MONTHS = ['ianuarie', 'februarie', 'martie', 'aprilie', 'mai', 'iunie', 'iulie', 'august', 'septembrie', 'octombrie', 'noiembrie', 'decembrie'];
  const WEEKDAYS = ['', 'lunea', 'marțea', 'miercurea', 'joia', 'vinerea', 'sâmbăta', 'duminica'];
  const n = (x: number) => x.toLocaleString('ro-RO');
  const monthName = (ym: string) => MONTHS[Number(ym.slice(5, 7)) - 1];
  const dayName = (ymd: string) => `${Number(ymd.slice(8, 10))} ${MONTHS[Number(ymd.slice(5, 7)) - 1]}`;
  const dateOf = (iso: string) => {
    const d = new Date(iso);
    return `${d.getDate()} ${MONTHS[d.getMonth()]}`;
  };
  // Romanian puts "de" between a number and its noun from 20 on (but not for
  // 101-119, 201-219…): "19 episoade", "21 de episoade", "112 serii".
  const de = (x: number) => x >= 20 && (x % 100 === 0 || x % 100 >= 20);
  const qty = (x: number, one: string, many: string) =>
    `${n(x)} ${x === 1 ? one : de(x) ? `de ${many}` : many}`;

  // ── the slides ────────────────────────────────────────────────────────────
  type Slide =
    | 'intro' | 'episodes' | 'hours' | 'top1' | 'top5' | 'genres'
    | 'rhythm' | 'first' | 'rank' | 'manga' | 'compare' | 'social' | 'team' | 'empty' | 'outro';

  const slides = $derived.by((): Slide[] => {
    if (!w) return [];
    if (w.episodes === 0) {
      // a reader's year is the manga; the "no episodes" slide is for the rest
      const s: Slide[] = ['intro', w.chapters > 0 ? 'manga' : 'empty'];
      if (w.previous) s.push('compare');
      s.push('social', 'outro');
      return s;
    }
    const s: Slide[] = ['intro', 'episodes', 'hours'];
    if (w.topSeries.length) s.push('top1');
    if (w.topSeries.length > 1) s.push('top5');
    if (w.topGenres.length) s.push('genres');
    if (w.busiestMonth) s.push('rhythm');
    if (w.first) s.push('first');
    if (w.topPercent) s.push('rank');
    if (w.chapters > 0) s.push('manga');
    if (w.previous) s.push('compare');
    s.push('social');
    if (w.translated + w.verified + w.published > 0) s.push('team');
    s.push('outro');
    return s;
  });

  // Each slide's two glows, taken from the member's theme so the story wears
  // the same colours as the site: the accent and its deep shade, the theme's
  // gold, green and red. The highlight colour is always the theme's accent.
  const GLOW: Record<Slide, [string, string]> = {
    intro: ['var(--accent)', 'var(--accent-strong)'],
    episodes: ['var(--accent-strong)', 'var(--success)'],
    hours: ['var(--accent)', 'var(--warning)'],
    top1: ['var(--success)', 'var(--accent)'],
    top5: ['var(--warning)', 'var(--accent-strong)'],
    genres: ['var(--accent)', 'var(--success)'],
    rhythm: ['var(--accent-strong)', 'var(--warning)'],
    first: ['var(--warning)', 'var(--accent)'],
    rank: ['var(--danger)', 'var(--accent)'],
    social: ['var(--success)', 'var(--accent-strong)'],
    team: ['var(--accent)', 'var(--danger)'],
    manga: ['var(--accent)', 'var(--success)'],
    compare: ['var(--accent-strong)', 'var(--accent)'],
    empty: ['var(--accent-strong)', 'var(--accent)'],
    outro: ['var(--accent)', 'var(--accent-strong)']
  };
  const DURATION: Partial<Record<Slide, number>> = { intro: 5000, top5: 8000, genres: 7500, rhythm: 8500, social: 7500, outro: 0 };
  const dur = (s: Slide) => DURATION[s] ?? 6500; // 0: stays until the member moves on

  let i = $state(0);
  let paused = $state(false);
  let round = $state(0); // bumped on replay, so every slide plays its entrance again
  const cur = $derived(slides[i]);
  const glow = $derived(cur ? GLOW[cur] : GLOW.intro);

  const still =
    typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  function next() {
    if (i < slides.length - 1) i++;
  }
  function prev() {
    if (i > 0) i--;
  }
  function close() {
    wrappedStoryOpen.set(false);
  }
  function replay() {
    i = 0;
    round++;
  }

  // Auto-advance follows the progress bar: when the current segment finishes
  // filling, the next slide comes. Pausing pauses the bar, and so the timer.
  function onFill(e: AnimationEvent) {
    if (e.animationName.includes('fill')) next();
  }

  // tap left/right, hold to pause, swipe
  let downAt = 0, downX = 0, holdTimer: ReturnType<typeof setTimeout> | undefined;
  function onDown(e: PointerEvent) {
    if ((e.target as HTMLElement).closest('button, a')) return;
    downAt = performance.now();
    downX = e.clientX;
    holdTimer = setTimeout(() => (paused = true), 220);
  }
  function onUp(e: PointerEvent) {
    if (!downAt) return;
    clearTimeout(holdTimer);
    const held = performance.now() - downAt;
    const dx = e.clientX - downX;
    downAt = 0;
    if (paused && held >= 220) {
      paused = false;
      return;
    }
    if (Math.abs(dx) > 50) return dx < 0 ? next() : prev();
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    if (e.clientX - r.left < r.width * 0.33) prev();
    else next();
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowRight') next();
    else if (e.key === 'ArrowLeft') prev();
    else if (e.key === 'Escape') close();
    else if (e.key === ' ') {
      e.preventDefault();
      paused = !paused;
    }
  }

  // count up to `to` once the slide is on screen
  function countUp(node: HTMLElement, opts: { to: number; decimals?: number }) {
    const fmt = (v: number) =>
      v.toLocaleString('ro-RO', { minimumFractionDigits: opts.decimals ?? 0, maximumFractionDigits: opts.decimals ?? 0 });
    if (still) {
      node.textContent = fmt(opts.to);
      return;
    }
    let raf = 0;
    const t0 = performance.now() + 350, len = 1400;
    const step = (t: number) => {
      const p = Math.max(0, Math.min(1, (t - t0) / len));
      node.textContent = fmt(opts.to * (1 - Math.pow(1 - p, 3)));
      if (p < 1) raf = requestAnimationFrame(step);
    };
    node.textContent = fmt(0);
    raf = requestAnimationFrame(step);
    return { destroy: () => cancelAnimationFrame(raf) };
  }

  const maxGenre = $derived(w?.topGenres[0]?.count ?? 1);

  // ── the result as an image ────────────────────────────────────────────────
  // Rendered once the story reaches its last slide (lib/wrappedCard.ts), and
  // shown there as is: what the member sees is exactly what gets shared.
  let cardBlob = $state<Blob | null>(null);
  let cardUrl = $state('');
  $effect(() => {
    if (cur !== 'outro' || !w || cardBlob) return;
    renderWrappedCard(w, auth.user?.username ?? '')
      .then((b) => {
        cardBlob = b;
        cardUrl = URL.createObjectURL(b);
      })
      .catch(() => toast.error('Nu am putut pregăti imaginea.'));
  });
  $effect(() => () => {
    if (cardUrl) URL.revokeObjectURL(cardUrl);
  });

  const fileName = $derived(`anime-kage-wrapped-${w?.year ?? 2026}.png`);

  async function copyImage() {
    if (!cardBlob) return;
    try {
      await navigator.clipboard.write([new ClipboardItem({ 'image/png': cardBlob })]);
      // info, not success: success toasts are switched off site-wide (stores/toast.ts),
      // and nothing else on screen says the copy worked
      toast.info('Imaginea a fost copiată. Lipește-o pe Discord cu Ctrl+V.');
    } catch {
      toast.error('Browserul nu permite copierea imaginii. Folosește „Salvează”.');
    }
  }

  function download() {
    if (!cardUrl) return;
    const a = document.createElement('a');
    a.href = cardUrl;
    a.download = fileName;
    a.click();
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="stage" role="dialog" aria-modal="true" aria-label="Anime-Kage Wrapped" style={`--g1:${glow[0]};--g2:${glow[1]}`}>
  <!-- the page behind, dimmed; a click on it closes the story -->
  <button class="scrim" aria-label="Închide Wrapped" onclick={close}></button>

  <div class="frame">
    {#if w && slides.length}
      <button class="arrow left" onclick={prev} disabled={i === 0} aria-label="Slide-ul anterior">‹</button>
    {/if}

    <div
      class="story"
      class:paused
      role="region"
      aria-roledescription="poveste"
      aria-label={w ? `Slide ${i + 1} din ${slides.length}` : 'Wrapped'}
      onpointerdown={onDown}
      onpointerup={onUp}
      onpointercancel={() => { clearTimeout(holdTimer); downAt = 0; paused = false; }}
    >
      <!-- the theme's colours, drifting behind the slide -->
      <div class="bg" aria-hidden="true"><span class="b1"></span><span class="b2"></span></div>

      {#if w}
        <!-- progress: one segment per slide -->
        <div class="bars" aria-hidden="true">
          {#each slides as s, k (k)}
            <span class="seg">
              {#if k < i}
                <span class="fill done"></span>
              {:else if k === i}
                {#key `${round}-${i}`}
                  <span
                    class="fill"
                    class:run={!still && dur(s) > 0}
                    class:done={dur(s) === 0}
                    style={`--t:${dur(s)}ms`}
                    onanimationend={onFill}
                  ></span>
                {/key}
              {/if}
            </span>
          {/each}
        </div>
      {/if}

      <div class="top">
        <img class="logo" src="/logo.png" alt="" width="26" height="26" />
        <span class="brand">Anime-Kage <b>Wrapped {w?.year ?? 2026}</b></span>
        {#if preview}<span class="tag">previzualizare</span>{/if}
        <button class="x" onclick={close} aria-label="Închide">✕</button>
      </div>

      {#if loading}
        <div class="slide"><p class="lead">Se pregătește anul tău…</p></div>
      {:else if closedMsg || !w}
        <div class="slide">
          <p class="kick r" style="--d:0">Anime-Kage Wrapped</p>
          <h1 class="r" style="--d:1">Încă puțin răbdare</h1>
          <p class="lead r" style="--d:2">{closedMsg}</p>
        </div>
      {:else}
        {#key `${round}-${i}`}
          <div class="slide" aria-live="polite">
            {#if cur === 'intro'}
              <img class="hero-logo r pop" style="--d:0" src="/logo.png" alt="Anime-Kage" width="84" height="84" />
              <p class="kick r" style="--d:1">Anime-Kage Wrapped {w.year}</p>
              <h1 class="r big-h" style="--d:2">Salut, {auth.user?.username}!</h1>
              <p class="lead r" style="--d:3">Hai să vedem ce-ai urmărit pe Anime-Kage din {dateOf(w.since)} până azi.</p>
              <p class="hint r" style="--d:5">Mergi mai departe cu săgețile sau atingând marginile. Ține apăsat ca să pui pauză.</p>

            {:else if cur === 'empty'}
              {#if w.gamesPlayed > 0}
                <!-- an Arcade player who watched nothing here: their year was the games -->
                <h1 class="r" style="--d:0">Anul tău a fost în Arcade</h1>
                <p class="lead r" style="--d:1">N-ai vizionat episoade pe site anul acesta, dar ai jucat {n(w.gamesPlayed)} {w.gamesPlayed === 1 ? 'joc' : 'jocuri'}. Iată restul anului tău.</p>
              {:else}
                <h1 class="r" style="--d:0">Anul acesta n-ai pornit încă niciun episod pe site</h1>
                <p class="lead r" style="--d:1">Wrapped-ul se construiește din ce vizionezi pe Anime-Kage. Mai e timp până la final de an!</p>
              {/if}

            {:else if cur === 'episodes'}
              <p class="kick r" style="--d:0">Anul acesta ai dat play la</p>
              <p class="huge r pop" style="--d:1"><span use:countUp={{ to: w.episodes }}>{n(w.episodes)}</span></p>
              <p class="say r" style="--d:2">{w.episodes === 1 ? 'episod' : de(w.episodes) ? 'de episoade' : 'episoade'} pe Anime-Kage</p>
              <p class="lead r" style="--d:3">din {qty(w.series, 'serie', 'serii diferite')}.</p>

            {:else if cur === 'hours'}
              <p class="kick r" style="--d:0">Asta înseamnă cam</p>
              <p class="huge r pop" style="--d:1"><span use:countUp={{ to: Math.round(w.hours) }}>{n(Math.round(w.hours))}</span></p>
              <p class="say r" style="--d:2">{de(Math.round(w.hours)) ? 'de ore' : 'ore'} de anime</p>
              {#if w.hours >= 24}<p class="lead r" style="--d:3">Adică {n(Math.round((w.hours / 24) * 10) / 10)} zile întregi, fără pauză de somn. 😴</p>{/if}
              <p class="fine r" style="--d:5">E o estimare: unde playerul nostru a măsurat timpul l-am folosit pe acela, iar restul l-am socotit la 24 de minute pe episod (95 pentru un film).</p>

            {:else if cur === 'top1'}
              {@const s = w.topSeries[0]}
              <p class="kick r" style="--d:0">Seria ta numărul 1</p>
              {#if s.imageUrl}<img class="poster r fly" style="--d:1" src={mediaUrl(s.imageUrl)} alt="" />{/if}
              <h1 class="r" style="--d:2">{s.title}</h1>
              <p class="lead r" style="--d:3">{qty(s.episodes, 'episod văzut', 'episoade văzute')}. Pur și simplu n-ai mai putut să te oprești.</p>

            {:else if cur === 'top5'}
              <p class="kick r" style="--d:0">Cele 5 serii preferate</p>
              <ol class="list">
                {#each w.topSeries as s, k (s.id)}
                  <li class="r slide-in" style={`--d:${1 + k * 0.6}`}>
                    <span class="no">{k + 1}</span>
                    {#if s.imageUrl}<img src={mediaUrl(s.imageUrl)} alt="" />{/if}
                    <span class="t">{s.title}</span>
                    <span class="c">{s.episodes} ep.</span>
                  </li>
                {/each}
              </ol>

            {:else if cur === 'genres'}
              <p class="kick r" style="--d:0">Genul tău preferat</p>
              <h1 class="r" style="--d:1">{genreRo(w.topGenres[0].name)}</h1>
              <!-- A share of the member's episodes, true for one genre on its own.
                   The genres are not shares of a whole: an episode carries two or
                   three, so percentages across the list would add up past 100. -->
              <p class="lead r" style="--d:1.5">în {Math.round((w.topGenres[0].count / Math.max(1, w.episodes)) * 100)}% din episoadele pe care le-ai văzut</p>
              <ul class="genres">
                {#each w.topGenres as g, k (g.name)}
                  <li class="r" style={`--d:${2 + k * 0.5}`}>
                    <span class="g"><span>{genreRo(g.name)}</span><span class="gn">{qty(g.count, 'episod', 'episoade')}</span></span>
                    <span class="track"><span class="grow" style={`--w:${Math.max(8, (g.count / maxGenre) * 100)}%;--d:${2.4 + k * 0.5}`}></span></span>
                  </li>
                {/each}
              </ul>
              <p class="g-note r" style={`--d:${2.6 + w.topGenres.length * 0.5}`}>Barele numără episoadele din fiecare gen. Un episod poate avea mai multe genuri.</p>

            {:else if cur === 'rhythm'}
              <p class="kick r" style="--d:0">Ritmul tău</p>
              {#if w.busiestMonth}
                <p class="say r" style="--d:1">Cea mai plină lună a fost <b>{monthName(w.busiestMonth.name)}</b>, cu {qty(w.busiestMonth.count, 'episod', 'episoade')}.</p>
              {/if}
              {#if w.busiestDay}
                <p class="say r" style="--d:2.2">Pe <b>{dayName(w.busiestDay.name)}</b> ai stabilit recordul: {qty(w.busiestDay.count, 'episod', 'episoade')} într-o singură zi.</p>
              {/if}
              {#if w.favWeekday && w.peakHour !== undefined}
                <p class="say r" style="--d:3.4">Te uiți cel mai des <b>{WEEKDAYS[w.favWeekday]}</b>, de obicei pe la <b>ora {w.peakHour}</b>.</p>
              {/if}

            {:else if cur === 'first'}
              <p class="kick r" style="--d:0">Unde a început totul</p>
              <p class="say r" style="--d:1">Primul episod din anul acesta:</p>
              <h1 class="r" style="--d:2">{w.first?.title}</h1>
              <p class="lead r" style="--d:3">episodul {w.first?.episode}, pe {w.first ? dateOf(w.first.at) : ''}.</p>

            {:else if cur === 'rank'}
              <p class="kick r" style="--d:0">Ești printre cei mai activi</p>
              <p class="huge r pop" style="--d:1">Top <span use:countUp={{ to: w.topPercent ?? 0 }}>{w.topPercent}</span>%</p>
              <p class="lead r" style="--d:2">dintre cei {qty(w.watchers, 'membru', 'membri')} care s-au uitat la anime pe Anime-Kage anul acesta.</p>

            {:else if cur === 'manga'}
              <p class="kick r" style="--d:0">Ai citit și manga</p>
              <p class="huge r pop" style="--d:1"><span use:countUp={{ to: w.chapters }}>{n(w.chapters)}</span></p>
              <p class="lead r" style="--d:2">{w.chapters === 1 ? 'capitol' : 'capitole'} din {qty(w.mangaSeries, 'serie', 'serii')}</p>
              {#if w.topManga.length}
                <ol class="mlist">
                  {#each w.topManga as m, k (m.id)}
                    <li class="r" style={`--d:${2.6 + k * 0.4}`}><span class="mt">{m.title}</span><span class="mn">{qty(m.episodes, 'capitol', 'capitole')}</span></li>
                  {/each}
                </ol>
              {/if}

            {:else if cur === 'compare' && w.previous}
              {@const p = w.previous}
              <p class="kick r" style="--d:0">Față de {p.year}</p>
              <div class="cmp">
                {#each [[w.episodes, p.episodes, 'episoade'], [Math.round(w.hours), Math.round(p.hours), 'ore'], [w.chapters, p.chapters, 'capitole de manga']] as [now, before, label], k (label)}
                  {#if Number(now) > 0 || Number(before) > 0}
                    <div class="cmp-row r" style={`--d:${1 + k * 0.5}`}>
                      <span class="cmp-k">{label}</span>
                      <span class="cmp-v">{n(Number(before))} → <b>{n(Number(now))}</b></span>
                      <span class="cmp-d" class:up={Number(now) >= Number(before)}>
                        {Number(before) > 0
                          ? `${Number(now) >= Number(before) ? '+' : '−'}${Math.abs(Math.round(((Number(now) - Number(before)) / Number(before)) * 100))}%`
                          : 'nou'}
                      </span>
                    </div>
                  {/if}
                {/each}
              </div>

            {:else if cur === 'social'}
              <p class="kick r" style="--d:0">Activitatea ta</p>
              <div class="grid">
                {#each [[w.comments, 'comentarii'], [w.reviews, 'recenzii'], [w.chat, 'mesaje în chat'], [w.forum, 'postări pe forum'], [w.gamesPlayed, 'jocuri în Arcade'], [w.badges, 'insigne'], [w.pokemon, 'Pokémoni ieșiți din ou']] as [v, label], k (label)}
                  <div class="cell r" class:zero={!v} style={`--d:${1 + k * 0.35}`}>
                    <span class="v">{n(Number(v))}</span><span class="k">{label}</span>
                  </div>
                {/each}
              </div>

            {:else if cur === 'team'}
              <p class="kick r" style="--d:0">Pentru echipă</p>
              <h1 class="r" style="--d:1">Mulțumim!</h1>
              <div class="grid">
                {#if w.translated}<div class="cell r" style="--d:2"><span class="v">{n(w.translated)}</span><span class="k">traduse</span></div>{/if}
                {#if w.verified}<div class="cell r" style="--d:2.4"><span class="v">{n(w.verified)}</span><span class="k">verificate</span></div>{/if}
                {#if w.published}<div class="cell r" style="--d:2.8"><span class="v">{n(w.published)}</span><span class="k">publicate</span></div>{/if}
              </div>
              <p class="lead r" style="--d:3.4">Fără munca voastră n-ar exista nimic din toate astea.</p>

            {:else if cur === 'outro'}
              <div class="res">
                <div class="res-head r" style="--d:0">
                  <img src="/logo.png" alt="" width="30" height="30" />
                  <p class="kick">Rezultatul tău · {w.year}</p>
                </div>
                <p class="res-name r" style="--d:0.4">{auth.user?.username}</p>

                <div class="tiles r" style="--d:0.8">
                  <div><span class="v">{n(w.episodes)}</span><span class="k">{w.episodes === 1 ? 'episod' : 'episoade'}</span></div>
                  <div><span class="v">≈{n(Math.round(w.hours))}</span><span class="k">ore</span></div>
                  {#if w.topPercent}
                    <div><span class="v">{w.topPercent}%</span><span class="k">top membri</span></div>
                  {:else}
                    <div><span class="v">{n(w.series)}</span><span class="k">serii</span></div>
                  {/if}
                </div>

                {#if w.topSeries.length}
                  <p class="res-label r" style="--d:1.2">Seriile de top</p>
                  <ol class="res-list">
                    {#each w.topSeries as s, k (s.id)}
                      <li class="r" style={`--d:${1.4 + k * 0.25}`}>
                        <span class="no">{k + 1}</span>
                        {#if s.imageUrl}<img src={mediaUrl(s.imageUrl)} alt="" />{:else}<span class="ph"></span>{/if}
                        <span class="t">{s.title}</span>
                        <span class="c">{s.episodes} ep.</span>
                      </li>
                    {/each}
                  </ol>
                {/if}

                {#if w.topGenres.length}
                  <p class="res-label r" style="--d:2.8">Genuri preferate</p>
                  <div class="chips r" style="--d:3">
                    {#each w.topGenres as g, k (g.name)}<span class:first={k === 0}>{genreRo(g.name)}</span>{/each}
                  </div>
                {/if}
              </div>

              <div class="share-bar r" style="--d:3.4">
                <div class="share">
                  <button class="act primary" onclick={download} disabled={!cardBlob}><svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12m0 0l-4.5-4.5M12 15l4.5-4.5M5 21h14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>Salvează</button>
                  <button class="act" onclick={copyImage} disabled={!cardBlob}><svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9h10v12H9zM5 15V3h10" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>Copiază</button>
                </div>
                <p class="share-note">Se distribuie ca imagine, pentru Discord sau Instagram.</p>
                <div class="after">
                  <button class="link" onclick={replay}>↺ Vezi din nou</button>
                  <span aria-hidden="true">·</span>
                  <button class="link" onclick={close}>Închide</button>
                </div>
              </div>
            {/if}
          </div>
        {/key}
      {/if}
    </div>

    {#if w && slides.length}
      <button class="arrow right" onclick={next} disabled={i === slides.length - 1} aria-label="Slide-ul următor">›</button>
    {/if}
  </div>
</div>

<style>
  /* Over the page, which stays visible behind: above the header and the chat
     (overlays sit at --z-overlay), below the toasts so "copied" still shows. */
  .stage {
    position: fixed; inset: 0; z-index: calc(var(--z-overlay) + 50);
    display: grid; place-items: center;
    color: var(--text-primary);
    animation: fade-in 0.35s ease both;
  }
  .scrim {
    position: absolute; inset: 0; border: 0; padding: 0; cursor: default;
    background: color-mix(in srgb, var(--ink-900, #000) 62%, transparent);
    backdrop-filter: blur(6px); -webkit-backdrop-filter: blur(6px);
  }
  @keyframes fade-in { from { opacity: 0; } }

  .frame { position: relative; display: flex; align-items: center; gap: 18px; }

  /* a phone-shaped card */
  .story {
    position: relative; overflow: hidden;
    width: min(calc(100vw - 32px), calc(min(92dvh, 860px) * 0.5625)); height: min(92dvh, 860px);
    border-radius: 18px;
    background: var(--surface-raised);
    border: 1px solid var(--border-default);
    box-shadow: var(--shadow-3);
    touch-action: pan-y; user-select: none; -webkit-user-select: none;
    animation: rise-in 0.45s cubic-bezier(0.2, 0.8, 0.25, 1) both;
  }
  @keyframes rise-in { from { opacity: 0; transform: translateY(24px) scale(0.97); } }

  .arrow {
    width: 46px; height: 46px; border-radius: 50%; cursor: pointer; flex: 0 0 auto;
    border: 1px solid var(--border-default); background: var(--surface-overlay); color: var(--text-primary);
    font-size: 1.6rem; line-height: 1; display: grid; place-items: center; box-shadow: var(--shadow-2);
  }
  .arrow:hover:not(:disabled) { border-color: var(--accent); color: var(--accent); }
  .arrow:disabled { opacity: 0.3; cursor: default; }
  .arrow:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }

  /* on a phone the card fills the screen and the arrows sit on its edges */
  @media (max-width: 600px) {
    .frame { gap: 0; }
    .story { width: 100vw; height: 100dvh; border-radius: 0; border: 0; }
    .arrow { position: absolute; z-index: 5; width: 38px; height: 38px; top: auto; bottom: 22px; font-size: 1.3rem; }
    .arrow.left { left: 16px; }
    .arrow.right { right: 16px; }
  }

  /* the theme's colours drifting behind the slide */
  .bg span { position: absolute; border-radius: 50%; filter: blur(55px); opacity: 0.5; transition: background-color 0.8s ease; }
  .bg .b1 { width: 75%; height: 45%; left: -18%; top: -8%; background: var(--g1); animation: drift1 14s ease-in-out infinite alternate; }
  .bg .b2 { width: 65%; height: 42%; right: -22%; bottom: 0; background: var(--g2); animation: drift2 17s ease-in-out infinite alternate; }
  @keyframes drift1 { to { transform: translate(25%, 35%) scale(1.15); } }
  @keyframes drift2 { to { transform: translate(-30%, -25%) scale(1.2); } }

  .bars { position: absolute; top: 12px; left: 12px; right: 12px; display: flex; gap: 4px; z-index: 3; }
  .seg { flex: 1; height: 3px; border-radius: 3px; background: color-mix(in srgb, var(--text-primary) 25%, transparent); overflow: hidden; }
  .fill { display: block; height: 100%; width: 0; background: var(--text-primary); }
  .fill.done { width: 100%; }
  .fill.run { animation: fill var(--t) linear forwards; }
  .paused .fill.run { animation-play-state: paused; }
  @keyframes fill { to { width: 100%; } }

  .top { position: absolute; top: 24px; left: 14px; right: 12px; display: flex; align-items: center; gap: 8px; z-index: 3; }
  .logo { width: 26px; height: 26px; }
  .brand { font-size: 0.82rem; color: var(--text-muted); }
  .brand b { color: var(--text-primary); }
  .tag { font-size: 0.68rem; padding: 2px 8px; border-radius: 99px; background: color-mix(in srgb, var(--accent) 22%, transparent); color: var(--text-primary); }
  .x {
    margin-left: auto; width: 34px; height: 34px; border-radius: 50%; border: 1px solid var(--border-default); cursor: pointer;
    background: var(--surface-overlay); color: var(--text-primary); font-size: 0.95rem;
  }
  .x:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }

  .slide {
    position: absolute; inset: 0; z-index: 2;
    padding: 84px 26px 76px;
    display: flex; flex-direction: column; justify-content: center; gap: 14px;
  }
  .hero-logo { width: 84px; height: 84px; filter: drop-shadow(0 8px 24px color-mix(in srgb, var(--accent) 45%, transparent)); }
  .kick { margin: 0; font-family: var(--font-mono); font-size: 0.75rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.14em; color: var(--accent); }
  h1 { margin: 0; font-family: var(--font-display); line-height: 1.08; text-wrap: balance; color: var(--text-primary); }
  h1 { font-size: clamp(1.8rem, 6.5vw, 2.4rem); }
  .big-h { font-size: clamp(2.3rem, 9vw, 3rem); }
  .lead { margin: 0; font-size: 1.05rem; line-height: 1.5; color: var(--text-muted); }
  .say { margin: 0; font-size: 1.3rem; line-height: 1.4; font-weight: 600; }
  .say b { color: var(--accent); }
  .huge {
    margin: 0; font-family: var(--font-display); font-weight: 700; line-height: 0.95;
    font-size: clamp(4.3rem, 21vw, 6.6rem); color: var(--accent); font-variant-numeric: tabular-nums;
  }
  .fine { margin: 12px 0 0; font-size: 0.76rem; line-height: 1.45; color: var(--text-faint); }
  .hint { margin: 26px 0 0; font-size: 0.78rem; color: var(--text-faint); }

  .poster { width: 56%; max-width: 230px; aspect-ratio: 2 / 3; object-fit: cover; border-radius: 12px; box-shadow: var(--shadow-3); align-self: center; }

  .list { list-style: none; margin: 4px 0 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
  .list li { display: grid; grid-template-columns: 1.8rem 44px minmax(0, 1fr) auto; gap: 12px; align-items: center; }
  .list .no { font-family: var(--font-display); font-size: 1.6rem; font-weight: 700; color: var(--accent); }
  .list img { width: 44px; height: 62px; object-fit: cover; border-radius: 6px; }
  .list .t { font-weight: 700; line-height: 1.25; overflow-wrap: anywhere; }
  .list .c { font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-muted); white-space: nowrap; }

  .mlist { list-style: none; margin: 18px 0 0; padding: 0; display: grid; gap: 10px; counter-reset: m; }
  .mlist li { display: flex; justify-content: space-between; gap: 12px; align-items: baseline; font-weight: 700; }
  .mlist .mn { font-weight: 500; font-size: 0.82rem; color: var(--text-muted); white-space: nowrap; }
  .cmp { display: grid; gap: 14px; margin-top: 14px; }
  .cmp-row { display: grid; grid-template-columns: 1fr auto auto; align-items: baseline; gap: 12px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
  .cmp-k { color: var(--text-muted); }
  .cmp-v { font-variant-numeric: tabular-nums; }
  .cmp-v b { font-size: 1.4rem; }
  .cmp-d { font-weight: 700; color: var(--danger); font-variant-numeric: tabular-nums; }
  .cmp-d.up { color: var(--success); }
  .genres { list-style: none; margin: 8px 0 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
  .genres .g { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; font-weight: 700; margin-bottom: 5px; }
  .genres .gn { font-weight: 500; font-size: 0.82rem; color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .g-note { margin: 14px 0 0; font-size: 0.78rem; color: var(--text-faint); }
  .track { display: block; height: 14px; border-radius: 99px; background: var(--surface-inset); overflow: hidden; }
  .grow { display: block; height: 100%; width: var(--w); border-radius: 99px; background: var(--accent); transform-origin: left; animation: grow 0.9s cubic-bezier(0.2, 0.8, 0.25, 1) calc(var(--d) * 0.3s) both; }
  @keyframes grow { from { transform: scaleX(0); } }

  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 16px; margin-top: 6px; }
  .cell { display: flex; flex-direction: column; }
  .cell .v { font-family: var(--font-display); font-size: 2.1rem; font-weight: 700; line-height: 1; color: var(--accent); }
  .cell .k { font-size: 0.88rem; color: var(--text-muted); }
  .cell.zero .v { color: var(--text-faint); }

  /* the last slide: the result, then the ways to share it (as an image) */
  .slide:has(.res) { justify-content: flex-start; padding-top: 74px; padding-bottom: 20px; gap: 0; }
  .res { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; justify-content: safe center; gap: 10px; scrollbar-width: none; }
  .res-head { display: flex; align-items: center; gap: 10px; }
  .res-name { margin: 0; font-family: var(--font-display); font-size: 2rem; font-weight: 700; line-height: 1.1; overflow-wrap: anywhere; }
  .tiles { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .tiles > div {
    display: flex; flex-direction: column; gap: 2px; padding: 12px 10px; border-radius: 12px;
    background: color-mix(in srgb, var(--surface-inset) 80%, transparent); border: 1px solid var(--border-subtle);
  }
  .tiles .v { font-family: var(--font-display); font-size: 1.65rem; font-weight: 700; line-height: 1; color: var(--accent); font-variant-numeric: tabular-nums; }
  .tiles .k { font-size: 0.78rem; color: var(--text-muted); }
  .res-label { margin: 6px 0 0; font-family: var(--font-mono); font-size: 0.68rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.12em; color: var(--text-faint); }
  .res-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 7px; }
  .res-list li { display: grid; grid-template-columns: 1.1rem 30px minmax(0, 1fr) auto; gap: 10px; align-items: center; }
  .res-list .no { font-family: var(--font-display); font-weight: 700; color: var(--text-faint); text-align: right; }
  .res-list li:first-child .no { color: var(--accent); }
  .res-list img, .res-list .ph { width: 30px; height: 42px; object-fit: cover; border-radius: 5px; background: var(--surface-inset); }
  .res-list .t { font-size: 0.92rem; font-weight: 600; line-height: 1.25; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .res-list li:first-child .t { font-weight: 700; }
  .res-list .c { font-family: var(--font-mono); font-size: 0.75rem; color: var(--text-muted); white-space: nowrap; }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chips span { font-size: 0.82rem; padding: 4px 11px; border-radius: 99px; border: 1px solid var(--border-default); color: var(--text-muted); }
  .chips span.first { background: var(--accent); border-color: var(--accent); color: var(--on-accent); font-weight: 700; }

  .share-bar { flex: 0 0 auto; padding-top: 12px; margin-top: 8px; border-top: 1px solid var(--border-subtle); display: flex; flex-direction: column; gap: 8px; }
  /* two buttons, centred under the card */
  .share { display: flex; justify-content: center; gap: 8px; }
  .share .act { flex: 0 1 11rem; }
  .act {
    display: flex; align-items: center; justify-content: center; gap: 6px; padding: 10px 6px; border-radius: 12px; cursor: pointer;
    font: inherit; font-size: 0.88rem; font-weight: 700; white-space: nowrap;
    background: var(--surface-overlay); color: var(--text-primary); border: 1px solid var(--border-default);
  }
  .act .ico { width: 16px; height: 16px; flex: 0 0 auto; }
  .act.primary { background: var(--accent); color: var(--on-accent); border-color: var(--accent); }
  .act:hover:not(:disabled) { border-color: var(--accent); }
  .act:disabled { opacity: 0.5; cursor: default; }
  .act:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .share-note { margin: 0; text-align: center; font-size: 0.74rem; color: var(--text-faint); }
  .after { display: flex; justify-content: center; align-items: center; gap: 10px; color: var(--text-faint); font-size: 0.88rem; }
  .link { background: none; border: 0; padding: 4px; color: var(--text-muted); font: inherit; cursor: pointer; }
  .link:hover { color: var(--text-primary); }
  .link:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px; }
  /* on a phone the arrows sit at the bottom corners: keep the buttons clear of them */
  @media (max-width: 600px) {
    .slide:has(.res) { padding-bottom: 72px; }
    .res { gap: 8px; }
    .res-name { font-size: 1.7rem; }
    .tiles > div { padding: 10px 8px; }
    .res-list { gap: 5px; }
    .res-list img, .res-list .ph { width: 26px; height: 36px; }
  }

  /* entrances: each element rises in after its own delay (--d, in steps) */
  .r { animation: rise 0.7s cubic-bezier(0.2, 0.8, 0.25, 1) calc(var(--d, 0) * 0.32s) both; }
  .r.pop { animation-name: pop; animation-duration: 0.8s; }
  .r.fly { animation-name: fly; animation-duration: 0.9s; }
  .r.slide-in { animation-name: slidein; }
  @keyframes rise { from { opacity: 0; transform: translateY(26px); } }
  @keyframes pop { 0% { opacity: 0; transform: scale(0.6); } 70% { transform: scale(1.06); } }
  @keyframes fly { from { opacity: 0; transform: translateY(60px) rotate(-8deg) scale(0.8); } }
  @keyframes slidein { from { opacity: 0; transform: translateX(-40px); } }

  @media (prefers-reduced-motion: reduce) {
    .stage, .story, .r, .grow, .bg span { animation: none; }
  }
</style>
