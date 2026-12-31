// The path to production, as the server evaluates it once per step and candidate (unified audit RC10,
// GET /api/delivery/steps): the gates on the step into each Stage with each one's result, the hold (paused or frozen),
// the approvals recorded, the state, the next-promotion sentence and whether Approve is offered. The Stage page, the
// decision page, the service's ladder strip and its drawing read these answers; none evaluates a gate itself.
import { cached } from '../core.ts';
import { is, wordOf } from '../states.ts';
import { api, type StepEvaluation } from '../../../lib/api.ts';
import { gateName, gateDimension } from '../../kit/vocab.ts';
import { gateLabel, type Check, type GateState, type Tri } from '../verdict.ts';
import { actorWord } from '../../../lib/format.ts';

export type { StepEvaluation };

// every step of a service, cached per snapshot so the Stage page, the service page and its drawing share one answer
export const readSteps = (svc: string): Promise<StepEvaluation[]> =>
  cached(`dlv:steps:${svc}`, () => api.deliverySteps({ service: svc })).then((x) => x.steps ?? []);
// the step one change is judged on (a decision page): the same evaluation its Stage reads
export const readStepOf = (ns: string, operation: string): Promise<StepEvaluation | null> =>
  cached(`dlv:steps:op:${ns}/${operation}`, () => api.deliverySteps({ namespace: ns, operation })).then((x) => x.steps?.[0] ?? null);

// stepKey: one Stage's key, the same for a step and a board row (cluster, namespace and name)
export const stepKey = (x: { cluster?: string | null; namespace: string; stage: string }) => `${x.cluster ?? ''}|${x.namespace}/${x.stage}`;
// the step of one Stage among a service's steps
export const stepOfStage = (steps: readonly StepEvaluation[] | null | undefined, key: string): StepEvaluation | null => steps?.find((s) => stepKey(s) === key) ?? null;
// stepHoldSaid: what holds one Stage, in the server's words (its step's next sentence); '' when nothing holds it
export const stepHoldSaid = (s: StepEvaluation | null | undefined): string => (s && stepHeld(s) ? s.next : '');
// stepHeld: whether the Stage's condition holds its step (paused, failed, frozen, on auto-hold or waiting for a person)
export const stepHeld = (s: StepEvaluation | null | undefined): boolean => !!s?.held;

// the step into env among a service's steps: the first Stage there (a Stage per cluster shares the ladder's gates)
export const stepInto = (steps: readonly StepEvaluation[] | null | undefined, env: string): StepEvaluation | null => steps?.find((s) => s.environment === env) ?? null;

// a gate result as a checklist's three words, by what the server says the result means
const triOf = (r: string): Tri => (is('gate.result', r, 'passed') ? 'OK' : is('gate.result', r, 'failed') ? 'Problem' : "Can't tell");
// the gates a change passes on the way in, as the server marks them (each gate's in; counts.in counts the same gates)
export const gatesIn = (s: StepEvaluation | null | undefined) => (s?.gates ?? []).filter((g) => g.in);
// a step's gates on the way in as the rows a checklist draws, in the server's words: its result and reason, never re-judged
// reasonOf: a gate's served reason in a person's words: who decided reads as their name (actorWord, the one wording the
// decision's banner reads too, W9 cold approver m5), and the reasons it lists one per line (the served reasons: an impact
// check on a partial graph) are taken out of the sentence, so four causes never read as one run-on list
export const reasonOf = (g: Pick<NonNullable<StepEvaluation['gates']>[number], 'reason' | 'rule' | 'reasons'>): string => {
  const r = actorWord(g.reason || g.rule), list = (g.reasons ?? []).join(', ');
  return list && r.includes(list) ? r.replace(`: ${list}`, '').replace(list, '').replace(/[:,\s]+$/, '') : r;
};
export const checksOf = (s: StepEvaluation | null | undefined): Check[] =>
  gatesIn(s).map((g) => {
    const label = g.name ? gateLabel(g.name) : gateName(g.type);
    const state = wordOf('gate.result', g.result, g.result) as GateState;
    const said = reasonOf(g), split = !!g.reasons?.length && said !== actorWord(g.reason || g.rule);
    // W9: the served verdict, accept and accepts, as the server judged them: no page re-judges which gate a decision accepts
    return { gate: g.name || g.type, label, tri: triOf(g.result), kind: g.verdict, ...(g.accept ? { accept: true, accepts: g.accepts ?? [] } : {}), ...(split ? { reasons: g.reasons ?? [] } : {}), state, text: `${label}: ${said}`, why: g.reason ? said : undefined, by: g.by || undefined, ...(g.cause ? { cause: g.cause } : {}), ...(g.remedy ? { remedy: g.remedy } : {}), ...(is('gate.result', g.result, 'waiting') ? { wait: true } : {}), ...(is('gate.result', g.result, 'notrun') ? { notRun: true } : {}), ...(is('gate.result', g.result, 'nothere') ? { na: true } : {}), ...(is('gate.result', g.result, 'pass') && !g.by ? { own: true } : {}) };
  });


// what a page says about a step from the server's words: whether a freeze or a pause holds it, and the waiting line naming
// the version a person decides (the hold's sentence and the next-promotion sentence are the server's StepEvaluation.next)
export const stepSaid = (s: StepEvaluation | null | undefined) => ({
  frozen: s?.hold?.kind === 'frozen', paused: s?.hold?.kind === 'paused',
  waits: s?.condition === 'waiting' ? `${s.waits || 'A change'} waits here for a person` : '',
  open: !!s?.operation && !s.recorded,
});

// a blocked step (GET /api/delivery/steps?blocked=true): the gate that fails it, and the finding dimension that gate reads
// as (the Why? drawer's checks:<svc>:<dim>)
export const blockedFail = (b: StepEvaluation) => (b.gates ?? []).find((g) => is('gate.result', g.result, 'failed')) ?? null;
export const blockedDim = (b: StepEvaluation) => gateDimension(blockedFail(b)?.type ?? '');
