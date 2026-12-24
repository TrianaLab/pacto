// The view a page keeps across a reload (#452): the camera per page and drawing in the session, the folds a reader opened
// in the address, and a fresh start for Fit and for another page.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { camKey, keptCam, keepCam, keptFold } from './keep.ts';

beforeEach(() => { sessionStorage.clear(); history.replaceState(null, '', '#/services/a'); });

describe('the camera a drawing keeps', () => {
  it('comes back for the same page and drawing, never for another page, and Fit forgets it', () => {
    const k = camKey('iso:a in context');
    expect(k).toBe('/services/a|iso:a in context');
    keepCam(k, { k: 2, tx: 10, ty: -4 });
    expect(keptCam(k)).toEqual({ k: 2, tx: 10, ty: -4 });
    expect(keptCam(camKey('iso:a in context', '/services/b')), 'another entity starts fresh').toBeNull();
    keepCam(k, null);
    expect(keptCam(k)).toBeNull();
    sessionStorage.setItem('pacto-cam:' + k, '{"k":"x"}');
    expect(keptCam(k), 'a kept camera that does not read is none').toBeNull();
  });
});

describe('a fold the reader opens', () => {
  const fold = () => { const d = document.createElement('details'); document.body.append(d); return d; };
  const toggle = (d: HTMLDetailsElement, open: boolean) => { d.open = open; d.dispatchEvent(new Event('toggle')); };
  it('writes itself into the address and opens again from it', () => {
    const d = fold(); const a = keptFold(d, { key: 'ov-ext' });
    toggle(d, true);
    expect(location.hash).toBe('#/services/a?folds=ov-ext');
    const e = fold(); keptFold(e, { key: 'ov-ext' });
    expect(e.open, 'a reload opens it').toBe(true);
    toggle(d, false);
    expect(location.hash).toBe('#/services/a');
    a.destroy();
  });
  it('needs no entry for a fold the page opens anyway, and never closes one the reader opened', () => {
    const d = fold(); const a = keptFold(d, { key: 'more', open: true });
    expect(d.open).toBe(true);
    d.dispatchEvent(new Event('toggle'));
    expect(location.hash).toBe('#/services/a');
    a.update({ key: 'more', open: false });
    expect(d.open).toBe(true);
  });
});

// R11-14 (RC83): a filled form survives a stray click and an Esc: both ask first, Cancel keeps every value; an empty form
// closes at once; an Esc an open popup receives is the popup's
import { keepForm } from './keep.ts';
describe('keepForm (R11-14)', () => {
  const setup = () => {
    document.body.innerHTML = '<div class="metro"><button id="map">station</button><section id="card"><a id="up" data-mup href="#/x">Map</a><input id="name"><input id="combo" aria-expanded="true"></section></div>';
    const card = document.getElementById('card')!; const a = keepForm(card, { within: '.metro', close: '[data-mup]' });
    let reached = 0; document.querySelector('.metro')!.addEventListener('click', () => reached++); window.addEventListener('keydown', () => reached++);
    return { a, reached: () => reached, card };
  };
  it('an empty form lets the click and Esc through', () => {
    const s = setup(); const ask = vi.spyOn(window, 'confirm');
    document.getElementById('map')!.click(); window.document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(ask).not.toHaveBeenCalled(); expect(s.reached()).toBe(2); s.a.destroy(); ask.mockRestore();
  });
  it('a filled form asks first; Cancel keeps it, OK lets it go', () => {
    const s = setup(); const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const n = document.getElementById('name') as HTMLInputElement; n.value = 'dev-2'; n.dispatchEvent(new Event('input', { bubbles: true }));
    document.getElementById('map')!.click();
    document.getElementById('up')!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    n.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(ask).toHaveBeenCalledTimes(3); expect(s.reached()).toBe(0); expect(n.value).toBe('dev-2');
    // an Esc the open suggestion list receives is its own
    document.getElementById('combo')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(ask).toHaveBeenCalledTimes(3);
    ask.mockReturnValue(true); document.getElementById('map')!.click(); expect(s.reached()).toBe(2);
    s.a.destroy(); ask.mockRestore();
  });
});
