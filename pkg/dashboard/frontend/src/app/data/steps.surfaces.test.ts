// RC10 (unified audit rounds 9 to 11): the Stage page, the decision page, Home's To decide and the service's ladder strip
// draw one evaluation of each step. The fixture is the demo server's own answers (examples/demo TestStepsUIFixture writes
// it from the real handlers and fails when it goes stale): every surface below renders the same step from it, and the
// test asserts they say the same gate results, the same count and the same Approve, and that a paused or frozen step
// offers Approve nowhere.
import { servedAll } from '../../test-served.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { mount, unmount, flushSync, tick } from 'svelte';
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryInflight, type DeliveryOperation, type StepEvaluation } from '../../lib/api.ts';
import { stageOf, decisionOf } from './api/decision.ts';
import { wordOf } from './states.ts';
import { modelOf, isoDlv, decisionPlan, setHeld } from './api/delivery.ts';
import Checklist from '../kit/Checklist.svelte';
import { att, attention, decisionsOf } from './attention.svelte.ts';
import { forget } from './core.ts';
import { route } from '../router.ts';
import ViewStage from '../views/delivery/ViewStage.svelte';
import DlvDecision from '../views/delivery/DlvDecision.svelte';
import SvcLadder from '../views/entity/SvcLadder.svelte';
import { deliveryRungs } from '../iso/scenes.ts';
import { fromWire } from './fact.svelte.ts';

type Fx = {
  inbox: DeliveryInbox; inflight: DeliveryInflight;
  services: Record<string, { steps: { steps: StepEvaluation[] }; environments: DeliveryEnvironments; stage: Record<string, { facts: { key: string; known: boolean; rows: string[] }[] }> }>;
  operations: Record<string, DeliveryOperation>; byOp: Record<string, { steps: StepEvaluation[] }>;
};
const FX: Fx = JSON.parse(readFileSync('src/app/data/testdata/demo-steps.json', 'utf8'));

import { factsIdle } from './facts.testkit.ts';
const settle = async () => { await factsIdle(); for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { for (const a of apps) unmount(a); apps = []; document.body.innerHTML = ''; att.input = null; vi.restoreAllMocks(); forget(); });
const put = (C: any, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props } as never)); return d; };
// a checklist's rows: each gate and the state it draws
const rows = (d: Element) => [...d.querySelectorAll('[data-check]')].map((li) => `${li.getAttribute('data-check')}:${li.getAttribute('data-state')}`);

// Home's To decide, as the queue draws it: the decisions the inbox and the changes in flight answer, through the attention model
const homeDecide = (svc: string, env: string) => {
  const envOf = (ns: string, st: string) => Object.values(FX.services).flatMap((s) => s.environments.environments ?? []).find((r) => r.namespace === ns && r.stage === st)?.environment ?? '';
  att.input = servedAll({ agent: false, label: 'alice', findings: [], waits: [], drafts: [], ciGap: null, decisions: decisionsOf(FX.inflight, FX.inbox, envOf), mine: new Set<string>(), known: { decide: true, fix: true } });
  return attention()?.decide.find((d) => d.svc === svc && d.env === env) ?? null;
};

// the steps the fixture holds: a change waiting for a person, a paused step and a frozen step, each with a change on it
const CASES: [string, string][] = [['carrier-gateway', 'prod'], ['pay-agent', 'prod-eu'], ['pay-agent', 'prod-us'], ['checkout', 'prod-us']];

describe('one evaluation per step, drawn the same on every surface (RC10)', () => {
  for (const [svc, env] of CASES) {
    it(`${svc} → ${env}: the Stage page, the decision page, Home and the ladder strip agree`, async () => {
      const steps = FX.services[svc].steps.steps, envRead = FX.services[svc].environments;
      const step = steps.find((s) => s.environment === env)!;
      expect(step, 'the fixture holds the step').toBeTruthy();
      const k = `${step.namespace}/${step.operation}`;
      vi.spyOn(api, 'deliverySteps').mockImplementation(async (q) => (q.service ? FX.services[q.service].steps : FX.byOp[`${q.namespace}/${q.operation}`]) as never);
      // the served facts of each step (GET /api/facts, the demo handler's own answers: step.evaluation, step.*)
      vi.spyOn(api, 'facts').mockImplementation(async (q) => {
        const [sv, ev] = (q.object ?? '').split('/');
        // the strip draws a page of the service's environments (service.environments): its Stages' environments here
        const envs = !ev && FX.services[sv] ? [...new Set((FX.services[sv].environments.environments ?? []).map((e) => e.environment ?? ''))].filter(Boolean) : [];
        if (envs.length) return { facts: (q.keys ?? '').split(',').map((key) => (key === 'service.environments' ? { key, total: envs.length, known: true, rows: envs.slice(q.offset ?? 0, (q.offset ?? 0) + (q.rows ?? envs.length)), unit: 'environment', scope: {}, asOf: '' } : { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' })) } as never;
        const served = (FX.services[sv]?.stage?.[ev] as { facts?: { key: string }[] } | undefined)?.facts ?? [];
        return { facts: (q.keys ?? '').split(',').map((key) => served.find((f) => f.key === key) ?? { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' }) } as never;
      });
      const gatesIn = (step.gates ?? []).filter((g) => g.in);
      const want = gatesIn.map((g) => `${g.type}:${wordOf('gate.result', g.result, g.result)}`);
      expect(want.length, 'the step carries gates').toBeGreaterThan(0);
      expect(want, 'a change on the step waits for a person').toContain('person:waiting');

      // Home: To decide offers Approve exactly where the step does
      const dec = homeDecide(svc, env);
      const homeApprove = !!dec?.acts.some(([, l]) => l === 'Approve');
      expect(homeApprove, 'Home offers Approve where the step does').toBe(step.approve);

      // the Stage page
      // the Stage's served evaluation, from the same demo handlers (GET /api/facts step.evaluation and stage.targets)
      const sf = FX.services[svc].stage[env].facts, ev = sf.find((f) => f.key === 'step.evaluation'), tg = sf.find((f) => f.key === 'stage.targets');
      const stage = put(ViewStage, { S: stageOf(svc, env, envRead, null, { ev: ev && fromWire(ev as never), tg: tg && fromWire(tg as never) }), steps, route: route(`/stages/${svc}/${env}`) });
      await settle();
      expect(rows(stage), 'the Stage lists the step\'s gates with their results').toEqual(want);
      expect(!!stage.querySelector('[data-st-decide]'), 'the Stage offers Approve where the step does').toBe(step.approve);
      if (step.hold) {
        expect(stage.querySelector('[data-st-hold]')?.getAttribute('data-st-hold')).toBe(step.hold.kind);
        expect(stage.querySelector('[data-st-hold]')!.textContent).toContain(step.next);
      } else expect(stage.querySelector('[data-next]')!.textContent).toBe(step.next);

      // the decision page, on the change the step judges
      const byOp = FX.byOp[k].steps[0];
      expect(byOp.counts).toEqual(step.counts);
      const D = decisionOf(FX.operations[k], modelOf(envRead, FX.inbox), envRead, null, { step: byOp });
      // R18-04 (RC02): the reader decides by the step's one answer: a step that offers no Approve says no "Waiting for you"
      // (ladder-perf: "Waiting for you" beside an Approve disabled because no owner is known)
      const D2 = decisionOf(FX.operations[k], modelOf(envRead, FX.inbox), envRead, null, { step: { ...byOp, approve: false } });
      expect(D2.acts.some(([, l]) => l === 'Approve'), 'no Approve where the step offers none').toBe(false);
      if (D2.status === 'Waiting for you.') expect(D2.acts.some(([, l]) => l === 'Accept the unknown'), 'Waiting for you names a decision you can take').toBe(true);
      const page = put(DlvDecision, { D, id: step.operation });
      await settle();
      expect(rows(page), 'the decision lists the gates the Stage lists').toEqual(rows(stage));
      const acts = [...page.querySelectorAll('.ph [data-act]')].map((b) => b.textContent);
      expect(acts.includes('Approve'), 'the decision offers Approve where the step does').toBe(step.approve);
      // the confirm step Approve opens lists the gates the decision page lists (decisionPlan reads the same step)
      if (step.approve) {
        setHeld((FX.inbox.held ?? []) as never);
        const sp = await decisionPlan(`approve:${step.namespace}/${step.operation}`, async (ns, name) => FX.operations[`${ns}/${name}`] as never);
        const confirm = put(Checklist, { checks: sp?.checks ?? [] });
        await settle();
        expect(rows(confirm), 'the confirm step lists the gates the decision lists').toEqual(rows(page));
      }

      // the service's ladder strip: the same gates and the same count on the step into env
      const strip = put(SvcLadder, { m: { name: svc, version: '', targets: [], dlv: { ...isoDlv(envRead, svc, []), steps } } });
      await settle();
      const chip = [...strip.querySelectorAll('[data-gate-into]')].find((x) => x.getAttribute('data-gate-into') === env)?.nextElementSibling;
      expect(chip?.getAttribute('data-checks'), 'the strip counts the step\'s gates').toBe(String(gatesIn.length));
      expect(chip?.getAttribute('data-gates')).toBe(gatesIn.map((g) => g.type).join(' '));
      // what holds the Stage, on the strip's station and the isometric Stage label: the server's sentence, word for word
      // (R10-03: a paused step with a held release read "waits for a person to decide" while the server said no person decides)
      const station = strip.querySelector(`[data-rung="${env}"]`)!.textContent!;
      const label = deliveryRungs({ name: svc, version: '', targets: [], dlv: { ...isoDlv(envRead, svc, []), steps } } as never)!.rungs.find((r) => r.env.name === env)!.stages!.map((x) => x.n.sub).join(' ');
      if (['paused', 'failed', 'frozen', 'autohold', 'waiting'].includes(step.condition)) {
        expect(station, 'the strip says the server\'s hold').toContain(step.next);
        expect(label, 'the drawing says the server\'s hold').toContain(step.next);
      }
      if (step.condition === 'paused') for (const said of [station, label]) expect(said).not.toMatch(/waits for a person to decide/);
      // cold test 14 C9: the gate chip before a Stage waiting for a person names what waits there, the server's waits
      if (step.condition === 'waiting' && chip) expect(chip.querySelector('[data-gate-for]')?.textContent?.trim()).toBe(`for ${step.waits}`);
    });
  }

  it('the fixture offers Approve where alice decides, so the agreement above is never vacuous', () => {
    const open = CASES.map(([svc, env]) => FX.services[svc].steps.steps.find((s) => s.environment === env)!);
    expect(open.filter((s) => s.approve).map((s) => `${s.service}/${s.environment}`)).toEqual(['carrier-gateway/prod', 'pay-agent/prod-eu']);
  });

  it('a paused or frozen step offers Approve on no surface', () => {
    const held = Object.values(FX.services).flatMap((s) => s.steps.steps).filter((s) => s.hold);
    expect(held.map((s) => s.hold!.kind).sort()).toEqual(['frozen', 'paused']);
    for (const s of held) {
      expect(s.approve).toBe(false);
      expect(homeDecide(s.service, s.environment)?.acts ?? []).toEqual([]);
      expect(FX.inbox.held?.some((h) => h.name === s.operation)).toBe(false);
    }
  });
});

// (convergence round 3, item 15, R11-03) the live map draws each ladder step's gates from the one served list (pkg/facts
// ladder.checks, the one ladder-step list the map, the panels and the gate dialog count): on the demo's own answers every marker
// lists exactly the served gates of its ladder's step, so the map never says 9 gates where the panel says 6.
import LmMap from '../views/delivery/LmMap.svelte';
import { scopeKey } from './facts.testkit.ts';
type FxMore = { board: DeliveryEnvironments; held: { steps: StepEvaluation[] }; blocked: { steps: StepEvaluation[] }; ladderGates: Record<string, { facts: { key: string; known: boolean; total: number; rows: string[] }[] }>; now: { facts: { key: string; known: boolean; total: number; rows: string[] }[] } };
const FM = FX as unknown as FxMore;
describe('the live map draws the served ladder.checks of every ladder step (RC10, round 3)', () => {
  const M = modelOf(FM.board, FX.inbox, { held: FM.held.steps, blocked: FM.blocked.steps });
  const served = (o: string) => FM.ladderGates[o]?.facts[0];
  const typeOf = (row: string) => new URLSearchParams(row).get('type') ?? '';
  for (const l of M.ladders) {
    it(`${l.name}: each step's marker lists the served gates`, async () => {
      vi.spyOn(api, 'facts').mockImplementation(async (q) => ({ facts: (q.keys ?? '').split(',').map((key) => {
        const f = key === 'ladder.checks' ? served(q.object ?? '') : FM.now.facts.find((x) => x.key === key && !q.object);
        return f ? { ...f, key, scope: {}, asOf: '' } : { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' };
      }) }) as never);
      const d = put(LmMap, { X: { rungs: M.rungs, ladders: [l], toks: M.toks, flat: false }, F: null, ongate: () => {} });
      await settle();
      let compared = 0;
      for (let i = 1; i < l.path.length; i++) {
        const [a, b] = [l.path[i - 1], l.path[i]], f = served(`${l.name}/${a}>${b}`);
        expect(f?.known, `${l.name} ${a}>${b} is served`).toBe(true);
        const want = (f?.rows ?? []).map(typeOf).sort();
        const got = [...d.querySelectorAll(`[data-edge="${a}>${b}"]:not(.mt-sfold) .lm-g`)].map((g) => (g as HTMLElement).dataset.gate!.split('|')[1]).sort();
        expect(got, `${l.name} ${a}>${b}: the marker's gates are the served ones`).toEqual(want);
        expect(got.length, 'and as many').toBe(f!.total);
        compared += want.length;
      }
      expect(compared, 'the ladder carries gates, so the agreement is never vacuous').toBeGreaterThan(0);
    });
  }
  it('every ladder the board draws has its steps served', () => {
    expect(M.ladders.length).toBeGreaterThan(0);
    for (const l of M.ladders) for (let i = 1; i < l.path.length; i++) expect(served(`${l.name}/${l.path[i - 1]}>${l.path[i]}`), `${l.name}`).toBeTruthy();
  });
});
