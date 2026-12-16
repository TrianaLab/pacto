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
  it('hands focus back to the item just clicked, not to one an earlier zoom left focused', async () => {
    document.body.innerHTML = '<div id="app"><button data-chz="a">a</button><button data-chz="b">b</button></div>';
    const [a, b] = [...document.querySelectorAll<HTMLElement>('[data-chz]')];
    a.focus(); b.click(); // a slow page: the click lands before the focus moves
    hc('#/audit?view=chain', '#/audit?view=chain&focus=b');
    document.querySelector('#app')!.insertAdjacentHTML('beforeend', '<section class="mt-card"><h2>b</h2></section>');
    await frames();
    document.querySelector('section.mt-card')!.remove();
    hc('#/audit?view=chain&focus=b', '#/audit?view=chain');
    await frames();
    expect(document.activeElement).toBe(b);
  });
  it('hands focus back to a dangling referrer, not to the ghost block drawn for the same digest before it (ChainOne marks a referrer data-chref)', async () => {
    document.body.innerHTML = '<div id="app"><button class="ch-blk ch-ghost" data-chz="d" data-ev="d">ghost</button><button class="ch-ref" data-chref="1" data-chz="d" data-ev="d">ref</button></div>';
    const ref = document.querySelector<HTMLElement>('[data-chref]')!;
    ref.click();
    hc('#/audit?view=chain', '#/audit?view=chain&focus=d');
    document.querySelector('#app')!.insertAdjacentHTML('beforeend', '<section class="mt-card"><h2>d</h2></section>');
    await frames();
    document.querySelector('section.mt-card')!.remove();
    hc('#/audit?view=chain&focus=d', '#/audit?view=chain');
    await frames();
    expect(document.activeElement).toBe(ref);
  });
});
