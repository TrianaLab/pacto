// A list paged by cursor keeps the Pager's hooks (frontend-05): newer goes back to the newest page, older follows the cursor.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import CursorPager from './CursorPager.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });
const show = (props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(CursorPager, { target: d, props: props as never })); flushSync(); return d; };

describe('kit CursorPager', () => {
  it('draws nothing on a single page and the Pager hooks otherwise', () => {
    expect(show({ k: 'hc', text: '3 groups', label: 'groups', newer: false, older: '', go: () => {} }).innerHTML).not.toContain('pager');
    const go = vi.fn();
    const d = show({ k: 'hc', text: '3 groups on this page', label: 'groups', newer: false, older: 'c2', go });
    const [prev, next] = d.querySelectorAll<HTMLButtonElement>('[data-pager="hc"]');
    expect([prev.dataset.step, prev.disabled, next.dataset.step, next.disabled]).toEqual(['prev', true, 'next', false]);
    next.click();
    expect(go).toHaveBeenCalledWith('c2');
  });
});
