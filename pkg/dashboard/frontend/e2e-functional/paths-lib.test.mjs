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

// the parts that walk one family of flows in one mode share its edges (paths-merge.mjs): every edge has exactly one owner
// among them, the same on every run and whatever order the parts are listed in, the owners spread the edges, and the
// merge fails on an edge no part took and on a part with no record, and passes an edge any part took
import { owner, merge, record, parse } from './paths-merge.mjs';

test('every edge has exactly one owner among its peers, whatever their order, and the owners spread the edges', () => {
  const keys = Array.from({ length: 4000 }, (_, i) => `settled1|/build/path?focus=env # page # choice :: secondary|Gate ${i}|data-g=${i % 37}`);
  for (const peers of [[42], [42, 50], [2, 10, 18, 26, 34, 42, 50, 58, 66, 74, 82, 90, 98, 106, 114, 122, 130, 138]]) {
    const own = keys.map((k) => owner(k, peers));
    assert.ok(own.every((p) => peers.includes(p)));
    assert.deepEqual(keys.map((k) => owner(k, [...peers].reverse())), own, 'the owner moved with the peers\' order');
    const per = peers.map((p) => own.filter((x) => x === p).length);
    assert.equal(per.reduce((a, b) => a + b, 0), keys.length, 'an edge with no owner or two');
    assert.ok(Math.min(...per) > (keys.length / peers.length) * 0.7, `one owner holds too few edges: ${per}`);
  }
});

test('the merge passes an edge any part took, fails one no part took or a part with no record, and on a sample defers what an owner never reached', () => {
  const a = parse(record(42, 192, [['settled1', 'taken', 42, 'S :: x'], ['settled1', 'unvisited', 50, 'S :: y'], ['settled1', 'owned', 42, 'O :: z'], ['settled1', 'unvisited', 50, 'U :: v']]));
  const b = parse(record(50, 192, [['settled1', 'taken', 50, 'S :: y'], ['settled1', 'unvisited', 50, 'T :: w'], ['settled0', 'taken', 50, 'T :: w']]));
  assert.equal(a.part, 42); assert.equal(a.of, 192); assert.deepEqual(a.edges[1], ['settled1', 'unvisited', 50, 'S :: y']);
  // T :: w: its owner (50) registered it and left it; an edge is per mode, so settled0 taking it covers no settled1 edge.
  // U :: v: its owner (50) never reached it, so a sample defers it to the whole run
  assert.deepEqual(merge([a, b], [42, 50]), { missing: [], unvisited: ['settled1 | T :: w | left by part 50, owner 50'], deferred: 1, whole: false });
  assert.deepEqual(merge([a], [42, 50]).missing, [50]);
  // the whole run defers nothing: every edge no part took fails
  const all = Array.from({ length: 192 }, (_, i) => i + 1);
  const rest = all.filter((p) => p !== 42 && p !== 50).map((p) => parse(record(p, 192, [])));
  assert.deepEqual(merge([a, b, ...rest], all).unvisited, ['settled1 | T :: w | left by part 50, owner 50', 'settled1 | U :: v | left by part 42, owner 50']);
  assert.deepEqual(merge([a, b, parse(record(58, 192, [['settled1', 'taken', 58, 'T :: w'], ['settled1', 'taken', 50, 'U :: v']]))], [42, 50, 58]), { missing: [], unvisited: [], deferred: 0, whole: false });
});
