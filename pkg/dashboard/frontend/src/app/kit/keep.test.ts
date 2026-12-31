// The view a page keeps across a reload (#452): the camera per page and drawing in the session, the folds a reader opened
// in the address, and a fresh start for Fit and for another page.
import { describe, it, expect, beforeEach } from 'vitest';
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

// R16-11: a camera kept on one scope or lens is never restored into another: the Security lens's crumb named a group a
// camera kept on an earlier team visit framed. A changed view drops the kept camera, so the next read is fresh too.
describe('a kept camera and its view', () => {
  it('restores only into the view it was kept in, and a changed view drops it', () => {
    const key = camKey('map:team', '#/');
    keepCam(key, { k: 2, tx: 10, ty: -5 }, 'team:payments|');
    expect(keptCam(key, 'team:payments|')).toEqual({ k: 2, tx: 10, ty: -5 });
    expect(keptCam(key, 'all:|security'), 'another scope and lens').toBeNull();
    expect(keptCam(key, 'team:payments|'), 'dropped once the view changed').toBeNull();
  });
});
