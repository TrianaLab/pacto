// PagedList and Fsegs follow the address: a cached answer hands them the same items, so only the hash moves the page.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import PagedList from './PagedList.svelte';
import Fsegs from '../views/entity/Fsegs.svelte';
import Pager from './Pager.svelte';
import { pageParam } from './kit.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; history.replaceState(null, '', '#/'); });
const hash = (h: string) => { location.hash = h; window.dispatchEvent(new HashChangeEvent('hashchange')); flushSync(); };

describe('PagedList and Fsegs follow the address', () => {
  it('moves the page and the segment when only the hash changes', () => {
    history.replaceState(null, '', '#/x');
    const row = createRawSnippet((n: () => unknown) => ({ render: () => `<li>${String(n())}</li>` }));
    const t = document.createElement('div'); document.body.append(t);
    app = mount(PagedList, { target: t, props: { items: Array.from({ length: 20 }, (_, i) => i), key: 'p', per: 8, row } });
    const f = document.createElement('div'); document.body.append(f);
    const app2 = mount(Fsegs, { target: f, props: { key: 's', opts: [['a', 'A']] } });
    flushSync();
    expect(t.querySelector('.pager')!.textContent).toContain('page 1 of 3');
    hash('#/x?p=2&s=a');
    expect(t.querySelector('.pager')!.textContent).toContain('page 2 of 3');
    expect(f.querySelector('a')!.getAttribute('aria-current')).toBe('true');
    unmount(app2);
  });
});

describe('every pager reads a bad page as the nearest one there is (frontend-05)', () => {
  const row = createRawSnippet((n: () => unknown) => ({ render: () => `<li>${String(n())}</li>` }));
  const list = (key: string, h: string) => {
    history.replaceState(null, '', h);
    const t = document.createElement('div'); document.body.append(t);
    app = mount(PagedList, { target: t, props: { items: Array.from({ length: 20 }, (_, i) => i), key, per: 8, row } });
    flushSync();
    return t;
  };
  it.each([['#/x?envp=abc', 'envp', 'page 1 of 3', '1–8'], ['#/x?wpage=99', 'wpage', 'page 3 of 3', '17–20'], ['#/x?page=0', 'page', 'page 1 of 3', '1–8'], ['#/x?page=2.7', 'page', 'page 2 of 3', '9–16']])('PagedList at %s', (h, key, pg, range) => {
    const t = list(key, h);
    expect(t.querySelector('.pager')!.textContent).toContain(pg);
    expect(t.querySelector('.pager')!.textContent).toContain(range);
    expect(t.querySelector('.pager')!.textContent).not.toContain('NaN');
  });
  it.each([[Number.NaN, 'page 1 of 3'], [99, 'page 3 of 3'], [0, 'page 1 of 3'], [-4, 'page 1 of 3']])('Pager given page %s', (p, pg) => {
    const t = document.createElement('div'); document.body.append(t);
    app = mount(Pager, { target: t, props: { k: 'p', n: 20, per: 8, p, label: 'items' } });
    flushSync();
    expect(t.textContent).toContain(pg);
    expect(t.textContent).not.toContain('NaN');
    expect(t.querySelector<HTMLButtonElement>('[data-step="next"]')!.disabled).toBe(pg === 'page 3 of 3');
  });
  it('pageParam is a whole number in range', () => {
    history.replaceState(null, '', '#/x?a=abc&b=99&c=0&d=3');
    expect([pageParam('a', 5), pageParam('b', 5), pageParam('c', 5), pageParam('d', 5), pageParam('missing', 5), pageParam('b')]).toEqual([1, 5, 1, 3, 1, 99]);
  });
});
