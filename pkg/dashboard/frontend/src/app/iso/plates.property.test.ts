// R9-29 (RC39): one collision-free label layout. Whatever the drawing (a crowd of models close together, long names, a
// larger label scale), no two plates the layout shows overlap: a plate that cannot stand clear of every other is moved
// (with a leader to its model) or waits for hover, never drawn over another.
import { describe, it, expect } from 'vitest';
import { scene, type INode } from './geo.ts';

type R = [number, number, number, number];
const rectOf = (p: { tf: string; w: number; ph: number }): R => { const m = p.tf.match(/translate\(([-\d.]+),([-\d.]+)\)(?: scale\(([\d.]+)\))?/)!; const k = +(m[3] ?? 1); return [+m[1], +m[2], p.w * k, p.ph * k]; };
const meet = (a: R, b: R) => a[0] < b[0] + b[2] - 0.5 && b[0] < a[0] + a[2] - 0.5 && a[1] < b[1] + b[3] - 0.5 && b[1] < a[1] + a[3] - 0.5;
// a seeded crowd: n models scattered over a small square, names of every length
function crowd(n: number, seed: number, side: number): INode[] {
  let x = seed; const rnd = () => ((x = (x * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  return Array.from({ length: n }, (_, i) => ({ kind: 'service', name: `${['payments', 'refunds-service', 'api-gateway', 'payments-reconciler', 'ledger'][i % 5]}-${i}${i % 3 ? ' 1.2.0' : ''}`, state: (['ok', 'attention', 'unknown', 'breaking'] as const)[i % 4], x: rnd() * side, y: rnd() * side }) as INode);
}
describe('R9-29: no two shown plates overlap (RC39)', () => {
  for (const [n, side, keep, ls] of [[8, 4, true, 1], [12, 5, true, 1], [16, 6, false, 1], [10, 4, true, 1.4], [20, 8, true, 1]] as const) {
    it(`${n} models on a ${side}-unit square, keep ${keep}, label scale ${ls}`, () => {
      for (let seed = 1; seed <= 6; seed++) {
        const L = scene({ plats: [], edges: [], nodes: crowd(n, seed, side), keep } as never, ls);
        const shown = L.nodes.filter((o) => o.plate && !o.plate.cls.includes('hide')).map((o) => [o.n.name, rectOf(o.plate!)] as const);
        const bad = shown.flatMap(([a, ra], i) => shown.slice(i + 1).filter(([, rb]) => meet(ra, rb)).map(([b]) => `${a} / ${b}`));
        expect(bad, `seed ${seed}`).toEqual([]);
      }
    });
  }
});
