// node --test (the gate leg): crawl.mjs deals its route widths into slices by cost (deal.mjs), never every n-th. Each route
// width is in exactly one slice, the same one whatever order the routes come in, and over the real route map and baseline
// no slice carries more than an even share plus its heaviest route width (dealt every n-th, slice 25 carried twice the mean)
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import * as yaml from 'js-yaml';
import { spawnSync } from 'node:child_process';
import os from 'node:os';
import { dealByCost, unitCost } from './deal.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SLICES = 48; // tests/ciselect functionalLegs: crawl, 48

test('every item is dealt once, the same way whatever its order, and no list passes an even share plus one item', () => {
  for (let k = 1; k < 30; k++) {
    const items = Array.from({ length: 20 + k * 7 }, (_, i) => `r${i}`); const cost = (x) => 1 + ((+x.slice(1) * 37 + k) % 160);
    for (const n of [1, 3, 7, 48]) {
      const d = dealByCost(items, cost, n); assert.equal(d.length, n);
      assert.deepEqual(d.flat().sort(), [...items].sort());
      assert.deepEqual(dealByCost([...items].reverse(), cost, n).map((l) => [...l].sort()), d.map((l) => [...l].sort()), 'the deal moved with the order');
      const tot = items.reduce((a, x) => a + cost(x), 0), top = Math.max(...items.map(cost));
      for (const l of d) assert.ok(l.reduce((a, x) => a + cost(x), 0) <= tot / n + top, `a list carries more than an even share plus one item (k=${k}, n=${n})`);
    }
  }
});

test('the crawl\'s real route widths deal into slices no heavier than an even share plus their heaviest route width', () => {
  const routes = [...yaml.load(fs.readFileSync(path.join(HERE, 'route-map.yaml'), 'utf8')).routes, ...yaml.load(fs.readFileSync(path.join(HERE, 'extra-routes.yaml'), 'utf8')).routes];
  const opens = JSON.parse(fs.readFileSync(path.join(HERE, 'controls-baseline.json'), 'utf8'));
  const units = routes.flatMap((r) => [1440, 390].map((w) => `${r.id}@${w}`)); const cost = (u) => unitCost(opens, ...u.split('@'));
  const slices = dealByCost(units, cost, SLICES), tot = units.reduce((a, u) => a + cost(u), 0), top = Math.max(...units.map(cost));
  const heaviest = Math.max(...slices.map((s) => s.reduce((a, u) => a + cost(u), 0)));
  assert.ok(heaviest <= tot / SLICES + top, `a slice carries ${heaviest}, past an even share ${Math.round(tot / SLICES)} plus the heaviest route width ${top}`);
  const src = fs.readFileSync(path.join(HERE, 'crawl.mjs'), 'utf8');
  assert.match(src, /const units = dealByCost\(/, 'crawl.mjs does not deal its slices by cost');
  assert.doesNotMatch(src, /i % SN === SH/, 'crawl.mjs still slices every n-th route width');
});

// a baseline refresh never keeps a route width silently: one no crawl file recorded whole (absent, or left by a slice that ran
// out of time) fails the refresh by name and nothing is written, unless PARTIAL=1 asks for a sample (run 52898604318's slice
// 25 timed out, so revision@1440 kept controls the page had dropped and every later crawl failed on them)
test('a baseline refresh fails naming each route width no crawl file recorded whole, and writes nothing', () => {
  const d = fs.mkdtempSync(path.join(os.tmpdir(), 'bl-')), file = path.join(d, 'baseline.json');
  const old = fs.readFileSync(path.join(HERE, 'controls-baseline.json'), 'utf8'); fs.writeFileSync(file, old);
  fs.writeFileSync(path.join(d, 'crawl-real-0of2.json'), JSON.stringify({ results: [{ route: 'revision', vp: 1440, key: 'button:Legend', kind: 'button', eff: 'text' }, { route: 'audit', vp: 1440, key: 'route', kind: 'left' }, { route: 'audit', vp: 1440, key: 'button:CSV', kind: 'button', eff: 'download' }] }));
  const run = (env) => spawnSync(process.execPath, [path.join(HERE, 'baseline-from-ci.mjs'), d], { encoding: 'utf8', env: { ...process.env, BASELINE: file, ...env } });
  const a = run({});
  assert.equal(a.status, 1, a.stdout); assert.match(a.stdout, /FAIL stale audit@1440: .*ran out of time/); assert.match(a.stdout, /FAIL stale revision@390: .*no file holds it/);
  assert.doesNotMatch(a.stdout, /stale revision@1440/); assert.equal(fs.readFileSync(file, 'utf8'), old, 'a failing refresh wrote the baseline');
  const b = run({ PARTIAL: '1' }); assert.equal(b.status, 0, b.stdout);
  const nw = JSON.parse(fs.readFileSync(file, 'utf8')), ow = JSON.parse(old);
  assert.ok('button:Legend' in nw['revision@1440'] && !('button:Fit' in nw['revision@1440']), 'a recorded route width was not refreshed'); assert.deepEqual(nw['audit@1440'], ow['audit@1440'], 'a left route width was refreshed from part of its crawl');
  fs.rmSync(d, { recursive: true });
});

// every route with a drawing: IsoStage draws Fit only once the reader leaves its frame (2e9f28cd6e), so a page-level Fit on
// a route's baseline is a stale entry, outside an edit surface (the builder, ?edit=1), where the drawing is never at its frame
test('no route with a drawing keeps a Fit its frame does not draw', () => {
  const routes = [...yaml.load(fs.readFileSync(path.join(HERE, 'route-map.yaml'), 'utf8')).routes, ...yaml.load(fs.readFileSync(path.join(HERE, 'extra-routes.yaml'), 'utf8')).routes];
  const opens = JSON.parse(fs.readFileSync(path.join(HERE, 'controls-baseline.json'), 'utf8')); let maps = 0;
  for (const r of routes) { if (/[?&]edit=1|^#\/build\/service/.test(r.dashboard || '')) continue;
    for (const w of [1440, 390]) { const c = opens[`${r.id}@${w}`]; if (!c || !('button:Zoom in' in c)) continue; maps++;
      assert.ok(!('button:Fit' in c), `${r.id}@${w}: the baseline lists a Fit the drawing does not draw at its frame (a stale entry: refresh it from a crawl)`); } }
  assert.ok(maps > 20, `only ${maps} route widths with a drawing found: the test reads no map`);
});
