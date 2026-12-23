import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Empty from './Empty.svelte';
import { ui } from '../ui.svelte.ts';

// dead-end root cause 4 (path coverage baseline): every empty state carries a way forward
describe('Empty', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; ui.palette = false; });
  it('offers search when it has no action of its own', () => {
    app = mount(Empty, { target: document.body, props: { title: 'No database yet' } });
    const b = document.querySelector<HTMLButtonElement>('[data-empty-act]')!;
    expect(b.textContent).toBe('Search Pacto');
    b.click(); flushSync();
    expect(ui.palette).toBe(true);
  });
  it('keeps its own action and draws no second one', () => {
    app = mount(Empty, { target: document.body, props: { title: 'No database yet', act: { label: 'Add data', href: '#/build' } } });
    expect([...document.querySelectorAll('[data-empty-act]')].map((x) => x.textContent)).toEqual(['Add data']);
  });
});
