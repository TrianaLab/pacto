// modal: the one rule of every aria-modal surface (a dialog, a drawer, the palette, the drill, a summary sheet): while it
// is open everything outside it is inert, so the page behind leaves the tab order and the accessibility tree, as
// aria-modal tells assistive technology it does. The modal opened last is the one in use: one opened over another (a
// dialog over the drill or a drawer) makes the one under it inert in turn, and closing it frees that one again.
// Kept live beside it: its own backdrop (a click there closes it) and the layers that speak over every page (a live
// region, a status, the term tip) and an app of its own over the dashboard ([data-own-app], the guided demo's bar). The dashboard never names the
// story: its bundle carries no story code (story/guard.test.ts).
// modal.arch.test.ts fails any aria-modal element that is not held by this action.
const stack: HTMLElement[] = [];
const mine = new Set<HTMLElement>();
const BACKDROP = '.drawer-bg, .drill-scrim';
const SPEAKS = '[aria-live], [role=status], [role=alert], [role=tooltip]';
// a layer that speaks: a live region itself, or the landmark that only holds one (the Notifications region and its toast)
const speaks = (el: Element) => el.hasAttribute('data-own-app') || el.matches(SPEAKS) || (el.matches('[role=region]') && el.children.length === 1 && el.children[0].matches(SPEAKS));

// a popup a control inside the modal owns (a select's or a field's listbox on its own layer, kit/post.ts, placed outside
// the modal so it is never clipped) is part of the modal: it stays live whenever it was placed
const owned = (top: HTMLElement, el: HTMLElement) => !!el.id && !!top.querySelector(`[aria-controls="${CSS.escape(el.id)}"], [aria-owns~="${CSS.escape(el.id)}"]`);

function apply() {
  for (const el of mine) el.inert = false;
  mine.clear();
  const top = stack.at(-1);
  if (!top?.isConnected) return;
  for (let n: HTMLElement = top; n.parentElement && n !== document.body; n = n.parentElement) {
    for (const s of n.parentElement.children) {
      if (s === n || !(s instanceof HTMLElement) || s.inert || speaks(s) || owned(top, s) || (n === top && s.matches(BACKDROP))) continue;
      s.inert = true; mine.add(s);
    }
  }
}

// use:modal, or use:modal={open} on a surface that is modal only while open (a sheet)
export function modal(node: HTMLElement, open: boolean = true) {
  let on = false;
  const set = (v: boolean) => {
    if (v === on) return;
    on = v;
    if (v) stack.push(node); else stack.splice(stack.indexOf(node), 1);
    apply();
    // a surface moved to the body by its own portal (ChangeFlow's drawer, the drill) is placed once its parent's action ran
    if (v) queueMicrotask(apply);
  };
  set(open !== false);
  return { update: (v: boolean = true) => set(v !== false), destroy: () => set(false) };
}
