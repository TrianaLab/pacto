// The view a page keeps across a reload (#452). The overview's choices live in the address already (group, layer, only,
// focus); the folds a reader opened join them there (?folds=), so a reload, back and a shared link keep them. A drawing's
// camera (zoom and pan) is no choice to share: it lives in sessionStorage, keyed by the page and the drawing, so a reload
// brings it back, Fit forgets it, and another page or entity starts fresh with a key of its own.
import { withQ, pathOf } from './kit.ts';

export type Cam = { k: number; tx: number; ty: number };
const CAM = 'pacto-cam:';
// camKey: the drawing's key on this page (the path names the entity; the drawing's own name tells two drawings apart)
export const camKey = (drawing: string, path = pathOf()) => `${path}|${drawing}`;
// view: what the drawing shows when its camera was kept (the scope, the lens). A camera is restored only into the view it was
// kept in: one kept on an earlier scope or lens is dropped, so a restored camera never frames a group the current scope or
// lens does not show (R16-11: the Security lens's crumb named a group from a camera kept on a team visit)
export const keptCam = (key: string, view = ''): Cam | null => {
  try {
    const c = JSON.parse(sessionStorage.getItem(CAM + key) || 'null');
    if (c && (c.v ?? '') !== view) { sessionStorage.removeItem(CAM + key); return null; }
    return c && [c.k, c.tx, c.ty].every(Number.isFinite) ? { k: c.k, tx: c.tx, ty: c.ty } : null;
  } catch { return null; }
};
// keepCam(key, null) forgets the camera: Fit, or a view that starts fresh
export const keepCam = (key: string, c: Cam | null, view = '') => {
  try { if (c) sessionStorage.setItem(CAM + key, JSON.stringify({ k: c.k, tx: c.tx, ty: c.ty, v: view })); else sessionStorage.removeItem(CAM + key); } catch { /* storage off: the camera lives for this page */ }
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

// R13-13 (RC83), the one dirty-form guard. A form a person typed into holds its input until it is saved or the person
// chooses to discard it: every close path asks this guard first. use:guarded marks a form (every use:form form is guarded
// through kit/validation.ts; a panel's own form, such as a gate's rule, adds it), and a close path calls mayClose: the
// map's Esc and click outside (views/delivery/MetroCore), and every change of address (a link, Back, a drawer or dialog the
// address closes), which the capture listener below holds before any page reads the new address. A reload or closing the
// tab asks the browser's own question. Nothing typed is ever dropped silently (keep.guard.test.ts drives every path).
type Held = { why: () => string; saved?: () => void; node?: HTMLElement };
const held = new Set<Held>();
// unsavedWhy: what the first form holding input would lose, '' when none holds any
export const unsavedWhy = (): string => { for (const h of held) { const w = h.why(); if (w) return w; } return ''; };
// holdInput: a form's hold on the guard while why() names what it would lose; answers its release
export function holdInput(why: () => string, saved?: () => void, node?: HTMLElement): () => void { const h = { why, saved, node }; held.add(h); return () => { held.delete(h); }; }
// mayClose: whether a close may go on: yes with nothing unsaved, else the person's answer; a discard releases every hold
export function mayClose(): boolean {
  const w = unsavedWhy();
  if (!w) return true;
  const ok = typeof window !== 'undefined' && typeof window.confirm === 'function' ? window.confirm(`${w} Discard it?`) : false;
  if (ok) held.clear();
  return ok;
}
const COMMIT = '.btn.primary, button[type=submit], [data-confirm], [data-cf-publish], [data-form-uses]';
// use:guarded={what}: the form holds the guard once the person typed, picked or ticked something in it, until it is
// submitted or it leaves the page (a save that closes it, a Cancel)
export function guarded(node: HTMLElement, what = 'What you typed here') {
  let dirty = false, label = what;
  const saved = () => { dirty = false; };
  const release = holdInput(() => (dirty ? `${label} is not saved.` : ''), saved, node);
  // R15-forms (H5): no attribute opts a form out; a form whose input the one draft store keeps as it is typed (a wizard's
  // draft) is released by the store's save (KEPT, below), so moving between its steps asks nothing
  const typed = (e: Event) => { if ((e.target as Element | null)?.matches?.('input, textarea, select')) dirty = true; };
  // the form's own commit (its primary action: Add to draft, Save, Review and publish, a submit) keeps what it holds: the
  // host around the form holds that action (a gate's rule sits beside its Add to draft), so the click there releases it
  const host = node.parentElement ?? node;
  const committed = (e: Event) => { if ((e.target as Element | null)?.closest?.(COMMIT)) saved(); };
  node.addEventListener('input', typed); node.addEventListener('change', typed); node.addEventListener('submit', saved); host.addEventListener('click', committed, true);
  return {
    update(w: string) { label = w || what; },
    destroy() { release(); node.removeEventListener('input', typed); node.removeEventListener('change', typed); node.removeEventListener('submit', saved); host.removeEventListener('click', committed, true); },
  };
}
// every change of address asks first; a person who stays keeps the address they were on (replaceState fires no
// hashchange) and no page sees the change
if (typeof window !== 'undefined') {
  // the journeys and detectors read what the guard holds (e2e: a typed form reads unsaved before any close)
  (window as { __pactoUnsaved?: () => string }).__pactoUnsaved = unsavedWhy;
  // a write went through the one write path (data/write.ts): what the forms held is saved
  window.addEventListener('pacto:written', () => { for (const h of held) h.saved?.(); });
  // a link that carries every value typed on the page in its address (data-keeps-input: a wizard's Back, Continue and
  // step pills) loses nothing: the step it opens reads them back, so no guard asks whether to discard them
  window.addEventListener('click', (e) => { if ((e.target as Element | null)?.closest?.('[data-keeps-input]')) for (const h of held) h.saved?.(); }, true);
  // the draft store kept what the person is typing (data/draftStore.ts KEPT): the form they type in holds nothing a close
  // drops; any other form keeps its hold
  window.addEventListener('pacto:kept', () => { const at = document.activeElement; for (const h of held) if (at && h.node?.contains(at)) h.saved?.(); });
  // a fragment navigation fires popstate before hashchange, and a page may redraw on it: the guard asks there first, going
  // back to the address it knew (here); the hashchange that follows a declined change finds the old address and stays quiet
  let here = location.href;
  window.addEventListener('popstate', (e) => { if (location.href === here) return; if (mayClose()) { here = location.href; return; } e.stopImmediatePropagation(); history.replaceState(history.state, '', here); }, true);
  window.addEventListener('hashchange', (e) => {
    if (location.href === e.oldURL && e.newURL !== e.oldURL) { e.stopImmediatePropagation(); return; }
    if (mayClose()) { here = location.href; return; }
    e.stopImmediatePropagation(); history.replaceState(history.state, '', e.oldURL); here = e.oldURL;
  }, true);
  window.addEventListener('beforeunload', (e) => { if (unsavedWhy()) e.preventDefault(); });
}
