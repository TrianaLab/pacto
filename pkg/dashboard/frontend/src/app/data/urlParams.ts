// The address parameters a page reads (unified audit round 1, U26, RC24): every read of a query parameter, wherever it
// is made (router, kit q(), a view's own URLSearchParams), is recorded, so a parameter the address carries that nothing
// read is one the page ignored, and the page says so instead of drawing as if it applied (?dep= on a service).
// ponytail: the record is a set of names across the session; a name read on another page counts as known here too
// (fewer reports, never a false one), and a page that reads a name only when a fold opens reports it until then.
const read = new Set<string>();
// the boot switches the host reads before the dashboard starts (bootParam, boot.js)
const BOOT = ['live', 'as', 'theme', 'scale', 'fixture', 'state', 'delay', 'statepath', 'org', 'cluster', 'n', 'story'];
let installed = false;
export function trackParams() {
  if (installed) return;
  installed = true;
  const P = URLSearchParams.prototype;
  for (const m of ['get', 'has', 'getAll'] as const) {
    const f = P[m] as (this: URLSearchParams, k: string, ...a: unknown[]) => unknown;
    (P as unknown as Record<string, unknown>)[m] = function (this: URLSearchParams, k: string, ...a: unknown[]) { read.add(k); return f.call(this, k, ...a); };
  }
}
// unknownParams: the names in the hash's query nothing has read, in the order the address writes them
export function unknownParams(hash: string): string[] {
  const i = hash.indexOf('?');
  if (i < 0) return [];
  const names: string[] = [];
  // the names come from the raw text: a URLSearchParams get here would mark them read
  for (const part of hash.slice(i + 1).split('&')) { const k = decodeURIComponent(part.split('=')[0] ?? ''); if (k && !read.has(k) && !BOOT.includes(k) && !names.includes(k)) names.push(k); }
  return names;
}
// without: the same address with those names left out
export function without(hash: string, names: string[]): string {
  const i = hash.indexOf('?');
  if (i < 0) return hash;
  const rest = hash.slice(i + 1).split('&').filter((p) => !names.includes(decodeURIComponent(p.split('=')[0] ?? '')));
  return hash.slice(0, i) + (rest.length ? '?' + rest.join('&') : '');
}
