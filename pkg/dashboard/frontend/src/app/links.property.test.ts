// H1 (R4-17, RC52): every link the app builds passes its target's parser. The walk reads every source file for the links
// it writes (an address literal '#/<path>?k=v' and a withQ('#/<path>', { k: … }) call), follows the router's redirects to
// the page that answers it and asserts each key is one that page's area declares (PARAMS), the shell's or the host's, so
// the product never opens its own page with an ignored-parameter notice (the Join link's ?how=).
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { route, PARAMS, movedTo } from './router.ts';
import { HOST_KEYS, SHELL_KEYS } from './data/urlParams.ts';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['generated', 'testdata', 'story'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// the view area each AREAS key loads, read from router.ts itself: 'metrics: () => import('./views/ops/area.ts')' is ops
const ROUTER = readFileSync(join(__dirname, 'router.ts'), 'utf8');
const dirOf = (key: string): string | null => {
  const direct = ROUTER.match(new RegExp(`['"]?${key.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&')}['"]?: (?:only\\()?\\(\\) => import\\('\\./views/([^/]+)/`));
  if (direct) return direct[1];
  const listed = [...ROUTER.matchAll(/\[([^\]]+)\]\.map\(\(s\) => \[s, \(\) => import\('\.\/views\/([^/]+)\//g)].find((m) => m[1].includes(`'${key}'`));
  return listed?.[2] ?? null;
};
const landing = (h: string): string | null => { let r = route(h); for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to); if (r.kind !== 'area') return null; const s = r.route.seg; return dirOf(s.length > 2 && dirOf(`${s[0]}/*/${s[2]}`) ? `${s[0]}/*/${s[2]}` : (s[0] ?? '')); };

// the links in a source: literal addresses with a query and withQ calls on a literal address with a literal object
const LIT = /['"`](#\/[a-z0-9/-]*)\?([a-z][a-z0-9-]*=[^'"`$&{]*(?:&[a-z][a-z0-9-]*=[^'"`$&{]*)*)/g;
const WQ = /withQ\(['"`](#\/[a-z0-9/-]*)['"`],\s*\{([^}\n]*)\}/g;
// a key written empty or null clears it, so it names nothing the target reads
const keysOf = (obj: string) => [...obj.matchAll(/(?:^|,)\s*(?:'([a-z][a-z0-9-]*)'|([a-z][a-zA-Z0-9]*))\s*:\s*([^,]*)/g)].filter((m) => !/^(''|""|null)\s*$/.test(m[3].trim())).map((m) => m[1] ?? m[2]);

// the keys the shared modules read (kit, data, map, iso, the shell) on whichever page draws them: q.get('group') in
// data/api/map.ts is Home's grouping; a page key a view reads is its area's PARAMS (urlkeys.test.ts holds that)
const READS = /\.(?:get|has|getAll)\('([a-z][a-zA-Z0-9-]*)'\)|pageParam\('([a-z][a-zA-Z0-9-]*)'/g;
const SHARED = new Set(files(SRC).filter((f) => !relative(SRC, f).startsWith('app/views/')).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(READS)].map((m) => m[1] ?? m[2])));
// a key a view reads through its own pager (PagedList key="ap", Timeline pageKey="cp"): a page of that list
const PAGERS = new Set(files(SRC).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/\b(?:key|pageKey)="([a-z][a-z0-9]*)"|pageParam\('([a-z][a-z0-9]*)'/g)].map((m) => m[1] ?? m[2])));

const badLinks = (): string[] => [...new Set(files(SRC).flatMap((f) => linkIssues(relative(SRC, f), readFileSync(f, 'utf8'))))];
function linkIssues(at: string, s: string): string[] {
  const bad: string[] = [];
  {
    const found: [string, string[]][] = [...[...s.matchAll(LIT)].map((m): [string, string[]] => [m[1], m[2].split('&').map((p) => p.split('=')[0])]), ...[...s.matchAll(WQ)].map((m): [string, string[]] => [m[1], keysOf(m[2])])];
    // a link to the page's own address (withQ(pathOf(), …), wq(pathOf(), …)) in a view names keys of its own area
    const own = at.match(/^app\/views\/([^/]+)\//)?.[1];
    if (own && PARAMS[own]) for (const m of s.matchAll(/(?:withQ|wq)\(pathOf\(\),\s*\{([^}\n]*)\}/g)) for (const k of keysOf(m[1])) if (!PARAMS[own].includes(k) && !SHARED.has(k) && !PAGERS.has(k) && !SHELL_KEYS.includes(k) && !HOST_KEYS.includes(k)) bad.push(`${at}: its own page ?${k}= (area ${own})`);
    for (const [path, keys] of found) {
      // the address the link lands on, with its own query: a redirect may consume a key (#/build?goal=)
      const dir = landing(`${path}?${keys.map((k) => `${k}=x`).join('&')}`);
      if (!dir || !PARAMS[dir]) continue;
      let r = route(`${path}?${keys.map((k) => `${k}=x`).join('&')}`);
      for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to);
      const kept = r.kind === 'area' ? [...r.route.query.keys()] : keys;
      for (const k of kept) if (!PARAMS[dir].includes(k) && !SHARED.has(k) && !PAGERS.has(k) && !SHELL_KEYS.includes(k) && !HOST_KEYS.includes(k)) bad.push(`${at}: ${path} ?${k}= (area ${dir})`);
    }
  }
  return bad;
}

describe('every link the app builds passes its target page parser (H1, RC52)', () => {
  it('names only keys its target page reads', () => {
    expect(badLinks()).toEqual([]);
  });
  it('catches a link that names a key its target does not read (the Join link\'s ?how=)', () => {
    expect(linkIssues('x', "withQ('#/build/path/clusters/add', { how: 'found', cl: name, run: '' })")).toEqual(['x: #/build/path/clusters/add ?how= (area arrives)']);
    expect(linkIssues('x', "'#/services?nokey=any'")).toEqual(['x: #/services ?nokey= (area home)']);
    expect(linkIssues('app/views/ops/X.svelte', "href={wq(pathOf(), { how: 'found', cl: n })}")).toEqual(['app/views/ops/X.svelte: its own page ?how= (area ops)']);
  });
});

// R4-17 (RC52): the product never links to one of its own old addresses, which would open with the old-address notice
const HREF = /(?:href="|['"`])(#\/[a-z0-9/-]*(?:\?[a-z][a-z0-9-]*=[^"'`$&{]*)?)(?=["'`])/g;
it('no link the app writes is an old address the router moves', () => {
  const bad = files(SRC).filter((f) => !/app\/router\.ts$/.test(f)).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(HREF)].filter((m) => !m[1].endsWith('/') && !/startsWith\($/.test(m.input!.slice(Math.max(0, m.index! - 12), m.index! + 1).slice(0, -1)) && movedTo(m[1])).map((m) => `${relative(SRC, f)}: ${m[1]} -> ${movedTo(m[1])}`));
  expect([...new Set(bad)]).toEqual([]);
});

// R12-28 (RC52): the create flow's one href builder never writes an old address, for any goal the product names (Import a
// catalog wrote #/build/new?goal=catalog, which the router moved under the old-address notice)
it('every create goal and every Build door lands where the router keeps it', async () => {
  const { CF_GOALS, cfHref, cfGoalHref } = await import('./data/api/arrives.ts');
  const { BUILD_GOALS } = await import('./kit/vocab.ts');
  const goals = [...new Set([...CF_GOALS.map(([g]) => g), ...Object.keys(BUILD_GOALS)])];
  const moved = goals.flatMap((g) => [cfHref(g, 1), cfHref(g, 2, { edit: 'x' }), cfGoalHref(g), BUILD_GOALS[g]?.[1] ?? ''].filter((h) => h && movedTo(h)).map((h) => `${g}: ${h} -> ${movedTo(h)}`));
  expect(moved).toEqual([]);
});

// R13-25 (RC52) property: every link encodes a value once. For any name (slashes, spaces, colons, unicode), an already
// encoded name and the raw one build the same address, the address never carries %25 for a name with no literal '%', and
// it parses back to the name.
import { seg } from './data/urlParams.ts';
import { hrefFor } from './router.ts';
import { detailHref } from './kit/kit.ts';
describe('links encode a value once (R13-25)', () => {
  const NAMES = ['registry.pacto.demo/payments', 'acme/payments:1.0.0', 'a b', 'café', 'prod/settlement-reports', 'x?y&z=1', 'payments'];
  it.each(NAMES)('%s', (n) => {
    expect(seg(encodeURIComponent(n))).toBe(encodeURIComponent(n));
    expect(seg(n)).toBe(encodeURIComponent(n));
    for (const k of ['svc', 'off', 'ext', 'cl', 'src']) { const h = detailHref(k, encodeURIComponent(n)); expect(h, k).toBe(detailHref(k, n)); expect(h).not.toMatch(/%25/); expect(decodeURIComponent(h.split('/').pop()!)).toBe(n); }
    const q = hrefFor('/audit', { q: encodeURIComponent(n) });
    expect(q).toBe(hrefFor('/audit', { q: n }));
    expect(new URLSearchParams(q.split('?')[1]).get('q')).toBe(n);
  });
});
