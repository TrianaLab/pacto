// cold test 11 B1: one palette rule. The query is kept from the moment the palette opens, a result that signs or approves
// is never highlighted by default, and Enter acts only on the settled results of the current query.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Palette from './Palette.svelte';
import { palette, ui, openSearch, closeSearch } from './ui.svelte.ts';

Element.prototype.scrollIntoView ??= () => {};

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; closeSearch(); Object.assign(palette, { pending: false, items: [], typed: '', enter: false }); location.hash = ''; });

const approve = { k: 'Action', t: 'Promote: payments-webhooks 1.8.0 to prod', h: 'act:approve:ns/x', signs: true };
const svc = { k: 'Service', t: 'payments-webhooks', h: '#/services/payments-webhooks' };
const key = (k: string) => document.querySelector('#sq')!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
const type = (q: string) => { const i = document.querySelector<HTMLInputElement>('#sq')!; i.value = q; i.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

it('never highlights a signing result by default, and an Enter while ranking waits for the settled results', () => {
  const run = vi.fn();
  palette.run = run; palette.query = () => { palette.pending = true; }; palette.items = [approve];
  openSearch();
  app = mount(Palette, { target: document.body }); flushSync();
  type('payments-webhooks');
  // only the signing result is listed: nothing is highlighted and Enter waits
  expect(document.querySelector('[aria-selected=true]')).toBeNull();
  key('Enter'); flushSync();
  expect(run).not.toHaveBeenCalled();
  expect(ui.palette).toBe(true);
  // the service arrives and the search settles: the exact name ranks first and the waiting Enter opens it
  palette.items = [approve, svc]; palette.pending = false; flushSync();
  expect(location.hash).toBe('#/services/payments-webhooks');
  expect(run).not.toHaveBeenCalled();
});

it('keeps what was typed before the palette drew and runs an Enter pressed then once it settles', () => {
  let asked = '';
  palette.query = (q) => { asked = q; palette.pending = true; }; palette.items = [approve, svc];
  openSearch();
  // the Frame buffers keys while the palette loads
  palette.typed = 'payments-webhooks'; palette.enter = true;
  app = mount(Palette, { target: document.body }); flushSync();
  expect(document.querySelector<HTMLInputElement>('#sq')!.value).toBe('payments-webhooks');
  expect(asked).toBe('payments-webhooks');
  expect(location.hash).toBe('');
  palette.pending = false; flushSync();
  expect(location.hash).toBe('#/services/payments-webhooks');
});

it('lets a person move onto a signing result on purpose', () => {
  const run = vi.fn();
  palette.run = run; palette.query = () => {}; palette.items = [approve];
  openSearch();
  app = mount(Palette, { target: document.body }); flushSync();
  type('payments');
  key('ArrowDown'); flushSync();
  expect(document.querySelector('[aria-selected=true]')?.getAttribute('data-h')).toBe('act:approve:ns/x');
  key('Enter'); flushSync();
  expect(run).toHaveBeenCalledWith('act:approve:ns/x');
});
