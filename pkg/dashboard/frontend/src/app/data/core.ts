// The port's data layer (#600, phase M3): every answer comes from the generated SDK (lib/api.ts) and is cached per fleet
// snapshot. When the poll sees a new snapshot the cache empties and the page re-reads; nothing is seeded or invented.
import { api } from '../../lib/api.ts';

// ponytail: one Map for the whole app, no eviction; it empties on every snapshot change, which bounds it to one snapshot.
const cache = new Map<string, Promise<unknown>>();
let snapshot = '';
// cleared: the stores that hold answers outside the cache (data/fact.svelte.ts), emptied with it
// hard: a test starting over (resetCore) empties them; every other clear only marks them stale (stale-while-revalidate, R12-01)
// moved (R16-12, RC23): a move the host made (a promoter's step, the poll's new snapshot, a follow pass) re-reads only what
// has answered. A read still being answered is kept, never asked again behind itself: the browser demo's engine answers
// one read at a time, and a page whose reads outlast the moves (Metrics at x1000) stacked a copy of every read per move
// until the engine never caught up. Its answer lands, and the next move reads it again.
const cleared: ((hard: boolean, moved: boolean) => void)[] = [];
export const onClear = (f: (hard: boolean, moved: boolean) => void) => { cleared.push(f); };
// asking: the cached reads still being answered. Each one is a read on its way like a fact or a field check, so it holds
// the page's one busy signal (__pactoFactsBusy, as data/checks.ts registers the checks): a control that waits on a read
// (WhoCan's Ask them reading the team) never reads as settled while the read runs, on every page and at every scale
const asking = new Set<Promise<unknown>>();
{ const g = globalThis as { __pactoFactsHooks?: Set<{ busy: () => boolean; answers: () => unknown[]; said: () => unknown[] }>; __pactoFactsBusy?: () => boolean };
  (g.__pactoFactsHooks ??= new Set()).add({ busy: () => asking.size > 0, answers: () => [], said: () => [] });
  g.__pactoFactsBusy ??= () => [...g.__pactoFactsHooks!].some((h) => h.busy()); }
// loading: a module the first load leaves out (kit/post, the attention model; dialogs.lazy.arch.test.ts) holds the same
// busy signal until it lands, so no reader takes the page as settled before its post-processors or its badge have run
export const loading = <T>(p: Promise<T>): Promise<T> => { asking.add(p); const done = () => { asking.delete(p); }; p.then(done, done); return p; };
// stale: the reads a move found on their way. Their answer predates the move, so once the last of them lands it leaves the
// cache and the move is replayed (onRelanded): a host that moves no more after it (a promoter waiting for a person) would
// otherwise leave the page on the older answer while the facts beside it read the newer one (a decision To decide lists
// that no read dresses). A replay marks nothing stale, so it never replays itself.
const stale = new Set<Promise<unknown>>();
let relanded = () => {};
export const onRelanded = (f: () => void) => { relanded = f; };
const clear = (hard = false, moved = false, replay = false) => {
  if (moved) { for (const [k, p] of cache) if (!asking.has(p)) cache.delete(k); else if (!replay) stale.add(p); } else { cache.clear(); stale.clear(); }
  for (const f of cleared) f(hard, moved);
};

// cached answers key from the current snapshot, asking once; a failed ask is forgotten so the next read retries it.
export function cached<T>(key: string, ask: () => Promise<T>): Promise<T> {
  let p = cache.get(key) as Promise<T> | undefined;
  if (!p) {
    const asked = (p = ask());
    cache.set(key, asked);
    asking.add(asked);
    const answered = () => { asking.delete(asked); if (stale.delete(asked)) { if (cache.get(key) === asked) cache.delete(key); if (!stale.size) relanded(); } };
    asked.then(answered, answered);
    asked.catch(() => cache.get(key) === asked && cache.delete(key));
  }
  return p;
}

// soft reads a failed answer as null (unknown). It wraps a cached read from outside, so a failure is asked again on the
// next call and never remembered as unknown.
export const soft = <T>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

// Read completeness (R4-09, RC60): a read that merges several answers says which of them it could not read. settle reads
// one part: its answer, or null with its name added to missing, so the merged read returns {data, complete, missing} and
// every figure built from it is unknown (null) instead of computed from what happened to answer. A figure never falls
// back to another source; the page names what is missing and offers Try again (kit/Missing.svelte).
export type Read<T> = { data: T; complete: boolean; missing: string[] };
export const settle = <T>(what: string, p: Promise<T>, missing: string[]): Promise<T | null> => p.catch(() => { if (!missing.includes(what)) missing.push(what); return null; });
// the words a notice names the missing parts in: 'the decisions waiting for a person and the clusters'
export const missingSaid = (missing: readonly string[]) => (missing.length < 2 ? missing.join('') : `${missing.slice(0, -1).join(', ')} and ${missing[missing.length - 1]}`);

// ask is a cached SDK call keyed by its operation and arguments: every page asking the same question shares one fetch per
// snapshot. It rejects when the call fails; a caller that reads a failure as unknown wraps it in soft.
type Api = typeof api;
type Op = { [K in keyof Api]: Api[K] extends (...a: never[]) => Promise<unknown> ? K : never }[keyof Api];
export function ask<K extends Op>(op: K, ...args: Parameters<Api[K]>): ReturnType<Api[K]> {
  return cached(`ask:${op}:${JSON.stringify(args)}`, () => (api[op] as (...a: unknown[]) => Promise<unknown>)(...args)) as ReturnType<Api[K]>;
}

// setSnapshot records the poll's snapshot id; a different one empties the cache and returns true.
export function setSnapshot(id: string): boolean {
  if (!id || id === snapshot) return false;
  const changed = snapshot !== '';
  snapshot = id;
  if (changed) clear(false, true);
  return changed;
}

// kept is the last whole answer of a read that merges (the catalog): it outlives every snapshot, so a partial answer is
// merged into what was known instead of replacing it (cold test 1 B9). Only resetCore empties it.
export const kept = new Map<string, unknown>();

// forget empties the cache without a new snapshot: the reader asked for fresh data, or a test starts over.
export function forget(): void {
  clear();
}

// forgetMoved empties what has answered after a move the host made (moved above): a read still being answered is kept.
// replay: the move replayed once the reads it found on their way landed (stale above)
export function forgetMoved(replay = false): void {
  clear(false, true, replay);
}

export const resetCore = () => {
  clear(true);
  kept.clear();
  snapshot = '';
};

// the registered fact (factRegistry.ts): every read is loading, partial, empty, failed or ready (kit/resource.svelte.ts)
import type { Fact } from './factRegistry.ts';
export const FACT: Fact = { id: 'read.state', kind: 'read', selector: 'data/core.ts#cached', read: '', surfaces: ['data-load-error', 'data-waiting', 'data-empty'] };
