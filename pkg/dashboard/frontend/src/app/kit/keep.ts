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
