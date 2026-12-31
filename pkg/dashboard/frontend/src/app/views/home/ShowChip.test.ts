// R4-20 (RC32): the one exit back to your own scope clears the Showing and the lens together, and is offered only away
// from your own scope (your own team alone offered "back to your team"; the security lens stayed on after it)
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ShowChip from './ShowChip.svelte';
import { nav } from '../../ui.svelte.ts';
import { scope } from '../../kit/scope.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; nav.hash = ''; scope.mine = []; });
const at = (h: string) => { location.hash = h; nav.hash = h; app = mount(ShowChip, { target: document.body, props: { teams: ['payments', 'orders'] } }); flushSync(); return document.querySelector<HTMLAnchorElement>('[data-scope-exit]'); };

it('changes only the scope: the Security lens stays, so the page state is the one the link names (R8-17)', () => {
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
  const a = at('#/?show=orders&lens=security');
  expect(a?.textContent).toBe('back to your team');
  const q = new URLSearchParams(a!.getAttribute('href')!.split('?')[1] ?? '');
  expect(q.get('show')).toBeNull();
  expect(q.get('lens')).toBe('security');
});
it('is no exit on your own team alone, with or without a lens (the lens banner is the lens\'s one exit, R6-20)', () => {
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
  expect(at('#/?show=payments')).toBeNull();
  unmount(app!); app = null;
  expect(at('#/?lens=security')).toBeNull();
  unmount(app!); app = null;
});
// R9-11 (RC32): leaving a scope works under every lens: Showing reads Everything under a fleet lens too, so its exit is
// offered and lands on your team, leaving the fleet lens (whose objects belong to no team); and the link is never
// re-read as a door into the lens it keeps (kit/scope.ts doorHref), which put show=all back and went nowhere
import { LENSES, FLEET_LENSES, doorHref } from '../../kit/scope.ts';
it('offers back to your team under every lens, and the exit changes only the scope and is followed as written', () => {
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
  for (const l of Object.keys(LENSES)) for (const sh of ['all', 'orders']) {
    const a = at(`#/?show=${sh}&lens=${l}`);
    expect(a, `${l} under ${sh}`).not.toBeNull();
    const h = a!.getAttribute('href')!, q = new URLSearchParams(h.split('?')[1] ?? '');
    expect(q.get('show'), `${l} under ${sh}`).toBeNull();
    expect(q.get('lens'), `${l} under ${sh}`).toBe(FLEET_LENSES.has(l) ? null : l);
    // the frame re-reads only a link that names a lens through the door rule (Frame.svelte)
    if (/[?&]lens=/.test(h)) expect(doorHref(h), `${l} under ${sh}: the door rule keeps the exit`).toBe(h);
    expect(h).not.toBe(location.hash);
    unmount(app!); app = null;
  }
});

// R5-18 (RC32): ?show=<your team> reads exactly as the default, and one team is one row under its one name
import { showCur, SCOPE } from '../../kit/scope.ts';
it('reads ?show=<your team> as the default and lists each team once', () => {
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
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
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
  expect(at('#/metrics?lens=cost')).toBeNull();
});
