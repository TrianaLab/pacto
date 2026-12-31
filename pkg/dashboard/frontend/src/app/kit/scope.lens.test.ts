// R6-20 (RC32) property test: every door to every Home lens (Home's lens links, the palette's entries, any page's
// hand-written link through Frame's one door rule) yields the same page state from the same place: the lens on, the
// reader's scope kept (a lens of objects no team owns reads the whole fleet), Home's grouping and filters kept.
import { describe, it, expect, afterEach } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { lensHref, doorHref, LENSES, FLEET_LENSES, scope } from './scope.ts';
import { nav } from '../ui.svelte.ts';
import { PAL_ACTIONS } from '../palette.ts';

const at = (h: string) => { location.hash = h; nav.hash = h; };
const state = (h: string) => { const p = new URLSearchParams(h.split('?')[1] ?? ''); return { path: h.split('?')[0], lens: p.get('lens'), show: p.get('show'), group: p.get('group'), domain: p.get('domain') }; };
afterEach(() => { at(''); scope.mine = []; });

const PLACES = ['#/', '#/?show=orders', '#/?show=all', '#/?group=team&domain=commerce', '#/delivery?show=orders', '#/services/payments'];
describe('every door to a lens lands on one page state (R6-20)', () => {
  for (const place of PLACES) for (const l of Object.keys(LENSES)) {
    it(`${l} from ${place}`, () => {
      scope.mine = [{ label: 'payments', key: 'team:payments' }];
      at(place);
      const button = state(lensHref(l));
      const palette = state(doorHref(`#/?lens=${l}`));
      const handWritten = state(doorHref(`#/?show=all&lens=${l}`));
      expect(palette).toEqual(button);
      expect(handWritten).toEqual(button);
      expect(button.path).toBe('#/');
      expect(button.lens).toBe(l);
      const here = new URLSearchParams(place.split('?')[1] ?? '');
      const onShowPage = /^#\/(delivery)?(\?|$)/.test(place);
      expect(button.show, 'the scope never changes').toBe(FLEET_LENSES.has(l) ? 'all' : onShowPage ? here.get('show') : null);
      if (place.startsWith('#/?')) { expect(button.group).toBe(here.get('group')); expect(button.domain).toBe(here.get('domain')); }
    });
  }
  it('leaving a lens keeps the scope', () => {
    at('#/?show=orders&lens=security');
    expect(state(lensHref(''))).toMatchObject({ lens: null, show: 'orders' });
  });
  it('every palette entry to a Home lens names only the lens (the door rule adds the scope)', () => {
    for (const a of PAL_ACTIONS as { h: string }[]) if (/^#\/\?.*lens=/.test(a.h)) expect(new URLSearchParams(a.h.split('?')[1]).get('show'), a.h).toBe(FLEET_LENSES.has(new URLSearchParams(a.h.split('?')[1]).get('lens')!) ? 'all' : null);
  });
});

// the static half: a shell source never writes a Home lens address by hand; it calls lensHref (other lanes' links go
// through Frame's door rule, which the test above holds to the same state)
describe('no shell file writes a Home lens address by hand (R6-20)', () => {
  const APP = join(__dirname, '..');
  const SHELL = /^(?:[A-Za-z]+\.(?:svelte|ts)|views\/(?:home|entity)\/.*)$/;
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(svelte|ts)$/.test(f) && !f.endsWith('.test.ts') ? [p] : []; });
  const OK = new Set(['palette.ts', 'router.ts', 'views/entity/SecSection.svelte']);
  it('every Home lens link goes through lensHref', () => {
    const bad = files(APP).map((f) => relative(APP, f)).filter((f) => SHELL.test(f) && !OK.has(f))
      .filter((f) => /#\/\?[^'"`]*lens=(security|unowned|problems|inferred|linked)|withQ\([^)]*lens: '(security|unowned|problems|inferred|linked)'/.test(readFileSync(join(APP, f), 'utf8')));
    expect(bad).toEqual([]);
  });
});
it('Frame sends every lens link of every page through the door rule (R6-20)', () => {
  const src = readFileSync(join(__dirname, '../Frame.svelte'), 'utf8');
  expect(src).toMatch(/closest\?\.\('a\[href\^="#\/\?"\]'\)[\s\S]{0,200}doorHref\(h\)/);
  expect(src).toMatch(/addEventListener\('click', door, true\)/);
});
