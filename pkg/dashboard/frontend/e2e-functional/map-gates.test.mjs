// node --test (the gate leg): a served ladder carries no gates (e4ec1199ef), so a job reads a step's gates once, from the
// one reader (map-gates.mjs stepGates over window.stepGates for a served ladder, or window.platformMap for the map a person edits): no job reads .gates off lmModel()'s ladders, where
// they are undefined (dlv-prov threw on l.gates['prod-canary>prod'] in a shard no pull request sampled).
import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const HERE = import.meta.dirname;
// a job that reads lmModel() and a .gates field without reading the platform map reads the served ladder's gates
export const servedGates = (src) => /\blmModel\b/.test(src) && /\bl\.gates\b|\.gates\[|gates: l\.gates/.test(src) && !/\bstepGates\(|platformMap(\?\.)?\(/.test(src);

test('the rule itself', () => {
  assert.equal(servedGates("const X = window.lmModel(); X.L.ladders.find((l) => l.gates['a>b'])"), true);
  assert.equal(servedGates("const X = window.lmModel(); const G = (await stepGates(p, M.ladders)).gates; G[l.id]['a>b']"), false);
  assert.equal(servedGates("const m = await window.platformMap(); m.ladders.map((l) => l.gates)"), false);
});

test('no job reads a step\'s gates off a served ladder', () => {
  const bad = readdirSync(HERE).filter((f) => /\.m?js$/.test(f) && !f.endsWith('.test.mjs')).filter((f) => servedGates(readFileSync(join(HERE, f), 'utf8')));
  assert.deepEqual(bad, []);
});
