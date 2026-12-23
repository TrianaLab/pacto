// The facts layer's convergence properties (unified audit round 5, lane sources). Each iterates a registry, so a new
// operation, kind or surface cannot skip the rule:
//   RC03/RC51: for every registered write operation, a change that waits (or is not read back) is a pending entry on its
//              object; the object's Audit section (auditKeys) and the object's not-found page (draftVsLive) read it, and a
//              list of its kind (pendingOfKind) shows it as pending, never as live; success is said only after read-back.
//   R4-02/RC59: two tabs of one browser read one registry: a change written in one is pending in the other.
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { WRITE, write, said, resetPending, NOT_CONFIRMED, type WriteOp } from './write.ts';
import { pendingOfKind, draftVsLive, pendingOps } from './facts.ts';
import { auditKeys } from './auditKeys.ts';

const WRITES = Object.keys(WRITE) as WriteOp[];
// a publish of each platform kind that waits for a person, and an operation that waits for its owners
const WAITS: { op: WriteOp; args: unknown[]; result: unknown; ref: string }[] = [
  ...['offering', 'golden-path', 'gate', 'environment', 'service'].map((k) => ({ op: 'blockPublish' as WriteOp, args: [{ kind: k, name: `x-${k}`, intentDigest: 'd' }], result: { ref: `reg/x-${k}:0.1.0-draft.1`, draft: true }, ref: `${k}/x-${k}` })),
  { op: 'deliveryPropose', args: [{ namespace: 'prod', stage: 'orders', service: 'orders', type: 'restore', restore: { configuration: 'db' } }], result: { operation: { metadata: { name: 'r1' }, status: { phase: 'Held', plan: { floor: { owners: ['commerce'] } } } } }, ref: 'data/orders/db' },
];

describe('facts: a change on its way is pending on its object everywhere (RC03, RC51)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never); vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { status: { phase: 'Held' } } } as never); });

  it('every write operation is covered by the write path registry (write.test.ts drives each)', () => {
    expect(WRITES.length).toBeGreaterThan(10);
  });

  it.each(WAITS)('$op of $ref waits: its section, its page and its list read it as pending, and success is never said', async ({ op, args, result, ref }) => {
    (vi.spyOn as (o: object, k: string) => { mockResolvedValue: (v: unknown) => void })(api, op).mockResolvedValue(result);
    const o = await (write as (o: string, ...a: unknown[]) => ReturnType<typeof write>)(op, ...args);
    expect(o.pending?.state).toBe('waits');
    expect(said(o, 'Published')).not.toBe('Published');
    // its Audit section
    expect(auditKeys(ref).flatMap((k) => pendingOps(k)).map((p) => p.id)).toContain(o.pending!.id);
    if (op === 'blockPublish') {
      const [kind, name] = ref.split('/');
      // its list, and its page (never "not found")
      expect(pendingOfKind(kind).map((p) => p.name)).toContain(name);
      expect(draftVsLive(kind, name).waits).toMatch(/waits for/);
    }
  });

  it('a change not read back is never said done', async () => {
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/q:1.0.0', draft: false } as never);
    vi.useFakeTimers();
    try {
      const p = write('blockPublish', { kind: 'offering', name: 'q', intentDigest: 'd' } as never);
      await vi.advanceTimersByTimeAsync(11_000);
      const o = await p;
      expect(said(o, 'Published')).toBe(NOT_CONFIRMED);
      expect(pendingOfKind('offering').map((x) => x.name)).toContain('q');
    } finally { vi.useRealTimers(); }
  });

  it('R4-02: a change one tab wrote is pending in another tab of the browser (one registry)', async () => {
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/pg-small:0.1.0-draft.1', draft: true } as never);
    await write('blockPublish', { kind: 'offering', name: 'pg-small', intentDigest: 'd' } as never);
    const kept = localStorage.getItem('pacto.pending');
    vi.resetModules();
    localStorage.setItem('pacto.pending', kept!);
    const other = await import('./facts.ts');
    expect(other.pendingOfKind('offering').map((p) => p.name)).toEqual(['pg-small']);
  });
});

// R5-14 (RC46): for every draft kind the store keeps, removing a draft goes through the one removal (10 s Undo), names a
// proposal of it that still waits, and Undo puts the draft back whole
import * as drafts from './draftStore.ts';
import { removeDraft } from './facts.ts';
import { ui } from '../ui.svelte.ts';
import { undoAct } from '../kit/acting.ts';
describe('facts: a draft is removed only through the one removal (RC46)', () => {
  beforeEach(() => { localStorage.clear(); resetPending(); ui.act = null; });
  it.each(Object.keys(drafts.DRAFT_KINDS))('%s: removed with Undo, its waiting proposal named', async (kind) => {
    drafts.save(kind, 'x', { name: 'x', items: ['a'] }, { rev: 'r1' });
    const t = drafts.read(kind, 'x')!.target;
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'd9', kind: t.kind, name: t.name } as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd9', kind: t.kind, name: t.name }] } as never);
    await write('blockDraftAsk', { kind: t.kind, name: t.name } as never);
    const said = removeDraft(kind, 'x');
    expect(drafts.read(kind, 'x')).toBeNull();
    expect(said).toMatch(/still waits/);
    expect(ui.act?.msg).toBe(said);
    await undoAct();
    expect(drafts.read(kind, 'x')?.value).toEqual({ name: 'x', items: ['a'] });
  });
});

// The conventions (round 6): every data/ module that owns a fact registers it (factRegistry.ts, discovered by glob), and
// every registered fact names a selector that exists, so a lane's new data/<lane>/ fact is held to these properties too
import { facts, type FactKind } from './factRegistry.ts';
describe('facts: every registered fact answers through one selector (conventions)', () => {
  const all = facts();
  const mods = import.meta.glob(['../**/*.ts', '!../**/*.test.ts'] as never, {} as never) as Record<string, () => Promise<Record<string, unknown>>>;
  it('the registry finds the facts of every kind, each id once', () => {
    const kinds = new Set(all.map((f) => f.kind));
    for (const k of ['count', 'permission', 'status', 'pending', 'read', 'name'] as FactKind[]) expect(kinds, k).toContain(k);
    const ids = all.map((f) => f.id);
    expect(ids.filter((x, i) => ids.indexOf(x) !== i)).toEqual([]);
  });
  it.each(all.map((f) => [f.id, f] as const))('%s: its selector is exported where it says, and a surface shows it', async (_id, f) => {
    const [file, name] = f.selector.split('#');
    const load = mods[`../${file.replace(/^data\//, 'data/')}`] ?? mods[`./${file.replace(/^data\//, '')}`];
    expect(load, f.selector).toBeTruthy();
    expect(typeof (await load!())[name], f.selector).toBe('function');
    expect(f.surfaces.length, f.id).toBeGreaterThan(0);
  });
});
