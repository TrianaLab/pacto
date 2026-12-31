// W3 P3 (#706 4.2): the catalog opens at the offering's level as boxes in the same scene. At scale (3,000 offerings with
// 200-character names over many interface families) it folds: no plate holds more than CAT_PER boxes, no more than
// CAT_FAMS plates of families are drawn, every offering is reachable (drawn, in a fold's pages or a family the side panel
// lists), and no two boxes or plates overlap.
import { it, expect } from 'vitest';
import { catalogScene, famOf, CAT_PER, CAT_PAGE, CAT_FAMS, type CatOff } from './scenes.ts';
import type { Scene } from './geo.ts';

let seed = 3; const r = () => ((seed = (seed * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
const long = (i: number) => `offering-${i}-${'x'.repeat(200)}`.slice(0, 200);
const offs: CatOff[] = Array.from({ length: 3000 }, (_, i) => ({ n: long(i), v: '1.0.0', life: 'active', fam: r() < 0.05 ? undefined : `family-${Math.floor(r() * 40)}`, iface: r() < 0.5 ? 'postgresql' : undefined }));
const foldHref = (f: string, p: number) => `#/build/catalog?fold=${encodeURIComponent(f)}&fp=${p}`;

const overlap = (sc: Scene) => {
  const bad: string[] = [];
  for (let i = 0; i < sc.plats.length; i++) for (let j = i + 1; j < sc.plats.length; j++) {
    const a = sc.plats[i], b = sc.plats[j];
    if (a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.d && b.y < a.y + a.d) bad.push(`plates ${a.label} and ${b.label}`);
  }
  const seen = new Set<string>();
  for (const n of sc.nodes) { const k = `${n.x?.toFixed(2)},${n.y?.toFixed(2)}`; if (seen.has(k)) bad.push(`two boxes at ${k}`); seen.add(k); }
  return bad;
};

it('at 3,000 offerings with 200-character names the top level folds by family, nothing overlaps and every family is reachable', () => {
  const sc = catalogScene(offs, [{ n: 'http-service', v: '1.0.0' }], { foldHref });
  expect(overlap(sc)).toEqual([]);
  const famPlates = sc.plats.filter((p) => p.label !== 'Golden paths' && p.label !== 'More families');
  expect(famPlates.length).toBeLessThanOrEqual(CAT_FAMS);
  const fams = [...new Set(offs.map(famOf))];
  const reached = new Set([...famPlates.map((p) => p.label), ...(sc.more?.['more:families']?.items.map((i) => i.name) ?? [])]);
  expect(fams.filter((f) => !reached.has(f))).toEqual([]);
  // no plate holds more than CAT_PER boxes, and a cut family ends on the box that opens it
  for (const p of famPlates) {
    const inside = sc.nodes.filter((n) => n.x! > p.x && n.x! < p.x + p.w && n.y! > p.y && n.y! < p.y + p.d);
    expect(inside.length, p.label).toBeLessThanOrEqual(CAT_PER);
  }
  expect(sc.nodes.some((n) => n.name.startsWith('More in ') && n.href?.includes('fold='))).toBe(true);
  expect(sc.nodes.find((n) => n.kind === 'golden-path')?.kl, 'a golden path is marked one').toBe('golden path');
});

it('a fold draws one family a page at a time, each offering on exactly one page, nothing overlapping', () => {
  const fam = 'family-7', all = offs.filter((o) => famOf(o) === fam);
  const first = catalogScene(offs, [], { fold: fam, page: 1, foldHref });
  expect(first.pages).toBe(Math.ceil(all.length / CAT_PAGE));
  const drawn: string[] = [];
  for (let p = 1; p <= first.pages; p++) { const sc = catalogScene(offs, [], { fold: fam, page: p, foldHref }); expect(overlap(sc)).toEqual([]); expect(sc.nodes.length).toBeLessThanOrEqual(CAT_PAGE); drawn.push(...sc.nodes.map((n) => n.name)); }
  expect(drawn.sort()).toEqual(all.map((o) => o.n).sort());
  expect(catalogScene(offs, [], { fold: fam, page: 999, foldHref }).nodes.length, 'a page past the end reads the last').toBeGreaterThan(0);
});

it('a small catalog draws every offering at once, each opening its Build page', () => {
  const sc = catalogScene([{ n: 'postgresql', v: '1.0.0', life: 'active', fam: 'database' }, { n: 'redis', v: '7', life: 'deprecated', fam: 'cache' }], [], { foldHref });
  expect(sc.nodes.map((n) => [n.name, n.href]), 'families in name order: cache, then database').toEqual([['redis', '#/build/offer/redis'], ['postgresql', '#/build/offer/postgresql']]);
  expect(sc.pages).toBe(1);
});
