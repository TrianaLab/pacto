// node --test (the gate leg, Makefile test-browser-functional): every browser context a job opens goes through the one job
// hook (serve-mem.mjs jobContext, which memServe calls), so every page's pause settles on the checks and reads it has on
// its way (settledWaits) and the dirty-form guard is answered. pe-test read a version's refusal inside the field check's
// debounce and failed a field that refuses at its own place; a job that opens its own context outside the hook reads the
// same way again.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const HERE = import.meta.dirname;
// a context or a page opened on the browser itself (b.newPage() opens a context of its own)
export const opens = (src) => /\.newContext\(|\b(b|browser)\.newPage\(/.test(src);
export const hooked = (src) => /\b(memServe|jobContext)\(/.test(src);

test('the rule itself: a context outside the hook fails, one through it passes', () => {
  assert.equal(opens('const c = await b.newContext(); const p = await c.newPage();') && !hooked('const c = await b.newContext();'), true);
  assert.equal(opens('const p = await b.newPage();'), true);
  assert.equal(hooked('const c = await b.newContext(); await memServe(c);'), true);
  assert.equal(hooked('const c = await b.newContext(); jobContext(c);'), true);
  assert.equal(opens('const p = await ctx.newPage();'), false);
});

test('every job that opens a browser context serves it through jobContext', () => {
  const files = readdirSync(HERE).filter((f) => /\.m?js$/.test(f) && !f.endsWith('.test.mjs'));
  const open = files.filter((f) => opens(readFileSync(join(HERE, f), 'utf8')));
  assert.ok(open.length > 30, `the scan reads the jobs (${open.length})`);
  assert.deepEqual(open.filter((f) => !hooked(readFileSync(join(HERE, f), 'utf8'))), []);
});
