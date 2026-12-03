// TableToggle (#600 Decision 15): the table's only home, collapsed until opened.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import TableToggle from './TableToggle.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const table = createRawSnippet(() => ({ render: () => '<table><tbody><tr><td>orders</td></tr></tbody></table>' }));
const render = (props: Record<string, unknown>) => {
  app = mount(TableToggle, { target: document.body, props: { children: table, ...props } as never });
  flushSync();
  return document.body.querySelector('button') as HTMLButtonElement;
};

describe('TableToggle', () => {
  it('starts collapsed, with no table in the page and the row count beside its name', () => {
    const btn = render({ count: 1234 });
    expect(btn.getAttribute('aria-expanded')).toBe('false');
    expect(btn.textContent?.replace(/\s+/g, ' ').trim()).toBe('⌕Search / table view 1,234 rows');
    expect(document.body.querySelector('table')).toBeNull();
    expect((document.getElementById(btn.getAttribute('aria-controls')!) as HTMLElement).hidden).toBe(true);
  });

  it('opens and closes on the reader’s choice, marking itself open for the layout gate', () => {
    const btn = render({ count: 1 });
    expect(btn.textContent).toContain('1 row');
    btn.click(); flushSync();
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(document.body.querySelector('[data-table-toggle]')?.hasAttribute('data-open')).toBe(true);
    expect(document.body.querySelector('table')).not.toBeNull();
    btn.click(); flushSync();
    expect(document.body.querySelector('table')).toBeNull();
  });

  it('opens from the start when asked (a link to the opened table view)', () => {
    const btn = render({ count: 3, open: true });
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(document.body.querySelector('table')).not.toBeNull();
  });
});
