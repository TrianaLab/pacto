// Flow audit round 1, lane L2 on Home: See what Pacto found opens the inferred services (B8), and the platform blocks'
// poll stops once the view is gone, so no timer outlives it.
import { describe, it, expect, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import * as home from '../../data/api/home.ts';
import RenderOvLead from './RenderOvLead.svelte';

describe('flow audit L2: Home lead', () => {
  it('B8: See what Pacto found opens the inferred services, and the poll stops with the view', async () => {
    vi.useFakeTimers();
    const read = vi.spyOn(home, 'readBlocks').mockResolvedValue([]);
    const app = document.createElement('div'); app.id = 'app'; app.setAttribute('aria-busy', 'true'); document.body.append(app);
    const t = document.createElement('div'); document.body.append(t);
    const c = mount(RenderOvLead, { target: t }); flushSync();
    const found = new URLSearchParams(t.querySelector('[data-found-link]')?.getAttribute('href')?.split('?')[1]);
    expect([found.get('show'), found.get('lens')]).toEqual(['all', 'inferred']);
    unmount(c);
    app.removeAttribute('aria-busy');
    await vi.advanceTimersByTimeAsync(500);
    expect(read).not.toHaveBeenCalled();
    vi.useRealTimers(); document.body.innerHTML = '';
  });
});
