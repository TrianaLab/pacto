// R9-39 (minor, shell): one possessive rule. Every "<name>'s" a page, dialog, toast or prompt says reads kit/words.ts
// possessive, so a name that ends in s reads "payments' page", never "payments's page". This fails any template or markup
// that glues 's onto a value itself.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { possessive } from './kit/words.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === '__snapshots__' || f === 'testdata' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const GLUED = /\$?\{[^{}\n]+\}'s\b/g;

it("no surface glues 's onto a name itself", () => {
  const bad = files(APP).filter((f) => !f.endsWith('kit/words.ts')).flatMap((f) => (readFileSync(f, 'utf8').replace(/^\s*\/\/.*$/gm, '').match(GLUED) ?? []).map((m) => `${relative(APP, f)}: ${m}`));
  expect(bad).toEqual([]);
});
it('says a name ending in s with an apostrophe alone', () => {
  expect(possessive('payments')).toBe("payments'");
  expect(possessive('orders-service')).toBe("orders-service's");
  expect(GLUED.test("`${svc}'s page`")).toBe(true);
});
