<script lang="ts">
  /*
    The guest version of a series page, for the few series marked public
    (anime.public_page). It exists to be found in search and to lead a visitor
    to the invitation, so it carries the words Romanian viewers search with
    ("subtitrat în română") in the title, the description and the headings.

    It shows what the API's public endpoint sends and nothing more: poster,
    description, seasons and episode titles. Episodes are listed but not
    playable; watching needs an account.
  */
  import { page } from '$app/state';
  import { mediaUrl } from '$lib/media';
  import type { PublicSeries } from '$lib/server/api';

  let { series }: { series: PublicSeries } = $props();

  // Same link as the landing page: the Discord server is the only way in.
  const DISCORD_INVITE = 'https://discord.com/invite/dWWWdcrrQk';

  const SEASON: Record<string, string> = { winter: 'iarnă', spring: 'primăvară', summer: 'vară', fall: 'toamnă' };
  const STATUS: Record<string, string> = { airing: 'în difuzare', completed: 'încheiat', upcoming: 'în curând' };

  const name = $derived(series.titleRomanian || series.titleEnglish || series.title);
  const n = $derived(series.episodes.length);
  const epWord = $derived(n === 1 ? 'episod' : 'episoade');
  const url = $derived(`${page.url.origin}/anime/${series.slug}`);
  const image = $derived(series.imageUrl ? mediaUrl(series.imageUrl) : '');
  const synopsis = $derived((series.synopsis ?? '').trim());

  // ~155 characters: the part of a description a results page shows.
  const description = $derived.by(() => {
    const lead = `Urmărește ${name} subtitrat în română pe Anime-Kage: ${n} ${epWord} cu subtitrare în limba română.`;
    const rest = synopsis.replace(/\s+/g, ' ');
    const full = rest ? `${lead} ${rest}` : lead;
    return full.length > 158 ? full.slice(0, 155).replace(/\s+\S*$/, '') + '…' : full;
  });

  const meta = $derived(
    [
      series.year && series.season ? `${SEASON[series.season] ?? series.season} ${series.year}` : series.year,
      `${n} ${epWord}`,
      series.studios[0],
      STATUS[series.status]
    ].filter(Boolean)
  );

  const schema = $derived({
    '@context': 'https://schema.org',
    '@type': 'TVSeries',
    name,
    alternateName: [series.title, series.titleEnglish].filter((t) => t && t !== name),
    description: synopsis || description,
    url,
    ...(image ? { image } : {}),
    genre: series.genres,
    numberOfEpisodes: n,
    ...(series.year ? { startDate: String(series.year) } : {}),
    ...(series.studios[0] ? { productionCompany: { '@type': 'Organization', name: series.studios[0] } } : {})
  });

  const loginHref = $derived(`/login?redirect=${encodeURIComponent(`/anime/${series.slug}`)}`);
</script>

<svelte:head>
  <title>{name} subtitrat în română · Anime-Kage</title>
  <meta name="description" content={description} />
  <link rel="canonical" href={url} />
  <meta property="og:type" content="video.tv_show" />
  <meta property="og:site_name" content="Anime-Kage" />
  <meta property="og:locale" content="ro_RO" />
  <meta property="og:title" content={`${name} subtitrat în română`} />
  <meta property="og:description" content={description} />
  <meta property="og:url" content={url} />
  {#if image}<meta property="og:image" content={image} />{/if}
  <meta name="twitter:card" content="summary_large_image" />
  <meta name="twitter:title" content={`${name} subtitrat în română`} />
  {@html `<script type="application/ld+json">${JSON.stringify(schema).replace(/</g, '\\u003c')}<\/script>`}
</svelte:head>

<article class="ps">
  <header class="hero">
    {#if image}
      <img class="poster" src={image} alt={`Poster ${name}`} width="230" height="330" />
    {/if}
    <div class="hero-text">
      <p class="kick">Anime subtitrat în română</p>
      <h1>{name} <span class="sub">subtitrat în română</span></h1>
      {#if name !== series.title}<p class="orig">{series.title}</p>{/if}
      <p class="meta">{meta.join(' · ')}</p>
      {#if series.genres.length}
        <ul class="genres" aria-label="Genuri">
          {#each series.genres as g (g)}<li>{g}</li>{/each}
        </ul>
      {/if}
      {#if synopsis}
        <div class="synopsis">
          {#each synopsis.split(/\n{2,}/) as para, i (i)}<p>{para}</p>{/each}
        </div>
      {/if}
    </div>
  </header>

  <section class="cta" aria-labelledby="cta-title">
    <h2 id="cta-title">Vezi toate episoadele {name} subtitrate în română</h2>
    <p>
      Anime-Kage este o comunitate românească de anime și manga, pe bază de invitație. Toate cele
      {n} {epWord} sunt disponibile cu subtitrare în limba română pentru membri. Invitația se cere
      pe Discord și este gratuită.
    </p>
    <div class="actions">
      <a class="btn fill" href={DISCORD_INVITE} target="_blank" rel="noopener noreferrer">Cere acces pe Discord</a>
      <a class="btn ghost" href="/register">Am o invitație</a>
      <a class="btn ghost" href={loginHref}>Am deja cont</a>
    </div>
  </section>

  {#if series.seasons.length > 1}
    <section aria-labelledby="seasons-title">
      <h2 id="seasons-title">Sezoane</h2>
      <ol class="seasons">
        {#each series.seasons as s, i (i)}
          <li class:current={s.current}>
            {#if s.public && s.slug && !s.current}
              <a href={`/anime/${s.slug}`}>{s.title}</a>
            {:else}
              <span>{s.title}</span>
            {/if}
            {#if s.year}<span class="yr">{s.year}</span>{/if}
          </li>
        {/each}
      </ol>
    </section>
  {/if}

  {#if n}
    <section aria-labelledby="eps-title">
      <h2 id="eps-title">Episoade {name} subtitrate în română</h2>
      <ol class="eps">
        {#each series.episodes as e (e.number)}
          <li>
            <span class="num">Episodul {e.number}</span>
            {#if e.title}<span class="t">{e.title}</span>{/if}
            <span class="lock" title="Disponibil pentru membri">pentru membri</span>
          </li>
        {/each}
      </ol>
    </section>
  {/if}
</article>

<style>
  .ps { max-width: 1040px; margin: 0 auto; padding: 32px 20px 64px; display: flex; flex-direction: column; gap: 36px; }
  .hero { display: grid; grid-template-columns: 230px minmax(0, 1fr); gap: 32px; align-items: start; }
  .poster { width: 230px; height: auto; border-radius: 10px; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.35); background: var(--surface-raised); }
  .hero-text { min-width: 0; display: flex; flex-direction: column; gap: 10px; }
  .kick { margin: 0; font-family: var(--font-mono); font-size: var(--fs-micro); text-transform: uppercase; letter-spacing: 0.08em; color: var(--accent); }
  h1 { margin: 0; font-family: var(--font-display); font-size: clamp(1.8rem, 4vw, 2.6rem); line-height: 1.1; text-wrap: balance; color: var(--text-primary); }
  h1 .sub { display: block; font-size: 0.55em; font-style: italic; color: var(--text-muted); margin-top: 6px; }
  .orig { margin: 0; color: var(--text-muted); font-size: var(--fs-small); }
  .meta { margin: 0; font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-muted); }
  .genres { list-style: none; margin: 4px 0 0; padding: 0; display: flex; flex-wrap: wrap; gap: 6px; }
  .genres li { font-size: var(--fs-micro); padding: 3px 10px; border-radius: var(--radius-pill); border: 1px solid var(--border-default); color: var(--text-muted); }
  .synopsis { max-width: 65ch; line-height: 1.65; color: var(--text-primary); }
  .synopsis p { margin: 0 0 10px; }

  .cta { padding: 24px; border-radius: var(--radius-lg); background: var(--surface-raised); border: 1px solid var(--border-subtle); display: flex; flex-direction: column; gap: 12px; }
  .cta p { margin: 0; max-width: 70ch; line-height: 1.6; color: var(--text-muted); }
  .actions { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 4px; }

  h2 { margin: 0 0 14px; font-family: var(--font-display); font-size: 1.35rem; text-wrap: balance; color: var(--text-primary); }
  .cta h2 { margin: 0; }

  .seasons { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 8px; }
  .seasons li { display: flex; align-items: baseline; gap: 8px; padding: 8px 14px; border-radius: 8px; border: 1px solid var(--border-subtle); background: var(--surface-inset); }
  .seasons li.current { border-color: var(--accent); }
  .seasons a { color: var(--text-primary); font-weight: var(--fw-semibold); }
  .seasons a:hover { color: var(--accent); }
  .seasons .yr { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); }

  .eps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .eps li { display: grid; grid-template-columns: 7.5rem minmax(0, 1fr) auto; gap: 12px; align-items: baseline; padding: 11px 0; border-bottom: 1px solid var(--border-subtle); }
  .eps .num { font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-muted); font-variant-numeric: tabular-nums; }
  .eps .t { color: var(--text-primary); min-width: 0; overflow-wrap: anywhere; }
  .eps .lock { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-faint); white-space: nowrap; }

  /* .btn is not global (see CLAUDE.md) */
  .btn { display: inline-block; padding: 10px 18px; border-radius: 8px; font: inherit; font-weight: var(--fw-semibold); text-decoration: none; border: 1px solid transparent; }
  .btn.fill { background: var(--accent); color: var(--on-accent); }
  .btn.ghost { border-color: var(--border-default); color: var(--text-primary); }
  .btn.ghost:hover { border-color: var(--accent); color: var(--accent); }
  .btn:focus-visible, .seasons a:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }

  @media (max-width: 640px) {
    .ps { padding: 20px 16px 48px; gap: 28px; }
    .hero { grid-template-columns: 1fr; gap: 20px; }
    .poster { width: 160px; }
    .eps li { grid-template-columns: 6.5rem minmax(0, 1fr); }
    .eps .lock { display: none; }
  }
</style>
