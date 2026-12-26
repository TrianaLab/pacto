// R13-13: the dirty-form guard (kit/keep.ts) asks window.confirm before a close drops typed input. A browser nobody
// answers dismisses it, so a detector job that filled a form and then left it stood still and reported "nothing happened"
// (path-graph, 350 leaves). Every browser context a job of the detector suite opens answers the guard: it is served
// through memServe, or given leaveGuard, before its first page (e2e-functional/serve-mem.mjs).
import { it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const DIR = join(__dirname, '../../../e2e-functional');

it('every detector browser context answers the dirty-form guard before its first page', () => {
  const seen: string[] = [], bad: string[] = [];
  for (const f of readdirSync(DIR).filter((x) => x.endsWith('.mjs'))) {
    const src = readFileSync(join(DIR, f), 'utf8');
    for (const m of src.matchAll(/\bnewContext\(/g)) {
      const at = `${f}:${src.slice(0, m.index).split('\n').length}`;
      seen.push(at);
      const page = src.indexOf('newPage(', m.index);
      if (!/\b(memServe|leaveGuard)\(/.test(src.slice(m.index, page < 0 ? undefined : page))) bad.push(at);
    }
  }
  expect(seen.length, 'browser contexts found').toBeGreaterThan(20);
  expect(bad, 'contexts that open a page before answering the guard: pass the context to memServe or leaveGuard').toEqual([]);
});
