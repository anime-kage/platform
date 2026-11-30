<script lang="ts">
  import { goto } from '$app/navigation';
  import PosterCard from '$lib/components/PosterCard.svelte';
  import { animeHref, mangaHref, genreRo } from '$lib/types';

  let { data } = $props();

  // The catalog's own filters (an, sezon, studio) are anime-only concepts, so
  // the one control here is the one a mixed result set actually needs.
  let kind = $state<'all' | 'anime' | 'manga'>('all');
  const showAnime = $derived(kind !== 'manga');
  const showManga = $derived(kind !== 'anime');
  const shown = $derived(
    (showAnime ? data.anime.length : 0) + (showManga ? data.manga.length : 0)
  );

  // The search box sits on the page itself, so a phone (whose header has no
  // search) can search and refine here. Recent searches stay on this device.
  const RECENT_KEY = 'ak-recent-search';
  let term = $state('');
  let recent = $state<string[]>([]);
  $effect(() => {
    term = data.q;
  });
  $effect(() => {
    try {
      const list: string[] = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');
      const q = data.q;
      // a local first: reading `recent` back here would make this effect
      // depend on what it writes, and it would run itself in a loop
      const next = q ? [q, ...list.filter((x) => x.toLowerCase() !== q.toLowerCase())].slice(0, 8) : list;
      if (q) localStorage.setItem(RECENT_KEY, JSON.stringify(next));
      recent = next;
    } catch {
      recent = [];
    }
  });
  function clearRecent() {
    recent = [];
    try { localStorage.removeItem(RECENT_KEY); } catch {}
  }
  function submit(e: SubmitEvent) {
    e.preventDefault();
    const q = term.trim();
    if (q) goto(`/cauta?q=${encodeURIComponent(q)}`);
  }

  // MAL's genre names, as the catalogue's ?gen= filter takes them
  const GENRES = ['Action', 'Adventure', 'Comedy', 'Drama', 'Fantasy', 'Romance', 'Sci-Fi',
    'Slice of Life', 'Mystery', 'Supernatural', 'Sports', 'Horror', 'Suspense', 'Award Winning'];
</script>

<svelte:head><title>{data.q ? `Căutare: ${data.q}` : 'Caută'} · Anime-Kage</title></svelte:head>

<div class="container browse">
  <form class="sbox" role="search" onsubmit={submit}>
    <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="m16 16 4.5 4.5" /></svg>
    <!-- svelte-ignore a11y_autofocus -->
    <input
      type="search"
      bind:value={term}
      placeholder="Caută anime sau manga"
      aria-label="Caută anime sau manga"
      enterkeyhint="search"
      autofocus={!data.q}
    />
  </form>

  {#if !data.q}
    {#if recent.length}
      <div class="sect-row">
        <h2 class="sect">Căutări recente</h2>
        <button class="clear" onclick={clearRecent}>Șterge</button>
      </div>
      <div class="chips">
        {#each recent as r (r)}
          <a class="chip" href={`/cauta?q=${encodeURIComponent(r)}`}>{r}</a>
        {/each}
      </div>
    {/if}
    <h2 class="sect spaced-s">Genuri</h2>
    <div class="chips">
      {#each GENRES as g (g)}
        <a class="chip" href={`/anime?gen=${encodeURIComponent(g)}`}>{genreRo(g)}</a>
      {/each}
    </div>
    <div class="quick">
      <a href="/anime">Tot catalogul anime</a>
      <a href="/manga">Tot catalogul manga</a>
    </div>
  {:else}
  <header class="top">
    <div>
      <p class="cat-kicker">Căutare</p>
      <h1>{data.q}</h1>
    </div>

    <div class="controls">
      <div class="control">
        <span class="kicker">Tip</span>
        <select class="fsel" bind:value={kind}>
          <option value="all">Toate ({data.anime.length + data.manga.length})</option>
          <option value="anime">Anime ({data.anime.length})</option>
          <option value="manga">Manga ({data.manga.length})</option>
        </select>
      </div>
    </div>
  </header>

  <p class="count">{shown} rezultate&nbsp;pentru „{data.q}"</p>

  {#if shown === 0}
    <p class="empty">Niciun rezultat. Încearcă alt titlu.</p>
  {/if}

  {#if showAnime && data.anime.length}
    <h2 class="sect">Anime <span class="sect-n">{data.anime.length}</span></h2>
    <div class="grid">
      {#each data.anime as a (a.id)}
        <PosterCard {a} href={animeHref(a)} />
      {/each}
    </div>
  {/if}

  {#if showManga && data.manga.length}
    <h2 class="sect" class:spaced={showAnime && data.anime.length > 0}>
      Manga <span class="sect-n">{data.manga.length}</span>
    </h2>
    <div class="grid">
      {#each data.manga as m (m.id)}
        <PosterCard a={m} href={mangaHref(m)} />
      {/each}
    </div>
  {/if}
  {/if}
</div>

<style>
  /* Deliberately the catalog's own shell — same .top rule, same kicker, same
     count line, same grid. Search results are part of the catalog, not a
     separate kind of page, and the previous bespoke styling made them look
     like one. */
  .browse { padding-block: var(--space-6) var(--space-8); }

  .top {
    display: flex; align-items: flex-end; justify-content: space-between;
    flex-wrap: wrap; gap: var(--space-4); margin-bottom: var(--space-5);
    padding-bottom: 18px; border-bottom: 2px solid var(--text-primary);
  }
  .cat-kicker { font-size: var(--fs-caption); font-weight: var(--fw-bold); color: var(--accent); }
  .top h1 {
    font-size: clamp(2rem, 1.6rem + 1.8vw, 2.625rem);
    letter-spacing: -0.02em; line-height: 1; margin-top: 10px;
    overflow-wrap: anywhere;
  }

  .controls { display: flex; align-items: center; gap: var(--space-4); flex-wrap: wrap; }
  .control { display: flex; align-items: center; gap: 8px; }
  .fsel {
    padding: 8px 10px; min-width: 108px; max-width: 190px;
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md); color: var(--text-primary); cursor: pointer;
    font-size: var(--fs-caption); font-family: var(--font-body); outline: none;
  }

  .count {
    font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted);
    margin: var(--space-4) 0 var(--space-5);
  }
  .empty { color: var(--text-muted); }

  .sect {
    display: flex; align-items: center; gap: 10px;
    font-family: var(--font-mono); font-size: var(--fs-micro);
    letter-spacing: 0.14em; text-transform: uppercase;
    color: var(--text-faint); font-weight: var(--fw-regular);
    margin: 0 0 var(--space-4);
  }
  .sect.spaced { margin-top: var(--space-7); }
  .sect-n {
    font-size: var(--fs-micro); color: var(--text-muted);
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm); padding: 1px 7px; letter-spacing: 0;
  }

  .sbox {
    display: flex; align-items: center; gap: 10px;
    margin-bottom: var(--space-5); padding: 0 14px; min-height: 50px;
    background: var(--surface-raised); border: 1px solid var(--border-default);
    border-radius: var(--radius-md);
  }
  .sbox:focus-within { border-color: var(--accent); }
  .sbox svg { width: 20px; height: 20px; flex: none; fill: none; stroke: var(--text-faint); stroke-width: 2; stroke-linecap: round; }
  .sbox input {
    flex: 1; min-width: 0; background: none; border: none; outline: none;
    color: var(--text-primary); font: inherit; font-size: 1rem; /* 16px: iOS does not zoom */
  }
  .sect-row { display: flex; align-items: baseline; justify-content: space-between; }
  .clear { background: none; border: none; color: var(--accent); font-size: var(--fs-caption); cursor: pointer; }
  .spaced-s { margin-top: var(--space-6); }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; }
  .chip {
    display: inline-flex; align-items: center; min-height: 40px; padding: 0 14px;
    border-radius: 999px; border: 1px solid var(--border-default);
    background: var(--surface-raised); color: var(--text-primary);
    font-size: var(--fs-small); text-decoration: none;
  }
  .chip:hover { border-color: var(--accent); }
  .quick { display: grid; gap: 8px; margin-top: var(--space-6); }
  .quick a { color: var(--accent); text-decoration: none; padding: 8px 0; }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: var(--space-4);
  }
</style>
