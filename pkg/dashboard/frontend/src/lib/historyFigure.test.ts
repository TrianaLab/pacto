import { describe, it, expect } from 'vitest';
import { historyModel, segHeights, tickLabel, columnTick, TL_KINDS, TL_HEIGHT } from './historyFigure.ts';

const zero = { missing: 0, failed: 0, held: 0, acceptedUnknown: 0, unverified: 0, released: 0, other: 0 };
const end = '2026-11-08T14:04:00Z';
function timeline(per: (i: number) => Partial<typeof zero>) {
  const start = Date.parse(end) - 24 * 3600_000;
  const buckets = Array.from({ length: 12 }, (_, i) => ({
    start: new Date(start + i * 7200_000).toISOString().replace('.000', ''), end: new Date(start + (i + 1) * 7200_000).toISOString().replace('.000', ''), ...zero, ...per(i),
  }));
  const totals = { ...zero };
  for (const b of buckets) for (const k of Object.keys(zero) as (keyof typeof zero)[]) totals[k] += b[k];
  return { start: buckets[0].start, end, buckets, totals, untimed: 0 };
}

describe('tickLabel', () => {
  it('carries the date of every time, today included (#600 P30)', () => {
    expect(tickLabel('2026-11-08T09:00:00Z')).toBe('Nov 8 09:00');
    expect(tickLabel('2026-11-07T14:04:00Z')).toBe('Nov 7 14:04');
    expect(tickLabel('soon')).toBe('soon');
  });

  it('dates the first column and each column where the day turns', () => {
    const cols = ['2026-11-07T20:00:00Z', '2026-11-07T22:00:00Z', '2026-11-08T00:00:00Z', '2026-11-08T02:00:00Z'].map((start) => ({ start }));
    expect(cols.map((_, i) => columnTick(cols, i))).toEqual(['Nov 7 20:00', '22:00', 'Nov 8 00:00', '02:00']);
  });
});

describe('historyModel', () => {
  it('stacks each column worst on top with floors, and names every missing slice in words', () => {
    const t = timeline((i) => (i === 0 ? { missing: 2, released: 1 } : i === 11 ? { failed: 1, held: 2, released: 40, acceptedUnknown: 1 } : {}));
    const m = historyModel(t, { source: 'records', live: true });
    expect(m.columns).toHaveLength(12);
    expect(m.columns[11].segs.map((s) => s.k.key)).toEqual(['failed', 'held', 'acceptedUnknown', 'released']);
    expect(m.columns[11].segs.map((s) => s.h)).toEqual([4, 4, 4, 73]);
    expect(m.columns[0].missing).toBe(2);
    // A column's count is the length of the list it opens, gaps included.
    expect(m.columns[0].n).toBe(3);
    expect(m.gapWords).toEqual(['2 records between Nov 7 14:04 and Nov 7 16:04']);
    expect(m.ticks).toEqual({ first: 'Nov 7 14:04', mid: 'Nov 8 02:04', last: 'now, Nov 8 14:04' });
    expect(m.caption).toBe('1 failed and 2 held for a person, of 47 changes from Nov 7 14:04 to now, Nov 8 14:04 UTC. The record is missing in 1 slice, 2 records in all.');
    expect(TL_KINDS.find((k) => k.key === 'acceptedUnknown')).toMatchObject({ tone: 'neutral', hatch: true });
  });

  it('never draws a column taller than its box, floors and gaps included (C4)', () => {
    const gaps = (hs: number[]) => hs.reduce((a, b) => a + b, 0) + hs.length - 1;
    // The G1 fixture's buckets: many changes, several small kinds on top.
    for (let i = 0; i < 12; i++) {
      const hs = segHeights([(i * 13) % 40, (i * 7) % 25, 1200 + i * 37, 300].filter(Boolean), 1200 + 11 * 37 + 39 + 24 + 300);
      expect(gaps(hs)).toBeLessThanOrEqual(TL_HEIGHT);
      expect(Math.min(...hs)).toBeGreaterThanOrEqual(4);
    }
    expect(gaps(segHeights([1, 1, 1, 1, 1], 5))).toBeLessThanOrEqual(TL_HEIGHT);
    expect(segHeights([1, 1, 1, 1, 1], 5000)).toEqual([4, 4, 4, 4, 4]);
    expect(segHeights([], 1)).toEqual([]);
  });

  it('never claims a complete record it cannot see', () => {
    const t = { ...timeline(() => ({ missing: 1 })), untimed: 3 };
    const cluster = historyModel(t, { source: 'cluster', live: false });
    expect(cluster.gaps).toHaveLength(0);
    expect(cluster.caption).toContain('Counted from the changes still in the cluster, which cannot show a missing record');
    expect(cluster.caption).toContain('3 changes with no time are not drawn.');
    expect(cluster.ticks.last).toBe('Nov 8 14:04');
    expect(historyModel(t, { source: 'status', live: true }).caption).toContain('this Stage keeps no signed records');
    expect(historyModel(timeline(() => ({})), { source: 'records', live: true }).caption).toContain('No record is missing in this window.');
    // Record problems no line stands for (a missing seq, an unreadable record) are
    // in no column: the caption never calls the record whole.
    const prob = historyModel(timeline(() => ({})), { source: 'records', live: true, problems: 2 });
    expect(prob.caption).not.toContain('No record is missing');
    expect(prob.caption).toContain('2 record problems are listed below and drawn in no column, so the record may be incomplete.');
    expect(prob.alt).toContain('2 more record problems');
  });

  it('counts a column of gaps only, and never draws an unverified release as released', () => {
    const m = historyModel(timeline((i) => (i === 3 ? { missing: 2 } : i === 4 ? { unverified: 1, released: 1 } : {})), { source: 'records', live: true });
    expect(m.columns[3].n).toBe(2);
    expect(m.columns[3].segs).toEqual([]);
    expect(m.columns[4].segs.map((s) => [s.k.key, s.k.tone, !!s.k.hatch])).toEqual([['unverified', 'neutral', true], ['released', 'ok', false]]);
    expect(m.total).toBe(4);
  });
});
