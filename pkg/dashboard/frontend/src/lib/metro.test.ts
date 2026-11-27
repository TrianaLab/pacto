import { describe, it, expect } from 'vitest';
import { metroLevels, metroColumns, metroPaths, metroTracks, metroMarkers, distanceToTrack, MAX_LINES, TRACK_GAP, type Box, type MetroLine } from './metro.ts';

const st = (id: string, ...ups: string[]) => ({ id, ups });

describe('metro layout', () => {
  it('puts each station in the column of its longest chain, and survives a cycle', () => {
    const s = [st('dev'), st('staging', 'dev'), st('prod', 'staging', 'dev'), st('perf', 'staging')];
    const lv = metroLevels(s);
    expect([lv.get('dev'), lv.get('staging'), lv.get('prod'), lv.get('perf')]).toEqual([0, 1, 2, 2]);
    expect(metroColumns(s)[2]).toEqual(['prod', 'perf']);
    const cyc = metroLevels([st('loop', 'loop2'), st('loop2', 'loop')]);
    expect([...cyc.values()].every((v) => Number.isFinite(v))).toBe(true);
  });

  it('draws one line per chain when no ladder is declared, at most six', () => {
    expect(metroPaths([st('dev'), st('staging', 'dev'), st('prod', 'staging'), st('perf', 'staging')]))
      .toEqual([['dev', 'staging', 'prod'], ['dev', 'staging', 'perf']]);
    const fan = [st('root'), ...Array.from({ length: 9 }, (_, i) => st(`e${i}`, 'root'))];
    expect(metroPaths(fan)).toHaveLength(MAX_LINES);
  });
});

describe('gateOnLine', () => {
  const boxes: Record<string, Box> = {
    dev: { x: 0, y: 0, w: 120, h: 80 },
    staging: { x: 240, y: 0, w: 120, h: 80 },
    prod: { x: 480, y: 120, w: 120, h: 80 },
  };
  const lines: MetroLine[] = [
    { id: 'main', name: 'Main', path: ['dev', 'staging', 'prod'] },
    { id: 'fast', name: 'Fast', path: ['dev', 'staging'] },
  ];

  it('runs lines sharing a segment as parallel tracks, from border to border', () => {
    const t = metroTracks(boxes, lines);
    const main = t.find((x) => x.line === 'main' && x.to === 'staging')!;
    const fast = t.find((x) => x.line === 'fast')!;
    expect(Math.abs(main.a[1] - fast.a[1])).toBeCloseTo(TRACK_GAP);
    expect(main.a[0]).toBeCloseTo(120);
    expect(main.b[0]).toBeCloseTo(240);
  });

  it('centres every marker within 2 px of its own line and never overlaps two', () => {
    const tracks = metroTracks(boxes, lines);
    const asks = [
      { id: 'w1', line: 'main', from: 'dev', to: 'staging' },
      { id: 'w2', line: 'main', from: 'dev', to: 'staging' },
      { id: 'w3', line: 'fast', from: 'dev', to: 'staging' },
      { id: 'w4', line: 'main', from: 'staging', to: 'prod' },
      { id: 'gone', line: 'main', from: 'prod', to: 'nowhere' },
    ];
    const marks = metroMarkers(tracks, asks, 24);
    expect(marks.map((m) => m.id).sort()).toEqual(['w1', 'w2', 'w3', 'w4']);
    for (const m of marks) {
      const ask = asks.find((a) => a.id === m.id)!;
      const t = tracks.find((x) => x.line === ask.line && x.from === ask.from && x.to === ask.to)!;
      expect(distanceToTrack([m.x, m.y], t.a, t.b)).toBeLessThan(2);
    }
    const seg = marks.filter((m) => m.id !== 'w4');
    for (const a of seg) for (const b of seg) if (a !== b) expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThanOrEqual(24);
  });
});
