// Where a gate kind on a step stands (published, added by the reader's draft or sent for review in their open ask) is the
// platform map plan's (root review 18, item 14: BlockPlan stepGates). No source under src/app works it out from the state
// words a draft gives its own gates: no check that every gate of a kind is drafted, and no read of a gate's state against
// the sent-for-review word. Every non-test source is judged; nothing is left out.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const sources = (dir: string): string[] => readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? sources(p) : /\.(ts|svelte|js)$/.test(n) && !/\.(test|typetest|testkit)\./.test(n) ? [p] : []; });
const DERIVED = [/\.every\(\(\w+\) => isDrafted\(/, /\.state === GATE_ASKED\b/];

it('no source derives whether a gate kind is proposed: the plan serves it', () => {
  const files = sources(APP);
  expect(files.length).toBeGreaterThan(300);
  const hits = files.flatMap((f) => readFileSync(f, 'utf8').split('\n').flatMap((l, i) => DERIVED.filter((re) => re.test(l)).map((re) => `${relative(APP, f)}:${i + 1}: ${re.source}`)));
  expect(hits).toEqual([]);
});
