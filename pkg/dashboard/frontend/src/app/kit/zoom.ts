// The mockup's zoom memory, for every page that zooms through ?focus= (Build, Delivery, Audit log, Data sources, an
// offering's History): a zoom opens on screen with focus on its heading, Escape closes it, and closing it brings back
// the scroll position and the focus of the item that opened it. One place, so no page has to remember it on its own.

// what opened the zoom: where the page was scrolled and the item, by the attributes that name it
type Mem = { y: number; sel: string };
const mem = new Map<string, Mem>();
// the address without its zoom: the page a zoom opens over and closes back to
const split = (h: string) => {
  const [p, q = ''] = h.replace(/^#/, '').split('?');
  const u = new URLSearchParams(q);
  const f = u.get('focus') ?? '';
  u.delete('focus');
  return { key: p + '?' + u.toString(), f };
};
// a selector for the item: its tag and the attributes that name it (an address, a label, its data-* keys)
function sigOf(el: Element | null): string {
  if (!el || el === document.body || !el.closest('#app, .page')) return '';
  const at = [...el.attributes].filter((a) => a.name === 'href' || a.name === 'aria-label' || (a.name.startsWith('data-') && a.name !== 'data-zt'));
  return at.length ? el.tagName.toLowerCase() + at.map((a) => `[${a.name}="${CSS.escape(a.value)}"]`).join('') : '';
}
const card = () => [...document.querySelectorAll<HTMLElement>('section.mt-card')].find((c) => c.checkVisibility?.() ?? true);
const dialogOpen = () => [...document.querySelectorAll<HTMLElement>('dialog[open], [role=dialog], .dlg')].some((x) => x.checkVisibility?.() ?? true);
// run f once the page has drawn what it waits for (a card to appear or go), at most about two seconds
function when(ready: () => boolean, f: () => void, n = 40) {
  if (ready() || n <= 0) f();
  else requestAnimationFrame(() => when(ready, f, n - 1));
}
function topbar() { return document.querySelector('header.topbar')?.getBoundingClientRect().bottom ?? 0; }

export function installZoom() {
  let lastY = 0, lastEl: Element | null = null;
  // the item a click or a key opens the zoom from, read before the page redraws
  addEventListener('click', (e) => { lastY = scrollY; lastEl = (e.target as Element | null)?.closest?.('a[href], button, [tabindex], [data-ev], [data-chz], [data-srcz], [data-mst], [data-mgate]') ?? null; }, true);
  addEventListener('hashchange', (e) => {
    const o = split(new URL(e.oldURL).hash), n = split(new URL(e.newURL).hash);
    if (o.key !== n.key) return;
    if (n.f && !o.f) {
      const a = document.activeElement;
      mem.set(n.key, { y: lastEl ? lastY : scrollY, sel: sigOf(a && a !== document.body ? a : lastEl) });
      when(() => !!card(), () => {
        const c = card();
        if (!c) return;
        const h = c.querySelector<HTMLElement>('#mtc-h, h2, h3') ?? c;
        const r = h.getBoundingClientRect();
        if (r.top < topbar() || r.bottom > innerHeight) scrollBy(0, r.top - topbar() - 8);
        if (!c.contains(document.activeElement)) { if (!h.hasAttribute('tabindex')) h.setAttribute('tabindex', '-1'); h.focus({ preventScroll: true }); }
      });
    } else if (o.f && !n.f) {
      const m = mem.get(n.key);
      if (!m) return;
      mem.delete(n.key);
      // the page may redraw its list once more after the card goes: put the reader back again if that drops them
      const back = () => {
        scrollTo(0, m.y);
        const el = m.sel ? document.querySelector<HTMLElement>(m.sel) : null;
        if (el && !el.contains(document.activeElement)) { if (!el.matches('a[href], button, input, select, textarea, [tabindex]')) el.setAttribute('tabindex', '-1'); el.focus({ preventScroll: true }); }
      };
      when(() => !card(), () => requestAnimationFrame(() => {
        back();
        for (const t of [150, 400]) setTimeout(() => { const a = document.activeElement; if ((!a || a === document.body) && location.hash.replace(/^#/, '').split('?')[0] === n.key.split('?')[0]) back(); }, t);
      }));
    }
  });
  // Escape closes a zoom the page left open (a page that closes its own zoom on Escape has changed the address by then)
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || e.defaultPrevented || dialogOpen() || !card()) return;
    const h0 = location.hash;
    setTimeout(() => {
      if (location.hash !== h0 || !card() || !split(h0).f) return;
      location.hash = '#' + split(h0).key.replace(/\?$/, ''); // the whole zoom closes, however deep it went
    });
  });
}
