// R4-09 (RC60), property test S4: every read that merges several answers carries its completeness, and a figure built
// from a part that failed is unknown (null), never the count of what answered. With each of Delivery's parts failed in
// turn, the read names it, the Decide figure is unknown when a decision part failed, and the notice names it with Try again.
import { describe, it, expect, vi, afterEach, beforeEach, type MockInstance } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { api } from '../../lib/api.ts';
import { settle, missingSaid, resetCore } from './core.ts';
import { readRaw, DLV_PART } from './api/delivery.ts';
import { attentionOf as attentionOfServed, sumSaid } from './attention.svelte.ts';
import { servedAll, type AttRead } from '../../test-served.ts';
// the model is handed the rows the server serves for what it read (src/test-served.ts)
const attentionOf = (i: AttRead) => attentionOfServed(servedAll(i));
import { coverageSaid } from './figures.ts';
import Missing from '../kit/Missing.svelte';
// the rows the To do lists and counts (the served todo.* facts count the same rows on the server: pkg/facts todoAll)
const total = (A: { viewOnly?: boolean; known: { decide: boolean; fix: boolean }; items: { newer?: string }[] } | null | undefined): number | null => (!A ? null : A.viewOnly ? 0 : A.known.decide && A.known.fix ? A.items.filter((x) => !x.newer).length : null);

const spy = (op: keyof typeof api) => vi.spyOn(api as unknown as Record<string, () => unknown>, op) as unknown as MockInstance<(...a: unknown[]) => unknown>;
// each part of Delivery's read and the one SDK call it reads
const PART_OP: Record<keyof typeof DLV_PART, keyof typeof api> = { inbox: 'deliveryInbox', inflight: 'deliveryInflight', autonomy: 'deliveryAutonomy', clusters: 'fleetClusters', paused: 'deliveryEnvironments', prod: 'deliveryEnvironments', blocked: 'deliverySteps', held: 'deliverySteps' };

describe('a read names what it could not read (S4)', () => {
  beforeEach(() => {
    resetCore();
    for (const k of Object.keys(api) as (keyof typeof api)[]) if (typeof api[k] === 'function') spy(k).mockResolvedValue({});
  });
  afterEach(() => { vi.restoreAllMocks(); resetCore(); });

  it('settle reads a failure as null and names it', async () => {
    const missing: string[] = [];
    expect(await settle('a', Promise.resolve(1), missing)).toBe(1);
    expect(await settle('b', Promise.reject(new Error('x')), missing)).toBeNull();
    expect(missing).toEqual(['b']);
    expect(missingSaid(['a', 'b', 'c'])).toBe('a, b and c');
  });

  it('every part of Delivery, failed in turn, is named; a whole read is complete', async () => {
    const whole = await readRaw({});
    expect(whole.complete).toBe(true);
    expect(whole.missing).toEqual([]);
    for (const [part, op] of Object.entries(PART_OP) as [keyof typeof DLV_PART, keyof typeof api][]) {
      resetCore();
      // paused and prod share deliveryEnvironments: fail only the call that names their filter
      spy(op).mockImplementation((async (q?: { state?: string; tier?: string }) => {
        if (part === 'paused' && q?.state !== 'paused') return {};
        if (part === 'prod' && q?.tier !== 'prod') return {};
        throw new Error('down');
      }) as (...a: unknown[]) => unknown);
      const r = await readRaw({});
      expect(r.missing, part).toContain(DLV_PART[part]);
      expect(r.complete, part).toBe(false);
      spy(op).mockResolvedValue({});
    }
  });

  it('a Decide part that failed leaves the decision and total figures unknown, never the count that answered', () => {
    const base = { agent: false, label: 'the payments team', findings: [], waits: [], decisions: [], drafts: [], ciGap: null };
    const A = attentionOf({ ...base, known: { decide: false, fix: true } })!;
    expect(total(A)).toBeNull();
    // a served part that is unknown (known false) is said unknown, and so is the sum
    expect(sumSaid(A, { 'todo.decide': null, 'todo.fix': 0, 'todo.review': 0, 'todo.view': null })).toContain('unknown');
    // a part still on its way (undefined) is being read, never unknown (the crawler read 'Decide unknown … = 19' mid-load)
    expect(sumSaid(A, { 'todo.decide': undefined, 'todo.fix': 15, 'todo.review': undefined, 'todo.view': 19 })).toBe('To decide … + 15 things you can fix + Review … = 19 for the payments team');
    expect(sumSaid(A, { 'todo.decide': undefined, 'todo.fix': undefined, 'todo.review': undefined, 'todo.view': undefined })).not.toContain('unknown');
    expect(total(attentionOf({ ...base, known: { decide: true, fix: true } }))).toBe(0);
  });

  it('coverage is unknown while a source is silent, never a percent of the ones that answered', () => {
    // one figure, one place (2026-12-29): how many sources did not answer is Data sources' figure
    expect(coverageSaid(100, false, { total: 12, down: 3 })).toBe('observed coverage unknown: some data sources did not answer');
    expect(coverageSaid(100, false, { total: 12, down: 0 })).toBe('100% observed coverage');
    // R9-12 (RC60): 0 of 0 is never partial, and never contradicts "all sources answer"
    expect(coverageSaid(0, true, { total: 3, down: 0 }, 0)).toBe('nothing to observe yet: Pacto reads no service here');
    expect(coverageSaid(0, true, { total: 3, down: 0 }, 0)).not.toMatch(/could not be read|partial/);
    expect(coverageSaid(80, true, null)).not.toMatch(/^80%/);
  });

  it('the notice names what is missing and offers Try again', () => {
    const app = mount(Missing, { target: document.body, props: { missing: [DLV_PART.inbox] } }); flushSync();
    const p = document.querySelector('[data-missing]')!;
    expect(p.textContent).toContain('could not read the decisions waiting for a person');
    expect(p.querySelector('[data-load-error-act]')?.textContent).toBe('Try again');
    unmount(app);
  });
});
