import { describe, it, expect, beforeEach } from 'vitest';
import { addNode, connect, changesOf, combinedCanvas, combinedWords, renamedCanvas, readCombined, keepCombined, COMBINE_HREF, type Canvas, type AttachPair, type CEdge } from './canvas.ts';
import type { Off } from '../../data/api/offerings.ts';

// Combine blocks (maintainer, 2026-12-17): the blocks a person selected become the draft of one new block teams request.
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

describe('combine blocks into one building block', () => {
  beforeEach(() => sessionStorage.clear());

  it('makes a new service that claims a copy of each selected block, with its values and the attachments between them', () => {
    const { c, ids } = shop();
    const cc = combinedCanvas(c, ids, 'shop-blocks', 'payments', 'payments');
    const svc = cc.nodes.find((n) => n.kind === 'service')!;
    expect(svc).toMatchObject({ name: 'shop-blocks', owner: 'payments', domain: 'payments', start: { k: 'scratch' } });
    expect(cc.nodes.filter((n) => n.kind === 'offering').map((n) => n.name)).toEqual(['shop-db', 'shop-store', 'nightly']);
    expect(cc.nodes.every((n) => !n.pub)).toBe(true);
    expect(cc.edges.filter((e) => e.kind === 'claim').every((e) => e.from === svc.id)).toBe(true);
    expect(cc.edges.filter((e) => e.kind === 'attach')).toHaveLength(1);
    // the copies are the canvas's own: editing one never edits the service the blocks came from
    cc.nodes[1].values!.size = 'l';
    expect(c.nodes.find((n) => n.name === 'shop-db')!.values!.size).toBe('m');
  });

  it('plans a create, then an edit that adds each block, and the kernel reads the needs from the values', () => {
    const { c, ids } = shop();
    const { now, later } = changesOf(combinedCanvas(c, ids, 'shop-blocks', 'payments'), OFFS, {});
    expect(now).toEqual([expect.objectContaining({ kind: 'service', name: 'shop-blocks', owner: 'payments', start: { scratch: { interfaces: [] } } })]);
    const add = (later[0].edit as { add_configuration_refs: { name: string; values?: Record<string, unknown> }[] }).add_configuration_refs;
    expect(add.map((x) => x.name)).toEqual(['shop-db', 'shop-store', 'nightly']);
    expect(add[0].values).toMatchObject({ size: 'm', backupBucket: 'shop-store' });
  });

  it('says what the block is made of: each block, what one uses of another, its defaults and what teams fill', () => {
    const { c, ids } = shop();
    const w = combinedWords(combinedCanvas(c, ids, 'shop-blocks', 'payments'), OFFS);
    expect(w.blocks).toEqual(['shop-db · postgresql', 'shop-store · bucket', 'nightly · backup']);
    expect(w.uses).toEqual(['shop-db uses shop-store', 'nightly attaches to shop-db']);
    expect(w.defaults).toBe(3);
    expect(w.open).toBe(1); // the bucket's class
  });

  it('renames the new block alone, and keeps the selection for the flow in this tab', () => {
    const { c, ids } = shop();
    const cc = renamedCanvas(combinedCanvas(c, ids, 'shop-blocks', 'payments'), 'monitoring');
    expect(cc.scope).toBe('monitoring');
    expect(cc.nodes.map((n) => n.name)).toEqual(['monitoring', 'shop-db', 'shop-store', 'nightly']);
    expect(readCombined()).toBeNull();
    keepCombined('shop', cc);
    expect(readCombined()).toMatchObject({ from: 'shop', canvas: { scope: 'monitoring' } });
    sessionStorage.setItem('pacto-combine', '{not json');
    expect(readCombined()).toBeNull();
    expect(COMBINE_HREF).toBe('#/build/new?goal=offer&step=1&tab=combined');
  });
});
