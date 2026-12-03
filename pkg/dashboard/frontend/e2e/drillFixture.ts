// #600 P13: the attention items of the problem-drill stories the demo fleet raises none
// of: a dependency outside its accepted range, an unreachable cluster and an external
// system failing its health check. Each names a real demo entity, so the drill reads its
// real detail. Pass to `page.addInitScript`; it wraps whatever already wraps
// `window.__pactoServe` (the scale fixture), so it may be installed after it.
export function installDrillFixture(): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null, headers?: Record<string, string>) => Promise<ServeResult>;
  const ITEMS = [
    { entity: { kind: 'service', key: 'api-gateway', label: 'api-gateway', href: '/fleet/services/api-gateway', status: 'Warning' },
      service: 'api-gateway', label: 'api-gateway depends on payments-service', severity: 'warning', code: 'DEPENDENCY_RANGE_UNSATISFIED',
      category: 'out-of-range', summary: 'Dependency version is outside the accepted range',
      reason: 'api-gateway accepts payments-service ^1.0.0, but the fleet holds payments-service 2.0.0',
      nextStep: "Ship a version of payments-service inside the range, or widen the range in api-gateway's contract",
      nextAction: { verb: 'edit-contract', cli: 'pacto ci' } },
    { entity: { kind: 'source', key: 'edge-cluster', label: 'edge-cluster', href: '/fleet/sources/edge-cluster', status: 'Unknown' },
      label: 'edge-cluster is unreachable', severity: 'warning', code: 'SOURCE_UNAVAILABLE', category: 'cluster',
      summary: 'Cluster unreachable', reason: 'Pacto cannot reach edge-cluster, so what it reports counts as unknown' },
    { entity: { kind: 'external', key: 'stripe', label: 'stripe', href: '/fleet/externals/stripe', status: 'Warning' },
      label: 'stripe fails its health check', severity: 'warning', code: 'HEALTH_FAILING', category: 'health',
      summary: 'External system failing its health check', reason: 'egress to stripe fails: 12% of calls time out' },
  ];
  const matches = (q: URLSearchParams, it: (typeof ITEMS)[number]) =>
    (!q.get('category') || q.get('category') === it.category) && (!q.get('kind') || q.get('kind') === it.entity.kind) && (!q.get('key') || q.get('key') === it.entity.key);
  const wrap = (inner: Serve): Serve => async (method, path, body, headers) => {
    const res = await inner(method, path, body, headers);
    const [route, query = ''] = path.split('?');
    if (route !== '/api/fleet/attention' || res.status !== 200) return res;
    const doc = JSON.parse(res.body);
    const add = ITEMS.filter((it) => matches(new URLSearchParams(query), it));
    doc.items = [...add, ...(doc.items ?? [])];
    doc.total = Number(doc.total ?? 0) + add.length;
    if (doc.severities) doc.severities.warnings = Number(doc.severities.warnings ?? 0) + add.length;
    return { ...res, body: JSON.stringify(doc) };
  };
  const prev = Object.getOwnPropertyDescriptor(window, '__pactoServe');
  let real: Serve | null = null;
  let last: Serve | null = null;
  let wrapped: Serve | null = null;
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() {
      const inner = (prev?.get ? prev.get.call(window) : real) as Serve | null;
      if (inner && inner !== last) { last = inner; wrapped = wrap(inner); }
      return inner ? wrapped : undefined;
    },
    set(v: Serve) { if (prev?.set) prev.set.call(window, v); else real = v; },
  });
}
