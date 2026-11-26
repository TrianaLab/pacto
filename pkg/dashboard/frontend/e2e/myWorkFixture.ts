// My work's decisions (#600 P15): one held promote of payments-service to production that
// the team named by window.__mwTeam may answer, and the decision it records. The demo's
// own delivery story holds nothing until it is played, so the inbox gets this one change.
// Pass to `page.addInitScript`; it wraps whatever already wraps `window.__pactoServe`.
export function installMyWorkFixture(): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null, headers?: Record<string, string>) => Promise<ServeResult>;
  const w = window as unknown as { __mwTeam?: string; __mwDecided?: string };
  const HELD = {
    namespace: 'payments', name: 'promote-payments-service-2-0-1', stage: 'production', type: 'promote', phase: 'Held',
    service: 'payments-service', from: '2.0.0', to: '2.0.1', fromVersion: '2.0.0', toVersion: '2.0.1',
    question: 'Approve payments-service 2.0.1 to production? It reaches 2 consumers.', decision: 'approve', consumers: ['api-gateway', 'orders-service'],
  };
  const json = (status: number, doc: unknown): ServeResult => ({ status, body: JSON.stringify(doc), contentType: 'application/json' });
  const wrap = (inner: Serve): Serve => async (method, path, body, headers) => {
    const route = path.split('?')[0];
    if (method === 'POST' && route === `/api/delivery/operations/${HELD.namespace}/${HELD.name}/decision`) {
      w.__mwDecided = body ?? '';
      return json(201, { approval: 'op-413', signing: 'recorder' });
    }
    const res = await inner(method, path, body, headers);
    if (route !== '/api/delivery/inbox' || res.status !== 200 || w.__mwDecided) return res;
    const doc = JSON.parse(res.body);
    doc.held = [{ ...HELD, owners: [w.__mwTeam ?? 'payments-team'] }, ...(doc.held ?? [])];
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
