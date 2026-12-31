import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import {
  PRODUCT_SCHEMA_VERSION, SchemaCompatibilityError, ApiError, ApiContractError,
  narrowEntityDetail, isServiceDetail, isTargetDetail,
} from './api.ts';
import type { ProductEntityDetail, ExternalEntityDetail, EnvironmentEntityDetail } from './api.ts';

// The facade routes every call through the generated openapi-fetch client, which
// builds a Request and hands it to the single transport seam (dashboardFetch),
// which calls the global fetch. So mocking global fetch lets us assert on the
// REQUEST the generated client produced - its URL, query serialization, method and
// body - which is the property that matters: if OpenAPI declares a parameter, the
// generated SDK owns how it is serialized, and there is no handwritten query string
// to drift.

const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);

const { api } = await import('./api.ts');

function jsonResponse(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), { status, headers: { 'content-type': 'application/json' } });
}

/** lastRequest returns the Request the generated client built for the Nth call. */
function requestFor(call = 0): Request {
  return mockFetch.mock.calls[call][0] as Request;
}
function urlFor(call = 0): URL {
  return new URL(requestFor(call).url);
}
/** last is the index of the latest call: a mutating call reads the session first. */
const last = () => mockFetch.mock.calls.length - 1;

beforeEach(() => {
  mockFetch.mockReset();
});

describe('identical reads in flight', () => {
  it('share one request, each caller reading its own answer; a later read asks again', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ version: '1.0.0' }));
    const [a, b] = await Promise.all([api.health(), api.health()]);
    expect(a).toEqual({ version: '1.0.0' });
    expect(b).toEqual({ version: '1.0.0' });
    expect(mockFetch).toHaveBeenCalledTimes(1);
    mockFetch.mockResolvedValue(jsonResponse({ version: '1.0.1' }));
    expect(await api.health()).toEqual({ version: '1.0.1' });
    expect(mockFetch).toHaveBeenCalledTimes(2);
  });
});

describe('a sharer aborting an identical read in flight', () => {
  /** pending answers the shared fetch only when released, and rejects when its signal aborts. */
  function pending(): { release: () => void; signal: () => AbortSignal } {
    let release = () => {};
    let seen: AbortSignal | undefined;
    mockFetch.mockImplementation((req: Request) => {
      seen = req.signal;
      return new Promise<Response>((resolve, reject) => {
        release = () => resolve(jsonResponse({ version: '1.0.0' }));
        req.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      });
    });
    return { release: () => release(), signal: () => seen as AbortSignal };
  }

  it('detaches only that caller: the other sharer still gets its answer', async () => {
    const { dashboardFetch } = await import('./transport.ts');
    const fetchState = pending();
    const first = new AbortController();
    const a = dashboardFetch(new Request('http://x.local/health', { signal: first.signal }));
    const b = dashboardFetch(new Request('http://x.local/health'));
    expect(mockFetch).toHaveBeenCalledTimes(1);
    first.abort();
    await expect(a).rejects.toMatchObject({ name: 'AbortError' });
    expect(fetchState.signal().aborted).toBe(false);
    fetchState.release();
    expect(await (await b).json()).toEqual({ version: '1.0.0' });
  });

  it('aborts the shared request when the last sharer leaves', async () => {
    const { dashboardFetch } = await import('./transport.ts');
    const fetchState = pending();
    const one = new AbortController();
    const two = new AbortController();
    const a = dashboardFetch(new Request('http://x.local/health', { signal: one.signal }));
    const b = dashboardFetch(new Request('http://x.local/health', { signal: two.signal }));
    one.abort();
    await expect(a).rejects.toMatchObject({ name: 'AbortError' });
    expect(fetchState.signal().aborted).toBe(false);
    two.abort();
    await expect(b).rejects.toMatchObject({ name: 'AbortError' });
    expect(fetchState.signal().aborted).toBe(true);
    // A new read after everyone left starts a fresh request.
    mockFetch.mockResolvedValue(jsonResponse({ version: '1.0.1' }));
    const c = await dashboardFetch(new Request('http://x.local/health'));
    expect(await c.json()).toEqual({ version: '1.0.1' });
    expect(mockFetch).toHaveBeenCalledTimes(2);
  });

  it('rejects a caller whose signal is already aborted without fetching', async () => {
    const { dashboardFetch } = await import('./transport.ts');
    const gone = new AbortController();
    gone.abort();
    await expect(dashboardFetch(new Request('http://x.local/health', { signal: gone.signal }))).rejects.toBeDefined();
    expect(mockFetch).not.toHaveBeenCalled();
  });
});

describe('legacy endpoint serialization (generated client owns the URL)', () => {
  it('GET /health', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ version: '1.0.0' }));
    expect(await api.health()).toEqual({ version: '1.0.0' });
    const req = requestFor();
    expect(urlFor().pathname).toBe('/health');
    expect(req.method).toBe('GET');
  });

  it('GET /api/services', async () => {
    mockFetch.mockResolvedValue(jsonResponse([{ name: 'svc-a' }]));
    expect(await api.services()).toEqual([{ name: 'svc-a' }]);
    expect(urlFor().pathname).toBe('/api/services');
  });

  it('encodes a path parameter', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ name: 'my service' }));
    await api.service('my service');
    expect(urlFor().pathname).toBe('/api/services/my%20service');
  });

  it('encodes both path parameters for a versioned detail', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ name: 'x' }));
    await api.serviceAtVersion('my service', '1.0.0+build');
    expect(urlFor().pathname).toBe('/api/services/my%20service/versions/1.0.0%2Bbuild');
  });

  it('serializes diff query parameters, including empty versions', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ changes: [] }));
    await api.diff('svc-a', '1.0.0', 'svc-b', '2.0.0');
    let q = urlFor().searchParams;
    expect(q.get('from_name')).toBe('svc-a');
    expect(q.get('from_version')).toBe('1.0.0');
    expect(q.get('to_name')).toBe('svc-b');
    expect(q.get('to_version')).toBe('2.0.0');
    mockFetch.mockReset();
    mockFetch.mockResolvedValue(jsonResponse({ changes: [] }));
    await api.diff('svc-a', '', 'svc-a', '');
    q = urlFor().searchParams;
    expect(q.get('from_version')).toBe('');
    expect(q.get('to_version')).toBe('');
  });

  it('POSTs fleet impact with a JSON body', async () => {
    mockFetch.mockImplementation(() => Promise.resolve(jsonResponse({ meta: { schemaVersion: PRODUCT_SCHEMA_VERSION } })));
    await api.fleetImpactByIdentity({ snapshotId: 's1', fromRevisionKey: 'a', toRevisionKey: 'b' });
    const req = requestFor(last());
    expect(req.method).toBe('POST');
    expect(req.headers.get('content-type')).toContain('application/json');
    expect(await req.clone().json()).toEqual({ snapshotId: 's1', fromRevisionKey: 'a', toRevisionKey: 'b' });
  });

});

describe('product endpoint serialization + schema validation', () => {
  const meta = { schemaVersion: PRODUCT_SCHEMA_VERSION };
  const productResponse = (data: Record<string, unknown>) => jsonResponse({ meta, ...data });

  it('fleetOverview GET /api/fleet/overview returns a typed answer', async () => {
    mockFetch.mockResolvedValue(productResponse({ summary: {} }));
    const ov = await api.fleetOverview();
    expect(ov.meta.schemaVersion).toBe(PRODUCT_SCHEMA_VERSION);
    expect(urlFor().pathname).toBe('/api/fleet/overview');
  });

  it('fleetEntities joins kinds and serializes every filter', async () => {
    mockFetch.mockResolvedValue(productResponse({ entities: [] }));
    await api.fleetEntities({ text: 'pay', kinds: ['service', 'target'], owner: 'core', domain: 'eu', scope: 'prod', status: 'Compliant', sourceHealth: 'stale', source: 'k8s', limit: 5, offset: 10 });
    const q = urlFor().searchParams;
    expect(q.get('text')).toBe('pay');
    expect(q.get('kinds')).toBe('service,target');
    expect(q.get('domain')).toBe('eu');
    expect(q.get('sourceHealth')).toBe('stale');
    expect(q.get('limit')).toBe('5');
    expect(q.get('offset')).toBe('10');
  });

  it('fleetEntities omits the query string when empty', async () => {
    mockFetch.mockResolvedValue(productResponse({ entities: [] }));
    await api.fleetEntities();
    expect(urlFor().search).toBe('');
  });

  it('fleetEntityDetail uses the kind path param and the key query param', async () => {
    mockFetch.mockResolvedValue(productResponse({ entity: { kind: 'target' }, target: {} }));
    await api.fleetEntityDetail('target', 'prod/k8s/app');
    expect(urlFor().pathname).toBe('/api/fleet/entities/target');
    expect(urlFor().searchParams.get('key')).toBe('prod/k8s/app');
    expect(urlFor().searchParams.has('reached')).toBe(false);
  });

  it('fleetEntityDetail asks for reached times only when told to', async () => {
    mockFetch.mockResolvedValue(productResponse({ entity: { kind: 'service' }, service: {} }));
    await api.fleetEntityDetail('service', 'web', { reached: true });
    expect(urlFor().searchParams.get('reached')).toBe('true');
    expect(urlFor().searchParams.get('key')).toBe('web');
  });

  it('fleetNeighborhood serializes kind, key, direction, views and bounds', async () => {
    mockFetch.mockResolvedValue(productResponse({ nodes: [] }));
    await api.fleetNeighborhood({ kind: 'service', key: 'eu/pay', direction: 'both', depth: 2, views: ['expected', 'observed'], maxNodes: 40, maxEdges: 80 });
    const q = urlFor().searchParams;
    expect(q.get('kind')).toBe('service');
    expect(q.get('key')).toBe('eu/pay');
    expect(q.get('direction')).toBe('both');
    expect(q.get('views')).toBe('expected,observed');
    expect(q.get('maxNodes')).toBe('40');
    expect(q.get('maxEdges')).toBe('80');
  });

  it('fleetMap, fleetMapNodes and fleetMapFocus serialize their queries', async () => {
    mockFetch.mockResolvedValue(productResponse({ groups: [] }));
    await api.fleetMap({ groupBy: 'team' });
    expect(urlFor().pathname).toBe('/api/fleet/map');
    expect(urlFor().searchParams.get('groupBy')).toBe('team');
    mockFetch.mockResolvedValue(productResponse({ nodes: [] }));
    await api.fleetMapNodes({ groupBy: 'domain', group: 'payments', environment: 'prod', offset: 1000, limit: 1000 });
    expect(urlFor(1).searchParams.get('environment')).toBe('prod');
    expect(urlFor(1).pathname).toBe('/api/fleet/map/nodes');
    expect(urlFor(1).searchParams.get('group')).toBe('payments');
    expect(urlFor(1).searchParams.get('offset')).toBe('1000');
    mockFetch.mockResolvedValue(productResponse({ columns: [] }));
    await api.fleetMapFocus({ service: 'pay', hops: 2 });
    expect(urlFor(2).pathname).toBe('/api/fleet/map/focus');
    expect(urlFor(2).searchParams.get('service')).toBe('pay');
    expect(urlFor(2).searchParams.get('hops')).toBe('2');
  });

  it('fleetAttention serializes filters and staleOnly', async () => {
    mockFetch.mockResolvedValue(productResponse({ items: [] }));
    await api.fleetAttention({ category: 'stale', severity: 'warning', staleOnly: true, limit: 3, offset: 6 });
    const q = urlFor().searchParams;
    expect(q.get('category')).toBe('stale');
    expect(q.get('severity')).toBe('warning');
    expect(q.get('staleOnly')).toBe('true');
    expect(q.get('limit')).toBe('3');
  });

  it('fleetImpactByIdentity POSTs canonical identities in the body', async () => {
    mockFetch.mockImplementation(() => Promise.resolve(productResponse({ classification: 'BREAKING' })));
    await api.fleetImpactByIdentity({ snapshotId: 'snap-1', fromRevisionKey: 'svc@a', toRevisionKey: 'svc@b', includeObserved: true });
    const req = requestFor(last());
    expect(urlFor(last()).pathname).toBe('/api/fleet/impact');
    expect(req.method).toBe('POST');
    expect(await req.clone().json()).toEqual({ snapshotId: 'snap-1', fromRevisionKey: 'svc@a', toRevisionKey: 'svc@b', includeObserved: true });
  });

  it('fleetImpactRefs GETs the impact of two references', async () => {
    mockFetch.mockImplementation(() => Promise.resolve(productResponse({ classification: 'BREAKING' })));
    await api.fleetImpactRefs('oci://r/a@sha256:1', 'oci://r/a@sha256:2');
    expect(urlFor(last()).pathname).toBe('/api/fleet/impact');
    expect(urlFor(last()).searchParams.get('new')).toBe('oci://r/a@sha256:2');
  });

  it('fleetProviders GET /api/fleet/providers resolves the rows with a product meta', async () => {
    const body = {
      meta: { schemaVersion: PRODUCT_SCHEMA_VERSION, asOf: '2026-11-17T00:00:00Z', completeness: 'complete', snapshotId: 's', sourceCounts: { total: 1 }, sources: [{ id: 'k8s', kind: 'kubernetes', status: 'available', revisionCount: 0, targetCount: 2 }] },
      total: 1, providers: [{ id: 'pacto-crd', source: 'k8s', name: 'Pacto CRD', evidence: 'served (pacto.trianalab.io/v1)', usedFor: ['declared-targets'], status: 'available' }],
    };
    mockFetch.mockResolvedValue(jsonResponse(body));
    const res = await api.fleetProviders();
    expect(urlFor().pathname).toBe('/api/fleet/providers');
    expect(res.providers?.[0].name).toBe('Pacto CRD');
    expect(res.meta.schemaVersion).toBe(PRODUCT_SCHEMA_VERSION);
  });

  it('fleetProviders rejects a snapshot meta that is not the product schema', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ meta: { schemaVersion: 'pacto.dev/fleet/v1' }, total: 0, providers: [] }));
    await expect(api.fleetProviders()).rejects.toBeInstanceOf(SchemaCompatibilityError);
  });

  it('rejects an unsupported product schema version', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ meta: { schemaVersion: 'pacto.dev/fleet-product/v999' }, summary: {} }));
    await expect(api.fleetOverview()).rejects.toBeInstanceOf(SchemaCompatibilityError);
  });

  it('rejects a product response missing meta entirely', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ items: [] }));
    await expect(api.fleetAttention()).rejects.toBeInstanceOf(SchemaCompatibilityError);
  });
});

describe('entity-detail runtime narrowing', () => {
  const meta = { schemaVersion: PRODUCT_SCHEMA_VERSION };
  // A broad response as the wire allows it; narrowEntityDetail enforces the invariant.
  const raw = (o: Record<string, unknown>): ProductEntityDetail => ({ meta, ...o } as unknown as ProductEntityDetail);

  it('accepts a valid instance for each kind', () => {
    for (const kind of ['service', 'revision', 'target', 'owner', 'source', 'domain', 'offering', 'external', 'environment'] as const) {
      const d = narrowEntityDetail(raw({ entity: { kind }, [kind]: {} }));
      expect(d.entity.kind).toBe(kind);
    }
  });

  it('narrows an environment to its environment payload', () => {
    const d = narrowEntityDetail(raw({ entity: { kind: 'environment', key: 'pr-482' }, environment: { name: 'pr-482', declarations: [], running: 0 } }));
    expect((d as EnvironmentEntityDetail).environment.name).toBe('pr-482');
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'environment' }, offering: {} }))).toThrow(ApiContractError);
  });

  it('narrows an external system to its external payload', () => {
    const d = narrowEntityDetail(raw({ entity: { kind: 'external', key: 'stripe' }, external: { external: { key: 'stripe' }, consumers: [] } }));
    expect((d as ExternalEntityDetail).external.external.key).toBe('stripe');
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'external' }, offering: {} }))).toThrow(ApiContractError);
  });

  it('rejects a service kind with a missing service payload', () => {
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'service' } }))).toThrow(ApiContractError);
  });

  it('rejects a service kind carrying a revision payload', () => {
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'service' }, revision: {} }))).toThrow(ApiContractError);
  });

  it('rejects a response carrying two payloads at once', () => {
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'service' }, service: {}, revision: {} }))).toThrow(ApiContractError);
  });

  it('rejects an unknown entity kind', () => {
    expect(() => narrowEntityDetail(raw({ entity: { kind: 'galaxy' }, service: {} }))).toThrow(ApiContractError);
  });

  it('rejects a response with no entity', () => {
    expect(() => narrowEntityDetail(raw({ service: {} }))).toThrow(ApiContractError);
  });

  it('narrows so the discriminated payload is directly usable', () => {
    const d = narrowEntityDetail(raw({ entity: { kind: 'target' }, target: { linkState: 'exact' } }));
    expect(isTargetDetail(d)).toBe(true);
    expect(isServiceDetail(d)).toBe(false);
    if (isTargetDetail(d)) {
      expect(d.target.linkState).toBe('exact');
    }
  });

  it('fleetEntityDetail rejects a contract-violating server response', async () => {
    // kind=service but the payload is a revision: a well-formed HTTP 200 that still
    // violates the product contract must surface as an ApiContractError.
    mockFetch.mockResolvedValue(jsonResponse({ meta, entity: { kind: 'service' }, revision: {} }));
    await expect(api.fleetEntityDetail('service', 'svc')).rejects.toBeInstanceOf(ApiContractError);
  });
});

describe('fleetClusters', () => {
  it('GET /api/fleet/clusters resolves the join list', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ hub: { uid: 'h' }, repository: 'r', asOf: '', completeness: 'complete', clusters: [], hidden: 0, otherHubs: 0, canApprove: true }));
    const res = await api.fleetClusters();
    expect(urlFor().pathname).toBe('/api/fleet/clusters');
    expect(res?.canApprove).toBe(true);
  });

  it('resolves null on a 404: this host reads no joins', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 404, title: 'Not Found' }, 404));
    await expect(api.fleetClusters()).resolves.toBeNull();
  });

  it('throws with the problem detail on a 502', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 502, detail: 'cannot read ghcr.io/acme/pacto-targets' }, 502));
    await expect(api.fleetClusters()).rejects.toThrow('cannot read ghcr.io/acme/pacto-targets');
  });
});

describe('block detail', () => {
  const ref = 'oci://r/platform/producers/p:1.0.0@sha256:a';
  it('GET /api/block/get?detail=install resolves the install detail', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ kind: 'producer', name: 'p', ref, install: { level: 'govern', clusters: [] } }));
    const res = await api.blockInstall(ref, 'eu-prod');
    expect(urlFor().pathname).toBe('/api/block/get');
    expect(urlFor().searchParams.get('detail')).toBe('install');
    expect(urlFor().searchParams.get('cluster')).toBe('eu-prod');
    expect(res?.level).toBe('govern');
  });

  it('GET /api/block/get?detail=schema resolves a page of field details', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ kind: 'offering', name: 'pg', ref, schemaFields: { fields: [], completeness: 'complete', asOf: '' } }));
    const res = await api.blockSchemaFields(ref, 'storageGi');
    expect(urlFor().searchParams.get('detail')).toBe('schema');
    expect(urlFor().searchParams.get('path')).toBe('storageGi');
    expect(res?.completeness).toBe('complete');
  });

  it('GET /api/block/get resolves the summary', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ kind: 'offering', name: 'pg', ref, rendersOn: 'workload' }));
    expect((await api.blockGet({ ref })).rendersOn).toBe('workload');
    expect(urlFor().searchParams.get('detail')).toBeNull();
  });

  it('throws with the problem detail on a 422', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 422, detail: 'no producer pinned to a digest' }, 422));
    await expect(api.blockInstall(ref)).rejects.toThrow('no producer pinned to a digest');
  });
});

describe('fleetClusterInstall', () => {
  it('GET /api/fleet/clusters/install resolves the YAML text', async () => {
    mockFetch.mockResolvedValue(new Response('registry: ghcr.io/acme\n', { status: 200, headers: { 'Content-Type': 'application/yaml' } }));
    await expect(api.fleetClusterInstall('flux')).resolves.toBe('registry: ghcr.io/acme\n');
    expect(urlFor().pathname).toBe('/api/fleet/clusters/install');
    expect(urlFor().searchParams.get('from')).toBe('flux');
  });

  it('throws an ApiError with the status on a 403', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 403, detail: 'the member install is for those who may approve clusterjoins' }, 403));
    await expect(api.fleetClusterInstall('argocd')).rejects.toMatchObject({ status: 403, message: 'the member install is for those who may approve clusterjoins' });
  });
});

describe('error handling', () => {
  it('throws ApiError carrying the status', async () => {
    mockFetch.mockResolvedValue(new Response('not found', { status: 404 }));
    await expect(api.service('missing')).rejects.toBeInstanceOf(ApiError);
    mockFetch.mockResolvedValue(new Response('not found', { status: 404 }));
    try {
      await api.service('missing');
    } catch (e) {
      expect((e as ApiError).status).toBe(404);
    }
  });

  it('carries the refusal shape of a delivery answer: path, message, closest and the next step', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 409, code: 'PlanStale', path: 'prod/payments', message: 'the pointer moved',
      detail: 'the pointer moved', closest: 'sha256:abc', cli: 'pacto delivery plan prod/payments', mcp: 'pacto_delivery_operation_plan' }, 409));
    await expect(api.service('payments')).rejects.toMatchObject({ status: 409, code: 'PlanStale', path: 'prod/payments',
      message: 'the pointer moved', closest: 'sha256:abc', cli: 'pacto delivery plan prod/payments', mcp: 'pacto_delivery_operation_plan' });
    // A problem-details answer carries none of them.
    mockFetch.mockResolvedValue(jsonResponse({ detail: 'invalid ref' }, 422));
    await expect(api.service('bad-ref')).rejects.toMatchObject({ code: '', path: '', cli: '', mcp: '', closest: '' });
  });

  it('extracts detail from a JSON error body', async () => {
    mockFetch.mockResolvedValue(new Response(JSON.stringify({ detail: 'invalid ref' }), { status: 422, headers: { 'content-type': 'application/json' } }));
    await expect(api.service('bad-ref')).rejects.toThrow('invalid ref');
  });

  it('extracts title from a JSON error body', async () => {
    mockFetch.mockResolvedValue(new Response(JSON.stringify({ title: 'server error' }), { status: 500, headers: { 'content-type': 'application/json' } }));
    await expect(api.health()).rejects.toThrow('server error');
  });
});

describe('static / WASM transport seam (request-semantic fixtures)', () => {
  // The only body-bearing POST the facade exposes, so it is what proves a fixture
  // is matched on its request BODY and not merely on method + path.
  const impactBody = (from: string) => ({ snapshotId: 's1', fromRevisionKey: from, toRevisionKey: 'z' });
  const impactResponse = (from: string) => ({ meta: { schemaVersion: PRODUCT_SCHEMA_VERSION }, service: from });
  const impactFor = (from: string) => api.fleetImpactByIdentity(impactBody(from));

  function setStatic(routes: unknown[]) {
    (globalThis as unknown as { __PACTO_STATIC__: unknown }).__PACTO_STATIC__ = { routes, service: 'svc' };
  }
  afterEach(() => {
    delete (globalThis as unknown as { __PACTO_STATIC__?: unknown }).__PACTO_STATIC__;
  });

  it('serves a fixtured GET by method + pathname, never touching the network', async () => {
    setStatic([{ method: 'GET', path: '/api/services/svc', response: { name: 'svc' } }]);
    expect(await api.service('svc')).toEqual({ name: 'svc' });
    expect(mockFetch).not.toHaveBeenCalled();
  });

  it('matches a fixtured query-bearing GET regardless of query order', async () => {
    setStatic([{ method: 'GET', path: '/api/diff', query: { from_name: 'a', from_version: '1', to_name: 'b', to_version: '2' }, response: { changes: [] } }]);
    expect(await api.diff('a', '1', 'b', '2')).toEqual({ changes: [] });
  });

  it('does not match a fixture when the query differs', async () => {
    setStatic([{ method: 'GET', path: '/api/diff', query: { from_name: 'a', from_version: '1', to_name: 'b', to_version: '2' }, response: { changes: [] } }]);
    await expect(api.diff('a', '9', 'b', '2')).rejects.toBeInstanceOf(ApiError);
  });

  it('does not match a fixture when the HTTP method differs', async () => {
    // A GET fixture must not answer the POST /api/fleet/impact operation.
    setStatic([{ method: 'GET', path: '/api/fleet/impact', response: { ok: true } }]);
    await expect(impactFor('a')).rejects.toBeInstanceOf(ApiError);
  });

  it('distinguishes body-sensitive fixtures by request body', async () => {
    setStatic([
      { method: 'POST', path: '/api/fleet/impact', body: impactBody('a'), response: impactResponse('a') },
      { method: 'POST', path: '/api/fleet/impact', body: impactBody('b'), response: impactResponse('b') },
    ]);
    expect(await impactFor('a')).toEqual(impactResponse('a'));
    expect(await impactFor('b')).toEqual(impactResponse('b'));
    // A body no fixture represents fails honestly rather than matching either.
    await expect(impactFor('c')).rejects.toBeInstanceOf(ApiError);
  });

  it('fails honestly on an unknown product route (no misleading 200 + null)', async () => {
    setStatic([{ method: 'GET', path: '/api/services/svc', response: { name: 'svc' } }]);
    await expect(api.fleetOverview()).rejects.toBeInstanceOf(ApiError);
    expect(mockFetch).not.toHaveBeenCalled();
  });

  it('fails honestly on an unknown legacy route', async () => {
    setStatic([{ method: 'GET', path: '/api/services/svc', response: { name: 'svc' } }]);
    await expect(api.serviceSources('svc')).rejects.toBeInstanceOf(ApiError);
  });

  it('serves the pacto doc single-service offline route set', async () => {
    // Exactly the routes `pacto doc` embeds; offline navigation across them works
    // with no network and no universal null fallback.
    setStatic([
      { method: 'GET', path: '/api/services', response: [] },
      { method: 'GET', path: '/api/services/svc', response: { name: 'svc' } },
      { method: 'GET', path: '/api/graph', response: { nodes: [] } },
      { method: 'GET', path: '/api/services/svc/versions', response: [{ version: '1.0.0', isCurrent: true }] },
      { method: 'GET', path: '/api/services/svc/dependents', response: [] },
      { method: 'GET', path: '/api/services/svc/refs', response: null },
    ]);
    expect(await api.services()).toEqual([]);
    expect(await api.service('svc')).toEqual({ name: 'svc' });
    expect(await api.graph()).toEqual({ nodes: [] });
    expect(await api.versions('svc')).toEqual([{ version: '1.0.0', isCurrent: true }]);
    expect(await api.dependents('svc')).toEqual([]);
    expect(await api.crossRefs('svc')).toBeNull();
    expect(mockFetch).not.toHaveBeenCalled();
  });
});

describe('delivery endpoints', () => {
  it('reads every delivery list and one change', async () => {
    mockFetch.mockImplementation(() => Promise.resolve(jsonResponse({ ok: true })));
    await api.deliveryInbox();
    await api.deliveryEnvironments();
    await api.deliveryPublished();
    await api.deliveryHistory();
    await api.deliveryHistory('prod', 'pay');
    await api.deliveryOperation('prod', 'op 1');
    expect([0, 1, 2, 3].map((i) => urlFor(i).pathname)).toEqual([
      '/api/delivery/inbox', '/api/delivery/environments', '/api/delivery/published', '/api/delivery/history']);
    expect(urlFor(3).search).toBe('');
    expect(urlFor(4).search).toBe('?namespace=prod&stage=pay');
    expect(urlFor(5).pathname).toBe('/api/delivery/operations/prod/op%201');
  });

  it('sends the session CSRF token on every mutating call, reading the session once', async () => {
    mockFetch.mockImplementation((req: Request) => Promise.resolve(
      new URL(req.url).pathname === '/api/session' ? jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, csrf: 'tok' })
        : jsonResponse({ intentDigest: 'sha256:i' }, req.method === 'POST' && !req.url.endsWith('/plan') ? 201 : 200)));
    await api.deliveryPlan({ namespace: 'prod', stage: 'pay' });
    await api.deliveryPropose({ namespace: 'prod', stage: 'pay', intentDigest: 'sha256:i' });
    await api.deliveryDecide('prod', 'op1', 'approve', 'ok');
    await api.deliveryDecide('prod', 'op1', 'reject');
    await api.deliveryCancel('prod', 'op1');
    // The fleet's own mutating calls too: the server asks for the token on any
    // POST that carries the session cookie.
    await api.fleetImpactByIdentity({ snapshotId: 's1', fromRevisionKey: 'a', toRevisionKey: 'b' }).catch(() => {});
    const calls = mockFetch.mock.calls.map((c) => c[0] as Request);
    expect(calls.filter((r) => new URL(r.url).pathname === '/api/session')).toHaveLength(1);
    const mutating = calls.filter((r) => r.method !== 'GET');
    expect(mutating.map((r) => r.headers.get('X-Pacto-CSRF'))).toEqual(['tok', 'tok', 'tok', 'tok', 'tok', 'tok']);
    expect(mutating.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      'POST /api/delivery/plan', 'POST /api/delivery/operations', 'POST /api/delivery/operations/prod/op1/decision',
      'POST /api/delivery/operations/prod/op1/decision', 'DELETE /api/delivery/operations/prod/op1',
      'POST /api/fleet/impact']);
    expect(await mutating[2].json()).toEqual({ decision: 'approve', note: 'ok' });
    expect(await mutating[3].json()).toEqual({ decision: 'reject' });
  });

  it('shares one session read between the session store and a mutating call made while it is in flight', async () => {
    mockFetch.mockImplementation((req: Request) => Promise.resolve(new URL(req.url).pathname === '/api/session'
      ? jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, csrf: 'shared' }) : jsonResponse({ status: 'ok' })));
    await api.signOut().catch(() => {}); // forget any token an earlier test left
    mockFetch.mockClear();
    await Promise.all([api.session(), api.deliveryCancel('prod', 'op1')]);
    const calls = mockFetch.mock.calls.map((c) => c[0] as Request);
    expect(calls.filter((r) => new URL(r.url).pathname === '/api/session')).toHaveLength(1);
    expect(calls.find((r) => r.method === 'DELETE')?.headers.get('X-Pacto-CSRF')).toBe('shared');
  });

  it('reads the session again and retries once when a new sign-in replaced the token', async () => {
    let token = 'old';
    mockFetch.mockImplementation((req: Request) => {
      const path = new URL(req.url).pathname;
      if (path === '/api/session') return Promise.resolve(jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, csrf: token }));
      return Promise.resolve(req.headers.get('X-Pacto-CSRF') === token
        ? jsonResponse({ approval: 'a1' }, 201) : new Response('missing or wrong X-Pacto-CSRF header', { status: 403 }));
    });
    await api.session();
    token = 'new'; // signed in again in another tab
    expect(await api.deliveryDecide('prod', 'op1', 'approve', 'ok')).toEqual({ approval: 'a1' });
    const posts = mockFetch.mock.calls.map((c) => c[0] as Request).filter((r) => r.method === 'POST');
    expect(posts.map((r) => r.headers.get('X-Pacto-CSRF'))).toEqual(['old', 'new']);
    expect(await posts[1].json()).toEqual({ decision: 'approve', note: 'ok' });
    // A 403 that a fresh token does not explain is not retried.
    mockFetch.mockClear();
    mockFetch.mockImplementation((req: Request) => Promise.resolve(new URL(req.url).pathname === '/api/session'
      ? jsonResponse({ csrf: 'new' }) : jsonResponse({ status: 403, code: 'NotYourTeam', detail: 'only team-a' }, 403)));
    await expect(api.deliveryDecide('prod', 'op1', 'approve')).rejects.toMatchObject({ status: 403, code: 'NotYourTeam' });
    expect(mockFetch.mock.calls.map((c) => (c[0] as Request).method)).toEqual(['POST', 'GET']);
  });

  it('sends a mutating call without the token when the session cannot be read', async () => {
    mockFetch.mockImplementationOnce(() => Promise.resolve(jsonResponse({})));
    await api.session(); // forget any token an earlier test left
    mockFetch.mockReset();
    mockFetch.mockImplementation((req: Request) => Promise.resolve(
      new URL(req.url).pathname === '/api/session' ? new Response('', { status: 501 }) : jsonResponse({ status: 'ok' })));
    await api.deliveryCancel('prod', 'op1');
    expect(requestFor(last()).headers.get('X-Pacto-CSRF')).toBeNull();
  });

  it('carries the refusal code and the fresh plan of a PlanStale answer', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 409, code: 'PlanStale', detail: 'moved', plan: { intentDigest: 'sha256:new' } }, 409));
    const err = await api.deliveryOperation('prod', 'op1').catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect([err.status, err.code, err.message, err.plan.intentDigest]).toEqual([409, 'PlanStale', 'moved', 'sha256:new']);
    mockFetch.mockResolvedValue(new Response('missing or wrong X-Pacto-CSRF header', { status: 403 }));
    const plain = await api.deliveryInbox().catch((e) => e);
    expect([plain.status, plain.code, plain.message]).toEqual([403, '', 'missing or wrong X-Pacto-CSRF header']);
  });

  it('carries the candidates of a target key that names targets in more than one cluster', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 409, title: 'Conflict', detail: 'choose one', errors: [
      { location: 'candidates', value: 'c1/prod/k8s/app', message: 'eu-prod / prod / app' },
      { location: 'body.key', value: 'ignored', message: 'not a candidate' },
      { location: 'candidates', value: 'c2/prod/k8s/app', message: 'us-prod / prod / app' },
    ] }, 409));
    const err = await api.fleetEntityDetail('target', 'prod/k8s/app').catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect([err.status, err.candidates]).toEqual([409, [
      { key: 'c1/prod/k8s/app', label: 'eu-prod / prod / app' },
      { key: 'c2/prod/k8s/app', label: 'us-prod / prod / app' },
    ]]);
    mockFetch.mockResolvedValue(jsonResponse({ status: 404, detail: 'not found' }, 404));
    expect((await api.fleetEntityDetail('target', 'x').catch((e) => e)).candidates).toEqual([]);
  });

  it('carries differs on a PlanStale answer', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 409, code: 'PlanStale', detail: 'moved', differs: 'reason', plan: { intentDigest: 'sha256:new' } }, 409));
    const err = await api.deliveryOperation('prod', 'op1').catch((e) => e);
    expect([err.code, err.differs, err.plan.intentDigest]).toEqual(['PlanStale', 'reason', 'sha256:new']);
    mockFetch.mockResolvedValue(jsonResponse({ status: 409, code: 'PlanStale', detail: 'moved', plan: { intentDigest: 'sha256:new' } }, 409));
    expect((await api.deliveryOperation('prod', 'op1').catch((e) => e)).differs).toBeFalsy();
  });

  it('carries a refused block plan: its draft, its intent digest and each use it counts', async () => {
    mockFetch.mockResolvedValue(jsonResponse({ status: 422, code: 'OfferingInUse', detail: 'in use', kind: 'offering', declarations: 'service: {}', intentDigest: 'sha256:d', impact: [{ service: 'checkout', why: 'uses it' }] }, 422));
    const err = await api.blockPlan({ kind: 'offering', name: 'pg', action: 'delete' }).catch((e) => e);
    expect([err.code, err.blockPlan?.intentDigest, err.blockPlan?.declarations, err.impact]).toEqual(['OfferingInUse', 'sha256:d', 'service: {}', ['checkout']]);
    mockFetch.mockResolvedValue(jsonResponse({ status: 422, code: 'ArgumentInvalid', detail: 'no' }, 422));
    expect((await api.blockPlan({ kind: 'offering', name: 'pg' }).catch((e) => e)).blockPlan).toBeUndefined();
  });

  it('sends every 401 but the session read to the sign-in gate', async () => {
    const seen = vi.fn();
    window.addEventListener('pacto:unauthorized', seen);
    try {
      mockFetch.mockImplementation(() => Promise.resolve(jsonResponse({ status: 401, code: 'LoginRequired', detail: 'sign in to use this dashboard' }, 401)));
      await expect(api.deliveryInbox()).rejects.toMatchObject({ status: 401, code: 'LoginRequired' });
      expect(seen).toHaveBeenCalledTimes(1);
      await expect(api.session()).rejects.toMatchObject({ status: 401 });
      expect(seen).toHaveBeenCalledTimes(1);
    } finally {
      window.removeEventListener('pacto:unauthorized', seen);
    }
  });

  it('reads the session and who delivery says the caller is, each from its own endpoint', async () => {
    mockFetch.mockImplementation((req: Request) => Promise.resolve(new URL(req.url).pathname === '/api/session'
      ? jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, user: 'u' })
      : jsonResponse({ user: 'u', class: 'human', requireOwnerTeam: true })));
    expect(await api.session()).toEqual({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, user: 'u' });
    expect(await api.deliveryCaller()).toEqual({ user: 'u', class: 'human', requireOwnerTeam: true });
    expect(new URL(requestFor(1).url).pathname).toBe('/api/delivery/caller');
  });

  it('signs out with the CSRF token and returns the provider logout page', async () => {
    mockFetch.mockImplementation((req: Request) => Promise.resolve(
      new URL(req.url).pathname === '/api/session' ? jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: true, csrf: 'tok2' })
        : jsonResponse({ logoutURL: 'https://idp/logout?client_id=x' })));
    await api.session();
    expect(await api.signOut()).toBe('https://idp/logout?client_id=x');
    const req = requestFor(1);
    expect([req.method, new URL(req.url).pathname, req.headers.get('X-Pacto-CSRF')]).toEqual(['POST', '/auth/logout', 'tok2']);
    // No logout page, a body that is not JSON, a refusal, and no CSRF token to send.
    mockFetch.mockReset();
    mockFetch.mockImplementation((req: Request) => Promise.resolve(
      new URL(req.url).pathname === '/api/session' ? jsonResponse({ self: { agent: false, teams: [] }, mode: 'shared', login: true, signedIn: false })
        : new Response('', { status: 200 })));
    expect(await api.signOut()).toBe('');
    expect(requestFor(1).headers.get('X-Pacto-CSRF')).toBeNull();
    mockFetch.mockReset();
    mockFetch.mockImplementation((req: Request) => Promise.resolve(
      new URL(req.url).pathname === '/api/session' ? jsonResponse({ csrf: '' }) : new Response('', { status: 403, statusText: 'Forbidden' })));
    await expect(api.signOut()).rejects.toMatchObject({ status: 403, message: 'Forbidden' });
  });
});

describe('a request the schema refused (cold test 6, B4)', () => {
  it('names the field it failed on, never a bare "validation failed"', async () => {
    mockFetch.mockImplementation(async (r: Request) => (new URL(r.url).pathname === '/api/me' ? jsonResponse({}) : jsonResponse({ title: 'Unprocessable Entity', detail: 'validation failed', errors: [{ location: 'body.refs', message: 'expected array length >= 1' }] }, 422)));
    await expect(api.blockPreviewDiscard([])).rejects.toThrow('Pacto refused the request at refs: expected array length >= 1');
  });
});
