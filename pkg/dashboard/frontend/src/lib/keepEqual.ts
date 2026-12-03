/**
 * keepEqual is how a live update patches in place (#600 P36d): it returns `next` with
 * every part that equals the same part of `prev` replaced by `prev`'s own object. An
 * answer that did not change comes back as `prev` itself, so assigning it changes
 * nothing; one that changed keeps the identity of everything else, so a keyed
 * `{#each}` row, a figure or an open panel fed an unchanged part sees the same object
 * and redraws nothing. Plain JSON answers only (objects, arrays, primitives).
 */
export function keepEqual<T>(prev: T, next: T): T {
  if (Object.is(prev, next)) return prev;
  if (Array.isArray(prev) && Array.isArray(next)) {
    const out = next.map((v, i) => keepEqual(prev[i], v));
    return (out.length === prev.length && out.every((v, i) => v === prev[i]) ? prev : out) as T;
  }
  if (!plain(prev) || !plain(next)) return next;
  const p = prev as Record<string, unknown>;
  const n = next as Record<string, unknown>;
  const keys = Object.keys(n);
  let same = keys.length === Object.keys(p).length;
  const out: Record<string, unknown> = {};
  for (const k of keys) {
    out[k] = keepEqual(p[k], n[k]);
    if (out[k] !== p[k] || !(k in p)) same = false;
  }
  return (same ? prev : out) as T;
}

function plain(v: unknown): boolean {
  if (!v || typeof v !== 'object' || Array.isArray(v)) return false;
  const proto = Object.getPrototypeOf(v);
  return proto === Object.prototype || proto === null;
}
