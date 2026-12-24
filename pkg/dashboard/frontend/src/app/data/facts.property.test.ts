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
    // R6-10: a kind the proposal now holds left this browser on the ask; an edit made after it is a new draft, whose
    // removal still names the proposal that waits
    // R7-09: saving the very state it sent does not bring it back; an edit after it does
    const after = drafts.ASK_EFFECT[kind] === 'sent' ? { name: 'x', items: ['a', 'b'] } : { name: 'x', items: ['a'] };
    if (drafts.ASK_EFFECT[kind] === 'sent') { expect(drafts.read(kind, 'x')).toBeNull(); drafts.save(kind, 'x', { name: 'x', items: ['a'] }, { rev: 'r1' }); expect(drafts.read(kind, 'x')).toBeNull(); drafts.save(kind, 'x', after, { rev: 'r1' }); }
    const said = removeDraft(kind, 'x');
    expect(drafts.read(kind, 'x')).toBeNull();
    expect(said).toMatch(/still waits/);
    expect(ui.act?.msg).toBe(said);
    await undoAct();
    expect(drafts.read(kind, 'x')?.value).toEqual(after);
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
    const load = mods[`../${file}`] ?? mods[`./${file.replace(/^data\//, '')}`];
    expect(load, f.selector).toBeTruthy();
    expect(typeof (await load!())[name], f.selector).toBe('function');
    expect(f.surfaces.length, f.id).toBeGreaterThan(0);
  });
  // (round 8 M5) a surface with no fact, or a fact no surface draws, fails: each surface attribute a fact names is drawn by
  // some component, and every figure a component draws (data-fig) is a registered figure. e2e/stress.spec.ts factProblems
  // then holds every surface of one fact to one value on the demo and the scale fixtures.
  const SRC = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!../facts.allow.*'] as never, { query: '?raw', import: 'default', eager: true } as never) as Record<string, string>;
  const text = Object.values(SRC).join('\n');
  it.each(all.map((f) => [f.id, f] as const))('%s: every surface it names is drawn somewhere', (_id, f) => {
    for (const sf of f.surfaces) expect(text.includes(sf.split('=')[0]), `${f.id}: ${sf}`).toBe(true);
  });
  it('every figure a component draws is a registered fact', () => {
    const ids = new Set(all.filter((f) => f.kind === 'count').flatMap((f) => f.surfaces.map((x) => x.split('=')[1]).filter(Boolean)));
    const drawn = [...text.matchAll(/data-fig="([a-z][\w.-]*)"|figAttrs\('([a-z][\w.-]*)'/g)].map((m) => m[1] ?? m[2]);
    expect(drawn.length).toBeGreaterThan(0);
    expect([...new Set(drawn.filter((d) => !ids.has(d)))]).toEqual([]);
  });
});

// R6-11 (RC51): every Stage operation (DAY2: promote, restart, scale, rotate, freeze, unfreeze, rollback, restore, backup,
// emergency access) is part of its object while it is not concluded: its Stage's and, for a data operation, its data box's
// Audit section read it pending (waiting for a person, or running), a later backup supersedes the failure notes before it,
// and a second identical request is refused with a link to the one waiting.
import { DAY2, ON_BOX } from './stageOps.ts';
import { runTally } from './api/databox.ts';
import { ALREADY_CODE } from './write.ts';
describe('facts: a pending operation is part of its object (RC51)', () => {
  beforeEach(() => { vi.restoreAllMocks(); resetPending(); localStorage.clear(); });
  const env = { environments: [{ namespace: 'payments', stage: 'payments-prod', service: 'payments', environment: 'prod' }] };
  it.each(DAY2.flatMap(([id, , , type]) => (['Held', 'Running'] as const).map((phase) => [id, type, phase] as const)))('%s (%s) %s: on its Stage and its data box, in their Audit sections', async (id, type, phase) => {
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(env as never);
    vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { metadata: { name: 'op-1' }, status: { phase } } } as never);
    vi.spyOn(api, 'deliveryPropose').mockResolvedValue({ operation: { metadata: { name: 'op-1' }, status: { phase, plan: { floor: { owners: phase === 'Held' ? ['payments'] : [] } } } } } as never);
    const box = ON_BOX.includes(id);
    const o = await write('deliveryPropose', { namespace: 'payments', stage: 'payments-prod', type, ...(box ? { restore: { configuration: 'database' } } : {}) } as never);
    expect(o.pending?.state).toBe(phase === 'Held' ? 'waits' : 'running');
    expect(auditKeys('stage/payments-prod/payments').flatMap((k) => pendingOps(k)).map((p) => p.id)).toContain(o.pending!.id);
    if (box) expect(auditKeys('data/payments/database').flatMap((k) => pendingOps(k)).map((p) => p.id), 'the data box Audit section').toContain(o.pending!.id);
    // a second identical request links to the one waiting
    const again = await write('deliveryPropose', { namespace: 'payments', stage: 'payments-prod', type, ...(box ? { restore: { configuration: 'database' } } : {}) } as never).catch((e) => e);
    expect(again.code).toBe(ALREADY_CODE);
    expect(again.href).toBe('#/delivery/decisions/payments/op-1');
  });
  it('a later backup supersedes the failure notes before it', () => {
    expect(runTally([{ status: 'succeeded' }, { status: 'failed', reason: 'the WAL archive did not answer' }])).toEqual({ kept: 1, failed: 0, lastFailed: null });
    expect(runTally([{ status: 'failed', reason: 'b' }, { status: 'succeeded' }, { status: 'failed', reason: 'a' }])).toMatchObject({ kept: 1, failed: 1, lastFailed: { reason: 'b' } });
    expect(runTally(null)).toEqual({ kept: 0, failed: 0, lastFailed: null });
  });
});

// R10 S0 (c), RC12 RC23: the count registry (data/facts.registry.ts). For every registered fact, at demo size and at the
// 10k-service scale: the one selector answers its rows with their total (the server's when the rows are one page of more,
// never fewer than drawn, never a cap), in its registered unit and scope; a sum fact equals its parts (a drill's rows sum to
// its figure); and the fact is drawn by some surface through data-fact / data-fig (<Num fact>, figAttrs): no list exempts one. stress.spec.ts factProblems holds every drawn surface of one key to one
// number on the demo and the scale fixtures in the browser.
import { REGISTRY, fact, factSaid, factMore, type FactKey } from './facts.registry.ts';
import { readFileSync } from 'node:fs';
import { clusterFigs, clustersSaid, k8sCard, clusterSearch } from './sources.ts';
import { FIGS } from './metrics.ts';
describe('facts: one registry fact per figure (R10 S0)', () => {
  const KEYS = Object.keys(REGISTRY) as FactKey[];
  const SIZES = [['demo', 31], ['scale', 10_000]] as const;
  const SRC2 = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!../facts.allow.*', '!./**'] as never, { query: '?raw', import: 'default', eager: true } as never) as Record<string, string>;
  const text2 = Object.values(SRC2).join('\n');
  // a metric tile draws its key through metricFact (kit/Metrics), for every metric some object kind shows (FIGS); a sum's
  // parts are drawn in its figure's words (kit/homeFigs, the to-do sum), so a part counts as drawn when its sum is
  const tiled = new Set(Object.values(FIGS).flat().map((m) => `metric.${m}`));
  const literal = (k: string) => [`fact="${k}"`, `data-fact="${k}"`, `data-fig="${k}"`, `figAttrs('${k}'`, `fact('${k}'`, `?? '${k}', `].some((x) => text2.includes(x)) || (k.includes('.') && text2.includes(`'${k}']`)) || (tiled.has(k) && text2.includes('metricFact('));
  const drawn = (k: string): boolean => literal(k) || KEYS.some((s) => ((REGISTRY[s] as { parts?: readonly string[] }).parts ?? []).includes(k) && drawn(s));
  it.each(KEYS)('%s: drawn by a surface', (k) => {
    expect(drawn(k), `${k}: no surface draws it (data-fact or figAttrs)`).toBe(true);
  });
  // every key declares its unit and scope, and a sum names only registered parts (no number is invented here: the figures
  // are checked on the demo server's own answers, below and in facts.surfaces.test.ts and steps.surfaces.test.ts)
  it.each(KEYS)('%s: declares its unit, scope and parts', (k) => {
    const d = REGISTRY[k] as { unit: string; scope: string; parts?: readonly string[] };
    expect(d.unit).toMatch(/\w/);
    expect(['person', 'view', 'fleet', 'object']).toContain(d.scope);
    for (const p of d.parts ?? []) expect(KEYS, `${k} part ${p}`).toContain(p);
  });
  // the one selector over a real paged answer: the demo server's attention list (one page of its findings) and advisory
  // (one page of revisions, the consumers counted over all): the figure is the server's total, the rest is said, never capped
  it('fact() answers a real page with the server\'s total, its unit and the rest past the page', () => {
    const FX = JSON.parse(readFileSync('src/app/data/testdata/demo-facts.json', 'utf8'));
    const open = fact('findings.open', FX.attention.items, FX.attention.total);
    expect(open.total).toBe(FX.attention.total);
    expect(factMore(open, FX.attention.items.length)).toBe(FX.attention.total - FX.attention.items.length);
    expect(factSaid(open)).toBe(`${FX.attention.total} findings`);
    const cons = fact('cve.consumers', FX.affected.summary.dependents, FX.affected.summary.consumers);
    expect([cons.total, cons.unit, cons.scope]).toEqual([FX.affected.summary.consumers, 'consumer', 'object']);
  });
  // the Clusters fact on its three surfaces (tab chip, heading, Kubernetes card) and its search, at both sizes
  it.each(SIZES)('clusters.fleet at %s: the tab, the heading and the card show one number; a search is a subset', (_s, n) => {
    const m = Math.max(1, Math.floor(n / 100));
    const CL = { hub: { name: 'hub' }, clusters: [...Array.from({ length: m }, (_, i) => ({ uid: `m${i}`, name: `m${i}`, state: 'approved' })), { uid: 'p', name: 'p', state: 'pending' }], candidates: [{ name: 'f0', source: 'argocd', match: 'unmatched' }, { name: 'f1', source: 'argocd', match: 'unmatched' }] } as never;
    const F = clusterFigs(CL, (x) => `#/clusters/${x}`)!;
    expect(k8sCard(F)!.total).toBe(F.total);
    expect(Number(clustersSaid(F).match(/^(\d+)/)![1])).toBe(F.total);
    const S = clusterSearch(F, 'm1')!;
    expect(S.total).toBe(S.rows.length);
    expect(S.total).toBeLessThanOrEqual(F.total);
  });
});
