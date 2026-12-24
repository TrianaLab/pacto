import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Empty from './Empty.svelte';
import { ui } from '../ui.svelte.ts';

// dead-end root cause 4 (path coverage baseline): every empty state carries a way forward
describe('Empty', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; ui.palette = false; });
  it('offers search when it has no action of its own', () => {
    app = mount(Empty, { target: document.body, props: { title: 'No database yet', why: 'This service declares none.', act: null } });
    const b = document.querySelector<HTMLButtonElement>('[data-empty-act]')!;
    expect(b.textContent).toBe('Search Pacto');
    b.click(); flushSync();
    expect(ui.palette).toBe(true);
  });
  it('keeps its own action and draws no second one', () => {
    app = mount(Empty, { target: document.body, props: { title: 'No database yet', why: 'This service declares none.', act: { label: 'Add data', href: '#/build' } } });
    expect([...document.querySelectorAll('[data-empty-act]')].map((x) => x.textContent)).toEqual(['Add data']);
  });
});
// R4-40: the action and a second way out are two words, never "Search for itBack to Home"
it('separates its action from a second way out', () => {
  const app = mount(Empty, { target: document.body, props: { title: 'No service named', name: 'x', why: 'It may have been removed.', act: { label: 'Search for it', href: '#/' }, children: createRawSnippet(() => ({ render: () => '<a href="#/">Back to Home</a>' })) } });
  expect(document.querySelector('.empty')!.textContent).toMatch(/Search for it Back to Home/);
  unmount(app); document.body.innerHTML = '';
});
// R4-21: Search for it on a missing object opens the palette on its name, never an empty search
import NotFound from './NotFound.svelte';
import { palette } from '../ui.svelte.ts';
it('NotFound searches for the name it did not find', () => {
  const app = mount(NotFound, { target: document.body, props: { kind: 'Decision', name: 'D-301', back: ['Delivery', '#/delivery'] } });
  document.querySelector<HTMLButtonElement>('[data-empty-act]')!.click(); flushSync();
  expect([ui.palette, palette.typed]).toEqual([true, 'D-301']);
  unmount(app); document.body.innerHTML = ''; ui.palette = false;
});
// R9-20 (RC15): an address no page answers searches for what it names, never an empty palette
it('NotFound of an address searches for its last part', () => {
  location.hash = '#/nowhere/payments-ledger?x=1';
  const app = mount(NotFound, { target: document.body, props: { kind: 'Page' } });
  document.querySelector<HTMLButtonElement>('[data-empty-act]')!.click(); flushSync();
  expect([ui.palette, palette.typed]).toEqual([true, 'payments-ledger']);
  unmount(app); document.body.innerHTML = ''; ui.palette = false; location.hash = '';
});
