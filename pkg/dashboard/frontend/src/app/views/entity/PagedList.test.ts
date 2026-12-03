// PagedList and Fsegs follow the address: a cached answer hands them the same items, so only the hash moves the page.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import PagedList from './PagedList.svelte';
import Fsegs from './Fsegs.svelte';
import OpsPagedList from '../ops/PagedList.svelte';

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
  it('the ops copy (the Audit log Chain view) moves its page when only the hash changes', () => {
    history.replaceState(null, '', '#/x');
    const row = createRawSnippet((n: () => unknown) => ({ render: () => `<li>${String(n())}</li>` }));
    const t = document.createElement('div'); document.body.append(t);
    app = mount(OpsPagedList, { target: t, props: { items: Array.from({ length: 20 }, (_, i) => i), key: 'cp', per: 8, row } });
    flushSync();
    expect(t.querySelector('.pager')!.textContent).toContain('page 1 of 3');
    hash('#/x?cp=2');
    expect(t.querySelector('.pager')!.textContent).toContain('page 2 of 3');
  });
});
