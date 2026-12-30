// B7 (#706): one version list per service. A service's versions are the served fact service.versionStates, read by one
// selector (data/api/changes.ts versionList and versionFact) and parsed by one row reader it alone imports
// (data/factRows.ts versionOfRow): the Versions list, the compare pickers, the default pair, the builder's run words and
// every approval link read it. No file reads a second list: no fleet revision list per service, no /api/services/{name}/versions
// and no service.versions fact.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' || f === 'testdata' ? [] : walk(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const ONE = 'app/data/api/changes.ts';
// the ways a file could read a service's versions on its own
const READS: [string, RegExp][] = [
  ['the served version list', /['"]service\.versionStates['"](?!\s*:)/],
  ['a fleet revision list per service', /kinds:\s*\[\s*['"]revision['"]\s*\][^)]*\bservice:/],
  ['the legacy versions route', /\/api\/services\/\{name\}\/versions['"]/],
  ['the version row reader', /\bversionOfRow\b/],
];

describe('one version list per service (B7)', () => {
  const files = walk(SRC).map((f) => ({ f: relative(SRC, f), s: readFileSync(f, 'utf8').replace(/\/\/[^\n]*|<!--[\s\S]*?-->/g, '') }));
  for (const [what, re] of READS) it(`no file but ${ONE} reads ${what}`, () => {
    const bad = files.filter(({ f, s }) => f !== ONE && f !== 'app/data/factRows.ts' && re.test(s)).map(({ f }) => f);
    expect(bad).toEqual([]);
  });
  it('the fact service.versions is gone', () => {
    expect(files.filter(({ s }) => /['"]service\.versions['"]/.test(s)).map(({ f }) => f)).toEqual([]);
  });
});
