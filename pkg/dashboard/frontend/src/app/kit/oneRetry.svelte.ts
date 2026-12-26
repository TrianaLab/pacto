// R14-13 (RC60): one retry per page. Every failed, slow or stuck state on the page (kit/State, kit/Waiting past its bound)
// registers its retry here; only the first one drawn carries the Try again button, and that one button retries every
// registered read, so slow and failed notices never stack each with a Try again of its own.
// ponytail: a page-wide list in mount order; per-region grouping if two independent panes ever need their own buttons
const live = $state<{ ids: number[] }>({ ids: [] });
const fns = new Map<number, () => void>();
let seq = 0;
export function registerRetry(fn: () => void): { id: number; drop: () => void } {
  const id = ++seq;
  fns.set(id, fn);
  live.ids.push(id);
  return { id, drop: () => { fns.delete(id); const i = live.ids.indexOf(id); if (i >= 0) live.ids.splice(i, 1); } };
}
// carries: whether this state draws the page's one Try again (the first registered still on the page)
export const carries = (id: number): boolean => live.ids[0] === id;
// retryAll: the one button's action: every registered read once, in order (a slow state that reloads reloads once)
export function retryAll(): void { for (const id of [...live.ids]) fns.get(id)?.(); }
export const retryCount = (): number => live.ids.length;
