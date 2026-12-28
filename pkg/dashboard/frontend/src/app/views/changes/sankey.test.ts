import { describe, it, expect } from 'vitest';
import { sankeyLayout, SK, type SkNode, type SkFlow } from './Sankey.svelte';
import { overlaps, type Rect } from '../../../lib/collide.ts';

// a generated impact: `m` things the change does, `r` verdicts, every flow a random number of consumers
function impact(m: number, r: number, seed = 3) {
  const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
  const mids: SkNode[] = Array.from({ length: m }, (_, i) => ({ k: `m${i}`, label: `change ${i}`, tone: i % 2 ? 'err' : 'info' }));
  const rights: SkNode[] = Array.from({ length: r }, (_, i) => ({ k: `r${i}`, label: `verdict ${i}`, tone: 'unknown' }));
  const flows: SkFlow[] = mids.flatMap((x, i) => rights.filter((_, j) => (i + j) % 3 === 0 || j === 0).map((y) => ({ from: x.k, to: y.k, n: 1 + Math.floor(rnd() * 40) })));
  return { mids, rights, flows };
}

describe('sankeyLayout, the impact figure', () => {
  for (const [m, r] of [[1, 1], [2, 3], [4, 6], [12, 9], [30, 40]]) {
    it(`draws ${m} changes and ${r} verdicts with no two nodes or labels overlapping, inside the figure`, () => {
      const { mids, rights, flows } = impact(m, r);
      const L = sankeyLayout(mids, rights, flows);
      for (const [col, x, boxes] of [[mids, SK.xM, L.M], [rights, SK.xR, L.R]] as const) {
        // a node with its label: the label is one 18px line centred on the node
        const rs: Rect[] = col.map((n) => { const b = boxes[n.k], c = b.y + b.h / 2; return [x - 200, Math.min(b.y, c - 9), x + SK.nw + 200, Math.max(b.y + b.h, c + 9)]; });
        for (const b of rs) { expect(b[1], 'inside the figure').toBeGreaterThanOrEqual(-9); expect(b[3]).toBeLessThanOrEqual(L.H + 9); }
        for (let i = 0; i < rs.length; i++) for (let j = i + 1; j < rs.length; j++) expect(overlaps(rs[i], rs[j]), `${col[i].k} and ${col[j].k}`).toBe(false);
      }
      for (const b of L.bands) expect(b.d, 'no band of negative height').not.toMatch(/NaN|Infinity/);
      expect(L.Lh).toBeGreaterThan(0);
    });
  }

  it('keeps the recorded geometry when the column fits', () => {
    const { mids, rights, flows } = impact(2, 3);
    expect(sankeyLayout(mids, rights, flows).H).toBe(SK.minH);
  });
});

// audit r3 W37 (RC39): a long label wraps on its column instead of being cut, a version stays whole
import { sankeyLines } from './Sankey.svelte';
describe('sankeyLines, the labels of the impact figure', () => {
  it('wraps a long name and version on whole parts, cutting only past its lines', () => {
    expect(sankeyLines('payments-reconciler 2.0.0', 20, 3)).toEqual(['payments-reconciler', '2.0.0']);
    const op = sankeyLines('✕ removes openapi.paths[/status].get', 28, 2);
    expect(op.length).toBe(2);
    expect(op.join(' ')).not.toMatch(/…/);
    for (const l of op) expect([...l].length).toBeLessThanOrEqual(28);
    expect(sankeyLines('short', 20, 3)).toEqual(['short']);
    const long = sankeyLines('a-very-long-name-that-goes-on-and-on-and-on-forever-more', 10, 2);
    expect(long).toHaveLength(2);
    expect(long[1].endsWith('…')).toBe(true);
    for (const l of sankeyLines('payments-reconciler-service-api 12.30.4', 20, 3)) expect(l.length).toBeLessThanOrEqual(20);
  });
});
