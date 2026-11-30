import { describe, expect, it } from 'vitest';
import { alignLabel, formatClock, formatSeconds, parseClock, previewCues } from './subtiming';

describe('formatClock', () => {
  it('shows minutes, seconds and hundredths', () => {
    expect(formatClock(83_450)).toBe('01:23,45');
    expect(formatClock(0)).toBe('00:00,00');
  });
  it('adds hours only when there are any', () => {
    expect(formatClock(3_723_400)).toBe('1:02:03,40');
  });
  it('rounds to the nearest hundredth', () => {
    expect(formatClock(1_005)).toBe('00:01,01');
  });
});

describe('parseClock', () => {
  it('reads the format it shows', () => {
    expect(parseClock('01:23,45')).toBe(83_450);
    expect(parseClock('1:02:03,40')).toBe(3_723_400);
  });
  it('round-trips with formatClock', () => {
    for (const ms of [0, 990, 83_450, 3_723_400]) expect(parseClock(formatClock(ms))).toBe(ms);
  });
  it('accepts a dot, a single digit and bare seconds', () => {
    expect(parseClock('1:23.4')).toBe(83_400);
    expect(parseClock('83,5')).toBe(83_500);
    expect(parseClock(' 83 ')).toBe(83_000);
  });
  it('refuses what is not a time', () => {
    for (const bad of ['', 'abc', '1:75', '1:2:3:4', '1,2,3', '-5']) expect(parseClock(bad)).toBeNull();
  });
});

describe('formatSeconds', () => {
  it('uses a Romanian decimal comma', () => {
    expect(formatSeconds(2_400)).toBe('2,4 s');
  });
});

describe('alignLabel', () => {
  it('names the row, and the side when not centred', () => {
    expect(alignLabel(2)).toBe('jos');
    expect(alignLabel(8)).toBe('sus');
    expect(alignLabel(7)).toBe('sus, stânga');
    expect(alignLabel(6)).toBe('mijloc, dreapta');
  });
  it('treats anything out of range as the default', () => {
    expect(alignLabel(0)).toBe('jos');
  });
});

describe('previewCues', () => {
  const line = (idx: number, startMs: number, endMs: number, align: number, text: string) => ({
    idx, startMs, endMs, align, text
  });

  it('combines lines shown together in the middle into one cue, a row each, in order', () => {
    const out = previewCues([
      line(1, 0, 3000, 5, 'Ne vedem mâine!'),
      line(0, 0, 3000, 5, 'Postare nouă:'),
      line(2, 0, 3000, 5, 'Adu sabia.')
    ]);
    expect(out).toEqual([{ startMs: 0, endMs: 3000, align: 5, text: 'Postare nouă:\nNe vedem mâine!\nAdu sabia.' }]);
  });

  it('cuts partly overlapping lines into pieces, each with the lines on screen then', () => {
    const out = previewCues([line(0, 0, 3000, 8, 'A'), line(1, 1000, 4000, 8, 'B')]);
    expect(out).toEqual([
      { startMs: 0, endMs: 1000, align: 8, text: 'A' },
      { startMs: 1000, endMs: 3000, align: 8, text: 'A\nB' },
      { startMs: 3000, endMs: 4000, align: 8, text: 'B' }
    ]);
  });

  it('keeps separate spots, gaps and bottom lines apart', () => {
    const out = previewCues([
      line(0, 0, 1000, 5, 'mijloc'),
      line(1, 0, 1000, 8, 'sus'),
      line(2, 2000, 3000, 5, 'mai târziu'),
      line(3, 0, 1000, 2, 'jos 1'),
      line(4, 0, 1000, 2, 'jos 2')
    ]);
    expect(out).toHaveLength(5);
    expect(out.filter((c) => c.align === 2).map((c) => c.text)).toEqual(['jos 1', 'jos 2']);
  });
});
