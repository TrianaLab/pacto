// The view a page keeps across a reload (#452). The overview's choices live in the address already (group, layer, only,
// focus); the folds a reader opened join them there (?folds=), so a reload, back and a shared link keep them. A drawing's
// camera (zoom and pan) is no choice to share: it lives in sessionStorage, keyed by the page and the drawing, so a reload
// brings it back, Fit forgets it, and another page or entity starts fresh with a key of its own.
import { withQ, pathOf } from './kit.ts';

export type Cam = { k: number; tx: number; ty: number };
const CAM = 'pacto-cam:';
// camKey: the drawing's key on this page (the path names the entity; the drawing's own name tells two drawings apart)
export const camKey = (drawing: string, path = pathOf()) => `${path}|${drawing}`;
export const keptCam = (key: string): Cam | null => {
  try { const c = JSON.parse(sessionStorage.getItem(CAM + key) || 'null'); return c && [c.k, c.tx, c.ty].every(Number.isFinite) ? { k: c.k, tx: c.tx, ty: c.ty } : null; } catch { return null; }
};
// keepCam(key, null) forgets the camera: Fit, or a view that starts fresh
export const keepCam = (key: string, c: Cam | null) => {
  try { if (c) sessionStorage.setItem(CAM + key, JSON.stringify({ k: c.k, tx: c.tx, ty: c.ty })); else sessionStorage.removeItem(CAM + key); } catch { /* storage off: the camera lives for this page */ }
};

// the folds this page's address names open, by their id or title
const folds = () => new URLSearchParams(location.hash.split('?')[1] ?? '').get('folds')?.split('|').filter(Boolean) ?? [];
const foldKept = (key: string) => folds().includes(key);
// keepFold writes the address in place: replaceState fires no hashchange, so the page does not draw again for it
const keepFold = (key: string, open: boolean) => {
  const f = folds().filter((x) => x !== key).concat(open ? [key] : []);
  history.replaceState(history.state, '', withQ(location.hash, { folds: f.join('|') || null }));
};
// use:keptFold={{ key, open }} on a fold's <details>: open opens it (the page or the address asks for it) and never closes
// it, so a fold the reader opened stays open across a new query; a fold that stands open beyond what the page opens it for
// is kept in the address, so a reload keeps it open
export function keptFold(node: HTMLDetailsElement, o: { key: string; open?: boolean }) {
  let cur = o;
  if (cur.open || foldKept(cur.key)) node.open = true;
  const toggled = () => { const keep = node.open && !cur.open; if (keep !== foldKept(cur.key)) keepFold(cur.key, keep); };
  node.addEventListener('toggle', toggled);
  return { update: (n: { key: string; open?: boolean }) => { cur = n; if (n.open) node.open = true; }, destroy: () => node.removeEventListener('toggle', toggled) };
}

// R11-14 (RC83): a form with input never closes silently. use:keepForm on a panel or card that a click outside it or Esc
// closes: once the person typed or picked anything in it (an input or change event inside), a click that leaves it (a link,
// or anything in the drawing it sits on) and an Esc ask first; Cancel keeps the panel open with every value. An Esc an
// open popup (a listbox, an expanded combobox) receives is the popup's own and is never taken. A move to another address
// (a commit, Back) starts clean. keep.test.ts drives it; views/arrives/keepForm.arch.test.ts fails a panel that closes on
// Esc or an outside click and holds a form without it.
export const DISCARD_ASK = 'Discard what you typed in this form? Cancel keeps it open with your values.';
// within: the drawing the panel sits on (a click anywhere in it leaves the panel); close: the panel's own close controls
export function keepForm(node: HTMLElement, o: { within?: string; close?: string } = {}) {
  let dirty = false;
  const ask = () => { if (!dirty) return true; const ok = window.confirm(DISCARD_ASK); if (ok) dirty = false; return ok; };
  const typed = () => { dirty = true; };
  const clean = () => { dirty = false; };
  const area = () => (o.within ? node.closest(o.within) : null);
  const click = (e: MouseEvent) => {
    const t = e.target as Element | null;
    if (!dirty || !t || (node.contains(t) && !(o.close && t.closest?.(o.close))) || !(t.closest?.('a[href]') || area()?.contains(t))) return;
    if (!ask()) { e.preventDefault(); e.stopPropagation(); }
  };
  const key = (e: KeyboardEvent) => {
    const t = e.target as Element | null;
    if (e.key !== 'Escape' || !dirty || t?.closest?.('[aria-expanded="true"], [role="listbox"], .ovm[open], #dlg-root .dlg')) return;
    if (!ask()) { e.preventDefault(); e.stopPropagation(); }
  };
  node.addEventListener('input', typed); node.addEventListener('change', typed);
  document.addEventListener('click', click, true); document.addEventListener('keydown', key, true);
  window.addEventListener('hashchange', clean);
  return { destroy() { node.removeEventListener('input', typed); node.removeEventListener('change', typed); document.removeEventListener('click', click, true); document.removeEventListener('keydown', key, true); window.removeEventListener('hashchange', clean); } };
}
