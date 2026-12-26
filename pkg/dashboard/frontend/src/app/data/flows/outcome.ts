// R7-07 (RC50): the one recorded outcome of a decision. A person's Approve, Reject or accept is an Approval the operation
// records in status.approvals with who signed it, when and the reason they typed (the note). The ended decision's
// headline, its person gate, its confirm step and the Audit log all say the decision from this one rule, so a reject never
// reads "nobody approved", and its reason is never lost between the confirm step and the record.
import { actorWord } from '../../../lib/format.ts';
import { localStamp } from '../../kit/kit.ts';

export type Approval = { by: string; decision: string; note?: string; authTime?: string; accessAt?: string };
export type Recorded = { decision: 'reject' | 'approve' | 'accept-unknown'; verb: string; by: string; at: string; reason: string; text: string };
const VERB: Record<Recorded['decision'], string> = { reject: 'Rejected', approve: 'Approved', 'accept-unknown': 'Unknown accepted' };

// reasonSaid: a decision's reason as every surface says it
export const reasonSaid = (r: string) => (r.trim() ? `Reason: ${r.trim()}` : 'No reason given');

// recordedOutcome: the decision the record holds, a reject first (a reject ends the change whatever was approved before
// it); null while nobody decided
export function recordedOutcome(approvals: readonly Approval[] | null | undefined): Recorded | null {
  const as = approvals ?? [];
  const a = [...as].reverse().find((x) => x.decision === 'reject') ?? [...as].reverse().find((x) => x.decision === 'approve' || x.decision === 'accept-unknown');
  if (!a) return null;
  const decision = a.decision as Recorded['decision'];
  const at = a.accessAt || a.authTime || '', by = actorWord(a.by), reason = (a.note ?? '').trim();
  const text = `${VERB[decision]} by ${by}${at ? ' at ' + localStamp(at) : ''}${decision === 'reject' ? `. ${reasonSaid(reason)}.` : reason ? `. ${reasonSaid(reason)}.` : '.'}`;
  return { decision, verb: VERB[decision], by, at, reason, text };
}
