// The address parameters a page reads (unified audit round 1, U26, RC24): every read of a query parameter, wherever it
// is made (router, kit q(), a view's own URLSearchParams), is recorded, so a parameter the address carries that nothing
// read is one the page ignored, and the page says so instead of drawing as if it applied (?dep= on a service).
// The record is per page (RC52): RenderView starts a new one when a new page reads, so a name another page reads (?dep=
// on a service) is reported here. The shell's own keys, read by the frame on every page, are never reported.
// ponytail: a page that reads a name only when a fold opens reports it until then.
const read = new Set<string>();
// The address keys are namespaced (W05, RC52): the host's global keys, read before the dashboard starts (bootParam,
// boot.js), pick who the tab acts as (as), the scale, the theme and the demo's switches; no page reads or writes one, so a
// page's own field ('Read as' on Connect) can never change who I am. withQ drops a page's write of one, and
// urlkeys.test.ts fails a view that reads or writes one. Every key boot.js reads is one: data/fixture.boot.test.ts runs
// boot.js and fails a key it reads that is not here (RC23: a page that wrote ?names= moved the fleet and rebuilt the engine).
export const HOST_KEYS: readonly string[] = ['live', 'as', 'theme', 'scale', 'fixture', 'state', 'demo', 'empty', 'fail', 'names', 'long', 'delay', 'statepath', 'org', 'cluster', 'n', 'story', 'frame', 'reset'];
const BOOT = HOST_KEYS;
// the shell's keys, one meaning on every page (Root's drill, the scope's show and lens, the glossary dialog, the
// drill-down way back): a page may read them, never give them a meaning of its own
export const SHELL_KEYS: readonly string[] = ['drill', 'dp', 'show', 'lens', 'glossary', 'from', 'back'];
const SHELL = SHELL_KEYS;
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
// newRead: every read of a page re-reads its values (refused ones are judged again); a new page also starts its own record.
// The refusals belong to the address the read was for: a read of another address of the same page (a link from
// focus=env:nosuch to focus=env:prod, a soft return to a seed) tells the notice they are gone (onRefused) as it starts,
// so the notice never names another address's refusal; a re-read of the same address (a live tick) keeps them drawn
// until it judges them again
let readAt: string | null = null;
export function newRead(page: boolean) {
  refused.clear(); if (page) read.clear();
  const h = globalThis.location?.hash ?? ''; if (h !== readAt) { readAt = h; for (const f of onRefusal) f(); }
}
// refuseParam: a page read a parameter whose value it cannot use (?metric=bogus, ?focus=env:nope) and says so through the
// one notice (RenderView) instead of falling back silently; why names what it did instead
const refused = new Map<string, string>();
// a refusal is the page's own decision, said as soon as the page takes it (RenderView listens), never after a delay that a
// reader or a crawler either waits out or does not
const onRefusal = new Set<() => void>();
export const onRefused = (f: () => void) => { onRefusal.add(f); return () => { onRefusal.delete(f); }; };
export function refuseParam(name: string, why: string) { if (refused.get(name) === why) return; refused.set(name, why); for (const f of onRefusal) f(); }
// what the notice says is what the address asks: a value refused on an address the person has since left (its "Open the page
// without it" link drops the key, and the page keeps its read) is never said again with an empty value (R4-17)
export const refusedParams = (hash = location.hash): [string, string][] => { const q = new URLSearchParams(hash.split('?')[1] ?? ''); return [...refused].filter(([k]) => q.has(k)); };
// unknownParams: the names in the hash's query nothing has read, in the order the address writes them
// (a ?as= the host refused as an identity is reported like any page key: boot.js sets __pactoAsIgnored)
export function unknownParams(hash: string, asIgnored = !!(globalThis as { __pactoAsIgnored?: string }).__pactoAsIgnored): string[] {
  const i = hash.indexOf('?');
  if (i < 0) return [];
  const names: string[] = [];
  // the names come from the raw text: a URLSearchParams get here would mark them read
  for (const part of hash.slice(i + 1).split('&')) { const k = decodeURIComponent(part.split('=')[0] ?? ''); if (k && !read.has(k) && !SHELL.includes(k) && (!BOOT.includes(k) || (k === 'as' && asIgnored)) && !names.includes(k)) names.push(k); }
  return names;
}
// without: the same address with those names left out
export function without(hash: string, names: string[]): string {
  const i = hash.indexOf('?');
  if (i < 0) return hash;
  const rest = hash.slice(i + 1).split('&').filter((p) => !names.includes(decodeURIComponent(p.split('=')[0] ?? '')));
  return hash.slice(0, i) + (rest.length ? '?' + rest.join('&') : '');
}
// consumeParam: a one-shot key (?declared=<intent>, the way back from a sign-in) leaves the address once it is read, so a
// reload or a shared link never replays it or notices it (R4-17, RC52); replaceState adds no history entry
export function consumeParam(name: string) {
  const h = without(location.hash, [name]);
  if (h !== location.hash) history.replaceState(history.state, '', location.pathname + location.search + h);
}

// R6-09 (RC52): the objects an address names, declared per route, each checked before its page reads or draws: a name the
// fleet does not hold is the one NotFound (kit/NotFound.svelte through RenderView), never a default record drawn for it
// (#/offerings/requests/nope.postgresql drew "postgresql for nope" at Requested). A route not listed here names its object
// through its page's own check (Page.missing); notfound.test.ts walks both.
// shown: what the not-found page names when it is not the name checked (a request id keeps its dots: R12-28, 'nope.nothing'
// was cut at the dot)
export type Named = { kind: 'service' | 'golden-path'; name: string; noun: string; back: [string, string]; shown?: string };
export const NAMED: [RegExp, (m: RegExpMatchArray, q: URLSearchParams) => Named | null][] = [
  // a request's result: <service>.<offering>, the service before the last dot
  // R7-10 (RC52): Build a service started from a golden path (gp=, the old /golden-paths/<name>/create lands here) names it:
  // a golden path is a service whose contract declares a template, so one the fleet does not hold is the one NotFound,
  // never "Start from nope"
  [/^\/build\/service\/?$/, (_m, q) => { const gp = q.get('gp'); return gp ? { kind: 'golden-path', name: gp, noun: 'Golden path', back: ['Start a new service', '#/offerings?tab=start'] } : null; }],
  [/^\/offerings\/requests\/([^/]+)\/?$/, (m) => { const id = decodeURIComponent(m[1]), i = id.lastIndexOf('.'); return i > 0 ? { kind: 'service', name: id.slice(0, i), noun: 'Request', back: ['Your requests', '#/offerings/requests'], shown: id } : null; }],
  // R12-12 (RC60): a service any page is scoped to (?svc=) that the fleet does not hold is the one not-found, never the
  // page drawn for it ("#/metrics?svc=does-not-exist" read "no promotion in the last 90 days")
  [/^\/([a-z-]+)/, (m, q) => { const s = q.get('svc'); return s && !s.includes(',') ? { kind: 'service', name: s, noun: 'Service', back: [m[1][0].toUpperCase() + m[1].slice(1).replace(/-/g, ' '), hrefFor(`/${m[1]}`)] } : null; }],
];
// R10-13 (RC52): the sub-routes an area declares (its second segment). Any other one is the typed not-found of that area's
// kind of page, never the area's home drawn silently (#/build/nonexistent drew Build). An area not listed takes an object's
// name there, which its own NAMED entry or Page.missing checks.
import { hrefFor } from '../router.ts';
export const SUBROUTES: Record<string, { noun: string; back: [string, `/${string}`]; subs: readonly string[] }> = {
  build: { noun: 'Build page', back: ['Build', '/build'], subs: ['new', 'registry', 'service', 'path', 'offer', 'golden-paths', 'catalog', 'advanced'] },
  delivery: { noun: 'Delivery page', back: ['Delivery', '/delivery'], subs: ['decisions', 'history', 'published'] },
};
export function unknownSub(path: string): { kind: string; name: string; back: [string, string] } | null {
  const [a, s] = path.split('/').filter(Boolean).map((x) => { try { return decodeURIComponent(x); } catch { return x; } });
  const d = a ? SUBROUTES[a] : undefined;
  // the way back is built when asked (router.ts imports this module, so nothing of it runs at load)
  return d && s && !d.subs.includes(s) ? { kind: d.noun, name: s, back: [d.back[0], hrefFor(d.back[1])] } : null;
}
// q: the address's query. A request result the builder opened right after its write (ref= the reference it wrote, draft=
// it waits as a draft) names a service the fleet may not index yet, so its own read answers, never the name index
export const namedBy = (path: string, q = new URLSearchParams()): Named | null => { if (q.get('ref') || q.get('draft')) return null; for (const [re, f] of NAMED) { const m = path.match(re); if (m) return f(m, q); } return null; };
// exists: the fleet's name index answers whether a name is an object of that kind (one match, or several to choose from)
export type Exists = (kind: Named['kind'], name: string) => Promise<boolean>;
// (a read that fails is no answer: the page reads and says why it could not, never "not found")
// a golden path is a declared template or one a catalog holds (inferred): either answers it
export const fleetExists: Exists = async (kind, name) => {
  if (kind === 'golden-path') { const { goldenPathExists } = await import('./shell/entity.ts'); return goldenPathExists(name).catch(() => true); }
  const { resolve } = await import('./api/entity.ts'); return resolve(kind, name).then((r) => !!r, () => true);
};
// missingNamed: what RenderView draws instead of the page when the address names an object the fleet does not hold
export async function missingNamed(path: string, q = new URLSearchParams(), exists: Exists = fleetExists): Promise<{ kind: string; name: string; back: [string, string] } | null> {
  const sub = unknownSub(path);
  if (sub) return sub;
  const n = namedBy(path, q);
  return n && !(await exists(n.kind, n.name)) ? { kind: n.noun, name: n.shown ?? n.name, back: n.back } : null;
}

// R13-25 (RC52): a value is encoded once (router.ts hrefFor and kit.ts detailHref read these): a name that arrives already
// percent-encoded is decoded before it is encoded again, so a link never carries %252F
export const once = (v: string): string => { if (!/%[0-9A-Fa-f]{2}/.test(v)) return v; try { return decodeURIComponent(v); } catch { return v; } };
export const seg = (v: string): string => encodeURIComponent(once(String(v)));

// R18-10 (RC52): a focus whose kind the page opens (badFocus holds the kind) that names an environment or a ladder the
// platform map does not hold is said through the one notice, never a panel titled with the bogus name over the real
// environments (#/delivery?focus=env:nosuch). Its words, when it names nothing; '' when it names one or the map is unread
// (a read that failed is no answer).
// mFocus: the one parse of a Delivery map or Path to production ?focus= (the page and the address check alike): env:<id>
// or ladder:<id>, one level deeper after a slash; the zoom inside an environment is /gate:…, and an environment's own name
// may hold a slash (edge-cluster/staging)
export type MFocus = { raw: string; a: string; b?: string; env: string | null; ladder: string | null; gate: string | null } | null;
export const mFocus = (f: string): MFocus => { if (!f) return null; const i = f.indexOf('/gate:'); const a = i < 0 ? f : f.slice(0, i), b = i < 0 ? undefined : f.slice(i + 1); return { raw: f, a, b, env: a.startsWith('env:') ? a.slice(4) : null, ladder: a.startsWith('ladder:') ? a.slice(7) : null, gate: b?.startsWith('gate:') ? b.slice(5) : null }; };
export type MapNames = () => Promise<{ rungs: readonly { id: string; name: string }[]; ladders: readonly { id: string; name: string }[] } | null>;
export async function unknownFocus(path: string, q: URLSearchParams, names: MapNames): Promise<string> {
  const { FOCUS_TOKENS } = await import('../router.ts');
  const F = mFocus(FOCUS_TOKENS[path.replace(/\/$/, '')] ? q.get('focus') ?? '' : ''), kind = F?.env != null ? 'env' : F?.ladder != null ? 'ladder' : '', name = F?.env ?? F?.ladder ?? '';
  if (!kind) return '';
  const m = await names().catch(() => null);
  const held = m && (kind === 'env' ? m.rungs : m.ladders).some((x) => x.id === name || x.name === name);
  return !m || held ? '' : `it names no ${kind === 'env' ? 'environment' : 'ladder'} called ${name}, so the page shows every one`;
}
