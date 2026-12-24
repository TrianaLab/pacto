// R4-20 (RC32): the one exit back to your own scope clears the Showing and the lens together, and is offered only away
// from your own scope (your own team alone offered "back to your team"; the security lens stayed on after it)
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ShowChip from './ShowChip.svelte';
import { nav } from '../../ui.svelte.ts';
import { scope } from '../../kit/scope.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; nav.hash = ''; scope.teams = []; });
const at = (h: string) => { location.hash = h; nav.hash = h; app = mount(ShowChip, { target: document.body, props: { teams: ['payments', 'orders'] } }); flushSync(); return document.querySelector<HTMLAnchorElement>('[data-scope-exit]'); };

it('changes only the scope: the Security lens stays, so the page state is the one the link names (R8-17)', () => {
  scope.teams = ['payments'];
  const a = at('#/?show=orders&lens=security');
  expect(a?.textContent).toBe('back to your team');
  const q = new URLSearchParams(a!.getAttribute('href')!.split('?')[1] ?? '');
  expect(q.get('show')).toBeNull();
  expect(q.get('lens')).toBe('security');
});
it('is no exit on your own team alone, with or without a lens (the lens banner is the lens\'s one exit, R6-20)', () => {
  scope.teams = ['payments'];
  expect(at('#/?show=payments')).toBeNull();
  unmount(app!); app = null;
  expect(at('#/?lens=security')).toBeNull();
  unmount(app!); app = null;
  // a lens of objects no team owns reads the whole fleet by itself: that is the lens, never a scope to go back from
  expect(at('#/?show=all&lens=inferred')).toBeNull();
});

// R5-18 (RC32): ?show=<your team> reads exactly as the default, and one team is one row under its one name
import { showCur, SCOPE } from '../../kit/scope.ts';
it('reads ?show=<your team> as the default and lists each team once', () => {
  scope.teams = ['payments'];
  location.hash = '#/'; nav.hash = '#/';
  const dflt = [showCur(), SCOPE.get()];
  location.hash = '#/?show=payments'; nav.hash = location.hash;
  expect([showCur(), SCOPE.get()]).toEqual(dflt);
  expect(dflt[0]).toBe('payments (your team)');
  app = mount(ShowChip, { target: document.body, props: { teams: ['payments', 'payments-team', 'checkout', 'checkout-team', 'team/checkout', 'orders'] } }); flushSync();
  const opts = [...document.querySelectorAll('[role=option]:not([data-every]) .lbx-l')].map((o) => o.textContent);
  expect(opts).toEqual(['payments (your team)', 'checkout', 'orders']);
});

it('a page view named lens (Metrics ?lens=cost) on your own team offers no way back (R5-18)', () => {
  scope.teams = ['payments'];
  expect(at('#/metrics?lens=cost')).toBeNull();
});
