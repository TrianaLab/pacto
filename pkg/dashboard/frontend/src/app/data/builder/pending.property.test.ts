// R9-09 (RC03): one pending read. Every proposal the one write path files that waits for someone, whichever registered
// operation filed it, is listed by the one drafts read (data/api/drafts.ts readDrafts) on the object the write named: in
// its Pending drafts, Build's, the catalog's Waiting for review, the person's Waiting, and never offered again.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { WRITE, write, resetPending, pendingAll, type WriteOp } from '../write.ts';
import { readDrafts, draftAsked, draftNeeds, isFiled, filedRows } from '../api/drafts.ts';
import { pendingAt, localAt } from './drafts.ts';
import { catalogParts } from './catalog.ts';
import { session } from '../../../lib/session.svelte.ts';
import * as store from '../draftStore.ts';
import { cfRepick, cfNew, cfSource } from '../api/arrives.ts';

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

// R9-10 (RC46): a draft is keyed to its source, and every page's pending count is the rows it lists
describe('R9-10: drafts keyed to their source; one pending count (RC46)', () => {
  it.each(Object.keys(store.DRAFT_KINDS))('a %s draft saved from another source is a new draft: no ask, no proposal of the old one', (kind) => {
    store.save(kind, 'x', { name: 'x', scope: 'orders', v: 1 }, { rev: 'r1' }, undefined, 'run:postgresql');
    store.asked(kind, 'x'); store.link(kind, 'x', 'p1');
    const r = store.save(kind, 'x', { name: 'x', scope: 'orders', v: 2 }, { rev: 'r1' }, undefined, 'run:redis');
    expect([r.asked, r.proposal, r.source]).toEqual([null, undefined, 'run:redis']);
    // the same source keeps what it was
    store.asked(kind, 'x');
    expect(store.save(kind, 'x', { name: 'x', scope: 'orders', v: 3 }, { rev: 'r1' }, undefined, 'run:redis').asked).not.toBeNull();
  });
  it('a create flow picked from another source keeps nothing its old source set', () => {
    const pg = { src: 'run', id: 'postgresql', title: 'postgresql', says: '', tag: '', start: {}, params: [] } as const;
    const redis = { ...pg, id: 'redis', title: 'redis' };
    const d = { ...cfNew('offer'), pick: pg, name: 'postgresql', version: '1.1.1', adapters: { '': 'cloudnativepg' }, adapterValues: { size: '"10Gi"' }, avail: ['prod'], owner: 'payments' } as never;
    const r = cfRepick(d, redis as never);
    expect(r.was).toBe(d);
    expect(r.d).toMatchObject({ pick: redis, name: 'redis', version: cfNew('offer').version, owner: 'payments' });
    expect([r.d.adapters, r.d.adapterValues, r.d.avail]).toEqual([undefined, undefined, undefined]);
    expect(cfSource(r.d)).toBe('run:redis');
    expect(cfRepick(r.d, redis as never).was).toBeNull();
  });
  it('every page\'s count is the rows it lists, the in-progress offer draft and the elsewhere list reach every draft', () => {
    localStorage.clear();
    store.save('wizard', 'offer', { goal: 'offer', name: '' }, { rev: '' }, undefined, '');
    store.save('canvas', 'cv1', { scope: 'orders', by: 'alice@example.com', nodes: [{ kind: 'service', name: 'orders', pub: true }] }, { rev: 'orders@1' });
    const l = { drafts: [{ id: 'd1', kind: 'offering', name: 'queue', author: 'bob' }, { id: 'd2', kind: 'settings', name: 'settings', author: 'bob' }, { id: 'd3', kind: 'service', name: 'orders', author: 'bob' }] } as never;
    const where = [{ build: true }, { page: '#/settings' }, { kind: 'service', name: 'orders' }];
    const seen = new Set<string>();
    for (const w of where) {
      const local = localAt(w, 'alice@example.com');
      const at = pendingAt(l, w, local, 'alice@example.com')!;
      expect(at.total, JSON.stringify(w)).toBe(at.rows.length + local.length);
      expect(at.all).toBe(5);
      expect(at.total + at.elsewhere.length, JSON.stringify(w)).toBe(at.all);
      for (const r of at.rows) seen.add(r.id); for (const x of local) seen.add(x.key);
    }
    expect(seen.size).toBe(5);
    // Build lists the in-progress offer draft, named or not
    expect(localAt({ build: true }, 'alice@example.com').map((x) => x.key)).toContain('wizard:offer');
  });
});

// R9-25 (RC67): a create flow's step names and its Found tab read what each kind builds from
import { cfSteps, cfFoundWhere } from '../api/arrives.ts';
describe('R9-25: wizard labels read the kind they build (RC67)', () => {
  it('each step is named by its heading\'s question for that kind, and Found says where it looked', () => {
    expect(cfSteps('golden-path')[2]).toBe('Who owns it');
    expect(cfSteps('golden-path')[1]).toBe('Version');
    expect(cfSteps('offer')[2]).toBe('Where and who');
    expect(cfFoundWhere('golden-path')).not.toMatch(/cluster/);
    expect(cfFoundWhere('offer')).toMatch(/cluster/);
  });
});

describe('R9-09: a proposal leaves every list once its object publishes or it is withdrawn (RC03)', () => {
  it('an accepted offering drafted, then published by the one write path, is no longer pending anywhere', async () => {
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, asOf: '' } as never);
    const acc = vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ draft: true, tag: 'draft-1', published: 'reg/rds-postgres@sha256:1' } as never);
    await write('fleetDeclareAccept', { serviceKey: 'service:rds-postgres', name: 'rds-postgres', offeringAcceptance: {}, intentDigest: 'd', mode: 'draft' } as never);
    expect(pendingAt(await readDrafts(), { kind: 'offering', name: 'rds-postgres' })?.total).toBe(1);
    // withdrawn (or signed): nothing waits, and the read shows it
    acc.mockResolvedValue({} as never);
    await write('fleetDeclareAccept', { serviceKey: 'service:rds-postgres', name: 'rds-postgres', offeringAcceptance: {}, intentDigest: 'd', mode: 'withdraw' } as never);
    expect(pendingAt(await readDrafts(), { kind: 'offering', name: 'rds-postgres' })?.total).toBe(0);
  });
});

// R11-07 (RC46): the builder's Add list and Build's catalog count what waits for review through the one rule (waitingRows):
// a found offering a proposal waits on is one waiting row in both, never 1 in the palette beside 2 on Offerings
import { waitingRows } from './catalog.ts';
import { paletteOf } from '../../views/arrives/canvas.ts';
describe('one waiting-for-review count (R11-07)', () => {
  it('palette and catalog agree on every waiting proposal', () => {
    const offs = [{ n: 'postgresql', prov: 'declared' }, { n: 'rds-postgres', prov: 'inferred' }] as never[];
    const wait = new Map([['rds-postgres', 'waits for team platform to review it'], ['llm-model', 'waits for your review'], ['postgresql', 'waits for your review']]);
    const pal = paletteOf(offs, [], wait).filter((p) => p.group === 'Waiting for review').map((p) => p.label);
    const parts = catalogParts({ offerings: offs, golden: [], offTotal: 2 } as never, { drafts: [...wait].map(([name]) => ({ kind: 'offering', name })) } as never)!;
    expect(pal.sort()).toEqual(parts.pending.rows.map((r) => r.n).sort());
    expect(pal.sort()).toEqual(waitingRows(wait, offs).map((r) => r.n).sort());
    expect(paletteOf(offs, [], wait).filter((p) => p.label === 'rds-postgres')).toHaveLength(1);
  });
});
