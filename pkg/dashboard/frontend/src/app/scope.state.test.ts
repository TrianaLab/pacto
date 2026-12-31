// R7-01 (RC32): one page state for Home. Every key Home reads belongs to one category of kit/scope.ts HOME_KEYS; every
// door changes it through homeHref, which drops the keys a change of category leaves behind; every lens has one control
// and one exit; every fold the address names exists; and no Home view keeps its own copy of the scope, the lens or its
// labels (the No owner lens banner sat over a drawing and lists that still showed the old view).
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { HOME_KEYS, DROPS, HOME_FOLDS, LENSES, FLEET_LENSES, homeHref, type Cat } from './kit/scope.ts';
import { PARAMS } from './router.ts';
import { SHELL_KEYS } from './data/urlParams.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const homeSrc = [...files(join(APP, 'views/home')), ...files(join(APP, 'map'))].map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const);
const CATS = Object.keys(DROPS) as Cat[];
const sample = (k: string) => (k === 'show' ? 'payments' : k === 'lens' ? 'security' : k === 'group' ? 'team' : k === 'fold' ? 'needs' : '1');

describe('R7-01: one page state for Home', () => {
  it('registers every key Home reads (its area keys and the shell keys it shares)', () => {
    const read = [...PARAMS.home, ...SHELL_KEYS.filter((k) => ['show', 'lens', 'drill', 'dp'].includes(k))];
    expect(read.filter((k) => !['full'].includes(k) && !HOME_KEYS[k])).toEqual([]);
  });
  it('a change of each category drops exactly the keys its category leaves behind, for every key', () => {
    const all = '#/?' + new URLSearchParams(Object.keys(HOME_KEYS).map((k) => [k, sample(k)])).toString();
    for (const changed of Object.keys(HOME_KEYS)) {
      const c = HOME_KEYS[changed], next = new URLSearchParams(homeHref({ [changed]: changed === 'show' ? 'all' : 'x' }, all).split('?')[1]);
      // (widening to the whole fleet keeps the picked team or domain; narrowing drops it, below)
      for (const [k, kc] of Object.entries(HOME_KEYS)) {
        if (k === changed) { expect(next.get(k), k).not.toBeNull(); continue; }
        const picked = (k === 'domain' || k === 'team') && changed === 'group';
        expect(next.has(k), `${changed} (${c}) then ${k} (${kc})`).toBe(!(DROPS[c].includes(kc) || picked));
      }
    }
  });
  it('a scope narrowed to a team drops the picked team or domain, and leaves a fleet lens, whose objects belong to no team', () => {
    expect(new URLSearchParams(homeHref({ show: 'payments' }, '#/?group=team&domain=commerce').split('?')[1]).get('domain')).toBeNull();
    expect(new URLSearchParams(homeHref({ show: 'all' }, '#/?group=team&domain=commerce').split('?')[1]).get('domain')).toBe('commerce');
    for (const l of FLEET_LENSES) expect(new URLSearchParams(homeHref({ show: 'payments' }, `#/?lens=${l}&show=all`).split('?')[1]).get('lens')).toBeNull();
    expect(new URLSearchParams(homeHref({ show: 'payments' }, '#/?lens=security').split('?')[1]).get('lens')).toBe('security');
  });
  it('every lens has one control on the drawing and one exit in the banner', () => {
    const map = readFileSync(join(APP, 'map/FleetMap.svelte'), 'utf8'), banner = readFileSync(join(APP, 'kit/LensBanner.svelte'), 'utf8');
    expect(map).toMatch(/Object\.entries\(LENSES\)[^]*data-lens-pick=\{k\}/);
    expect(banner).toMatch(/data-lens-leave/);
    expect(Object.keys(LENSES).length).toBeGreaterThanOrEqual(5);
    for (const c of CATS) expect(DROPS[c], c).toBeDefined();
  });
  it('every fold the address names is drawn and scrolled to', () => {
    const folds = readFileSync(join(APP, 'views/home/OvFolds.svelte'), 'utf8');
    for (const [k, id] of Object.entries(HOME_FOLDS)) expect(folds, k).toContain(`id="${id}"`);
    expect(folds).toMatch(/HOME_FOLDS\[fo\][^]*scrollIntoView/);
  });
  it('no Home or map view keeps its own copy of the page state or the lens words', () => {
    const bad = homeSrc.flatMap(([f, s]) => [
      ...(/let\s+(lens|scope|show|group|fold|level)\w*\s*=\s*\$state/i.test(s) ? [`${f}: a local ${s.match(/let\s+(\w+)\s*=\s*\$state/)![1]} state`] : []),
      ...(/\{\s*problems:\s*'[^']*',\s*inferred:/.test(s) || /unowned:\s*'services with no owner'/.test(s) ? [`${f}: its own lens words`] : []),
      // a control writing ?show= or ?lens= on Home by hand instead of homeHref or lensHref
      ...(/withQ\('#\/',/.test(s) ? [`${f}: writes Home's address by hand`] : []),
    ]);
    expect(bad).toEqual([]);
  });
});

// R8-17 (RC32) property: every door into a Home lens lands on the page state it names. The palette's lens commands, the
// lens banner's exit, the Showing chip's "back to your team" and a lens chip: each is walked through the one door rule
// (doorHref / lensHref / homeHref) from your team and from Everything, and the state it lands on is the one its words say.
import { doorHref, lensHref, lensScope, LENS_LEVEL, fitLevel, scope as sc } from './kit/scope.ts';
// the fits of a drawing's source whose level argument is not read through fitLevel: levelView's third, firstView's second
const fitsBelowLens = (src: string): string[] => {
  const out: string[] = [];
  for (const [fn, at] of [['levelView(', 2], ['firstView(', 1]] as const) for (let i = src.indexOf(fn); i >= 0; i = src.indexOf(fn, i + 1)) {
    if (/[\w.]/.test(src[i - 1] ?? '') || /import|function/.test(src.slice(Math.max(0, i - 40), i).split('\n').pop() ?? '')) continue;
    const args: string[] = []; let d = 0, cur = '';
    for (let k = i + fn.length; k < src.length; k++) { const c = src[k]; if (c === '(') d++; if (c === ')' && d-- === 0) break; if (c === ',' && d === 0) { args.push(cur.trim()); cur = ''; } else cur += c; }
    args.push(cur.trim());
    if (!args[at]?.startsWith('fitLevel(')) out.push(`${fn}${args.slice(0, at + 1).join(', ')}`);
  }
  return out;
};
import { PAL_ACTIONS } from './palette.ts';
import { nav } from './ui.svelte.ts';
describe('R8-17: every door lands on the state it names', () => {
  const at = (h: string) => { location.hash = h; nav.hash = h; };
  const st = (h: string) => new URLSearchParams(h.split('?')[1] ?? '');
  it('a palette lens command names no scope it does not land on, from any scope', () => {
    sc.mine = [{ label: 'payments', key: 'team:payments' }];
    for (const from of ['#/', '#/?show=payments', '#/?show=all', '#/delivery?show=orders']) {
      at(from);
      for (const a of PAL_ACTIONS.filter((x) => x.h.startsWith('#/?') && st(x.h).has('lens'))) {
        const to = st(doorHref(a.h));
        expect(to.get('lens'), `${a.t} from ${from}`).toBe(st(a.h).get('lens'));
        if (to.get('show') !== 'all') expect(a.t, `${a.t} from ${from} keeps the scope, so it names none`).not.toMatch(/across the fleet|everything|everywhere|whole fleet/i);
        if (FLEET_LENSES.has(st(a.h).get('lens')!)) expect(to.get('show'), `${a.t} from ${from}`).toBe('all');
      }
    }
    sc.mine = [];
  });
  it('the banner says where the lens looks, and the banner exit leaves only the lens', () => {
    sc.mine = [{ label: 'payments', key: 'team:payments' }];
    at('#/?lens=security'); expect(lensScope('security')).toBe('in payments (your team)');
    at('#/?lens=security&show=all'); expect(lensScope('security')).toBe('across everything');
    expect(st(lensHref('', { exc: '' })).get('show')).toBe('all');
    expect(st(lensHref('', { exc: '' })).get('lens')).toBeNull();
    at('#/?lens=unowned&show=all'); expect(lensScope('unowned')).toBe('across everything');
    sc.mine = [];
  });
  it('back to your team keeps a team lens and leaves a fleet lens', () => {
    expect(st(homeHref({ show: '' }, '#/?show=orders&lens=security')).get('lens')).toBe('security');
    for (const l of FLEET_LENSES) expect(st(homeHref({ show: '' }, `#/?show=all&lens=${l}`)).get('lens')).toBeNull();
  });
  it('a lens that marks services opens the drawing at the Services level', () => {
    expect(LENS_LEVEL.security).toBe(1);
    expect(readFileSync(join(APP, 'map/FleetMap.svelte'), 'utf8')).toMatch(/LENS_LEVEL\[l\][^]*ladder\(want\)/);
  });
  // a fit that lands after the lens asked for its level (shell-lens: "back to your team" regrouped mid-glide and landed on
  // Groups) never drops below it: every fit of the drawing reads its level through fitLevel
  it('every fit of the drawing lands at the lens level or deeper (fitLevel)', () => {
    for (const lens of ['', 'security', 'problems', 'unowned']) for (const kept of [null, 0, 1, 2, 3]) {
      const f = LENS_LEVEL[lens] ?? 0, got = fitLevel(kept, lens);
      if (kept == null && !f) expect(got, `${lens} ${kept}`).toBeNull(); else expect(got, `${lens} ${kept}`).toBe(Math.max(kept ?? 0, f));
    }
    expect(fitsBelowLens(readFileSync(join(APP, 'map/FleetMap.svelte'), 'utf8'))).toEqual([]);
  });
  it('integrity: a fit that reads its level without fitLevel is found', () => {
    expect(fitsBelowLens('cam.go(levelView(vp, b, lv, fitk)); cam.set(firstView(kept, keptLevel(), d, a, vp, k));')).toEqual(['levelView(vp, b, lv', 'firstView(kept, keptLevel()']);
    expect(fitsBelowLens('cam.go(levelView(vp, b, fitLevel(lv, l)!, fitk)); cam.set(firstView(kept, fitLevel(keptLevel(), l), d));')).toEqual([]);
  });
});
