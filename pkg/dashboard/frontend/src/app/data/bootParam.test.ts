import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { runInNewContext } from 'node:vm';
import { bootParam } from './bootParam.ts';

// U01: a boot switch after the hash opens the same dashboard as one in the query, in the page and in the demo's boot.js
const BOOT = readFileSync(join(__dirname, '../../../../../../examples/demo/boot.js'), 'utf8');
const bootJs = (loc: { search: string; hash: string }, name: string) => {
  const src = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
  return runInNewContext(`${src}; bootParam(${JSON.stringify(name)})`, { window: { location: loc }, URLSearchParams });
};
const CASES: [{ search: string; hash: string }, string, string | null][] = [
  [{ search: '?scale=1000', hash: '#/' }, 'scale', '1000'],
  [{ search: '', hash: '#/?scale=1000' }, 'scale', '1000'],
  [{ search: '', hash: '#/services/x?tab=a&live=0' }, 'live', '0'],
  [{ search: '?scale=10', hash: '#/?scale=1000' }, 'scale', '10'],
  [{ search: '', hash: '#/' }, 'as', null],
];
describe('bootParam', () => {
  it.each(CASES)('%o %s', (loc, name, want) => {
    expect(bootParam(name, loc)).toBe(want);
    expect(bootJs(loc, name)).toBe(want);
  });
  it('is the one reader of a boot switch: no page reads one from location.search alone', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.test\./.test(f) ? [p] : []; });
    const bad = walk(join(__dirname, '..')).filter((p) => /new URLSearchParams\(location\.search\)/.test(readFileSync(p, 'utf8')));
    expect(bad).toEqual([]);
  }, 30_000);
});

// RC52: ?as= is an identity only when it names a person of the demo; a page's own ?as= (Read as) is never one
describe('boot.js identity', () => {
  const pick = (hash: string) => {
    const fn = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
    const sel = BOOT.match(/ {10}var PEOPLE = \[[\s\S]*?var as = storyMode[^\n]*\n/)![0];
    const window: Record<string, unknown> = { location: { search: '', hash }, localStorage: { getItem: () => null } };
    return runInNewContext(`${fn}; var storyMode = false; ${sel}; [as, window.__pactoAsIgnored || '']`, { window, URLSearchParams });
  };
  it.each([
    ['#/sources/connect?as=static', ['alice', 'static']],
    ['#/?as=pay-agent', ['pay-agent', '']],
    ['#/settings?as=viewer', ['alice', 'viewer']],
  ])('%s', (hash, want) => expect(pick(hash)).toEqual(want));
});
