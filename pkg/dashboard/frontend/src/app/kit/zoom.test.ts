import { describe, expect, it, vi } from 'vitest';
import { installZoom } from './zoom.ts';

const hc = (from: string, to: string) => { history.replaceState(null, '', to); dispatchEvent(new HashChangeEvent('hashchange', { oldURL: 'http://x/' + from, newURL: 'http://x/' + to })); };
const frames = () => new Promise((r) => setTimeout(r, 120));

describe('zoom memory', () => {
  it('a zoom takes focus to its heading and closing it hands focus back to the item that opened it', async () => {
    vi.stubGlobal('scrollTo', vi.fn());
    vi.stubGlobal('scrollBy', vi.fn());
    installZoom();
    document.body.innerHTML = '<div id="app"><a href="#/audit?focus=e1" data-ev="e1">event</a></div>';
    const item = document.querySelector<HTMLElement>('[data-ev]')!;
    item.focus();
    hc('#/audit', '#/audit?focus=e1');
    document.querySelector('#app')!.insertAdjacentHTML('beforeend', '<section class="mt-card"><h2>e1</h2><a data-mup="1" href="#/audit">Back</a></section>');
    await frames();
    expect(document.activeElement?.tagName).toBe('H2');
    document.querySelector('section.mt-card')!.remove();
    hc('#/audit?focus=e1', '#/audit');
    await frames();
    expect(document.activeElement).toBe(item);
    expect(scrollTo).toHaveBeenCalled();
  });
});
