// The path to production, as the server evaluates it once per step and candidate (unified audit RC10,
// GET /api/delivery/steps): the gates on the step into each Stage with each one's result, the hold (paused or frozen),
// the approvals recorded, the state, the next-promotion sentence and whether Approve is offered. The Stage page, the
// decision page, the service's ladder strip and its drawing read these answers; none evaluates a gate itself.
import { cached } from '../core.ts';
import { api, type StepEvaluation } from '../../../lib/api.ts';
import { gateName } from '../../kit/vocab.ts';
import { gateLabel, type Check, type CheckCount, type Tri } from '../verdict.ts';

export type { StepEvaluation };

// every step of a service, cached per snapshot so the Stage page, the service page and its drawing share one answer
export const readSteps = (svc: string): Promise<StepEvaluation[]> =>
  cached(`dlv:steps:${svc}`, () => api.deliverySteps({ service: svc })).then((x) => x.steps ?? []);
// the step one change is judged on (a decision page): the same evaluation its Stage reads
export const readStepOf = (ns: string, operation: string): Promise<StepEvaluation | null> =>
  cached(`dlv:steps:op:${ns}/${operation}`, () => api.deliverySteps({ namespace: ns, operation })).then((x) => x.steps?.[0] ?? null);

// the Stage conditions that hold a step (the board's states said first): the step's next sentence is the hold's words
const HELD = new Set(['paused', 'failed', 'frozen', 'autohold', 'waiting']);
// stepKey: one Stage's key, the same for a step and a board row (cluster, namespace and name)
export const stepKey = (x: { cluster?: string | null; namespace: string; stage: string }) => `${x.cluster ?? ''}|${x.namespace}/${x.stage}`;
// the step of one Stage among a service's steps
export const stepOfStage = (steps: readonly StepEvaluation[] | null | undefined, key: string): StepEvaluation | null => steps?.find((s) => stepKey(s) === key) ?? null;
// stepHoldSaid: what holds one Stage, in the server's words (its step's next sentence); '' when nothing holds it
export const stepHoldSaid = (s: StepEvaluation | null | undefined): string => (s && HELD.has(s.condition) ? s.next : '');
// stepHeld: whether the Stage's condition holds its step (paused, failed, frozen, on auto-hold or waiting for a person)
export const stepHeld = (s: StepEvaluation | null | undefined): boolean => !!s && HELD.has(s.condition);

// the step into env among a service's steps: the first Stage there (a Stage per cluster shares the ladder's gates)
export const stepInto = (steps: readonly StepEvaluation[] | null | undefined, env: string): StepEvaluation | null => steps?.find((s) => s.environment === env) ?? null;

const TRI: Record<NonNullable<StepEvaluation['gates']>[number]['result'], Tri> = { pass: 'OK', accepted: 'OK', fail: 'Problem', unknown: "Can't tell", waiting: "Can't tell", notrun: "Can't tell" };
// the gates a change passes on the way in: every gate on the step but those that judge the release after it lands
// (verify, soak), which the Stage's Rules list as After release, unless one failed, could not tell or was accepted
const SHOWN_AFTER = new Set(['fail', 'unknown', 'accepted']);
export const gatesIn = (s: StepEvaluation | null | undefined) => (s?.gates ?? []).filter((g) => !g.after || SHOWN_AFTER.has(g.result));
// a step's gates on the way in as the rows a checklist draws, in the server's words: its result and reason, never re-judged
export const checksOf = (s: StepEvaluation | null | undefined): Check[] =>
  gatesIn(s).map((g) => {
    const label = g.name ? gateLabel(g.name) : gateName(g.type);
    const state = g.result === 'notrun' ? 'unknown' : g.result;
    return { gate: g.name || g.type, label, tri: TRI[g.result], state, text: `${label}: ${g.reason || g.rule}`, why: g.reason || undefined, by: g.by || undefined, ...(g.cause ? { cause: g.cause } : {}), ...(g.remedy ? { remedy: g.remedy } : {}), ...(g.result === 'waiting' ? { wait: true } : {}), ...(g.result === 'notrun' ? { notRun: true } : {}) };
  });

// a step's gates counted as the ladder strip's chip says them: the platform's and the service's, from the server's counts
export const stepCount = (s: StepEvaluation, said: string): CheckCount => { const shown = gatesIn(s), p = shown.filter((g) => g.platform).length; return { platform: p, services: shown.length - p, text: String(shown.length), said }; };

// what a page says about a step from the server's words: whether a freeze or a pause holds it, and the waiting line naming
// the version a person decides (the hold's sentence and the next-promotion sentence are the server's StepEvaluation.next)
export const stepSaid = (s: StepEvaluation | null | undefined) => ({
  frozen: s?.hold?.kind === 'frozen', paused: s?.hold?.kind === 'paused',
  waits: s?.condition === 'waiting' ? `${s.waits || 'A change'} waits here for a person` : '',
  open: !!s?.operation && !s.recorded,
});

// a blocked step (GET /api/delivery/steps?blocked=true): the gate that fails it, and the finding dimension that gate reads
// as (the Why? drawer's checks:<svc>:<dim>)
const GATE_DIM: Record<string, string> = { readiness: 'readiness', check: 'contract', health: 'health', verify: 'runtime' };
export const blockedFail = (b: StepEvaluation) => (b.gates ?? []).find((g) => g.result === 'fail') ?? null;
export const blockedDim = (b: StepEvaluation) => GATE_DIM[blockedFail(b)?.type ?? ''] ?? '';
