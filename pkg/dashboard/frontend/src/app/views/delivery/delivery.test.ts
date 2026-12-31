import { asRows } from '../../data/facts.testkit.ts';
import { glyphOf } from '../../data/states.ts';
import { servedAll } from '../../../test-served.ts';
import { session } from '../../../lib/session.svelte.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { forget } from '../../data/core.ts';
import { serveFacts } from '../../data/facts.testkit.ts';
import { mount, unmount, flushSync, tick } from 'svelte';
import { askedOf, blockedToks, needTitle, frozenOf, modelOf, graphOf, mapGatesOf, gateLabel, needsOf, planOf, decisionPlan, ladderNeed, ladderPlan, confirmOf, setHeld, refused, leftBoard, toYaml, pactoLine, reachOf, readAutonomy, undoPlan, needsYou, clusterLabels, waveFacts, budgetText, undoWrite, outcomeOf, outcomeTone, type DeliveryHistory } from '../../data/api/delivery.ts';
import { ladderDecision, locate, decisionOf, stageOf, lifeOf, refusedOn, handoverOf, withHandover } from '../../data/api/decision.ts';
import { localStamp } from '../../kit/kit.ts';
import { sinceText } from '../../../lib/format.ts';
import DlvDecision from './DlvDecision.svelte';
import ActionConfirm from '../../kit/ActionConfirm.svelte';
import ViewStage from './ViewStage.svelte';
import { ui, toast, clearToast } from '../../ui.svelte.ts';
import { att } from '../../data/attention.svelte.ts';
import { api, type DeliveryOperation } from '../../../lib/api.ts';
import { mFocus, mLayout, pathRows, shortWhy, flipPlay, ladderCode, ladSrc, whereRuns, targetGroups, TG_KEY, movesOn } from './delivery.ts';
import DlvNow from './DlvNow.svelte';
import EnvGrid from './EnvGrid.svelte';
import DlvHistoryView, { PROMOTIONS } from './DlvHistoryView.svelte';
import { auditQuery, AUD_FILTERS } from '../../data/ax/reads.ts';
import type { DeliveryEnvironments, DeliveryInbox } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';
import { fromWire } from '../../data/fact.svelte.ts';
// a served stage fact's rows (step.evaluation, stage.targets) as the client holds it
const W = (rows: string[]) => fromWire({ key: '', total: rows.length, known: true, rows, unit: '', scope: {}, asOf: '' });

// a gate as the environments read serves it, with the list it is drawn in (SegmentGate.group): no block, so the services'
// threshold: what the gate needs, as the server serves it (RC10); a readiness gate's label reads its minimum from it
const gate = (type: string, rule: string, state = 'clear', threshold?: object) => ({ type, rule, state, stages: 2, group: ['soak', 'verify'].includes(type) ? 'after' : 'services', ...(threshold ? { threshold } : {}) });
// Two ladders over one graph: dev → staging → prod and dev → data → prod, the same step gated differently per ladder.
const ENV = {
  asOf: '2026-11-30T10:00:00Z', completeness: 'complete', hiddenClusters: 0,
  // the server's Stage count per environment (counts.byEnvironment): the environment panel says it, never its rows counted
  counts: { paused: 0, failed: 0, frozen: 0, waiting: 0, byEnvironment: [{ environment: 'prod', stages: 2 }] },
  ladders: [
    { id: 'dev>staging>prod', name: 'dev → staging → prod', colour: 0, stations: ['dev', 'staging', 'prod'], provenance: 'declared', source: 'the installation ladder', services: 4,
      segments: [{ from: 'dev', to: 'staging', stages: 2, gates: [gate('check', 'the contract check passes'), gate('impact', 'no consumer breaks', 'holding')] },
        { from: 'staging', to: 'prod', stages: 2, gates: [gate('readiness', 'readiness 70 or more', 'clear', { minScore: 70 }), gate('person', 'one approver who is not the author', 'unknown')] }] },
    { id: 'dev>data>prod', name: 'dev → data → prod', colour: 1, stations: ['dev', 'data', 'prod'], provenance: 'inferred', source: 'the upstream links of 2 Stages', services: 1,
      segments: [{ from: 'dev', to: 'data', stages: 1, gates: [gate('soak', '2 h soak without rollback')] }, { from: 'data', to: 'prod', stages: 1, gates: [] }] },
  ],
  environments: [
    { environment: 'dev', cluster: 'hub', namespace: 'pay-dev', service: 'payments-service', stage: 'pay-dev', verified: true },
    { environment: 'prod', cluster: 'eu-prod', namespace: 'pay', service: 'payments-service', stage: 'pay-prod', verified: true },
    { environment: 'prod', cluster: 'staging-west', namespace: 'pay', service: 'payments-service', stage: 'pay-prod-w', heldUnknown: true, state: 'unknown' },
    { environment: 'prod', cluster: 'eu-prod', namespace: 'orders', service: 'orders-service', stage: 'ord-prod', frozen: true, frozenReason: 'change freeze', state: 'frozen' },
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
// the Stage evaluation the server serves for payments-service in prod over ENV's rows (pkg/facts step.evaluation and
// stage.targets, TestStageEvaluation): eu-prod verified, staging-west unread, so the environment reads unknown, set by it
const PAY_PROD = {
  ev: W(['found=true&tone=unknown&bad=pay%2Fpay-prod-w&frozen=false&running=&held=0']),
  tg: W(['ns=pay&stage=pay-prod&cluster=eu-prod&tone=ok&why=', 'ns=pay&stage=pay-prod-w&cluster=staging-west&tone=unknown&why=unknown%3A+never+counted+as+current']),
};
const INBOX = { held: [
  { namespace: 'pay', name: 'payments-promote-2', service: 'payments-service', stage: 'pay-prod', to: 'sha256:a', toVersion: '1.5.0', question: 'approve the promotion', reason: 'readiness 82, minimum 70', consumers: ['orders-service'], readOnly: false },
  { namespace: 'other', name: 'not-mine', service: 'billing', stage: 's', readOnly: true },
] } as unknown as DeliveryInbox;
const route = (h: string): Route => { const [p, q = ''] = h.split('?'); return { path: p, seg: p.split('/').filter(Boolean), query: new URLSearchParams(q) }; };
import { factsIdle } from '../../data/facts.testkit.ts';
const settle = async () => { await factsIdle(); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('the Delivery data layer', () => {
  it('previews what a waiting change rests on first, and lists a frozen Stage as a held line and a held chip (delivery-11, delivery-13)', () => {
    const fr = [{ environment: 'prod', service: 'orders-service', stage: 'ord-prod', namespace: 'orders', version: '2.0.0', frozenReason: 'change freeze' }] as never;
    const M = modelOf(ENV, { ...INBOX, frozen: fr } as never);
    expect(M.toks.find((t) => t.st === 'waiting')!.pv.slice(0, 3).map((p) => p[0])).toEqual(['Consumers', 'Readiness', 'Waiting for']);
    expect(M.toks.find((t) => t.st === 'waiting')!.pv[0][1]).toBe('orders-service');
    // the held chip is the server's held step (data/api/delivery.test.ts, on the demo server's answers), never the inbox row
    expect(frozenOf(fr)).toEqual([{ key: 'frozen:orders/ord-prod', held: true, acts: [] }]);
    expect(M.needs.at(-1)!.held).toBe(true);
  });

  it('opens the installation ladder proposal as its own decision page, never a link back to Delivery (delivery-03, delivery-04)', () => {
    const l = { proposal: [{ name: 'perf', source: 'namespaces *-perf, 3 found', provenance: 'inferred' }], proposalDigest: 'sha256:p', canConfirm: true, command: 'pacto delivery ladder confirm', asOf: '2026-11-30T10:00:00Z', completeness: 'complete' } as never;
    const M = modelOf(ENV, { ...INBOX, ladder: l } as never);
    expect(M.needs.some((n) => n.key === 'ladder:sha256:p')).toBe(true);
    const D = ladderDecision(l, null);
    expect(D).toMatchObject({ title: 'Add the perf environment', status: 'Waiting for you.', acts: [['ladder:sha256:p', 'Approve']], op: null });
    expect(D.code?.files[0].text).toContain('perf');
  });

  // (round 3, item 3) what passed into each environment today is the served environment.verifiedToday (pkg/facts)
  it('names a chart value source in words (delivery-18)', () => {
    expect(ladSrc('the chart value delivery.environments.ladder')).toBe('declared in the installation settings');
    expect(ladSrc('the installation ladder')).toBe('the installation ladder');
  });

  it('reads the environment graph from the ladders in promotion order: shared environments once, upstreams over every ladder, the rest after', () => {
    const { rungs, ladders } = graphOf(ENV);
    expect(rungs.map((r) => r.id)).toEqual(['dev', 'staging', 'data', 'prod', 'lab']);
    expect(rungs.find((r) => r.id === 'prod')!.ups).toEqual(['staging', 'data']);
    expect(rungs.find((r) => r.id === 'data')!.source).toBe('inferred');
    expect(ladders[0]).not.toHaveProperty('gates');
    expect(mapGatesOf(ENV)[ladders[0].id]['staging>prod'].map((g) => g.label)).toEqual(['readiness 70', 'approval']);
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
    // how many changes move is the served delivery.moving (pkg/facts), never a count the model keeps beside its chips
    expect(M).not.toHaveProperty('movingTotal');
  });

  it('lists only the decisions this person may answer, with Approve and Reject', () => {
    modelOf(ENV, INBOX);
    expect(needsOf(INBOX.held!)[0].acts, 'R17-12: Approve and Reject have one home, the decision page').toEqual([]);
  });

  it('names each decision in a few words by its type: a placement, an autonomy raise, a rollback and a new signer', () => {
    const h = (type: string, extra = {}) => ({ namespace: 'n', name: 'x', service: 'receipts', stage: 's', toVersion: '1.3.0', type: `delivery.pacto.trianalab.io/${type}`, ...extra }) as never;
    expect(needTitle(h('promote'), 'prod')).toBe('receipts 1.3.0 → prod');
    expect(needTitle(h('autonomy-ramp'), 'test')).toBe('receipts: promotes automatically into test');
    expect(needTitle(h('rollback'), 'prod')).toBe('receipts → prod: roll back to 1.3.0');
    expect(needTitle(h('trust'), 'prod')).toBe('receipts: confirm a new signer');
    expect(needTitle(h('promote', { decision: 'accept-unknown' }), 'prod')).toBe('receipts 1.3.0 → prod: accept the unknown');
    expect(needsOf(INBOX.held!)).toEqual([expect.objectContaining({ key: 'pay/payments-promote-2', acts: [], href: '#/delivery/decisions/pay/payments-promote-2' })]);
  });

  it('offers the installation ladder proposal to a person who may confirm it, and plans the command that signs it', () => {
    const l = { proposal: [{ name: 'perf', source: 'namespaces *-perf, 3 found' }], proposalDigest: 'sha256:p', canConfirm: true, command: 'pacto delivery ladder confirm --proposal sha256:p' } as never;
    expect(ladderNeed({ ...(l as object), canConfirm: false } as never)).toBeNull();
    expect(ladderNeed(l)).toMatchObject({ acts: [['ladder:sha256:p', 'Approve']] });
    modelOf(ENV, { ...INBOX, ladder: l } as never);
    expect(ladderPlan('ladder:sha256:p')).toMatchObject({ title: 'Confirm: add the perf environment', signed: true, done: 'Confirmed perf' });
    expect(ladderPlan('ladder:sha256:other')).toBeNull();
  });

  it('reads how far a service goes on its own from its Stages levels, stopping at an environment it cannot read', () => {
    const r = (environment: string, level: string, stage = environment) => ({ environment, level, stage, namespace: 'n', service: 's' }) as never;
    expect(reachOf('s', ['dev', 'staging', 'prod'], [r('dev', 'autonomous'), r('staging', 'auto-nonbreaking'), r('prod', 'advise')])).toEqual({ reach: 1, step: { id: 'raise:n/prod:auto-nonbreaking', label: 'Ask to promote into prod automatically' } });
    expect(reachOf('s', ['dev', 'staging'], [r('dev', 'observe')])).toEqual({ reach: -1, step: { id: 'raise:n/dev:advise', label: 'Ask for “a person approves every change” in dev' } });
    expect(reachOf('s', ['dev', 'staging'], [r('dev', 'autonomous')])).toEqual({ reach: 0, step: null });
    // with the autonomy read, the next step is the level it proposes for that Stage, and none when it proposes none
    expect(reachOf('s', ['dev', 'staging'], [r('dev', 'observe')], new Map([['n/dev', { level: 'auto-nonbreaking', stops: [] }]]))).toEqual({ reach: -1, step: { id: 'raise:n/dev:auto-nonbreaking', label: 'Ask to promote into dev automatically' } });
    expect(reachOf('s', ['dev', 'staging'], [r('dev', 'observe')], new Map())).toEqual({ reach: -1, step: null });
    // a proposal's blockers come before any step: while one stands there is nothing to ask for
    expect(reachOf('s', ['dev', 'staging'], [r('dev', 'observe')], new Map([['n/dev', { level: 'advise', stops: ['s has no contract'] }]]))).toEqual({ reach: -1, step: null, stops: ['s has no contract'] });
  });

  it('reads every Stage\'s autonomy in pages within the read\'s cap of 200, and carries each proposal\'s blockers to the chip', async () => {
    const st = (i: number) => ({ namespace: 'n', stage: `s${i}`, proposal: i === 0 ? { blockers: [{ kind: 'missing-contract', subject: 'billing' }] } : undefined });
    const spy = vi.spyOn(api, 'deliveryAutonomy').mockImplementation(async (q = {}) => {
      expect(q.limit).toBe(200);
      const at = q.offset ?? 0;
      return { stages: Array.from({ length: at ? 50 : 200 }, (_, i) => st(at + i)), page: { total: 250, offset: at, limit: 200, nextOffset: at ? undefined : 200 } } as never;
    });
    const a = await readAutonomy({});
    expect(spy).toHaveBeenCalledTimes(2);
    expect(a.stages).toHaveLength(250);
    spy.mockRestore();
  });

  it('shows the environments and ladders as read in the Code view, with each step\'s gates as the step\'s one evaluation serves them (RC60, RC10)', async () => {
    const gr = (type: string, group: string) => new URLSearchParams({ type, state: 'clear', rule: type, platform: String(group === 'platform'), stages: '2', holds: '0', group }).toString();
    // the served step lists person only: the environments read's readiness gate on that step is no source of the Code view
    serveFacts({ 'ladder.checks|||||dev → staging → prod/staging>prod': { total: 1, known: true, unit: 'gate', rows: [gr('person', 'services')] } });
    const M = modelOf(ENV, INBOX);
    expect(ladderCode(M).files[0].text).toContain('      dev -> staging: being read\n');
    await settleFacts();
    const t = ladderCode(M).files[0].text;
    expect(t).toContain('# The environments and ladders as Pacto read them, as of 2026-11-30T10:00:00Z\nenvironments:\n  - name: dev\n');
    expect(t).toContain('      staging -> prod:\n        - person\n');
    expect(t, 'a step Pacto cannot tell says so, never no gate').toContain('      dev -> staging: unknown\n');
  });

  it('offers the seed the installation settings give, while no platform map is published, as the declaration to publish', () => {
    expect(modelOf(ENV, INBOX).seed).toBeNull();
    const M = modelOf({ ...ENV, ladderSeed: { ladders: [{ name: 'default', path: ['staging', 'prod'] }] } } as never, INBOX);
    expect(M.seed).toEqual({ ladders: [{ name: 'default', path: ['staging', 'prod'] }] });
    const c = ladderCode(M);
    expect(c.files[1]).toMatchObject({ name: 'platform-map.yaml' });
    expect(c.files[1].text).toContain('pacto block publish ladder/platform-map --values platform-map.yaml');
    expect(c.files[1].text).toContain('ladders:\n  - name: default\n');
    expect(ladderCode(modelOf(ENV, INBOX)).files.some((f) => f.name === 'platform-map.yaml')).toBe(false);
  });

  it('glides a chip the live poll moved to another station from where it was, and never one that only reflowed', () => {
    document.body.innerHTML = '<div id="app"><div data-env="prod"><span data-tok="a"></span><span data-tok="b"></span><span data-tok="c"></span></div></div>';
    const [a, b, c] = [...document.querySelectorAll<HTMLElement>('[data-tok]')];
    for (const el of [a, b, c]) { el.getBoundingClientRect = () => ({ left: 10, top: 0 }) as DOMRect; el.animate = vi.fn() as never; }
    flipPlay(new Map([['a', { r: { left: 60, top: 5 } as DOMRect, at: ['staging'] }], ['b', { r: { left: 10, top: 0 } as DOMRect, at: ['staging'] }], ['c', { r: { left: 60, top: 40 } as DOMRect, at: ['staging', 'prod'] }]]));
    expect(a.animate).toHaveBeenCalledWith([{ transform: 'translate(50px, 5px)' }, { transform: 'none' }], expect.objectContaining({ duration: 1100 }));
    expect(b.animate).not.toHaveBeenCalled();
    expect(c.animate).not.toHaveBeenCalled();
    document.body.innerHTML = '';
  });

  it('says the gate in its short words', () => {
    // RC10: from the served threshold, never the rule's words
    expect(gateLabel('readiness', { minScore: 70 })).toBe('readiness 70');
    expect(gateLabel('readiness')).toBe('readiness');
    expect(gateLabel('readiness', { minScore: 70, maxScore: 90 })).toBe('readiness 70–90');
    expect(gateLabel('soak', { window: '2h' })).toBe('soak 2h');
    expect(gateLabel('person')).toBe('approval');
    expect(gateLabel('vuln', { severity: 'critical' })).toBe('vulnerabilities');
    expect(gateLabel('waves', { waves: 3 })).toBe('rollout');
    expect(gateLabel('budget', { budgetMin: 25 })).toBe('rollout');
    // a vulnerability gate keeps the state the server judged from the signed scans
    const E = { ...ENV, ladders: [{ ...ENV.ladders![0], segments: [{ from: 'dev', to: 'staging', stages: 1, gates: [gate('vuln', 'no confirmed critical vulnerability', 'clear')] }] }] } as DeliveryEnvironments;
    expect(mapGatesOf(E)[ENV.ladders![0].id]['dev>staging'][0]).toMatchObject({ label: 'vulnerabilities', state: 'clear' });
  });


  it('orders the graph in columns by depth, on the one scene layout', () => {
    const M = modelOf(ENV, INBOX);
    expect(mLayout({ rungs: M.rungs, lads: M.ladders }).cols).toEqual([['dev', 'lab'], ['staging', 'data'], ['prod']]);
    expect(shortWhy({ why: 'held: readiness 61 below 70' })).toBe('readiness too low'); // R15-fields: no figure read out of the words
  });

  it('says a signed decision in words, never its raw record ID (r4 M5)', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({ approval: 'approval-7f3a9c' })), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      vi.advanceTimersByTime(11000);
      await settleFacts();
      expect(ui.toast).toMatch(/^Signed as .+\. The Audit log keeps the record\.$/);
      expect(ui.toast).not.toContain('approval-7f3a9c');
      // a change the server still holds after the approval says who it waits for (cold test 11 C1)
      confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => ({ operation: { status: { phase: 'Held', message: 'alice answered; the change still waits for platform' } } })) } as never);
      vi.advanceTimersByTime(11000);
      await settleFacts();
      expect(ui.toast).toMatch(/The Audit log keeps the record\. alice answered; the change still waits for platform\.$/);
    } finally { vi.useRealTimers(); }
  });

  it('cold test 13 C7: What will happen lists the infrastructure a promotion creates where it lands', async () => {
    setHeld([{ ...INBOX.held![0], type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:new', from: 'sha256:old' }] as never);
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (_k: string, key: string) => ({ entity: { kind: 'revision' }, revision: { configurations: { items: key.endsWith('sha256:new') ? [{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }] : [] } } }) as never);
    const sp = await decisionPlan('approve:pay/payments-promote-2', async () => OP);
    expect(sp!.plan.slice(0, 2)).toEqual(['payments-service 1.5.0 moves into prod', 'Creates postgresql in prod']);
    setHeld(INBOX.held!);
  });

  it('cold test 14 C5: a database that keeps no backup where the version lands warns in the approve dialog with the Data section\'s sentence', async () => {
    const { forget } = await import('../../data/core.ts'); forget();
    setHeld([{ ...INBOX.held![0], type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:new2', from: 'sha256:old2' }] as never);
    vi.spyOn(api, 'fleetEntities').mockImplementation(async (q?: { kinds?: readonly string[] | null }) => (q?.kinds?.[0] === 'service' ? { entities: [{ label: 'payments-service', key: 'svc-ps' }] } : { entities: [{ label: 'postgresql', key: 'off-pg', family: 'relational' }] }) as never);
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (k: string) => (k === 'service' ? { entity: { kind: 'service' }, service: { publishedRevision: { key: 'rev-ps' } } } : k === 'offering' ? { entity: { kind: 'offering' }, offering: { consumers: { items: [{ consumer: { label: 'payments-service' }, provisioning: [{ entry: 'postgresql', environment: 'prod', phase: 'Ready' }] }] } } } : { entity: { kind: 'revision' }, revision: { configurations: { items: [{ name: 'postgresql', ref: 'oci://r/postgresql:17@sha256:1' }] } } }) as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [{ service: 'payments-service', environment: 'prod' }] } as never);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ policy: null, restore: ['snapshot'], runs: [], environment: 'prod', noBackup: true } as never);
    const sp = await decisionPlan('approve:pay/payments-promote-2', async () => OP);
    const { storesOf, backupFindings, dataSummary } = await import('../../data/api/databox.ts');
    const stores = await storesOf('payments-service');
    expect(stores![0], 'Ready with no backup warns, never the hollow pending circle').toMatchObject({ tone: 'warn', noBackupIn: ['prod'] });
    expect(dataSummary(stores)!.tone, 'the header reads the same tone').toBe('warn');
    // the dialog, the Data section row and the header read one record and say one sentence
    expect(sp!.warns).toEqual([{ text: backupFindings('payments-service', stores, 'prod')[0].text, href: '#/services/payments-service?edit=1&env=prod&focus=postgresql' }]);
    expect(sp!.warns![0].text).toBe('postgresql keeps no backup in prod: if its data is lost there, nothing can bring it back. Add a backup before it runs there.');
    setHeld(INBOX.held!); forget();
  });

  it('plans a decision from the inbox and sends it at once, held on the server for the undo window', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      expect(planOf('approve:pay/payments-promote-2')).toMatchObject({ title: 'Approve: payments-service 1.5.0 to prod', signed: true });
      // the promoter's question reads as what Pacto asks, never under Approvals (r4 M12)
      setHeld([{ ...INBOX.held![0], type: 'delivery.pacto.trianalab.io/promote' }] as never);
      expect(planOf('approve:pay/payments-promote-2')!.facts).toContainEqual(['Pacto asks', 'approve the promotion']);
      setHeld(INBOX.held!);
      expect(planOf('approve:nope/x')).toBeNull();
      // a promotion's approval says who approved it and when it starts
      setHeld(INBOX.held!.map((h) => ({ ...h, type: 'delivery.pacto.trianalab.io/promote' })));
      expect(planOf('approve:pay/payments-promote-2')).toMatchObject({ title: 'Approve: payments-service 1.5.0 to prod', done: expect.stringMatching(/^Approved by \S+$/) });
      expect(planOf('hold:pay/payments-promote-2')).toMatchObject({ title: 'Reject: payments-service 1.5.0 does not go to prod', done: expect.stringMatching(/^Rejected by /) });
      setHeld(INBOX.held!);
      // the dialog lists the gates of the server's step evaluation (RC10) before the signer
      const steps = vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [STEP] } as never);
      const sp = await decisionPlan('approve:pay/payments-promote-2', async () => OP);
      expect(steps).toHaveBeenCalledWith({ namespace: 'pay', operation: 'payments-promote-2' });
      expect(sp!.checks!.map((c) => c.label)).toEqual(['Impact check', 'Readiness minimum', 'Approval']);
      steps.mockRestore();
      expect(sp!.facts!.map(([k]) => k).at(-1)).toBe('Signer');
      const write = vi.fn(async () => ({}));
      const cancel = vi.fn(async () => ({}));
      const undo = vi.fn(async () => ({}));
      const read = vi.fn(async () => null);
      // cold test 13 B1: the decision is sent at once and the server holds it for the window (kit/acting.test.ts)
      const undone = confirmOf('hold:pay/payments-promote-2', { decide: write, cancel, undo, read });
      expect(write).toHaveBeenCalledWith('pay', 'payments-promote-2', 'reject');
      // a write no server held is written already: Undo asks the server for the undo and proposes it
      await undone.undo!();
      expect(undo).toHaveBeenCalledWith('pay', 'payments-promote-2');
      confirmOf('withdraw:pay/payments-promote-2', { decide: write, cancel, undo, read });
      expect(cancel).toHaveBeenCalledWith('pay', 'payments-promote-2');
      // undoing a done change proposes the server's undo
      confirmOf('undo:pay/payments-promote-1', { decide: write, cancel, undo, read });
      expect(undo).toHaveBeenCalledWith('pay', 'payments-promote-1');
    } finally { vi.useRealTimers(); }
  });

  it('says where an approved change went once it leaves the board, never dropping it without a word (cold test 11 C8)', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      const M0 = modelOf(ENV, INBOX);
      const a = confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      const say = vi.fn();
      clearToast(); // no toast showing: the notice stands alone
      leftBoard(M0, [], say);
      expect(say, 'still on the board').not.toHaveBeenCalled();
      leftBoard({ toks: [], needs: [] }, [{ service: 'payments-service', environment: 'prod', version: '1.5.0' }], say);
      expect(say).toHaveBeenCalledWith('payments-service 1.5.0 now runs in prod.', { href: '#/delivery/decisions/pay/payments-promote-2', ms: 8000 });
      leftBoard({ toks: [], needs: [] }, [], say);
      expect(say, 'said once').toHaveBeenCalledTimes(1);
      // a receipt still showing keeps its words: the notice joins it (the live accept of B8 lost its receipt)
      confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      toast('Signed as carol. The Audit log keeps the record.');
      leftBoard({ toks: [], needs: [] }, [{ service: 'payments-service', environment: 'prod', version: '1.5.0' }], say);
      expect(say).toHaveBeenLastCalledWith('Signed as carol. The Audit log keeps the record. payments-service 1.5.0 now runs in prod.', { href: '#/delivery/decisions/pay/payments-promote-2', ms: 8000 });
      // cold test 14 C3: a change that does not run where it was approved to is never said to have left a board
      clearToast();
      confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      leftBoard({ toks: [], needs: [] }, [], say);
      expect(say.mock.lastCall![0]).toBe('payments-service 1.5.0 no longer waits for prod: its record says how it ended.');
      await a.undo!();
    } finally { vi.useRealTimers(); }
  });

  // cold test 14 C3: the notice after an approval is written from its outcome and names the next decision its service waits on
  it('says where an approved version runs now and which approval comes next', async () => {
    vi.useFakeTimers();
    try {
      setHeld([{ namespace: 'test', name: 'wh-1', service: 'webhooks', stage: 'wh-test', toVersion: '1.9.0', readOnly: false }, { namespace: 'prod', name: 'wh-2', service: 'webhooks', stage: 'wh-prod', toVersion: '1.9.0', readOnly: false }] as never);
      const a = confirmOf('approve:test/wh-1', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      const say = vi.fn();
      clearToast();
      leftBoard({ toks: [], needs: [{ key: 'prod/wh-2' } as never] }, [{ service: 'webhooks', environment: 'test', version: '1.9.0' }], say);
      expect(say.mock.lastCall![0]).toBe('webhooks 1.9.0 now runs in test; prod waits for your approval.');
      await a.undo!();
    } finally { vi.useRealTimers(); }
  });

  it('never shows a decision inside the undo window as done: it stays where the server has it and says it is on its way (cold test 11 C1)', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      const w = { decide: vi.fn(async () => ({})), cancel: vi.fn(async () => ({})), undo: vi.fn(async () => ({})), read: vi.fn(async () => null) };
      const M0 = modelOf(ENV, INBOX);
      const a = confirmOf('approve:pay/payments-promote-2', w);
      let M = needsYou(M0);
      // the row stays, without its buttons, so no count moves before the server stored it
      expect(M.needs.map((n) => [n.key, n.acts])).toEqual([['pay/payments-promote-2', []]]);
      expect(M.toks[0]).toMatchObject({ id: 'payments-service@1.5.0', st: 'waiting', why: 'Your approval sends when the Undo window closes; nothing is signed yet' });
      await a.undo!();
      M = needsYou(M0);
      expect(M.needs[0].href, 'R17-12: it opens its decision page again, the one home of Approve').toBe('#/delivery/decisions/pay/payments-promote-2');
      expect(M.toks[0].st).toBe('waiting');
      confirmOf('hold:pay/payments-promote-2', w);
      expect(needsYou(M0).toks[0]).toMatchObject({ st: 'waiting', why: expect.stringMatching(/^Your rejection sends/) });
      vi.advanceTimersByTime(11000);
      await Promise.resolve(); await Promise.resolve();
      // once written the server's answer replaces the window's
      expect(needsYou(M0).toks[0].st).toBe('waiting');
    } finally { vi.useRealTimers(); }
  });
});

const OPO = {
  metadata: { namespace: 'pay', name: 'payments-promote-2' },
  spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'pay-prod', facet: 'pointer', actor: { user: 'bob' } },
  status: { phase: 'Held', question: 'approve the promotion', plan: { intentDigest: 'd', type: 't', toVersion: '1.5.0', predicted: 'Held', floor: { human: true, decision: 'approve', owners: ['payments'], consumers: ['orders-service'] }, verdicts: [{ gate: 'impact', phase: 'pre', result: 'Pass', message: 'no consumer breaks' }, { gate: 'readiness', phase: 'pre', result: 'Unknown' }] } },
};
// the step the server evaluates for OP (GET /api/delivery/steps): the decision page, its dialog and the Stage read it
const STEP = { namespace: 'pay', stage: 'payments', service: 'payments-service', environment: 'prod', operation: 'payments-promote-2', candidate: '1.5.0', condition: 'waiting', waits: '1.5.0', state: 'waiting', approve: true,
  next: '1.5.0 waits for a person to approve it into prod.', path: ['dev', 'staging', 'prod'], approvals: [], counts: { total: 3, pass: 0, fail: 0, unknown: 2, waiting: 1, accepted: 0, notRun: 0, platform: 0, after: 0 },
  gates: [{ type: 'impact', rule: 'No consumer breaks', in: true, result: 'unknown', reason: 'Pacto could not tell', platform: false }, { type: 'readiness', rule: 'The declared readiness meets its minimum score', in: true, result: 'unknown', reason: 'Pacto could not tell', platform: false }, { type: 'person', rule: 'A person approves', in: true, result: 'waiting', reason: 'Waits for a person from team payments', platform: false }] } as never;
const OP = { operation: OPO, actions: ['approve', 'reject', 'cancel'], environment: 'prod', explanation: { summary: 'waits for a person', verdicts: OPO.status.plan.verdicts } } as unknown as DeliveryOperation;

describe('a decision and a Stage', () => {
  it('finds the operation an address names: as ns/name, or by name through the inbox, the moving changes and held Stages', () => {
    expect(locate('pay/x', ENV, null)).toEqual({ ns: 'pay', name: 'x' });
    expect(locate('payments-promote-2', ENV, INBOX)).toEqual({ ns: 'pay', name: 'payments-promote-2' });
    expect(locate('orders-promote-1', ENV, null)).toEqual({ ns: 'ord', name: 'orders-promote-1' });
    expect(locate('nope', ENV, INBOX)).toBeNull();
  });

  it('folds the cause of a verdict that could not complete a call into its proof', () => {
    // the server lists a provider check the step draws no gate for in its own name, with the failed call as its cause
    const health = { type: 'verify', name: 'health', rule: 'health', in: true, result: 'unknown', reason: "reading spans from Mira: the call failed; the verdict's cause says why", cause: 'dial tcp 10.0.0.1:5000: connect: connection refused', platform: false };
    const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null, { step: { ...(STEP as object), gates: [health] } as never });
    expect(D.checks!.map((c) => c.text), 'the words stay plain (cold test 10 B4)').toContain("Health: reading spans from Mira: the call failed; the verdict's cause says why");
    expect(D.checks!.find((c) => c.gate === 'health')?.cause, 'the failed call is kept beside them').toBe('dial tcp 10.0.0.1:5000: connect: connection refused');
  });

  it('reads a held operation as a decision: the facts it rests on, unknown gates kept unknown, and who may decide', () => {
    const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null);
    expect(D.title).toBe('payments-service 1.5.0 to prod');
    expect(D.waits).toBe('Waiting for you because prod needs a person from team payments to approve.');
    expect(D.where.map((s) => [s.name, s.state])).toEqual([['dev', 'ok'], ['staging', 'ok'], ['prod', 'wait']]);
    expect(D.facts).toContainEqual(['Proposed by', 'bob']);
    expect(D.acts.map((a) => a[1])).toEqual(['Approve', 'Reject']);
    expect(D.withdraw).toBe('withdraw:pay/payments-promote-2');
    // the server offers no decision: no button, and the refusal says why
    const own = decisionOf({ ...OP, actions: ['cancel'], decisionRefusal: 'OwnChange' } as DeliveryOperation, modelOf(ENV, INBOX), ENV, null);
    expect([own.acts, own.refusal, own.whyYou]).toEqual([[], 'OwnChange', 'You proposed it, so you may not decide it. You can withdraw it.']);
    expect(decisionOf({ ...OP, actions: [] } as DeliveryOperation, modelOf(ENV, INBOX), ENV, null).withdraw).toBe('');
    // the signer is who the apiserver says is signed in; an agent is told a person decides
    const ag = decisionOf(OP, modelOf(ENV, INBOX), ENV, null, { caller: { user: 'ci-bot', class: 'agent' } as never, trust: { ruleSource: 'rule' } as never });
    expect(ag.facts).toContainEqual(['Signer', 'ci-bot (agent)']);
    expect(ag.facts).toContainEqual(['Signer rule', "the installation's publisher rule"]); // in words, never the enum
    expect(ag.whyYou).toBe('You are an agent: you may prepare this decision, and a person decides it. Ask a person to decide it.'); // the served words (R15-fields)
    expect(decisionOf(OP, modelOf(ENV, INBOX), ENV, null).facts).toContainEqual(['Signer', 'unknown: Pacto could not read who is signed in']);
    // a done change offers Roll back (M15l services P4); one already undone does not
    const done = { ...OP, operation: { ...OPO, status: { ...OPO.status, phase: 'Concluded', outcome: 'Succeeded' } } } as unknown as DeliveryOperation;
    expect(decisionOf(done, modelOf(ENV, INBOX), ENV, null).acts).toEqual([['undo:pay/payments-promote-2', 'Roll back']]);
    expect(decisionOf({ ...done, undoneBy: { actor: 'x' } } as unknown as DeliveryOperation, modelOf(ENV, INBOX), ENV, null).acts).toEqual([]);
  });

  it('says where a change is in plain words: a step still ahead is pending, never a green check (cold test 4 C2)', () => {
    const at = { ...OP, environment: 'staging' } as unknown as DeliveryOperation;
    const D = decisionOf(at, modelOf(ENV, INBOX), ENV, null);
    expect(D.where.map((x) => [x.name, x.state, x.sub])).toEqual([['dev', 'ok', ''], ['staging', 'wait', 'waits for your approval'], ['prod', 'pending', 'next, after its gate']]);
    expect(glyphOf('pending'), 'the pending step has a glyph of its own').toBeTruthy();
    expect(glyphOf('pending')).not.toBe(glyphOf('ok'));
    expect(D.why).toBe('payments-service 1.5.0 waits for your approval to move into staging');
  });

  it('reads the Approve at once as on its way, never as done before the server stored it (cold test 4 C2, cold test 11 C1)', async () => {
    vi.useFakeTimers();
    try {
      setHeld(INBOX.held!);
      const a = confirmOf('approve:pay/payments-promote-2', { decide: vi.fn(async () => ({})), cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
      const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null);
      expect(D.status).toBe('Your approval sends when the Undo window closes; nothing is signed yet.');
      expect(D.why).toBe('payments-service 1.5.0: your approval sends when the Undo window closes; nothing is signed yet');
      expect(D.st).toBe('waiting');
      expect(D.acts).toEqual([]);
      expect(D.where.find((x) => x.name === 'prod')).toMatchObject({ state: 'wait', sub: 'your approval is on its way' });
      await a.undo!();
    } finally { vi.useRealTimers(); }
  });

  it('draws a change on its way with its own mark, never the unknown ? (cold test 11 m4)', () => {
    const moving = { ...OP, actions: [], operation: { ...OPO, status: { ...OPO.status, phase: 'Running', question: '' } } } as unknown as DeliveryOperation;
    const D = decisionOf(moving, modelOf(ENV, INBOX), ENV, null);
    expect(D.where.find((x) => x.name === 'prod')).toMatchObject({ state: 'run', sub: 'running' });
  });
  it('a finished decision keeps its version and says where it runs, in plain words (r4 M7, r4 M12)', () => {
    const plan = { ...OPO.status.plan, toVersion: undefined };
    const done = { ...OP, versions: { 'sha256:f42680967ff6aa': '1.5.0' }, operation: { ...OPO, status: { ...OPO.status, phase: 'Concluded', outcome: 'Succeeded', plan, pointer: { after: 'sha256:f42680967ff6aa' } } } } as unknown as DeliveryOperation;
    const blame = { digest: 'sha256:f42680967ff6aa', completeness: 'partial', change: { actor: 'system:serviceaccount:pacto-system:pacto-operator-delivery' } } as never;
    const D = decisionOf(done, modelOf(ENV, INBOX), ENV, blame);
    expect(D.title).toBe('payments-service 1.5.0 to prod');
    expect(D.why).toBe('1.5.0 runs in prod');
    expect(D.facts).toContainEqual(['Running now', '1.5.0, put there by Pacto']);
  });

  // cold test 16 C3: one delivery-state record: while it moves, the headline, the attribution and the line agree on who
  // approved it and that it is still on its way
  it('reads a moving change as moving, approved by the person, never as running and put there by Pacto', () => {
    const moving = { ...OP, actions: [], operation: { ...OPO, status: { ...OPO.status, phase: 'Verifying', question: '', approvals: [{ by: 'oidc:alice@example.com', decision: 'approve' }] } } } as unknown as DeliveryOperation;
    const blame = { digest: 'sha256:f42680967ff6aa', completeness: 'partial', change: { actor: 'system:serviceaccount:pacto-system:pacto-operator-delivery' } } as never;
    session.data = { name: 'Alice', user: 'alice@example.com' } as never;
    const D = decisionOf(moving, modelOf(ENV, INBOX), ENV, blame);
    expect(D.st).toBe('moving');
    expect(D.status).toMatch(/^Moving prod to 1\.5\.0, approved by Alice\.$/);
    expect(D.why).toBe(D.status.replace(/\.$/, ''));
    expect(D.facts.find(([k]) => k === 'Running now')?.[1]).toMatch(/^1\.5\.0 is arriving, approved by Alice$/);
    expect(JSON.stringify(D.facts)).not.toContain('put there by Pacto');
    // done, the change that put it there names who approved it
    const done = { ...moving, operation: { ...moving.operation, status: { ...moving.operation!.status, phase: 'Concluded', outcome: 'Succeeded' } } } as unknown as DeliveryOperation;
    const blame2 = { digest: 'sha256:f42680967ff6aa', completeness: 'partial', change: { actor: 'system:serviceaccount:pacto-system:pacto-operator-delivery', approvals: [{ by: 'oidc:alice@example.com', decision: 'approve' }] } } as never;
    expect(decisionOf(done, modelOf(ENV, INBOX), ENV, blame2).facts.find(([k]) => k === 'Running now')?.[1]).toMatch(/approved by Alice$/);
    session.data = null;
  });
  it('a done step hands over to the next one in words from the data (cold test 4 C2)', () => {
    const done = { ...decisionOf(OP, modelOf(ENV, INBOX), ENV, null), st: 'done' as const, env: 'test', svc: 'payments-service', ver: '1.5.0' };
    // the next step's operation can carry the same name in another namespace: the address names both
    const inbox = { held: [{ namespace: 'pay', name: 'payments-promote-2', service: 'payments-service', stage: 'pay-prod', toVersion: '1.5.0', readOnly: false }, { namespace: 'prod', name: 'payments-promote-2', service: 'payments-service', stage: 'pay-prod', toVersion: '1.5.0', readOnly: false }] } as unknown as DeliveryInbox;
    const next = handoverOf(done, inbox, () => 'prod');
    expect(next).toEqual({ text: 'Test is done; prod now needs your approval', href: '#/delivery/decisions/prod/payments-promote-2', env: 'prod', sub: 'waits for your approval', label: 'Open the next decision' });
    // cold test 12 M1: the prod box reads what the heading says
    expect(withHandover([{ name: 'test', sub: 'runs here', state: 'ok' }, { name: 'prod', sub: 'next, after its gate', state: 'pending' }], next)).toEqual([{ name: 'test', sub: 'runs here', state: 'ok' }, { name: 'prod', sub: 'waits for your approval', state: 'wait' }]);
    expect(withHandover([{ name: 'prod', sub: '', state: 'pending' }], null)).toEqual([{ name: 'prod', sub: '', state: 'pending' }]);
    expect(handoverOf({ ...done, st: 'waiting' }, inbox, () => 'prod')).toBeNull();
    expect(handoverOf(done, { held: [] } as unknown as DeliveryInbox, () => 'prod')).toBeNull();
    // cold test 15 C3: an approved step still moving hands over too: to the next decision when one waits, else it says where
    // the version goes next
    const moving = { ...done, st: 'moving' as const, where: [{ name: 'test' }, { name: 'prod' }] };
    expect(handoverOf(moving, inbox, () => 'prod')?.text).toBe('Test is moving to 1.5.0; prod now needs your approval');
    // cold test 16 C3: nothing can be done in prod yet, so no action is offered until one is actionable
    expect(handoverOf(moving, { held: [] } as unknown as DeliveryInbox, () => 'prod')).toEqual({ text: 'Test is moving to 1.5.0; prod comes next, after its gate', href: '', env: 'prod', sub: 'next, after its gate', label: '' });
    expect(handoverOf({ ...moving, where: [{ name: 'test' }] }, { held: [] } as unknown as DeliveryInbox, () => 'prod')).toBeNull();
  });

  it('plans an undo from the server and says when there is nothing to undo', async () => {
    const ask = vi.fn(async () => ({ kind: 'rollback', command: 'pacto delivery undo x', plan: { to: 'sha256:a', predicted: 'Applied', next: ['roll back to 1.4.0'] }, versions: { 'sha256:a': '1.4.0' } }));
    expect(await undoPlan('undo:pay/x', ask as never)).toMatchObject({ title: 'Roll back to 1.4.0', plan: ['roll back to 1.4.0'], signed: true });
    expect(await undoPlan('undo:pay/x', (async () => ({ note: 'the Stage moved on' })) as never)).toMatchObject({ signed: false, impact: 'the Stage moved on' });
  });

  it('writes the Operation as YAML for the Code view, quoting what YAML would misread', () => {
    expect(toYaml({ kind: 'Operation', spec: { stage: 'pay-prod', actor: { user: 'bob', groups: ['a', 'b'] }, reason: 'x: y', n: '1.5', empty: '' } }).trimStart()).toBe(
      'kind: Operation\nspec:\n  stage: pay-prod\n  actor:\n    user: bob\n    groups:\n      - a\n      - b\n  reason: "x: y"\n  n: "1.5"');
  });

  it('opens the prompt for a person when an agent is refused AgentsMayNotApprove', () => {
    setHeld(INBOX.held!);
    refused(Object.assign(new Error('agents cannot approve'), { code: 'AgentsMayNotApprove' }), 'approve:pay/payments-promote-2');
    expect(ui.dialog).toMatchObject({ kind: 'prompt', spec: { person: true } });
    expect(ui.toast).toBe('Not signed: AgentsMayNotApprove: agents cannot approve');
    ui.dialog = null;
  });

  it('names how a change ended the same way on History and on a Stage, for every Operation phase and outcome', () => {
    // no outcome yet, verified or not: in flight, never shipped (outcomeOf reads no phase)
    for (const verification of [undefined, 'Verified']) expect(outcomeOf({ verification })).toBe('');
    // the bucket each one lands in, as the server's HistoryCounts.count buckets it (delivery_history_counts_test.go)
    const cases: [string, string | undefined, string, string, string][] = [
      ['Succeeded', 'Verified', 'verified', 'ok', 'verified'], ['Succeeded', 'AcceptedUnknown', 'unverified', 'warn', 'unverified'], ['Succeeded', 'Unverified', 'unverified', 'warn', 'unverified'], ['Succeeded', undefined, 'unverified', 'warn', 'unverified'],
      ['Failed', 'Unverified', 'failed', 'err', 'refused'], ['Failed', undefined, 'failed', 'err', 'refused'], ['Errored', undefined, 'failed', 'err', 'refused'], ['Rejected', undefined, 'refused', 'err', 'refused'],
      ['Cancelled', undefined, 'cancelled', 'unknown', 'ended'], ['Expired', undefined, 'expired', 'unknown', 'ended'], ['Superseded', undefined, 'superseded', 'unknown', 'ended'], ['Witnessed', undefined, 'witnessed', 'unknown', 'ended'],
    ];
    for (const [outcome, verification, word, tone] of cases) {
      const o = outcomeOf({ outcome, verification });
      expect([outcome, verification, o, outcomeTone(o)]).toEqual([outcome, verification, word, tone]);
    }
    // the demo's B1/B2: payments 2.4.0 promoted into prod, failed its health check, and the promoter put 2.3.0 back by itself
    const H = { versions: { 'sha256:a': '2.4.0', 'sha256:b': '2.3.0' }, histories: [{ stage: { service: { name: 'payments' }, environment: 'prod' }, entries: [
      { type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:a', outcome: 'Failed', verification: 'Unverified', actor: 'pay-agent', actorClass: 'agent', finished: '2026-11-28T09:00:00Z' },
      { type: 'delivery.pacto.trianalab.io/rollback', to: 'sha256:b', outcome: 'Succeeded', verification: 'Verified', actor: 'pacto-promoter', actorClass: 'controller', finished: '2026-11-29T09:05:00Z' },
      { type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:a', phase: 'Held', actor: 'pay-agent', actorClass: 'agent', since: '2026-11-30T09:10:00Z' },
    ] }] } as unknown as DeliveryHistory;
    expect(stageOf('payments', 'prod', ENV, H).hist.map((h) => [h.ver, h.rollback, h.outcome, h.by])).toEqual([
      ['2.4.0', false, '', 'pay-agent'], ['2.3.0', true, 'verified', 'automatic'], ['2.4.0', false, 'failed', 'pay-agent'],
    ]);
  });

  it('reads a Stage: its targets at their own state, where it comes from, its promotions, and Pacto seeing none as unknown', () => {
    const H = { versions: { 'sha256:a': '1.5.0' }, histories: [{ entries: [{ type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:a', outcome: 'Succeeded', verification: 'Verified', actor: 'ana', actorClass: 'human', finished: '2026-11-30T09:00:00Z' }] }] } as unknown as DeliveryHistory;
    const S = stageOf('payments-service', 'prod', ENV, H, PAY_PROD);
    expect(S.targets!.map((t) => [t.label, t.tone])).toEqual([['eu-prod · pay-prod', 'ok'], ['staging-west · pay-prod-w', 'unknown']]);
    expect(S.tone).toBe('unknown');
    expect(S.hist).toEqual([{ op: '', ver: '1.5.0', rollback: false, outcome: 'verified', by: 'ana', date: '2026-11-30' }]);
    expect(stageOf('ghost', 'prod', ENV, null)).toMatchObject({ found: false, tone: 'unknown', headline: 'Pacto sees no Stage of ghost in prod: unknown, not absent.' });
    // survivor 5: targets Pacto cannot tell are unknown (null), never a Stage placed nowhere
    expect(stageOf('ghost', 'prod', ENV, null).targets).toBeNull();
    expect(stageOf('s', 'prod', ENV, null, { tg: fromWire({ key: 'stage.targets', total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' } as Parameters<typeof fromWire>[0]) }).targets).toBeNull();
    expect(stageOf('s', 'prod', ENV, null, { tg: W([]) }).targets).toEqual([]);
    expect(stageOf('payments-service', 'prod', ENV, H, { ...PAY_PROD, progress: { summary: 'Waits for a person.' } as never }).progress).toBe('Waits for a person.');
    // the level a target's Stage runs at, '' where the read does not state one
    const lv = (level?: string) => stageOf('s', 'prod', { ...ENV, environments: [{ service: 's', environment: 'prod', namespace: 'n', stage: 'st', level }] } as never, null, { ev: W(['found=true&tone=unknown']), tg: W([`ns=n&stage=st&tone=unknown&level=${level ?? ''}`]) }).targets![0];
    expect(lv('advise')).toMatchObject({ level: 'advise' });
    expect(lv()).toMatchObject({ level: '' });
  });

  it('reads the running artifact lifecycle on a Stage in words, and nothing when it is not read', () => {
    const L = { version: '1.5.0', digest: 'sha256:a', signature: 'signed', completeness: 'complete', stages: [{ namespace: 'pay', stage: 'pay-prod', verified: 'Verified', offered: true, completeness: 'complete', events: [{ role: 'arrived', finished: '2026-11-30T09:00:00Z' }] }] } as never;
    expect(lifeOf(L, 'pay', 'pay-prod')).toBe(`1.5.0: arrived ${localStamp('2026-11-30T09:00:00Z')}, verification verified, offered downstream, signed`);
    expect(lifeOf(null, 'pay', 'pay-prod')).toBe('');
    expect(lifeOf(L, 'pay', 'other')).toBe('');
  });
});

describe('Delivery pages', () => {
  let app: ReturnType<typeof mount> | undefined;
  // each test serves its own facts: a serveFacts spy never outlives the test that set it
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });

  it('r4 C1, R11-01: To decide lists the served rows in its stated order (DECIDE_ORDER) and marks the decision a newer version replaced', async () => {
    const d = (svc: string, ver: string, env: string) => ({ key: `${env}/${svc}-${ver}`, svc, ver, env, type: 'delivery.pacto.trianalab.io/promote', title: `${svc} ${ver}`, why: 'Waiting for a person.', href: '#/x', acts: [['approve:x', 'Approve']] as [string, string][] });
    att.input = servedAll({ agent: false, label: 'x', findings: [], waits: [], decisions: [d('payments-webhooks', '1.8.0', 'prod'), d('payments-service', '2.2.0', 'prod'), d('payments-webhooks', '1.9.0', 'test')], drafts: [], ciGap: null, decideRows: asRows('prod/payments-service-2.2.0 payments-service 2.2.0 prod', 'test/payments-webhooks-1.9.0 payments-webhooks 1.9.0 test'), mine: new Set(['payments-webhooks@1.9.0']) });
    try {
      // the count is the served todo.decide (pkg/facts: a replaced promotion counts nothing), as GET /api/facts answers it
      serveFacts({ 'todo.decide': { total: 2, known: true, rows: ['prod/payments-service-2.2.0', 'test/payments-webhooks-1.9.0'], unit: 'decision' } });
      app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery') } });
      await settle();
      // R11-01: the list is todo.decide's rows (its set and count), read in the order the page states (DECIDE_ORDER, inDecideOrder):
      // the reader's own change first; the replaced decision follows the newer one it names
      expect([...document.querySelectorAll('#todo-rail .mq-t')].map((a) => a.textContent)).toEqual(['payments-webhooks 1.9.0', 'payments-webhooks 1.8.0', 'payments-service 2.2.0']);
      expect(document.querySelector('#todo-rail [data-newer]')!.textContent).toBe('Replaced by 1.9.0, which ships its changes too: no separate approval needed');
      // cold test 17 C16: the replaced decision is listed and never counted, so the count agrees with the badge
      expect(document.querySelector('#todo-rail #mq-n'), 'the decide list counts nothing').toBeNull();
      expect(document.querySelectorAll('#todo-rail [data-mq-review]').length).toBe(2);
    } finally { att.input = null; }
  });

  it('draws Now in order: To decide beside the ladders live, then Moving now, gates on their steps and chips', async () => {
    // the served row is the decision's operation (namespace/name, then its service, version and environment)
    // (round 3, items 7 and 9) Moving now is the served delivery.moving and its rows; the ladders heading the served ladders;
    // a step's gates the served ladder.checks
    const gr = (type: string, state: string) => new URLSearchParams({ type, state, rule: type, platform: 'true', stages: '2', holds: '0', group: 'platform' }).toString();
    serveFacts({ 'todo.decide': { total: 1, known: true, rows: ['pay/payments-promote-2 payments-service 1.5.0 prod'], unit: 'decision' }, 'delivery.temporary': { total: 2, known: true, rows: ['preview-a', 'preview-b'], unit: 'temporary environment' },
      'delivery.moving': { total: 1, known: true, rows: ['ord/orders-promote-1'], unit: 'change' }, 'delivery.waiting': { total: 0, known: true, rows: [], unit: 'change' }, ladders: { total: 2, known: true, rows: ['dev → staging → prod', 'dev → data → prod'], unit: 'ladder' },
      'ladder.checks|||||dev → staging → prod/staging>prod': { total: 2, known: true, rows: [gr('readiness', 'clear'), gr('person', 'unknown')], unit: 'gate' } });
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery') } });
    await settleFacts();
    expect([...document.querySelectorAll('main h2, body > h2, section > h2, aside > h2, .lm-top h2')].map((h) => h.id).filter(Boolean)).toEqual(['mq-h', 'lm-h', 'nm-h']);
    expect(document.querySelector('#mq-h')!.textContent).toMatch(/^To decide\b/);
    // each row links to its decision page, where Approve and Reject are (flow audit C2, D7)
    expect(document.querySelector('#todo-rail [data-act]')).toBeNull();
    expect([...document.querySelectorAll('#todo-rail [data-mq-review]')].map((b) => b.textContent)).toEqual(['Review']);
    expect(document.querySelector('#dl-moving')!.textContent).toContain('orders-service 2.0.0 → staging');
    expect(document.querySelector('#lm-h')!.textContent).toBe('Ladders'); // one figure, one place: Build counts the ladders
    expect(document.querySelector('.lm-def')!.textContent).toBe('Edit ladders in Build');
    expect(document.querySelector('.lm-def')!.getAttribute('title')).toBe('A ladder is the order a change moves through environments.');
    // B2 (cold test 3): the key reads the step badges in plain words, and Agent prompt says what it opens
    // R6-04 (RC12): the key explains the badge without a sample number that reads as a count
    expect(document.querySelector('.lm-key [data-leg="wait"]')!.textContent).toBe('⧗changes wait at a step: the number beside it says how many');
    expect(document.querySelector('.lm-key [data-leg="checks"]')!.textContent).toBe('nchecks a change passes on a step');
    // one agent entry per screen: the page header's Ask an agent, so the rail's list header draws none
    expect(document.querySelector('#todo-rail .apb')).toBeNull();
    expect(document.querySelectorAll('main .apb').length).toBeLessThanOrEqual(1);
    // the metro map: each environment one station, one legend entry per ladder, the list for phones
    expect([...document.querySelectorAll('.mt-map .mt-st.lm-n')].map((n) => (n as HTMLElement).dataset.env)).toEqual(['dev', 'staging', 'data', 'prod', 'lab']);
    expect([...document.querySelectorAll('.mt-leg .mt-lb')].map((b) => (b as HTMLElement).dataset.mhl)).toEqual(['dev>staging>prod', 'dev>data>prod']);
    expect(document.querySelectorAll('.mt-list .mt-sb[data-mst]').length).toBe(5);
    expect(document.querySelectorAll('.mt-lines .mt-l path.mt-p').length).toBe(4);
    // one gate per type on each step, the step named on the port (the step chip, hidden until mtPlace folds the step, lists them again)
    expect([...document.querySelectorAll('[data-edge="staging>prod"]:not(.mt-sfold) .lm-g')].map((g) => (g as HTMLElement).dataset.gate)).toEqual(['prod|readiness|staging', 'prod|person|staging']);
    expect(document.querySelector('[data-env="prod"] .lm-park [data-tok="payments-service@1.5.0"][data-from="staging"]')!.className).toBe('tk tk-waiting you');
    expect(document.querySelector('[data-env="staging"] .lm-tks [data-tok="orders-service@2.0.0"] .tk-p i')!.getAttribute('style')).toBe('inline-size: 33%;');
    expect(document.querySelectorAll('#todo-rail [data-mq-review]').length).toBe(1);
    expect(document.querySelector('#todo-rail [data-mq-review="pay/payments-promote-2"]')!.className).toBe('btn sm primary');
    expect(document.querySelector('[data-env="temporary"] .lm-nc')!.textContent).toBe('2');
    expect(document.querySelector('.pself summary')!.textContent).toBe('pacto-systemPacto itself · 5.0.0 applied'); // the fold lists its services, its line counts none
    // read-only: no field, select or removal anywhere on the page (the tabs' own section picker, kit/Tabs, navigates)
    expect([...document.querySelectorAll('main input, main select, input:not([type=search]), select, [data-grm], [data-env-del], [data-ld-del]')].filter((e) => !e.closest('.tabs-pick')).length).toBe(0);
  });

  // one figure, one place (2026-12-29): the line no longer counts the services its fold lists
  it('names the Pacto itself fold by its hub and the version its services run', () => {
    const st = (service: string, version: string, verified = true) => ({ service, environment: 'prod', version, verified });
    expect(pactoLine({ namespace: 'pacto-system', hub: 'production', stages: [st('a', '5.0.0'), st('b', '5.0.0')] })).toBe('Pacto itself, on hub production · 5.0.0 applied');
    expect(pactoLine({ namespace: 'pacto-system', hub: '', stages: [st('a', '5.0.0'), st('b', '5.0.0', false)] })).toBe('Pacto itself · 5.0.0 not verified yet');
    expect(pactoLine({ namespace: 'pacto-system', hub: '', stages: [st('a', '5.0.0'), st('b', '4.9.0')] })).toBe('Pacto itself · versions 5.0.0, 4.9.0');
    expect(pactoLine({ namespace: 'pacto-system', hub: '', stages: [st('a', '')] })).toBe('Pacto itself · version unknown');
  });

  it('draws the Showing filter and the Pacto itself fold on Now only, never on the Stages and autonomy tabs', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery'), teams: ['payments'] } });
    await settle();
    expect(document.querySelectorAll('.ph .show-btn, .pself').length).toBe(2);
    unmount(app); document.body.innerHTML = '';
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery/stages'), teams: ['payments'] } });
    await settle();
    expect(document.querySelectorAll('.show-btn, .pself').length).toBe(0);
  });

  it('zooms to one ladder: only its stations lit and its steps in order in the card', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery?focus=ladder:dev>data>prod') } });
    await settle();
    expect(document.querySelector('.mt-st[data-env="staging"]')!.classList.contains('off')).toBe(true);
    expect(document.querySelector('.mt-st[data-env="data"]')!.classList.contains('off')).toBe(false);
    expect([...document.querySelectorAll('.mt-card .mt-steps li .t1')].map((e) => e.firstChild!.textContent!.trim())).toEqual(['dev', 'data', 'prod']);
    expect(document.querySelector('.mt-map')!.getAttribute('aria-hidden')).toBe('true');
  });

  it('zooms to one environment with its Audit log section folded in the card', async () => {
    // the card's Stage count is the served delivery.stages of prod (pkg/facts over the delivery read)
    serveFacts({ 'delivery.stages': { total: 2, known: true, rows: ['a prod (ns/a)', 'b prod (ns/b)'], unit: 'Stage' }, 'services.staged': { total: 2, known: true, rows: ['orders-service', 'payments-service'], unit: 'service' } });
    location.hash = '#/delivery?focus=env:prod';
    app = mount(DlvNow, { target: document.body, props: { M: modelOf(ENV, INBOX), route: route('/delivery?focus=env:prod') } });
    await settle();
    // the card counts what the map counts, its Stages, and lists them in sight, each linked to its service (cold test 3, C13)
    const n = document.querySelectorAll('.mt-card [data-env-stage]').length;
    expect(n, 'its Stages are listed outside the folds').toBeGreaterThan(0);
    expect(document.querySelector('.mt-card [data-env-stage]')!.closest('details'), 'in sight').toBeNull();
    expect(document.querySelector('.mt-card .mt-ch')!.textContent).toBe(`prod Environment · ${n} ${n === 1 ? 'Stage' : 'Stages'}`);
    expect(document.querySelector<HTMLAnchorElement>('.mt-card [data-env-stage] a')!.getAttribute('href')).toMatch(/^#\/services\//);
    expect(document.querySelector('.mt-card .aud-mini.aud-fold')!.getAttribute('data-aud-ref')).toBe('environment/prod');
    // the environment never borrows a moving change's service for its Operations (#600 M15l): each Stage holds its own
    expect(document.querySelector('.mt-card .ops')).toBeNull();
  });

  it('shows no Operations for a quiet environment rather than borrowing a service', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf({ ...ENV, moving: [] }, null), route: route('/delivery?focus=env:lab') } });
    await settle();
    expect(document.querySelector('.mt-card .mt-ch')).not.toBeNull();
    expect(document.querySelector('.mt-card .ops')).toBeNull();
  });

  it('says a partial answer leaves what is missing unknown', async () => {
    // it serves no fact and its attention model holds no decision, by its own table and model: never a spy or an attention
    // answer a test before it left, nor a real request racing settle (an unknown To decide with items draws them under its
    // unknown figure)
    serveFacts({});
    att.input = servedAll({ agent: false, label: 'x', findings: [], waits: [], decisions: [], drafts: [], ciGap: null, mine: new Set<string>() });
    try {
      app = mount(DlvNow, { target: document.body, props: { M: modelOf({ ...ENV, completeness: 'partial', hiddenClusters: 2 }, null), route: route('/delivery') } });
      await settle();
      expect(document.querySelector('.callout.warn')!.textContent).toBe('This answer is partial: 2 clusters you cannot read. A change missing here is unknown, not absent.');
      // R12-02: the To decide this test serves no fact for reads unknown, never "Nothing to decide"
      expect(document.querySelector('#todo-rail')!.textContent).toContain('How many wait is unknown');
      expect(document.querySelector('#todo-rail')!.textContent).not.toContain('Nothing to decide.');
    } finally { att.input = null; }
  });

  it('draws no promotion order when no ladder is declared', async () => {
    app = mount(DlvNow, { target: document.body, props: { M: modelOf({ ...ENV, ladders: [], moving: [] }, null), route: route('/delivery') } });
    await settle();
    expect(document.querySelector('#lm-h')!.textContent).toBe('Environments, no promotion order');
    // the same scene, its stations in one row (W5 P1: no second, flat renderer)
    const st = [...document.querySelectorAll<HTMLElement>('.metro .mt-st[data-env]')];
    expect(st).toHaveLength(3);
    expect(new Set(st.map((e) => e.style.top)).size).toBe(1);
  });

  it('lists the refused attempts on a decision, who and when, from the Audit log about its service (#600 M15r)', async () => {
    const op = { metadata: { name: 'ref-prod', namespace: 'prod', creationTimestamp: '2026-12-10T10:00:00Z' }, spec: { stage: 'refunds-worker' } } as never;
    const audit = vi.spyOn(api, 'audit').mockResolvedValue({ events: [{ action: 'refused', actor: 'agent:refunds-agent on behalf of alice@acme.io', code: 'AgentsMayNotApprove', time: '2026-12-10T10:01:00Z', digest: 'sha256:e1', object: 'refunds-worker' }] } as never);
    expect(await refusedOn(op, 'refunds-worker')).toEqual([{ who: 'agent:refunds-agent on behalf of alice@acme.io', at: '2026-12-10T10:01:00Z', code: 'AgentsMayNotApprove' }]);
    expect(audit).toHaveBeenCalledWith({ object: ['refunds-worker'], action: ['refused'], since: '2026-12-10T10:00:00Z', limit: 20 });
    audit.mockRejectedValue(new Error('down'));
    expect(await refusedOn(op, 'refunds-worker')).toBeNull();
    audit.mockRestore();
    const D = { ...decisionOf(OP, modelOf(ENV, INBOX), ENV, null)!, refused: [{ who: 'agent:refunds-agent on behalf of alice@acme.io', at: '2026-12-10T10:01:00Z', code: 'AgentsMayNotApprove' }] };
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } });
    await settle();
    const r = document.querySelector('[data-refused]')!;
    expect(r.textContent).toContain('agent:refunds-agent on behalf of alice@acme.io tried to approve');
    expect(r.querySelector('time')!.getAttribute('datetime')).toBe('2026-12-10T10:01:00Z');
    unmount(app); app = mount(DlvDecision, { target: document.body, props: { D: { ...D, refused: [] }, id: 'payments-promote-2' } }); await settle();
    expect(document.querySelector('[data-refused]')).toBeNull();
  });

  // #452 composable blocks: a stack's provision lists its changes under the heads the server folds the service into
  // (fleet ServiceParts, served on the service detail), titled as it titles them; the shared parts apart
  it('draws a provision\'s changes under the served parts of its service, and says unknown when the parts are partial or unread', async () => {
    const D0 = decisionOf(OP, modelOf(ENV, INBOX), ENV, null)!;
    const ch = (configuration: string, offering: string) => ({ configuration, offering, action: 'create', name: configuration, namespace: 'prod', deletionPolicy: 'Delete' });
    const changes = [ch('lgtm', 'lgtm'), ch('grafana-db', 'postgresql'), ch('telemetry', 'bucket'), ch('backups', 'bucket'), ch('cache', 'cache')];
    const D = { ...D0, op: { ...D0.op!, status: { ...D0.op!.status, plan: { ...D0.op!.status.plan, provision: { environment: 'prod', changes } } } } } as unknown as typeof D0;
    const part = (configuration: string, title: string) => ({ configuration, title, tone: 'ok', word: 'Ready' });
    const parts = { heads: [{ ...part('lgtm', 'Telemetry store'), worst: 'ok', parts: [part('grafana-db', 'postgresql'), part('telemetry', 'bucket')] }, { ...part('search', 'Search'), worst: 'ok' }],
      shared: [{ ...part('backups', 'bucket'), heads: ['lgtm', 'search'] }] };
    const served = (p: unknown) => vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ entity: { kind: 'service', key: 'svc:payments-service', label: D.svc }, service: { parts: p } } as never);
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ key: 'svc:payments-service', label: D.svc }] } as never);
    served(parts);
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } });
    await settle(); await settle();
    const sec = document.querySelector('[data-provision]')!;
    expect(sec.querySelector('#dp-h')!.textContent).toBe('What it provisions');
    const head = sec.querySelector('[data-prov-head="lgtm"]')!;
    expect(head.textContent).toBe('Telemetry store');
    expect([...head.nextElementSibling!.querySelectorAll('[data-prov]')].map((x) => x.getAttribute('data-prov'))).toEqual(['lgtm', 'grafana-db', 'telemetry']);
    expect(sec.querySelector('[data-prov-head="search"]'), 'a head this change does not touch is not drawn').toBeNull();
    expect(sec.querySelector('[data-prov-shared] + ul')!.textContent).toContain('Create backupsbucket · shared by Telemetry store and Search');
    expect(sec.querySelector('[data-prov-alone] + ul [data-prov="cache"]')).not.toBeNull();
    expect(sec.querySelector('[data-prov-unknown]')).toBeNull();
    // a configuration whose needs were not read: the served groups are partial, said so
    unmount(app); forget(); vi.restoreAllMocks();
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ key: 'svc:payments-service', label: D.svc }] } as never);
    served({ ...parts, unread: 'the needs of cache (no schema) were not read, so what they need is unknown' });
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } }); await settle(); await settle();
    expect(document.querySelector('[data-prov-unknown]')!.textContent).toContain('partial: the needs of cache (no schema) were not read');
    // the service read failed: how the changes fold is unknown, every change listed apart
    unmount(app); forget(); vi.restoreAllMocks();
    vi.spyOn(api, 'fleetEntities').mockRejectedValue(new Error('the fleet did not answer'));
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } }); await settle(); await settle();
    expect(document.querySelector('[data-prov-unknown]')!.textContent).toContain('could not read how');
    expect(document.querySelectorAll('[data-prov-alone] + ul [data-prov]')).toHaveLength(5);
    unmount(app); app = mount(DlvDecision, { target: document.body, props: { D: D0, id: 'payments-promote-2' } }); await settle();
    expect(document.querySelector('[data-provision]')).toBeNull();
    vi.restoreAllMocks();
  });

  it('a finished step hands over in its figure, and After Approve says the impact in its own sentence (cold test 4 C2)', async () => {
    // who it reaches is the inbox item's served set (RC10), never the plan's floor read here
    const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null, { item: INBOX.held![0] });
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } });
    await settle();
    expect(document.querySelector('#da-h + p')!.textContent).toBe('Approve sends in 10 s, even if you leave, with Undo until then. Called by orders-service. See in Audit log');
    unmount(app);
    app = mount(DlvDecision, { target: document.body, props: { D: { ...D, st: 'done', acts: [], next: { text: 'Prod is done; live now needs your approval', href: '#/delivery/decisions/x' } }, id: 'payments-promote-2' } });
    await settle();
    expect(document.body.textContent).toContain('Prod is done; live now needs your approval');
    expect(document.querySelector<HTMLAnchorElement>('[data-dec-next]')!.getAttribute('href')).toBe('#/delivery/decisions/x');
  });

  // flow audit C13: inside the Undo window the page says the decision as made, and Reject records the reason given
  it('says where the change is now once approved inside the Undo window, never the read from before the click', async () => {
    const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null);
    app = mount(DlvDecision, { target: document.body, props: { D: { ...D, st: 'moving', status: 'Approved by Alice, starting once the Undo window closes.', acts: [] }, id: 'payments-promote-2' } });
    await settle();
    expect(document.body.textContent).toContain('payments-service 1.5.0 is approved: it moves into prod once the Undo window closes.');
    expect(document.body.textContent).not.toContain('waits for you');
  });
  // R7-07 (RC50): the reason is typed in Reject's confirm step (every Reject passes through it), said there, written with the
  // decision, and the ended decision reads it back from the record
  it('records the reason given for rejecting with the decision', async () => {
    const D = decisionOf(OP, modelOf(ENV, INBOX), ENV, null);
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } });
    await settle();
    expect(document.querySelector('[data-reject-note]'), 'the reason sits in the confirm step, not on the page').toBeNull();
    unmount(app); app = undefined; document.body.innerHTML = '';
    app = mount(ActionConfirm, { target: document.body, props: { id: 'hold:pay/payments-promote-2', action: 'local', plan: { title: 'Reject: payments-service 1.5.0', plan: ['it stays where it is'] } as never } });
    flushSync();
    const note = document.querySelector<HTMLTextAreaElement>('[data-reject-note]')!;
    note.value = 'readiness must reach 80 first'; note.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect(document.querySelector('[data-reject-said]')!.textContent).toContain('Reason: readiness must reach 80 first');
    const decide = vi.spyOn(api, 'deliveryDecide').mockResolvedValue({} as never);
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    // the one write path (data/write.ts) reads the decision back from its operation record before it settles
    const read = vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { status: { phase: 'Concluded' } } } as never);
    try { confirmOf('hold:pay/payments-promote-2'); vi.advanceTimersByTime(10000); } finally { vi.useRealTimers(); }
    expect(decide).toHaveBeenCalledWith('pay', 'payments-promote-2', 'reject', 'readiness must reach 80 first');
    await vi.waitFor(() => expect(read).toHaveBeenCalled());
    for (let i = 0; i < 4; i++) await settle();
    decide.mockRestore(); read.mockRestore();
  });

  it('an ended reject says who rejected it and why, once, and its person gate never says nobody approved', async () => {
    const st = { ...OPO.status, phase: 'Concluded', outcome: 'Rejected', reason: 'RejectedByHuman: alice@example.com: readiness must reach 80', approvals: [{ name: 'a1', by: 'alice@example.com', decision: 'reject', note: 'readiness must reach 80', accessAt: '2026-12-23T10:00:00Z' }] };
    const A = { ...OP, actions: [], operation: { ...OPO, status: st } } as unknown as DeliveryOperation;
    const D = decisionOf(A, modelOf(ENV, INBOX), ENV, null);
    expect(D.status).toMatch(/^Rejected by alice.*Reason: readiness must reach 80\.$/);
    expect(D.status).not.toMatch(/Rejected\W+Rejected/);
    expect((D.checks ?? []).find((c) => c.gate === 'person')?.text ?? '').not.toMatch(/nobody approved/);
    app = mount(DlvDecision, { target: document.body, props: { D, id: 'payments-promote-2' } });
    await settle();
    expect(document.body.textContent!.split('Reason: readiness must reach 80').length - 1).toBeGreaterThanOrEqual(1);
    expect(document.body.textContent).not.toMatch(/nobody approved/);
  });

  it('draws the decision page with the facts right above its actions', async () => {
    app = mount(DlvDecision, { target: document.body, props: { D: decisionOf(OP, modelOf(ENV, INBOX), ENV, null, { step: STEP }), id: 'payments-promote-2' } });
    await settle();
    expect(document.querySelector('h1')!.textContent).toBe('payments-service 1.5.0 to prod');
    expect(document.querySelector('.ph-verdict, .verdict, [data-verdict]')?.textContent ?? document.body.textContent).toContain('1.5.0 waits for a person to approve it into prod.'); // the server's step sentence (STEP.next), the one the Stage page says (R11-03)
    // the change summary (ChangeSum, the one Home and the confirm step draw) heads the page once it is read
    expect([...document.querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['What it brings to prod', 'Gates for this change the same list appears in the confirm step', 'Where is it now?', 'After Approve']);
    expect([...document.querySelectorAll('.ph [data-act]:not([data-del])')].map((b) => b.textContent)).toEqual(['Reject', 'Approve']);
    // machine strings (the operation's own words, the signer) sit under Details
    expect(document.querySelector('details.dec-det .dec-facts')!.textContent).toContain('Proposed by');
    // Withdraw sits under More and opens the acting kit's one confirm directly (M15l services P17)
    const del = document.querySelector<HTMLButtonElement>('.ovm-i[data-del]')!;
    expect(del.textContent).toBe('Withdraw request');
    expect(del.dataset.act).toBe('withdraw:pay/payments-promote-2');
    expect(document.querySelector('.code-btn')).not.toBeNull();
    unmount(app); app = mount(DlvDecision, { target: document.body, props: { D: { ...decisionOf(OP, modelOf(ENV, INBOX), ENV, null), withdrawn: true }, id: 'payments-promote-2' } }); await settle();
    expect(document.querySelector('.del-st')!.textContent).toContain('Withdrawn');
    expect(document.querySelector('[data-del]')).toBeNull();
    // a withdrawn day-2 request asks again with changes through its Stage's dialog of the same type (M13c2; operations
    // live on the Stage page only since #600 M16 phase 7)
    const D0 = decisionOf(OP, modelOf(ENV, INBOX), ENV, null)!;
    unmount(app); app = mount(DlvDecision, { target: document.body, props: { D: { ...D0, stageHref: '#/stages/payments/prod', withdrawn: true, op: { ...D0.op!, spec: { ...D0.op!.spec, type: 'delivery.pacto.trianalab.io/restart' } } }, id: 'payments-promote-2' } }); await settle();
    expect(document.querySelector('[data-askagain]')?.getAttribute('href')).toBe('#/stages/payments/prod?op=restart');
    unmount(app); app = mount(DlvDecision, { target: document.body, props: { D: null, id: 'nope' } }); await settle();
    expect(document.querySelector('.empty b')!.textContent).toBe('No decision named nope');
  });

  it('draws the Stage page', async () => {
    // the Stage's promotions are served (pkg/facts stage.promotions, .promotionsRefused, over its history)
    serveFacts({ 'stage.promotions': { total: 0, known: true, rows: [], unit: 'change' }, 'stage.promotionsRefused': { total: 0, known: true, rows: [], unit: 'change' } });
    app = mount(ViewStage, { target: document.body, props: { S: stageOf('payments-service', 'prod', ENV, null, PAY_PROD), steps: [STEP], route: route('/stages/payments-service/prod') } });
    await settle();
    expect(document.querySelector('h1')!.textContent).toBe('payments-service in prod');
    expect(document.querySelector('.purpose')!.textContent).toBe('A Stage is one service in one environment.');
    expect(document.querySelector('[data-next]')!.textContent).toBe('1.5.0 waits for a person to approve it into prod.');
    // the one page header (frontend-13): the Stage's as-of and its Code, as on every detail page
    expect(document.querySelector('.ph .asof .asoflbl')?.textContent).toMatch(/^as of /);
    expect(document.querySelector('.ph .ph-actions [data-code]')).not.toBeNull();
    expect(document.querySelector('.fq')!.textContent).toBe('What flows into prod, and where does it go?');
    expect(document.querySelector('#st-hist .more')!.textContent).toBe('0 changes the cluster still lists · 0 failed or refused');
    // M13 (cold test 3) and flow audit B5: Roll back lives once, in the Operations row, and only when the Stage offers an
    // undo; it is never the page's primary filled button
    expect(document.querySelector('[data-op-open="rollback"]'), 'no second Roll back in the header').toBeNull();
    expect(document.querySelector('.ops .btn.primary'), 'no operation is primary').toBeNull();
  });

  // flow audit B4 and R10-03 (RC10): a change waiting here for a person reads so from the server's step, and a paused step
  // offers no Approve and says its pause in the server's sentence
  it('says what the next promotion waits for from the server\'s step, and a paused step offers no Approve', async () => {
    const d = { key: 'pay/payments-promote-2', svc: 'payments-service', ver: '1.5.0', env: 'prod', type: 'delivery.pacto.trianalab.io/promote', title: 'payments-service 1.5.0', why: 'Waiting for a person.', href: '#/delivery/decisions/pay/payments-promote-2', acts: [['approve:pay/payments-promote-2', 'Approve']] };
    att.input = servedAll({ agent: false, label: 'x', findings: [], waits: [], decisions: [d] as never, drafts: [], ciGap: null, mine: new Set<string>() });
    try {
      app = mount(ViewStage, { target: document.body, props: { S: stageOf('payments-service', 'prod', ENV, null, PAY_PROD), steps: [STEP], route: route('/stages/payments-service/prod') } });
      await settle();
      expect(document.querySelector('[data-next]')!.textContent).toMatch(/person/);
      expect(document.querySelector('[data-st-waits]')!.textContent).toBe('1.5.0 waits here for a person: Waiting for a person.');
      expect(document.querySelector('[data-st-decide]')).not.toBeNull();
      unmount(app);
      const paused = { ...(STEP as object), condition: 'paused', state: 'paused', approve: false, refusal: 'StagePaused', hold: { kind: 'paused', why: 'the watch keeps failing' }, next: 'Nothing moves into prod while the Stage is paused: the watch keeps failing.' } as never;
      app = mount(ViewStage, { target: document.body, props: { S: stageOf('payments-service', 'prod', ENV, null, PAY_PROD), steps: [paused], route: route('/stages/payments-service/prod') } });
      await settle();
      expect(document.querySelector('[data-st-decide]'), 'a paused step offers no Approve').toBeNull();
      expect(document.querySelector('[data-st-hold="paused"]')!.textContent).toContain('Nothing moves into prod while the Stage is paused');
    } finally { att.input = null; }
  });

  it('offers Who approves as three choices, the current one pressed, and Freeze and Unfreeze never both', async () => {
    const env = { ...ENV, environments: ENV.environments!.map((r) => (r.service === 'payments-service' && r.environment === 'prod' ? { ...r, level: 'auto-nonbreaking', frozen: true, state: 'frozen' } : r)) };
    // the served evaluation of those rows: both prod Stages frozen at auto-nonbreaking
    const S = stageOf('payments-service', 'prod', env as never, null, { ev: W(['found=true&tone=warn&bad=pay%2Fpay-prod&frozen=true&running=&held=0']), tg: W(['ns=pay&stage=pay-prod&cluster=eu-prod&tone=warn&why=frozen&state=frozen&level=auto-nonbreaking', 'ns=pay&stage=pay-prod-w&cluster=staging-west&tone=warn&why=frozen&state=frozen&level=auto-nonbreaking']) });
    forget(); vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(env as never);
    const pr = env.environments!.find((r) => r.service === 'payments-service' && r.environment === 'prod')!;
    vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: [{ ...pr, frozen: true, paused: false }] } as never);
    app = mount(ViewStage, { target: document.body, props: { S, route: route('/stages/payments-service/prod') } });
    await settle();
    const seg = [...document.querySelectorAll<HTMLButtonElement>('#st-auto [data-wa="pay-prod"] .segb')];
    expect(seg.map((b) => b.textContent)).toEqual(['A person approves every change', 'Safe changes go on their own', 'Everything goes on its own']);
    expect(seg.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true', 'false']);
    expect(seg[2].dataset.act).toMatch(/^raise:[^/]+\/[^:]+:autonomous$/);
    const op = (id: string) => document.querySelector<HTMLButtonElement>(`[data-op^="${id}|"]`)!;
    // only the operation that fits the Stage's state (flow audit B5): a frozen Stage offers Unfreeze, never Freeze
    expect([!!op('pause'), !!op('resume')]).toEqual([false, true]);
    expect(document.querySelector('[data-op^="break-glass|"]')).toBeNull();
    expect(document.querySelector('[data-op-open="break-glass"]')!.textContent).toBe('Emergency access');
  });

  it('draws a failed promote as failed and the automatic rollback as the version it put back', async () => {
    const H = { versions: { 'sha256:a': '2.4.0', 'sha256:b': '2.3.0' }, histories: [{ entries: [
      { type: 'delivery.pacto.trianalab.io/promote', operation: 'a', to: 'sha256:a', outcome: 'Failed', verification: 'Unverified', actor: 'pay-agent', actorClass: 'agent', finished: '2026-11-28T09:00:00Z' },
      { type: 'delivery.pacto.trianalab.io/rollback', operation: 'b', to: 'sha256:b', outcome: 'Succeeded', verification: 'Verified', actor: 'pacto-promoter', actorClass: 'controller', finished: '2026-11-29T09:05:00Z' },
    ] }] } as unknown as DeliveryHistory;
    // the list is a page of the served stage.promotions rows (the operations, newest first), each drawn as the history read it
    serveFacts({ 'stage.promotions': { total: 2, known: true, rows: ['b', 'a'], unit: 'change' }, 'stage.promotionsRefused': { total: 1, known: true, rows: ['a'], unit: 'change' } });
    app = mount(ViewStage, { target: document.body, props: { S: stageOf('payments-service', 'prod', ENV, H, PAY_PROD), route: route('/stages/payments-service/prod') } });
    await settle();
    expect([...document.querySelectorAll('#st-hist .plist li')].map((li) => [...li.children].slice(0, 3).map((c) => c.textContent))).toEqual([
      ['rolled back to 2.3.0', '✓verified', 'automatic'], ['2.4.0', '✕failed', 'by pay-agent'],
    ]);
    expect(document.querySelector('#st-hist .more')!.textContent).toBe('2 changes the cluster still lists · 1 failed or refused');
  });

  it('History is the Timeline filtered to promotions: sentence rows, its filters and the same Audit log', async () => {
    const ev = (i: number, action: string) => ({ registry: 'demo.pacto.local', repository: `decisions/prod/s${i}`, digest: `sha256:${i}`, kind: PROMOTIONS, action, words: action, actor: 'alice@example.com', object: `s${i}`, environment: 'prod', time: `2026-01-0${i}T09:00:00Z`, verdict: 'verified' as const, tags: ['1.0.0'], version: '1.0.0' });
    const page = { events: [ev(2, 'approved'), ev(1, 'rejected')], total: 2, completeness: 'complete' as const, buckets: [], facets: null, registries: [] };
    app = mount(DlvHistoryView, { target: document.body, props: { page: page as never, asOf: '', route: route('/delivery/history?env=prod') } });
    await settle();
    expect([...document.querySelectorAll('.aud-l1')].map((x) => x.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['alice@example.com approved s2 1.0.0 · prod', 'alice@example.com rejected s1 1.0.0 · prod']);
    expect(document.querySelector('[aria-label="Filter the events"]')).not.toBeNull();
    expect(document.querySelector<HTMLAnchorElement>('[data-hist-audit]')!.getAttribute('href')).toContain('env=prod');
    // RC33: History's filters, never its free-text search or an open record
    app && unmount(app);
    app = mount(DlvHistoryView, { target: document.body, props: { page: page as never, asOf: '', route: route('/delivery/history?env=prod&q=payments&focus=sha256:1&actor=alice') } });
    await settle();
    const h = new URLSearchParams(document.querySelector<HTMLAnchorElement>('[data-hist-audit]')!.getAttribute('href')!.split('?')[1]);
    expect([h.get('env'), h.get('actor'), h.get('q'), h.get('focus')]).toEqual(['prod', 'alice', null, null]);
    expect(document.body.textContent).not.toMatch(/automatic/);
    // R12-17 (RC33): History reads through the Showing scope, so it draws the Showing control as Now does
    expect(document.querySelector('.ph')!.textContent).toContain('Showing');
  });

  it('every address key the Audit log reads (but its free-text search) reaches History\'s Open in Audit log', async () => {
    // the keys are the ones auditQuery itself reads from the address, recorded as it reads them: a filter it gains reaches
    // the link or fails here
    const read = new Set<string>(), p = new URLSearchParams('range=custom&obj=x');
    const spy = new Proxy(p, { get: (t, k) => (k === 'get' || k === 'getAll' || k === 'has' ? (x: string) => { read.add(x); return (t[k as 'get'] as (x: string) => unknown).call(t, x); } : Reflect.get(t, k)) });
    auditQuery(spy);
    read.delete('q');
    expect([...read].sort(), 'the Audit log filters, held in one list').toEqual([...AUD_FILTERS].sort());
    const page = { events: [], total: 0, completeness: 'complete' as const, buckets: [], facets: null, registries: [] };
    for (const k of read) {
      // History asks the promotion kind whatever the address says; every other filter is carried as written
      if (k === 'type') continue;
      const v = k === 'range' ? 'custom' : `v-${k}`;
      app && unmount(app);
      app = mount(DlvHistoryView, { target: document.body, props: { page: page as never, asOf: '', route: route(`/delivery/history?${k}=${v}`) } });
      await settle();
      const h = new URLSearchParams(document.querySelector<HTMLAnchorElement>('[data-hist-audit]')!.getAttribute('href')!.split('?')[1]);
      expect(h.get(k), k).toBe(v);
    }
  });
});

describe('waves and the error budget (D-82.3, D-82.4)', () => {
  it('says where a rollout stands wave by wave, and the budget observed with its source; an unread one is Unknown', () => {
    const waves = { current: 2, waves: [{ number: 1, state: 'verified' as const, stages: [{ stage: 'a', state: 'verified' as const }] }, { number: 2, state: 'pending' as const, stages: [{ stage: 'b', state: 'pending' as const }, { stage: 'c', state: 'pending' as const }] }] };
    const budget = { asOf: '2026-12-07T10:00:00Z', completeness: 'complete' as const, provenance: 'observed' as const, remaining: 12, source: 'prometheus' };
    expect(waveFacts({ waves, errorBudget: budget })).toEqual([
      ['Waves', 'wave 2 of 2: 1 ✓ verified (1 Stage), 2 ⧗ pending (2 Stages)'],
      // times read relative everywhere (W1 batch 3, 0f2dfdef82): the stamp is on hover, the words say how long ago
      ['Error budget', `12% left, observed by prometheus ${sinceText('2026-12-07T10:00:00Z')}`],
    ]);
    expect(budgetText({ ...budget, remaining: -3 })).toMatch(/^overspent by 3%/);
    expect(budgetText({ asOf: '', completeness: 'unknown', provenance: 'observed', why: 'prometheus: 503' })).toBe('Unknown: prometheus: 503');
    expect(waveFacts({})).toEqual([]);
  });
});

describe('grouping targets by a cluster label (D-16.9)', () => {
  afterEach(() => localStorage.removeItem(TG_KEY));
  // eu-prod's candidate is matched and labelled; staging-west's is unmatched, so its labels are unknown, never guessed
  const joins = { candidates: [
    { source: 'argocd', kind: 'Secret', name: 'eu-prod', match: 'matched', member: { uid: 'u1', name: 'eu-prod' }, labels: { region: 'eu', env: 'prod' } },
    { source: 'argocd', kind: 'Secret', name: 'staging-west', match: 'unmatched', labels: { region: 'us-west' } },
  ] } as never;
  const prod = () => graphOf(ENV, clusterLabels(joins)).rungs.find((r) => r.id === 'prod')!.envs;
  it('groups by the label the reader chose, unknown where Pacto read none', () => {
    localStorage.setItem(TG_KEY, 'label:region');
    expect(targetGroups(prod()).map(([g, ts]) => [g, ts.map((t) => t.name)])).toEqual([['region eu', ['eu-prod']], ['region unknown', ['staging-west']]]);
    localStorage.setItem(TG_KEY, 'label:tenant');
    expect(targetGroups(prod()).map(([g]) => g)).toEqual(['tenant none', 'tenant unknown']);
  });
  it('keeps one group by default, and groups by cluster when chosen', () => {
    expect(targetGroups(prod()).map(([g]) => g)).toEqual(['not grouped']);
    localStorage.setItem(TG_KEY, 'place');
    expect(targetGroups(prod()).map(([g]) => g)).toEqual(['cluster eu-prod', 'cluster staging-west']);
  });
  it('keeps a caller\'s own grouping (the temporary environments by expiry) whatever the reader chose', () => {
    const envs = [{ name: 'pr-1', st: 'current', why: '', group: 'expiring soon' }, { name: 'pr-2', st: 'current', why: '', group: 'later' }] as never;
    const c = mount(EnvGrid, { target: document.body, props: { id: 'temporary', envs, own: true } });
    flushSync();
    expect([...document.body.querySelectorAll('.envg h4')].map((h) => h.textContent?.replace(/\s+\d+$/, '').trim())).toEqual(['expiring soon', 'later']);
    unmount(c);
  });
  it('reads no labels when the clusters read failed', () => {
    expect(clusterLabels(null)).toBeNull();
    expect(graphOf(ENV, null).rungs.find((r) => r.id === 'prod')!.envs.every((t) => !t.labels)).toBe(true);
  });
  it('names the hub as the target of a Stage on the dashboard\'s own cluster, so its why opens that cluster', () => {
    const own = { ...ENV, environments: [{ service: 's', environment: 'dev', namespace: 'team-s', stage: 's-dev', level: 'autonomous' }] } as never;
    expect(graphOf(own, null, 'production').rungs.find((r) => r.id === 'dev')!.envs.map((t) => [t.name, t.group])).toEqual([['production', 'cluster production']]);
    expect(graphOf(own, null).rungs.find((r) => r.id === 'dev')!.envs.map((t) => t.group)).toEqual(['namespace team-s']);
  });
});

describe('Published agrees with the map (delivery-25)', () => {
  it('names every environment a version runs in, an older one by its version', () => {
    const run = (environment: string, running = true) => ({ environment, running });
    expect(whereRuns([{ version: '2.0.0', stages: [run('staging'), run('prod', false)] }, { version: '1.4.2', stages: [run('prod')] }])).toEqual(['staging', 'prod (1.4.2)']);
    expect(whereRuns([{ version: '2.0.0', stages: [run('dev', false)] }])).toEqual([]);
    expect(whereRuns([{ version: '2.0.0', stages: [run('prod'), run('prod')] }, { version: '1.0.0', stages: null }])).toEqual(['prod']);
  });
});

describe('a Stage whose newest candidate the plan refuses', () => {
  it('draws the change held with why, its impact and the fix, in the server step\'s words', () => {
    const { rungs, ladders } = graphOf(ENV);
    // the step as GET /api/delivery/steps?blocked=true answers it: judged on the candidate's plan, a gate failing
    const step = { environment: 'prod', namespace: 'ord', stage: 'ord-prod', service: 'orders-service', candidate: '1.4.1', state: 'failing',
      gates: [{ type: 'readiness', in: true, result: 'fail', rule: 'readiness at least 90', reason: 'readiness 70 is below minScore 90 (missing: load-test)', remedy: 'finish the readiness claims (load-test), then it promotes' }, { type: 'impact', in: true, result: 'pass', rule: 'impact', reason: 'no consumer it reaches is incompatible' }] };
    const [t] = blockedToks([step as never], rungs, ladders);
    expect(t).toMatchObject({ svc: 'orders-service', ver: '1.4.1', st: 'held', why: 'waits: readiness 70 is below minScore 90 (missing: load-test)', drill: 'checks:orders-service:readiness' });
    expect(t.pv).toEqual([['Why', 'readiness 70 is below minScore 90 (missing: load-test)'], ['Impact', '✓ no consumer it reaches is incompatible'], ['Fix', 'finish the readiness claims (load-test), then it promotes']]);
    expect(blockedToks([{ ...step, gates: [] } as never], rungs, ladders)).toEqual([]);
  });
});

describe('mFocus', () => {
  it('keeps a slash inside an environment name and splits only at the gate zoom', () => {
    expect(mFocus('env:edge-cluster/staging')).toMatchObject({ env: 'edge-cluster/staging', gate: null, b: undefined });
    expect(mFocus('env:prod/gate:main:edge-cluster/staging>prod')).toMatchObject({ env: 'prod', gate: 'main:edge-cluster/staging>prod' });
  });
});

describe('undoWrite', () => {
  afterEach(() => vi.restoreAllMocks());
  it('proposes the undo the server planned: its reason, and undoes for a rollback or to for a promote back', async () => {
    vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { spec: { stage: 'payments' } } } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({} as never);
    vi.spyOn(api, 'deliveryUndo').mockResolvedValueOnce({ kind: 'rollback', plan: { type: 'rb', intentDigest: 'sha256:a' } } as never).mockResolvedValueOnce({ kind: 'promote', plan: { type: 'pr', to: 'sha256:old', intentDigest: 'sha256:b' } } as never);
    await undoWrite('prod', 'op-1');
    expect(propose).toHaveBeenLastCalledWith({ namespace: 'prod', stage: 'payments', type: 'rb', undoes: 'op-1', reason: 'undo op-1', intentDigest: 'sha256:a' });
    await undoWrite('prod', 'op-1');
    expect(propose).toHaveBeenLastCalledWith({ namespace: 'prod', stage: 'payments', type: 'pr', to: 'sha256:old', reason: 'undo op-1', intentDigest: 'sha256:b' });
  });
});

describe('movesOn', () => {
  it('labels the readiness link by what it does: it opens why the change waits (flow audit C7)', () => {
    const r = movesOn({ key: 'blocked:x', why: 'waits: readiness 62 below 70', href: '#/stages/p/prod', svc: 'payments', drill: '', readiness: { score: 62, min: 70 } });
    expect(r.act).toEqual(['Why waiting?', '#/services/payments']);
    expect(r.text).toBe('Moves on when readiness reaches 70 (now 62 of 70)');
  });
  it('reads the readiness figures the step evaluation serves, never numbers in the reason (round 3, item 10)', () => {
    const r = movesOn({ key: 'blocked:x', why: 'waits: readiness 62 below 70', href: '#/stages/p/prod', svc: 'payments', drill: '' });
    expect(r.text).not.toMatch(/now 62/);
  });
});

describe('askedOf (demo people: who asked sees it waiting)', () => {
  it('names each change the person asked for and who decides it', () => {
    const rows = askedOf([
      { namespace: 'subscriptions', name: 'subscriptions-restore-4', stage: 'subscriptions', service: 'subscriptions', type: 'delivery.pacto.trianalab.io/restore', phase: 'Held', owners: ['billing'] },
      { namespace: 'prod', name: 'p-1', stage: 'payments', service: 'payments', type: 'delivery.pacto.trianalab.io/promote', toVersion: '1.2.0', phase: 'Held', owners: ['team-payments', 'team-leads'] },
      { namespace: 'prod', name: 'p-2', stage: 'payments', type: 'delivery.pacto.trianalab.io/backup', phase: 'Held' },
    ] as never);
    expect(rows.map((r) => [r.title, r.why])).toEqual([
      ['Restore of subscriptions in subscriptions', 'Waits for someone else in team billing to approve it'],
      ['payments 1.2.0 → prod', 'Waits for someone else in team payments or leads to approve it'],
      ['Backup of payments in prod', 'Waits for someone else to approve it'],
    ]);
    expect(rows[0].href).toBe('#/delivery/decisions/subscriptions/subscriptions-restore-4');
  });
});

// unified audit round 2, V13 (RC11): the Stage route check: an environment the service never reaches is not found
describe('the Stage route check (V13)', async () => {
  const { stageExists } = await import('../../data/api/delivery.ts');
  const svc = { dlv: { rows: [{ env: 'test' }, { env: 'prod' }], ladder: { path: ['test', 'staging', 'prod'] } } };
  it('finds a Stage Pacto read, a recorded one or one the service delivery places, never another', () => {
    expect(stageExists({ found: false, hist: [], env: 'nowhere' }, svc)).toBe(false);
    expect(stageExists({ found: false, hist: [], env: 'nowhere' }, null)).toBe(false);
    expect(stageExists({ found: false, hist: [], env: 'prod' }, svc)).toBe(true);
    expect(stageExists({ found: false, hist: [], env: 'staging' }, svc)).toBe(true);
    expect(stageExists({ found: true, hist: [], env: 'nowhere' }, null)).toBe(true);
  });
});

// V03 lane s hand-off: the Stage page's Who approves is its only draft control and it is read-only to who may not change the
// service, so the owner line's draft promise follows the same permission check
describe('the Stage owner line (V03)', () => {
  it('promises drafts only to who may change the service', async () => {
    const { readFileSync } = await import('node:fs');
    const { join } = await import('node:path');
    const src = readFileSync(join(__dirname, 'ViewStage.svelte'), 'utf8');
    // R6-01 (RC02): the one permission per person, object and operation (canAct) decides it
    // R13-01 (RC85): asked of the Stage itself, whose owner the server reads; the page computes no owner
    expect(src).toMatch(/const may = \$derived\(when\(canAct\(stageRef, 'pause', S\.svc\), \{ loading: false, allowed: true, refused: false \}\)\)/);
    expect(src).toMatch(/const stageRef = \$derived\(objRef\('stage', `\$\{S\.svc\}\/\$\{S\.env\}`\)\)/);
    expect(src).toMatch(/<PageHeader title="\{S\.svc\} in \{S\.env\}"[^>]*drafts=\{may\}/);
  });
});

// a live promotion's record is one History reads: History asks the server's verb decided, and pkg/auditlog
// TestEveryVerbFindsWhatTheLiveWritersRecord holds the recorder's promote record to it

// (convergence round 3, item 9, RC10) a step's gates are the served ladder.checks rows, decoded as the server wrote them: the
// map, a node's ports and the panels draw this one list, never a step's gates picked from another ladder or deduped here
import { stepGates } from '../../data/delivery.ts';
import { settle as settleFacts } from '../../data/facts.testkit.ts';
describe('stepGates reads the served ladder.checks', () => {
  it('decodes each row the server serves for the step, in its order; read and unknown are states, never no gate (RC60)', async () => {
    const row = (v: Record<string, string>) => new URLSearchParams(v).toString();
    const spy = serveFacts({
      'ladder.checks|||||main/staging>prod': { total: 2, known: true, unit: 'gate', rows: [row({ type: 'readiness', platform: 'true', state: 'holding', rule: 'readiness of at least 70', stages: '2', holds: '1', block: 'rd', group: 'platform', threshold: JSON.stringify({ minScore: 70 }) }), row({ type: 'person', platform: 'false', state: 'clear', rule: 'A person approves', stages: '1', holds: '0', group: 'services' })] },
    });
    expect(stepGates('main', 'staging', 'prod')).toEqual({ state: 'loading' });
    await settleFacts();
    expect(stepGates('main', 'staging', 'prod')).toEqual({ state: 'known', gates: [
      { type: 'readiness', label: 'readiness 70', state: 'holding', rule: 'readiness of at least 70', stages: 2, holds: 1, platform: true, group: 'platform', block: 'rd', threshold: { minScore: 70 } },
      { type: 'person', label: expect.any(String), state: 'clear', rule: 'A person approves', stages: 1, holds: 0, platform: false, group: 'services' },
    ] });
    stepGates('other', 'dev', 'prod');
    await settleFacts();
    expect(stepGates('other', 'dev', 'prod'), 'a step Pacto cannot tell is unknown, never a step with no gate').toEqual({ state: 'unknown' });
    spy.mockRestore();
  });
});

// W5 P1: the one scene's layout and its one selector, over generated platform maps (0 to 40 ladders, shared
// environments, steps that skip a column)
describe('the path-to-production scene layout (property)', () => {
  // a small seeded generator, so a failure names its seed
  const rnd = (seed: number) => () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648);
  const gen = (seed: number) => {
    const r = rnd(seed); const n = 1 + Math.floor(r() * 30); const rungs = Array.from({ length: n }, (_, i) => ({ id: `e${i}`, name: `env-${i}-${'x'.repeat(Math.floor(r() * 3) * 90)}` }));
    // a ladder is an increasing run of environment indexes (no cycle), sharing environments with the others and skipping some
    const lads = Array.from({ length: Math.floor(r() * 41) }, (_, k) => { const path = rungs.filter(() => r() < 0.4).map((x) => x.id); return { id: `l${k}`, name: `ladder-${k}`, path }; }).filter((l) => l.path.length);
    return { rungs, lads };
  };
  it('places every environment once and no two in one cell', () => {
    for (let seed = 1; seed <= 300; seed++) {
      const G = gen(seed); const Y = mLayout(G);
      expect(Object.keys(Y.pos).sort(), `seed ${seed}`).toEqual(G.rungs.map((x) => x.id).sort());
      const cells = Object.values(Y.pos).map((p) => `${p.c}:${p.r}`);
      expect(new Set(cells).size, `seed ${seed}`).toBe(cells.length);
      expect(Y.cols.flat().sort(), `seed ${seed}`).toEqual(G.rungs.map((x) => x.id).sort());
      // a step always moves right: the order the scene draws is the promotion order
      for (const l of G.lads) l.path.slice(1).forEach((b, i) => expect(Y.pos[b].c, `seed ${seed}`).toBeGreaterThan(Y.pos[l.path[i]].c));
    }
  });
  it('draws an organization with no ladder in one row', () => {
    const Y = mLayout({ rungs: [{ id: 'a', name: 'a' }, { id: 'b', name: 'b' }, { id: 'c', name: 'c' }], lads: [] });
    expect(Y.rows).toBe(1);
    expect(Y.cols).toEqual([['a'], ['b'], ['c']]);
  });
  it("filtered to a service, keeps the service's environments in ladder order and its ladders through them", () => {
    for (let seed = 1; seed <= 300; seed++) {
      const G = gen(seed); const r = rnd(seed + 7); const envs = G.rungs.filter(() => r() < 0.5).map((x) => x.id).reverse();
      const P = pathRows(G, { envs });
      // the served environments, every one and no other, each ladder's environments in its promotion order, and an
      // environment on no ladder after every one on a ladder
      const ix = P.rungs.map((x) => x.id);
      expect([...ix].sort(), `seed ${seed}`).toEqual([...envs].sort());
      for (const l of P.lads) l.path.slice(1).forEach((b, i) => expect(ix.indexOf(b), `seed ${seed}`).toBeGreaterThan(ix.indexOf(l.path[i])));
      const on = ix.map((id) => P.lads.some((l) => l.path.includes(id))); expect(on, `seed ${seed}`).toEqual([...on].sort((a, b) => Number(b) - Number(a)));
      // each ladder runs through the kept environments only, in its own order
      for (const l of P.lads) { expect(l.path.every((e) => envs.includes(e)), `seed ${seed}`).toBe(true); const src = G.lads.find((x) => x.id === l.id)!; expect(l.path, `seed ${seed}`).toEqual(src.path.filter((e) => envs.includes(e))); }
      expect(pathRows(G).rungs.map((x) => x.id).sort()).toEqual(G.rungs.map((x) => x.id).sort());
    }
  });
});
