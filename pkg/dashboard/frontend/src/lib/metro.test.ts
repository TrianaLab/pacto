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

  // gateStacksDoNotOverlap (#600 P36e): lines that cross between two columns put their
  // segments' middles on one point, and a segment that skips a column runs over a station.
  const cross: Record<string, Box> = {
    devA: { x: 0, y: 0, w: 120, h: 80 },
    devB: { x: 0, y: 160, w: 120, h: 80 },
    qaA: { x: 300, y: 0, w: 120, h: 80 },
    qaB: { x: 300, y: 160, w: 120, h: 80 },
  };
  const overlaps = (a: { x: number; y: number }, b: { x: number; y: number }, w: number, h: number) => Math.abs(a.x - b.x) < w && Math.abs(a.y - b.y) < h;

  it('keeps the stacks of two crossing lines apart, each on its own line', () => {
    const ls: MetroLine[] = [{ id: 'l1', name: 'One', path: ['devA', 'qaB'] }, { id: 'l2', name: 'Two', path: ['devB', 'qaA'] }];
    const tracks = metroTracks(cross, ls);
    const asks = [{ id: 'w1', line: 'l1', from: 'devA', to: 'qaB' }, { id: 'w2', line: 'l2', from: 'devB', to: 'qaA' }];
    const marks = metroMarkers(tracks, asks, 24, Object.values(cross));
    expect(marks).toHaveLength(2);
    expect(overlaps(marks[0], marks[1], 24, 24)).toBe(false);
    for (const m of marks) {
      const ask = asks.find((a) => a.id === m.id)!;
      const t = tracks.find((x) => x.line === ask.line)!;
      expect(distanceToTrack([m.x, m.y], t.a, t.b)).toBeLessThan(2);
    }
  });

  it('measures each stack by its own size, and moves a stack off a station its segment runs over', () => {
    const skip: Record<string, Box> = { a: { x: 0, y: 0, w: 100, h: 60 }, mid: { x: 200, y: 0, w: 100, h: 60 }, z: { x: 400, y: 0, w: 100, h: 60 } };
    const tracks = metroTracks(skip, [{ id: 'l', name: 'L', path: ['a', 'z'] }]);
    const [m] = metroMarkers(tracks, [{ id: 'w', line: 'l', from: 'a', to: 'z' }], 24, Object.values(skip), { w: { w: 40, h: 24 } });
    const onMid = m.x + 20 > 200 && m.x - 20 < 300;
    expect(onMid).toBe(false);
  });
});
