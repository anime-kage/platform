<script lang="ts">
  /*
    The automatic episode pipeline (backend-go/internal/handler/auto.go), for
    admins and coordinators: the series it follows and the episodes it took.

    Built to be scanned: counts first, then two paged lists (series, episodes)
    with filters, and the add/edit form in a dialog, its rarely needed options
    folded away. Each series can be paused and resumed in one click.
  */
  import { onMount, onDestroy } from 'svelte';
  import api from '$lib/api';
  import { toast } from '$lib/stores/toast';
  import { displayName } from '$lib/types';
  import { mediaUrl } from '$lib/media';
  import { reltime } from '$lib/reltime';
  import type { Anime, AutoFeed, AutoJob, AutoStage } from '$shared/types';

  // ── data ──────────────────────────────────────────────────────────────────
  let feeds = $state<AutoFeed[]>([]);
  let jobs = $state<AutoJob[]>([]);
  let enabled = $state(true);
  let streamtapeReady = $state(true);
  let loading = $state(true);

  async function load() {
    try {
      const { data } = await api.getAutoOverview();
      feeds = data.feeds;
      jobs = data.jobs;
      enabled = data.enabled;
      streamtapeReady = data.streamtapeReady;
    } catch {
      toast.error('Nu am putut încărca automatizarea.');
    } finally {
      loading = false;
    }
  }
  let timer: ReturnType<typeof setInterval>;
  onMount(() => {
    load();
    timer = setInterval(load, 30_000); // downloads and translations move on their own
  });
  onDestroy(() => clearInterval(timer));

  // ── stages ────────────────────────────────────────────────────────────────
  type Tone = 'run' | 'wait' | 'ok' | 'bad';
  const STAGE: Record<AutoStage, { label: string; tone: Tone }> = {
    found: { label: 'Găsit', tone: 'run' },
    downloading: { label: 'Se descarcă', tone: 'run' },
    translating: { label: 'Se traduce', tone: 'run' },
    review: { label: 'De verificat', tone: 'wait' },
    burning: { label: 'Hardsub', tone: 'run' },
    uploading: { label: 'Se urcă', tone: 'run' },
    publishing: { label: 'Se publică', tone: 'run' },
    published: { label: 'Publicat', tone: 'ok' },
    failed: { label: 'Oprit', tone: 'bad' }
  };
  const inWork = (s: AutoStage) => STAGE[s].tone === 'run';

  const counts = $derived({
    active: feeds.filter((f) => f.active).length,
    review: jobs.filter((j) => j.stage === 'review').length,
    work: jobs.filter((j) => inWork(j.stage)).length,
    failed: jobs.filter((j) => j.stage === 'failed').length + feeds.filter((f) => f.active && f.lastError).length
  });

  // ── tabs, filters, paging ─────────────────────────────────────────────────
  let tab = $state<'series' | 'episodes'>('series');

  const FEEDS_PER_PAGE = 10;
  let feedQuery = $state('');
  let feedFilter = $state<'all' | 'active' | 'paused'>('all');
  let feedPage = $state(0);
  const feedList = $derived(
    feeds
      .filter((f) => (feedFilter === 'all' ? true : feedFilter === 'active' ? f.active : !f.active))
      .filter((f) => f.animeTitle.toLowerCase().includes(feedQuery.trim().toLowerCase()))
      .sort((a, b) => Number(b.active) - Number(a.active) || a.animeTitle.localeCompare(b.animeTitle))
  );
  const feedPages = $derived(Math.max(1, Math.ceil(feedList.length / FEEDS_PER_PAGE)));
  const feedShown = $derived(feedList.slice(feedPage * FEEDS_PER_PAGE, (feedPage + 1) * FEEDS_PER_PAGE));
  $effect(() => {
    feedQuery;
    feedFilter;
    feedPage = 0;
  });

  const JOBS_PER_PAGE = 15;
  type JobFilter = 'all' | 'review' | 'work' | 'published' | 'failed';
  let jobFilter = $state<JobFilter>('all');
  let jobPage = $state(0);
  const jobList = $derived(
    jobs.filter((j) =>
      jobFilter === 'all'
        ? true
        : jobFilter === 'review'
          ? j.stage === 'review'
          : jobFilter === 'work'
            ? inWork(j.stage)
            : jobFilter === 'published'
              ? j.stage === 'published'
              : j.stage === 'failed'
    )
  );
  const jobPages = $derived(Math.max(1, Math.ceil(jobList.length / JOBS_PER_PAGE)));
  const jobShown = $derived(jobList.slice(jobPage * JOBS_PER_PAGE, (jobPage + 1) * JOBS_PER_PAGE));
  $effect(() => {
    jobFilter;
    jobPage = 0;
  });

  function showJobs(f: JobFilter) {
    tab = 'episodes';
    jobFilter = f;
  }

  // ── row helpers ───────────────────────────────────────────────────────────
  const day = (iso: string) =>
    new Date(iso).toLocaleDateString('ro-RO', { weekday: 'short', day: 'numeric', month: 'short' });
  const source = (f: AutoFeed) => f.query.match(/^\s*\[([^\]]+)\]/)?.[1] ?? 'toate grupurile';
  const nextEp = (f: AutoFeed) => Math.max(f.nextEpisode, (f.lastEpisode ?? 0) + 1);

  // ── actions ───────────────────────────────────────────────────────────────
  let busyId = $state<number | null>(null);

  async function toggle(f: AutoFeed) {
    busyId = f.id;
    try {
      await api.setAutoFeedActive(f.id, !f.active);
      toast.info(!f.active ? `${f.animeTitle} a fost reluată.` : `${f.animeTitle} e pe pauză.`);
      await load();
    } catch {
      toast.error('Nu am putut schimba starea seriei.');
    } finally {
      busyId = null;
    }
  }

  async function remove(f: AutoFeed) {
    if (!confirm(`Scoți ${f.animeTitle} din automatizare? Episoadele publicate rămân.`)) return;
    try {
      await api.deleteAutoFeed(f.id);
      await load();
    } catch {
      toast.error('Nu am putut șterge seria.');
    }
  }

  async function retry(j: AutoJob) {
    try {
      await api.retryAutoJob(j.id);
      toast.info('Reluat. Continuă în cel mult un minut.');
      await load();
    } catch (e) {
      toast.error((e as { error?: string })?.error ?? 'Nu am putut relua.');
    }
  }

  // ── the add / edit dialog ─────────────────────────────────────────────────
  let dialog: HTMLDialogElement | undefined = $state();
  let editingId = $state<number | null>(null);
  let picked = $state<{ id: number; title: string; image: string | null; episodes?: number | null } | null>(null);
  // "the newest upload is episode N of the season", for groups that count on
  // from the first season (SubsPlease's Black Clover S2 ep. 2 is "172")
  let seasonEp = $state<number | null>(null);
  let animeQ = $state('');
  let animeResults = $state<Anime[]>([]);
  let query = $state('');
  let nextEpisode = $state(1);
  let offset = $state(0);
  let minSeeders = $state(10);
  let season = $state(0);
  let audioLang = $state<'jpn' | 'eng'>('jpn');
  let active = $state(true);
  let preview = $state<{ title: string; episode: number; published: string; seeders: number; season: number }[] | null>(null);
  let checking = $state(false);
  let saving = $state(false);

  function openAdd() {
    editingId = null;
    picked = null;
    animeQ = '';
    animeResults = [];
    query = '';
    nextEpisode = 1;
    offset = 0;
    minSeeders = 10;
    season = 0;
    audioLang = 'jpn';
    active = true;
    preview = null;
    seasonEp = null;
    dialog?.showModal();
  }
  function openEdit(f: AutoFeed) {
    editingId = f.id;
    picked = { id: f.animeId, title: f.animeTitle, image: f.animeImage };
    query = f.query;
    nextEpisode = f.nextEpisode;
    offset = f.episodeOffset;
    minSeeders = f.minSeeders;
    season = f.season;
    audioLang = f.audioLang;
    active = f.active;
    preview = null;
    dialog?.showModal();
  }

  let searchTimer: ReturnType<typeof setTimeout>;
  function searchAnime() {
    clearTimeout(searchTimer);
    if (animeQ.trim().length < 2) {
      animeResults = [];
      return;
    }
    searchTimer = setTimeout(async () => {
      try {
        animeResults = (await api.searchAnime(animeQ.trim(), { limit: 6 })).data;
      } catch {
        animeResults = [];
      }
    }, 250);
  }
  function pick(a: Anime) {
    picked = { id: a.id, title: displayName(a), image: a.imageUrl ?? null, episodes: a.episodes ?? null };
    animeResults = [];
    animeQ = '';
    // groups name a later season without the catalog's "2nd Season" / "Season 2"
    // / "Part 2" / "II" (SubsPlease: "Black Clover", not "Black Clover 2nd Season")
    const base = a.title
      .replace(/\s*(\d+(st|nd|rd|th)\s+Season|Season\s*\d+|Part\s*\d+|II+|IV)\s*$/i, '')
      .trim();
    if (!query) query = `[SubsPlease] ${base || a.title} (1080p)`;
  }

  // what a check found, for the one-line summary above the list
  const found = $derived.by(() => {
    if (!preview) return null;
    const eps = preview.filter(
      (p) => p.episode && p.episode + offset >= 1 && !(season > 0 && p.season > 0 && p.season !== season)
    );
    const newest = eps.length ? Math.max(...eps.map((p) => p.episode + offset)) : 0;
    return { episodes: eps.length, newest };
  });

  // the newest number looks like a count from the series' start, not the season's
  const countsOn = $derived(
    !!found && found.newest > Math.max(30, picked?.episodes ?? 0) && offset === 0
  );
  function applySeasonEp() {
    if (!found || !seasonEp || seasonEp < 1) return;
    offset = seasonEp - (found.newest - offset);
    nextEpisode = seasonEp + 1;
    seasonEp = null;
  }

  async function check() {
    if (query.trim().length < 3) return;
    checking = true;
    try {
      preview = (await api.previewNyaa(query.trim())).data;
      // only new episodes: start after the newest one already out
      if (editingId === null && found && found.newest > 0) nextEpisode = found.newest + 1;
    } catch (e) {
      toast.error((e as { error?: string })?.error ?? 'Nyaa nu a răspuns.');
    } finally {
      checking = false;
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!picked) return toast.error('Alege seria.');
    saving = true;
    try {
      await api.saveAutoFeed(
        { animeId: picked.id, query: query.trim(), nextEpisode, episodeOffset: offset, active, minSeeders, audioLang, season },
        editingId ?? undefined
      );
      toast.success(editingId ? 'Seria a fost actualizată.' : 'Seria a fost adăugată.');
      dialog?.close();
      await load();
    } catch (err) {
      toast.error((err as { error?: string })?.error ?? 'Nu am putut salva.');
    } finally {
      saving = false;
    }
  }
</script>

<svelte:head><title>Automatizare · Anime-Kage</title></svelte:head>

<section class="auto">
  <header class="head">
    <div>
      <h2>Automatizare</h2>
      <p class="sub">Episoade noi de pe Nyaa, traduse automat și publicate după verificare.</p>
    </div>
    <div class="head-side">
      <span class="status" class:off={!enabled}>{enabled ? 'Pornit' : 'Oprit pe server'}</span>
      {#if enabled && !streamtapeReady}<span class="status off">Streamtape lipsă</span>{/if}
      <button class="btn fill" onclick={openAdd}>+ Adaugă serie</button>
    </div>
  </header>

  <div class="stats">
    <div class="stat"><span class="n">{counts.active}<small>/{feeds.length}</small></span><span class="l">serii active</span></div>
    <button class="stat tap" onclick={() => showJobs('review')}>
      <span class="n" class:wait={counts.review > 0}>{counts.review}</span><span class="l">de verificat</span>
    </button>
    <button class="stat tap" onclick={() => showJobs('work')}>
      <span class="n">{counts.work}</span><span class="l">în lucru</span>
    </button>
    <button class="stat tap" onclick={() => showJobs('failed')}>
      <span class="n" class:bad={counts.failed > 0}>{counts.failed}</span><span class="l">probleme</span>
    </button>
  </div>

  <div class="tabs" role="tablist">
    <button role="tab" class="tab" class:on={tab === 'series'} aria-selected={tab === 'series'} onclick={() => (tab = 'series')}>
      Serii <span class="c">{feeds.length}</span>
    </button>
    <button role="tab" class="tab" class:on={tab === 'episodes'} aria-selected={tab === 'episodes'} onclick={() => (tab = 'episodes')}>
      Episoade <span class="c">{jobs.length}</span>
    </button>
  </div>

  {#if loading}
    <p class="calm">Se încarcă…</p>
  {:else if tab === 'series'}
    <div class="toolbar">
      <input class="search" type="search" placeholder="Caută o serie…" bind:value={feedQuery} aria-label="Caută o serie" />
      <div class="seg" role="group" aria-label="Filtru">
        <button class:on={feedFilter === 'all'} onclick={() => (feedFilter = 'all')}>Toate</button>
        <button class:on={feedFilter === 'active'} onclick={() => (feedFilter = 'active')}>Active</button>
        <button class:on={feedFilter === 'paused'} onclick={() => (feedFilter = 'paused')}>Pe pauză</button>
      </div>
    </div>

    {#if feedShown.length === 0}
      <p class="calm">{feeds.length === 0 ? 'Nicio serie încă. Adaug-o pe prima cu „+ Adaugă serie”.' : 'Nicio serie nu se potrivește.'}</p>
    {:else}
      <div class="listcard">
        {#each feedShown as f (f.id)}
          <div class="frow" class:paused={!f.active}>
            <span class="cover media-tone" style={f.animeImage ? `background-image:url(${mediaUrl(f.animeImage)})` : ''}></span>
            <div class="fmain">
              <span class="ftitle" title={f.animeTitle}>{f.animeTitle}</span>
              <span class="fmeta">
                {#if f.lastEpisode}ep. {f.lastEpisode} luat · {/if}următorul: ep. {nextEp(f)}{#if f.nextSlot && f.active} · {day(f.nextSlot)}{/if}
              </span>
              <span class="fmeta dim">
                {source(f)}{f.season ? ` · S${f.season}` : ''}{f.audioLang === 'eng' ? ' · audio EN' : ''} · min. {f.minSeeders} seederi
              </span>
            </div>
            {#if !f.active}
              <span class="pill">pauză</span>
            {:else if f.lastError}
              <span class="pill bad" title={`Nyaa: ${f.lastError}`}>eroare Nyaa</span>
            {:else}
              <span class="pill ok">activă</span>
            {/if}
            <div class="factions">
              <button class="btn ghost sm" disabled={busyId === f.id} onclick={() => toggle(f)}>
                {f.active ? 'Pauză' : 'Reia'}
              </button>
              <button class="btn ghost sm" onclick={() => openEdit(f)}>Editează</button>
              <button class="btn ghost sm danger icon" title="Scoate din automatizare" aria-label={`Scoate ${f.animeTitle}`} onclick={() => remove(f)}>×</button>
            </div>
          </div>
        {/each}
      </div>
      {#if feedPages > 1}
        <div class="pager">
          <button class="btn ghost sm" disabled={feedPage === 0} onclick={() => feedPage--}>← Anterior</button>
          <span class="pager-at">pagina {feedPage + 1} din {feedPages}</span>
          <button class="btn ghost sm" disabled={feedPage >= feedPages - 1} onclick={() => feedPage++}>Următor →</button>
        </div>
      {/if}
    {/if}
  {:else}
    <div class="toolbar">
      <div class="seg" role="group" aria-label="Filtru">
        <button class:on={jobFilter === 'all'} onclick={() => (jobFilter = 'all')}>Toate</button>
        <button class:on={jobFilter === 'review'} onclick={() => (jobFilter = 'review')}>De verificat</button>
        <button class:on={jobFilter === 'work'} onclick={() => (jobFilter = 'work')}>În lucru</button>
        <button class:on={jobFilter === 'published'} onclick={() => (jobFilter = 'published')}>Publicate</button>
        <button class:on={jobFilter === 'failed'} onclick={() => (jobFilter = 'failed')}>Probleme</button>
      </div>
    </div>

    {#if jobShown.length === 0}
      <p class="calm">Niciun episod aici.</p>
    {:else}
      <div class="listcard">
        {#each jobShown as j (j.id)}
          <div class="jrow">
            <div class="jmain">
              <span class="jtitle"><span class="t" title={j.animeTitle}>{j.animeTitle}</span> <strong>ep. {j.episodeNumber}</strong></span>
              <span class="jsrc" title={j.nyaaTitle}>{j.nyaaTitle}{j.seeders != null ? ` · ${j.seeders} seederi` : ''}</span>
              {#if j.error}
                <span class="jerr">{j.stage === 'failed' ? '' : `Încercarea ${j.attempts}: `}{j.error}</span>
              {/if}
            </div>
            <span class="pill {STAGE[j.stage].tone}">{STAGE[j.stage].label}</span>
            <span class="when" title={new Date(j.updatedAt).toLocaleString('ro-RO')}>{reltime(j.updatedAt)}</span>
            <div class="jactions">
              {#if j.stage === 'failed'}<button class="btn fill sm" onclick={() => retry(j)}>Reia</button>{/if}
              {#if j.releaseId}<a class="btn ghost sm" href={`/verify/${j.releaseId}`}>Editor</a>{/if}
              {#if j.sourceUrl}<a class="btn ghost sm" href={j.sourceUrl} target="_blank" rel="noopener">Streamtape</a>{/if}
            </div>
          </div>
        {/each}
      </div>
      {#if jobPages > 1}
        <div class="pager">
          <button class="btn ghost sm" disabled={jobPage === 0} onclick={() => jobPage--}>← Anterior</button>
          <span class="pager-at">pagina {jobPage + 1} din {jobPages}</span>
          <button class="btn ghost sm" disabled={jobPage >= jobPages - 1} onclick={() => jobPage++}>Următor →</button>
        </div>
      {/if}
    {/if}
  {/if}
</section>

<dialog bind:this={dialog} class="dlg" aria-labelledby="dlg-title">
  <form class="dlg-form" onsubmit={save}>
    <header class="dlg-head">
      <h3 id="dlg-title">{editingId ? 'Editează seria' : 'Adaugă o serie'}</h3>
      <button type="button" class="x" aria-label="Închide" onclick={() => dialog?.close()}>×</button>
    </header>

    <div class="dlg-body">
      <div class="field">
        <span class="lbl">Seria</span>
        {#if picked}
          <div class="picked">
            <span class="cover sm media-tone" style={picked.image ? `background-image:url(${mediaUrl(picked.image)})` : ''}></span>
            <strong>{picked.title}</strong>
            {#if !editingId}<button type="button" class="link" onclick={() => (picked = null)}>schimbă</button>{/if}
          </div>
        {:else}
          <div class="combo">
            <input type="search" placeholder="Caută în catalog…" bind:value={animeQ} oninput={searchAnime} aria-label="Caută seria în catalog" />
            {#if animeResults.length}
              <ul class="results">
                {#each animeResults as a (a.id)}
                  <li><button type="button" onclick={() => pick(a)}>{displayName(a)} <em>{a.year ?? ''}</em></button></li>
                {/each}
              </ul>
            {/if}
          </div>
        {/if}
      </div>

      <div class="field">
        <span class="lbl">Căutarea pe Nyaa</span>
        <div class="row">
          <input type="text" bind:value={query} placeholder="[SubsPlease] Titlu (1080p)" aria-label="Căutarea pe Nyaa" />
          <button type="button" class="btn ghost" disabled={checking || query.trim().length < 3} onclick={check}>
            {checking ? 'Se verifică…' : 'Verifică'}
          </button>
        </div>
        <span class="hint">Cu grupul în față se iau doar de la el; fără grup, varianta cu cei mai mulți seederi.</span>
      </div>

      {#if preview && found}
        {#if countsOn}
          <div class="warn">
            <p>
              Grupul pare să numere de la începutul seriei (cel mai nou: ep. {found.newest}). Al câtelea episod din sezon
              este, de fapt?
            </p>
            <div class="row">
              <input type="number" min="1" placeholder="ex. 2" bind:value={seasonEp} aria-label="Episodul din sezon" />
              <button type="button" class="btn ghost" disabled={!seasonEp} onclick={applySeasonEp}>Aplică</button>
            </div>
          </div>
        {/if}
        <div class="preview">
          <p class="pv-sum">
            {#if found.episodes === 0}
              Nu găsește episoade. Verifică titlul așa cum apare pe nyaa.si.
            {:else}
              {found.episodes} încărcări cu episod · cel mai nou: <strong>ep. {found.newest}</strong>
            {/if}
          </p>
          <ul>
            {#each preview.slice(0, 6) as p (p.title)}
              <li class:skip={!p.episode || p.episode + offset < 1 || (season > 0 && p.season > 0 && p.season !== season)}>
                <span class="pv-ep">{p.episode ? p.episode + offset : '-'}</span>
                <span class="pv-t" title={p.title}>{p.title}</span>
                <span class="pv-s">{p.seeders}</span>
              </li>
            {/each}
          </ul>
        </div>
      {/if}

      <div class="field narrow">
        <span class="lbl">Începe de la episodul</span>
        <input type="number" min="1" bind:value={nextEpisode} aria-label="Începe de la episodul" />
        <span class="hint">„Verifică” îl pune după cel mai nou apărut.</span>
      </div>

      <details class="adv">
        <summary>Setări avansate</summary>
        <div class="adv-grid">
          <label class="field">
            <span class="lbl">Sezonul pe Nyaa</span>
            <input type="number" min="0" max="99" bind:value={season} />
            <span class="hint">0 = nu se verifică.</span>
          </label>
          <label class="field">
            <span class="lbl">Seederi minimi</span>
            <input type="number" min="0" bind:value={minSeeders} />
          </label>
          <label class="field">
            <span class="lbl">Corecție numerotare</span>
            <input type="number" bind:value={offset} />
            <span class="hint">Ex.: -12 dacă grupul numără de la 13.</span>
          </label>
          <label class="field">
            <span class="lbl">Audio</span>
            <select bind:value={audioLang}>
              <option value="jpn">Japoneză</option>
              <option value="eng">Engleză (original)</option>
            </select>
          </label>
        </div>
        <label class="check"><input type="checkbox" bind:checked={active} /> Activă</label>
      </details>
    </div>

    <footer class="dlg-foot">
      <button type="button" class="btn ghost" onclick={() => dialog?.close()}>Renunță</button>
      <button type="submit" class="btn fill" disabled={saving || !picked || query.trim().length < 3}>
        {saving ? 'Se salvează…' : editingId ? 'Salvează' : 'Adaugă seria'}
      </button>
    </footer>
  </form>
</dialog>

<style>
  .auto { display: flex; flex-direction: column; gap: var(--space-4); }

  /* header */
  .head { display: flex; justify-content: space-between; align-items: flex-end; gap: var(--space-4); flex-wrap: wrap; }
  .head h2 { margin: 0; font-family: var(--font-display); font-size: 1.4rem; }
  .sub { margin: 4px 0 0; color: var(--text-muted); font-size: var(--fs-small); }
  .head-side { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; }
  .status {
    font-family: var(--font-mono); font-size: var(--fs-micro); letter-spacing: 0.08em; text-transform: uppercase;
    color: var(--success); display: inline-flex; align-items: center; gap: 6px;
  }
  .status::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
  .status.off { color: var(--danger); }

  /* counts */
  .stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-2); }
  .stat {
    display: flex; flex-direction: column; gap: 2px; text-align: left; font: inherit; color: inherit;
    padding: var(--space-3) var(--space-4); border-radius: var(--radius-md);
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
  }
  .stat.tap { cursor: pointer; }
  .stat.tap:hover { border-color: var(--border-default); background: var(--surface-overlay); }
  .stat .n { font-family: var(--font-display); font-size: 1.5rem; line-height: 1.1; font-variant-numeric: tabular-nums; }
  .stat .n small { font-size: var(--fs-small); color: var(--text-muted); }
  .stat .n.wait { color: var(--warning); }
  .stat .n.bad { color: var(--danger); }
  .stat .l { font-family: var(--font-mono); font-size: var(--fs-micro); letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-muted); }

  /* tabs and toolbar */
  .tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--border-subtle); }
  .tab {
    display: inline-flex; align-items: center; gap: 7px; padding: 10px 14px; background: none; border: none;
    border-bottom: 2px solid transparent; margin-bottom: -1px; cursor: pointer;
    font: inherit; font-size: var(--fs-small); font-weight: var(--fw-medium); color: var(--text-muted);
  }
  .tab:hover { color: var(--text-primary); }
  .tab.on { color: var(--text-primary); border-bottom-color: var(--accent); }
  .tab .c { font-family: var(--font-mono); font-size: var(--fs-micro); background: var(--surface-overlay); padding: 1px 7px; border-radius: var(--radius-pill); }
  .toolbar { display: flex; gap: var(--space-2); align-items: center; flex-wrap: wrap; }
  .search {
    flex: 1 1 220px; min-height: 36px; padding: 0 12px; background: var(--surface-inset);
    border: 1px solid var(--border-default); border-radius: var(--radius-md); color: var(--text-primary); font: inherit; font-size: var(--fs-small);
  }
  .search:focus { outline: none; border-color: var(--accent); }
  .seg { display: inline-flex; flex-wrap: wrap; border: 1px solid var(--border-default); border-radius: var(--radius-md); overflow: hidden; }
  .seg button {
    background: none; border: 0; border-right: 1px solid var(--border-default); padding: 8px 12px; cursor: pointer;
    font: inherit; font-size: var(--fs-caption); color: var(--text-muted);
  }
  .seg button:last-child { border-right: 0; }
  .seg button:hover { color: var(--text-primary); }
  .seg button.on { background: var(--surface-overlay); color: var(--text-primary); }

  /* lists */
  .listcard { border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--surface-raised); overflow: hidden; }
  .calm {
    border: 1px dashed var(--border-default); border-radius: var(--radius-md); margin: 0;
    padding: var(--space-5); text-align: center; color: var(--text-muted); font-size: var(--fs-small);
  }
  .cover { width: 36px; height: 50px; flex: 0 0 auto; border-radius: 6px; background-size: cover; background-position: center; }
  .cover.sm { width: 28px; height: 40px; }

  .frow { display: flex; align-items: center; gap: var(--space-3); padding: 10px var(--space-4); }
  .frow + .frow { border-top: 1px solid var(--border-subtle); }
  .frow:hover { background: var(--surface-overlay); }
  .frow.paused .cover, .frow.paused .fmain { opacity: 0.55; }
  .fmain { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .ftitle { font-weight: var(--fw-semibold); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .fmeta { font-size: var(--fs-caption); color: var(--text-primary); }
  .fmeta.dim { color: var(--text-muted); font-family: var(--font-mono); font-size: var(--fs-micro); }
  .factions, .jactions { display: flex; gap: 6px; flex: 0 0 auto; }

  .jrow { display: grid; grid-template-columns: minmax(0, 1fr) auto 6rem auto; gap: var(--space-3); align-items: center; padding: 10px var(--space-4); }
  .jrow + .jrow { border-top: 1px solid var(--border-subtle); }
  .jrow:hover { background: var(--surface-overlay); }
  .jmain { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .jtitle { display: flex; gap: 6px; min-width: 0; font-size: var(--fs-small); }
  .jtitle .t { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .jtitle strong { white-space: nowrap; }
  .jsrc { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .jerr { font-size: var(--fs-micro); color: var(--danger); }
  .when { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); white-space: nowrap; text-align: right; }

  .pill {
    font-family: var(--font-mono); font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    letter-spacing: 0.08em; text-transform: uppercase; white-space: nowrap; color: var(--text-muted);
  }
  .pill.ok { color: var(--success); }
  .pill.run { color: var(--accent); }
  .pill.wait { color: var(--warning); }
  .pill.bad { color: var(--danger); }

  .pager { display: flex; align-items: center; justify-content: center; gap: 14px; }
  .pager-at { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); }

  /* dialog */
  /* margin:auto + inset:0 is how a modal <dialog> centres itself; the site's
     reset zeroes every margin, which had pinned it to the top left */
  .dlg {
    position: fixed; inset: 0; margin: auto;
    width: min(560px, calc(100vw - 32px)); height: fit-content; max-height: calc(100dvh - 48px); padding: 0;
    border: 1px solid var(--border-default); border-radius: var(--radius-lg);
    background: var(--surface-raised); color: var(--text-primary); box-shadow: var(--shadow-2);
  }
  /* :global: a scoped ::backdrop selector is not matched in every engine */
  :global(dialog.dlg::backdrop) { background: rgba(0, 0, 0, 0.6); }
  .dlg-form { display: flex; flex-direction: column; max-height: calc(100dvh - 48px); }
  .dlg-head { display: flex; justify-content: space-between; align-items: center; padding: var(--space-4) var(--space-5) 0; }
  .dlg-head h3 { margin: 0; font-family: var(--font-display); font-size: var(--fs-body); }
  .x { background: none; border: 0; color: var(--text-muted); font-size: 22px; line-height: 1; cursor: pointer; }
  .x:hover { color: var(--text-primary); }
  .dlg-body { padding: var(--space-4) var(--space-5); display: flex; flex-direction: column; gap: var(--space-4); overflow-y: auto; }
  .dlg-foot { display: flex; justify-content: flex-end; gap: var(--space-2); padding: var(--space-3) var(--space-5) var(--space-4); border-top: 1px solid var(--border-subtle); }

  .field { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .field.narrow { max-width: 240px; }
  .lbl { font-family: var(--font-mono); font-size: var(--fs-micro); letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-muted); }
  .hint { font-size: var(--fs-micro); color: var(--text-faint); }
  .row { display: flex; gap: var(--space-2); }
  .row input { flex: 1; }
  .dlg input[type='text'], .dlg input[type='search'], .dlg input[type='number'], .dlg select {
    min-height: 38px; padding: 0 10px; background: var(--surface-inset); border: 1px solid var(--border-default);
    border-radius: var(--radius-md); color: var(--text-primary); font: inherit; font-size: var(--fs-small); min-width: 0;
  }
  .dlg input:focus, .dlg select:focus { outline: none; border-color: var(--accent); }
  .combo { position: relative; }
  .combo input { width: 100%; }
  .results {
    position: absolute; z-index: 2; left: 0; right: 0; top: calc(100% + 4px); list-style: none; margin: 0; padding: 4px;
    background: var(--surface-overlay); border: 1px solid var(--border-default); border-radius: var(--radius-md); box-shadow: var(--shadow-2);
  }
  .results button {
    width: 100%; text-align: left; background: none; border: 0; padding: 7px 9px; border-radius: 6px;
    color: var(--text-primary); font: inherit; font-size: var(--fs-small); cursor: pointer;
  }
  .results button:hover { background: var(--surface-inset); }
  .results em { font-style: normal; color: var(--text-faint); margin-left: 6px; font-size: var(--fs-micro); }
  .picked { display: flex; align-items: center; gap: var(--space-3); }
  .link { background: none; border: 0; padding: 0; color: var(--accent); cursor: pointer; font: inherit; font-size: var(--fs-small); }

  .preview { border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--surface-inset); padding: var(--space-3); }
  .pv-sum { margin: 0 0 8px; font-size: var(--fs-small); }
  .preview ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 3px; }
  .preview li { display: grid; grid-template-columns: 2.6rem minmax(0, 1fr) auto; gap: var(--space-2); font-size: var(--fs-micro); align-items: baseline; }
  .preview li.skip { opacity: 0.45; }
  .pv-ep { font-family: var(--font-mono); color: var(--accent); }
  .pv-t { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pv-s { font-family: var(--font-mono); color: var(--success); }

  .warn {
    border-left: 3px solid var(--warning); background: color-mix(in srgb, var(--warning) 8%, transparent);
    border-radius: 0 var(--radius-md) var(--radius-md) 0; padding: var(--space-3); display: flex; flex-direction: column; gap: 8px;
  }
  .warn p { margin: 0; font-size: var(--fs-small); }
  .warn .row input { max-width: 120px; flex: 0 0 auto; }
  .adv { border-top: 1px solid var(--border-subtle); padding-top: var(--space-3); }
  .adv summary { cursor: pointer; font-size: var(--fs-small); color: var(--text-muted); }
  .adv summary:hover { color: var(--text-primary); }
  .adv-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-3); margin-top: var(--space-3); }
  .check { display: inline-flex; gap: 8px; align-items: center; margin-top: var(--space-3); font-size: var(--fs-small); color: var(--text-muted); }
  .check input { accent-color: var(--accent); }

  /* .btn is not global (see CLAUDE.md): the moderation page's set */
  .btn {
    font: inherit; font-weight: var(--fw-semibold); font-size: var(--fs-small); padding: 9px 16px;
    border-radius: var(--radius-md); white-space: nowrap; cursor: pointer; text-decoration: none; display: inline-flex; align-items: center;
    transition: background var(--motion-fast) var(--ease), border-color var(--motion-fast) var(--ease);
  }
  .btn.sm { padding: 6px 11px; font-size: var(--fs-caption); }
  .btn.icon { padding: 6px 10px; font-size: 15px; line-height: 1; }
  .btn.fill { background: var(--accent); color: var(--on-accent); border: none; }
  .btn.fill:hover { background: var(--accent-hover); }
  .btn.ghost { border: 1px solid var(--border-default); background: transparent; color: var(--text-primary); }
  .btn.ghost:hover { background: var(--surface-overlay); border-color: var(--border-strong); }
  .btn.ghost.danger { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 40%, transparent); }
  .btn.ghost.danger:hover { background: color-mix(in srgb, var(--danger) 12%, transparent); }
  .btn:disabled { opacity: 0.55; cursor: default; }
  .btn:focus-visible, .tab:focus-visible, .seg button:focus-visible, .stat.tap:focus-visible, .link:focus-visible, .x:focus-visible {
    outline: 2px solid var(--accent); outline-offset: 2px;
  }

  @media (max-width: 760px) {
    .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .frow { flex-wrap: wrap; }
    .factions { width: 100%; justify-content: flex-end; }
    .jrow { grid-template-columns: minmax(0, 1fr) auto; }
    .when { display: none; }
    .jactions { grid-column: 1 / -1; justify-content: flex-end; }
    .adv-grid { grid-template-columns: 1fr; }
  }
</style>
