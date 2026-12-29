// A gate reads by the label the server serves (root review 18, item 14): a published gate block's row carries it
// (BlockView label, facts.GateLabel: its own name only when a person gave it one) and a gate a draft adds reads as its
// type (GateKinds labels). No source under src/app tells a name a form made from one a person gave by testing the shape
// of the name (a pattern over <kind>-into-<environment>). Every non-test source is judged; nothing is left out.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const sources = (dir: string): string[] => readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? sources(p) : /\.(ts|svelte|js)$/.test(n) && !/\.(test|typetest|testkit)\./.test(n) ? [p] : []; });

it('no source reads a gate block name by its shape: the label is served', () => {
  const files = sources(APP);
  expect(files.length).toBeGreaterThan(300);
  // a pattern over the made-name shape that decides something by testing a name: inline (/…-into-…/.test(x)) or held in a
  // const the file tests (MADE.test(x)); a pattern that rewrites or detects text a person reads is the text layer's
  const hits = files.flatMap((f) => {
    const text = readFileSync(f, 'utf8');
    const held = [...text.matchAll(/(?:const|let)\s+(\w+)\s*=\s*\/[^\n]*-into-[^\n]*\/[a-z]*;/g)].map((m) => m[1]);
    return text.split('\n').flatMap((l, i) => (/\/[^/\n]*-into-[^/\n]*\/[a-z]*\.test\(/.test(l) || held.some((h) => new RegExp(`\\b${h}\\.test\\(`).test(l)) ? [`${relative(APP, f)}:${i + 1}`] : []));
  });
  expect(hits).toEqual([]);
});
