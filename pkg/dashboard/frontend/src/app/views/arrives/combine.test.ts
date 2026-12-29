import { describe, it, expect, beforeEach } from 'vitest';
import { addNode, connect, combineOf, readCombined, keepCombined, type Canvas, type AttachPair, type CEdge } from './canvas.ts';
import type { Off } from '../../data/api/offerings.ts';

// Combine blocks (maintainer, 2026-12-17): the blocks a person selected become the inputs of one new block teams request,
// which the server plans as one change.
const PAIRS: AttachPair[] = [{ attachable: 'backup', target: 'postgresql', input: 'backupBucket', hint: true }];
const off = (n: string, tune: string[] = []): Off => ({
  n, key: `svc:${n}`, v: '1.0.0', prov: 'declared', pub: 'platform', src: '', xrd: true, fixed: [], life: '', consumers: 0, hidden: 0, requestable: true,
  tune: tune.map((k) => ({ k, kind: 'any' as const, p: { path: k, type: 'string', tier: 'tunable' } as never })),
  snippet: { yaml: '', ref: `oci://reg.io/acme/${n}:1.0.0`, digest: 'sha256:d', entries: { dependency: { name: n, ref: `oci://reg.io/acme/${n}`, compatibility: '^1.0.0', required: true }, configurations: [{ name: n, ref: `oci://reg.io/acme/${n}:1.0.0@sha256:d`, configuration: 'provisioning', required: true }] } },
}) as unknown as Off;
const OFFS = [off('postgresql', ['size', 'backupBucket']), off('bucket', ['class']), off('backup', ['schedule']), off('oidc-auth', ['identityProvider'])];
const edge = (r: CEdge | { why: string }) => { if ('why' in r) throw new Error(r.why); return r; };

// shop claims a database that keeps its backups in a bucket, a backup attached to it and a login; the selection is
// the database, the bucket and the backup (and shop itself, which is no block to combine)
function shop(): { c: Canvas; ids: string[] } {
  const c: Canvas = { env: 'dev', scope: 'shop', nodes: [], edges: [] };
  const s = addNode(c, { kind: 'service', name: 'shop', start: { k: 'existing' }, pub: true });
  const db = addNode(c, { kind: 'offering', name: 'shop-db', offering: 'postgresql', values: { size: 'm', backupBucket: 'shop-store' }, pub: true });
  const st = addNode(c, { kind: 'offering', name: 'shop-store', offering: 'bucket', values: {} });
  const bk = addNode(c, { kind: 'offering', name: 'nightly', offering: 'backup', values: { schedule: '0 2 * * *' } });
  const login = addNode(c, { kind: 'offering', name: 'login', offering: 'oidc-auth', values: {} });
  for (const n of [db, st, login]) edge(connect(c, s.id, n.id, PAIRS));
  edge(connect(c, bk.id, db.id, PAIRS));
  return { c, ids: [s.id, db.id, st.id, bk.id] };
}

describe('combine blocks into one offering', () => {
  beforeEach(() => sessionStorage.clear());

  it('writes each selected block as drawn, its dependencies and the attachments between selected blocks, and names no relation', () => {
    const { c, ids } = shop();
    const x = combineOf(c, ids, OFFS);
    expect(x.blocks).toEqual(['shop-db · postgresql', 'shop-store · bucket', 'nightly · backup']);
    const add = x.edit.add_configuration_refs as { name: string; values?: Record<string, unknown> }[];
    expect(add.map((a) => a.name)).toEqual(['shop-db', 'shop-store', 'nightly']);
    expect(add[0].values).toMatchObject({ size: 'm', backupBucket: 'shop-store' });
    expect(x.edit.attach).toEqual([{ attachable: 'nightly', target: 'shop-db' }]);
    expect(JSON.stringify(x)).not.toMatch(/ uses /);
  });

  it('declares where the service runs for a block that sends through a gateway, with the hosts typed, and computes no address', () => {
    const c: Canvas = { env: 'dev', scope: 'shop', nodes: [], edges: [] };
    const web = addNode(c, { kind: 'offering', name: 'web', offering: 'http-route', values: { gateway: 'edge' }, hosts: { prod: 'shop.acme.io' } });
    const st = addNode(c, { kind: 'offering', name: 'store', offering: 'bucket', values: {} });
    const x = combineOf(c, [web.id, st.id], OFFS, ['dev', 'prod']);
    expect(x.edit.add_environments).toEqual([{ name: 'dev', file: 'environments/dev.yaml' }, { name: 'prod', file: 'environments/prod.yaml' }]);
    expect(x.edit.set_environment_values).toEqual([{ environment: 'prod', configuration: 'web', values: { host: 'shop.acme.io' } }]);
    expect((x.edit.add_configuration_refs as { values?: Record<string, unknown> }[])[0].values).toEqual({ gateway: 'edge' });
    expect(combineOf(c, [st.id], OFFS, ['dev']).edit.add_environments, 'no block through a gateway: nothing to declare').toBeUndefined();
  });

  it('keeps the selection for the flow in this tab', () => {
    const { c, ids } = shop();
    expect(readCombined()).toBeNull();
    keepCombined({ from: 'shop', name: 'shop-blocks', owner: 'payments', domain: '', ...combineOf(c, ids, OFFS) });
    expect(readCombined()).toMatchObject({ from: 'shop', name: 'shop-blocks', owner: 'payments' });
    sessionStorage.setItem('pacto-combine', '{not json');
    expect(readCombined()).toBeNull();
  });
});
