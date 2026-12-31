// R8-09 (RC52, the one href builder): every address the app writes is built by its target's parser (router.ts hrefFor, or
// a builder that calls it: kit/doors.ts, data/api/identity.ts teamHref and personHref), or, when written by hand, is held
// to that same parser here. A hand-written '#/' string can name a key its page ignores (the to-do's #/?rf=gap reloaded
// Home under an ignored-parameter notice). (convergence round 4, item 18) There is no count file: every hand-written
// address of every source file is read whole (an interpolation stands for one segment value), and it must land on a page
// (route() never answers missing) and carry only keys that page parses (router.ts PARAMS, or a shell key), exactly what
// hrefFor checks when it builds one.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { hrefFor, route, PARAMS, areaOf } from './router.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
const SHELL = ['drill', 'dp', 'show', 'lens', 'glossary', 'from', 'back'];
// handHrefs: each hand-written address (a string or template literal, or an href attribute, starting with '#/'). An
// interpolation (${..} or {..}) is read as one value 'x', except in the first segment, where it names the page: there it is
// read as each string literal it can answer (`#/${ext ? 'externals' : 'services'}/..`), and one that answers no literal
// page is returned as '#/?' + its source: no test can check it, so it is built with hrefFor, which checks it when it runs.
export function handHrefs(s: string): string[] {
  const c = s.replace(/^\s*\/\/.*$/gm, ''), out: string[] = [];
  for (const m of c.matchAll(/(['"`])#\//g)) {
    const q = m[1];
    let i = m.index + 3, h = '#/', page: string[] | null = null;
    while (i < c.length && c[i] !== q && c[i] !== '\n') {
      if ((q === '`' && c[i] === '$' && c[i + 1] === '{') || (q === '"' && c[i] === '{')) {
        const at = i;
        for (let d = 0; i < c.length; i++) { if (c[i] === '{') d++; else if (c[i] === '}' && !--d) break; }
        if (h === '#/') page = [...c.slice(at, i).matchAll(/'([a-z][a-z-]*)'/g)].map((x) => x[1]).filter((x) => areaOf(`/${x}`));
        h += 'x'; i++; continue;
      }
      h += c[i++];
    }
    if (!page) out.push(h);
    else if (!page.length) out.push(`#/?computed:${h}`);
    else for (const p of page) out.push(h.replace(/^#\/x/, `#/${p}`));
  }
  return out;
}
// wrong: what is wrong with one address, or '' when its page parses all of it. A redirect is followed with the address's
// keys (a key the router reads there is read); the keys still on the page it lands on must be keys that page parses.
// redirects: the address is the source of a redirect (REDIRECTS or a query move), so the page it names is elsewhere
export const redirects = (h: string) => route(h.replace(/^(#\/[^#?]*)#[^?]*/, '$1')).kind === 'redirect';
export function wrong(h: string): string {
  if (h.startsWith('#/?computed:')) return 'its page is computed: build it with hrefFor';
  // an in-page anchor (#/settings#breakglass) opens a part of its page; the page is the path before it
  if (h.split('?')[0] !== '#/' && !areaOf(h.replace(/^(#\/[^#?]*)#[^?]*/, '$1'))) return 'no page reads this path';
  let at = h, r = route(at);
  for (let i = 0; i < 6 && r.kind === 'redirect'; i++) { at = r.to; r = route(at); }
  if (r.kind === 'missing') return 'no page answers this path';
  const area = areaOf(at) ?? 'home';
  const bad = [...(at.split('?')[1] ?? '').matchAll(/(?:^|&)([A-Za-z][\w-]*)=/g)].map((m) => m[1]).filter((k) => !PARAMS[area].includes(k) && !SHELL.includes(k));
  return bad.length ? `its page does not read ?${bad.join('=, ?')}=` : '';
}

describe('every address the app writes comes from its target route (R8-09, RC52)', () => {
  it('every hand-written address lands on a page and carries only keys that page parses', () => {
    const bad = files(APP).flatMap((f) => handHrefs(readFileSync(f, 'utf8')).flatMap((h) => { const w = wrong(h); return w ? [`${relative(APP, f)}: ${h}: ${w}`] : []; }));
    expect(bad).toEqual([]);
  });
  it('reads a hand-written address whole, and finds what is wrong with one (seeded)', () => {
    expect(handHrefs(`const a = '#/x'; const b = "#/y"; const c = \`#/z/\${n}?tab=\${t}\`; <a href="#/w/{n}">`)).toEqual(['#/x', '#/y', '#/z/x?tab=x', '#/w/x']);
    expect(handHrefs("const h = `#/${ext ? 'externals' : 'services'}/${n}`;"), 'a computed page names each literal').toEqual(['#/externals/x', '#/services/x']);
    expect(handHrefs('const h = `#/${kind}s/${n}`;').map(wrong), 'a page no literal names').toEqual(['its page is computed: build it with hrefFor']);
    expect(handHrefs(`// a comment naming '#/x'\nconst a = hrefFor('/x');`)).toEqual([]);
    expect(wrong('#/services/x?tab=x')).toBe('');
    expect(wrong('#/?rf=gap'), 'Home does not read rf').toMatch(/does not read \?rf=/);
    expect(wrong('#/nowhere/x'), 'an unknown page').not.toBe('');
  });
  it('hrefFor writes only the keys its page parses, and every key it takes lands on that page', () => {
    const paths: `/${string}`[] = ['/', '/services/pay', '/services/pay/changes', '/build/catalog', '/offerings/pg', '/build/path/sources/repositories', '/delivery', '/stages/pay/prod', '/teams/payments', '/metrics'];
    for (const p of paths) {
      const area = areaOf(p)!;
      for (const k of PARAMS[area]) {
        const h = hrefFor(p, { [k]: 'x' } as never);
        let r = route(h);
        for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to);
        expect(r.kind, h).not.toBe('missing');
      }
    }
    expect(hrefFor('/build/path/sources/repositories', { rf: 'gap', q: '' })).toBe('#/build/path/sources/repositories?rf=gap');
    expect(() => hrefFor('/', { rf: 'gap' } as never), 'Home does not read rf').toThrow(/does not read \?rf=/);
  });
  // W5 P2 (#706 D13): no link depends on a redirect. Every address the app writes by hand is its final address, never the
  // source of a REDIRECTS row or a query move: a moved place's home is written once, where it lives, and the redirect only
  // serves old bookmarks. route() decides it, so a redirect added later is held too. A literal ending in / or ? is the head of
  // an address the code completes ('#/services/' + name), not an address.
  it('no hand-written address is a redirect source', () => {
    const bad = files(APP).flatMap((f) => handHrefs(readFileSync(f, 'utf8')).filter((h) => !h.startsWith('#/?computed:') && !/[/?]$/.test(h) && redirects(h)).map((h) => `${relative(APP, f)}: ${h}`));
    expect(bad).toEqual([]);
  });
  it('finds an address that only redirects (seeded)', () => {
    expect(redirects('#/sources/clusters')).toBe(true);
    expect(redirects('#/services?ctx=src:x')).toBe(true);
    expect(redirects('#/build/path/clusters')).toBe(false);
    expect(redirects('#/services/x')).toBe(false);
  });

});
