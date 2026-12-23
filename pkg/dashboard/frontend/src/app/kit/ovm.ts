// The overflow menus (.ovm, kit/MenuButton: a button and its .ovm-l list, open while the wrapper carries the open
// attribute; aria-expanded follows that attribute whoever sets it): they close on an outside click, Escape, choosing an item or opening another
// (menus behave like menus). An open menu floats on its own layer: moved to the end of the page, fixed under its button,
// so it never collides with the map or the card it belongs to; focus moves into it and leaving it closes it (menu button
// pattern). Phones keep it inline. Same handlers
type D = HTMLElement & { _l?: HTMLElement | null };
type L = HTMLElement & { _d?: D };
export function installOvm() {
  const btn = (d: D) => d.querySelector<HTMLElement>(':scope > button')!;
  const place = (d: D) => {
    const l = (d._l || d.querySelector<HTMLElement>('.ovm-l')) as L | null; if (!l) return;
    if (!d.hasAttribute('open')) { if (d._l) { l.removeAttribute('style'); btn(d).after(l); d._l = null; } return; }
    if (!d._l) { if (getComputedStyle(l).position !== 'absolute') return; d._l = l; l._d = d; document.body.append(l); btn(d).scrollIntoView?.({ block: 'nearest' }); } // opened from a button partly off screen: the button comes into view first, so its list does too
    const r = btn(d).getBoundingClientRect(); const vw = document.documentElement.clientWidth;
    // under its button, or above it when the room under it is too short for the list (a button near the window's foot)
    // and a list taller than either room, or opened on a button out of the window, stays inside the window and scrolls
    // the window's room starts under the top bar (the page's scroll-padding-top), which a list never slides under
    const t0 = (parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0) + 8;
    const h = Math.min(l.offsetHeight, innerHeight - 8 - t0), below = r.bottom + 4 + h <= innerHeight - 8 || r.top - 4 - h < t0;
    Object.assign(l.style, { position: 'fixed', insetInlineEnd: 'auto', maxBlockSize: `${innerHeight - 8 - t0}px`, overflowY: 'auto', top: `${Math.max(t0, Math.min(below ? r.bottom + 4 : r.top - 4 - h, innerHeight - 8 - h))}px`, left: `${Math.max(8, Math.min(r.right - l.offsetWidth, vw - 8 - l.offsetWidth))}px` });
  };
  // the menu pattern (unified audit round 1, U46): every action in an open list is a menuitem, and Up and Down move between
  // them; a heading or a line of text in the list keeps its own role
  const items = (l: Element | null | undefined) => [...(l?.querySelectorAll<HTMLElement>('button, a[href]') ?? [])];
  const mark = (d: D) => { for (const x of items(d._l || d.querySelector('.ovm-l'))) if (!x.getAttribute('role')) x.setAttribute('role', 'menuitem'); };
  const shut = (d: D) => { d.removeAttribute('open'); place(d); };
  const closeAll = (except?: D) => { document.querySelectorAll<D>('.ovm[open]').forEach((d) => { if (d !== except) shut(d); }); document.querySelectorAll<L>('body > .ovm-l').forEach((l) => { if (l._d && l._d !== except) shut(l._d); }); };
  document.addEventListener('click', (e) => {
    const t = e.target as Element; const d = (t.closest?.('.ovm') as D | null) || (t.closest?.('.ovm-l') as L | null)?._d;
    if (!d) { closeAll(); return; }
    if (t.closest('.ovm-i')) { setTimeout(() => shut(d), 0); return; }
    if (t.closest('.ovm > button')) { closeAll(d); d.toggleAttribute('open'); }
  }, true);
  document.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { const l = (e.target as Element).closest?.('.ovm-l'); const xs = items(l); const i = xs.indexOf(e.target as HTMLElement); if (l && i >= 0) { e.preventDefault(); xs[(i + (e.key === 'ArrowDown' ? 1 : xs.length - 1)) % xs.length].focus(); } return; }
    if (e.key === 'Escape') { const o = document.querySelector<D>('.ovm[open]'); if (o) { o.removeAttribute('open'); place(o); btn(o).focus(); } } });
  addEventListener('hashchange', () => closeAll());
  // deferred: moving a node during its own blur throws
  document.addEventListener('focusout', (e) => { const l = (e.target as Element).closest?.('.ovm-l') as L | null; const to = (e as FocusEvent).relatedTarget as Node | null; if (l?._d && !l.contains(to) && !l._d.contains(to)) setTimeout(() => { if (l._d && !l.contains(document.activeElement)) shut(l._d); }); });
  // the open attribute is the menu's state (the crawler and tests set it too): what details' toggle event did; one menu
  // opening closes any other, however it opened, so two never stack
  new MutationObserver((ms) => { for (const { target } of ms) { const d = target as D; if (!d.matches('.ovm')) continue; const o = d.hasAttribute('open'); if (o) { closeAll(d); mark(d); } btn(d)?.setAttribute('aria-expanded', String(o)); place(d); if (o && d._l && d.matches(':focus-within')) d._l.querySelector<HTMLElement>('button, a')?.focus(); } }).observe(document.documentElement, { subtree: true, attributes: true, attributeFilter: ['open'] });
  document.addEventListener('scroll', () => document.querySelectorAll<D>('.ovm[open]').forEach(place), true);
}
