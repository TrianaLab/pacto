// node --test (the gate leg, Makefile test-browser-functional): path-graph's parts (paths-lib parts()) partition its
// walks. Coverage is the union of the parts' walks, so every (seed, mode) must walk in exactly one part, and in the same
// part on every run (a walk that moved between runs would leave a part's record stale), whatever the order the seeds were
// found in; a heavy pair walks alone in its part while there are parts enough.
import test from 'node:test';
import assert from 'node:assert/strict';
import { parts } from './paths-lib.mjs';

const MODES = ['settled0', 'settled1', 'early0', 'early1'];
const route = (h) => h.replace(/^#/, '').split(/[?&]/)[0] + (/focus=/.test(h) ? '?focus=' + h.split('focus=')[1].split(/[:%]/)[0] : '');
const heavy = (f, m) => m.startsWith('settled') && /^\/(build\/(service|path)|services\/)/.test(f);
// a seed set shaped like the real one (108 seeds: Path to production's focus families, the builder's ?add= per offering,
// the wizards, the sources flows) plus generated ones, so the partition holds for every size, not one list
const seedsOf = (k) => [
  ...['env', 'ins', 'ladder', 'new', 'gb'].flatMap((f, i) => Array.from({ length: 1 + ((i * 5 + k) % 12) }, (_, j) => `#/build/path?focus=${f}%3Ax${j}`)),
  ...Array.from({ length: 3 + (k % 20) }, (_, j) => `#/build/service?add=o${j}&from=offerings`),
  ...Array.from({ length: 2 + (k % 9) }, (_, j) => `#/build/new?goal=g${j % 3}&step=${j}`),
  ...Array.from({ length: 1 + (k % 5) }, (_, j) => `#/sources/connect?kind=k${j}&step=3`),
];

test('every (seed, mode) walks in exactly one part, for every seed set and part count', () => {
  for (let k = 0; k < 40; k++) {
    const seeds = seedsOf(k);
    for (const n of [1, 2, 3, 7, 24, 48, 96, 192, 256]) {
      const ps = parts(seeds, MODES, n, route, heavy, 2);
      assert.equal(ps.length, n);
      const units = ps.flatMap((p) => p.flatMap(([, m, g]) => g.map((s) => `${m} ${s}`)));
      const want = MODES.flatMap((m) => seeds.map((s) => `${m} ${s}`));
      assert.equal(units.length, new Set(units).size, `a walk in two parts (k=${k}, n=${n})`);
      assert.deepEqual([...units].sort(), [...want].sort(), `the parts' walks are not every walk (k=${k}, n=${n})`);
      for (const p of ps) for (const [f, m, g] of p) assert.ok(g.every((s) => route(s) === f), `a pair holds another flow's seed (${f})`);
    }
  }
});

test('a walk lands in the same part whatever order its seeds were found in', () => {
  const seeds = seedsOf(7); const n = 192;
  const a = JSON.stringify(parts(seeds, MODES, n, route, heavy, 2));
  for (let r = 1; r < 6; r++) { const rot = [...seeds.slice(r * 7), ...seeds.slice(0, r * 7)]; assert.equal(JSON.stringify(parts(r % 2 ? rot.reverse() : [...rot, seeds[0]], MODES, n, route, heavy, 2)), a); }
});

test('a heavy pair walks alone in its part while there are parts enough, in groups of heavySeeds', () => {
  const seeds = seedsOf(11); const ps = parts(seeds, MODES, 192, route, heavy, 2);
  for (const p of ps) if (p.some(([f, m]) => heavy(f, m))) { assert.equal(p.length, 1); assert.ok(p[0][2].length <= 2); }
});
