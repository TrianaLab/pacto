// One evaluation per step and candidate (unified audit R7-04, RC10, lane ax). The gates into a Stage are judged for the
// version that would move next, never for the one that runs: a change waiting there for a person reads its own checks
// (decisionChecklist, the decision's list), a candidate a gate holds (the To do's wait, the same blocked read Delivery
// and the To do list draw) reads that gate as the Problem that holds it, and with neither the step's gates read as the
// ladder strip reads them. The Stage's list, its drawing, its next-promotion line and its To do therefore never disagree
// on whether readiness holds 1.9.0.
import { changeGates, type Check, type StepGate, type Waits } from '../verdict.ts';

export type StepWait = Waits & { why?: string };

// stepChecks: the gates into a step for its candidate. wait is the hold the To do reads for this service and environment
// (null when nothing holds a candidate there); self names the Stage for a gate its map sets but it does not run yet.
export function stepChecks(into: readonly StepGate[], wait: StepWait | null | undefined, self = ''): Check[] {
  const cs = changeGates(into, null, '', undefined, self);
  if (!wait) return cs;
  const why = `keeps ${wait.ver || 'the next version'} waiting${wait.why ? `: ${wait.why.replace(/^[^:]*:\s*/, '')}` : ''}`;
  return cs.map((c) => (c.gate === wait.dim ? { ...c, tri: 'Problem', state: 'fail', blocking: true, held: true, why, text: `${c.label}: Problem, ${why}` } : c));
}

// waitOf: the hold on a candidate of svc into env among the To do's waits, the first that names both
export const waitOf = (waits: readonly StepWait[] | null | undefined, svc: string, env: string): StepWait | null => (waits ?? []).find((w) => w.svc === svc && w.env === env) ?? null;

// heldBy: what one gate type holds now over every step it guards (the services it keeps waiting, as each ladder's held
// counts say), 'unknown' when one of its verdicts there is unknown. The gate dialog, the drawing's gate label and the
// Delivery strip read this one count (R8-03, RC10).
type LadderGates = { gates: Record<string, readonly { type: string; state?: string }[]>; held?: Record<string, number> | null };
export function heldBy(ladders: readonly LadderGates[], type: string): number | 'unknown' {
  let n = 0;
  for (const l of ladders) for (const [sg, gs] of Object.entries(l.gates)) {
    const x = gs.find((y) => y.type === type);
    if (!x) continue;
    if (x.state === 'unknown') return 'unknown';
    if (x.state === 'holding') n += l.held?.[sg] ?? 0;
  }
  return n;
}
