// R7-07 (RC50): the one recorded outcome of a decision. A person's Approve, Reject or accept is an Approval the operation
// records in status.approvals with who signed it, when and the reason they typed (the note). The ended decision's
// headline, its person gate, its confirm step and the Audit log all say the decision from this one rule, so a reject never
// reads "nobody approved", and its reason is never lost between the confirm step and the record.
import { actorWord } from '../../../lib/format.ts';
import { localStamp } from '../../kit/kit.ts';
import { wordOf, is } from '../states.ts';
import { opUntil } from '../write.ts';

export type Approval = { by: string; decision: string; note?: string; authTime?: string; accessAt?: string };
export type Recorded = { decision: 'reject' | 'approve' | 'accept-unknown'; verb: string; by: string; at: string; reason: string; text: string };

// reasonSaid: a decision's reason as every surface says it
// (W9 cold approver m2: its own closing full stop is dropped, since every surface ends the sentence itself)
export const reasonSaid = (r: string) => { const t = r.trim().replace(/\.+$/, ''); return t ? `Reason: ${t}` : 'No reason given'; };

// recordedOutcome: the decision the record holds, a reject first (a reject ends the change whatever was approved before
// it); null while nobody decided
export function recordedOutcome(approvals: readonly Approval[] | null | undefined): Recorded | null {
  const as = approvals ?? [];
  const a = [...as].reverse().find((x) => x.decision === 'reject') ?? [...as].reverse().find((x) => x.decision === 'approve' || x.decision === 'accept-unknown');
  if (!a) return null;
  const decision = a.decision as Recorded['decision'];
  const at = a.accessAt || a.authTime || '', by = actorWord(a.by), reason = (a.note ?? '').trim();
  const text = `${wordOf('decision.recorded', decision)} by ${by}${at ? ' at ' + localStamp(at) : ''}${decision === 'reject' ? `. ${reasonSaid(reason)}.` : reason ? `. ${reasonSaid(reason)}.` : '.'}`;
  return { decision, verb: wordOf('decision.recorded', decision), by, at, reason, text };
}

// R11-26 (RC50): an operation's state as its toast says it, from the phase its record holds (never a timer), in the
// server's words (pkg/facts States operation.phase): Concluded is done (or failed, by its outcome), Running and Verifying
// run, Held waits, anything else is requested. A toast that said "is running" follows the record (followOp).
export type OpPhase = { phase?: string; outcome?: string } | null | undefined;
export const opRunning = (s: OpPhase) => is('operation.phase', s?.phase, 'running');
export function opPhaseSaid(s: OpPhase): string {
  if (is('operation.phase', s?.phase, 'concluded') && s?.outcome && !is('operation.outcome', s.outcome, 'done')) return `${wordOf('operation.outcome', s.outcome, 'failed')}: open its record for why`;
  return wordOf('operation.phase', s?.phase, 'is requested');
}
// followOp: reads the operation's record until its phase leaves running (or the reads run out), then says it once
export async function followOp(ns: string, name: string, said: (s: OpPhase) => void, wait = 1500): Promise<void> {
  let last: OpPhase;
  if (await opUntil(ns, name, (s) => { last = s as OpPhase; return !!s && !opRunning(last); }, wait)) said(last);
}
