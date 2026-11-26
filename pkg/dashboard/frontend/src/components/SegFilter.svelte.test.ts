// SegFilter (#600 P11): a segmented filter bound to one URL key.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import SegFilter from './SegFilter.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; history.replaceState(null, '', '#/'); window.dispatchEvent(new Event('hashchange')); });
const OPTIONS = [{ value: 'all', label: 'All' }, { value: 'err', label: 'Errors', count: 1200 }, { value: 'unknown', label: 'Unknown', count: 3 }];
const render = (props: Record<string, unknown>) => {
  app = mount(SegFilter, { target: document.body, props: { key: 'state', options: OPTIONS, label: 'Show', ...props } as never });
  flushSync();
  return document.body.querySelector('[role="group"]') as HTMLElement;
};

describe('SegFilter', () => {
  it('links each segment to the URL key, the default one leaving it out, and marks the current with aria-current only', () => {
    history.replaceState(null, '', '#/fleet/services?state=err&offset=48');
    window.dispatchEvent(new Event('hashchange'));
    const g = render({});
    expect(g.getAttribute('aria-label')).toBe('Show');
    const links = [...g.querySelectorAll('a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['#/fleet/services', '#/fleet/services?state=err', '#/fleet/services?state=unknown']);
    expect(links.map((a) => a.getAttribute('aria-current'))).toEqual([null, 'true', null]);
    expect(links.some((a) => a.hasAttribute('aria-pressed'))).toBe(false);
    expect(links[1].textContent?.replace(/\s+/g, ' ').trim()).toBe('Errors1,200');
  });

  it('as buttons, presses the current one and reports a choice', () => {
    const onchange = vi.fn();
    const g = render({ mode: 'button', value: 'unknown', onchange });
    const btns = [...g.querySelectorAll('button')];
    expect(btns.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'true']);
    btns[1].click();
    expect(onchange).toHaveBeenCalledWith('err');
  });
});
