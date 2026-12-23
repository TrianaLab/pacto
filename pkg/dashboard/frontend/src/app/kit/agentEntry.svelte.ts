// One agent entry per screen (maintainer, 2026-12-20: the Audit log showed Ask an agent twice). Every agent affordance
// (AgentPrompt, ApAll) registers its element here; of the ones drawn on one screen (a dialog, else the view of main it
// sits in), the page header's wins, else the first drawn, and every other one draws nothing.
import { untrack } from 'svelte';

const drawn = new Set<HTMLElement>();
const seen = $state({ v: 0 });
// where an AgentPrompt may stand (a header, a dialog, a list header that asks about the whole list): one elsewhere is off
export const AP_SLOT = '.ph, [role=dialog], [data-ask]';
// an entry where a reader can see its place wins over one inside a hidden header (a full-screen map's)
const shown = (x: HTMLElement) => x.parentElement?.checkVisibility?.() ?? true;
const counts = (x: HTMLElement) => (x.classList.contains('ap-text') ? !!x.closest(AP_SLOT) : true);
const screenOf = (x: Element) => x.closest('[role=dialog]') ?? x.closest('main .view') ?? x.closest('main') ?? document.body;

// register(el) in an $effect: its cleanup unregisters
export function register(el: HTMLElement): () => void {
  drawn.add(el); untrack(() => seen.v++);
  return () => { drawn.delete(el); untrack(() => seen.v++); };
}
// wins(el, slot): el is the one entry its screen draws; slot narrows the places an entry may stand ('' for any)
export function wins(el: HTMLElement | undefined, slot = ''): boolean {
  void seen.v;
  if (!el || (slot && !el.closest(slot))) return false;
  const mine = [...drawn].filter((x) => x.isConnected && counts(x) && screenOf(x) === screenOf(el)).sort((a, b) => (a.compareDocumentPosition(b) & 4 ? -1 : 1));
  const pool = mine.some(shown) ? mine.filter(shown) : mine; // a dialog still opening counts as on show
  return (pool.find((x) => x.closest('.ph')) ?? pool[0]) === el;
}
