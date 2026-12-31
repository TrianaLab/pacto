// The one resource state (flow audit B3): every read a component makes is loading, partial, error, empty or ready, and
// a component states a claim (a negative, an empty list, "no open finding") only when its read is ready or partial.
// latest() is the read; kit/Res.svelte draws the five states the same way on every page.
import { live } from '../../lib/live.svelte.ts';
export type ResState = 'loading' | 'partial' | 'error' | 'empty' | 'ready';
// empty: whether an answer has nothing to show (default: null, an empty array, or an object whose items/events/list is
// empty); partial: whether an answer says some of its sources did not answer (default: completeness 'partial')
export type ResOpts<T> = { empty?: (v: T) => boolean; partial?: (v: T) => boolean };
type Any = Record<string, unknown> | null | undefined;
const arrayIn = (v: Any) => (Array.isArray(v) ? v : (v?.items ?? v?.events ?? v?.list ?? v?.services) as unknown[] | undefined);
export const emptyOf = (v: unknown) => v == null || (Array.isArray(arrayIn(v as Any)) && arrayIn(v as Any)!.length === 0);
export const partialOf = (v: unknown) => { const o = v as Any & { meta?: Any }; return (o?.completeness ?? o?.meta?.completeness) === 'partial'; };

// stateOf is the rule, apart from the read: an error outranks everything, nothing answered yet is loading.
export function stateOf<T>(r: { value: T | undefined; error: unknown }, o: ResOpts<T> = {}): ResState {
  if (r.error !== undefined) return 'error';
  if (r.value === undefined) return 'loading';
  if ((o.empty ?? emptyOf)(r.value)) return 'empty';
  return (o.partial ?? partialOf)(r.value) ? 'partial' : 'ready';
}

// latest is the answer to the newest read (frontend-17): the read re-runs when what it reads changes, and an answer that
// lands after a newer read started is dropped, so a slow old answer never replaces a fresh one. The value is undefined
// while the first read for a key is pending; when key() is unchanged (a live refresh) the last answer stays on screen
// until the new one lands, and a refresh that fails keeps it (R12-01, RC85: a known answer never turns into an error on a
// re-read; only a read that never answered is an error). retry() reads again (Res's Try again). Call it while a component initialises.
// R16-15 (RC99): every landed live tick (a poll pass, an operation's refresh, Refresh) re-runs the read with the page's own
// load, over the cache that tick emptied, so a section (Metrics, Audit) never keeps a figure the page beside it moved past.
export function latest<T>(read: () => Promise<T> | null | undefined, key: () => unknown = () => undefined, o: ResOpts<T> = {}) {
  const s = $state<{ value: T | undefined; error: unknown; loading: boolean; n: number }>({ value: undefined, error: undefined, loading: false, n: 0 });
  let seq = 0;
  let last: unknown = latest;
  $effect(() => {
    void s.n; void live.tick;
    const k = key(), p = read(), my = ++seq;
    if (!Object.is(k, last)) { s.value = undefined; s.error = undefined; }
    last = k;
    if (!p) { s.loading = false; return; }
    s.loading = true;
    p.then((v) => { if (my === seq) { s.value = v; s.error = undefined; s.loading = false; } }, (e) => { if (my === seq) { if (s.value === undefined) s.error = e ?? new Error(''); s.loading = false; } });
  });
  return {
    // loading: no answer on screen yet. A live refresh re-reads behind the answer it keeps drawn, so it is never loading
    // (no-remount-on-live-tick: the problems drill drew Waiting on every unchanged tick and moved under the reader)
    get value() { return s.value; }, get error() { return s.error; }, get loading() { return s.loading && s.value === undefined; },
    get state(): ResState { return stateOf(s, o); },
    retry() { s.error = undefined; s.value = undefined; s.n++; },
  };
}
export type Resource<T> = ReturnType<typeof latest<T>>;
