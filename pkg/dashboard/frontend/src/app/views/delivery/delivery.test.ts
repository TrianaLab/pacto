import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { modelOf, graphOf, gateLabel, historyOf, needsOf, planOf, confirmOf, setHeld, type DeliveryHistory } from '../../data/api/delivery.ts';
import { lgCols, gatesOf, shortWhy } from './delivery.ts';
import DlvNow from './DlvNow.svelte';
import DlvHistoryView from './DlvHistoryView.svelte';
import type { DeliveryEnvironments, DeliveryInbox } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const gate = (type: string, rule: string, state = 'clear') => ({ type, rule, state, stages: 2 });
// Two ladders over one graph: dev → staging → prod and dev → data → prod, the same step gated differently per ladder.
const ENV = {
  asOf: '2026-11-30T10:00:00Z', completeness: 'complete', movingTotal: 3, hiddenClusters: 0,
  ladders: [
    { id: 'dev>staging>prod', name: 'dev → staging → prod', colour: 0, stations: ['dev', 'staging', 'prod'], provenance: 'declared', source: 'the installation ladder', services: 4,
      segments: [{ from: 'dev', to: 'staging', stages: 2, gates: [gate('check', 'the contract check passes'), gate('impact', 'no consumer breaks', 'holding')] },
        { from: 'staging', to: 'prod', stages: 2, gates: [gate('readiness', 'readiness 70 or more'), gate('person', 'one approver who is not the author', 'unknown')] }] },
    { id: 'dev>data>prod', name: 'dev → data → prod', colour: 1, stations: ['dev', 'data', 'prod'], provenance: 'inferred', source: 'the upstream links of 2 Stages', services: 1,
      segments: [{ from: 'dev', to: 'data', stages: 1, gates: [gate('soak', '2 h soak without rollback')] }, { from: 'data', to: 'prod', stages: 1, gates: [] }] },
  ],
  environments: [
    { environment: 'dev', cluster: 'hub', namespace: 'pay-dev', service: 'payments-service', stage: 'pay-dev', verified: true },
    { environment: 'prod', cluster: 'eu-prod', namespace: 'pay', service: 'payments-service', stage: 'pay-prod', verified: true },
    { environment: 'prod', cluster: 'staging-west', namespace: 'pay', service: 'payments-service', stage: 'pay-prod-w', heldUnknown: true },
    { environment: 'prod', cluster: 'eu-prod', namespace: 'orders', service: 'orders-service', stage: 'ord-prod', frozen: true, frozenReason: 'change freeze' },
    { environment: 'lab', cluster: 'lab', namespace: 'x', service: 'x', stage: 'x' },
  ],
  moving: [
    { namespace: 'pay', name: 'payments-promote-2', stage: 'pay-prod', service: 'payments-service', type: 't', version: '1.5.0', environment: 'prod', from: 'staging', ladder: 'dev>staging>prod', state: 'waiting', reason: 'waits for a person at the gate into prod', phase: 'Held' },
    { namespace: 'ord', name: 'orders-promote-1', stage: 'ord-staging', service: 'orders-service', type: 't', version: '2.0.0', environment: 'staging', from: 'dev', ladder: 'dev>staging>prod', state: 'verifying', progress: { done: 1, total: 3 }, phase: 'Verifying' },
    { namespace: 'x', name: 'gone', stage: 's', service: 'nowhere', type: 't', environment: 'unknown-env', state: 'moving', phase: 'Running' },
  ],
  temporary: [{ name: 'pr-12-preview', service: 'payments-service', expires: '2026-12-01T09:00:00Z', expired: false }, { name: 'pr-9-preview', service: 'payments-service', expires: '2026-11-29T09:00:00Z', expired: true }],
  pacto: { namespace: 'pacto-system', stages: [{ environment: 'prod', service: 'pacto-dashboard', version: '5.0.0', verified: true }] },
} as unknown as DeliveryEnvironments;
const INBOX = { held: [
  { namespace: 'pay', name: 'payments-promote-2', service: 'payments-service', stage: 'pay-prod', to: 'prod', toVersion: '1.5.0', question: 'approve the promotion', reason: 'readiness 82, minimum 70', consumers: ['orders-service'], readOnly: false },
  { namespace: 'other', name: 'not-mine', service: 'billing', stage: 's', readOnly: true },
] } as unknown as DeliveryInbox;
const route = (h: string): Route => { const [p, q = ''] = h.split('?'); return { path: p, seg: p.split('/').filter(Boolean), query: new URLSearchParams(q) }; };
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('the Delivery data layer', () => {
  it('reads the environment graph from the ladders: shared environments once, upstreams over every ladder, the rest after', () => {
    const { rungs, ladders } = graphOf(ENV);
    expect(rungs.map((r) => r.id)).toEqual(['dev', 'staging', 'prod', 'data', 'lab']);
    expect(rungs.find((r) => r.id === 'prod')!.ups).toEqual(['staging', 'data']);
    expect(rungs.find((r) => r.id === 'data')!.source).toBe('inferred');
    expect(ladders[0].gates['staging>prod'].map((g) => g.label)).toEqual(['readiness 70', 'person']);
  });

  it('keeps one target per place at its worst state, and never counts an unknown one as current', () => {
    const prod = graphOf(ENV).rungs.find((r) => r.id === 'prod')!;
    expect(prod.envs.map((e) => [e.name, e.st])).toEqual([['eu-prod', 'held'], ['staging-west', 'unknown']]);
  });

  it('places each change: a waiting one at the gate into its environment, a verifying one inside it, an unknown place nowhere', () => {
    const M = modelOf(ENV, INBOX);
    expect(M.toks.map((t) => [t.id, t.st, t.at, M.rungs[t.k].id, t.from, t.you])).toEqual([
      ['payments-service@1.5.0', 'waiting', 'c', 'prod', 'staging', true],
      ['orders-service@2.0.0', 'running', 'n', 'staging', 'dev', false],
    ]);
    expect(M.movingTotal).toBe(3); // the change the map cannot place still counts
  });

  it('lists only the decisions this person may answer, with Approve and Hold', () => {
    expect(needsOf(INBOX.held!)).toEqual([expect.objectContaining({ key: 'pay/payments-promote-2', acts: [['approve:pay/payments-promote-2', 'Approve'], ['hold:pay/payments-promote-2', 'Hold']] })]);
  });

  it('says the gate in the mockup words', () => {
    expect(gateLabel('readiness', 'readiness 70 or more')).toBe('readiness 70');
    expect(gateLabel('soak', '2 h soak')).toBe('soak 2h');
    expect(gateLabel('person', 'one approver')).toBe('person');
  });

  it('orders the graph in columns by depth, one gate per type into each environment', () => {
    const M = modelOf(ENV, INBOX);
    expect(lgCols(M.rungs).map((c) => c.map((i) => M.rungs[i].id))).toEqual([['dev', 'lab'], ['staging', 'data'], ['prod']]);
    const X = { rungs: M.rungs, ladders: M.ladders, toks: M.toks, flat: M.flat };
    expect(gatesOf(X, M.rungs.find((r) => r.id === 'prod')!).map((g) => g.type)).toEqual(['readiness', 'person']);
    expect(shortWhy({ why: 'held: readiness 61 below 70' })).toBe('readiness 61');
  });

  it('reads History newest first, naming each version and its outcome', () => {
    const H = historyOf({ versions: { 'sha256:a': '1.5.0' }, histories: [{ stage: { service: { name: 'payments-service' }, environment: 'prod' }, entries: [
      { finished: '2026-11-30T09:00:00Z', to: 'sha256:a', outcome: 'Succeeded', verification: 'Verified', actor: 'ana', actorClass: 'human' },
      { finished: '2026-11-30T09:30:00Z', to: 'sha256:b', outcome: 'Failed', actor: 'pacto-promoter', actorClass: 'controller' },
    ] }] } as unknown as DeliveryHistory);
    expect(H.map((h) => [h.text, h.outcome, h.auto])).toEqual([['payments-service → prod', 'refused', true], ['payments-service 1.5.0 → prod', 'verified', false]]);
  });

  it('plans a decision from the inbox and writes it only after the undo window', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      expect(planOf('approve:pay/payments-promote-2')).toMatchObject({ title: 'Approve: payments-service 1.5.0 to prod', signed: true });
      expect(planOf('approve:nope/x')).toBeNull();
      const write = vi.fn(async () => ({}));
      const undone = confirmOf('hold:pay/payments-promote-2', write as never);
      await undone.undo!();
      vi.advanceTimersByTime(11000);
      expect(write).not.toHaveBeenCalled();
      confirmOf('hold:pay/payments-promote-2', write as never);
      vi.advanceTimersByTime(11000);
      expect(write).toHaveBeenCalledWith('pay', 'payments-promote-2', 'reject');
    } finally { vi.useRealTimers(); }
  });
});

describe('Delivery pages', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('draws Now with the mockup markup: the answer line, the map, gates on their steps, chips, Needs you and Just now', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), recent: [], route: route('/delivery') } });
    await settle();
    expect(document.querySelector('#dl-ans')!.textContent).toBe('→2 moving⧗1 at a gate▲0 held1 need you');
    expect(document.querySelector('#lm-h')!.textContent).toBe('Environments in promotion order · 2 ladders');
    expect([...document.querySelectorAll('.lg-col')].map((c) => [...c.querySelectorAll(':scope > .lm-n')].map((n) => (n as HTMLElement).dataset.env))).toEqual([['dev', 'lab'], ['staging', 'data'], ['prod']]);
    // one gate per type on each step, the step named on the port
    expect([...document.querySelectorAll('[data-edge="staging>prod"] .lm-g')].map((g) => (g as HTMLElement).dataset.gate)).toEqual(['prod|readiness|staging', 'prod|person|staging']);
    expect(document.querySelector('[data-edge="staging>prod"] .lm-park [data-tok="payments-service@1.5.0"]')!.className).toBe('tk tk-waiting you');
    expect(document.querySelector('[data-env="staging"] .lm-tks [data-tok="orders-service@2.0.0"] .tk-p i')!.getAttribute('style')).toBe('inline-size: 33%;');
    expect(document.querySelector('#nu-n')!.textContent).toBe('1');
    expect(document.querySelector('.nu [data-act="approve:pay/payments-promote-2"]')!.className).toBe('btn sm primary');
    expect(document.querySelector('[data-env="temporary"] .lm-nc')!.textContent).toBe('2');
    expect(document.querySelector('.pself summary')!.textContent).toBe('pacto-systemPacto itself · 1 Stage');
    expect(document.querySelector('#jh-h + ol + p.more')!.textContent).toBe('No change recorded yet.');
  });

  it('dims the other ladders when one is asked for', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), recent: [], route: route('/delivery?ladder=dev>data>prod') } });
    await settle();
    expect(document.querySelector('[data-env="staging"]')!.classList.contains('dim')).toBe(true);
    expect(document.querySelector('[data-edge="staging>prod"]')!.classList.contains('dim')).toBe(true);
    expect(document.querySelector('[data-edge="data>prod"]')!.classList.contains('dim')).toBe(false);
  });

  it('says a partial answer leaves what is missing unknown', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf({ ...ENV, completeness: 'partial', hiddenClusters: 2 }, null), recent: [], route: route('/delivery') } });
    await settle();
    expect(document.querySelector('.callout.warn')!.textContent).toBe('This answer is partial: 2 clusters you cannot read. A change missing here is unknown, not absent.');
    expect(document.querySelector('#dl-ans')!.textContent).toContain('nothing needs you');
  });

  it('draws no promotion order when no ladder is declared', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf({ ...ENV, ladders: [], moving: [] }, null), recent: [], route: route('/delivery') } });
    await settle();
    expect(document.querySelector('#lm-h')!.textContent).toBe('Environments, no promotion order');
    expect(document.querySelector('.lm.flat .lm-flow')!.getAttribute('data-n')).toBe('3');
  });

  it('groups History by day and filters it by environment', async () => {
    const H = [
      { at: '2026-01-05 09:30', text: 'a 1.0.0 → prod', svc: 'a', env: 'prod', outcome: 'refused' as const, by: 'ana', auto: false, ref: '', digest: 'sha256:1', cls: 'h-err', href: '#/stages/a/prod' },
      { at: '2026-01-03 09:00', text: 'b 1.0.0 → dev', svc: 'b', env: 'dev', outcome: 'verified' as const, by: '', auto: true, ref: '', digest: '', cls: '', href: '#/stages/b/dev' },
    ];
    app = mount(DlvHistoryView, { target: document.body, props: { H, envs: ['dev', 'prod'], asOf: '', route: route('/delivery/history?env=prod') } });
    await settle();
    expect([...document.querySelectorAll('.hday')].map((h) => h.textContent)).toEqual(['2026-01-05']);
    expect(document.querySelector('.hl3 li.h-err .stw')!.textContent).toBe('✕refused');
    expect(document.querySelector('.segb[aria-current="true"]')!.textContent).toBe('prod');
  });
});
