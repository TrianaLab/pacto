// The overflow menus (details.ovm): they close on an outside click, Escape, choosing an item or opening another
// (menus behave like menus). An open menu floats on its own layer: moved to the end of the page, fixed under its button,
// so it never collides with the map or the card it belongs to; focus moves into it and leaving it closes it (menu button
// pattern). Phones keep it inline. Same handlers
type D = HTMLDetailsElement & { _l?: HTMLElement | null };
type L = HTMLElement & { _d?: D };
export function installOvm() {
  const place = (d: D) => {
    const l = (d._l || d.querySelector<HTMLElement>('.ovm-l')) as L | null; if (!l) return;
    if (!d.open) { if (d._l) { l.removeAttribute('style'); d.querySelector('summary')!.after(l); d._l = null; } return; }
    if (!d._l) { if (getComputedStyle(l).position !== 'absolute') return; d._l = l; l._d = d; document.body.append(l); }
    const r = d.querySelector('summary')!.getBoundingClientRect(); const vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
    // under its button when it fits, else above it, else as low as the viewport lets it: a fixed menu never scrolls, so
    // one that ran past the bottom edge would hide its last items
    const h = l.offsetHeight, top = r.bottom + 4 + h <= vh - 8 ? r.bottom + 4 : r.top - 4 - h >= 8 ? r.top - 4 - h : Math.max(8, vh - 8 - h);
    Object.assign(l.style, { position: 'fixed', insetInlineEnd: 'auto', top: `${top}px`, left: `${Math.max(8, Math.min(r.right - l.offsetWidth, vw - 8 - l.offsetWidth))}px` });
  };
  const shut = (d: D) => { d.removeAttribute('open'); place(d); };
  const closeAll = (except?: D) => { document.querySelectorAll<D>('details.ovm[open]').forEach((d) => { if (d !== except) shut(d); }); document.querySelectorAll<L>('body > .ovm-l').forEach((l) => { if (l._d && l._d !== except) shut(l._d); }); };
  document.addEventListener('click', (e) => {
    const t = e.target as Element; const d = (t.closest?.('details.ovm') as D | null) || (t.closest?.('.ovm-l') as L | null)?._d;
    if (!d) { closeAll(); return; }
    if (t.closest('.ovm-i')) { setTimeout(() => shut(d), 0); return; }
    if (t.closest('summary')) closeAll(d);
  }, true);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { const o = document.querySelector<D>('details.ovm[open]'); if (o) { o.removeAttribute('open'); place(o); o.querySelector<HTMLElement>('summary')?.focus(); } } });
  addEventListener('hashchange', () => closeAll());
  // deferred: moving a node during its own blur throws
  document.addEventListener('focusout', (e) => { const l = (e.target as Element).closest?.('.ovm-l') as L | null; const to = (e as FocusEvent).relatedTarget as Node | null; if (l?._d && !l.contains(to) && !l._d.contains(to)) setTimeout(() => { if (l._d && !l.contains(document.activeElement)) shut(l._d); }); });
  document.addEventListener('toggle', (e) => { const d = e.target as D; if (!d.matches?.('details.ovm')) return; place(d); if (d.open && d._l && d.matches(':focus-within')) d._l.querySelector<HTMLElement>('button, a')?.focus(); }, true);
  document.addEventListener('scroll', () => document.querySelectorAll<D>('details.ovm[open]').forEach(place), true);
}
