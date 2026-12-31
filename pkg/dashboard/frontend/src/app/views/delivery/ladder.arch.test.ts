// One ladder drawing (product review #706, C2, W5 P1): the path-to-production scene (MetroCore.svelte, laid out by
// data/pathScene.ts mLayout, over the one selector pathRows) is the only component that draws environments in promotion order.
// Delivery mounts it read-only, Build > The platform in Edit mode, a service page and a Stage page filtered to the
// service. This test fails a second ladder renderer: a layout over ladder paths elsewhere, a markup flow of a ladder's
// path or of ladderRows(…) with arrows between its boxes, or an isometric ladder (geo.ts ladderStack) built outside the
// scenes, whose rungs come through pathRows.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '../../..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' ? [] : files(p)) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$|testkit\.ts$/.test(f) ? [p] : []; });
const ALL = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const);

// the deleted second renderers: their names never come back
const GONE = ['LgMap', 'LgNode', 'LmNode', 'SvcLadder', 'lgCols', 'stagesScene'];
// a markup flow of a ladder: an {#each} over a ladder's path (x.path, x.path.slice(n)) or over the rows of ladderRows(…), whose
// body draws an arrow between its boxes (a .arrow box, an SVG marker-end, a path or a line)
const ARROW = /class="[^"]*\barrow\b|marker-end|<path\b|<line\b/;
function flows(src: string): string[] {
  const lr = [...src.matchAll(/(\w+)\s*=\s*(?:\$derived\()?ladderRows\(/g)].map((m) => m[1]);
  const isLadder = (e: string) => /(^|[^\w.])\w+(\?\.|\.)path(\.slice\([^)]*\))?$/.test(e.trim()) || /ladderRows\(/.test(e) || lr.some((v) => new RegExp(`\\b${v}\\??\\.rows\\b`).test(e));
  const out: string[] = [];
  for (const m of src.matchAll(/\{#each\s+([\s\S]*?)\s+as\b/g)) {
    if (!isLadder(m[1])) continue;
    // the each block's body, up to its own {/each}
    let depth = 0, i = m.index!, end = src.length;
    for (const t of src.slice(i).matchAll(/\{#each\b|\{\/each\}/g)) { depth += t[0] === '{/each}' ? -1 : 1; if (!depth) { end = i + t.index! + t[0].length; break; } }
    if (ARROW.test(src.slice(i, end))) out.push(m[1].trim());
  }
  return out;
}

it('the deleted second ladder renderers are named nowhere in src/', () => {
  expect(ALL.flatMap(([f, s]) => GONE.filter((g) => new RegExp(`\\b${g}\\b`).test(s)).map((g) => `${f}: ${g}`))).toEqual([]);
});
it('only the scene lays out environments in promotion order (mLayout)', () => {
  expect(ALL.filter(([f, s]) => /\bmLayout\(/.test(s) && !['app/views/delivery/MetroCore.svelte', 'app/data/pathScene.ts'].includes(f)).map(([f]) => f)).toEqual([]);
});
it('only the scenes build an isometric ladder (ladderStack), and their rungs come through pathRows', () => {
  expect(ALL.filter(([f, s]) => /\bladderStack\b/.test(s) && !['app/iso/geo.ts', 'app/iso/scenes.ts'].includes(f)).map(([f]) => f)).toEqual([]);
  expect(ALL.find(([f]) => f === 'app/iso/scenes.ts')![1]).toMatch(/\bpathRows\(/);
});
it('no component but the scene draws a ladder as a flow of boxes and arrows', () => {
  expect(ALL.filter(([f]) => f.endsWith('.svelte') && f !== 'app/views/delivery/MetroCore.svelte').flatMap(([f, s]) => flows(s).map((e) => `${f}: {#each ${e}}`))).toEqual([]);
});
it('the detector catches a second ladder flow (seeded cases)', () => {
  expect(flows('<div class="flow">{#each l.path as e (e)}<span class="stn">{e}</span><span class="arrow"></span>{/each}</div>')).toEqual(['l.path']);
  expect(flows('{#each lad.path.slice(1) as b, i (b)}<svg><line x1="0" /></svg>{/each}')).toEqual(['lad.path.slice(1)']);
  expect(flows('<script>const L = $derived(ladderRows(m));</script>{#each L.rows as r (r.env)}<span class="arrow"></span>{/each}')).toEqual(['L.rows']);
  expect(flows('{#each ladderRows(m)!.rows as r (r.env)}<path marker-end="url(#a)" />{/each}')).toEqual(['ladderRows(m)!.rows']);
  // a list of steps named in words, or an editor's move buttons, draws no ladder
  expect(flows('{#each l.path.slice(1) as b, i (b)}<li>{l.path[i]} → {b}</li>{/each}')).toEqual([]);
  expect(flows('{#each checks.filter((c) => c.path) as c (c)}<span class="arrow"></span>{/each}')).toEqual([]);
});
