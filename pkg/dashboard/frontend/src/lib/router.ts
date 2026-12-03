/** Minimal hash router — returns a reactive route object. */

import { pagedHash } from './paging.ts';
import { DEFAULT_MAX_NODES, DEFAULT_VIEWS, type GraphState } from './graphState.ts';

export interface Route {
  view:
    | 'list' | 'detail' | 'diff' | 'graph' | 'owners' | 'owner-detail' | 'readiness'
    // Operational-graph (fleet) product IA. 'fleet' is the legacy operational GRAPH
    // (now mounted at /fleet/graph); the product routes are separate.
    | 'fleet'
    | 'changes'         // /fleet/changes[/:serviceKey]  Change analysis workspace
    | 'fleet-overview'  // /fleet            operational landing page
    | 'fleet-sources'   // /fleet/sources    product source list
    | 'fleet-offerings' // /fleet/offerings  platform-offering list
    | 'fleet-golden-paths' // /fleet/golden-paths  golden path list
    | 'fleet-entity'    // /fleet/<plural>/:key   unified entity detail (externals/:identity too)
    | 'fleet-entity-list'// /fleet/revisions|targets[?service=]  scoped inventory list
    // Delivery (only where the delivery component is installed).
    | 'delivery-inbox'        // /delivery[/inbox]
    | 'delivery-environments' // /delivery/environments
    | 'delivery-autonomy'     // /delivery/autonomy
    | 'delivery-change'       // /delivery/changes/:namespace/:name
    | 'delivery-history'      // /delivery/history[?namespace=&stage=]
    | 'delivery-publish'      // /delivery/publish
    | 'metrics'               // /metrics[?window=&since=&until=&servicesOffset=&servicesLimit=&depth=&lens=&showing=]
    // The #600 frame (P10). Home is the overview with its own Showing filter (amendment
    // 26g): /me opens it. The pages a later phase draws open their closest page meanwhile
    // (interimTarget).
    | 'me'                    // /me
    | 'fleet-feed'            // /fleet/feed
    | 'glossary'              // /glossary
    | 'fleet-person'          // /fleet/people/:id
    | 'fleet-cluster'         // /fleet/clusters/:name
    | 'delivery-stage'        // /delivery/stages/:namespace/:name
    | 'metrics-runs'          // /metrics/runs[?window=&metric=&environment=&since=&until=&offset=&limit=&showing=]
    | 'repository'            // /fleet/services?tab=repos[&rf=&text=&ownerKey=&declaration=&offset=&limit=]: the By repository lens (508-S9)
    | 'build'                 // /build
    | 'settings'              // /settings[?q=]  the installation's settings (511-S9)
    | 'not-found'             // any address no page answers (#600 P37-0: never a silent Home)
    | 'audit';                // /audit[?registry=&kind=&action=&actor=&object=&verdict=&range=&match=&show=&focus=&cursor=]
  params: Record<string, string>;
}

// Entity kind <-> URL segment. The backend route builder (fleetroute.go) uses the
// plural segment; the product entity-detail facade takes the singular kind. These
// two maps are the ONE place the frontend translates between them.
const KIND_PLURAL: Record<string, string> = {
  service: 'services', revision: 'revisions', target: 'targets', owner: 'owners', source: 'sources', domain: 'domains', offering: 'offerings', external: 'externals', repository: 'repositories', environment: 'environments',
};
const PLURAL_KIND: Record<string, string> = {
  services: 'service', revisions: 'revision', targets: 'target', owners: 'owner', sources: 'source', domains: 'domain', offerings: 'offering', externals: 'external', repositories: 'repository', environments: 'environment',
};

export function parseHash(hash: string | null | undefined): Route {
  const raw = (hash || '').replace(/^#\/?/, '');
  if (!raw || raw === '/') return { view: 'list', params: {} };

  // #/diff?from_name=X&from_ver=Y&to_name=Z&to_ver=W (standalone diff)
  const standaloneDiff = raw.match(/^diff(?:\?(.*))?$/);
  if (standaloneDiff) {
    const params: Record<string, string> = {};
    if (standaloneDiff[1]) {
      const qs = new URLSearchParams(standaloneDiff[1]);
      if (qs.get('from_name')) params.fromName = qs.get('from_name')!;
      if (qs.get('from_ver')) params.fromVer = qs.get('from_ver')!;
      if (qs.get('to_name')) params.toName = qs.get('to_name')!;
      if (qs.get('to_ver')) params.toVer = qs.get('to_ver')!;
    }
    return { view: 'diff', params };
  }

  // #/services/:name/diff?from=X&to=Y (legacy same-service diff)
  const diffMatch = raw.match(/^services\/(.+?)\/diff(?:\?(.*))?$/);
  if (diffMatch) {
    const name = decodeURIComponent(diffMatch[1]);
    const params: Record<string, string> = { name, fromName: name, toName: name };
    if (diffMatch[2]) {
      const qs = new URLSearchParams(diffMatch[2]);
      const from = qs.get('from');
      const to = qs.get('to');
      if (from) { params.from = from; params.fromVer = from; }
      if (to) { params.to = to; params.toVer = to; }
    }
    return { view: 'diff', params };
  }

  // For non-diff routes, strip query string from path before matching, but keep
  // the query for the routes that carry state in it (fleet graph, impact).
  const path = raw.split('?')[0];
  const query = raw.includes('?') ? raw.slice(raw.indexOf('?') + 1) : '';

  // #/services/:name/versions/:version (full detail of a specific version)
  const versionMatch = path.match(/^services\/(.+?)\/versions\/(.+)$/);
  if (versionMatch) {
    return {
      view: 'detail',
      params: {
        name: decodeURIComponent(versionMatch[1]),
        version: decodeURIComponent(versionMatch[2]),
      },
    };
  }

  // #/services/:name
  const svcMatch = path.match(/^services\/(.+)$/);
  if (svcMatch) return { view: 'detail', params: { name: decodeURIComponent(svcMatch[1]) } };

  // #/graph
  if (path === 'graph') return { view: 'graph', params: {} };

  // #/readiness
  if (path === 'readiness') return { view: 'readiness', params: {} };

  if (path === 'me') return { view: 'me', params: {} };
  if (path === 'glossary') return { view: 'glossary', params: pick(query, ['term']) };
  if (path === 'build') return { view: 'build', params: {} };
  // #/audit: the Audit log; every filter, the time range, Stream or Chain and the zoomed
  // digest live in the URL.
  if (path === 'audit') return { view: 'audit', params: pick(query, AUDIT_QUERY) };

  // Operational-graph (fleet) product IA. The backend route builder
  // (fleetroute.go) emits exactly these paths as authoritative hrefs; parseFleet is
  // their frontend counterpart. Keys are percent-escaped path segments, so they
  // round-trip slash-, percent-, OCI- and domain-qualified identities.
  if (path === 'fleet' || path.startsWith('fleet/')) {
    return parseFleet(path, query);
  }

  // #/repositories/<host>/<path>: a repository page by its key written out, as a
  // README link or the issue's address names it. The same page as
  // #/fleet/repositories/<escaped key>.
  const repoMatch = path.match(/^repositories\/(.+)$/);
  if (repoMatch) return { view: 'fleet-entity', params: { kind: 'repository', key: decodeURIComponent(repoMatch[1]) } };

  if (path === 'delivery' || path.startsWith('delivery/')) {
    return parseDelivery(path, query);
  }

  // #/metrics: Pacto's outcomes over time. `servicesOffset` and `servicesLimit` page the
  // services table, `depth` is the promotion-depth filter, `lens` Delivery or Cost and
  // `showing` the team filter. #/metrics/runs: the run records behind one number, cut to
  // one bucket by `since` and `until`, `offset` and `limit` paging them.
  if (path === 'metrics') return { view: 'metrics', params: pick(query, METRICS_QUERY) };
  if (path === 'metrics/runs') return { view: 'metrics-runs', params: pick(query, RUNS_QUERY) };

  // #/settings: the installation's settings, `q` the key search.
  if (path === 'settings') return { view: 'settings', params: pick(query, ['q']) };

  // #/impact?svc=&old=&new=&observed=1 — the superseded standalone impact deep link.
  // It parses to the Change analysis workspace so an old bookmark still lands on the
  // right screen; a Fleet host also canonicalizes the URL (legacyRedirectTarget).
  if (path === 'impact') {
    const params: Record<string, string> = {};
    const qs = new URLSearchParams(query);
    for (const k of ['svc', 'old', 'new', 'observed']) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    return { view: 'changes', params };
  }

  // #/owners/:id
  const ownerMatch = path.match(/^owners\/(.+)$/);
  if (ownerMatch) return { view: 'owner-detail', params: { owner: decodeURIComponent(ownerMatch[1]) } };

  // #/owners
  if (path === 'owners') return { view: 'owners', params: {} };

  // #/services: the legacy list (a Fleet host redirects it to Home grouped by domain).
  if (path === 'services') return { view: 'list', params: {} };

  // Any other address opens no page: say so instead of showing Home in its place.
  return { view: 'not-found', params: { path } };
}

/**
 * parseFleet routes the /fleet/* product IA:
 *   /fleet[?map state]              -> operational overview (landing), led by the fleet map
 *   /fleet/graph[/:kind/:key][?...] -> operational graph: the fleet map full screen, or a neighbourhood
 *   /fleet/attention[?category=]    -> the overview with the attention list open and filtered
 *   /fleet/changes[/:serviceKey]    -> change analysis, scoped to a service
 *   /fleet/<plural>/:key            -> unified entity detail
 * The last path segment is a single percent-escaped key (the backend escapes '/'),
 * so decodeURIComponent recovers arbitrary canonical keys.
 */
// The fleet map's state (FleetMap.svelte), kept in the hash query so a view is
// shareable and Back restores it, and the attention filters of the rail beside it.
const MAP_QUERY = ['groupBy', 'lens', 'only', 'gaps', 'missing', 'env', 'focus', 'hops', 'rail'] as const;
const RAIL_QUERY = ['category', 'owner', 'ownerKey', 'source', 'service', 'businessDomain', 'severity', 'status', 'staleOnly'] as const;
// Home's own state: whether More details is open.
const HOME_QUERY = ['more', 'showing'] as const;
// Every service (the Services list folded into Home, P24): its filters, its Show
// filter (`services`) and its page, in the URL so Back returns to them. The filters
// the attention rail shares (owner, ownerKey, status, businessDomain) narrow both; its
// page and order are its own (soffset, slimit, ssort), apart from the rail's.
const SERVICE_LIST_QUERY = ['services', 'soffset', 'slimit', 'ssort'] as const;
// External systems (the external list folded into Home, P24): its search, class,
// outside-contract filter, page and order, and `fold`, the fold a link opens
// (services or externals).
const EXTERNAL_LIST_QUERY = ['xq', 'class', 'outsideContract', 'xoffset', 'xsort', 'fold'] as const;
const HOME_ALL = (): readonly string[] => [...MAP_QUERY, ...RAIL_QUERY, ...HOME_QUERY, ...SERVICE_FILTERS, ...SERVICE_LIST_QUERY, ...EXTERNAL_LIST_QUERY];

/** teamsParams is Home grouped by owner team, keeping an old Owners list's "has a
 *  non-compliant service" as Home's Only problems. */
function teamsParams(query: string): Record<string, string> {
  return { groupBy: 'team', ...(new URLSearchParams(query).get('hasNonCompliant') ? { only: 'problems' } : {}) };
}

/** domainsParams is Home grouped by domain, keeping an old Domains list's "has a
 *  non-compliant service" as Home's Only problems. */
function domainsParams(query: string): Record<string, string> {
  return { groupBy: 'domain', ...(new URLSearchParams(query).get('hasNonCompliant') ? { only: 'problems' } : {}) };
}

/** externalsParams is Home with its External systems fold open, from the old list's query. */
function externalsParams(qs: URLSearchParams): Record<string, string> {
  const p: Record<string, string> = { showing: 'all', fold: 'externals' };
  for (const [from, to] of [['text', 'xq'], ['class', 'class'], ['outsideContract', 'outsideContract'], ['offset', 'xoffset'], ['sort', 'xsort']]) {
    const v = qs.get(from);
    if (v) p[to] = v;
  }
  return p;
}

function parseFleet(path: string, query: string): Route {
  if (path === 'fleet') return { view: 'fleet-overview', params: pick(query, HOME_ALL()) };
  const rest = path.slice('fleet/'.length);

  // Operational graph: the search-first product graph. The projection/perspective,
  // knowledge views, direction, depth and advanced filters live in the query so a
  // focused graph is shareable and back/forward-restorable; an optional /:kind/:key
  // path segment focuses it (no focus -> the discovery state, never a fleet hairball).
  if (rest === 'graph' || rest.startsWith('graph/')) {
    const params: Record<string, string> = {};
    const qs = new URLSearchParams(query);
    // Only the graph state the Product Neighborhood actually consumes lives in the
    // route: perspective, knowledge views, direction, depth and the
    // focus (kind/sel). The former domain/scope/owner/status/source/freshness params
    // were placebo URL state no view or backend consumed, so they are not parsed.
    // maxNodes too: "Show up to 100" writes it, and dropping it here made the button a
    // no-op that left the graph at the default.
    for (const k of ['perspective', 'views', 'direction', 'depth', 'sel', 'kind', 'maxNodes', ...MAP_QUERY]) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    const focus = rest.match(/^graph\/([^/]+)\/(.+)$/);
    if (focus) { params.kind = decodeURIComponent(focus[1]); params.sel = decodeURIComponent(focus[2]); }
    return { view: 'fleet', params };
  }

  // Needs attention is the list beside the Overview's map: an attention link opens
  // the Overview with that list open and filtered. `owner` is what the reader typed
  // and `ownerKey` the canonical owner an owner-page link carried; both travel.
  if (rest === 'attention') return { view: 'fleet-overview', params: { ...pick(query, HOME_ALL()), rail: 'open' } };

  // Change analysis: ONE workspace answering "what changed, and what does that change
  // affect". The service is a canonical ServiceKey path segment; `name` is only ever a
  // migrated legacy compare bookmark, which the view resolves to a canonical key
  // through the Product API rather than treating a display name as an identity.
  // /fleet/impact/:key is the superseded spelling and parses here too.
  if (rest === 'changes' || rest.startsWith('changes/') || rest.startsWith('impact/')) {
    const params: Record<string, string> = {};
    const qs = new URLSearchParams(query);
    for (const k of ['name', 'old', 'new', 'proposal', 'observed', 'outcome', 'mode', 'event', 'rev', 'offering', 'external', 'correlationID']) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    const svc = rest.match(/^(?:changes|impact)\/(.+)$/);
    if (svc) params.svc = decodeURIComponent(svc[1]);
    return { view: 'changes', params };
  }

  // The Services list folded into Home grouped by domain (amendment 2026-11-25i): the
  // old URL opens it there with its filters, and App canonicalizes the hash.
  // The old list was the whole fleet, so Home shows everything (showing=all).
  // tab=repos is the By repository lens of the services (508-S9), where rf is its segment.
  if (rest === 'services' && new URLSearchParams(query).get('tab') === 'repos') {
    return { view: 'repository', params: pick(query, ['tab', 'rf', 'text', 'ownerKey', 'declaration', 'offset', 'limit']) };
  }
  if (rest === 'services') {
    const qs = new URLSearchParams(query);
    for (const k of ['offset', 'limit', 'sort']) if (qs.get(k)) qs.set(`s${k}`, qs.get(k)!);
    return { view: 'fleet-overview', params: { ...pick(qs.toString(), [...SERVICE_FILTERS, ...SERVICE_LIST_QUERY]), groupBy: 'domain', showing: 'all', fold: 'services' } };
  }

  // Bare /fleet/revisions and /fleet/targets are the SCOPED inventory lists. They are
  // how "all 47 revisions of this service" is reachable from a bounded preview: the
  // preview stays capped, and its View-all link lands here, on a real paged list
  // served by the same bounded Entities endpoint (?service=<canonical ServiceKey>).
  // Unscoped they are the whole revision/target inventory. Matched before the
  // entity-detail regex, which needs a trailing key segment.
  if (rest === 'revisions' || rest === 'targets') {
    const isRevisions = rest === 'revisions';
    const params: Record<string, string> = { kind: isRevisions ? 'revision' : 'target' };
    const qs = new URLSearchParams(query);
    // `readiness` is parsed for REVISIONS only. Readiness is declared and assessed per
    // contract revision, and the Entities API rejects the filter on any other kind, so
    // carrying it on /fleet/targets would be an inert param that 422s if anyone used it.
    // `environment` and `cluster` are the mirror case: only a target runs in an environment or a cluster.
    const keys = ['text', 'service', 'status', 'scope', 'source', 'offset', 'limit', 'sort'];
    for (const k of isRevisions ? [...keys, 'readiness'] : [...keys, 'environment', 'cluster']) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    return { view: 'fleet-entity-list', params };
  }

  if (rest === 'feed') return { view: 'fleet-feed', params: pick(query, ['window', 'type']) };
  const one = rest.match(/^(people|clusters)\/(.+)$/);
  if (one) {
    return one[1] === 'people'
      ? { view: 'fleet-person', params: { id: decodeURIComponent(one[2]) } }
      : { view: 'fleet-cluster', params: { name: decodeURIComponent(one[2]) } };
  }

  // The external-system list folded into Home as its External systems fold.
  if (rest === 'externals') return { view: 'fleet-overview', params: externalsParams(new URLSearchParams(query)) };

  // The Owners list folded into Home grouped by owner team (amendment 2026-11-25i):
  // the old URL opens it there, and App canonicalizes the hash (legacyRedirectTarget).
  if (rest === 'owners') return { view: 'fleet-overview', params: teamsParams(query) };

  // The Domains list folded into Home grouped by domain (amendment 2026-11-25i, P25).
  if (rest === 'domains') return { view: 'fleet-overview', params: domainsParams(query) };

  // Bare /fleet/sources and the other lists must be matched before the entity-detail
  // regex (which needs a trailing key).
  if (rest === 'sources' || rest === 'offerings' || rest === 'golden-paths') {
    const params: Record<string, string> = {};
    const qs = new URLSearchParams(query);
    for (const k of ['text', 'sourceHealth', 'sourceKind', 'hasNonCompliant', 'businessDomain', 'ownerKey', 'offset', 'limit', 'sort']) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    // Only the offerings list narrows by lifecycle, by a failed request and to the
    // offerings the viewer may consume, and switches to the inferred offerings; only
    // the golden paths list by declaration, with the inferred path whose Declare panel
    // is open (declare) and the intent a signing login came back with (signed).
    const own: Record<string, string[]> = {
      offerings: ['lifecycle', 'failed', 'inferred', 'consumable'],
      'golden-paths': ['declaration', 'declare', 'signed'],
      sources: ['focus'],
    };
    for (const k of own[rest] ?? []) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    const views: Record<string, Route['view']> = { sources: 'fleet-sources', offerings: 'fleet-offerings', 'golden-paths': 'fleet-golden-paths' };
    return { view: views[rest], params };
  }

  const ent = rest.match(/^(services|revisions|targets|owners|sources|domains|offerings|externals|repositories|environments)\/(.+)$/);
  if (ent) {
    // correlationID is the ticket or incident id an investigation carries into the
    // operations its page plans (the same key the delivery history filters by).
    const params: Record<string, string> = { kind: PLURAL_KIND[ent[1]], key: decodeURIComponent(ent[2]) };
    // A service page also keeps its Changes section's filter, page and scroll target,
    // and whether its Declare panel is open (declare=1) and the intent a signing
    // login came back with (signed), for its Create service panel when create=1
    // (515-S6), or the created draft a review link names (create=<name>, draft and
    // repository); an external system page keeps the same two for its Claim panel (517-S5).
    const qs = new URLSearchParams(query);
    // A contract (revision) page keeps its open dependency panel (dep), its interface
    // filter (iface), its operations' method filter and page (opm, opp) and the fold
    // it opens (section), the operation selected (op) and the proposal its operations
    // are read against (against); an offering page keeps the request it opens (request).
    const OWN: Record<string, string[]> = {
      services: ['changesKind', 'changesOffset', 'changesLimit', 'section', 'declare', 'create', 'signed', 'draft', 'repository'],
      externals: ['declare', 'signed'],
      revisions: ['dep', 'iface', 'opm', 'opp', 'section', 'op', 'against'],
      offerings: ['request'],
    };
    const own = OWN[ent[1]] ?? [];
    for (const k of ['correlationID', ...own]) {
      const v = qs.get(k);
      if (v) params[k] = v;
    }
    return { view: 'fleet-entity', params };
  }

  // An unknown /fleet/* address says so, never Home in its place.
  return { view: 'not-found', params: { path } };
}

const METRICS_QUERY = ['window', 'since', 'until', 'servicesOffset', 'servicesLimit', 'depth', 'lens', 'showing'] as const;
export const AUDIT_QUERY = ['registry', 'kind', 'action', 'actor', 'object', 'verdict', 'range', 'match', 'show', 'focus', 'cursor', 'problems'] as const;
const RUNS_QUERY = ['window', 'metric', 'environment', 'since', 'until', 'offset', 'limit', 'showing'] as const;

function pick(query: string, keys: readonly string[]): Record<string, string> {
  const params: Record<string, string> = {};
  const qs = new URLSearchParams(query);
  for (const k of keys) {
    const v = qs.get(k);
    if (v) params[k] = v;
  }
  return params;
}

// settingsUrl builds the Settings route, q the key search.
export function settingsUrl(q = ''): string {
  return q ? `#/settings?q=${encodeURIComponent(q)}` : '#/settings';
}

// auditUrl builds the Audit log route; every key is optional and empty ones are dropped.
export function auditUrl(q: Partial<Record<(typeof AUDIT_QUERY)[number], string>> = {}): string {
  const p = new URLSearchParams();
  for (const k of AUDIT_QUERY) if (q[k]) p.set(k, q[k] as string);
  const str = p.toString();
  return str ? `#/audit?${str}` : '#/audit';
}

// metricsUrl builds the Metrics route; every key is optional and empty ones are dropped.
export function metricsUrl(q: Partial<Record<(typeof METRICS_QUERY)[number], string>> = {}): string {
  const qs = new URLSearchParams();
  for (const k of METRICS_QUERY) if (q[k]) qs.set(k, q[k]!);
  const str = qs.toString();
  return str ? `#/metrics?${str}` : '#/metrics';
}

// metricsRunsUrl builds the run records route; every key is optional and empty ones are dropped.
export function metricsRunsUrl(q: Partial<Record<(typeof RUNS_QUERY)[number], string>> = {}): string {
  const qs = new URLSearchParams();
  for (const k of RUNS_QUERY) if (q[k]) qs.set(k, q[k]!);
  const str = qs.toString();
  return str ? `#/metrics/runs?${str}` : '#/metrics/runs';
}

// The URL state of a delivery list: which Stage, which page and the filter.
const DELIVERY_QUERY = ['namespace', 'stage', 'offset', 'limit', 'q', 'environment', 'tier', 'state', 'signed', 'level', 'except', 'since', 'until', 'timed', 'held', 'frozen', 'errored', 'blockers', 'show', 'service', 'domain', 'cause', 'correlationID', 'at', 'focus', 'showing', 'cluster'];

function parseDelivery(path: string, query: string): Route {
  const rest = path.slice('delivery'.length).replace(/^\//, '');
  const change = rest.match(/^(changes|stages)\/([^/]+)\/([^/]+)$/);
  if (change) {
    return { view: change[1] === 'stages' ? 'delivery-stage' : 'delivery-change', params: { namespace: decodeURIComponent(change[2]), name: decodeURIComponent(change[3]) } };
  }
  const params: Record<string, string> = {};
  const qs = new URLSearchParams(query);
  for (const k of DELIVERY_QUERY) {
    const v = qs.get(k);
    if (v) params[k] = v;
  }
  // One Stage's history needs both halves of its name.
  if (!params.namespace || !params.stage) { delete params.namespace; delete params.stage; delete params.cluster; }
  // A domain only narrows an exact service.
  if (!params.service) delete params.domain;
  const views: Record<string, Route['view']> = {
    environments: 'delivery-environments', autonomy: 'delivery-autonomy', publish: 'delivery-publish', history: 'delivery-history',
  };
  if (rest === '' || rest === 'inbox') return { view: 'delivery-inbox', params };
  return views[rest] ? { view: views[rest], params } : { view: 'not-found', params: { path } };
}

// replaceHash canonicalizes the current URL to `hash` WITHOUT pushing a history entry,
// so a canonicalization (a legacy->product redirect, or a graph focus/perspective
// canonicalization) does not leave the pre-canonical URL in history to bounce back to.
// It notifies the app's hashchange listener, which history.replaceState does not fire.
export function replaceHash(hash: string): void {
  const h = hash.startsWith('#') ? hash : `#${hash}`;
  if (h === location.hash) return;
  history.replaceState(null, '', h);
  window.dispatchEvent(new Event('hashchange'));
}

export function navigate(view: string, params: Record<string, string> = {}): void {
  let hash = '#/';
  if (view === 'detail' && params.name) {
    hash = params.version
      ? `#/services/${encodeURIComponent(params.name)}/versions/${encodeURIComponent(params.version)}`
      : `#/services/${encodeURIComponent(params.name)}`;
  }
  else if (view === 'diff' && params.name) hash = `#/services/${encodeURIComponent(params.name)}/diff`;
  else if (view === 'graph') hash = '#/graph';
  else if (view === 'readiness') hash = '#/readiness';
  // The route model names view 'fleet' the Operational GRAPH (mounted at
  // /fleet/graph) and view 'fleet-overview' the Overview (/fleet). navigate() must
  // agree with parseHash, so 'fleet' goes to the graph, not the overview.
  else if (view === 'fleet') hash = fleetUrl();
  else if (view === 'fleet-overview') hash = fleetOverviewUrl();
  else if (view === 'changes') hash = fleetChangesUrl(params.svc || '');
  else if (view === 'owners') hash = '#/owners';
  else if (view === 'owner-detail' && params.owner) hash = `#/owners/${encodeURIComponent(params.owner)}`;
  location.hash = hash;
}

// legacyRedirectTarget maps a legacy hash that has a DIRECT product equivalent to its
// canonical product hash, so a Fleet-capable host canonicalizes an old bookmark rather
// than mounting a second, competing UI for a concept already migrated (Part 1). It
// covers only the STATIC 1:1 redirects (the fleet landing, and the service/owner/graph
// LIST roots); name-bearing legacy detail URLs (#/services/:name, #/owners/:id) need a
// Product-API lookup and are handled by the migration view, so they return null here.
// It returns null for a URL already under the product IA (#/fleet/...), so those are
// never redirected, except the lists that folded into Home.
export function legacyRedirectTarget(hash: string | null | undefined): string | null {
  const full = (hash || '').replace(/^#\/?/, '');
  const raw = full.split('?')[0];
  const qs = new URLSearchParams(full.includes('?') ? full.slice(full.indexOf('?') + 1) : '');

  // #/services/:name/diff[?from=&to=] -- a legacy same-service compare bookmark. Its
  // service is a display NAME, so it is carried as `name` for the workspace to resolve
  // to a canonical ServiceKey; the versions are dropped rather than guessed, because a
  // version string is not a RevisionKey.
  const svcDiff = raw.match(/^services\/(.+?)\/diff$/);
  if (svcDiff) return fleetChangesUrl('', { name: decodeURIComponent(svcDiff[1]) });
  // The Owners list is Home grouped by owner team, the Services and Domains lists Home
  // grouped by domain and the external list Home's External systems fold (amendment 2026-11-25i).
  if (raw === 'fleet/owners' || raw === 'owners') return fleetTeamsUrl(qs.get('hasNonCompliant') ? { problems: true } : {});
  if (raw === 'fleet/domains') return fleetDomainsUrl(qs.get('hasNonCompliant') ? { problems: true } : {});
  if (raw === 'fleet/services' || raw === 'fleet/externals') {
    const r = parseFleet(raw, qs.toString());
    return homeUrl(r.params);
  }
  // The superseded /fleet/impact/:key spelling of the same workspace.
  const oldImpact = raw.match(/^fleet\/impact\/(.+)$/);
  if (oldImpact) return fleetChangesUrl(decodeURIComponent(oldImpact[1]));

  // The records panel of Metrics became the run records page (#600 P31).
  if (raw === 'metrics' && qs.get('metric')) {
    return metricsRunsUrl(Object.fromEntries(['window', 'metric', 'environment', 'offset', 'limit'].map((k) => [k, qs.get(k) ?? ''])));
  }

  switch (raw) {
    case '':
    case '/':
      return fleetOverviewUrl();
    case 'services':
      return fleetServicesUrl();
    case 'graph':
      return fleetGraphDiscoveryUrl();
    // Readiness is a property of a CONTRACT REVISION, so the legacy readiness page
    // canonicalizes to the revision inventory, where the whole assessed population is
    // shown and filterable. It used to land on the attention backlog's readiness
    // category, which only ever holds the revisions that FAIL -- an old bookmark for
    // "how ready are we" arrived at a list that structurally cannot contain a passing
    // revision. The category still exists and is still linked; it is one slice of this.
    case 'readiness':
      return fleetEntityListUrl('revision');
    // Compare and Impact are two stages of ONE question ("what changed, and what does
    // that change affect"), so both legacy routes canonicalize into Change analysis.
    case 'diff':
      return fleetChangesUrl('', { name: qs.get('from_name') || qs.get('to_name') || '' });
    case 'impact':
      return fleetChangesUrl(qs.get('svc') || '', {
        old: qs.get('old') || '',
        new: qs.get('new') || '',
        observed: qs.get('observed') === '1',
      });
    default:
      return null;
  }
}

export function serviceUrl(name: string): string {
  return `#/services/${encodeURIComponent(name)}`;
}

export function serviceVersionUrl(name: string, version: string): string {
  return `#/services/${encodeURIComponent(name)}/versions/${encodeURIComponent(version)}`;
}

export function diffUrl(name: string, from?: string, to?: string): string {
  let url = `#/services/${encodeURIComponent(name)}/diff`;
  const qs = new URLSearchParams();
  if (from) qs.set('from', from);
  if (to) qs.set('to', to);
  const str = qs.toString();
  return str ? `${url}?${str}` : url;
}

export function graphUrl(): string {
  return '#/graph';
}

export function ownersUrl(): string {
  return '#/owners';
}

export function readinessUrl(): string {
  return '#/readiness';
}

// fleetUrl is the Operational GRAPH nav link (the search-first product graph at
// /fleet/graph, so /fleet is the operational overview). The bare nav link carries no
// state; a focused, shareable graph URL is built by fleetGraphFocusUrl.
export function fleetUrl(): string {
  return '#/fleet/graph';
}

// ── centralized fleet product navigation ─────────────────────────────────────
// Every /fleet/* URL is built here; components never assemble a fleet path inline.
// Prefer hashForHref(ref.href) when a ProductRef already carries its authoritative
// backend href; use these builders when only (kind, key) is known.

/** hashForHref turns an authoritative backend product href ("/fleet/...") into a
 *  hash-router location. This is the primary navigator: ProductRef, entry points and
 *  edges all carry a canonical href the backend built from the exact key. */
export function hashForHref(href: string | null | undefined): string {
  if (!href) return '#/fleet';
  return href.startsWith('#') ? href : `#${href}`;
}

export function fleetOverviewUrl(): string {
  return '#/fleet';
}

/** The page, page size and order a Fleet list keeps in its URL; zero and empty stay out. */
export interface ListPaging { offset?: number; limit?: number; sort?: string }

function setPaging(qs: URLSearchParams, p: ListPaging) {
  if (p.offset && p.offset > 0) qs.set('offset', String(p.offset));
  if (p.limit && p.limit > 0) qs.set('limit', String(p.limit));
  if (p.sort) qs.set('sort', p.sort);
}

// SERVICE_FILTERS are the Services list filters, in their URL order: the route
// parses exactly these and fleetServicesUrl writes exactly these.
export const SERVICE_FILTERS = ['text', 'owner', 'ownerKey', 'ownership', 'gap', 'status', 'domain', 'businessDomain', 'capability', 'offering', 'consumes', 'phase', 'createdFrom', 'declaration', 'group', 'cluster'];

// fleetServicesUrl builds the product service-list route, preserving the backend
// filters the list implements and the page offset in the URL so a filtered/paged
// list is deep-linkable and restored by refresh/back/forward. A zero/absent offset
// is omitted (canonical page 1). scope/source are NOT accepted: scope is a
// target-only Entities filter and source was never wired into the Services list, so
// carrying them would be an inert URL filter.
export function fleetServicesUrl(opts: {
  tab?: string; rf?: string; text?: string; owner?: string; ownerKey?: string; ownership?: string; gap?: string; status?: string; domain?: string;
  businessDomain?: string; capability?: string; offering?: string; consumes?: string; phase?: string; createdFrom?: string; declaration?: string; group?: string; cluster?: string; offset?: number;
} & ListPaging = {}): string {
  const qs = new URLSearchParams();
  // Two owner questions, two params. `owner` is free-text SEARCH (a substring over
  // team, DRI and contacts, so `team-a` finds `team-a-platform` too) and `ownerKey`
  // is exact canonical IDENTITY. A link built FROM an owner -- an owner page action,
  // a per-owner ranking row -- carries the key, or it lands on a wider population
  // than the number the reader clicked.
  // Who owns it (a name) and whether ownership is declared at all (a state) are two
  // different questions, and both are real Entities filters, so they compose.
  // consumes keeps the services that consume a provider of that offering, and phase
  // narrows those consumers to the ones with a provisioning status in it, so phase
  // alone is dropped. createdFrom keeps the services whose declared origin is that
  // golden path; declaration keeps the declared or the inferred services (absent
  // lists both); group keeps the inferred services the cluster groups under one key;
  // cluster keeps the services with a target in that cluster (by its UID).
  const o = opts as Record<string, unknown>;
  if (opts.tab === 'repos') {
    const rq = new URLSearchParams({ tab: 'repos' });
    for (const k of ['text', 'ownerKey', 'declaration', 'rf']) if (o[k]) rq.set(k, String(o[k]));
    setPaging(rq, opts);
    return `#/fleet/services?${rq}`;
  }
  for (const k of SERVICE_FILTERS) {
    if (o[k] && (k !== 'phase' || opts.consumes)) qs.set(k, String(o[k]));
  }
  // Its page and order travel apart from the attention rail's (soffset, slimit, ssort).
  const page = new URLSearchParams();
  setPaging(page, opts);
  for (const [k, v] of page) qs.set(`s${k}`, v);
  const str = qs.toString();
  return str ? `#/fleet?groupBy=domain&showing=all&fold=services&${str}` : '#/fleet?groupBy=domain&showing=all&fold=services';
}

/** homeUrl is Home with these query values, groupBy first (a canonical order). */
function homeUrl(params: Record<string, string>): string {
  const { groupBy, showing, fold, ...rest } = params;
  const qs = new URLSearchParams({ ...(groupBy ? { groupBy } : {}), ...(showing ? { showing } : {}), ...(fold ? { fold } : {}), ...rest }).toString();
  return qs ? `#/fleet?${qs}` : '#/fleet';
}

/** Home grouped by owner team, where teams are found (the Owners list folded into Home,
 *  amendment 2026-11-25i); `problems` narrows it to Only problems. */
export function fleetTeamsUrl(opts: { problems?: boolean } = {}): string {
  return opts.problems ? '#/fleet?groupBy=team&only=problems' : '#/fleet?groupBy=team';
}

/** Home grouped by domain, where domains and the links between them are found (the
 *  Domains list folded into Home, amendment 2026-11-25i, P25); `problems` narrows it
 *  to Only problems. */
export function fleetDomainsUrl(opts: { problems?: boolean } = {}): string {
  return opts.problems ? '#/fleet?groupBy=domain&only=problems' : '#/fleet?groupBy=domain';
}

export function fleetOfferingsUrl(opts: { text?: string; lifecycle?: string; failed?: boolean; inferred?: boolean; consumable?: boolean } & ListPaging = {}): string {
  const qs = new URLSearchParams();
  if (opts.text) qs.set('text', opts.text);
  if (opts.lifecycle) qs.set('lifecycle', opts.lifecycle);
  if (opts.failed) qs.set('failed', '1');
  if (opts.inferred) qs.set('inferred', '1');
  if (opts.consumable) qs.set('consumable', '1');
  setPaging(qs, opts);
  const str = qs.toString();
  return str ? `#/fleet/offerings?${str}` : '#/fleet/offerings';
}

// fleetExternalsUrl builds the external-system list route, narrowed by class and to
// the systems with a managed resource outside the contract.
export function fleetExternalsUrl(opts: { text?: string; class?: string; outsideContract?: boolean } = {}): string {
  const qs = new URLSearchParams({ showing: 'all', fold: 'externals' });
  if (opts.text) qs.set('xq', opts.text);
  if (opts.class) qs.set('class', opts.class);
  if (opts.outsideContract) qs.set('outsideContract', '1');
  return `#/fleet?${qs}`;
}

// fleetGoldenPathsUrl builds the Golden paths list route: services whose contract
// declares service.template and that run nowhere. declaration narrows it to the
// declared or the inferred ones; declare opens the Declare panel of an inferred one
// (template:<namespace>/<name>) and signed is the intent a signing login came back with.
export function fleetGoldenPathsUrl(opts: { text?: string; declaration?: string; declare?: string; signed?: string } & ListPaging = {}): string {
  const qs = new URLSearchParams();
  if (opts.text) qs.set('text', opts.text);
  if (opts.declaration) qs.set('declaration', opts.declaration);
  if (opts.declare) qs.set('declare', opts.declare);
  if (opts.signed) qs.set('signed', opts.signed);
  setPaging(qs, opts);
  const str = qs.toString();
  return str ? `#/fleet/golden-paths?${str}` : '#/fleet/golden-paths';
}

export function fleetSourcesUrl(opts: { text?: string; sourceHealth?: string; sourceKind?: string } & ListPaging = {}): string {
  const qs = new URLSearchParams();
  if (opts.text) qs.set('text', opts.text);
  if (opts.sourceHealth) qs.set('sourceHealth', opts.sourceHealth);
  if (opts.sourceKind) qs.set('sourceKind', opts.sourceKind);
  setPaging(qs, opts);
  const str = qs.toString();
  return str ? `#/fleet/sources?${str}` : '#/fleet/sources';
}

// fleetEntityListUrl builds a scoped inventory list route for the kinds that have no
// list page of their own -- revisions and targets. `service` is a canonical
// ServiceKey, never a display name, and it is what turns a capped preview ("5 of 47")
// into a complete, paged answer. Any other kind falls back to its own list route,
// because services/owners/sources already have one.
export function fleetEntityListUrl(kind: string, opts: {
  service?: string; text?: string; status?: string; scope?: string; readiness?: string; environment?: string; cluster?: string; source?: string;
} & ListPaging = {}): string {
  if (kind !== 'revision' && kind !== 'target') {
    const lists: Record<string, () => string> = { owner: fleetTeamsUrl, source: fleetSourcesUrl, domain: fleetDomainsUrl, offering: fleetOfferingsUrl, external: fleetExternalsUrl };
    return (lists[kind] ?? fleetServicesUrl)();
  }
  const qs = new URLSearchParams();
  if (opts.service) qs.set('service', opts.service);
  if (opts.text) qs.set('text', opts.text);
  if (opts.status) qs.set('status', opts.status);
  if (opts.scope) qs.set('scope', opts.scope);
  if (opts.source) qs.set('source', opts.source);
  // Revisions only: the Entities API rejects a readiness filter on a target, so
  // emitting one here would build a URL that 422s.
  if (opts.readiness && kind === 'revision') qs.set('readiness', opts.readiness);
  if (opts.environment && kind === 'target') qs.set('environment', opts.environment);
  if (opts.cluster && kind === 'target') qs.set('cluster', opts.cluster);
  setPaging(qs, opts);
  const str = qs.toString();
  const plural = kind === 'revision' ? 'revisions' : 'targets';
  return str ? `#/fleet/${plural}?${str}` : `#/fleet/${plural}`;
}

// ponytail: encodeURIComponent over-escapes a few sub-delims vs Go's url.PathEscape,
// so a frontend-built key segment can differ cosmetically from the backend href for
// the same key -- both decode identically, and components prefer hashForHref(ref.href)
// anyway, so this only affects URLs we build with no backend href in hand.
export function fleetEntityUrl(kind: string, key: string): string {
  const plural = KIND_PLURAL[kind] ?? 'services';
  return `#/fleet/${plural}/${encodeURIComponent(key)}`;
}

// serviceChangesUrl is a service page with its Changes section's state: the kind filter,
// the page and section=changes to scroll to it. The section is a query param,
// never a second `#` inside the hash.
export function serviceChangesUrl(key: string, opts: { changesKind?: string; changesOffset?: number; changesLimit?: number; section?: 'changes' } = {}): string {
  return pagedHash(fleetEntityUrl('service', key), { changesKind: opts.changesKind, changesOffset: opts.changesOffset, changesLimit: opts.changesLimit, section: opts.section });
}

// contractUrl is a contract (revision) page with its state: the dependency panel it
// opens (dep, a service key), the interface its operations are filtered to (iface),
// their method filter and page (opm, opp) and the fold it opens (section).
export interface ContractQuery { dep?: string; iface?: string; opm?: string; opp?: number; section?: string; against?: string }
export function contractUrl(key: string, q: ContractQuery = {}): string {
  return pagedHash(fleetEntityUrl('revision', key), { dep: q.dep, iface: q.iface, opm: q.opm, opp: q.opp, section: q.section, against: q.against });
}

// serviceDeclareUrl is an inferred service page with its Declare panel open; signed is
// the intent a signing login came back with. The accepted ranges never ride here: they
// ride on the login's ticket.
export function serviceDeclareUrl(key: string, opts: { signed?: string } = {}): string {
  return pagedHash(fleetEntityUrl('service', key), { declare: '1', signed: opts.signed });
}

// goldenPathDeclareUrl is the Golden paths list with the Declare panel of an inferred
// golden path (template:<namespace>/<name>) open, where its signing login comes back.
export function goldenPathDeclareUrl(key: string, opts: { signed?: string } = {}): string {
  return fleetGoldenPathsUrl({ declare: key, signed: opts.signed });
}

// serviceAcceptSignedUrl is a service page a signing login for its accept plan comes
// back to; signed is the intent the login was started for.
export function serviceAcceptSignedUrl(key: string, signed: string): string {
  return pagedHash(fleetEntityUrl('service', key), { signed });
}

// fleetGraphDiscoveryUrl is the search-first graph landing (no focus). It never
// carries a focus, so it opens the discovery state rather than a fleet hairball.
export function fleetGraphDiscoveryUrl(): string {
  return '#/fleet/graph';
}

// sameViews reports whether two view sets hold the same views, in any order.
function sameViews(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && b.every((v) => a.includes(v));
}

// fleetGraphFocusUrl builds a focused graph URL from (kind, key) plus optional graph
// state (graphState.ts's GraphState). With no key it returns the discovery landing. The
// focus is a path segment; the perspective, knowledge views, direction, depth and node
// budget are query params, each omitted at its graphState default so a canonical URL
// stays short.
export function fleetGraphFocusUrl(kind: string, key: string, state: Partial<Omit<GraphState, 'kind' | 'key'>> = {}): string {
  if (!key) return fleetGraphDiscoveryUrl();
  const qs = new URLSearchParams();
  if (state.perspective && state.perspective !== 'service') qs.set('perspective', state.perspective);
  if (state.views && state.views.length && !sameViews(state.views, DEFAULT_VIEWS)) qs.set('views', state.views.join(','));
  if (state.direction && state.direction !== 'both') qs.set('direction', state.direction);
  if (state.depth && state.depth !== 1) qs.set('depth', String(state.depth));
  // Only a budget other than the default is worth carrying.
  if (state.maxNodes && state.maxNodes !== DEFAULT_MAX_NODES) qs.set('maxNodes', String(state.maxNodes));
  const base = `#/fleet/graph/${encodeURIComponent(kind)}/${encodeURIComponent(key)}`;
  const str = qs.toString();
  return str ? `${base}?${str}` : base;
}

// fleetAttentionUrl builds the attention route, preserving the category, page offset
// and the section-I triage filters in the URL so a filtered page is deep-linkable and
// restored by refresh/back/forward. A zero/absent offset is omitted (canonical page 1).
export function fleetAttentionUrl(opts: {
  category?: string; offset?: number; owner?: string; ownerKey?: string; source?: string; service?: string;
  businessDomain?: string; severity?: string; status?: string; staleOnly?: boolean;
} & ListPaging = {}): string {
  const qs = new URLSearchParams();
  if (opts.category) qs.set('category', opts.category);
  // Free-text owner SEARCH and exact canonical owner IDENTITY -- see fleetServicesUrl.
  if (opts.owner) qs.set('owner', opts.owner);
  if (opts.ownerKey) qs.set('ownerKey', opts.ownerKey);
  if (opts.source) qs.set('source', opts.source);
  // A canonical ServiceKey, never a display name: this is the same scoping the
  // Product attention filter applies, so a service page can send the user to its OWN
  // backlog instead of the whole fleet's.
  if (opts.service) qs.set('service', opts.service);
  if (opts.businessDomain) qs.set('businessDomain', opts.businessDomain);
  if (opts.severity) qs.set('severity', opts.severity);
  if (opts.status) qs.set('status', opts.status);
  if (opts.staleOnly) qs.set('staleOnly', '1');
  setPaging(qs, opts);
  const str = qs.toString();
  return str ? `#/fleet/attention?${str}` : '#/fleet/attention';
}

// fleetChangesUrl builds the Change analysis route. The service is a canonical
// ServiceKey PATH segment (never a display name); `name` is only set when migrating a
// legacy compare bookmark that had nothing but a name, and is mutually exclusive with a
// resolved key. The selected revision pair and the include-observed toggle live in the
// query, so an analysis is shareable and restored by back/forward. A what-if question
// carries its `event` (and `rev` for a regression) instead of the pair; `mode: 'event'`
// alone opens the event form with no answer. An `offering` asks the event about every
// provider of a platform offering instead of one service (no service key then), and an
// `external` asks it about an external system by its identity (no service key either).
export function fleetChangesUrl(
  serviceKey = '',
  opts: { name?: string; old?: string; new?: string; proposal?: string; observed?: boolean; outcome?: string; mode?: string; event?: string; rev?: string; offering?: string; external?: string; correlationID?: string } = {},
): string {
  const base = serviceKey ? `#/fleet/changes/${encodeURIComponent(serviceKey)}` : '#/fleet/changes';
  const qs = new URLSearchParams();
  if (!serviceKey && opts.name) qs.set('name', opts.name);
  if (!serviceKey && opts.offering) qs.set('offering', opts.offering);
  if (!serviceKey && opts.external) qs.set('external', opts.external);
  if (opts.old) qs.set('old', opts.old);
  if (opts.new) qs.set('new', opts.new);
  if (opts.proposal) qs.set('proposal', opts.proposal);
  if (opts.mode && !opts.event) qs.set('mode', opts.mode);
  if (opts.event) qs.set('event', opts.event);
  if (opts.rev) qs.set('rev', opts.rev);
  if (opts.observed) qs.set('observed', '1');
  if (opts.outcome) qs.set('outcome', opts.outcome);
  if (opts.correlationID) qs.set('correlationID', opts.correlationID);
  const str = qs.toString();
  return str ? `${base}?${str}` : base;
}

export function ownerUrl(key: string): string {
  return `#/owners/${encodeURIComponent(key)}`;
}

export function compareDiffUrl(opts: { fromName?: string; fromVer?: string; toName?: string; toVer?: string } = {}): string {
  const qs = new URLSearchParams();
  if (opts.fromName) qs.set('from_name', opts.fromName);
  if (opts.fromVer) qs.set('from_ver', opts.fromVer);
  if (opts.toName) qs.set('to_name', opts.toName);
  if (opts.toVer) qs.set('to_ver', opts.toVer);
  const str = qs.toString();
  return str ? `#/diff?${str}` : '#/diff';
}

// ── delivery navigation ──────────────────────────────────────────────────────

/** The paging and filter a delivery list keeps in its URL. */
export type DeliveryListQuery = Record<string, string | number | null | undefined>;

export function deliveryInboxUrl(q: DeliveryListQuery = {}): string {
  return pagedHash('#/delivery/inbox', q);
}

export function deliveryEnvironmentsUrl(q: DeliveryListQuery = {}): string {
  return pagedHash('#/delivery/environments', q);
}

export function deliveryAutonomyUrl(q: DeliveryListQuery = {}): string {
  return pagedHash('#/delivery/autonomy', q);
}

export function deliveryPublishUrl(q: DeliveryListQuery = {}): string {
  return pagedHash('#/delivery/publish', q);
}

export function deliveryHistoryUrl(opts: { namespace?: string; stage?: string } & DeliveryListQuery = {}): string {
  const { namespace, stage, ...q } = opts;
  return pagedHash('#/delivery/history', namespace && stage ? { namespace, stage, ...q } : q);
}

export function deliveryChangeUrl(namespace: string, name: string): string {
  return `#/delivery/changes/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`;
}

// ── the #600 frame (P10) ─────────────────────────────────────────────────────

/** The change feed, in a window (1h, 24h or 7d) and of one type when given. */
export function fleetFeedUrl(opts: { window?: string; type?: string } = {}): string {
  const q = new URLSearchParams(Object.entries(opts).filter(([, v]) => v) as [string, string][]).toString();
  return q ? `#/fleet/feed?${q}` : '#/fleet/feed';
}
/** The glossary, scrolled to one term when given. */
export function glossaryUrl(term = ''): string { return term ? `#/glossary?term=${encodeURIComponent(term)}` : '#/glossary'; }
export function buildUrl(): string { return '#/build'; }
export function fleetPersonUrl(id: string): string { return `#/fleet/people/${encodeURIComponent(id)}`; }
export function fleetClusterUrl(name: string): string { return `#/fleet/clusters/${encodeURIComponent(name)}`; }
export function deliveryStageUrl(namespace: string, name: string): string {
  return `#/delivery/stages/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`;
}
/** The path keeps its slashes: only each of its segments is escaped. */
export function repositoryUrl(host: string, path: string): string {
  return `#/repositories/${encodeURIComponent(host)}/${path.split('/').map(encodeURIComponent).join('/')}`;
}

/**
 * interimTarget is where a route whose page a later #600 phase draws opens meanwhile:
 * its closest existing page, so a link to it never lands on an empty screen. Each page
 * phase deletes its line. null = the route has its own page.
 */
export function interimTarget(route: Route): string | null {
  switch (route.view) {
    default:
      return null;
  }
}
