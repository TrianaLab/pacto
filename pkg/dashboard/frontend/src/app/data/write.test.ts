// M1 (unified audit round 3, RC03 and RC51): the one write path. The registry is checked against lib/api.ts itself, so a new
// POST cannot skip it; every registered operation is driven once and must register pending, read back and emit onWritten;
// and no file but data/write.ts calls a write operation.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { session } from '../../lib/session.svelte.ts';
afterEach(() => { session.data = null; });
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { api } from '../../lib/api.ts';
import { WRITE, READ_ONLY, previewGone, write, send, said, pendingOf, pendingAll, onWritten, resetPending, reconcile, NOT_CONFIRMED, type WriteOp } from './write.ts';

const SRC = join(__dirname, '..', '..');
const apiSrc = readFileSync(join(SRC, 'lib', 'api.ts'), 'utf8');
// every member of `export const api = { ... }` with the HTTP methods its body calls
function apiMembers(): Map<string, string> {
  const body = apiSrc.slice(apiSrc.indexOf('export const api = {'));
  const out = new Map<string, string>();
  const re = /^ {2}(\w+): /gm;
  const marks = [...body.matchAll(re)];
  marks.forEach((m, i) => {
    const chunk = body.slice(m.index!, marks[i + 1]?.index ?? body.length);
    const write = /client\.(POST|PUT|PATCH|DELETE)\(|method: '(POST|PUT|PATCH|DELETE)'/.exec(chunk);
    out.set(m[1], write ? (write[1] ?? write[2]) : 'GET');
  });
  return out;
}
const WRITES = Object.keys(WRITE) as WriteOp[];

// one call of each registered operation, with an answer that changes something (a fixture a new operation must add)
const FIXTURE: Record<WriteOp, { args: unknown[]; result: unknown }> = {
  blockPublish: { args: [{ kind: 'offering', name: 'queue', intentDigest: 'sha256:1' }], result: { ref: 'reg/queue:1.0.0', draft: false } },
  blockPublishSet: { args: [{ changes: [{ kind: 'service', name: 'orders', intentDigest: 'd' }] }], result: { changeSet: 'c', steps: [{ kind: 'service', name: 'orders', ref: 'reg/orders:1.1.0', status: 'published' }] } },
  blockPreview: { args: [{ changes: [] }], result: { environment: 'pv-1' } },
  blockPreviewDiscard: { args: [['reg/orders:1.1.0-preview.ab1@sha256:9']], result: { changeSet: 'c', steps: [{ kind: 'service', name: 'orders', ref: 'reg/orders:1.1.0', status: 'published' }] } },
  blockPreviewExtend: { args: [['reg/orders:1.1.0-preview.ab1@sha256:9'], 120], result: { expires: '2026-12-01T19:15:00Z', steps: [{ kind: 'service', name: 'orders', ref: 'reg/orders:1.1.0-preview.ab1.1', status: 'published' }] } },
  blockDraftPublish: { args: ['d1'], result: { id: 'd1', state: 'published', ref: 'reg/queue:1.0.0' } },
  blockDraftAsk: { args: [{ kind: 'offering', name: 'queue' }], result: { id: 'd2', kind: 'offering', name: 'queue' } },
  blockDraftWithdraw: { args: ['d3'], result: { id: 'd3', state: 'withdrawn' } },
  fleetAcceptExecute: { args: [{ serviceKey: 'service:orders', intentDigest: 'd', mode: 'sign' }], result: { record: 'reg/orders:1.2.0' } },
  fleetDeclareAccept: { args: [{ serviceKey: 'service:orders', intentDigest: 'd', mode: 'sign' }], result: { published: 'reg/orders:0.1.0' } },
  fleetCreateServiceAccept: { args: [{ name: 'refunds', intentDigest: 'd' }], result: { published: 'reg/refunds:0.1.0' } },
  deliveryPropose: { args: [{ namespace: 'shop', stage: 'prod', service: 'orders', type: 'restore', restore: { configuration: 'db' } }], result: { operation: { metadata: { name: 'op1' }, status: { phase: 'Held', plan: { floor: { owners: ['commerce'] } } } } } },
  deliveryDecide: { args: ['shop', 'op1', 'approve'], result: {} },
  deliveryCancel: { args: ['shop', 'op1'], result: {} },
  deliveryLadderConfirm: { args: ['sha256:p'], result: {} },
  fleetClusterApprove: { args: ['uid-1', 'sha256:k', 'eu-prod'], result: {} },
};

// the reads every view uses answer that the change shows
function readsShowIt() {
  vi.spyOn(api, 'blockList').mockImplementation(async (q) => ({ blocks: [{ name: (q as { q?: string }).q ?? 'x', ref: (q as { q?: string }).q === 'orders' ? 'reg/orders:1.1.0' : 'reg/queue:1.0.0' }] }) as never);
  vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { label: 'orders 1.2.0', key: 'orders@1.2.0' } } } as never);
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd2', kind: 'offering', name: 'queue' }] } as never);
  vi.spyOn(api, 'blockPreviewState').mockResolvedValue({ expires: '2026-12-01T19:15:00Z' } as never);
  vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { status: { phase: 'Concluded', approvals: [{}] } } } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({} as never);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({} as never);
  vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'orders', exception: { id: 'CVE-1', until: '2027-01-10', signer: 'a' } }] } as never);
}
// the reads every view uses answer that the change does NOT show (yet): what each op's read-back must say not visible to
// (P1: no branch of a read-back answers true without reading). per op: what differs from the default
function readsHideIt(op: WriteOp) {
  vi.spyOn(api, 'blockList').mockImplementation(async (q) => ({ blocks: [{ name: (q as { q?: string }).q ?? 'x', ref: 'reg/old:0.0.1' }] }) as never);
  vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { label: 'orders 0.0.1', key: 'orders@0.0.1' } } } as never);
  // an ask is not listed yet; a draft published or withdrawn is still listed
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: op === 'blockDraftAsk' ? [] : [{ id: 'd1', kind: 'offering', name: 'queue' }, { id: 'd3', kind: 'offering', name: 'queue' }] } as never);
  vi.spyOn(api, 'blockPreviewState').mockRejectedValue(new Error('not there'));
  // a proposed operation is not there yet; one decided or cancelled still waits
  if (op === 'deliveryPropose') vi.spyOn(api, 'deliveryOperation').mockRejectedValue(new Error('not there'));
  else vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { status: { phase: 'Held', approvals: [] } } } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockRejectedValue(new Error('not read'));
  vi.spyOn(api, 'fleetClusters').mockRejectedValue(new Error('not read'));
  vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [] } as never);
}

describe('the one write path (M1, RC03 RC51)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); });

  it('every POST, PUT, PATCH and DELETE of lib/api.ts is a registered write or a named read-only call', () => {
    const ro = new Set<string>(READ_ONLY);
    const missing = [...apiMembers()].filter(([n, m]) => m !== 'GET' && !(n in WRITE) && !ro.has(n)).map(([n]) => n);
    expect(missing, 'add each to WRITE (with obj, readBack and pending) or to READ_ONLY in data/write.ts').toEqual([]);
    // and nothing registered is a GET or a name lib/api.ts lacks
    const m = apiMembers();
    expect(WRITES.filter((n) => m.get(n) === 'GET' || !m.has(n))).toEqual([]);
    expect([...ro].filter((n) => !m.has(n))).toEqual([]);
  });

  it('every registered write names its object, reads itself back and projects what stays pending, with a fixture', () => {
    for (const op of WRITES) {
      const s = WRITE[op] as { obj?: unknown; readBack?: unknown; pending?: unknown };
      expect([op, typeof s.obj, typeof s.readBack, typeof s.pending]).toEqual([op, 'function', 'function', 'function']);
      expect(FIXTURE[op], `${op} needs a FIXTURE in write.test.ts`).toBeTruthy();
    }
  });

  it.each(WRITES)('%s registers pending while it is sent, reads back, then emits onWritten with its object', async (op) => {
    readsShowIt();
    const f = FIXTURE[op];
    let during: number | null = null;
    (vi.spyOn as (o: object, k: string) => { mockImplementation: (f: () => unknown) => void })(api, op).mockImplementation((async () => { during = pendingAll().filter((p) => p.op === op && p.state === 'sending').length; return f.result; }));
    const heard = vi.fn();
    const off = onWritten(heard);
    const out = await (write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...f.args);
    off();
    expect(during).toBe(1);
    expect(out.obj.name).toBeTruthy();
    expect(out.obj.keys.length).toBeGreaterThan(0);
    expect(heard).toHaveBeenCalledWith(op, out.obj, f.result);
    // nothing is left 'sending'; what stays pending says who must accept it
    expect(pendingAll().filter((p) => p.state === 'sending')).toEqual([]);
    for (const p of pendingAll()) if (p.state === 'waits') expect(p.who).toBeTruthy();
    // R10-33 (RC03): a change that waits for another team keeps what was sent with its entry, across a reload (the stored
    // list), so every view overlays the proposed values on the published state, never a banner about marks that are gone
    const stored = JSON.parse(localStorage.getItem('pacto.pending') || '[]') as { state: string; oper?: string; body?: unknown }[];
    for (const p of stored) if (p.state === 'waits' && !p.oper) expect(p.body, `${op}: the waiting change is kept with its entry`).toEqual(JSON.parse(JSON.stringify(f.args[0])));
  });

  // P1 (R4-01, RC03): for every registered operation, a store that does not show the change yet is never read as visible:
  // no read-back answers true without reading (the acceptVulnerability short-circuit was such a branch)
  it.each(WRITES)('P1 %s: the change not shown where every view reads is never said visible', async (op) => {
    readsHideIt(op);
    const f = FIXTURE[op];
    (vi.spyOn as (o: object, k: string) => { mockResolvedValue: (v: unknown) => void })(api, op).mockResolvedValue(f.result);
    vi.useFakeTimers();
    try {
      const w = (write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...f.args);
      await vi.runAllTimersAsync();
      const out = await w;
      expect(out.visible, `${op} read back as visible while no read shows it`).toBe(false);
      // and send never lets a caller say done: it throws NotConfirmed unless someone named must accept it
      if (!out.pending?.who) expect(said(out, 'Done')).toBe(NOT_CONFIRMED);
    } finally { vi.useRealTimers(); }
  });

  it('P1: an exception reads back only once the advisory lists it on the service, and a withdrawal once it does not', async () => {
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/orders:1.0.0-accept.cve-1', draft: false } as never);
    const exc = (withdraw = false) => ({ kind: 'service', name: 'orders', intentDigest: 'd', acceptVulnerability: withdraw ? { id: 'CVE-1', reason: 'r', withdraw } : { id: 'CVE-1', until: '2027-01-10', reason: 'r' } });
    vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'orders', exception: { id: 'CVE-1', until: '2027-01-10', signer: 'a' } }] } as never);
    expect((await write('blockPublish', exc() as never)).visible).toBe(true);
    vi.useFakeTimers();
    try {
      const w = write('blockPublish', exc(true) as never);
      await vi.runAllTimersAsync();
      expect((await w).visible).toBe(false);
    } finally { vi.useRealTimers(); }
    vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'orders' }] } as never);
    expect((await write('blockPublish', exc(true) as never)).visible).toBe(true);
  });

  // r13 build-24: an inferred offering's acceptance publishes the offering its repository names; it reads back from the
  // fleet's offering page (declared, serving the published digest), never from the inferred service the key names
  it('P1: a preview discard reads back once its preview state answers not found, never from the service revision', async () => {
    const { ApiError } = await import('../../lib/api.ts');
    vi.spyOn(api, 'blockPreviewDiscard').mockResolvedValue({ changeSet: 'c', steps: [{ kind: 'service', name: 'orders', ref: 'reg/orders:1.1.0-preview.ab12cd.discarded@sha256:1', status: 'published' }] } as never);
    const st = vi.spyOn(api, 'blockPreviewState').mockRejectedValue(new ApiError(404, 'not found'));
    expect((await write('blockPreviewDiscard', ['reg/orders:1.1.0-preview.ab12cd'])).visible).toBe(true);
    expect(st).toHaveBeenCalledWith('preview-ab12cd');
    for (const still of [() => st.mockResolvedValue({ expires: 'x', refs: ['reg/orders:1.1.0-preview.ab12cd'] } as never), () => st.mockRejectedValue(new ApiError(503, 'unreadable'))]) {
      still(); resetPending();
      vi.useFakeTimers();
      try { const w = write('blockPreviewDiscard', ['reg/orders:1.1.0-preview.ab12cd']); await vi.runAllTimersAsync(); expect((await w).visible).toBe(false); } finally { vi.useRealTimers(); }
    }
  });

  it('B7: a decision reads back once the controller records it on the operation, not on the first read after the write', async () => {
    const { opUntil } = await import('./write.ts');
    const op = vi.spyOn(api, 'deliveryOperation').mockResolvedValueOnce({ operation: { status: { phase: 'Held', approvals: [] } } } as never)
      .mockResolvedValue({ operation: { status: { phase: 'Held', approvals: [{}] } } } as never);
    expect(await opUntil('shop', 'op1', (s) => !!s?.approvals?.length, 0)).toBe(true);
    expect(op).toHaveBeenCalledTimes(2);
  });

  it('P1: send throws NotConfirmed for a write that reads back nowhere, so no caller says done', async () => {
    readsHideIt('blockPublish');
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/queue:1.0.0', draft: false } as never);
    vi.useFakeTimers();
    try {
      const w = send('blockPublish', { kind: 'offering', name: 'queue', intentDigest: 'd' } as never).catch((e) => e);
      await vi.runAllTimersAsync();
      expect(((await w) as { code?: string }).code).toBe('NotConfirmed');
      expect(pendingOf('offering:queue').map((p) => p.state)).toEqual(['not visible yet']);
    } finally { vi.useRealTimers(); }
  });

  it('a publish the store does not serve in time is never said visible: it stays pending as not visible yet, across a reload', async () => {
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'queue', ref: 'reg/queue:0.9.0' }] } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/queue:1.0.0', draft: false } as never);
    vi.useFakeTimers();
    const w = write('blockPublish', { kind: 'offering', name: 'queue', intentDigest: 'd' } as never);
    await vi.runAllTimersAsync();
    const out = await w;
    vi.useRealTimers();
    expect(out.visible).toBe(false);
    expect(pendingOf('offering:queue').map((p) => p.state)).toEqual(['not visible yet']);
    expect(JSON.parse(localStorage.getItem('pacto.pending')!)[0].name).toBe('queue');
  });

  it('a draft waits for the owning team, by name, until it leaves the drafts list', async () => {
    // the owner of a kind is the server's (the session's kindOwners, as pkg/dashboard TestSessionKindOwners writes them)
    session.data = { self: { agent: false, teams: [] }, mode: 'local', signedIn: true, user: 'a@example.com', kindOwners: JSON.parse(readFileSync(join(__dirname, '../../../../testdata/kind-owners.json'), 'utf8')).kindOwners } as never;
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd9', kind: 'offering', name: 'queue' }] } as never);
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'd9', kind: 'offering', name: 'queue' } as never);
    const out = await write('blockDraftAsk', { kind: 'offering', name: 'queue' } as never);
    expect(out.pending?.who).toBe('platform');
    expect(pendingOf('draft:d9')).toHaveLength(1);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [] } as never);
    await reconcile(Date.now() + 10_000);
    expect(pendingOf('draft:d9')).toEqual([]);
  });

  it('a restore shows pending on its data box and its service', async () => {
    readsShowIt();
    vi.spyOn(api, 'deliveryPropose').mockResolvedValue(FIXTURE.deliveryPropose.result as never);
    await write('deliveryPropose', FIXTURE.deliveryPropose.args[0] as never);
    expect(pendingOf('databox:orders/db')[0]?.who).toBe('commerce');
    expect(pendingOf('service:orders')).toHaveLength(1);
  });

  it('a refused write leaves nothing pending and throws what the server said', async () => {
    vi.spyOn(api, 'blockPublish').mockRejectedValue(new Error('PlanStale'));
    await expect(write('blockPublish', { kind: 'offering', name: 'q', intentDigest: 'd' } as never)).rejects.toThrow('PlanStale');
    expect(pendingAll()).toEqual([]);
  });
});

// the architecture rule: only data/write.ts calls a write operation of lib/api.ts
function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? (n === 'generated' || n === 'node_modules' ? [] : files(p)) : /\.(ts|svelte)$/.test(n) && !/\.(test|spec|typetest)\.ts$/.test(n) ? [p] : []; });
}
describe('no file but data/write.ts calls a write operation (M1 architecture)', () => {
  it('finds no direct api.<write>( call, ask() of one or dynamic api[...] call outside write.ts', () => {
    const alt = WRITES.join('|');
    const call = new RegExp(`\\bapi\\.(${alt})\\s*\\(|\\bask\\(\\s*'(${alt})'|\\bapi\\[`, 'g');
    const bad: string[] = [];
    for (const f of files(SRC)) {
      const rel = relative(SRC, f);
      if (rel === join('lib', 'api.ts') || rel === join('app', 'data', 'write.ts') || rel === join('app', 'data', 'core.ts')) continue;
      for (const m of readFileSync(f, 'utf8').matchAll(call)) bad.push(`${rel}: ${m[0]}`);
    }
    expect(bad, 'call write(op, ...) from data/write.ts instead').toEqual([]);
  });
});

// P1 detector (R4-01): a success sentence (published, signed by you, accepted, approved) is said only by a file fed by the
// one write path's Outcome: it imports data/write.ts, the block flow or the change flow's resultOf. A file that words a
// write's done state from anything else fails here.
describe('every success sentence is fed by an Outcome (P1 detector)', () => {
  it('no view words a published, signed or accepted done state without the write path', () => {
    const SAID = /publishedSaid\(|signed by you|is published\.`|`Published \$\{|Approved by \$\{/;
    const FED = /data\/write\.ts|\/write\.ts'|blockFlow\.svelte\.ts|changeFlow\.ts/;
    const bad: string[] = [];
    for (const f of files(join(SRC, 'app'))) {
      const t = readFileSync(f, 'utf8'), rel = relative(SRC, f);
      if (rel === join('app', 'kit', 'vocab.ts') || rel === join('app', 'data', 'changeFlow.ts')) continue; // the words themselves
      if (SAID.test(t) && !FED.test(t)) bad.push(rel);
    }
    expect(bad, 'say a write\'s done state from write()\'s Outcome (said, ChangeFlow resultOf), never from the raw answer').toEqual([]);
  });
});

// R5-17 (RC51): for every registered operation, the same request asked again while the first still waits is refused and
// points to the one that waits; once that one resolves, it may be asked again
describe('a duplicate points to the one that waits (R5-17, RC51)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); });
  it.each(WRITES)('%s asked twice while the first waits is refused with AlreadyWaiting', async (op) => {
    readsShowIt();
    const f = FIXTURE[op];
    let release: () => void = () => {};
    (vi.spyOn as (o: object, k: string) => { mockImplementation: (f: () => unknown) => void })(api, op).mockImplementation(() => new Promise((ok) => { release = () => ok(f.result); }));
    const first = (write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...f.args);
    await Promise.resolve();
    await expect((write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...f.args)).rejects.toMatchObject({ code: 'AlreadyWaiting' });
    release();
    await first;
  });
  it('a restore that waits for a person resolves once its record concluded, and may then be asked again', async () => {
    readsShowIt();
    const f = FIXTURE.deliveryPropose;
    vi.spyOn(api, 'deliveryPropose').mockResolvedValue(f.result as never);
    vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { metadata: { name: 'op1' }, status: { phase: 'Held' } } } as never);
    const w = await write('deliveryPropose', ...(f.args as Parameters<typeof api.deliveryPropose>));
    expect(w.pending?.oper).toBe('shop/op1');
    await expect(write('deliveryPropose', ...(f.args as Parameters<typeof api.deliveryPropose>))).rejects.toMatchObject({ code: 'AlreadyWaiting' });
    vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { status: { phase: 'Concluded' } } } as never);
    await reconcile(Date.now() + 10_000);
    expect(pendingOf('service:orders')).toEqual([]);
  });

  it('an accepted offering reads back where the fleet serves its contract at the version it wrote, never as a service named by its inferred key (r13 UC-OFFER-ACCEPT)', async () => {
    const detail = vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { label: 's3-bucket 1.0.0', key: 's3-bucket@sha256:47e8' } } } as never);
    vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ published: 'demo.pacto.local/s3-bucket@sha256:9d7f', tag: '1.0.0', signed: true } as never);
    const w = await write('fleetDeclareAccept', { serviceKey: 'inferred:ghcr.io/acme/x/services@sha256:0b', intentDigest: 'd', mode: 'sign', offeringAcceptance: { version: '1.0.0', owner: 'payments' } });
    expect(w.visible).toBe(true);
    expect(w.obj).toMatchObject({ kind: 'offering', name: 's3-bucket' });
    expect(detail).toHaveBeenCalledWith('service', 's3-bucket');
    // the fleet still serving the inferred revision has not shown it
    detail.mockResolvedValue({ service: { publishedRevision: { label: 's3-bucket 0.0.0-inferred.2.0', key: 'x@sha256:0b' } } } as never);
    vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ published: 'demo.pacto.local/s3-bucket@sha256:9d7f', tag: '1.0.1', signed: true } as never);
    expect((await write('fleetDeclareAccept', { serviceKey: 'inferred:ghcr.io/acme/x/services@sha256:0c', intentDigest: 'd', mode: 'sign', offeringAcceptance: { version: '1.0.1' } })).visible).toBe(false);
  });

  it('a discard reads back once the preview state no longer names a revision it discarded, or the environment is gone (r13 r5 B2)', async () => {
    const st = vi.spyOn(api, 'blockPreviewState').mockResolvedValue({ refs: ['reg/orders:1.1.0-preview.ab1@sha256:9'] } as never);
    expect(await previewGone('preview-ab1', ['reg/orders:1.1.0-preview.ab1@sha256:9'], 0)).toBe(false);
    st.mockResolvedValue({ refs: [] } as never);
    expect(await previewGone('preview-ab1', ['reg/orders:1.1.0-preview.ab1@sha256:9'], 0)).toBe(true);
    st.mockRejectedValue(Object.assign(new Error('no such environment'), { status: 404 }));
    expect(await previewGone('preview-ab1', ['reg/orders:1.1.0-preview.ab1@sha256:9'], 0)).toBe(true);
    // a state that cannot be read has not shown it
    st.mockRejectedValue(Object.assign(new Error('busy'), { status: 503 }));
    expect(await previewGone('preview-ab1', ['reg/orders:1.1.0-preview.ab1@sha256:9'], 0)).toBe(false);
  });
});

// R9-06 (RC75): every registered write sends plain data. Each fixture's arguments are handed in as reactive-like proxies
// (structuredClone refuses a Proxy, as it refuses Svelte's $state), and what the operation receives must clone.
const proxied = (v: unknown): unknown => (v && typeof v === 'object' ? new Proxy(Array.isArray(v) ? v.map(proxied) : Object.fromEntries(Object.entries(v).map(([k, x]) => [k, proxied(x)])), {}) : v);
describe('R9-06: what is written is plain data (RC75)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); });
  it('the proxy fixture really is refused by structuredClone', () => { expect(() => structuredClone(proxied({ a: 1 }))).toThrow(); });
  it.each(WRITES)('%s sends arguments structuredClone takes, whatever the page held', async (op) => {
    readsShowIt();
    const f = FIXTURE[op];
    let got: unknown[] = [];
    (vi.spyOn as (o: object, k: string) => { mockImplementation: (f: (...a: unknown[]) => unknown) => void })(api, op).mockImplementation(async (...a: unknown[]) => { got = a; return f.result; });
    await (write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...f.args.map(proxied));
    expect(() => structuredClone(got)).not.toThrow();
    expect(got).toEqual(f.args);
  });
});

// R10-33 (RC03): proposed default approvers survive a reload: the settings page reads them from the pending store and
// lists bob@example.com, marked waiting, as the banner says
import { proposedEdits, proposedSettings } from './flows/proposed.ts';
describe('a proposal overlays the published state across reloads (R10-33)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); });
  it('the sent settings are the overlay after the store is read again', async () => {
    const bob = { name: 'bob', issuer: 'https://idp', subject: '^bob@example\\.com$' };
    const values = { declare: { defaultApprovers: { bootstrap: [bob] } } };
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'd7', kind: 'settings', name: 'settings' } as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd7', kind: 'settings', name: 'settings' }] } as never);
    await write('blockDraftAsk', { kind: 'settings', values } as never);
    // a reload reads the stored list again
    vi.resetModules();
    const again = await import('./flows/proposed.ts');
    const pv = again.proposedSettings();
    expect(pv).toEqual(values);
    expect(proposedEdits(['declare.defaultApprovers.bootstrap', 'declare.other'], { declare: { defaultApprovers: { bootstrap: [] } } } as never, pv as never)).toEqual({ 'declare.defaultApprovers.bootstrap': [bob] });
    expect(proposedSettings()).toEqual(values);
  });
});

// R11-02: a 'sending' entry an earlier page load left behind is no request in flight: a reload drops it, and keeps the rest
describe('a reload drops the sending row an earlier page left', () => {
  beforeEach(() => { localStorage.clear(); });
  it('keeps waits and sent, drops sending', async () => {
    const at = Date.now();
    localStorage.setItem('pacto.pending', JSON.stringify([
      { id: 'a', name: 'orders', kind: 'service', keys: ['service:orders'], state: 'sending', at },
      { id: 'b', name: 'orders', kind: 'service', keys: ['service:orders'], state: 'waits', who: 'payments', at },
      { id: 'c', name: 'cart', kind: 'service', keys: ['service:cart'], state: 'sent', at },
    ]));
    vi.resetModules();
    const again = await import('./write.ts');
    expect(again.pendingAll().map((p) => p.id)).toEqual(['b', 'c']);
  });
});
