// R9-09 (RC03): one pending read. Every proposal the one write path files that waits for someone, whichever registered
// operation filed it, is listed by the one drafts read (data/api/drafts.ts readDrafts) on the object the write named: in
// its Pending drafts, Build's, the catalog's Waiting for review, the person's Waiting, and never offered again.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { WRITE, write, resetPending, pendingAll, type WriteOp } from '../write.ts';
import { readDrafts, draftAsked, draftNeeds, isFiled, filedRows } from '../api/drafts.ts';
import { pendingAt } from './drafts.ts';
import { catalogParts } from './catalog.ts';
import { session } from '../../../lib/session.svelte.ts';

const cat = (n: string, kind: 'offering' | 'golden-path') => ({
  offerings: kind === 'offering' ? [{ n, key: `service:${n}`, v: '', prov: 'inferred', pub: '', src: '', xrd: false }] : [], offTotal: 0, inferredOff: 1,
  golden: kind === 'golden-path' ? [{ n, key: `template:${n}`, v: '', prov: 'inferred', pub: '', sig: '', created: 0 }] : [],
}) as never;

beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); session.data = { mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; });

describe('R9-09: a sent proposal is listed everywhere pending (RC03)', () => {
  // every registered write: whatever it filed as waiting (no draft the server lists, no decision Delivery lists) is a row
  it.each(Object.keys(WRITE) as WriteOp[])('a proposal %s files is a row of the one drafts read on its object', (op) => {
    // the registry entry the write path files for a change that waits (write.ts put), as op names it
    const filed = [{ id: `${op}:1:0`, op, kind: 'offering', name: 'rds-postgres', keys: ['offering:rds-postgres'], at: Date.now(), state: 'waits' as const, who: 'team platform' }];
    const l = { drafts: [...filedRows({ drafts: [] } as never, 'alice@example.com', filed)] } as never;
    const at = pendingAt(l, { kind: 'offering', name: 'rds-postgres' });
    expect(at?.total, op).toBe(1);
    expect(isFiled(at!.rows[0])).toBe(true);
    expect(catalogParts(cat('rds-postgres', 'offering'), l)!.found.rows, op).toEqual([]);
    // a draft the server lists (an ask's id) or a decision Delivery lists (an operation) is never filed twice
    expect(filedRows({ drafts: [] } as never, 'a', [{ ...filed[0], draft: 'd9' }])).toEqual([]);
    expect(filedRows({ drafts: [] } as never, 'a', [{ ...filed[0], oper: 'ns/op' }])).toEqual([]);
  });

  it('an accepted offering saved as a draft is pending in every list and never offered again', async () => {
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, asOf: '' } as never);
    vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ draft: true, tag: 'draft-1', published: 'reg/rds-postgres@sha256:1' } as never);
    const w = await write('fleetDeclareAccept', { serviceKey: 'service:rds-postgres', name: 'rds-postgres', offeringAcceptance: {}, intentDigest: 'd', mode: 'draft' } as never);
    expect(w.pending?.state).toBe('waits');
    const l = await readDrafts();
    const at = pendingAt(l, { kind: 'offering', name: 'rds-postgres' });
    expect(at?.total).toBe(1);
    expect(pendingAt(l, { build: true })?.rows.some((d) => d.name === 'rds-postgres')).toBe(true);
    const parts = catalogParts(cat('rds-postgres', 'offering'), l)!;
    expect(parts.pending.rows.map((r) => r.n)).toEqual(['rds-postgres']);
    expect(parts.found.rows).toEqual([]);
    // the person's Waiting lists it; nobody's Needs you does (the person never decides their own proposal)
    expect(draftAsked(l, 'alice@example.com').map((r) => r.title)).toHaveLength(1);
    expect(draftNeeds(l)).toEqual([]);
    expect(isFiled(at!.rows[0])).toBe(true);
  });

  it('a golden path proposed waits in the catalog and leaves Found', async () => {
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd1', kind: 'golden-path', name: 'springboot-service', author: 'alice@example.com', notPublishable: 'you planned it yourself' }], hidden: 0, asOf: '' } as never);
    const parts = catalogParts(cat('springboot-service', 'golden-path'), await readDrafts())!;
    expect(parts.pendingGp.rows.map((r) => r.n)).toEqual(['springboot-service']);
    expect(parts.foundGp.rows).toEqual([]);
  });

  it('a row the server lists itself is never added twice', async () => {
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd2', kind: 'offering', name: 'queue', author: 'alice@example.com' }], hidden: 0, asOf: '' } as never);
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'd2', kind: 'offering', name: 'queue' } as never);
    await write('blockDraftAsk', { kind: 'offering', name: 'queue' } as never).catch(() => null);
    expect(pendingAll().some((p) => p.state === 'waits')).toBe(true);
    const l = await readDrafts();
    expect((l?.drafts ?? []).filter((d) => d.name === 'queue')).toHaveLength(1);
  });
});
