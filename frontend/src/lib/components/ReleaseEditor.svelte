<script lang="ts">
  import { onMount, onDestroy, tick, untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { authStore as auth } from '$lib/stores/auth';
  import Person from '$lib/components/Person.svelte';
  import { toast } from '$lib/stores/toast';
  import type { EditorPresence, Release, SubtitleEvent } from '$shared/types';
  import { nameHue } from '$lib/avatar';
  import { ALIGN_GRID, alignArrow, alignLabel, formatClock, formatSeconds, parseClock, placeCue, previewCues } from '$lib/subtiming';

  // One editor, two jobs (reworked again in Phase 8 round 3
  // from the Editor Traducere sketch):
  //  - mode 'translate' — the translator's workbench (/translate/[id])
  //  - mode 'verify'    — the reviewer's gate (/verify/[id]): fix in place,
  //    then approve or send back with notes
  // Layout: a sticky workbar (title, autosave state, progress, submit) over a
  // two-pane workspace — video rail on the left, the subtitle grid on the
  // right, filterable by tabs (Toate / Netraduse / Atenție).
  // Manga releases swap the grid for a page flipper: the pages
  // arrive finished, so there is nothing to type — verify reads, the
  // translator re-uploads the edition when changes are requested.
  let { releaseId, mode }: { releaseId: number; mode: 'translate' | 'verify' } = $props();

  const backHref = mode === 'verify' ? '/verify' : '/translate';
  const backLabel = mode === 'verify' ? 'Verificare' : 'Atelier';

  let release = $state<Release | null>(null);
  let events = $state<SubtitleEvent[]>([]);
  let error = $state('');
  let videoEl = $state<HTMLVideoElement | null>(null);
  let saving = $state<Record<number, 'saving' | 'saved' | 'error'>>({});
  let saveState = $state<'idle' | 'saving' | 'saved'>('idle');
  let submitting = $state(false);
  let translating = $state(false);
  let reviewNotes = $state('');
  // rows the reviewer changed in this session — the "Corectate" filter
  let touched = $state<Set<number>>(new Set());

  // grid view options
  type Filter = 'toate' | 'netraduse' | 'atentie' | 'corectate';
  let filter = $state<Filter>('toate');
  let follow = $state(false);
  let currentMs = $state(-1);

  // Long scripts (1000+ rows) are windowed, Aegisub-style: the grid is its own
  // scroll pane and rows materialize as you approach the bottom — no pagination
  // to lose your place in.
  const CHUNK = 200;
  let limit = $state(CHUNK);
  let gridEl = $state<HTMLDivElement | null>(null);

  function onGridScroll() {
    if (!gridEl) return;
    if (gridEl.scrollTop + gridEl.clientHeight > gridEl.scrollHeight - 600) {
      if (limit < events.length) limit += CHUNK;
    }
  }

  // resume marker: the last row you touched, per release, survives reloads
  const posKey = `ak-editor-pos-${releaseId}`;
  let resumeAt = $state<number | null>(null);

  function rememberPos(idx: number) {
    resumeAt = idx;
    try {
      localStorage.setItem(posKey, String(idx));
    } catch {
      /* private mode */
    }
  }

  async function jumpTo(idx: number) {
    filter = 'toate';
    if (limit < idx + CHUNK) limit = idx + CHUNK;
    await tick();
    const row = document.querySelector(`[data-row="${idx}"]`);
    row?.scrollIntoView({ block: 'center' });
    row?.querySelector('textarea')?.focus();
  }

  function jumpToFirstEmpty() {
    const first = events.find((e) => e.roText.trim() === '');
    if (first) jumpTo(first.idx);
  }

  // A release in review is reviewed by whoever opens it with a reviewer's role,
  // their own translation included: an admin who translated an episode still
  // checks and approves it. Only a translator sees their own work in review
  // read-only.
  const reviewerRole = $derived(['verifier', 'coordinator', 'moderator', 'admin'].includes($auth.user?.role ?? ''));
  const view = $derived(mode === 'translate' && release?.state === 'in_review' && reviewerRole ? 'verify' : mode);

  let editable = $derived(
    release !== null &&
      (view === 'verify'
        ? release.state === 'in_review'
        : release.state === 'draft' || release.state === 'changes_requested')
  );
  // the verdict: verifiers, coordinators and admins (coordinators also
  // publish, on /publish)
  const canDecide = $derived(['verifier', 'coordinator', 'moderator', 'admin'].includes($auth.user?.role ?? ''));
  // an automatic release nobody has verified yet has no translator to return it to
  const noTranslator = $derived(release?.uploaderId === 0);
  const seriesName = $derived(release?.animeTitle ?? release?.mangaTitle ?? release?.proposedTitle ?? '—');

  // manga releases: the flipper's state
  const isManga = $derived(release?.medium === 'manga');
  const pageCount = $derived(release?.pageCount ?? 0);
  const enCount = $derived(release?.enPageCount ?? 0);
  let pageIdx = $state(1);
  let showEn = $state(false);
  let reupFiles = $state<File[]>([]);
  let reuploading = $state(false);

  function flip(delta: number) {
    pageIdx = Math.min(Math.max(1, pageIdx + delta), Math.max(1, pageCount));
  }

  async function reupload() {
    if (reupFiles.length === 0) return;
    reuploading = true;
    try {
      const res = await api.reuploadReleasePages(releaseId, 'ro', reupFiles);
      toast.success(`Ediția RO a fost înlocuită: ${res.count} pagini.`);
      release = (await api.getRelease(releaseId)).data;
      pageIdx = 1;
      reupFiles = [];
    } catch (err) {
      toast.error(
        (err as { error?: string }).error ?? (err as { message?: string }).message ?? 'Încărcarea a eșuat.'
      );
    } finally {
      reuploading = false;
    }
  }
  let translated = $derived(events.filter((e) => e.roText.trim() !== '').length);
  let aiRows = $derived(events.filter((e) => e.roText !== '' && !e.edited).length);

  // Reading speed, in characters per second (spaces counted, as the standard
  // defines it).
  //
  // 20 is the professional figure — it is what Netflix specifies, Romanian
  // included. It is too tight HERE for a reason that is not a mistake in the
  // translation: Romanian runs about 10-20% longer than the same English line,
  // so a subtitle timed comfortably at 18 in English lands at 21-22 in Romanian
  // on identical timing. Studios fix that by condensing the text; fansubs
  // generally do not, and 25 is the usual threshold there.
  //
  // Adjustable rather than fixed, because the right number depends on the
  // series and the translator, and nobody should need a deploy to change it.
  const CPS_DEFAULT = 25;
  let cpsLimit = $state(CPS_DEFAULT);

  // Append a line at the end — a credit, a note. The default timing sits just
  // after the last existing line rather than at the very end of the runtime:
  // the same episode comes from several hosts and their copies are not all the
  // same length, so a credit parked at 23:59 can fall outside a shorter copy
  // and silently never show.
  let newLineText = $state('');
  let addingLine = $state(false);
  const CREDIT_GAP_MS = 500;
  const CREDIT_LEN_MS = 5000;

  async function appendLine() {
    const text = newLineText.trim();
    if (!text || addingLine) return;
    addingLine = true;
    try {
      const lastEnd = events.length ? Math.max(...events.map((e) => e.endMs)) : 0;
      const start = lastEnd + CREDIT_GAP_MS;
      const created = await api.appendReleaseEvent(releaseId, start, start + CREDIT_LEN_MS, text);
      events = [...events, created.data];
      newLineText = '';
      // The preview track is fetched from the server, not built locally, so a
      // new line is invisible until it is re-fetched. Without this the line was
      // saved correctly and simply never appeared on the video.
      scheduleTrackRefresh();
      toast.success('Replica a fost adaugata la final.');
    } catch (e) {
      toast.error((e as { message?: string })?.message ?? 'Nu am putut adauga replica.');
    } finally {
      addingLine = false;
    }
  }
  function cps(ev: SubtitleEvent): number {
    const secs = (ev.endMs - ev.startMs) / 1000;
    if (secs <= 0 || ev.roText.trim() === '') return 0;
    return ev.roText.length / secs;
  }
  let warnRows = $derived(events.filter((e) => cps(e) > cpsLimit));

  let filtered = $derived(
    filter === 'netraduse'
      ? events.filter((e) => e.roText.trim() === '')
      : filter === 'atentie'
        ? warnRows
        : filter === 'corectate'
          ? events.filter((e) => touched.has(e.idx))
          : events
  );
  let visible = $derived(filtered.slice(0, limit));
  let hiddenCount = $derived(filtered.length - visible.length);
  let activeIdx = $derived(
    currentMs < 0 ? -1 : (events.find((e) => currentMs >= e.startMs && currentMs < e.endMs)?.idx ?? -1)
  );

  const filterTabs = $derived([
    { k: 'toate' as Filter, label: 'Toate', count: events.length },
    { k: 'netraduse' as Filter, label: 'Netraduse', count: events.length - translated },
    ...(view === 'verify'
      ? [{ k: 'corectate' as Filter, label: 'Corectate', count: touched.size }]
      : []),
    { k: 'atentie' as Filter, label: 'Atenție', count: warnRows.length }
  ]);

  // keep the playing line in view — but never yank the page while typing
  $effect(() => {
    if (!follow || activeIdx < 0) return;
    if (document.activeElement instanceof HTMLTextAreaElement) return;
    if (limit < activeIdx + 50) limit = activeIdx + CHUNK;
    tick().then(() => {
      document
        .querySelector(`[data-row="${activeIdx}"]`)
        ?.scrollIntoView({ block: 'center', behavior: 'smooth' });
    });
  });

  onMount(async () => {
    try {
      const stored = localStorage.getItem(posKey);
      if (stored !== null) resumeAt = Number(stored);
    } catch {
      /* private mode */
    }
    try {
      release = (await api.getRelease(releaseId)).data;
      if (release.medium !== 'manga') {
        events = (await api.getReleaseEvents(releaseId)).data;
        if (release.translating) {
          translating = true;
          startPolling();
        }
        if (release.hasVideo) {
          await pollRemux();
          if (converting) watchRemux();
        }
      }
    } catch (err) {
      error =
        (err as { error?: string; message?: string }).error ??
        (err as { message?: string }).message ??
        'Release-ul nu a putut fi încărcat.';
    }
  });

  // ── presence: who else has this release open, and on which line ──────────
  // A heartbeat every few seconds says where we are; the answer is the others
  // and the lines they saved meanwhile (backend handler/presence.go). Their
  // lines are applied as they come, except the one we are typing in: that is
  // never overwritten under us, we are told instead.
  const BEAT_MS = 3000;
  let others = $state<EditorPresence[]>([]);
  let myIdx = $state<number | null>(null);
  let myEditing = $state(false);
  let seq = -1; // -1: the first beat (we just loaded every line)
  let beatTimer: ReturnType<typeof setTimeout> | undefined;
  let beating = false;
  let reloadPending = false;
  let presenceDead = false;

  const byLine = $derived.by(() => {
    const m = new Map<number, EditorPresence[]>();
    for (const p of others) {
      if (p.idx === null) continue;
      m.set(p.idx, [...(m.get(p.idx) ?? []), p]);
    }
    return m;
  });

  async function beat() {
    clearTimeout(beatTimer);
    if (presenceDead || !release) return;
    if (beating) {
      beatTimer = setTimeout(beat, 300);
      return;
    }
    beating = true;
    try {
      const { data } = await api.releasePresence(releaseId, { idx: myIdx, editing: myEditing, since: seq });
      others = data.people;
      if (data.reload) reloadPending = true;
      for (const c of data.changes) {
        if (c.reload) {
          reloadPending = true;
          continue;
        }
        const ev = events.find((e) => e.idx === c.idx);
        if (!ev) {
          reloadPending = true;
          continue;
        }
        if (c.idx === myIdx && myEditing) {
          toast.info(`${c.byName} a modificat replica ${c.idx + 1} în timp ce o editai tu. Ce salvezi tu rămâne ultima variantă.`);
          continue;
        }
        if (c.roText !== undefined) {
          ev.roText = c.roText;
          ev.edited = true;
        }
        if (c.startMs !== undefined) ev.startMs = c.startMs;
        if (c.endMs !== undefined) ev.endMs = c.endMs;
      }
      seq = data.seq;
      if (reloadPending && !myEditing) await reloadEvents();
    } catch (err) {
      // a release we may no longer see (deleted, rerouted): stop asking
      const code = (err as { statusCode?: number }).statusCode;
      if (code === 403 || code === 404) presenceDead = true;
    } finally {
      beating = false;
      if (!presenceDead) beatTimer = setTimeout(beat, BEAT_MS);
    }
  }

  async function reloadEvents() {
    reloadPending = false;
    try {
      events = (await api.getReleaseEvents(releaseId)).data;
    } catch {
      reloadPending = true;
    }
  }

  // moving to another line tells the others now, not on the next tick
  function presenceAt(idx: number | null, editing: boolean) {
    if (myIdx === idx && myEditing === editing) return;
    myIdx = idx;
    myEditing = editing;
    clearTimeout(beatTimer);
    beatTimer = setTimeout(beat, 150);
  }

  // Runs once the release has loaded. The first beat is untracked: beat()
  // reads myIdx/myEditing, and tracking them would rerun this effect on every
  // line change, whose cleanup is "the page closed".
  const releaseLoaded = $derived(release !== null);
  $effect(() => {
    if (!releaseLoaded) return;
    presenceDead = false;
    untrack(() => beat());
    const leave = () => api.leaveReleasePresence(releaseId).catch(() => {});
    window.addEventListener('pagehide', leave);
    return () => {
      window.removeEventListener('pagehide', leave);
      clearTimeout(beatTimer);
      presenceDead = true;
      leave();
    };
  });

  onDestroy(() => {
    clearTimeout(trackTimer);
    stopPlayLine();
    clearInterval(pollTimer);
    clearInterval(remuxTimer);
  });

  // MKV→MP4 rewrap. An .mkv upload plays in no browser, so until the
  // server has rewrapped it the <video> below would be a black box with no error.
  // Show the conversion instead, and swap the player in when it finishes.
  let remuxTimer: ReturnType<typeof setInterval>;
  let remuxState = $state<'idle' | 'queued' | 'running' | 'done' | 'failed'>('idle');
  let remuxProgress = $state(0);
  let remuxPosition = $state(0);
  let remuxError = $state('');
  // The job converts the video rather than only rewrapping it (or already did).
  let remuxEncode = $state(false);
  // This browser's player could not play the preview. No list of browsers: the
  // player itself says so, and the translator decides whether to convert.
  let previewFailed = $state(false);
  let requestingConversion = $state(false);
  // Bumped when the conversion finishes, to force the <video> to re-request a
  // URL that now points at a playable file rather than reuse the failed one.
  let videoNonce = $state(0);
  const converting = $derived(remuxState === 'queued' || remuxState === 'running');

  async function pollRemux() {
    try {
      const { data } = await api.getRemuxStatus(releaseId);
      const was = remuxState;
      remuxState = data.state;
      remuxProgress = data.progress;
      remuxPosition = data.position;
      remuxError = data.error ?? '';
      remuxEncode = data.encode;
      if (data.state === 'queued' || data.state === 'running') return;
      clearInterval(remuxTimer);
      // Only reload the player if we actually watched it convert — on a fresh
      // load of an already-converted release there is nothing to swap.
      if (data.state === 'done' && (was === 'queued' || was === 'running')) {
        previewFailed = false;
        videoNonce++;
        toast.success('Conversia video s-a terminat, previzualizarea e gata.');
      }
    } catch {
      // Status is a nicety; a failed poll must not break the editor.
      clearInterval(remuxTimer);
    }
  }

  function watchRemux() {
    clearInterval(remuxTimer);
    remuxTimer = setInterval(pollRemux, 4000);
  }

  async function convertForPreview() {
    if (requestingConversion) return;
    requestingConversion = true;
    try {
      const { data } = await api.requestPreviewConversion(releaseId);
      remuxState = data.state;
      remuxProgress = data.progress;
      remuxPosition = data.position;
      remuxEncode = data.encode;
      remuxError = data.error ?? '';
      if (converting) watchRemux();
    } catch (e) {
      toast.error((e as { error?: string })?.error ?? 'Conversia nu a putut porni. Încearcă din nou.');
    } finally {
      requestingConversion = false;
    }
  }

  // A browser that cannot decode the video either reports an error or, with a
  // codec it half understands, plays the sound over a picture with no size.
  function onPreviewMeta() {
    if (videoEl && videoEl.videoWidth === 0) previewFailed = true;
  }

  // Auto-translate: async server-side; poll and merge machine text
  // into rows that are STILL empty locally, never over a translator's typing.
  let pollTimer: ReturnType<typeof setInterval>;
  // progress for the AI bar; transTotal 0 = unknown yet
  let transFilled = $state(0);
  let transTotal = $state(0);
  async function autoTranslate() {
    translating = true;
    transFilled = 0;
    transTotal = 0;
    try {
      const res = await api.autoTranslateRelease(releaseId);
      transTotal = res.pending;
      toast.info('Traducerea automată a pornit. Vezi progresul mai jos.');
      startPolling();
    } catch (err) {
      translating = false;
      toast.error(
        (err as { error?: string }).error ?? (err as { message?: string }).message ?? 'Traducerea automată a eșuat.'
      );
    }
  }

  // Poll the status endpoint (progress + terminal result) and merge machine
  // text into rows still empty locally — never over a translator's typing. The
  // status is what lets us surface a background failure (e.g. no Anthropic
  // credit) instead of spinning silently until a timeout.
  function startPolling() {
    const deadline = Date.now() + 20 * 60_000;
    clearInterval(pollTimer);
    pollTimer = setInterval(async () => {
      try {
        const [status, fresh] = await Promise.all([
          api.getTranslationStatus(releaseId),
          api.getReleaseEvents(releaseId)
        ]);
        for (const f of fresh.data) {
          const local = events.find((e) => e.idx === f.idx);
          if (local && local.roText === '' && f.roText !== '') {
            local.roText = f.roText;
            local.edited = f.edited;
          }
        }
        if (status.total) transTotal = status.total;
        transFilled = status.filled;
        if (!status.running) {
          clearInterval(pollTimer);
          translating = false;
          scheduleTrackRefresh();
          if (status.error) toast.error(status.error);
          else if (status.done)
            toast.success(`Traducere automată gata: ${status.filled} replici. Verifică rândurile marcate AI.`);
        } else if (Date.now() > deadline) {
          clearInterval(pollTimer);
          translating = false;
        }
      } catch {
        /* keep polling */
      }
    }, 2000);
  }

  // Live preview subtitles, drawn straight from the lines on this page.
  //
  // This used to be the server's WebVTT, fetched and handed to a <track> as a
  // blob URL that was swapped on every edit. Firefox reads a <track>'s file
  // once: after the first swap it kept nothing and the preview showed no
  // subtitles at all. Cues added to a script-made text track work the same in
  // every browser, need no request, and show an edit the moment it is saved.
  // Placement follows the same percentages as the server's file (placeCue).
  let previewTrack: TextTrack | null = null;
  let previewOwner: HTMLVideoElement | null = null;
  let trackTimer: ReturnType<typeof setTimeout>;
  function rebuildPreview() {
    const v = videoEl;
    if (!v || typeof VTTCue === 'undefined') return;
    if (previewOwner !== v || !previewTrack) {
      // A new <video> (the {#key} below remounts it after a conversion) needs
      // its own track; the old one went with the old element.
      previewTrack = v.addTextTrack('subtitles', 'Română (ciornă)', 'ro');
      previewOwner = v;
    }
    const t = previewTrack;
    t.mode = 'showing'; // cues is null while a track is disabled
    for (const c of Array.from(t.cues ?? [])) t.removeCue(c);
    const shown = events
      .map((ev) => ({ ...ev, text: ev.roText.trim().replaceAll('\\N', '\n') }))
      .filter((ev) => ev.text && ev.endMs > ev.startMs);
    // lines shown together in the same top/middle spot become one cue with a
    // row each, so they stack as in the burn instead of overlapping
    for (const c of previewCues(shown)) {
      const cue = new VTTCue(c.startMs / 1000, c.endMs / 1000, c.text);
      placeCue(cue, c.align);
      t.addCue(cue);
    }
  }
  function scheduleTrackRefresh() {
    clearTimeout(trackTimer);
    trackTimer = setTimeout(rebuildPreview, 150);
  }
  // Also when the video element appears or is replaced, and whenever the list
  // of lines is replaced (it loads after the player can already be on screen,
  // and a preview built before that has no lines at all). Edits that change a
  // line in place call scheduleTrackRefresh themselves.
  $effect(() => {
    if (videoEl && events) scheduleTrackRefresh();
  });

  async function saveRow(ev: SubtitleEvent, value: string) {
    if (value === ev.roText && ev.edited) return;
    saving = { ...saving, [ev.idx]: 'saving' };
    saveState = 'saving';
    try {
      await api.saveReleaseEvent(releaseId, ev.idx, value);
      ev.roText = value;
      ev.edited = true;
      if (view === 'verify') touched = new Set(touched).add(ev.idx);
      saving = { ...saving, [ev.idx]: 'saved' };
      saveState = 'saved';
      scheduleTrackRefresh();
    } catch {
      saving = { ...saving, [ev.idx]: 'error' };
      saveState = 'idle';
      toast.error('Salvarea a eșuat. Verifică conexiunea.');
    }
  }

  // Enter saves and jumps to the next visible row (Shift+Enter = newline)
  // ── Line panel: timing and placement, one line or many ──────────────────
  // Click a line's number to select it, shift+click for a range. The panel under
  // the video then edits the selection, the way Aegisub's edit box does: start,
  // end and duration typed exactly, set from the video, nudged, and where the
  // line sits on screen. With several lines selected it moves them together.
  let selected = $state<Set<number>>(new Set());
  let anchorIdx: number | null = null;
  let editingLines = $state(false);
  const selEvents = $derived(events.filter((e) => selected.has(e.idx)));
  const one = $derived(selEvents.length === 1 ? selEvents[0] : null);
  // The placement every selected line shares, or 0 when they differ.
  const selAlign = $derived(
    selEvents.length && selEvents.every((e) => (e.align ?? 2) === (selEvents[0].align ?? 2))
      ? (selEvents[0].align ?? 2)
      : 0
  );
  const nextOfOne = $derived(one ? events.find((e) => e.idx === one.idx + 1) ?? null : null);

  function toggleSelect(idx: number, e: MouseEvent) {
    const next = new Set(selected);
    if (e.shiftKey && anchorIdx !== null) {
      const [a, b] = anchorIdx < idx ? [anchorIdx, idx] : [idx, anchorIdx];
      for (const ev of events) if (ev.idx >= a && ev.idx <= b) next.add(ev.idx);
    } else if (next.has(idx)) {
      next.delete(idx);
    } else {
      next.add(idx);
    }
    anchorIdx = idx;
    selected = next;
  }
  function clearSelection() {
    selected = new Set();
    anchorIdx = null;
  }
  // Everything from the first selected line to the end: "from here on it is late".
  function selectRest() {
    const first = Math.min(...selected);
    selected = new Set(events.filter((e) => e.idx >= first).map((e) => e.idx));
  }

  // Several lines at once: shiftMs moves them, endShiftMs makes each one last
  // longer or shorter, align places them. The server answers with what it
  // stored, since a line cannot start before 0 or shrink to nothing.
  async function editSelection(change: { shiftMs?: number; endShiftMs?: number; align?: number }) {
    if (!selected.size || editingLines) return;
    editingLines = true;
    try {
      const { data } = await api.editReleaseEvents(releaseId, { indices: [...selected], ...change });
      const by = new Map(data.map((d) => [d.idx, d]));
      events = events.map((e) => {
        const d = by.get(e.idx);
        return d ? { ...e, startMs: d.startMs, endMs: d.endMs, position: d.position, align: d.align } : e;
      });
      scheduleTrackRefresh();
    } catch (err) {
      toast.error((err as { error?: string })?.error ?? 'Nu am putut salva schimbarea.');
    } finally {
      editingLines = false;
    }
  }

  // One line, exact times. Refuses an end before the start here rather than
  // letting the server say so after a round trip.
  async function setTiming(start: number, end: number) {
    const ev = one;
    if (!ev || editingLines) return;
    start = Math.max(0, Math.round(start));
    end = Math.round(end);
    if (end <= start) {
      toast.error('Sfârșitul trebuie să fie după început.');
      return;
    }
    if (start === ev.startMs && end === ev.endMs) return;
    editingLines = true;
    try {
      await api.setReleaseEventTiming(releaseId, ev.idx, start, end);
      events = events.map((e) => (e.idx === ev.idx ? { ...e, startMs: start, endMs: end } : e));
      scheduleTrackRefresh();
    } catch (err) {
      toast.error((err as { error?: string })?.error ?? 'Nu am putut salva timpul.');
    } finally {
      editingLines = false;
    }
  }
  const nowMs = () => Math.round((videoEl?.currentTime ?? 0) * 1000);
  // From the video, as Aegisub's "set start/end to video": pause where the line
  // is spoken, press. Setting the start keeps the duration; setting the end
  // changes only the end.
  function startAtVideo() {
    if (one && videoEl) setTiming(nowMs(), nowMs() + (one.endMs - one.startMs));
  }
  function endAtVideo() {
    if (one && videoEl) setTiming(one.startMs, nowMs());
  }
  // The line stays on screen until the next one starts: the usual fix for a
  // line that disappears before anyone could read it.
  function joinNext() {
    if (one && nextOfOne) setTiming(one.startMs, nextOfOne.startMs);
  }

  // A typed time: start and end move only themselves; duration moves the end.
  // An unreadable value puts the field back as it was.
  function commitTime(field: 'start' | 'end' | 'dur', input: HTMLInputElement) {
    const ev = one;
    if (!ev) return;
    const ms =
      field === 'dur'
        ? (() => {
            const n = Number(input.value.replace(',', '.').replace(/\s*s$/, ''));
            return Number.isFinite(n) && n > 0 ? n * 1000 : null;
          })()
        : parseClock(input.value);
    if (ms === null) {
      input.value = field === 'dur' ? durText(ev) : formatClock(field === 'start' ? ev.startMs : ev.endMs);
      toast.error('Timp necunoscut. Scrie-l ca 01:23,45.');
      return;
    }
    if (field === 'start') setTiming(ms, ev.endMs);
    else if (field === 'end') setTiming(ev.startMs, ms);
    else setTiming(ev.startMs, ev.startMs + ms);
  }
  const durText = (ev: SubtitleEvent) => ((ev.endMs - ev.startMs) / 1000).toFixed(2).replace('.', ',');
  // Enter saves by leaving the field (its change event does the saving);
  // Escape puts back the stored value.
  function timeKey(e: KeyboardEvent) {
    const input = e.currentTarget as HTMLInputElement;
    if (e.key === 'Enter') {
      e.preventDefault();
      input.blur();
    } else if (e.key === 'Escape') {
      e.stopPropagation();
      input.value = input.dataset.orig ?? input.value;
      input.blur();
    }
  }


  // Plays exactly the selected line, start to end, then pauses: the check after
  // every timing change. Polled each frame because timeupdate only fires a few
  // times a second and would let the next line run on.
  let playUntil = 0;
  let playFrame = 0;
  function stopPlayLine() {
    cancelAnimationFrame(playFrame);
    playUntil = 0;
  }
  function playLine() {
    const ev = one;
    if (!ev || !videoEl) return;
    stopPlayLine();
    videoEl.currentTime = ev.startMs / 1000;
    playUntil = ev.endMs / 1000;
    videoEl.play().catch(() => {});
    const watch = () => {
      if (!videoEl || !playUntil) return;
      if (videoEl.paused || videoEl.currentTime >= playUntil) {
        if (!videoEl.paused) videoEl.pause();
        playUntil = 0;
        return;
      }
      playFrame = requestAnimationFrame(watch);
    };
    playFrame = requestAnimationFrame(watch);
  }

  function onKeydown(e: KeyboardEvent, ev: SubtitleEvent) {
    if (e.key !== 'Enter' || e.shiftKey) return;
    e.preventDefault();
    const ta = e.currentTarget as HTMLTextAreaElement;
    saveRow(ev, ta.value);
    const all = Array.from(document.querySelectorAll<HTMLTextAreaElement>('textarea[data-idx]'));
    all[all.indexOf(ta) + 1]?.focus();
  }

  function seek(ms: number) {
    if (!videoEl) return;
    videoEl.currentTime = Math.max(0, ms / 1000 - 0.5);
    videoEl.play().catch(() => {});
  }

  function clock(ms: number): string {
    const s = Math.floor(ms / 1000);
    const mm = String(Math.floor(s / 60) % 60).padStart(2, '0');
    const ss = String(s % 60).padStart(2, '0');
    const h = Math.floor(s / 3600);
    return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
  }

  function grow(e: Event) {
    autosize(e.currentTarget as HTMLTextAreaElement);
  }

  // textareas hug their content from the first paint (rows=1 would clip
  // pre-filled multi-line rows), and keep hugging while windowing swaps rows
  function autosize(ta: HTMLTextAreaElement) {
    ta.style.height = 'auto';
    ta.style.height = `${ta.scrollHeight}px`;
  }

  async function submit() {
    if (!release) return;
    submitting = true;
    try {
      await api.submitRelease(releaseId);
      release.state = 'in_review';
      toast.success('Trimis la verificare!');
    } catch (err) {
      toast.error((err as { error?: string }).error ?? (err as { message?: string }).message ?? 'Trimiterea a eșuat.');
    } finally {
      submitting = false;
    }
  }

  async function approve() {
    submitting = true;
    try {
      await api.approveRelease(releaseId);
      const auto = release?.auto;
      if (release) release.state = 'approved';
      toast.success(auto ? 'Aprobat. Se face hardsub-ul, se urcă pe Streamtape și se publică singur.' : 'Aprobat și trimis la publicare.');
      goto('/verify');
    } catch (err) {
      toast.error((err as { error?: string }).error ?? (err as { message?: string }).message ?? 'Aprobarea a eșuat.');
    } finally {
      submitting = false;
    }
  }

  async function requestChanges() {
    if (!reviewNotes.trim()) {
      toast.error('Scrie ce trebuie corectat.');
      return;
    }
    submitting = true;
    try {
      await api.requestReleaseChanges(releaseId, reviewNotes.trim());
      if (release) {
        release.state = 'changes_requested';
        release.reviewNotes = reviewNotes.trim();
      }
      toast.success('Trimis înapoi cu observații.');
      goto('/verify');
    } catch (err) {
      toast.error((err as { error?: string }).error ?? (err as { message?: string }).message ?? 'Trimiterea a eșuat.');
    } finally {
      submitting = false;
    }
  }

  const stateLabels: Record<Release['state'], string> = {
    draft: 'ciornă',
    in_review: 'în verificare',
    changes_requested: 'modificări cerute',
    approved: 'aprobat',
    published: 'publicat'
  };
</script>

{#if error}
  <div class="container"><div class="empty"><p>{error}</p><a href={backHref}>← {backLabel}</a></div></div>
{:else if !release}
  <div class="container"><p class="muted center">Se încarcă…</p></div>
{:else}
  <div class="workbar">
    <div class="wb-inner container">
      <a class="back" href={backHref}>← {backLabel}</a>
      <span class="vr"></span>
      <div class="wb-title">
        <span class="wb-name">{seriesName}
          <span class="dim">· {isManga ? `capitolul ${release.chapterNumber}` : `episodul ${release.episodeNumber}`}</span></span>
        {#if !release.animeId && !release.mangaId}
          <span class="byline">serie propusă, se importă la publicare</span>
        {/if}
        <span class="state s-{release.state}">{stateLabels[release.state]}</span>
        {#if release.auto}
          <span class="auto-tag" title="Luat automat de pe Nyaa și tradus automat. După aprobare se publică singur.">automat</span>
        {/if}
        {#if release.uploaderName}
          <span class="byline">tradus de <Person name={release.uploaderName} /></span>
        {:else if noTranslator}
          <span class="byline" title="Tradus automat. Se atribuie celui care îl verifică și îl aprobă.">nealocat</span>
        {/if}
        {#if others.length}
          <span class="here" title={`Tot aici: ${others.map((p) => p.username + (p.idx !== null ? ` (replica ${p.idx + 1})` : '')).join(', ')}`}>
            {#each others.slice(0, 4) as p (p.userId)}
              <span class="here-av" style={`--who-h:${nameHue(p.username)}`}>
                {#if p.avatarUrl}<img src={api.resolveUrl(p.avatarUrl)} alt={p.username} />{:else}{p.username.charAt(0).toUpperCase()}{/if}
              </span>
            {/each}
            {#if others.length > 4}<span class="here-more">+{others.length - 4}</span>{/if}
            <span class="here-txt">{others.length === 1 ? `${others[0].username} e aici` : `${others.length} aici`}</span>
          </span>
        {/if}
      </div>
      {#if !isManga}
        <span class="savestate" class:saving={saveState === 'saving'} class:saved={saveState === 'saved'}
          class:idle={saveState !== 'saving' && saveState !== 'saved'}>
          {saveState === 'saving' ? '⟳ se salvează…' : saveState === 'saved' ? '✓ salvat' : 'salvare automată activă'}
        </span>
        <span class="vr"></span>
        <span class="wb-prog">
          <span class="wb-count"><strong>{translated}</strong> / {events.length}</span>
          <span class="wb-bar"><span class="wb-fill" style="width:{events.length ? (translated / events.length) * 100 : 0}%"></span></span>
        </span>
      {:else}
        <span class="wb-count"><strong>{pageCount}</strong> pagini</span>
      {/if}
      {#if view === 'translate' && editable && !isManga}
        <button
          class="btn fill"
          onclick={submit}
          disabled={submitting || translated === 0}
          title={translated === events.length
            ? 'Trimite release-ul către echipa de verificare'
            : `${events.length - translated} replici încă netraduse. Poți trimite și parțial`}
        >
          Trimite la verificare
        </button>
      {/if}
      <!-- the verdict, always in reach: the full panel (notes, return) sits at
           the bottom of the left column, below the fold on a laptop screen -->
      {#if view === 'verify' && release.state === 'in_review' && canDecide}
        <button
          class="btn fill"
          onclick={approve}
          disabled={submitting}
          title={release.auto
            ? 'Aprobă: se face hardsub-ul, se urcă pe Streamtape și se publică singur'
            : 'Aprobă release-ul și trimite-l la publicare'}
        >
          {release.auto ? 'Aprobă și publică' : 'Aprobă'}
        </button>
      {/if}
    </div>
  </div>

  <div class="editor container">
    <div class="workspace">
      <aside class="rail">
        {#if release.hasVideo}
          <div class="vcard">
            {#if converting}
              <div class="converting">
                <span class="conv-title">{remuxEncode ? 'Se convertește pentru previzualizare…' : 'Se convertește în MP4…'}</span>
                <div class="conv-bar"><div class="conv-fill" style="width:{Math.round(remuxProgress * 100)}%"></div></div>
                <span class="conv-note">
                  {#if remuxState === 'queued'}
                    {remuxPosition > 1 ? `${remuxPosition}‑lea la rând` : 'urmează imediat'}
                  {:else}
                    {Math.round(remuxProgress * 100)}%
                  {/if}
                </span>
                <p class="conv-hint">
                  {#if remuxEncode}
                    Serverul convertește videoul într-un format pe care îl redă orice browser.
                    Durează câteva minute; poți traduce între timp.
                  {:else}
                    Browserele nu redau .mkv, așa că serverul rescrie fișierul ca .mp4.
                    Poți traduce între timp, subtitrarea engleză e deja extrasă.
                  {/if}
                </p>
              </div>
            {:else}
              {#if remuxState === 'failed'}
                <p class="conv-fail">{remuxError || 'Conversia video a eșuat, previzualizarea poate să nu funcționeze.'}</p>
              {/if}
              {#key videoNonce}
                <!--
                  Deliberately NO crossorigin here, unlike the public VideoPlayer.

                  This src 302s to a presigned R2 URL, and R2 does not send
                  Access-Control-Allow-Origin on object GETs. With
                  crossorigin="anonymous" the element fetches in CORS mode, follows
                  the redirect, finds no ACAO and drops the response — a black box
                  with no error anywhere. Without it the fetch is no-cors, which is
                  how a <video> has always been allowed to play a cross-origin file.

                  The cost of no-cors is a tainted resource, which would only matter
                  if we drew this into a canvas. We don't. The subtitles are cues
                  added from script (rebuildPreview), so they need no CORS either.
                -->
                <!-- svelte-ignore a11y_media_has_caption (the Romanian draft is added as a text track from script) -->
                <video
                  bind:this={videoEl}
                  class="preview"
                  controls
                  preload="metadata"
                  src={api.releaseVideoUrl(releaseId, videoNonce)}
                  ontimeupdate={() => (currentMs = (videoEl?.currentTime ?? 0) * 1000)}
                  onerror={() => (previewFailed = true)}
                  onloadedmetadata={onPreviewMeta}
                ></video>
              {/key}
              {#if previewFailed && remuxEncode && remuxState === 'done'}
                <p class="conv-fail">
                  Videoul a fost deja convertit și tot nu pornește aici. Reîncarcă pagina
                  sau încearcă alt browser; dacă nici așa nu merge, fișierul poate fi deteriorat.
                </p>
              {:else if previewFailed}
                <div class="conv-offer">
                  <p>Browserul tău nu poate reda acest video. Fișierul e în regulă, doar formatul nu e suportat aici.</p>
                  <button class="conv-btn" onclick={convertForPreview} disabled={requestingConversion}>
                    Convertește pentru previzualizare
                  </button>
                  <p class="conv-hint">Serverul face o versiune pe care o redă orice browser. Durează câteva minute; poți traduce între timp.</p>
                </div>
              {:else if !remuxEncode}
                <button class="conv-link" onclick={convertForPreview} disabled={requestingConversion}>
                  Previzualizarea nu merge? Convertește videoul
                </button>
              {/if}
            {/if}
          </div>
        {/if}

        {#if !isManga && editable && events.length > 0}
          <!-- The line panel: Aegisub's edit box, under the video so it stays in
               view while the list scrolls. -->
          <section class="card lineed" class:active={selected.size > 0} aria-label="Replica selectată">
            {#if selected.size === 0}
              <span class="v-kicker">Replica selectată</span>
              <p class="le-empty">
                Apasă pe numărul unei replici ca să-i schimbi timpul sau locul pe ecran.
                Shift + clic selectează mai multe.
              </p>
            {:else}
              <div class="le-head">
                {#if one}
                  <span class="le-title">Replica {one.idx + 1}</span>
                  {#if cps(one) > 0}
                    <span class="le-cps" class:warn={cps(one) > cpsLimit}
                          title="Caractere pe secundă. Peste {cpsLimit} se citește greu: prelungește replica sau scurtează textul.">
                      {Math.round(cps(one))} car/s
                    </span>
                  {/if}
                {:else}
                  <span class="le-title">{selected.size} replici</span>
                  <span class="le-range">{formatClock(Math.min(...selEvents.map((e) => e.startMs)))} → {formatClock(Math.max(...selEvents.map((e) => e.endMs)))}</span>
                {/if}
                <button class="le-x" onclick={clearSelection} aria-label="Anulează selecția" title="Anulează selecția (Esc)">✕</button>
              </div>

              {#if one}
                {#key `${one.idx}:${one.startMs}:${one.endMs}`}
                  <div class="le-times">
                    <span class="le-lbl">Început</span>
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs - 100, one.endMs)} title="Începe mai devreme cu 0,1 s" aria-label="Începe mai devreme cu 0,1 s">−</button>
                    <input class="le-in" value={formatClock(one.startMs)} data-orig={formatClock(one.startMs)} inputmode="decimal" aria-label="Început"
                           disabled={editingLines} onkeydown={(e) => timeKey(e)} onchange={(e) => commitTime('start', e.currentTarget)} />
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs + 100, one.endMs)} title="Începe mai târziu cu 0,1 s" aria-label="Începe mai târziu cu 0,1 s">+</button>
                    {#if release.hasVideo}
                      <button class="le-now" disabled={editingLines} onclick={startAtVideo}
                              title="Replica începe la momentul din video și își păstrează durata">acum</button>
                    {:else}<span></span>{/if}

                    <span class="le-lbl">Sfârșit</span>
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs, one.endMs - 100)} title="Se termină mai devreme cu 0,1 s" aria-label="Se termină mai devreme cu 0,1 s">−</button>
                    <input class="le-in" value={formatClock(one.endMs)} data-orig={formatClock(one.endMs)} inputmode="decimal" aria-label="Sfârșit"
                           disabled={editingLines} onkeydown={(e) => timeKey(e)} onchange={(e) => commitTime('end', e.currentTarget)} />
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs, one.endMs + 100)} title="Rămâne pe ecran încă 0,1 s" aria-label="Rămâne pe ecran încă 0,1 s">+</button>
                    {#if release.hasVideo}
                      <button class="le-now" disabled={editingLines} onclick={endAtVideo}
                              title="Replica se termină la momentul din video">acum</button>
                    {:else}<span></span>{/if}

                    <span class="le-lbl">Durată</span>
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs, one.endMs - 500)} title="Mai scurtă cu 0,5 s" aria-label="Mai scurtă cu 0,5 s">−</button>
                    <span class="le-dur">
                      <input class="le-in" value={durText(one)} data-orig={durText(one)} inputmode="decimal" aria-label="Durată în secunde"
                             disabled={editingLines} onkeydown={(e) => timeKey(e)} onchange={(e) => commitTime('dur', e.currentTarget)} />
                      <i>s</i>
                    </span>
                    <button class="step" disabled={editingLines} onclick={() => setTiming(one.startMs, one.endMs + 500)} title="Mai lungă cu 0,5 s" aria-label="Mai lungă cu 0,5 s">+</button>
<span></span>
                  </div>
                {/key}
                <button class="le-link" disabled={editingLines || !nextOfOne || nextOfOne.startMs <= one.startMs} onclick={joinNext}
                            title={nextOfOne ? `Rămâne pe ecran până începe replica ${nextOfOne.idx + 1} (${formatClock(nextOfOne.startMs)})` : 'Nu urmează nicio replică'}>
                      Rămâne pe ecran până la următoarea replică
                    </button>
                <div class="le-line">
                  <span class="le-lbl">Mută toată replica</span>
                  <div class="seg nudge" role="group" aria-label="Mută toată replica în timp">
                    <button disabled={editingLines} onclick={() => setTiming(one.startMs - 1000, one.endMs - 1000)} title="Mai devreme cu o secundă">−1 s</button>
                    <button disabled={editingLines} onclick={() => setTiming(one.startMs - 100, one.endMs - 100)} title="Mai devreme cu o zecime de secundă">−0,1</button>
                    <button disabled={editingLines} onclick={() => setTiming(one.startMs + 100, one.endMs + 100)} title="Mai târziu cu o zecime de secundă">+0,1</button>
                    <button disabled={editingLines} onclick={() => setTiming(one.startMs + 1000, one.endMs + 1000)} title="Mai târziu cu o secundă">+1 s</button>
                  </div>
                </div>
                {#if release.hasVideo}
                  <button class="le-play" onclick={playLine} title="Redă doar replica asta, de la început la sfârșit">
                    ▶ Redă replica <span>{formatSeconds(one.endMs - one.startMs)}</span>
                  </button>
                {/if}
              {:else}
                <div class="le-line">
                  <span class="le-lbl">Mută în timp</span>
                  <div class="seg nudge" role="group" aria-label="Mută replicile în timp">
                    <button disabled={editingLines} onclick={() => editSelection({ shiftMs: -1000 })} title="Toate mai devreme cu o secundă">−1 s</button>
                    <button disabled={editingLines} onclick={() => editSelection({ shiftMs: -100 })} title="Toate mai devreme cu o zecime de secundă">−0,1</button>
                    <button disabled={editingLines} onclick={() => editSelection({ shiftMs: 100 })} title="Toate mai târziu cu o zecime de secundă">+0,1</button>
                    <button disabled={editingLines} onclick={() => editSelection({ shiftMs: 1000 })} title="Toate mai târziu cu o secundă">+1 s</button>
                  </div>
                </div>
                <div class="le-line">
                  <span class="le-lbl">Durata fiecăreia</span>
                  <div class="seg nudge" role="group" aria-label="Schimbă durata fiecărei replici">
                    <button disabled={editingLines} onclick={() => editSelection({ endShiftMs: -500 })} title="Fiecare mai scurtă cu 0,5 s">−0,5</button>
                    <button disabled={editingLines} onclick={() => editSelection({ endShiftMs: -100 })} title="Fiecare mai scurtă cu 0,1 s">−0,1</button>
                    <button disabled={editingLines} onclick={() => editSelection({ endShiftMs: 100 })} title="Fiecare mai lungă cu 0,1 s">+0,1</button>
                    <button disabled={editingLines} onclick={() => editSelection({ endShiftMs: 500 })} title="Fiecare mai lungă cu 0,5 s">+0,5</button>
                  </div>
                </div>
                <button class="le-link" onclick={selectRest} title="Adaugă la selecție toate replicile de după">Selectează și replicile de după</button>
              {/if}

              <div class="le-place">
                <div class="le-grid" role="radiogroup" aria-label="Poziție pe ecran">
                  {#each ALIGN_GRID as a (a)}
                    <button role="radio" aria-checked={selAlign === a} class:on={selAlign === a} disabled={editingLines}
                            title={alignLabel(a)} aria-label={alignLabel(a)} onclick={() => editSelection({ align: a })}><i></i></button>
                  {/each}
                </div>
                <div class="le-placetxt">
                  <span class="le-lbl">Poziție pe ecran</span>
                  <strong>{selAlign ? alignLabel(selAlign) : 'diferite'}</strong>
                  <span class="le-hint">Sus, când jos e ceva important în imagine.</span>
                </div>
              </div>
            {/if}
          </section>
        {/if}

        {#if isManga}
          <div class="card">
            <div class="p-top">
              <span class="p-num">{pageCount}</span>
              <span class="p-suffix">pagini RO</span>
            </div>
            <span class="p-label">{enCount > 0 ? `${enCount} pagini originale alături` : 'fără paginile originale'}</span>
            <p class="p-note">textul e deja în imagini, aici doar se citește și se decide</p>
            {#if enCount > 0}
              <button class="btn ghost wide" onclick={() => (showEn = !showEn)}>
                {showEn ? 'Ascunde originalul' : 'Arată originalul alături'}
              </button>
            {/if}
          </div>
        {:else}
          <div class="card">
            <div class="p-top">
              <span class="p-num">{translated}</span>
              <span class="p-suffix">/ {events.length}</span>
            </div>
            <span class="p-label">replici traduse{aiRows > 0 ? ` · ${aiRows} de la AI` : ''}</span>
            <span class="p-track"><span class="p-fill" style="width:{events.length ? (translated / events.length) * 100 : 0}%"></span></span>
            <p class="p-note">
              {translated < events.length
                ? `mai ai ${events.length - translated} replici`
                : view === 'verify'
                  ? 'totul e tradus: verifică replicile și decide mai jos'
                  : 'totul e tradus, poți trimite la verificare'}
            </p>
            {#if warnRows.length > 0}
              <p class="p-warn">
                ⚠ {warnRows.length === 1 ? 'o replică e' : `${warnRows.length} replici sunt`} peste {cpsLimit} car/s. Vezi filtrul Atenție
              </p>
            {/if}
            <!-- The threshold is a judgement call, not a fact: Romanian runs longer
                 than English at the same timing, so the professional 20 flags lines
                 that read perfectly well. Editable here so it never needs a deploy. -->
            <label class="cps-set">
              Prag viteza
              <input type="number" min="10" max="40" step="1" bind:value={cpsLimit} />
              car/s
            </label>
            <!-- Append a line at the end: credits, a note. Only shown while the
                 release is still editable. -->
            {#if editable}
              <div class="add-line">
                <input
                  type="text"
                  placeholder="Adauga o replica la final (ex: Tradus de ...)"
                  bind:value={newLineText}
                  onkeydown={(e) => e.key === 'Enter' && appendLine()}
                  disabled={addingLine}
                />
                <button class="btn ghost" onclick={appendLine} disabled={addingLine || !newLineText.trim()}>
                  {addingLine ? 'Se adauga...' : '+ Adauga'}
                </button>
              </div>
            {/if}
            {#if editable && translated < events.length}
              <button class="btn ghost wide" onclick={autoTranslate} disabled={translating}>
                {translating ? 'Se traduce…' : '✦ Tradu automat golurile'}
              </button>
            {/if}
            {#if translating}
              <div class="ai-prog" role="progressbar" aria-valuenow={transFilled} aria-valuemin="0" aria-valuemax={transTotal || undefined}>
                <div class="ai-track"><div class="ai-fill" class:indet={!transTotal} style={transTotal ? `width:${(transFilled / transTotal) * 100}%` : ''}></div></div>
                <span class="ai-lbl">
                  {#if transTotal}{transFilled} / {transTotal} replici traduse de AI{:else}se pregătește…{/if}
                </span>
              </div>
            {/if}
            {#if editable && resumeAt !== null && resumeAt > 0}
              <button class="btn ghost wide" onclick={() => jumpTo(resumeAt!)}>
                Continuă de la replica {resumeAt + 1}
              </button>
            {/if}
          </div>
        {/if}

        {#if isManga && view === 'translate' && editable}
          <div class="card">
            <span class="v-kicker">Înlocuiește ediția RO</span>
            <p class="p-note">încarci toate paginile din nou, în ordinea numelor de fișier</p>
            <input
              class="reup"
              type="file"
              accept="image/*"
              multiple
              onchange={(e) => (reupFiles = Array.from((e.currentTarget as HTMLInputElement).files ?? []))}
            />
            <button class="btn ghost wide" onclick={reupload} disabled={reuploading || reupFiles.length === 0}>
              {reuploading ? 'Se încarcă…' : `Înlocuiește paginile${reupFiles.length ? ` (${reupFiles.length})` : ''}`}
            </button>
            <button class="btn fill wide" onclick={submit} disabled={submitting}>Retrimite la verificare</button>
          </div>
        {/if}

        {#if view === 'verify' && release.state === 'in_review' && canDecide}
          <div class="card verdict">
            <span class="v-kicker">Verdictul tău</span>
            <p class="v-summary">
              {isManga
                ? `${pageCount} pagini de citit. Decizi când ai terminat`
                : touched.size === 0
                  ? 'nicio replică corectată încă'
                  : `${touched.size} replici corectate de tine`}
            </p>
            {#if noTranslator}
              <p class="v-note">
                Tradus automat: corectează replicile direct și aprobă. La aprobare traducerea îți este atribuită ție.
              </p>
            {:else}
              <textarea
                class="notes"
                rows="3"
                bind:value={reviewNotes}
                placeholder="Mesaj pentru {release.uploaderName ?? 'traducător'}, obligatoriu dacă returnezi…"
              ></textarea>
            {/if}
            <div class="v-actions">
              {#if !noTranslator}
                <button class="btn ghost warn" onclick={requestChanges} disabled={submitting}>Returnează</button>
              {/if}
              <button class="btn fill grow" onclick={approve} disabled={submitting}>Aprobă release-ul</button>
            </div>
            <p class="v-note">
              {isManga
                ? 'Nu poți edita paginile. Dacă ceva e greșit, returnează cu observații.'
                : 'Corecturile tale mici se păstrează la aprobare, nu mai e nevoie de retrimitere.'}
            </p>
          </div>
        {/if}

        {#if view === 'translate' && release.state === 'changes_requested' && release.reviewNotes}
          <div class="banner warn">
            <span class="b-pill warn">returnat</span>
            <p>„{release.reviewNotes}”{#if release.reviewerName}&nbsp;· <Person name={release.reviewerName} />{/if}</p>
          </div>
        {:else if view === 'translate' && release.state === 'in_review'}
          <div class="banner">
            <span class="b-pill">în verificare</span>
            <p>Trimis către echipa de verificare. Replicile sunt doar în citire până primești răspunsul.</p>
          </div>
        {:else if release.state === 'approved'}
          <div class="banner ok">
            <span class="b-pill ok">aprobat</span>
            <p>
              {release.auto
                ? 'Se publică singur: se face hardsub-ul, se urcă pe Streamtape și apare pe episod. Mersul lui se vede în Admin, la Automatizare.'
                : isManga
                ? 'Așteaptă publicarea: un coordonator confirmă seria și capitolul pe pagina de publicare.'
                : 'Așteaptă publicarea: un coordonator confirmă seria, episodul și sursa pe pagina de publicare.'}
            </p>
          </div>
        {:else if view === 'verify' && release.state !== 'in_review'}
          <div class="banner">
            <p>Release-ul nu mai e în coadă. Starea curentă: {stateLabels[release.state]}.</p>
          </div>
        {/if}

        {#if editable && !isManga}
          <div class="card shortcuts">
            <span class="v-kicker faint">Scurtături</span>
            <div class="sc-row"><kbd>Enter</kbd><span>salvează și trece la următoarea</span></div>
            <div class="sc-row"><kbd>Shift+Enter</kbd><span>rând nou în aceeași replică</span></div>
            <div class="sc-row"><kbd>click pe timp</kbd><span>sare în video la replica aia</span></div>
            <div class="sc-row"><kbd>click pe număr</kbd><span>selectează replica, pentru poziție și timp</span></div>
            <div class="sc-row"><kbd>Shift+click</kbd><span>selectează un interval de replici</span></div>
            <div class="sc-row"><kbd>Esc</kbd><span>anulează selecția</span></div>
          </div>
        {:else if isManga}
          <div class="card shortcuts">
            <span class="v-kicker faint">Scurtături</span>
            <div class="sc-row"><kbd>←</kbd> <kbd>→</kbd><span>pagina anterioară / următoare</span></div>
          </div>
        {/if}
      </aside>

      {#if isManga}
        <section class="flipper">
          <div class="fbar">
            <button class="fnav" onclick={() => flip(-1)} disabled={pageIdx <= 1}>← anterioară</button>
            <span class="fpos">pagina <strong>{pageIdx}</strong> / {pageCount}</span>
            <button class="fnav" onclick={() => flip(1)} disabled={pageIdx >= pageCount}>următoarea →</button>
          </div>
          {#if pageCount === 0}
            <div class="row-empty">Paginile nu mai sunt în staging, release-ul a fost deja publicat.</div>
          {:else}
            <div class="fpages" class:double={showEn && pageIdx <= enCount}>
              <img
                class="fpage"
                src={api.releasePageUrl(releaseId, 'ro', pageIdx)}
                alt="Pagina {pageIdx}, traducerea RO"
              />
              {#if showEn && pageIdx <= enCount}
                <img
                  class="fpage"
                  src={api.releasePageUrl(releaseId, 'en', pageIdx)}
                  alt="Pagina {pageIdx}, originalul"
                />
              {/if}
            </div>
          {/if}
        </section>
      {:else}
      <section class="gridpane">
        <div class="gridbar">
          <div class="tabs" role="tablist" aria-label="Filtre replici">
            {#each filterTabs as t (t.k)}
              <button
                class="tab"
                class:on={filter === t.k}
                role="tab"
                aria-selected={filter === t.k}
                onclick={() => (filter = t.k)}
              >
                {t.label} <span class="t-count">{t.count}</span>
              </button>
            {/each}
          </div>
          <span class="spacer"></span>
          {#if release.hasVideo}
            <button
              class="switch"
              class:on={follow}
              role="switch"
              aria-checked={follow}
              title="Replica activă urmărește redarea video"
              onclick={() => (follow = !follow)}
            >
              <span class="knob"></span>
              <span class="sw-label">urmărește redarea</span>
            </button>
          {/if}
          {#if editable && translated < events.length}
            <button class="jump" onclick={jumpToFirstEmpty}>↓ prima netradusă</button>
          {/if}
        </div>

        <div class="gridcard">
          <div class="row header" role="row">
            <span>#</span><span>timp</span><span>engleză</span><span>română</span><span></span>
          </div>
          <div class="grid" role="table" aria-label="Replici" bind:this={gridEl} onscroll={onGridScroll}>
            {#each visible as ev (ev.id)}
              <div
                class="row"
                role="row"
                data-row={ev.idx}
                class:playing={ev.idx === activeIdx}
                class:selected={selected.has(ev.idx)}
                class:others={byLine.has(ev.idx)}
                style={byLine.has(ev.idx) ? `--who-h:${nameHue(byLine.get(ev.idx)![0].username)}` : undefined}
              >
                {#if editable}
                  <button
                    class="idx sel"
                    class:on={selected.has(ev.idx)}
                    aria-pressed={selected.has(ev.idx)}
                    title="Selectează replica (Shift + clic pentru un interval)"
                    onclick={(e) => toggleSelect(ev.idx, e)}
                  >{ev.idx + 1}</button>
                {:else}
                  <span class="idx">{ev.idx + 1}</span>
                {/if}
                <div class="tcell">
                  <button class="time" class:active={ev.idx === activeIdx} onclick={() => seek(ev.startMs)} title="Sari în video la {clock(ev.startMs)}">
                    {clock(ev.startMs)}
                  </button>
                  {#if (ev.align ?? 2) !== 2}
                    <span class="pos-chip" title="Apare {alignLabel(ev.align)} pe ecran">{alignArrow(ev.align)} {alignLabel(ev.align)}</span>
                  {/if}
                </div>
                <div class="en">{ev.enText || '—'}</div>
                <div class="ro">
                  {#each byLine.get(ev.idx) ?? [] as p (p.userId)}
                    <span class="who" style={`--who-h:${nameHue(p.username)}`} title={p.editing ? `${p.username} scrie aici` : `${p.username} e pe replica asta`}>
                      {#if p.avatarUrl}<img src={api.resolveUrl(p.avatarUrl)} alt="" />{:else}<i>{p.username.charAt(0).toUpperCase()}</i>{/if}
                      {p.username}{p.editing ? ' · scrie…' : ''}
                    </span>
                  {/each}
                  <textarea
                    use:autosize
                    data-idx={ev.idx}
                    rows="1"
                    value={ev.roText}
                    disabled={!editable}
                    placeholder="scrie traducerea…"
                    oninput={grow}
                    onfocus={(e) => {
                      grow(e);
                      rememberPos(ev.idx);
                      presenceAt(ev.idx, true);
                    }}
                    onkeydown={(e) => onKeydown(e, ev)}
                    onblur={(e) => {
                      saveRow(ev, (e.currentTarget as HTMLTextAreaElement).value);
                      presenceAt(ev.idx, false);
                    }}
                  ></textarea>
                  {#if cps(ev) > cpsLimit}
                    <span class="cps">⚠ {Math.round(cps(ev))} car/s, prea rapid de citit, scurtează</span>
                  {/if}
                  {#if view === 'verify' && touched.has(ev.idx)}
                    <span class="fixed-tag">corectat de tine</span>
                  {/if}
                </div>
                <span class="mark" class:err={saving[ev.idx] === 'error'} class:ai={ev.roText !== '' && !ev.edited}>
                  {saving[ev.idx] === 'saving'
                    ? '·'
                    : saving[ev.idx] === 'saved'
                      ? '✓'
                      : saving[ev.idx] === 'error'
                        ? '!'
                        : ev.roText !== '' && !ev.edited
                          ? 'AI'
                          : ''}
                </span>
              </div>
            {:else}
              <div class="row-empty">Nicio replică în filtrul ăsta.</div>
            {/each}
            {#if hiddenCount > 0}
              <div class="row-more">încă {hiddenCount} replici, derulează pentru a le încărca</div>
            {/if}
          </div>
        </div>
        <p class="gridnote">
          Fiecare replică se salvează singură când apeși Enter sau când ieși din câmp.
          Apasă pe numărul unei replici ca s-o selectezi (Shift + clic pentru mai multe),
          apoi schimbă-i timpul sau locul pe ecran din panoul de sub video.
        </p>
      </section>
      {/if}
    </div>
  </div>
{/if}

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && selected.size) {
      clearSelection();
      return;
    }
    if (!isManga || pageCount === 0) return;
    if (document.activeElement instanceof HTMLTextAreaElement || document.activeElement instanceof HTMLInputElement) return;
    if (e.key === 'ArrowRight') flip(1);
    else if (e.key === 'ArrowLeft') flip(-1);
  }}
/>

<style>
  /* ── workbar: sticky context strip under the site header ── */
  .workbar {
    position: sticky; top: var(--header-h); z-index: 40;
    background: color-mix(in srgb, var(--surface-raised) 88%, transparent);
    backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px);
    border-bottom: 1px solid var(--border-subtle);
  }
  .wb-inner {
    display: flex; align-items: center; gap: 14px;
    padding-block: 10px;
  }
  .back {
    font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted);
    white-space: nowrap;
  }
  .back:hover { color: var(--text-primary); }
  .vr { width: 1px; height: 20px; background: var(--border-default); flex: 0 0 auto; }
  /* the title is the only thing allowed to shrink — everything else keeps
     its place on one line */
  .wb-title { display: flex; align-items: center; gap: 11px; min-width: 0; flex: 1; overflow: hidden; }
  .wb-name {
    font-family: var(--font-display); font-size: var(--fs-body); font-weight: var(--fw-semibold);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0;
  }
  .dim { color: var(--text-muted); font-weight: var(--fw-regular); }
  .byline { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); white-space: nowrap; display: inline-flex; align-items: center; gap: 5px; }

  .savestate { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); white-space: nowrap; }
  /* on a laptop the bar is tight: the series name and the verdict button
     matter more than a reminder that autosave is on (saving/saved still show) */
  @media (max-width: 1500px) { .savestate.idle { display: none; } }
  .savestate.saving { color: var(--accent); animation: pulse 1s ease-in-out infinite; }
  .savestate.saved { color: var(--success); }
  @keyframes pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.35; } }

  .wb-prog { display: flex; align-items: center; gap: 9px; flex: 0 0 auto; }
  .wb-count { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); }
  .wb-count strong { color: var(--accent); font-weight: var(--fw-medium); }
  .wb-bar {
    width: 90px; height: 5px; border-radius: var(--radius-pill);
    background: var(--surface-inset); overflow: hidden;
  }
  .wb-fill { display: block; height: 100%; background: var(--accent); border-radius: var(--radius-pill); }

  .state {
    font-family: var(--font-mono); font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    letter-spacing: 0.08em; text-transform: uppercase;
    padding: 3px 10px; border-radius: var(--radius-pill); white-space: nowrap;
    background: var(--surface-overlay); color: var(--text-muted);
  }
  .state.s-in_review { background: color-mix(in srgb, var(--warning) 14%, transparent); color: var(--warning); }
  .state.s-changes_requested { background: color-mix(in srgb, var(--danger) 14%, transparent); color: var(--danger); }
  .state.s-approved, .state.s-published { background: color-mix(in srgb, var(--success) 14%, transparent); color: var(--success); }

  /* ── workspace ── */
  .editor { padding-block: var(--space-5) var(--space-8); }
  .workspace {
    display: grid; grid-template-columns: minmax(300px, 370px) minmax(0, 1fr);
    gap: var(--space-5); align-items: start;
  }
  .rail {
    position: sticky; top: calc(var(--header-h) + 3.6rem);
    display: flex; flex-direction: column; gap: var(--space-3);
    max-height: calc(100vh - var(--header-h) - 4.5rem);
    overflow-y: auto; scrollbar-width: thin;
    /* Reserve the scrollbar's width whether or not it is showing.
       Without this the rail flickers: when its content sits right at the
       max-height, hovering reveals an overlay scrollbar, that steals width,
       the video (width:100%) narrows, the content grows slightly taller,
       crosses the boundary again, and the scrollbar toggles back — the box
       and the preview visibly oscillate under the cursor. */
    scrollbar-gutter: stable;
  }
  @media (max-width: 1000px) {
    .workspace { grid-template-columns: minmax(0, 1fr); }
    .rail { position: static; max-height: none; overflow: visible; }
  }

  .vcard {
    border: 1px solid var(--border-subtle); border-radius: var(--radius-lg);
    overflow: hidden; background: #000; flex: 0 0 auto;
  }
  .preview { display: block; width: 100%; aspect-ratio: 16 / 9; background: #000; }

  /* stands in for the player while the server rewraps an .mkv as .mp4 */
  .converting {
    aspect-ratio: 16 / 9; display: flex; flex-direction: column;
    align-items: center; justify-content: center; gap: 0.6rem;
    padding: 1rem 1.25rem; text-align: center;
  }
  .conv-title { font-weight: 600; color: var(--text-primary); }
  .conv-bar {
    width: 100%; max-width: 260px; height: 6px; border-radius: 999px;
    background: rgba(255, 255, 255, 0.12); overflow: hidden;
  }
  .conv-fill { height: 100%; background: var(--accent); transition: width 0.4s ease; }
  .conv-note { font-size: 0.8rem; color: var(--text-muted); font-variant-numeric: tabular-nums; }
  .conv-hint { margin: 0; font-size: 0.78rem; line-height: 1.5; color: var(--text-muted); max-width: 34ch; }
  .conv-fail {
    margin: 0; padding: 0.6rem 0.75rem; font-size: 0.8rem;
    color: var(--danger); background: rgba(239, 68, 68, 0.08);
  }
  .conv-offer {
    display: flex; flex-direction: column; align-items: flex-start; gap: 0.5rem;
    padding: 0.75rem; font-size: 0.85rem; color: var(--text-primary);
    background: rgba(255, 255, 255, 0.04);
  }
  .conv-offer p { margin: 0; }
  .conv-offer .conv-hint { max-width: none; }
  .conv-btn {
    padding: 0.45rem 0.9rem; border-radius: 8px; border: 0; cursor: pointer;
    font: inherit; font-weight: 600; color: #fff; background: var(--accent);
  }
  .conv-btn:disabled { opacity: 0.6; cursor: default; }
  .conv-btn:focus-visible, .conv-link:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  /* Easy to miss as grey small print, and it is the fix whenever the preview
     is black or silent in one browser, so it is shown as a warning. */
  .conv-link {
    align-self: stretch; margin: 0.5rem 0 0; padding: 7px 10px; cursor: pointer;
    font: inherit; font-size: var(--fs-caption); font-weight: var(--fw-semibold); text-align: left;
    color: var(--danger); background: color-mix(in srgb, var(--danger) 10%, transparent);
    border: 1px solid color-mix(in srgb, var(--danger) 45%, transparent); border-radius: 8px;
  }
  .conv-link:hover:not(:disabled) { background: color-mix(in srgb, var(--danger) 18%, transparent); }
  .conv-link:focus-visible { outline: 2px solid var(--danger); outline-offset: 2px; }
  .conv-link:disabled { opacity: 0.6; cursor: default; }
  /* subtitle cues rendered Netflix/Crunchyroll-style: white text with a soft
     dark outline, no black box behind it */
  .preview::cue {
    background: rgba(0, 0, 0, 0);
    color: #fff;
    /* Hanken Grotesk SemiBold, the site's own face, because that is what gets
       burned into the video (assFontName in subs/ass.go): the preview has to
       show the file members end up watching. */
    font-family: var(--font-body);
    font-weight: 600;
    /* A real outline, not a glow. The burned-in version draws a 3px solid
       border around every glyph (subs/ass.go), which is what makes it read
       crisp; a blurred text-shadow spreads the same darkness over several
       pixels and the letters come out looking thinner and washed out.
       Eight 0-blur offsets reproduce the border, and one soft shadow under
       it keeps some depth against a bright frame.
       Layered shadows rather than -webkit-text-stroke on purpose: the TVs
       this has to run on are Chromium 53-79, where paint-order for HTML text
       is unsupported and a stroke eats into the glyph instead of sitting
       behind it. */
    text-shadow:
      -2px -2px 0 rgba(0, 0, 0, 0.95),
       2px -2px 0 rgba(0, 0, 0, 0.95),
      -2px  2px 0 rgba(0, 0, 0, 0.95),
       2px  2px 0 rgba(0, 0, 0, 0.95),
      -2px  0   0 rgba(0, 0, 0, 0.95),
       2px  0   0 rgba(0, 0, 0, 0.95),
       0   -2px 0 rgba(0, 0, 0, 0.95),
       0    2px 0 rgba(0, 0, 0, 0.95),
       0    2px 6px rgba(0, 0, 0, 0.65);
  }

  .card {
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg); padding: var(--space-4) var(--space-4);
    display: flex; flex-direction: column; gap: var(--space-2); flex: 0 0 auto;
  }
  .p-top { display: flex; align-items: baseline; gap: 7px; }
  .p-num {
    font-family: var(--font-display); font-size: 2rem; font-weight: var(--fw-semibold);
    letter-spacing: -0.015em; line-height: 1;
  }
  .p-suffix { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); }
  .p-label {
    font-family: var(--font-mono); font-size: var(--fs-micro);
    letter-spacing: 0.1em; text-transform: uppercase; color: var(--text-muted);
  }
  .p-track {
    height: 5px; border-radius: var(--radius-pill); background: var(--surface-inset);
    overflow: hidden; margin-top: 4px;
  }
  .p-fill { display: block; height: 100%; background: var(--accent); transition: width var(--motion-base) var(--ease); }
  .p-note { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); line-height: 1.6; }

  /* auto-translate progress */
  .ai-prog { display: flex; flex-direction: column; gap: 6px; margin-top: 4px; }
  .ai-track {
    height: 6px; border-radius: var(--radius-pill); background: var(--surface-inset); overflow: hidden;
  }
  .ai-fill {
    display: block; height: 100%; background: var(--accent);
    border-radius: var(--radius-pill); transition: width var(--motion-base) var(--ease);
  }
  /* indeterminate sweep until the first count lands */
  .ai-fill.indet { width: 35%; animation: ai-sweep 1.1s ease-in-out infinite; }
  @keyframes ai-sweep { 0% { margin-left: -35%; } 100% { margin-left: 100%; } }
  .ai-lbl { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); }
  .p-warn {
    font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--warning);
    line-height: 1.5; border-top: 1px solid var(--border-subtle); padding-top: 10px;
  }

  .cps-set {
    display: flex; align-items: center; gap: 6px;
    font-family: var(--font-mono); font-size: var(--fs-micro);
    color: var(--text-muted); margin-top: 8px;
  }
  .cps-set input {
    width: 54px; padding: 2px 6px; font: inherit;
    background: var(--surface-inset); color: var(--text-primary);
    border: 1px solid var(--border-subtle); border-radius: var(--radius-sm);
  }
  .add-line {
    display: flex; gap: 6px; margin-top: 10px;
  }
  .add-line input {
    flex: 1; min-width: 0; padding: 5px 8px; font: inherit;
    font-size: var(--fs-caption);
    background: var(--surface-inset); color: var(--text-primary);
    border: 1px solid var(--border-subtle); border-radius: var(--radius-sm);
  }

  .verdict { border-color: var(--border-default); }
  .v-kicker {
    font-family: var(--font-mono); font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    letter-spacing: 0.14em; text-transform: uppercase; color: var(--accent);
  }
  .v-kicker.faint { color: var(--text-muted); }
  .v-summary { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); }
  .notes {
    width: 100%; background: var(--surface-inset);
    border: 1px solid var(--border-subtle); border-radius: var(--radius-md);
    color: var(--text-primary); font-size: var(--fs-small); font-family: var(--font-body);
    line-height: var(--lh-snug); padding: var(--space-3);
    resize: vertical; min-height: 4.5rem;
  }
  .notes:focus { outline: none; border-color: var(--accent); }
  .v-actions { display: flex; gap: 9px; }
  .v-actions .grow { flex: 1; }
  .v-note { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); line-height: 1.6; }

  .banner {
    display: flex; flex-direction: column; gap: 8px;
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg); padding: var(--space-3) var(--space-4);
    flex: 0 0 auto;
  }
  .banner p { font-size: var(--fs-small); color: var(--text-muted); line-height: 1.5; }
  .banner.warn { border-color: color-mix(in srgb, var(--warning) 35%, transparent); }
  .banner.ok { border-color: color-mix(in srgb, var(--success) 35%, transparent); }
  .b-pill {
    font-family: var(--font-mono); font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    letter-spacing: 0.1em; text-transform: uppercase; color: var(--text-muted);
  }
  .b-pill.warn { color: var(--warning); }
  .b-pill.ok { color: var(--success); }

  .shortcuts { gap: 0; }
  .shortcuts .v-kicker { margin-bottom: 6px; }
  .sc-row { display: flex; align-items: center; gap: 10px; padding: 8px 0; }
  .sc-row + .sc-row { border-top: 1px solid var(--border-subtle); }
  kbd {
    font-family: var(--font-mono); font-size: var(--fs-micro);
    padding: 3px 7px; border: 1px solid var(--border-default); border-radius: 5px;
    background: var(--surface-inset); color: var(--text-primary); flex: 0 0 auto;
  }
  .sc-row span { font-size: var(--fs-caption); color: var(--text-muted); }

  /* ── grid pane ── */
  .gridbar {
    display: flex; gap: var(--space-4); align-items: center;
    padding-bottom: var(--space-3); flex-wrap: wrap;
  }
  .spacer { flex: 1; }
  .tabs {
    display: flex; gap: 2px; padding: 3px;
    background: var(--surface-raised); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .tab {
    font-size: var(--fs-caption); font-weight: var(--fw-medium);
    padding: 7px 12px; border-radius: var(--radius-sm); border: 0; cursor: pointer;
    background: transparent; color: var(--text-muted);
  }
  .tab:hover { color: var(--text-primary); }
  .tab.on { background: var(--surface-overlay); color: var(--text-primary); font-weight: var(--fw-semibold); }
  .t-count { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); }
  .tab.on .t-count { color: var(--accent); }

  .switch {
    display: inline-flex; align-items: center; gap: 8px;
    background: none; border: 0; cursor: pointer; padding: 0;
  }
  .switch .knob {
    position: relative; width: 34px; height: 20px; border-radius: var(--radius-pill);
    background: var(--surface-overlay); border: 1px solid var(--border-default);
    transition: background var(--motion-base) var(--ease); flex: 0 0 auto;
  }
  .switch .knob::after {
    content: ''; position: absolute; top: 2px; left: 2px;
    width: 14px; height: 14px; border-radius: 50%;
    background: var(--text-muted); box-shadow: var(--shadow-1);
    transition: left var(--motion-base) var(--ease), background var(--motion-base) var(--ease);
  }
  .switch.on .knob { background: var(--accent); border-color: var(--accent); }
  .switch.on .knob::after { left: 16px; background: var(--on-accent); }
  .sw-label { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); }
  .switch:hover .sw-label { color: var(--text-primary); }

  .jump {
    font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted);
    padding: 7px 12px; border: 1px solid var(--border-default); border-radius: var(--radius-sm);
    background: transparent; cursor: pointer;
  }
  .jump:hover { color: var(--text-primary); border-color: var(--border-strong); }

  /* The grid scrolls inside its own pane (Aegisub-style): the column header
     is pinned above it, and the rail never leaves view. */
  .gridcard {
    border: 1px solid var(--border-subtle); border-radius: var(--radius-lg);
    background: var(--surface-raised); overflow: hidden;
  }
  .grid {
    max-height: calc(100vh - var(--header-h) - 12rem);
    min-height: 380px;
    overflow-y: auto; overscroll-behavior: contain;
    /* Same reason as .rail: a list that just fits would flicker as the
       scrollbar appears and disappears under the cursor. */
    scrollbar-gutter: stable;
  }
  .row {
    display: grid; grid-template-columns: 3rem 4.2rem 1fr 1fr 1.6rem;
    gap: var(--space-3); align-items: start;
    padding: var(--space-3) var(--space-4);
    border-bottom: 1px solid var(--border-subtle);
    box-shadow: inset 3px 0 0 transparent;
  }
  .row:last-child { border-bottom: 0; }
  .row.playing {
    box-shadow: inset 3px 0 0 var(--accent);
    background: color-mix(in srgb, var(--accent) 5%, transparent);
  }
  .row.header {
    font-size: var(--fs-micro); font-family: var(--font-mono);
    text-transform: uppercase; letter-spacing: 0.1em; color: var(--text-muted);
    border-bottom: 1px solid var(--border-default);
    padding-block: 10px;
  }
  .row-empty { padding: var(--space-7); text-align: center; color: var(--text-muted); font-size: var(--fs-small); }
  .row-more {
    padding: var(--space-3); text-align: center; color: var(--text-muted);
    font-family: var(--font-mono); font-size: var(--fs-micro);
    letter-spacing: 0.06em; text-transform: uppercase;
  }
  .idx { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); padding-top: 7px; }
  .time {
    font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted);
    background: none; border: 0; cursor: pointer; padding: 7px 0 0; text-align: left;
  }
  .time:hover { color: var(--accent-hover); }
  .time.active { color: var(--accent); }
  .en {
    font-size: var(--fs-small); color: var(--text-muted);
    white-space: pre-wrap; padding-top: 6px; line-height: var(--lh-snug);
    text-wrap: pretty;
  }
  .ro { min-width: 0; }
  /* underline field, sketch-style: no box until you're in it */
  .ro textarea {
    width: 100%; background: transparent;
    border: 0; border-bottom: 1px solid var(--border-default); border-radius: 0;
    color: var(--text-primary); font-size: var(--fs-small); font-family: var(--font-body);
    line-height: var(--lh-snug); padding: 6px 2px;
    resize: none; overflow: hidden; min-height: 2rem; outline: none;
  }
  .ro textarea:focus { border-bottom-color: var(--accent); }
  .ro textarea:disabled { opacity: 0.6; border-bottom-color: transparent; }
  .ro textarea::placeholder { color: var(--text-faint); }
  .cps {
    display: block; font-family: var(--font-mono); font-size: var(--fs-micro);
    color: var(--warning); margin-top: 5px;
  }
  .fixed-tag {
    display: block; font-family: var(--font-mono); font-size: var(--fs-micro);
    letter-spacing: 0.08em; text-transform: uppercase; color: var(--accent); margin-top: 5px;
  }
  .mark { font-family: var(--font-mono); color: var(--accent); padding-top: 7px; font-size: var(--fs-caption); }
  /* selection: the line number doubles as its checkbox */
  .idx.sel {
    background: none; border: 1px solid transparent; border-radius: 6px; cursor: pointer;
    padding: 6px 0 2px; width: 2.2rem; text-align: center;
  }
  .idx.sel:hover { border-color: var(--border-default); color: var(--text-primary); }
  .idx.sel.on { background: var(--accent); border-color: var(--accent); color: #fff; }
  .idx.sel:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .row.selected { background: color-mix(in srgb, var(--accent) 9%, transparent); }
  .tcell { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; min-width: 0; }
  /* wraps inside the narrow time column ("↗ mijloc, / dreapta") instead of
     running over the English text beside it on a laptop screen */
  .pos-chip {
    font-family: var(--font-mono); font-size: var(--fs-micro); letter-spacing: 0.02em; line-height: 1.35;
    color: var(--accent); border: 1px solid color-mix(in srgb, var(--accent) 45%, transparent);
    border-radius: 8px; padding: 1px 5px; max-width: 100%; overflow-wrap: anywhere;
  }
  .seg { display: inline-flex; border: 1px solid var(--border-default); border-radius: 8px; overflow: hidden; }
  .seg button {
    background: none; border: 0; border-right: 1px solid var(--border-default); cursor: pointer;
    padding: 5px 10px; font: inherit; font-size: var(--fs-caption); color: var(--text-secondary, var(--text-muted));
  }
  .seg button:last-child { border-right: 0; }
  .seg button:hover:not(:disabled) { color: var(--text-primary); background: color-mix(in srgb, var(--accent) 8%, transparent); }
  .seg.nudge button { font-family: var(--font-mono); font-variant-numeric: tabular-nums; }
  .seg button:disabled { opacity: 0.5; cursor: default; }
  .seg button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }

  /* ── line panel (under the video) ── */
  .lineed { gap: var(--space-3); }
  .lineed.active { border-color: color-mix(in srgb, var(--accent) 45%, var(--border-subtle)); }
  .le-empty { margin: 0; font-size: var(--fs-caption); color: var(--text-muted); line-height: 1.5; }
  .le-head { display: flex; align-items: center; gap: var(--space-2); }
  .le-title { font-weight: var(--fw-semibold); font-size: var(--fs-small); color: var(--text-primary); }
  .le-range { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); font-variant-numeric: tabular-nums; }
  .le-cps {
    font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted);
    border: 1px solid var(--border-default); border-radius: 999px; padding: 1px 7px;
  }
  .le-cps.warn { color: var(--warning); border-color: color-mix(in srgb, var(--warning) 55%, transparent); }
  .le-x {
    margin-left: auto; background: none; border: 0; color: var(--text-muted); cursor: pointer;
    font-size: 1rem; padding: 2px 6px; border-radius: 6px;
  }
  .le-x:hover { color: var(--text-primary); }
  .le-lbl {
    font-family: var(--font-mono); font-size: var(--fs-micro); letter-spacing: 0.06em;
    text-transform: uppercase; color: var(--text-muted);
  }
  /* label | − | value | + | action, one row per field */
  .le-times {
    display: grid; grid-template-columns: auto 26px minmax(10ch, 1fr) 26px auto;
    align-items: center; gap: 6px 6px;
  }
  .le-in {
    width: 100%; min-width: 0; text-align: center;
    font-family: var(--font-mono); font-size: var(--fs-caption); font-variant-numeric: tabular-nums;
    color: var(--text-primary); background: var(--surface-inset);
    border: 1px solid var(--border-subtle); border-radius: 6px; padding: 5px 4px;
  }
  .le-in:focus { outline: 2px solid var(--accent); outline-offset: 0; border-color: transparent; }
  .le-dur { position: relative; display: block; }
  .le-dur .le-in { padding-right: 18px; }
  .le-dur i {
    position: absolute; right: 8px; top: 50%; transform: translateY(-50%);
    font-style: normal; font-size: var(--fs-micro); color: var(--text-muted); pointer-events: none;
  }
  .step, .le-now, .le-play, .le-link {
    font: inherit; cursor: pointer; border-radius: 6px; color: var(--text-primary);
    background: none; border: 1px solid var(--border-default);
  }
  .step { height: 28px; padding: 0; font-family: var(--font-mono); font-size: var(--fs-body); line-height: 1; }
  .le-now { font-size: var(--fs-micro); padding: 5px 8px; white-space: nowrap; }
  .step:hover:not(:disabled), .le-now:hover:not(:disabled), .le-link:hover {
    border-color: var(--accent); color: var(--accent);
  }
  .step:disabled, .le-now:disabled, .le-link:disabled { opacity: 0.45; cursor: default; }
  .le-line { display: flex; flex-direction: column; gap: 5px; }
  .le-line .seg { align-self: stretch; }
  .le-line .seg button { flex: 1; }
  .le-play {
    display: flex; align-items: center; justify-content: center; gap: 8px; padding: 7px 10px;
    border-color: var(--accent); background: var(--accent); color: #fff; font-weight: var(--fw-semibold);
    font-size: var(--fs-caption);
  }
  .le-play span { font-family: var(--font-mono); font-weight: 400; opacity: 0.85; }
  .le-play:hover { filter: brightness(1.08); }
  .le-link { font-size: var(--fs-caption); padding: 5px 10px; }
  .le-place {
    display: flex; align-items: center; gap: var(--space-3);
    padding-top: var(--space-3); border-top: 1px solid var(--border-subtle);
  }
  /* a tiny 16:9 screen with nine spots, like Aegisub's alignment picker */
  .le-grid {
    display: grid; grid-template-columns: repeat(3, 1fr); grid-template-rows: repeat(3, 1fr);
    width: 84px; aspect-ratio: 16 / 9; flex: 0 0 auto; padding: 3px; gap: 2px;
    background: var(--surface-inset); border: 1px solid var(--border-default); border-radius: 6px;
  }
  .le-grid button {
    display: grid; place-items: center; padding: 0; border: 0; border-radius: 3px;
    background: none; cursor: pointer;
  }
  .le-grid button i {
    width: 6px; height: 6px; border-radius: 50%;
    background: color-mix(in srgb, var(--text-muted) 55%, transparent);
  }
  .le-grid button:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .le-grid button.on i { width: 10px; height: 10px; background: var(--accent); }
  .le-grid button:focus-visible { outline: 2px solid var(--accent); outline-offset: 0; }
  .le-placetxt { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .le-placetxt strong { display: block; font-size: var(--fs-small); color: var(--text-primary); }
  .le-placetxt strong::first-letter { text-transform: uppercase; }
  .le-hint { font-size: var(--fs-micro); color: var(--text-muted); }
  .le-x:focus-visible, .step:focus-visible, .le-now:focus-visible, .le-play:focus-visible, .le-link:focus-visible {
    outline: 2px solid var(--accent); outline-offset: 2px;
  }
  /* One column on small screens: the panel would be far above the list, so
     while lines are selected it rides along at the bottom of the screen. */
  @media (max-width: 1000px) {
    .lineed:not(.active) { display: none; }
    .lineed.active {
      position: fixed; left: 0; right: 0; bottom: 0; z-index: 60;
      max-height: 55vh; overflow-y: auto; border-radius: var(--radius-lg) var(--radius-lg) 0 0;
      box-shadow: 0 -8px 24px rgb(0 0 0 / 0.25);
    }
  }
  .mark.err { color: var(--danger); }
  /* machine-filled row, not yet reviewed by a human */
  .mark.ai { color: var(--warning); font-size: var(--fs-micro); letter-spacing: 0.05em; }

  .gridnote {
    font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted);
    margin-top: 12px; line-height: 1.6;
  }

  /* ── manga flipper (4.6): pages arrive finished, the pane just reads ── */
  .flipper { min-width: 0; }
  .fbar {
    display: flex; align-items: center; justify-content: center; gap: var(--space-4);
    padding-bottom: var(--space-3);
  }
  .fnav {
    font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted);
    padding: 7px 12px; border: 1px solid var(--border-default); border-radius: var(--radius-sm);
    background: transparent; cursor: pointer;
  }
  .fnav:hover:not(:disabled) { color: var(--text-primary); border-color: var(--border-strong); }
  .fnav:disabled { opacity: 0.4; cursor: not-allowed; }
  .fpos { font-family: var(--font-mono); font-size: var(--fs-caption); color: var(--text-muted); }
  .fpos strong { color: var(--accent); font-weight: var(--fw-medium); }
  .fpages {
    display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3);
    justify-items: center;
  }
  .fpages.double { grid-template-columns: 1fr 1fr; }
  .fpage {
    max-width: 100%; height: auto; border-radius: var(--radius-md);
    border: 1px solid var(--border-subtle); background: var(--surface-raised);
  }
  .reup { font-size: var(--fs-caption); color: var(--text-muted); }
  .reup::file-selector-button {
    border: 1px solid var(--border-default); background: var(--surface-inset);
    color: var(--text-primary); font-weight: var(--fw-semibold); font-size: var(--fs-caption);
    padding: 7px 12px; border-radius: var(--radius-sm); margin-right: 10px; cursor: pointer;
  }

  .btn {
    font-weight: var(--fw-semibold); font-size: var(--fs-small);
    padding: 10px 16px; border-radius: var(--radius-md); white-space: nowrap; cursor: pointer;
    transition: background var(--motion-fast) var(--ease);
  }
  .btn.wide { width: 100%; text-align: center; }
  .btn.fill { background: var(--accent); color: var(--on-accent); border: none; }
  .btn.fill:hover { background: var(--accent-hover); }
  .btn.ghost { border: 1px solid var(--border-default); background: transparent; color: var(--text-primary); }
  .btn.ghost:hover { background: var(--surface-overlay); }
  .btn.ghost.warn { color: var(--warning); border-color: color-mix(in srgb, var(--warning) 45%, transparent); }
  .btn.ghost.warn:hover { background: color-mix(in srgb, var(--warning) 10%, transparent); }
  .btn:disabled { opacity: 0.5; cursor: not-allowed; }

  .muted { color: var(--text-muted); }
  .center { text-align: center; padding: var(--space-8); }
  .empty { text-align: center; padding: var(--space-8) var(--space-4); color: var(--text-muted); }
  .empty a { color: var(--accent); }

  @media (max-width: 700px) {
    .row { grid-template-columns: 2.2rem 4.2rem 1fr 1.2rem; }
    .en { display: none; }
    .row.header span:nth-child(3) { display: none; }
    .byline, .savestate { display: none; }
    .wb-inner { flex-wrap: wrap; }
  }
  .auto-tag { font-family: var(--font-mono); font-size: var(--fs-micro); text-transform: uppercase; letter-spacing: 0.06em; color: var(--accent); border: 1px solid color-mix(in srgb, var(--accent) 45%, transparent); padding: 1px 6px; border-radius: 4px; }
  /* presence: the others in this release (workbar) and the line each is on */
  .here { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; flex: 0 0 auto; }
  .here-av {
    width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; overflow: hidden;
    margin-left: -6px; font-size: 11px; font-weight: var(--fw-semibold); color: #fff;
    background: hsl(var(--who-h) 55% 42%); box-shadow: 0 0 0 2px hsl(var(--who-h) 70% 60%);
  }
  .here-av:first-child { margin-left: 0; }
  .here-av img { width: 100%; height: 100%; object-fit: cover; }
  .here-more, .here-txt { font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); }
  .row.others { box-shadow: inset 3px 0 0 hsl(var(--who-h) 70% 60%); }
  .who {
    display: inline-flex; align-items: center; gap: 5px; align-self: flex-start; margin-bottom: 4px;
    padding: 1px 8px 1px 2px; border-radius: var(--radius-pill); font-size: var(--fs-micro); font-weight: var(--fw-semibold);
    color: #fff; background: hsl(var(--who-h) 55% 40%); white-space: nowrap; max-width: 100%; overflow: hidden; text-overflow: ellipsis;
  }
  .who img, .who i { width: 16px; height: 16px; border-radius: 50%; object-fit: cover; flex: 0 0 auto; }
  .who i { display: grid; place-items: center; font-style: normal; font-size: 10px; background: hsl(var(--who-h) 50% 30%); }
</style>
