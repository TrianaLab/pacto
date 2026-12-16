import { describe, it, expect } from 'vitest';
import { placeMarkers, type MarkerIn } from './delivery.ts';
import { overlaps, type Rect } from '../../../lib/collide.ts';

// A generated metro map: `envs` stations in a row, `lads` ladders each crossing every step on its own line (lines 8px
// apart, as the map draws parallel ladders), one 20px gate marker per ladder per step and one step chip per step.
function map(envs: number, lads: number) {
  const stations: Rect[] = Array.from({ length: envs }, (_, c) => [c * 260, -30, c * 260 + 120, 30]);
  const ms: MarkerIn[] = [];
  for (let c = 0; c + 1 < envs; c++) {
    const x0 = c * 260 + 120, x1 = (c + 1) * 260, edge = `e${c}>e${c + 1}`;
    for (let k = 0; k < lads; k++) {
      const y = (k - (lads - 1) / 2) * 8;
      ms.push({ edge, w: 20, h: 20, len: x1 - x0, at: (f) => [x0 + (x1 - x0) * f, y] });
    }
    ms.push({ edge, chip: true, w: 28, h: 20, len: x1 - x0, at: (f) => [x0 + (x1 - x0) * f, 0] });
  }
  return { stations, ms };
}

describe('placeMarkers, the one gate layout of the Delivery and Build maps', () => {
  for (const [envs, lads] of [[2, 1], [3, 2], [5, 4], [6, 12], [8, 40]]) {
    it(`places ${lads} ladders over ${envs} environments with no marker on a station or on another marker`, () => {
      const { stations, ms } = map(envs, lads);
      const { pos, folded } = placeMarkers(stations, ms);
      const boxes = pos.flatMap((p, i) => (p ? [[p[0] - ms[i].w / 2, p[1] - ms[i].h / 2, p[0] + ms[i].w / 2, p[1] + ms[i].h / 2] as Rect] : []));
      for (const b of boxes) for (const s of stations) expect(overlaps(b, s), 'a marker on a station').toBe(false);
      for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) expect(overlaps(boxes[i], boxes[j]), 'two markers overlap').toBe(false);
      // every step shows its markers or its chip, never both and never neither
      for (let c = 0; c + 1 < envs; c++) {
        const e = `e${c}>e${c + 1}`, shown = ms.filter((m, i) => m.edge === e && pos[i]);
        expect(shown.length, e).toBe(folded.has(e) ? 1 : lads);
        expect(shown.every((m) => !!m.chip === folded.has(e)), e).toBe(true);
      }
      if (lads <= 2) expect(folded.size, 'markers that fit never fold').toBe(0);
    });
  }

  it('is a function of its input: the same map places the same way after a reload', () => {
    const a = map(5, 6), b = map(5, 6);
    expect(placeMarkers(a.stations, a.ms)).toEqual(placeMarkers(b.stations, b.ms));
  });
});
