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
