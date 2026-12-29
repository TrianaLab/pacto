// The checks and reads on their way: a form's field check (kit/fieldCheck.svelte.ts), a change's plan as it is typed
// (data/blockFlow.svelte.ts preview, previewSoon), from the keystroke's debounce to the answer
// (data/core.ts registers its cached reads on the same signal). A check is a read like a
// fact, so the page's one busy signal (__pactoFactsBusy, data/fact.svelte.ts) holds while one runs: every walker and
// detector settles on it, so a validator's answer lands before what a fill or a click did is read, for every field.
const inFlight = new Set<object>();
export const checksBusy = () => inFlight.size > 0;
// holdCheck: one check started; the function it returns ends it (once is enough, twice is harmless)
export const holdCheck = () => { const t = {}; inFlight.add(t); return () => void inFlight.delete(t); };
{ const g = globalThis as { __pactoFactsHooks?: Set<{ busy: () => boolean; answers: () => unknown[]; said: () => unknown[] }>; __pactoFactsBusy?: () => boolean };
  (g.__pactoFactsHooks ??= new Set()).add({ busy: checksBusy, answers: () => [], said: () => [] });
  g.__pactoFactsBusy ??= () => [...g.__pactoFactsHooks!].some((h) => h.busy()); }
