// The port's router (#600, phase M3): the mockup's hash scheme is canonical (#/services/<name>, #/delivery/decisions/<id>,
// …). route() resolves an address to a redirect, a page of a ported area or the not-yet state. Each area is its own
// chunk: phases M4-M10 add one line each to AREAS, and the page's data loads before it renders (load), so a page never
// draws half its answer. Until every area is ported (M12) an unported address links to the same place on the current
// dashboard (index.html).
import type { Component } from 'svelte';
import { frame } from './data/frame.svelte.ts';

export type Route = { path: string; seg: string[]; query: URLSearchParams };
// An area module: its page, and the read that fills its props before the page renders (absent: the page reads nothing).
export type Area = { default: Component<any>; load?: (r: Route) => Promise<Record<string, unknown>> };

// The area chunks by top-level segment ('' is Home), or by '<segment>/*/<third segment>' when a sub-page of another
// area's entity is its own area (services/*/changes is the changes area). The only place a view is imported, and only
// through import().
export const AREAS: Record<string, () => Promise<Area>> = {
  '': () => import('./views/home/index.ts'),
  graph: () => import('./views/home/index.ts'),
  feed: () => import('./views/home/feed.ts'),
  changes: () => import('./views/changes/area.ts'), 'services/*/changes': () => import('./views/changes/area.ts'), 'externals/*/changes': () => import('./views/changes/area.ts'),
  ...Object.fromEntries(['build', 'welcome', 'settings', 'vulnerabilities', 'repositories'].map((s) => [s, () => import('./views/arrives/index.ts')])),
  offerings: () => import('./views/offerings/index.ts'), 'golden-paths': () => import('./views/offerings/index.ts'), interfaces: () => import('./views/offerings/index.ts'), adapters: () => import('./views/offerings/index.ts'),
  ...Object.fromEntries(['services', 'targets', 'externals', 'owners', 'people', 'domains', 'clusters'].map((s) => [s, () => import('./views/entity/entity.ts')])),
  metrics: () => import('./views/ops/area.ts'), audit: () => import('./views/ops/area.ts'), sources: () => import('./views/ops/area.ts'),
  delivery: () => import('./views/delivery/ViewDelivery.svelte'),
  stages: () => import('./views/delivery/ViewStage.svelte'),
  glossary: () => import('./views/arrives/ViewGlossary.svelte'),
};
// The drill a problem mark opens over any page other than Home (Home draws its own with the fleet's findings).
export const DRILL = () => import('./views/home/RenderDrill.svelte');

// The mockup's REDIRECTS: old routes and the superseded #/fleet scheme land on the mockup's addresses (its ovHref and
// listRedirect: the old list pages land on Home with their grouping).
export const REDIRECTS: [RegExp, string][] = [
  [/^\/vulnerabilities\/?$/, '/?show=all&lens=security'], [/^\/fleet\/?$/, '/'], [/^\/fleet\/graph/, '/graph'], [/^\/fleet\/attention/, '/'],
  [/^\/(fleet\/)?golden-paths\/?$/, '/offerings?tab=golden-paths'], [/^\/fleet\/golden-paths\/(.+)/, '/golden-paths/$1'], [/^\/fleet\/externals/, '/services?tab=externals'],
  [/^\/fleet\/vulnerabilities\/?$/, '/?show=all&lens=security'],
  [/^\/fleet\/(services|owners|domains|offerings|sources|changes)(.*)/, '/$1$2'],
  [/^\/me\/?$/, '/'], [/^\/(services|domains)\/?$/, '/?group=domain'], [/^\/owners\/?$/, '/?group=team'],
];

export const pathOf = (hash = location.hash) => hash.replace(/^#/, '').split('?')[0] || '/';
const queryOf = (hash = location.hash) => new URLSearchParams(hash.includes('?') ? hash.slice(hash.indexOf('?') + 1) : '');
// The page an address shows: tabs of one page are one page, so changing tab keeps the page mounted.
export const pageKey = (path: string) => path.replace(/^\/delivery\/(history|published|stages|autonomy)\/?$/, '/delivery').replace(/\/$/, '');
// The address without what never changes the page's data (pins, an open drill): the same key reads the same data.
export const viewKey = (hash = location.hash) => {
  const p = queryOf(hash);
  for (const k of ['pin', 'drill', 'dp']) p.delete(k);
  return pathOf(hash) + '?' + p.toString();
};

// The same place on the current dashboard: its entity pages live under #/fleet, its other pages at the same address.
const LEGACY_SAME = new Set(['build', 'delivery', 'audit', 'settings', 'glossary', 'me']);
export function legacyHref(path: string): string {
  const seg = path.split('/').filter(Boolean)[0] ?? '';
  return './#' + (LEGACY_SAME.has(seg) ? path : '/fleet' + (path === '/' ? '' : path));
}

// A redirect keeps the address's own query beside the target's (the target's wins), as the mockup's list redirects do.
function keepQuery(to: string, q: URLSearchParams): string {
  const i = to.indexOf('?');
  const m = new URLSearchParams(i < 0 ? '' : to.slice(i + 1));
  q.forEach((v, k) => !m.has(k) && m.set(k, v));
  const s = m.toString();
  return (i < 0 ? to : to.slice(0, i)) + (s ? '?' + s : '');
}

export type Resolved =
  | { kind: 'redirect'; to: string }
  | { kind: 'area'; key: string; route: Route; load: () => Promise<Area> }
  | { kind: 'notyet'; route: Route; legacy: string };

// The service a `pacto doc` export was written for, when the page is an export.
export const staticService = (): string => (globalThis as { __PACTO_STATIC__?: { service?: string } }).__PACTO_STATIC__?.service ?? '';
// An offline host: it says it serves no fleet, or it is a `pacto doc` export (whose fixture says the same).
export const isOffline = () => frame.caps?.fleet === false || !!staticService();
const OFFLINE = () => import('./views/entity/offline.ts');

// An offline host serves only the service and contract pages (data/api/offline.ts); every other address lands on the
// export's service, or, on a host with no export, on the same place on the current dashboard.
function offlineRoute(hash: string): Resolved {
  const path = pathOf(hash);
  const r: Route = { path, seg: path.split('/').filter(Boolean).map(decodeURIComponent), query: queryOf(hash) };
  const [a, n, sub, ver] = r.seg;
  if (a === 'services' && n && (!sub || sub === 'contract' || (sub === 'v' && ver))) return { kind: 'area', key: pageKey(path), route: r, load: OFFLINE };
  const s = staticService();
  return s ? { kind: 'redirect', to: '#/services/' + encodeURIComponent(s) } : { kind: 'notyet', route: r, legacy: legacyHref(path) };
}

export function route(hash = location.hash): Resolved {
  if (isOffline()) return offlineRoute(hash);
  if (!hash || hash === '#' || /^#\/?(undefined|null)$/.test(hash)) return { kind: 'redirect', to: '#/' };
  const path = pathOf(hash);
  // an in-page anchor after the address (#/settings#breakglass) opens that part of the page: ?open=<anchor> (build-29)
  if (path.includes('#')) { const [p, frag] = path.split('#'); const q = queryOf(hash); q.set('open', frag); return { kind: 'redirect', to: '#' + (p || '/') + '?' + q }; }
  // the mockup's old ?scope= links land on the Showing filter: fleet is everything (show=all), me and team your team
  const sq = queryOf(hash), sp = sq.get('scope');
  if (sp === 'me' || sp === 'team' || sp === 'fleet') {
    sq.delete('scope');
    if (sp === 'fleet') sq.set('show', 'all'); else sq.delete('show');
    return { kind: 'redirect', to: '#' + path + (sq.size ? '?' + sq : '') };
  }
  for (const [re, to] of REDIRECTS) if (re.test(path)) return { kind: 'redirect', to: '#' + keepQuery(path.replace(re, to), queryOf(hash)) };
  const r: Route = { path, seg: path.split('/').filter(Boolean).map(decodeURIComponent), query: queryOf(hash) };
  const load = (r.seg.length > 2 && AREAS[`${r.seg[0]}/*/${r.seg[2]}`]) || (AREAS[r.seg[0] ?? ''] as (() => Promise<Area>) | undefined);
  return load ? { kind: 'area', key: pageKey(path), route: r, load } : { kind: 'notyet', route: r, legacy: legacyHref(path) };
}
