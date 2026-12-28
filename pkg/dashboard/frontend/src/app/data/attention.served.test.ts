// RC02 (property): the To do a person reads is the served To do. Every item the attention model lists is named by its
// part's served rows (pkg/facts todo.decide, todo.fix or problems.open, todo.review, which keep only what MayOf lets the
// reader act on), and every served row the reads can dress is listed: the reads (the attention list, the delivery inbox,
// the drafts) only dress them. Nothing on the client decides a permission again: a view-only reader's model lists the
// very items a reader who may act gets from the same served rows, only its words differ.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount } from 'svelte';
import TodoRail from '../kit/TodoRail.svelte';
import { attentionOf, decisionsOf, draftsOf, dressingsOf, sumSaid, type AttInput } from './attention.svelte.ts';
import { asRows, serveFacts, settle } from './facts.testkit.ts';
import { resetCore } from './core.ts';
import { draftHref } from './api/drafts.ts';
import { servedAll } from '../../test-served.ts';
import { todoKeyOfRow } from './factRows.ts';

const PROMOTE = 'delivery.pacto.trianalab.io/promote';
function rng(seed: number) { let s = seed >>> 0; return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 2 ** 32); }
// what the reads answer for one scope: payments' decisions waiting, drafts, findings and a CI gap
function read(seed: number): AttInput {
  const r = rng(seed);
  const svcs = Array.from({ length: 8 }, (_, i) => `svc-${i}`);
  const ops = Array.from({ length: 6 }, (_, i) => ({ namespace: 'prod', name: `op-${i}`, service: svcs[i], stage: svcs[i], toVersion: `1.${i}.0`, type: PROMOTE, mayDecide: true }));
  const drafts = Array.from({ length: 3 }, (_, i) => ({ id: `d-${seed}-${i}`, kind: 'service', name: svcs[i], author: 'claude', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '', expiresAt: '' }));
  const findings = svcs.filter(() => r() < 0.6).map((s) => ({ fixKey: `checks:${s}:readiness`, code: 'X', category: 'readiness', severity: 'error', service: s, summary: 'low', entity: { key: `service:${s}`, kind: 'service', label: s, owner: 'payments' } }));
  return servedAll({ agent: false, label: 'the payments team', findings: findings as never, waits: [], decisions: decisionsOf({ decisions: ops as never }, null, () => 'prod'), drafts: draftsOf({ drafts } as never, draftHref), ciGap: { n: 1, names: [] } });
}
const keys = (i: AttInput, g: 'decide' | 'fix' | 'review') => new Set((i.served[g] ?? []).map((row) => todoKeyOfRow(g, row)));

describe('the To do lists the served To do only (RC02)', () => {
  it('lists exactly the served rows the reads dress, for any rows the server keeps', () => {
    for (let seed = 1; seed <= 40; seed++) {
      const all = read(seed), r = rng(seed * 7);
      // the server keeps some rows of each part (MayOf), whichever it keeps
      const kept: AttInput = { ...all, served: { decide: all.served.decide!.filter(() => r() < 0.5), fix: all.served.fix!.filter(() => r() < 0.5), review: all.served.review!.filter(() => r() < 0.5) } };
      const A = attentionOf(kept)!, full = attentionOf(all)!;
      for (const g of ['decide', 'fix', 'review'] as const) {
        const listed = new Set(A[g].map((x) => x.key)), served = keys(kept, g);
        for (const k of listed) expect(served.has(k), `seed ${seed}: ${g} lists ${k}, which the server did not serve`).toBe(true);
        for (const x of full[g]) if (served.has(x.key)) expect(listed.has(x.key), `seed ${seed}: ${g} leaves out the served ${x.key}`).toBe(true);
      }
    }
  });
  // the model words what the server serves and builds no item of its own: every Fix it can dress is keyed by a finding's
  // served key (AttentionItem.fixKey, todo.fix's row), so a waiting change with no finding, which no served row names, is
  // no Fix of its own (its finding's Fix says it keeps the change waiting)
  it('dresses no Fix the server cannot serve: each is a finding’s served key', () => {
    for (let seed = 1; seed <= 40; seed++) {
      const i = read(seed);
      const waits = ['svc-6', 'svc-7', 'svc-0'].map((svc) => ({ svc, ver: '1.0.0', env: 'prod', dim: 'readiness', why: 'readiness 50 below 80', href: '' }));
      const fixes = [...dressingsOf({ ...i, waits }).values()].filter((x) => x.group === 'fix').map((x) => x.key).sort();
      expect(fixes, `seed ${seed}`).toEqual([...new Set(i.findings.map((it) => `fix:${(it as { fixKey: string }).fixKey}`))].sort());
    }
  });
  it('a person on another team reads none of payments’ decisions or drafts when the server serves them none', () => {
    const i = read(3);
    const A = attentionOf({ ...i, served: { decide: [], fix: i.served.fix, review: [] } })!;
    expect([A.decide.length, A.review.length]).toEqual([0, 0]);
  });
  it('a part the server did not answer lists nothing and is unknown', () => {
    const i = read(5);
    const A = attentionOf({ ...i, served: { decide: null, fix: null, review: null } })!;
    expect([A.items.length, A.known.decide, A.known.fix]).toEqual([0, false, false]);
  });
  it('decides no permission again: view-only changes the words, never what the served rows list', () => {
    for (let seed = 1; seed <= 40; seed++) {
      const i = read(seed);
      const may = attentionOf({ ...i, viewOnly: false })!, view = attentionOf({ ...i, viewOnly: true })!;
      expect(view.items.map((x) => x.key), `seed ${seed}`).toEqual(may.items.map((x) => x.key));
      expect(view.viewOnly).toBe(true);
    }
  });

  // RC02: a view-only reader may fix nothing, so their served todo.fix is empty; the Fix list they read, its heading and the
  // sum's "Fix N for their owners" are one served fact, problems.open (fixKey), never a headline over a list of another read
  afterEach(() => { vi.restoreAllMocks(); resetCore(); document.body.innerHTML = ''; });
  it('a view-only reader reads the owners’ Fix list, its figure and its sum from problems.open', async () => {
    expect(sumSaid({ label: 'all teams', viewOnly: true }, { 'todo.fix': 0, 'problems.open': 2 })).toBe('2 open problems for their owners to fix: you have view-only access, so nothing waits for you');
    const rows = ['checks:svc-1:readiness', 'checks:svc-2:readiness'];
    serveFacts({ 'problems.open': { total: 2, known: true, rows, unit: 'problem' }, 'todo.fix': { total: 0, known: true, rows: [], unit: 'problem' }, 'todo.decide': { total: 0, known: true, rows: [], unit: 'decision' }, 'todo.review': { total: 0, known: true, rows: [], unit: 'review' }, 'todo.view': { total: 0, known: true, rows: [], unit: 'to-do' } });
    const i = read(9);
    const model = attentionOf({ ...i, viewOnly: true, served: { decide: [], fix: asRows(...rows), review: [] } });
    const app = mount(TodoRail, { target: document.body, props: { model, probs: [] } });
    await settle();
    const head = document.querySelector('#mq-fix [data-fig]')!;
    expect([head.getAttribute('data-fig'), head.getAttribute('data-fig-value')]).toEqual(['problems.open', '2']);
    expect(document.querySelectorAll('section[aria-labelledby="mq-fix"] li.mq-i').length).toBe(2);
    expect(document.querySelector('#mq-sum')!.textContent).toContain('2 open problems for their owners to fix');
    unmount(app);
  });
});
