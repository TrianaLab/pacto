// R13-13: the dirty-form guard (kit/keep.ts) asks window.confirm before a close drops typed input. A browser nobody
// answers dismisses it, so a detector job that filled a form and then left it stood still and reported "nothing happened"
// (path-graph, 350 leaves). Every browser context a job of the detector suite opens goes through the one job hook before its
// first page (e2e-functional/serve-mem.mjs jobContext, which memServe calls): it answers the guard, and its pauses settle
// on the checks in flight (settledWaits; pe-test read a version's refusal inside its field check's debounce). A page opened
// on the browser itself (b.newPage()) opens a context of its own outside the hook, so it counts too.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const DIR = join(__dirname, '../../../e2e-functional');

it('every detector browser context goes through the job hook before its first page', () => {
  const seen: string[] = [], bad: string[] = [];
  for (const f of readdirSync(DIR).filter((x) => x.endsWith('.mjs'))) {
    const src = readFileSync(join(DIR, f), 'utf8');
    for (const m of src.matchAll(/\bnewContext\(|\b(?:b|browser)\.newPage\(/g)) {
      const at = `${f}:${src.slice(0, m.index).split('\n').length}`;
      seen.push(at);
      if (!m[0].startsWith('newContext')) { bad.push(at); continue; }
      const page = src.indexOf('newPage(', m.index);
      if (!/\b(memServe|jobContext)\(/.test(src.slice(m.index, page < 0 ? undefined : page))) bad.push(at);
    }
  }
  expect(seen.length, 'browser contexts found').toBeGreaterThan(20);
  expect(bad, 'contexts that open a page outside the job hook: pass the context to memServe or jobContext').toEqual([]);
});

// the guard asks twice over: its confirm on a change of address inside the page, and the browser's own question (beforeunload)
// on a reload or a new address. A listener on the context turns Playwright's own accept of beforeunload off, so leaveGuard
// answers both, or every route reset over typed input aborts its load (crawl build-service at 390, path-graph unvisited)
it('leaveGuard answers the confirm and the reload question, and dismisses any other dialog', async () => {
  const mod = '../../../e2e-functional/serve-mem.mjs'; // a detector module of plain JavaScript, typed here by what the test calls
  const { leaveGuard } = (await import(/* @vite-ignore */ mod)) as { leaveGuard: (ctx: { on: (ev: string, f: (d: unknown) => unknown) => void }) => void };
  let on: ((d: unknown) => unknown) | undefined;
  leaveGuard({ on: (_: string, f: (d: unknown) => unknown) => { on = f; } });
  const ask = (type: string, message: string) => { const got: string[] = []; on!({ type: () => type, message: () => message, page: () => null, accept: async () => { got.push('accept'); }, dismiss: async () => { got.push('dismiss'); } }); return got; };
  expect(ask('beforeunload', '')).toEqual(['accept']);
  expect(ask('confirm', 'The service you are building is not saved. Discard it?')).toEqual(['accept']);
  expect(ask('confirm', 'Delete everything?')).toEqual(['dismiss']);
  expect(ask('alert', 'hello')).toEqual(['dismiss']);
});
