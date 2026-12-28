// One agent entry per screen (maintainer, 2026-12-20: the Audit log showed Ask an agent twice). Every agent affordance
// (AgentPrompt, ApAll) registers its element here; of the ones drawn on one screen (a dialog, else the view of main it
// sits in), the page header's wins, else the first drawn, and every other one draws nothing.
import { untrack } from 'svelte';

// R9-30 (RC63): the same rule keeps every other repeated control once per screen, by its key (an owner line's ask to
// retire or delete, drawn by the page header and again by the part that owns it): 'agent' is the agent entry's key
const drawn = new Map<HTMLElement, string>();
const seen = $state({ v: 0 });
// where an AgentPrompt may stand (a header, a dialog, a list header that asks about the whole list): one elsewhere is off
export const AP_SLOT = '.ph, [role=dialog], [data-ask]';
// an entry where a reader can see its place wins over one inside a hidden header (a full-screen map's)
const shown = (x: HTMLElement) => x.parentElement?.checkVisibility?.() ?? true;
const counts = (x: HTMLElement) => (x.classList.contains('ap-text') ? !!x.closest(AP_SLOT) : true);
const screenOf = (x: Element) => x.closest('[role=dialog]') ?? x.closest('main .view') ?? x.closest('main') ?? document.body;

// register(el) in an $effect: its cleanup unregisters
export function register(el: HTMLElement, key = 'agent'): () => void {
  drawn.set(el, key); untrack(() => seen.v++);
  return () => { drawn.delete(el); untrack(() => seen.v++); };
}
// wins(el, slot): el is the one entry its screen draws; slot narrows the places an entry may stand ('' for any)
export function wins(el: HTMLElement | undefined, slot = ''): boolean {
  void seen.v;
  if (!el || (slot && !el.closest(slot))) return false;
  const key = drawn.get(el) ?? 'agent';
  const mine = [...drawn].filter(([, k]) => k === key).map(([x]) => x).filter((x) => x.isConnected && counts(x) && screenOf(x) === screenOf(el)).sort((a, b) => (a.compareDocumentPosition(b) & 4 ? -1 : 1));
  const pool = mine.some(shown) ? mine.filter(shown) : mine; // a dialog still opening counts as on show
  return (pool.find((x) => x.closest('.ph')) ?? pool[0]) === el;
}
// drawnWith(prefix): whether any control registered under a key starting with prefix is on the page (an owner line promises
// drafts only while an ask that sends one is drawn: R9-05)
export function drawnWith(prefix: string): boolean {
  void seen.v;
  return [...drawn].some(([x, k]) => k.startsWith(prefix) && x.isConnected);
}
