// The dashboard's router (#600): the hash scheme is canonical (#/services/<name>, #/delivery/decisions/<id>, …).
// route() resolves an address to a redirect, a page of an area or "Page not found". Each area is
// its own chunk, and the page's data loads before it renders (load), so a page never draws half its answer.
import type { Component } from 'svelte';
import { frame } from './data/frame.svelte.ts';
import { BUILD_GOALS } from './kit/vocab.ts';
import { builderHref, compareHref, declareDoor } from './kit/doors.ts';
import { pageKey } from './pageKey.ts';
// the tabs of a service page that are their own path (views/changes/changes.ts svcTabs)
export const SVC_TAB_PATHS: readonly string[] = ['changes', 'history', 'cost'];

export type Route = { path: string; seg: string[]; query: URLSearchParams };
// audit r3 W33 (RC25): no page folds the sidebar on its own: every builder door keeps the shell as the person left it, so
// the builder has one layout whichever door opened it ("[" folds it by hand).
// Each view area's page keys (W05, RC52): the address keys its pages read, apart from the host's (HOST_KEYS: who the tab
// acts as, the scale, the demo switches) and the shell's (SHELL_KEYS), which keep one meaning on every page. urlkeys.test.ts
// fails a view that reads a key its area does not declare here, and a declared key that is a host or shell key.
const P = {
  // W5 P2 (#706 D13): the platform plane's parts (data sources, clusters) are Build pages, so their keys are this area's
  arrives: ['accept', 'add', 'adopt', 'approve', 'auth', 'badges', 'bind', 'cl', 'combine', 'cpage', 'cve', 'declare', 'do', 'draft', 'edit', 'env', 'ep', 'exc', 'field', 'find', 'find-focus', 'focus', 'goal', 'gp', 'import', 'install', 'kind', 'lq', 'lv', 'mode', 'name', 'new', 'nm', 'offering', 'open', 'owner', 'page', 'preview', 'q', 'range', 'ref', 'rel', 'rf', 'rq', 'scl', 'scope', 'secret', 'set', 'share', 'sns', 'step', 'tab', 'through', 'to', 'try', 'upgrade', 'use', 'uses', 'via', 'view', 'why'],
  changes: ['a', 'b', 'ca', 'cb', 'compare', 'event', 'external', 'fb', 'fs', 'gx', 'hc', 'hl', 'hw', 'j', 'offering', 'proposal', 'rev', 'svc'],
  delivery: ['act', 'focus', 'ladder', 'op', 'page'],
  entity: ['accept', 'ask', 'cff', 'chg', 'compare', 'configuration', 'cpage', 'dep', 'dpage', 'dpf', 'drafts', 'edit', 'env', 'envf', 'focus', 'fpv', 'lcp', 'more', 'op', 'opi', 'opm', 'opq', 'page', 'sec', 'tab', 'tfg', 'tg', 'tgc', 'tgf', 'tq', 'ts'],
  // domain and team: the picked group (FleetMap reads p.get(group)); ctx: the linked selection (kit/selection.ts)
  home: ['ctx', 'df', 'dk', 'domain', 'exc', 'fold', 'full', 'gap', 'group', 'layer', 'only', 'owner', 'q', 'table', 'team'],
  offerings: ['cat', 'draft', 'fam', 'for', 'ref', 'settings', 'src', 'svc', 'tab'],
  ops: ['act', 'approve', 'auth', 'box', 'by', 'cl', 'clu', 'did', 'dom', 'draft', 'edit', 'env', 'envs', 'ep', 'fig', 'focus', 'group', 'install', 'kind', 'metric', 'name', 'nm', 'obj', 'offering', 'problems', 'q', 'range', 'ref', 'rel', 'rf', 'rq', 'run', 'scl', 'scope', 'secret', 'sig', 'sns', 'step', 'svc', 'svcs', 'to', 'verdict', 'view', 'week', 'window'],
} as const;
export const PARAMS: Record<string, readonly string[]> = P;
// R8-09 (RC52, the one href builder): the area whose page keys a path's first segment reads (services/<n>/changes and
// externals/<n>/changes are the changes area, services/<n>/data the entity area). hrefFor builds every address the app
// writes from it, so a link can only carry a key its target page parses: TypeScript refuses any other key, and a dev or
// test build throws on one that slips through a cast. hrefs.ratchet.test.ts fails a new hand-written '#/' address.
const SEG_AREA = {
  '': 'home', changes: 'changes', build: 'arrives', settings: 'arrives', vulnerabilities: 'arrives', repositories: 'arrives',
  offerings: 'offerings', 'golden-paths': 'offerings', interfaces: 'offerings', adapters: 'offerings',
  services: 'entity', targets: 'entity', externals: 'entity', teams: 'entity', people: 'entity', domains: 'entity', clusters: 'entity',
  metrics: 'ops', audit: 'ops', delivery: 'delivery', stages: 'delivery',
} as const satisfies Record<string, keyof typeof P>;
type ShellKey = 'drill' | 'dp' | 'show' | 'lens' | 'glossary' | 'from' | 'back';
type AreaOf<T extends string> = T extends `/${'services' | 'externals'}/${string}/changes${string}` ? 'changes'
  : T extends `/${infer S}/${string}` ? (S extends keyof typeof SEG_AREA ? (typeof SEG_AREA)[S] : never)
  : T extends `/${infer S}` ? (S extends keyof typeof SEG_AREA ? (typeof SEG_AREA)[S] : never) : never;
export type KeyOf<T extends string> = (typeof P)[AreaOf<T>][number] | ShellKey;
export type HrefParams<T extends string> = Partial<Record<KeyOf<T>, string | number | null | undefined>>;
// areaOf: the area a path's page keys belong to (the runtime twin of AreaOf)
export const areaOf = (path: string): keyof typeof P | null => {
  const s = path.replace(/^#/, '').split('?')[0].split('/').filter(Boolean);
  if ((s[0] === 'services' || s[0] === 'externals') && s[2] === 'changes') return 'changes';
  return (SEG_AREA as Record<string, keyof typeof P>)[s[0] ?? ''] ?? null;
};
const SHELL_KEY_LIST: readonly string[] = ['drill', 'dp', 'show', 'lens', 'glossary', 'from', 'back'];
// hrefFor: the address of a page with its keys; an empty or null value is left out. path is already encoded per segment
// (encodeURIComponent of each name), the shape every caller writes.
// R13-25 (RC52): a value is encoded once. A name that arrives already percent-encoded (a server href, a key read from an
// address) is decoded before it is encoded again, so a link never carries registry.pacto.demo%252F…; seg is the one path
// segment encoder (data/urlParams.ts seg) every href builder uses, and hrefFor's query values read the same rule.
import { once } from './data/urlParams.ts';
export function hrefFor<T extends `/${string}`>(path: T, params: HrefParams<T> = {}): string {
  const area = areaOf(path), ok = area ? P[area] as readonly string[] : [];
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params as Record<string, string | number | null | undefined>)) {
    // a key its page does not parse: a dev or test build stops on it; a shipped one says so and leaves it out
    if (!ok.includes(k) && !SHELL_KEY_LIST.includes(k)) { const e = `hrefFor: ${path} does not read ?${k}=`; if ((import.meta as unknown as { env?: { DEV?: boolean } }).env?.DEV) throw new Error(e); console.error(e); continue; }
    if (v !== '' && v != null) q.set(k, once(String(v)));
  }
  return '#' + path + (q.size ? '?' + q : '');
}
// A page of an area (frontend-12): the addresses it answers (match), the read that fills its props before it renders
// (load; absent: it reads nothing) and its view, which gets what load read and the route. page() checks the read
// against the view's props: a read that lacks a prop the view needs does not compile.
// values: the closed values a page key takes (?metric= one of the metrics); RenderView turns any other into the one notice
// (refuseParam) instead of a silent fallback (W05, RC52), so a page declares them here and never words its own.
export type Values = Record<string, readonly string[]>;
// missing: the object check (W30, RC24): given what load read, the object the address names that is not there, with the
// section it lives in; RenderView then draws the one NotFound (kit/NotFound.svelte) instead of the view, so no page draws a
// not-found of its own or a bogus id as a real object in state unknown.
// add: [label, address] of the step that creates what is missing, when the parent exists (a service with no such database)
export type Missing = { kind: string; name: string; back?: [string, string]; add?: [string, string] };
// refuse: the open values (a digest, a run id, a revision to compare) the address names that the read did not find, each
// with what the page shows instead (R4-17, RC52): RenderView says each through the one notice, so an id that names nothing
// is never silently ignored; the page's own parse, never a view's.
export type Refuse = (props: any, r: Route) => [string, string][];
// canonical (R8-09, RC52): one URL per page. Given what load read, the address the page answers on when the address used
// another spelling of the same object (a team by its key, a cluster by its uid); RenderView replaces the address with it,
// so a shared or bookmarked link always reads the same. null: the address is already the page's own.
export type Canonical = (props: any, r: Route) => string | null;
export type Page<P extends Record<string, any> = any> = { match: (r: Route) => boolean; load?: (r: Route) => Promise<Omit<P, 'route'>>; view: Component<P>; values?: Values; missing?: (props: any, r: Route) => Missing | null; refuse?: Refuse; canonical?: Canonical };
export const page = <P extends Record<string, any>>(p: { match: (r: Route) => boolean; load?: (r: Route) => Promise<NoInfer<Omit<P, 'route'>>>; view: Component<P>; values?: Values; missing?: (props: NoInfer<Omit<P, 'route'>>, r: Route) => Missing | null; refuse?: (props: NoInfer<Omit<P, 'route'>>, r: Route) => [string, string][]; canonical?: (props: NoInfer<Omit<P, 'route'>>, r: Route) => string | null }): Page => p as Page;
// canonicalOf: the page's own address for a name it resolved, the route's query kept (null when it already is)
export const canonicalOf = (r: Route, area: string, name: string): string | null => {
  if (!name || r.seg[0] !== area || r.seg.length !== 2 || r.seg[1] === name) return null;
  return '#/' + area + '/' + encodeURIComponent(name) + (r.query.size ? '?' + r.query : '');
};
// badValues: the keys of q whose value the page's declared values do not hold, each with the values it takes
export const badValues = (values: Values | undefined, q: URLSearchParams): [string, string][] =>
  Object.entries(values ?? {}).flatMap(([k, ok]) => { const v = q.get(k); return v != null && v !== '' && !ok.includes(v) ? [[k, ok.join(', ')] as [string, string]] : []; });
// R7-10 (RC52): the focus tokens a metro page answers, by kind (env:<id>, ladder:<id>, gb:<gate type>, ins:<ladder>:<at>,
// and each new:<kind> form it opens), so a token of another kind (focus=new:gate read as an environment called gate) is
// the one notice, never a "No environment called gate" card. router.focus.test.ts walks every door that carries a focus.
export const FOCUS_TOKENS: Record<string, readonly string[]> = {
  '/build/path': ['env', 'ladder', 'gb', 'ins', 'new:env', 'new:gate'],
  '/delivery': ['env', 'ladder'],
};
export const focusKind = (v: string): string => (v.startsWith('new:') ? v.split('/')[0] : v.includes(':') ? v.slice(0, v.indexOf(':')) : v);
// badFocus: the kinds the page takes, when the address's focus is of none of them; null when it is one (or the page has none)
export function badFocus(path: string, q: URLSearchParams): string | null {
  const kinds = FOCUS_TOKENS[path.replace(/\/$/, '')], v = kinds ? q.get('focus') : null;
  return kinds && v && !kinds.includes(focusKind(v)) ? kinds.join(', ') : null;
}
// An area module: its pages, in the order RenderView tries them (the first whose match holds draws the address).
export type Area = { pages: Page[] };
// An area of one page whose view module carries its own load (Delivery, a Stage) or reads nothing (the Glossary).
const only = (mod: () => Promise<{ default: Component<any>; load?: Page['load'] }>) => async (): Promise<Area> => { const m = await mod(); return { pages: [{ match: () => true, load: m.load, view: m.default }] }; };

// The area chunks by top-level segment ('' is Home), or by '<segment>/*/<third segment>' when a sub-page of another
// area's entity is its own area (services/*/changes is the changes area). The only place a view is imported, and only
// through import().
export const AREAS: Record<string, () => Promise<Area>> = {
  '': () => import('./views/home/index.ts'),
  changes: () => import('./views/changes/area.ts'), 'services/*/changes': () => import('./views/changes/area.ts'), 'services/*/data': () => import('./views/entity/data.ts'), 'externals/*/changes': () => import('./views/changes/area.ts'),
  ...Object.fromEntries(['build', 'settings', 'vulnerabilities', 'repositories'].map((s) => [s, () => import('./views/arrives/index.ts')])),
  offerings: () => import('./views/offerings/index.ts'), 'golden-paths': () => import('./views/offerings/index.ts'), interfaces: () => import('./views/offerings/index.ts'), adapters: () => import('./views/offerings/index.ts'),
  ...Object.fromEntries(['services', 'targets', 'externals', 'teams', 'people', 'domains', 'clusters'].map((s) => [s, () => import('./views/entity/entity.ts')])),
  metrics: () => import('./views/ops/area.ts'), audit: () => import('./views/ops/area.ts'),
  delivery: only(() => import('./views/delivery/ViewDelivery.svelte')),
  stages: only(() => import('./views/delivery/ViewStage.svelte')),
};
// The drill a problem mark opens over any page other than Home (Home draws its own with the fleet's findings).
export const DRILL = () => import('./views/home/RenderDrill.svelte');

// The REDIRECTS: every deleted address lands on the live page that answers it now (router.test.ts walks each one to a
// page). The superseded #/fleet scheme lands on the same addresses, and the old list pages land on Home with their
// grouping. Redirects chain: #/fleet/owners/x is #/owners/x, which is #/teams/x.
export const REDIRECTS: [RegExp, string][] = [
  [/^\/fleet\/?$/, '/'], [/^\/fleet\/(graph|attention)/, '/'], [/^\/fleet\/externals\/?$/, '/externals'], [/^\/fleet\/vulnerabilities\/?$/, '/vulnerabilities'],
  [/^\/fleet\/(services|owners|domains|offerings|sources|changes|targets|people|clusters|repositories|feed|golden-paths|externals)(.*)/, '/$1$2'],
  [/^\/fleet\/impact(.*)/, '/changes$1'], [/^\/fleet\/(revisions|environments)(.*)/, '/'],
  // the full-screen map is Home's Full screen (?full=1), the feed is the Audit log, the glossary is a dialog over Home
  [/^\/graph(\/.*)?$/, '/'], [/^\/feed\/?$/, '/audit'], [/^\/(welcome|me)\/?$/, '/'], [/^\/glossary\/?$/, '/?glossary=1'],
  [/^\/vulnerabilities\/?$/, '/?show=all&lens=security'], [/^\/golden-paths\/?$/, '/offerings?tab=start'],
  [/^\/(interfaces|adapters)\/?$/, '/build/catalog'], [/^\/(services|domains)\/?$/, '/?group=domain'], [/^\/(owners|teams)\/?$/, '/?group=team'],
  [/^\/owners\/(.+)/, '/teams/$1'], [/^\/externals\/?$/, '/?fold=externals'], 
  // W5 P2 (#706 D13): Data sources, Clusters, Agent access and Safety rules are parts of Build > The platform; Settings keeps
  // the installation's own facts (Connections is Registry and signing, Advanced is Chart values)
  [/^\/sources\/clusters\/?$/, '/build/path/clusters'], [/^\/sources\/add-cluster\/?$/, '/build/path/clusters/add'], [/^\/sources(\/.*)?$/, '/build/path/sources$1'],
  [/^\/repositories\/?$/, '/build/path/sources/repositories'], [/^\/clusters\/?$/, '/build/path/clusters'], [/^\/registry\/?$/, '/build/path/sources'],
  [/^\/connect\/?$/, '/build/path/agents'], [/^\/settings\/agents\/?$/, '/build/path/agents'], [/^\/settings\/safety\/?$/, '/build/path/safety'],
  [/^\/settings\/connections\/?$/, '/settings/registry'], [/^\/settings\/advanced\/?$/, '/settings/chart'],
  [/^\/services\/([^/]+)\/versions\/(.+)/, '/services/$1/v/$2'],
  // Build's old editors (#600 M16 phase 9): the environments page and the delivery environments are Path to production
  [/^\/(build|delivery)\/environments\/?$/, '/build/path'],
  // V34: Delivery's old Stages tab drew Now with no word; each Stage lives on the platform's path. R8-09 (RC52): the old
  // autonomy tab set how far each agent goes on its own, which Build › The platform › Agent access changes (what each agent may do); Delivery
  // only showed it, so an old address lands where the thing is changed
  [/^\/delivery\/stages\/?$/, '/build/path'], [/^\/delivery\/autonomy\/?$/, '/build/path/agents'],
  // Build has three doors (maintainer, 2026-12-17): Offer something and Golden paths are The catalog, their query kept
  [/^\/build\/offer\/?$/, '/build/catalog'], [/^\/build\/golden-paths\/?$/, '/build/catalog?open=golden'],
  // the request wizard is the two Request screens (#600 M16 phase 10); one with no offering picks it on Offerings
  // a service has one editor (cold test 5 M14): its page in Edit, whichever door opens it, so its title, its exit, the
  // highlighted section and its environment are the same from Build and from the service page
  [/^\/build\/service\/([^/]+)\/?$/, '/services/$1?edit=1'],
  // a golden path's create page is Build a service with the golden path picked (D2, maintainer 2026-12-17): one place starts a service
  [/^\/golden-paths\/([^/]+)\/create\/?$/, '/build/service?gp=$1'],
  [/^\/offerings\/-\/create\/?$/, '/offerings?tab=add'], [/^\/offerings\/([^/]+)\/create\/?$/, '/offerings/$1/request'],
];

// The one in-app leave guard (cold test 5 M14): a page with work that is not published registers what to say about an
// address (guardLeave, '' to let it go there); following a link elsewhere then asks first, in the shared Dialog (Frame).
// The browser's beforeunload (a reload, closing the tab) asks the same guard. The newest page's guard holds; only its
// own release drops it.
let leaveWhy: ((to: string) => string) | null = null;
export function guardLeave(why: (to: string) => string): () => void {
  leaveWhy = why;
  return () => { if (leaveWhy === why) leaveWhy = null; };
}
export const leaveAsk = (to: string): string => leaveWhy?.(to) ?? '';

// Request on Offerings, and Add on a service page, open the service builder (cold test 1, R3): with a service, its page's
// builder with the offering added; without one, Build a service, which adds it once a service is picked
export const requestHref = (offering: string, svc = '') => builderHref({ svc, add: offering }, svc ? undefined : 'offerings');
// Start from it, on Offerings and a golden path's page, opens the one place a service starts (D2, the path-coverage
// baseline): Build a service with the golden path picked, never a create page of its own
// audit r3 W33 (RC25): the door names its origin (from), so the builder's trail and Done lead back to Offerings
export const startHref = (goldenPath: string) => builderHref({ gp: goldenPath }, 'offerings');
// Describe it in a contract, on a service nobody declared, adopts its running workload in the same builder (D3, maintainer
// 2026-12-17): Build a service, started from that workload and named after it; audit r3 W17 (RC09): the declare intent is
// kept (declare=1), so the builder opens as the declare flow and returns to the service's page
export const adoptHref = declareDoor;
export const pathOf = (hash = location.hash) => hash.replace(/^#/, '').split('?')[0] || '/';
const queryOf = (hash = location.hash) => new URLSearchParams(hash.includes('?') ? hash.slice(hash.indexOf('?') + 1) : '');
export { pageKey };
// samePage: whether address a shows the page address b shows (its tabs, its query aside): the one test of "a link to the
// page it is on" (D-168), so a tab's own path (a service's /history) never reads as another page
export const samePage = (a: string, b = location.hash) => pageKey(pathOf(a)) === pageKey(pathOf(b));
// The address without what never changes the page's data (an open drill): the same key reads the same data.
export const viewKey = (hash = location.hash) => {
  const p = queryOf(hash);
  for (const k of ['drill', 'dp']) p.delete(k);
  return pathOf(hash) + '?' + p.toString();
};

// A redirect keeps the address's own query beside the target's (the target's wins), as the list redirects do.
function keepQuery(to: string, q: URLSearchParams): string {
  const i = to.indexOf('?');
  const m = new URLSearchParams(i < 0 ? '' : to.slice(i + 1));
  q.forEach((v, k) => !m.has(k) && m.set(k, v));
  const s = m.toString();
  return (i < 0 ? to : to.slice(0, i)) + (s ? '?' + s : '');
}

// the Settings anchors (?open=) of the groups that moved to Build > The platform, and where each opens now
const OPEN_MOVED: Record<string, string> = { 'set-agents': '/build/path/agents', 'set-autonomy': '/build/path/agents', agents: '/build/path/agents', 'set-security': '/build/path/safety', security: '/build/path/safety', 'set-risks': '/build/path/safety', integrations: '/build/path/sources' };
// The moves that read the address's query: #/changes names its service (?svc= or ?service=), else lands on Home unless
// it asks about an offering; a diff (#/diff?service=, #/services/<n>/diff) is the contract's compare.
function queryMove(path: string, q: URLSearchParams): string | null {
  // #/build/new walks only the goals with four steps; every other goal starts where its kind is edited now, and no goal
  // (or one Pacto does not know) is Build; the list and the code views are Build > Advanced
  if (/^\/build\/new\/?$/.test(path)) {
    const g = q.get('goal') === 'offering' ? 'offer' : q.get('goal') ?? '';
    if (['offer', 'golden-path', 'agent'].includes(g)) return g === q.get('goal') ? null : '#/build/new?' + new URLSearchParams({ ...Object.fromEntries(q), goal: g });
    return BUILD_GOALS[g]?.[1] ?? '#/build';
  }
  // R5-34, R16-11 (RC52): a service's tabs have one address form, a path (views/changes/changes.ts svcTabs: /changes,
  // /history, /cost); the ?tab= a person types or an old link holds lands on that path
  const st = path.match(/^\/services\/([^/]+)\/?$/), stTab = q.get('tab') ?? '';
  if (st && SVC_TAB_PATHS.includes(stTab)) { q.delete('tab'); return `#/services/${st[1]}/${stTab}${q.size ? '?' + q : ''}`; }
  // Offerings is the consumer catalog (#600 M16 phase 10): its old tabs land on Start a new service or on Build
  if (/^\/offerings\/?$/.test(path) && ['golden-paths', 'interfaces', 'adapters', 'offerings'].includes(q.get('tab') ?? '')) {
    const t = q.get('tab'); q.delete('tab');
    return t === 'golden-paths' ? '#/offerings?' + new URLSearchParams({ ...Object.fromEntries(q), tab: 'start' }) : t === 'offerings' ? '#/offerings' + (q.size ? '?' + q : '') : '#/build/catalog';
  }
  // Build builds, Offerings consumes (#600 M16 phase 13b-2): an old address that changed an offering on its Offerings page
  // (?accept=1 offers a found one, ?bind=<env> opens a binding) lands on Build's page of the same offering
  const oe = path.match(/^\/offerings\/([^/]+)\/?$/);
  if (oe && oe[1] !== 'requests' && (q.has('accept') || q.has('bind'))) { if (q.has('bind')) q.set('tab', 'built'); return '#/build/offer/' + oe[1] + '?' + q; }
  // Request is the service builder (cold test 1, R3): one flow adds an offering to a service, with one review, one preview
  // and what the app receives; the request's old address opens it with the offering added (for=, svc= the service)
  const rq = path.match(/^\/offerings\/([^/]+)\/request\/?$/);
  if (rq) return requestHref(decodeURIComponent(rq[1]), q.get('for') ?? q.get('svc') ?? '');
  // the old Declare this service (#/services/<n>?declare=1) is the builder's adopt door (D3), whatever else it names:
  // R8-09 (RC52) declare is the action, so it is never dropped for an open drafts fold (?drafts=1, which the builder's
  // own drafts list answers there)
  const dc = path.match(/^\/services\/([^/]+)\/?$/);
  if (dc && q.get('declare') === '1') { q.delete('declare'); q.delete('drafts'); return adoptHref(decodeURIComponent(dc[1]), Object.fromEntries(q)); }
  // Connect a data source has one address (flow audit C2, D14): the old #/sources?connect=1 opens its first step
  if (/^\/(build\/path\/)?sources\/?$/.test(path) && q.get('connect') === '1') { q.delete('connect'); return '#/build/path/sources/connect?' + new URLSearchParams({ step: '1', ...Object.fromEntries(q) }); }
  // W5 P2 (#706 D13): an old Settings anchor that named a group now on The platform opens it there, the anchor kept
  const moved = /^\/settings(\/[^/]*)?\/?$/.test(path) ? OPEN_MOVED[q.get('open') ?? ''] : undefined;
  if (moved) return '#' + moved + '?' + q;
  if (/^\/build\/?$/.test(path) && (q.get('view') === 'list' || q.get('list') === '1' || q.get('mode') === 'code')) return '#/build/advanced';
  // an old Build address that names its goal (#/build?goal=environment) starts that goal where #/build/new would (D2, D11, D14)
  if (/^\/build\/?$/.test(path) && q.get('goal')) { const g = q.get('goal') === 'offering' ? 'offer' : q.get('goal')!; if (['offer', 'golden-path', 'agent'].includes(g)) return '#/build/new?' + new URLSearchParams({ goal: g, step: '1' }); if (BUILD_GOALS[g]) return BUILD_GOALS[g][1]; }
  // an old Build map address that names what it opens (#/build?focus=env:prod) opens it on Path to production
  if (/^\/build\/?$/.test(path) && q.get('focus')) return '#/build/path?' + new URLSearchParams({ focus: q.get('focus')! });
  if (/^\/changes\/?$/.test(path) && !q.get('offering')) {
    const s = q.get('svc') || q.get('service');
    q.delete('svc'); q.delete('service');
    if (!s) return '#/';
    return '#/services/' + encodeURIComponent(s) + '/changes' + (q.size ? '?' + q : '');
  }
  const d = path.match(/^\/(?:services\/([^/]+)\/)?diff\/?$/);
  if (d) {
    const s = d[1] ? decodeURIComponent(d[1]) : q.get('service') || q.get('svc');
    const from = q.get('from'), to = q.get('to');
    return s ? compareHref(s, from ?? '', to ?? '') : '#/';
  }
  return null;
}
// The redirect an address takes, if any, followed to the address it finally lands on.
function redirectOf(hash: string): string | null {
  let cur = hash, moved = false;
  for (let hop = 0; hop < 6; hop++) {
    const path = pathOf(cur), m = queryMove(path, queryOf(cur));
    const next = m ?? REDIRECTS.find(([re]) => re.test(path));
    if (!next) break;
    cur = typeof next === 'string' ? next : '#' + keepQuery(path.replace(next[0], next[1]), queryOf(cur));
    moved = true;
  }
  return moved ? cur : null;
}
// appHref turns a server href (/fleet/<kind>/<key>, or an address already in the scheme) into the address the
// app shows, through the same redirect table an old link takes. A revision has no page of its own: it opens the service
// the caller names, else Home.
export function appHref(h?: string | null, o: { parentService?: string } = {}): string {
  if (!h) return '';
  const hash = '#' + h.replace(/^#/, '');
  if (o.parentService && /^\/fleet\/revisions\//.test(pathOf(hash))) return '#/services/' + encodeURIComponent(o.parentService);
  return redirectOf(hash) ?? hash;
}

export type Resolved =
  | { kind: 'redirect'; to: string }
  | { kind: 'area'; key: string; route: Route; load: () => Promise<Area> }
  | { kind: 'missing'; route: Route };

// The service a `pacto doc` export was written for, when the page is an export.
export const staticService = (): string => (globalThis as { __PACTO_STATIC__?: { service?: string } }).__PACTO_STATIC__?.service ?? '';
// An offline host: it says it serves no fleet, or it is a `pacto doc` export (whose fixture says the same).
export const isOffline = () => frame.caps?.fleet === false || !!staticService();
const OFFLINE = () => import('./views/entity/offline.ts');

// An offline host serves only the service and contract pages (data/api/offline.ts); every other address lands on the
// export's service, or, on a host with no export, says there is nothing at it.
function offlineRoute(hash: string): Resolved {
  const path = pathOf(hash);
  const r: Route = { path, seg: path.split('/').filter(Boolean).map(decodeURIComponent), query: queryOf(hash) };
  const [a, n, sub, ver] = r.seg;
  if (a === 'services' && n && (!sub || sub === 'contract' || (sub === 'v' && ver))) return { kind: 'area', key: pageKey(path), route: r, load: OFFLINE };
  const s = staticService();
  return s ? { kind: 'redirect', to: '#/services/' + encodeURIComponent(s) } : { kind: 'missing', route: r };
}

// movedTo: the page an old address lands on when the redirect moves it to another page (W29 W30, RC24: a redirect is
// never silent; the frame says where an old address went), null for an address that is current or only re-reads its query
// parentHref (R10-13, RC52): the address a breadcrumb or a back link opens, resolved through the one redirect table, so a
// crumb never echoes a back= that redirects to the page it sits on (#/build?goal=service is New service, whose Build crumb
// held it). An address that does not redirect is kept as written (a tab's way back to its Overview shares its path); one
// that redirects lands where it redirects, unless that is here: then its own page with no query, '' when that is here too
// (the part is drawn without a link).
export function parentHref(h: string, here = location.hash): string {
  if (!h || !h.startsWith('#')) return h;
  const at = pathOf(redirectOf(here) ?? here);
  const to = redirectOf(h);
  if (!to) return h;
  if (pathOf(to) !== at) return to;
  const bare = '#' + pathOf(h), to2 = redirectOf(bare) ?? bare;
  return pathOf(to2) !== at ? to2 : '';
}
// R14-27 (RC52): a crumb keeps the query its page was left with. Every address the app shows is noted (Root, on each
// address); a crumb or back link to a page with no query of its own opens that page with the filter the person left it
// with (the Offerings crumb keeps ?cat=). The shell's own keys (an open drill, a way back) are never kept.
const LAST_Q = new Map<string, string>();
const NOT_KEPT = ['drill', 'dp', 'from', 'back', 'glossary'];
export function noteVisit(hash: string): void {
  const q = queryOf(hash);
  for (const k of NOT_KEPT) q.delete(k);
  LAST_Q.set(pathOf(hash), q.toString());
}
// keptHref: h with its page's last query when h names none and is another page; h as written otherwise
export function keptHref(h: string, here = location.hash): string {
  if (!h.startsWith('#/') || h.includes('?') || pathOf(h) === pathOf(here)) return h;
  const q = LAST_Q.get(pathOf(h));
  return q ? `${h}?${q}` : h;
}
// selfHref (R14-27): h opens the page already shown (the same path and the same query, in any order), so it is drawn as text
export const selfHref = (h: string, here = location.hash): boolean => { if (!h.startsWith('#')) return false; const n = (x: string) => { const q = queryOf(x); for (const k of ['drill', 'dp']) q.delete(k); q.sort(); return pathOf(x) + '?' + q; }; return n(h) === n(here); };
export function movedTo(hash: string): string | null { const to = redirectOf(hash); return to && pathOf(to) !== pathOf(hash) ? to : null; }
export function route(hash = location.hash): Resolved {
  if (isOffline()) return offlineRoute(hash);
  if (!hash || hash === '#' || /^#\/?(undefined|null)$/.test(hash)) return { kind: 'redirect', to: '#/' };
  const path = pathOf(hash);
  // an in-page anchor after the address (#/settings#breakglass) opens that part of the page: ?open=<anchor> (build-29)
  if (path.includes('#')) { const [p, frag] = path.split('#'); const q = queryOf(hash); q.set('open', frag); return { kind: 'redirect', to: '#' + (p || '/') + '?' + q }; }
  // the old ?scope= links land on the Showing filter: fleet is everything (show=all), me and team your team
  const sq = queryOf(hash), sp = sq.get('scope');
  if (sp === 'me' || sp === 'team' || sp === 'fleet') {
    sq.delete('scope');
    if (sp === 'fleet') sq.set('show', 'all'); else sq.delete('show');
    return { kind: 'redirect', to: '#' + path + (sq.size ? '?' + sq : '') };
  }
  const to = redirectOf(hash);
  if (to) return { kind: 'redirect', to };
  const r: Route = { path, seg: path.split('/').filter(Boolean).map(decodeURIComponent), query: queryOf(hash) };
  const load = (r.seg.length > 2 && AREAS[`${r.seg[0]}/*/${r.seg[2]}`]) || (AREAS[r.seg[0] ?? ''] as (() => Promise<Area>) | undefined);
  return load ? { kind: 'area', key: pageKey(path), route: r, load } : { kind: 'missing', route: r };
}
