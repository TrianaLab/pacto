// latest is the answer to the newest read (frontend-17): the read re-runs when what it reads changes, and an answer that
// lands after a newer read started is dropped, so a slow old answer never replaces a fresh one. The value is undefined
// while the first read for a key is pending; when key() is unchanged (a live refresh) the last answer stays on screen
// until the new one lands. Call it while a component initialises.
export function latest<T>(read: () => Promise<T> | null | undefined, key: () => unknown = () => undefined) {
  const s = $state<{ value: T | undefined; error: unknown; loading: boolean }>({ value: undefined, error: undefined, loading: false });
  let seq = 0;
  let last: unknown = latest;
  $effect(() => {
    const k = key(), p = read(), my = ++seq;
    if (!Object.is(k, last)) { s.value = undefined; s.error = undefined; }
    last = k;
    if (!p) { s.loading = false; return; }
    s.loading = true;
    p.then((v) => { if (my === seq) { s.value = v; s.error = undefined; s.loading = false; } }, (e) => { if (my === seq) { s.error = e; s.loading = false; } });
  });
  return { get value() { return s.value; }, get error() { return s.error; }, get loading() { return s.loading; } };
}
