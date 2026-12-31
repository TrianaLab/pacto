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
import { owner, merge, record, parse, redeal, leftEntry, MARGIN, GRACE } from './paths-merge.mjs';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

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

test('the merge passes an edge any part took, fails one no part took or a part with no record, and on a sample defers what parts only left late', () => {
  const a = parse(record(42, 192, [['settled1', 'taken', 'S :: x'], ['settled1', 'late', 'S :: y'], ['settled1', 'owned', 'O :: z'], ['settled1', 'late', 'U :: v']]));
  const b = parse(record(50, 192, [['settled1', 'taken', 'S :: y'], ['settled1', 'unvisited', 'T :: w'], ['settled0', 'taken', 'T :: w']]));
  assert.equal(a.part, 42); assert.equal(a.of, 192); assert.deepEqual(a.edges[1], ['settled1', 'late', 'S :: y']);
  // T :: w: part 50 could not take it, and an edge is per mode, so settled0 taking it covers no settled1 edge;
  // U :: v: only left at a deadline, so a sample defers it to the whole run
  assert.deepEqual(merge([a, b], [42, 50]), { missing: [], unvisited: ['settled1 | T :: w | left by part 50'], deferred: 1, whole: false, left: ['settled1 | T :: w'] });
  assert.deepEqual(merge([a], [42, 50]).missing, [50]);
  // the whole run defers nothing: every edge no part took fails, late or not
  const all = Array.from({ length: 192 }, (_, i) => i + 1);
  const rest = all.filter((p) => p !== 42 && p !== 50).map((p) => parse(record(p, 192, [])));
  assert.deepEqual(merge([a, b, ...rest], all), { missing: [], unvisited: ['settled1 | T :: w | left by part 50', 'settled1 | U :: v | left by part 42'], deferred: 0, whole: true, left: ['settled1 | T :: w', 'settled1 | U :: v'] });
  assert.deepEqual(merge([a, b, parse(record(58, 192, [['settled1', 'taken', 'T :: w'], ['settled1', 'taken', 'U :: v']]))], [42, 50, 58]), { missing: [], unvisited: [], deferred: 0, whole: false, left: [] });
});

// a part's leftovers never depend on a peer that may not reach them (run 52927098767: 49 edges seen by one part only, left at
// its deadline): every edge the merge would fail has a re-deal entry, the re-deal's record (part 0) taking it clears it, and
// an edge no part wrote an entry for is named
test('every edge no part took is re-dealt, and the re-deal record clears it', () => {
  const all = Array.from({ length: 192 }, (_, i) => i + 1);
  for (let k = 0; k < 50; k++) {
    const recs = [], entries = [];
    for (const p of all) { const edges = []; for (let j = 0; j < 6; j++) { const key = `S${(p * 7 + j * 13 + k) % 97} :: c${j}`, st = ['taken', 'late', 'unvisited', 'taken'][(p + j + k) % 4]; edges.push(['settled1', st, key]); if (st !== 'taken') entries.push(JSON.parse(leftEntry({ m: 'settled1', k: key, seed: `#/s${p}`, sig: key.split(' :: ')[0], hash: '#/x', path: [], a: { kind: 'tab', key: 'c' } }))); } recs.push(parse(record(p, 192, edges))); }
    const m = merge(recs, all); const r = redeal(m.left, entries);
    assert.deepEqual(r.none, [], 'an edge the merge fails with no re-deal entry');
    assert.equal(new Set(r.entries.map((x) => `${x.m} | ${x.k}`)).size, m.left.length, 'an edge re-dealt twice or not at all');
    const again = parse(record(0, 1, r.entries.map((x) => [x.m, 'taken', x.k])));
    assert.deepEqual(merge([...recs, again], all).unvisited, [], 'the re-deal took every edge yet the merge still fails one');
  }
  assert.deepEqual(redeal(['settled1 | Q :: z'], []).none, ['settled1 | Q :: z']);
});

// a part always writes its record (part 42 of run 52927098767 wrote it 50 ms after its upload step looked): the watchdog
// fires GRACE after the deadline, inside the MARGIN before the job cap, an exit or the cap's TERM writes it too, the record
// and the re-deal entries come from one writer over one status, and CI uploads both and re-deals before the merge
test('a part writes its record on every ending, and CI re-deals its leftovers before the merge judges', () => {
  assert.ok(GRACE > 0 && MARGIN - GRACE >= 120, 'the watchdog leaves the upload under two minutes before the cap');
  const here = path.dirname(fileURLToPath(import.meta.url)); const src = fs.readFileSync(path.join(here, 'path-graph.mjs'), 'utf8');
  assert.match(src, /DEADLINE = Date\.now\(\) \+ \(\(\+process\.env\.JOB_TIMEOUT \|\| \d+\) - MARGIN\)/);
  assert.match(src, /setTimeout\(\(\) => \{ writeRecord\(true\);[^\n]*DEADLINE - Date\.now\(\) \+ GRACE \* 1000\)/);
  assert.match(src, /process\.on\('exit', \(\) => writeRecord\(false\)\)/);
  assert.match(src, /process\.once\('SIGTERM', \(\) => \{ writeRecord\(true\)/);
  assert.equal((src.match(/paths-edges-\$\{/g) || []).length, 1, 'the edge record is written outside writeRecord');
  assert.match(src, /filter\(\(e\) => e\.rst === 'late' \|\| e\.rst === 'unvisited'\)\.map\(\(e\) => leftEntry\(e\)/, 'the re-deal entries are not every edge the record leaves');
  const ci = fs.readFileSync(path.join(here, '../../../../.github/workflows/ci.yml'), 'utf8');
  assert.match(ci, /\.out\/paths-left-\*\.jsonl/, 'the parts upload no re-deal entries');
  const job = ci.split('\n  dashboard-functional-paths-redeal:\n')[1]; assert.ok(job, 'no re-deal job');
  assert.match(job.split('\n  ')[0] + job, /PG_REDEAL:/);
  const agg = ci.slice(ci.indexOf('- dashboard-functional-paths\n'), ci.indexOf('Every edge of every flow, taken by some part'));
  assert.match(agg, /- dashboard-functional-paths-redeal\b/, 'the merge does not wait for the re-deal');
});
