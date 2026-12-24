// One evaluation per step and candidate (unified audit R7-04, RC10, lane ax). The gates into a Stage are judged for the
// version that would move next, never for the one that runs: a change waiting there for a person reads its own checks
// (decisionChecklist, the decision's list), a candidate a gate holds (the To do's wait, the same blocked read Delivery
// and the To do list draw) reads that gate as the Problem that holds it, and with neither the step's gates read as the
// ladder strip reads them. The Stage's list, its drawing, its next-promotion line and its To do therefore never disagree
// on whether readiness holds 1.9.0.
import { changeGates, type Check, type StepGate, type Waits } from '../verdict.ts';
import { gateUnknown, gateHolding } from '../delivery.ts';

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
    if (gateUnknown(x)) return 'unknown';
    if (gateHolding(x)) n += l.held?.[sg] ?? 0;
  }
  return n;
}

// stepHold: what holds a step apart from its gates and decisions, as two separate fields (R8-03, RC10): a paused promoter
// (nothing applies until Pacto reads the Stage again; no person decides it) or a freeze (nothing promotes until a person
// unfreezes it). A pause or a freeze is never mixed into a decision's state: a decision waiting there says the hold too.
export type StepHold = { kind: 'paused' | 'frozen' | null; why: string };
export function stepHold(s: { paused?: string | null; frozen?: boolean | null; frozenWhy?: string | null }): StepHold {
  if (s.paused) return { kind: 'paused', why: s.paused.replace(/[.\s]+$/, '') };
  if (s.frozen) return { kind: 'frozen', why: s.frozenWhy ?? '' };
  return { kind: null, why: '' };
}
// holdSaid: a step's hold in the one sentence the Stage, the decision and the Approve dialog say it in ('' with none)
export const holdSaid = (h: StepHold, env: string, frozenWord: (why: string) => string = (w) => w) =>
  h.kind === 'paused' ? `Paused: ${h.why}. Nothing applies here until Pacto reads the Stage again; no person decides it.`
  : h.kind === 'frozen' ? `${h.why ? frozenWord(h.why).replace(/^frozen/i, 'Frozen').replace(/[.\s]+$/, '') : 'Frozen'}. Nothing promotes into ${env} until a person unfreezes it.`
  : '';

// What holds one environment row of a service (R9-03, RC10): a freeze, a failed change or a change waiting for a person's
// decision, three states that never read as one another. A frozen row reads frozen, never "a change waits for a person to
// decide": nothing waits for a decision there, and the To do lists none. rowHoldSaid is the one phrase every surface (the
// service's ladder, the isometric Stage label) says it in: '' when nothing holds the row.
export type RowHold = { hold?: 'frozen' | 'failed' | 'decision' | ''; holdWhy?: string; wait?: string; held?: boolean; unknown?: boolean };
export function rowHoldSaid(r: RowHold, waits = ''): string {
  if (r.hold === 'frozen') return `${r.holdWhy ? r.holdWhy.replace(/^frozen/i, 'Frozen') : 'Frozen'}; nothing promotes here until a person unfreezes it`;
  if (r.hold === 'failed') return 'its last change failed; nothing promotes here until it is fixed or rolled back';
  if (r.hold === 'decision' || (r.held && !r.hold)) return `${r.wait ? `${r.wait} waits` : waits ? `${waits} waits` : 'a change waits'} for a person to decide`;
  return r.unknown ? 'whether a change waits is unknown' : '';
}
