// The one record of each decision kind (R10-12, RC82): what a waiting operation asks a person to decide, read by the
// decision page (data/api/decision.ts decisionOf) and its confirm step (data/api/delivery.ts planOf and decisionPlan), so
// both say the same action on the same subject with the same gates. Every operation type of pkg/delivery/types.go maps
// to a kind (decisionKind.test.ts reads that file), and the switch below is exhaustive: no kind falls back to the
// promotion's words (a trust decision confirmed as "Approve: audit-log to prod", 6 gates and "audit-log moves into prod").
import { dayTwo, identity } from '../../kit/human.ts';
import { possessive } from '../../kit/words.ts';

export const OP_TYPE = 'delivery.pacto.trianalab.io/';
export type DecisionKind = 'promote' | 'rollback' | 'override' | 'raise' | 'trust' | 'acknowledge' | 'provision' | 'restore' | 'backup' | 'delete-data' | 'adopt' | 'release' | 'day2' | 'unplanned';
// each Go type id (its last segment) and its kind
export const KIND_OF_TYPE: Readonly<Record<string, DecisionKind>> = {
  promote: 'promote', rollback: 'rollback', override: 'override', autonomy: 'raise', 'autonomy-ramp': 'raise', trust: 'trust', acknowledge: 'acknowledge',
  provision: 'provision', restore: 'restore', backup: 'backup', 'delete-data': 'delete-data', adopt: 'adopt', release: 'release',
  freeze: 'day2', unfreeze: 'day2', restart: 'day2', 'scale-override': 'day2', 'rotate-secret': 'day2', pause: 'day2', resume: 'day2', 'break-glass': 'day2',
  'unplanned-change': 'unplanned',
};
// kindOf: an unknown type (a newer host) reads as a one-off operation on its Stage, never as a promotion; a held change an
// older host lists with no type is a promotion, as the inbox always read it
export const kindOf = (type = ''): DecisionKind => (type ? KIND_OF_TYPE[type.split('/').pop() ?? ''] ?? 'day2' : 'promote');

export type DecisionCtx = { type: string; svc: string; ver?: string; env: string; signer?: { subject?: string; issuer?: string; repository?: string } | null };
// title: the page's heading; action: what Approve does, in words after "Approve: "; subject: who or what it acts on, named
// first in the facts; moves: whether a version moves (only then the step's gates apply and "Where is it now?" is drawn)
export type DecisionRecord = { kind: DecisionKind; title: string; action: string; subject: [string, string] | null; moves: boolean; plan: string[]; impact: string };

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
// the signer a trust decision asks about, in words: its repository when CI signed, else its subject
export const signerWords = (s: DecisionCtx['signer']) => (s?.subject ? identity(s.repository || s.subject) : 'the new signer');

export function decisionRecord(c: DecisionCtx): DecisionRecord {
  const what = `${c.svc}${c.ver ? ' ' + c.ver : ''}`;
  const k = kindOf(c.type);
  const none = { subject: null, moves: false } as const;
  const stays = `no version moves, so ${possessive(c.svc)} consumers keep calling the version that runs.`;
  const r = (title: string, more: Partial<DecisionRecord> & Pick<DecisionRecord, 'plan' | 'impact'>): DecisionRecord => ({ kind: k, title, action: title.charAt(0).toLowerCase() + title.slice(1), ...none, ...more });
  switch (k) {
    case 'promote':
      return r(`${what} to ${c.env}`, { moves: true, plan: [`${what} moves into ${c.env}`], impact: '' });
    case 'override':
      return r(`${what} to ${c.env}, past its gates`, { moves: true, plan: [`${what} moves into ${c.env} although a gate holds it`], impact: '' });
    case 'rollback':
      return r(`Roll ${c.svc} back${c.ver ? ' to ' + c.ver : ''} in ${c.env}`, { moves: true, plan: [`${c.env} runs ${c.ver || 'the version before'} again`], impact: '' });
    case 'raise':
      return r(`${c.svc} promotes automatically into ${c.env}`, { plan: [`${c.svc} promotes into ${c.env} with no person once its gates pass`], impact: `Future ${c.env} promotions of ${c.svc} run without a person after verification.` });
    case 'trust': {
      const who = signerWords(c.signer);
      return r(`Trust ${who} to publish ${c.svc} in ${c.env}`, { subject: ['Signer to trust', `${who}${c.signer?.issuer ? ` (issued by ${c.signer.issuer})` : ''}`],
        plan: [`Pacto pins ${who} as a publisher of ${c.svc}: what it signs is accepted in ${c.env}`, 'No version moves now'], impact: `Versions of ${c.svc} that ${who} signs are offered to ${c.env} from now on; ${stays}` });
    }
    case 'acknowledge':
      return r(`Accept the stand-in in the upstream ${c.svc} follows in ${c.env}`, { plan: ['The Stage offers versions again'], impact: cap(stays) });
    case 'provision':
      return r(`Provision what ${what} asks for in ${c.env}`, { plan: [`The provider creates, updates or removes what ${what} asks for in ${c.env}`], impact: cap(stays) });
    case 'restore':
      return r(`Restore ${c.svc} in ${c.env}`, { plan: [`The backup of ${c.svc} is restored in ${c.env}`], impact: cap(stays) });
    case 'backup':
      return r(`Back up ${c.svc} in ${c.env}`, { plan: [`A backup of ${c.svc} is taken now in ${c.env}, beside its schedule`], impact: cap(stays) });
    case 'delete-data':
      return r(`Delete the data ${c.svc} kept in ${c.env}`, { plan: [`The objects the retire of ${c.svc} kept in ${c.env} are deleted`], impact: 'The data cannot be restored afterwards.' });
    case 'adopt':
      return r(`Switch ${c.svc} in ${c.env} to its signed OCI bundle`, { plan: [`${c.env} applies ${c.svc} from the signed bundle of the version it runs, not from Git`], impact: cap(stays) });
    case 'release':
      return r(`Switch ${c.svc} in ${c.env} back to its Git source`, { plan: [`${c.env} applies ${c.svc} from the source the adopt recorded`], impact: cap(stays) });
    case 'unplanned':
      return r(`Unplanned change of ${c.svc} in ${c.env}`, { plan: ['Pacto recorded a live change no plan made'], impact: cap(stays) });
    case 'day2': {
      const d2 = dayTwo(c.type);
      return r(`${d2?.noun ?? cap((c.type.split('/').pop() ?? 'operation').replace(/-/g, ' '))} of ${c.svc} in ${c.env}`, { plan: [`${d2?.noun ?? 'The operation'} runs on ${c.svc} in ${c.env}`], impact: cap(stays) });
    }
    default: {
      const never: never = k;
      throw new Error(`no decision record for ${String(never)}`);
    }
  }
}

// decisionSigner: who signs the decision is said as such, never as a bare "Signer" beside the signer a trust decision trusts
export const decisionSigner = ([k, v]: [string, string]): [string, string] => (k === 'Signer' ? ['Your decision is signed as', v] : [k, v]);

// kindPlan: the confirm step of a decision that moves no version, from the same record as its page: Approve does the
// record's action (Reject: it does not happen), no step's gates, and the subject first. base is the plan the held list
// gave (why, done, the facts but its consumers, which a decision that moves nothing does not reach).
type Plan = { title: string; plan: string[]; impact: string; why: string; signed: boolean; done: string; facts?: [string, string][]; checks?: unknown[] };
export function kindPlan<P extends Plan>(rec: DecisionRecord, verb: string, base: P): P {
  const hold = verb === 'hold';
  // no step's gates and no checks: a kind that moves nothing waits at no step, and its page lists none either
  const { checks: _none, ...rest } = base;
  void _none;
  return { ...rest, title: `${hold ? 'Reject: do not' : 'Approve:'} ${rec.action}`, plan: hold ? [`${cap(rec.action)} does not happen`, 'The decision is a signed record; anyone with the same rights can ask again'] : rec.plan,
    impact: hold ? 'Nothing changes where it runs now.' : rec.impact, done: hold ? base.done : `Approved: ${rec.action}`,
    facts: [...(rec.subject ? [rec.subject] : []), ...(base.facts ?? []).filter(([k]) => k !== 'Consumers' && k !== 'Approvals' && k !== 'Pacto asks').map((f) => (rec.subject ? decisionSigner(f) : f))] } as P;
}

// whoDecides (R10-36): the approval rule in words, singular for one team ("One person in team payments-leads decides"),
// never "each of these teams" over a list of one
export const whoDecides = (owners: readonly string[]) => (owners.length === 1 ? `One person in team ${owners[0]} decides` : `One person in each of these teams decides: ${owners.join(', ')}`);
