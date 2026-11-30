// The Wrapped result card as an image, for sharing: 1080x1350 (4:5, the shape
// Instagram and Discord show best), in the colours of whichever site theme the
// member wears.
//
// Drawn on a canvas rather than captured from the page: a capture library would
// have to re-create every CSS effect, and any cross-origin poster in the
// picture would make the canvas unreadable. Posters are left out for the same
// reason; only our own logo is drawn.

import type { Wrapped } from '$shared/types';
import { genreRo } from '$lib/types';

const W = 1080, H = 1350, PAD = 84;

/** A theme colour as the browser resolves it (handles var(), color-mix()). */
function color(token: string): string {
  const el = document.createElement('span');
  el.style.color = `var(${token})`;
  el.style.display = 'none';
  document.body.appendChild(el);
  const c = getComputedStyle(el).color;
  el.remove();
  return c;
}

function cssVar(name: string, fallback: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

/** "rgb(1, 2, 3)" with an alpha: canvas gradients want an explicit one. */
function alpha(rgb: string, a: number): string {
  const m = rgb.match(/[\d.]+/g);
  if (!m) return rgb;
  return `rgba(${m[0]}, ${m[1]}, ${m[2]}, ${a})`;
}

function loadImage(src: string): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = src;
  });
}

/** Trim text to a width, with an ellipsis. */
function fit(ctx: CanvasRenderingContext2D, text: string, max: number): string {
  if (ctx.measureText(text).width <= max) return text;
  let t = text;
  while (t.length > 1 && ctx.measureText(t + '…').width > max) t = t.slice(0, -1);
  return t.trimEnd() + '…';
}

export async function renderWrappedCard(w: Wrapped, username: string): Promise<Blob> {
  await document.fonts?.ready;
  const display = cssVar('--font-display', 'Georgia, serif');
  const body = cssVar('--font-body', 'system-ui, sans-serif');
  const mono = cssVar('--font-mono', 'monospace');
  const c = {
    base: color('--surface-raised'),
    inset: color('--surface-inset'),
    border: color('--border-default'),
    accent: color('--accent'),
    deep: color('--accent-strong'),
    gold: color('--warning'),
    text: color('--text-primary'),
    muted: color('--text-muted'),
    faint: color('--text-faint')
  };

  const canvas = document.createElement('canvas');
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext('2d')!;

  // ground and two soft glows in the theme's accent
  ctx.fillStyle = c.base;
  ctx.fillRect(0, 0, W, H);
  for (const [x, y, r, col, a] of [
    [120, 80, 640, c.accent, 0.38],
    [W - 60, H - 120, 700, c.deep, 0.42],
    [W * 0.75, 380, 360, c.gold, 0.14]
  ] as const) {
    const g = ctx.createRadialGradient(x, y, 0, x, y, r);
    g.addColorStop(0, alpha(col, a));
    g.addColorStop(1, alpha(col, 0));
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, W, H);
  }

  // header: logo, label, name
  const logo = await loadImage('/logo.png');
  if (logo) ctx.drawImage(logo, PAD, PAD - 6, 76, 76);
  ctx.textBaseline = 'alphabetic';
  ctx.fillStyle = c.accent;
  ctx.font = `600 28px ${mono}`;
  ctx.letterSpacing = '4px';
  ctx.fillText(`ANIME-KAGE WRAPPED ${w.year}`, PAD + 100, PAD + 30);
  ctx.letterSpacing = '0px';
  ctx.fillStyle = c.muted;
  ctx.font = `500 28px ${body}`;
  ctx.fillText('Anul meu pe Anime-Kage', PAD + 100, PAD + 68);
  ctx.fillStyle = c.text;
  ctx.font = `700 92px ${display}`;
  ctx.fillText(fit(ctx, username, W - PAD * 2), PAD, PAD + 210);

  // three big numbers
  const stats: [string, string][] = [
    [w.episodes.toLocaleString('ro-RO'), 'episoade'],
    [`≈${Math.round(w.hours).toLocaleString('ro-RO')}`, 'ore de anime'],
    w.topPercent ? [`Top ${w.topPercent}%`, 'dintre membri'] : [w.series.toLocaleString('ro-RO'), 'serii']
  ];
  const colW = (W - PAD * 2) / 3;
  stats.forEach(([v, k], i) => {
    const x = PAD + i * colW;
    ctx.fillStyle = c.accent;
    // shrink a long value ("Top 36%") to its column rather than cutting it
    let size = 96;
    do ctx.font = `700 ${size}px ${display}`;
    while (ctx.measureText(v).width > colW - 24 && (size -= 4) > 48);
    ctx.fillText(v, x, 470);
    ctx.fillStyle = c.muted;
    ctx.font = `500 30px ${body}`;
    ctx.fillText(k, x, 516);
  });

  // divider
  ctx.fillStyle = c.border;
  ctx.fillRect(PAD, 572, W - PAD * 2, 2);

  // two lists side by side: top series, top genres
  const leftW = 560, rightX = PAD + leftW + 50, rightW = W - PAD - rightX;
  ctx.fillStyle = c.faint;
  ctx.font = `600 24px ${mono}`;
  ctx.letterSpacing = '3px';
  ctx.fillText('SERIILE DE TOP', PAD, 640);
  ctx.fillText('GENURI', rightX, 640);
  ctx.letterSpacing = '0px';

  w.topSeries.slice(0, 5).forEach((s, i) => {
    const y = 708 + i * 80;
    ctx.fillStyle = i === 0 ? c.accent : c.faint;
    ctx.font = `700 46px ${display}`;
    ctx.fillText(String(i + 1), PAD, y);
    ctx.fillStyle = c.text;
    ctx.font = `${i === 0 ? 700 : 600} ${i === 0 ? 36 : 32}px ${body}`;
    ctx.fillText(fit(ctx, s.title, leftW - 64), PAD + 56, y - 4);
    ctx.fillStyle = c.muted;
    ctx.font = `500 24px ${body}`;
    ctx.fillText(`${s.episodes} ${s.episodes === 1 ? 'episod' : s.episodes >= 20 ? 'de episoade' : 'episoade'}`, PAD + 56, y + 28);
  });

  w.topGenres.slice(0, 5).forEach((g, i) => {
    const y = 708 + i * 80;
    ctx.fillStyle = i === 0 ? c.accent : c.text;
    ctx.font = `${i === 0 ? 700 : 600} ${i === 0 ? 36 : 32}px ${body}`;
    ctx.fillText(fit(ctx, genreRo(g.name), rightW), rightX, y - 4);
    // a small bar for the share
    const max = w.topGenres[0].count || 1;
    ctx.fillStyle = c.inset;
    ctx.fillRect(rightX, y + 16, rightW, 10);
    ctx.fillStyle = i === 0 ? c.accent : alpha(c.accent, 0.55);
    ctx.fillRect(rightX, y + 16, Math.max(14, (g.count / max) * rightW), 10);
  });

  // two short facts about the rhythm of the year
  const MONTHS = ['ianuarie', 'februarie', 'martie', 'aprilie', 'mai', 'iunie', 'iulie', 'august', 'septembrie', 'octombrie', 'noiembrie', 'decembrie'];
  const facts: [string, string][] = [];
  if (w.busiestMonth) facts.push(['LUNA CEA MAI PLINĂ', MONTHS[Number(w.busiestMonth.name.slice(5, 7)) - 1]]);
  if (w.peakHour !== undefined) facts.push(['ORA PREFERATĂ', `pe la ${w.peakHour}:00`]);
  facts.forEach(([k, v], i) => {
    const x = i === 0 ? PAD : rightX;
    ctx.fillStyle = c.faint;
    ctx.font = `600 22px ${mono}`;
    ctx.letterSpacing = '3px';
    ctx.fillText(k, x, 1124);
    ctx.letterSpacing = '0px';
    ctx.fillStyle = c.text;
    ctx.font = `600 36px ${body}`;
    ctx.fillText(v, x, 1168);
  });

  // footer
  ctx.fillStyle = c.border;
  ctx.fillRect(PAD, H - 128, W - PAD * 2, 2);
  ctx.fillStyle = c.muted;
  ctx.font = `600 30px ${body}`;
  ctx.fillText('anime-kage.ro', PAD, H - 72);
  ctx.textAlign = 'right';
  ctx.fillStyle = c.accent;
  ctx.font = `600 30px ${body}`;
  ctx.fillText(`✦ Wrapped ${w.year}`, W - PAD, H - 72);
  ctx.textAlign = 'left';

  return new Promise((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('toBlob'))), 'image/png')
  );
}
