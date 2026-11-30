// Times and on-screen placement for the subtitle editor's line panel.

/**
 * A line's time as the editor shows it: minutes, seconds and hundredths, the
 * precision Aegisub works in. Hours only when there are any: "01:23,45",
 * "1:02:03,40".
 */
export function formatClock(ms: number): string {
  const t = Math.max(0, Math.round(ms / 10)); // hundredths
  const cs = t % 100;
  const s = Math.floor(t / 100) % 60;
  const m = Math.floor(t / 6000) % 60;
  const h = Math.floor(t / 360000);
  const two = (n: number) => String(n).padStart(2, '0');
  return `${h > 0 ? `${h}:${two(m)}` : two(m)}:${two(s)},${two(cs)}`;
}

/**
 * Reads a time typed by hand, forgivingly: "1:23,45", "01:23.4", "83,5",
 * "0:01:23,45", "83". The fraction is decimal, so ",4" is 400 ms. Returns null
 * for anything that is not a time, so the field can refuse it instead of
 * guessing.
 */
export function parseClock(text: string): number | null {
  const m = text.trim().match(/^(?:(\d+):)?(?:(\d+):)?(\d+)(?:[.,](\d{1,3}))?$/);
  if (!m) return null;
  // With one colon the first group is minutes; with two it is hours.
  const [, a, b, sec, frac] = m;
  const hours = b !== undefined ? Number(a) : 0;
  const mins = b !== undefined ? Number(b) : a !== undefined ? Number(a) : 0;
  const secs = Number(sec);
  if ((a !== undefined || b !== undefined) && secs >= 60) return null;
  if (b !== undefined && mins >= 60) return null;
  const ms = frac ? Math.round(Number(`0.${frac}`) * 1000) : 0;
  return ((hours * 60 + mins) * 60 + secs) * 1000 + ms;
}

/** Seconds with one decimal and a comma, for durations: "2,4 s". */
export function formatSeconds(ms: number): string {
  return `${(ms / 1000).toFixed(1).replace('.', ',')} s`;
}

/**
 * The 3x3 placement grid, numbered as in ASS ({\anN}): 7 8 9 on top, 4 5 6 in
 * the middle, 1 2 3 at the bottom. 2, bottom centre, is the usual place. Listed
 * top row first, the order the picker draws them in.
 */
export const ALIGN_GRID = [7, 8, 9, 4, 5, 6, 1, 2, 3] as const;

const ROW = ['jos', 'mijloc', 'sus'];
const COL = ['stânga', 'centru', 'dreapta'];

/** "sus, stânga" for a placement; "jos" alone for the default. */
export function alignLabel(align: number): string {
  const a = align >= 1 && align <= 9 ? align : 2;
  const row = ROW[Math.floor((a - 1) / 3)];
  const col = (a - 1) % 3;
  return col === 1 ? row : `${row}, ${COL[col]}`;
}

/** The arrow a placement points to, for the compact marker on a line. */
export function alignArrow(align: number): string {
  return ['↙', '↓', '↘', '←', '•', '→', '↖', '↑', '↗'][(align >= 1 && align <= 9 ? align : 2) - 1];
}

/**
 * Places a preview cue the way the published subtitle will be placed. Same
 * percentages as the server's WebVTT (subs.vttSettings), so the preview does
 * not promise a spot the real file will not use.
 */
export function placeCue(cue: VTTCue, align: number): void {
  const a = align >= 1 && align <= 9 ? align : 2;
  const row = Math.floor((a - 1) / 3);
  const col = (a - 1) % 3;
  if (row === 1) {
    cue.snapToLines = false;
    cue.line = 50;
    cue.lineAlign = 'center';
  } else if (row === 2) {
    cue.snapToLines = false;
    cue.line = 5;
    cue.lineAlign = 'start';
  }
  if (col !== 1) {
    // positionAlign is missing from some engines; the cue is still placed by
    // position and align without it.
    try {
      cue.positionAlign = col === 0 ? 'line-left' : 'line-right';
    } catch {
      /* not supported */
    }
    cue.position = col === 0 ? 5 : 95;
    cue.align = col === 0 ? 'left' : 'right';
  }
}

export interface PreviewLine {
  idx: number;
  startMs: number;
  endMs: number;
  align?: number;
  text: string;
}

/**
 * The cues the editor preview shows, with lines that are on screen together in
 * the same top or middle spot combined into one cue, each on its own row, in
 * line order.
 *
 * The burn stacks such lines (libass moves a later line below an earlier one);
 * a browser does not: a cue with a set position is drawn exactly there, so
 * three lines moved to the middle at once (a phone post, a sign) landed on top
 * of each other in the preview while the hardsub showed them one under
 * another. Estimating heights to place them apart failed at the preview's
 * small size, where the font's minimum makes every row taller; one cue with
 * several rows is laid out by the browser itself and cannot overlap. Where
 * lines only partly overlap in time, the time is cut at every start and end
 * and each piece shows the lines on screen then. Bottom lines pass through:
 * the browser stacks those itself.
 */
export function previewCues(lines: PreviewLine[]): { startMs: number; endMs: number; align: number; text: string }[] {
  const norm = (a?: number) => (a && a >= 1 && a <= 9 ? a : 2);
  const out: { startMs: number; endMs: number; align: number; text: string }[] = [];
  const byAlign = new Map<number, PreviewLine[]>();
  for (const l of lines) {
    const a = norm(l.align);
    if (a <= 3) {
      out.push({ startMs: l.startMs, endMs: l.endMs, align: a, text: l.text });
      continue;
    }
    byAlign.set(a, [...(byAlign.get(a) ?? []), l]);
  }
  for (const [align, group] of byAlign) {
    const order = [...group].sort((a, b) => a.startMs - b.startMs || a.idx - b.idx);
    const cuts = [...new Set(order.flatMap((l) => [l.startMs, l.endMs]))].sort((a, b) => a - b);
    let open: { startMs: number; endMs: number; text: string } | null = null;
    for (let i = 0; i + 1 < cuts.length; i++) {
      const from = cuts[i];
      const to = cuts[i + 1];
      const text = order
        .filter((l) => l.startMs <= from && l.endMs >= to)
        .map((l) => l.text)
        .join('\n');
      if (open && open.text === text && open.endMs === from) {
        open.endMs = to; // the same lines carry on: one cue, not a flicker
        continue;
      }
      if (open && open.text) out.push({ ...open, align });
      open = { startMs: from, endMs: to, text };
    }
    if (open && open.text) out.push({ ...open, align });
  }
  return out.sort((a, b) => a.startMs - b.startMs);
}
