/**
 * linkedHover (#600 D3): hovering or focusing any mark that carries `data-ent="<kind>:<key>"`
 * lights every mark of the same entity, and of the entities it names in `data-rel`
 * (space separated), in every figure on the page. Shift-click pins the light, so the
 * reader can move away and compare; Escape clears it. A primary click is left alone:
 * it opens the entity's page. The light is the attribute `data-lit` (figure.css draws it).
 */
export function linkedHover(root: HTMLElement): { destroy(): void } {
  let pinned: Set<string> | null = null;

  const markOf = (t: EventTarget | null) => (t instanceof Element ? t.closest<HTMLElement>('[data-ent]') : null);
  const keysOf = (m: HTMLElement) => new Set([m.dataset.ent!, ...(m.dataset.rel ?? '').split(/\s+/).filter(Boolean)]);

  function light(keys: Set<string> | null) {
    for (const el of root.querySelectorAll<HTMLElement>('[data-ent]')) {
      if (keys?.has(el.dataset.ent!)) el.dataset.lit = '';
      else delete el.dataset.lit;
    }
  }
  const over = (e: Event) => { const m = markOf(e.target); if (m) light(keysOf(m)); };
  const out = (e: Event) => { if (markOf(e.target)) light(pinned); };
  function click(e: MouseEvent) {
    const m = markOf(e.target);
    if (!m || !e.shiftKey) return;
    e.preventDefault();
    pinned = keysOf(m);
    light(pinned);
  }
  function key(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !pinned) return;
    pinned = null;
    light(null);
  }

  root.addEventListener('pointerover', over);
  root.addEventListener('focusin', over);
  root.addEventListener('pointerout', out);
  root.addEventListener('focusout', out);
  root.addEventListener('click', click);
  window.addEventListener('keydown', key);
  return {
    destroy() {
      root.removeEventListener('pointerover', over);
      root.removeEventListener('focusin', over);
      root.removeEventListener('pointerout', out);
      root.removeEventListener('focusout', out);
      root.removeEventListener('click', click);
      window.removeEventListener('keydown', key);
    },
  };
}
