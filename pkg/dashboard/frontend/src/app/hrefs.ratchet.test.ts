// R8-09 (RC52, the one href builder): every address the app writes is built by its target's parser (router.ts hrefFor, or
// a builder that calls it: kit/doors.ts, data/api/identity.ts teamHref and personHref). A hand-written '#/' string can
// name a key its page ignores (the to-do's #/?rf=gap reloaded Home under an ignored-parameter notice). This counts the
// hand-written addresses of every source file; hrefs.allow.json holds what each file still writes, and it only shrinks:
// a new file or a file that writes one more fails, and a file that writes fewer must lower its count.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { hrefFor, route, PARAMS, areaOf } from './router.ts';
import ALLOW from './hrefs.allow.json';

const APP = __dirname;
const BUILDERS = new Set(['router.ts', 'kit/doors.ts', 'data/api/identity.ts']);
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
// a hand-written address: a string or template literal, or an href attribute, starting with '#/'
export const handHrefs = (s: string): number => (s.replace(/^\s*\/\/.*$/gm, '').match(/(?:['"`]|href=")#\//g) ?? []).length;
const counts = (): Record<string, number> => Object.fromEntries(files(APP).map((f) => [relative(APP, f), handHrefs(readFileSync(f, 'utf8'))] as const).filter(([f, n]) => n > 0 && !BUILDERS.has(f)));

describe('every address the app writes comes from its target route (R8-09, RC52)', () => {
  it('no file writes more hand-written addresses than hrefs.allow.json holds, and no new file writes one', () => {
    const now = counts(), allow = ALLOW as Record<string, number>;
    const grew = Object.entries(now).filter(([f, n]) => n > (allow[f] ?? 0)).map(([f, n]) => `${f}: ${n} (allowed ${allow[f] ?? 0}); build it with hrefFor`);
    expect(grew).toEqual([]);
  });
  it('the allowlist only shrinks: a file that writes fewer lowers its count', () => {
    const now = counts();
    const stale = Object.entries(ALLOW as Record<string, number>).filter(([f, n]) => (now[f] ?? 0) !== n).map(([f, n]) => `${f}: ${now[f] ?? 0}, listed ${n}`);
    expect(stale).toEqual([]);
  });
  it('hrefFor writes only the keys its page parses, and every key it takes lands on that page', () => {
    const paths: `/${string}`[] = ['/', '/services/pay', '/services/pay/changes', '/build/catalog', '/offerings/pg', '/sources/repositories', '/delivery', '/stages/pay/prod', '/teams/payments', '/metrics'];
    for (const p of paths) {
      const area = areaOf(p)!;
      for (const k of PARAMS[area]) {
        const h = hrefFor(p, { [k]: 'x' } as never);
        let r = route(h);
        for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to);
        expect(r.kind, h).not.toBe('missing');
      }
    }
    expect(hrefFor('/sources/repositories', { rf: 'gap', q: '' })).toBe('#/sources/repositories?rf=gap');
    expect(() => hrefFor('/', { rf: 'gap' } as never), 'Home does not read rf').toThrow(/does not read \?rf=/);
  });
  it('counts what a hand-written address looks like', () => {
    expect(handHrefs(`const a = '#/x'; const b = "#/y"; const c = \`#/z\`; <a href="#/w">`)).toBe(4);
    expect(handHrefs(`// a comment naming '#/x'\nconst a = hrefFor('/x');`)).toBe(0);
  });
});
