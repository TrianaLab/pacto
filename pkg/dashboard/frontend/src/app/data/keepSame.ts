// keepSame (R17-11, RC106): a background refresh patches the page in place. The re-read's answer keeps every part of the
// one already drawn that did not change (the same reference), so a value a form, a drawer, a sign-in or a field check
// derives from it does not move, and nothing a person is in re-runs, remounts or re-validates. Only plain objects and arrays
// are walked; anything else (a Map, a Date, a class) is kept only when it is the same reference.
const plain = (x: unknown): x is Record<string, unknown> => !!x && typeof x === 'object' && (Object.getPrototypeOf(x) === Object.prototype || Object.getPrototypeOf(x) === null);

export function keepSame<T>(was: unknown, now: T): T {
  if (Object.is(was, now)) return now;
  if (Array.isArray(was) && Array.isArray(now)) {
    let same = was.length === now.length;
    const out = now.map((x, i) => { const k = keepSame(was[i], x); if (k !== was[i]) same = false; return k; });
    return (same ? was : out) as T;
  }
  if (plain(was) && plain(now)) {
    const wk = Object.keys(was), nk = Object.keys(now);
    let same = wk.length === nk.length;
    const out: Record<string, unknown> = {};
    for (const k of nk) { const v = keepSame(was[k], now[k]); if (!(k in was) || v !== was[k]) same = false; out[k] = v; }
    return (same ? was : out) as T;
  }
  return now;
}

// patchState: the same patch written into a deep $state (target holds was): only the leaves that changed are set, so only
// what reads them re-runs; a part that did not change keeps its signal and its proxy. Returns the merged raw value
// (keepSame(was, now)), the was of the next patch.
export function patchState<T>(target: Record<string, unknown> | unknown[], was: unknown, now: T): T {
  const merged = keepSame(was, now);
  if (merged === was) return merged;
  const t = target as Record<string, unknown>, w = was as Record<string, unknown>, m = merged as Record<string, unknown>;
  for (const k of Object.keys(w)) if (!(k in m)) delete t[k];
  for (const k of Object.keys(m)) {
    if (m[k] === w[k]) continue;
    const deep = (plain(w[k]) && plain(m[k])) || (Array.isArray(w[k]) && Array.isArray(m[k]) && (w[k] as unknown[]).length === (m[k] as unknown[]).length);
    if (deep) patchState(t[k] as Record<string, unknown>, w[k], m[k]); else t[k] = m[k];
  }
  return merged;
}
