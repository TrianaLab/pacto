// The block just placed stands whole in the drawing (r5-b C18): after an add, the builder's camera brings the placed block
// (the scene focus) inside the drawing's own box, the SVG under the stage's controls and above its foot. Two rules held
// here: panBy moves any block whole into that box (property, seeded), and every source path uses it: IsoStage measures
// the SVG (never the stage, whose foot band read as shown while the SVG cut the block), frames the edit camera on the
// SVG's own box once, and the builder's scene focus falls back to the block placed when nothing is selected.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { panBy, type Box } from './geo.ts';

const inside = (b: Box, d: Box, vw: number, vh: number) => b.left >= Math.max(d.left, 0) && b.top >= Math.max(d.top, 0) && b.right <= Math.min(d.right, vw) && b.bottom <= Math.min(d.bottom, vh);
const move = (b: Box, [dx, dy]: [number, number]): Box => ({ left: b.left + dx, right: b.right + dx, top: b.top + dy, bottom: b.bottom + dy });

it('a block below the SVG but above the stage foot is not in view, and panBy brings it whole inside the SVG (CI, 1280x800)', () => {
  const block = { left: 704, top: 606, right: 742, bottom: 626 }, svg = { left: 451, top: 292, right: 895, bottom: 606 };
  const d = panBy(block, svg, 1280, 800);
  expect(d, 'the stage (to 640) would have read it as shown').not.toBeNull();
  expect(inside(move(block, d!), svg, 1280, 800)).toBe(true);
  expect(panBy(move(block, d!), svg, 1280, 800), 'a block already whole stays put').toBeNull();
});

it('property: any block that fits the drawing ends whole inside it, and one already inside never moves', () => {
  let seed = 7; const r = () => ((seed = (seed * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  for (let i = 0; i < 2000; i++) {
    const vw = 400 + r() * 1600, vh = 300 + r() * 900;
    const dl = r() * vw * 0.5 - 50, dt = r() * vh * 0.5 - 50, d = { left: dl, top: dt, right: dl + 100 + r() * vw, bottom: dt + 100 + r() * vh };
    const vis = { w: Math.min(d.right, vw) - Math.max(d.left, 0), h: Math.min(d.bottom, vh) - Math.max(d.top, 0) };
    const w = r() * vis.w, h = r() * vis.h, bl = (r() - 0.5) * 3 * vw, bt = (r() - 0.5) * 3 * vh, b = { left: bl, top: bt, right: bl + w, bottom: bt + h };
    const m = panBy(b, d, vw, vh);
    if (inside(b, d, vw, vh)) expect(m).toBeNull();
    else expect(inside(move(b, m!), d, vw, vh), JSON.stringify({ b, d, vw, vh })).toBe(true);
  }
});

const src = (f: string) => readFileSync(join(__dirname, f), 'utf8');
it('IsoStage brings the focus into view by the SVG box through panBy, and frames the edit camera on that box once', () => {
  const s = src('IsoStage.svelte');
  expect(s).toMatch(/const panTo = \(g: Element\) => \{[\s\S]{0,400}panBy\(g\.getBoundingClientRect\(\), \(svgEl \?\? host\)\.getBoundingClientRect\(\)/);
  expect(s, 'one in-view rule: no second hand-written bounds test').not.toMatch(/b\.left >= L && b\.right <= R/);
  expect(s, 'the SVG already starts under the controls: the camera never subtracts them again').not.toMatch(/cam\[1\] - top|sr\.height - top/);
  expect(s).toMatch(/const keepFocus = [\s\S]{0,200}sc\.focus[\s\S]{0,200}panTo\(g\)/);
});

it('the builder focuses the block placed last when nothing is selected, and every offering it places is that block', () => {
  const s = src('../views/arrives/ServiceBuilder.svelte');
  expect(s).toMatch(/focus: laid\.has\(sel\) \? sel : laid\.has\(placed\) \? placed : undefined/);
  const adds = [...s.matchAll(/n = addNode\(c, \{ kind: 'offering'/g)];
  expect(adds.length).toBeGreaterThan(0);
  for (const a of adds) expect(s.slice(a.index, a.index! + 600), 'an offering placed becomes the focus').toMatch(/placed = n!\.id/);
});
