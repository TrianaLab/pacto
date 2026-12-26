// R8-25 (RC60): every empty state names its cause and the action that fixes it. kit/Empty requires both props at the
// type level; this walks every call site under src/app so a site that spreads them away or drops one fails too.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'node_modules' ? [] : files(p)) : f.endsWith('.svelte') ? [p] : []; });

it('every <Empty> call site passes why and act', () => {
  const bad: string[] = [];
  let sites = 0;
  for (const f of files(APP)) {
    for (const m of readFileSync(f, 'utf8').matchAll(/<Empty\b((?:=>|[^>])*?)\/?>/gs)) {
      sites++;
      const a = m[1];
      if (!/\bwhy=/.test(a) || !/\bact=/.test(a)) bad.push(`${relative(APP, f)}: <Empty${a.slice(0, 80)}`);
    }
  }
  expect(sites).toBeGreaterThan(5);
  expect(bad).toEqual([]);
});
