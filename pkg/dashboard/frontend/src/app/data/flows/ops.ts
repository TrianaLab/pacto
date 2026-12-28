// The one operation registry (unified audit round 9, lane flows, M-F2: RC50 RC02 RC51). Every operation that changes
// something is named here once: the write operations of the one write path (data/write.ts WRITE), the Stage operations
// (data/stageOps.ts DAY2) and the confirm dialogs (kit/acting.ts actions, by id prefix). Each says what kind of object it
// changes, its verb (the one permission rule: kit/acting.ts canAct reads OP_VERB from here), the words its confirm or
// Review says, and where a person runs it (via):
//   changeflow  Review and publish (kit/ChangeFlow in the one drawer): a block, a draft, a declaration or an acceptance
//   confirm     the one confirm dialog (kit/ActionConfirm, data-act), then the shared 10 s Undo window
//   stage       a Stage operation's dialog (OpsGroup), planned first, then the shared 10 s Undo window
// opCheck.registry.test.ts iterates it: an operation missing here, or a write that skips the one write path, fails.
// No imports: kit/acting.ts reads it on the first load.
import type { Verb } from '../../kit/acting.ts';

export type OpVia = 'changeflow' | 'confirm' | 'stage';
// destroys (R17-27, RC96): it removes something a person cannot get back from here; its confirm and its publish draw the
// one destructive style (btn danger), never the green of a publish
export type OpSpec = { kind: string; verb: Verb; confirm: string; via: OpVia; destroys?: true };
// confirm: the title the person reads before it runs; {name} is the object it acts on
export const OPS = {
  // write operations (data/write.ts WRITE)
  blockPublish: { kind: 'block', verb: 'publish', confirm: 'Publish {name}', via: 'changeflow' },
  blockPublishSet: { kind: 'block', verb: 'publish', confirm: 'Publish {name} and what it needs', via: 'changeflow' },
  blockPreview: { kind: 'environment', verb: 'create', confirm: 'Try {name} in a temporary environment', via: 'changeflow' },
  blockPreviewDiscard: { kind: 'environment', verb: 'remove', confirm: 'Discard the temporary environment {name}', via: 'confirm', destroys: true },
  blockPreviewExtend: { kind: 'environment', verb: 'edit', confirm: 'Keep the temporary environment {name} longer', via: 'changeflow' },
  blockDraftPublish: { kind: 'draft', verb: 'publish', confirm: 'Publish the draft {name}', via: 'confirm' },
  blockDraftAsk: { kind: 'draft', verb: 'edit', confirm: 'Ask for {name}', via: 'changeflow' },
  blockDraftWithdraw: { kind: 'draft', verb: 'withdraw', confirm: 'Withdraw the draft {name}', via: 'confirm' },
  fleetAcceptExecute: { kind: 'service', verb: 'publish', confirm: 'Accept the ranges {name} proposes', via: 'changeflow' },
  fleetDeclareAccept: { kind: 'service', verb: 'declare', confirm: 'Declare {name}', via: 'changeflow' },
  fleetCreateServiceAccept: { kind: 'service', verb: 'create', confirm: 'Create the service {name}', via: 'changeflow' },
  deliveryPropose: { kind: 'operation', verb: 'operate', confirm: '{name}', via: 'stage' },
  deliveryDecide: { kind: 'operation', verb: 'decide', confirm: 'Approve {name}', via: 'confirm' },
  deliveryCancel: { kind: 'operation', verb: 'decide', confirm: 'Withdraw {name}', via: 'confirm' },
  deliveryLadderConfirm: { kind: 'ladder', verb: 'decide', confirm: 'Confirm the environment {name}', via: 'confirm' },
  fleetClusterApprove: { kind: 'cluster', verb: 'decide', confirm: 'Approve the cluster {name}', via: 'changeflow' },
  // Stage operations (data/stageOps.ts DAY2): a restore or a backup of another team's data box is asked of its owners
  promote: { kind: 'stage', verb: 'operate', confirm: 'Promote {name}', via: 'stage' },
  restart: { kind: 'stage', verb: 'operate', confirm: 'Restart {name}', via: 'stage' },
  'scale-override': { kind: 'stage', verb: 'operate', confirm: 'Scale {name}', via: 'stage' },
  'rotate-secret': { kind: 'stage', verb: 'operate', confirm: 'Rotate the secrets of {name}', via: 'stage' },
  pause: { kind: 'stage', verb: 'operate', confirm: 'Pause promotions of {name}', via: 'stage' },
  resume: { kind: 'stage', verb: 'operate', confirm: 'Resume promotions of {name}', via: 'stage' },
  rollback: { kind: 'stage', verb: 'operate', confirm: 'Roll back {name}', via: 'stage' },
  restore: { kind: 'databox', verb: 'request', confirm: 'Restore {name}', via: 'stage' },
  backup: { kind: 'databox', verb: 'request', confirm: 'Back up {name} now', via: 'stage' },
  'break-glass': { kind: 'stage', verb: 'operate', confirm: 'Ask for emergency access to {name}', via: 'stage' },
} as const satisfies Record<string, OpSpec>;
export type OpId = keyof typeof OPS;

// The confirm dialogs, by the id prefix their data layer plans (kit/acting.ts actions.plan): each is the one confirm and
// the shared Undo window, and its verb is the permission it asks (kit/acting.ts wantOf reads it)
export const ACTS = {
  'approve:': { kind: 'operation', verb: 'decide', confirm: 'Approve {name}', via: 'confirm' },
  'hold:': { kind: 'operation', verb: 'decide', confirm: 'Reject {name}', via: 'confirm' },
  'accept:': { kind: 'operation', verb: 'decide', confirm: 'Accept the unknown of {name}', via: 'confirm' },
  'withdraw:': { kind: 'operation', verb: 'decide', confirm: 'Withdraw {name}', via: 'confirm' },
  'reject:': { kind: 'operation', verb: 'decide', confirm: 'Reject {name}', via: 'confirm' },
  // a rollback is asked, never decided here: anyone who may create an operation in the namespace asks for it and the Stage's
  // approval rule decides who approves (undoPlan's why), so it is a request of the owning team, as a restore is
  'undo:': { kind: 'operation', verb: 'request', confirm: 'Roll back to {name}', via: 'confirm' },
  'ladder:': { kind: 'ladder', verb: 'decide', confirm: 'Confirm the environment {name}', via: 'confirm' },
  'raise:': { kind: 'stage', verb: 'operate', confirm: 'Raise {name}', via: 'confirm' },
  'op:': { kind: 'stage', verb: 'operate', confirm: '{name}', via: 'confirm' },
  'discard:': { kind: 'environment', verb: 'operate', confirm: 'Discard the temporary environment {name}', via: 'confirm', destroys: true },
  'draft-publish:': { kind: 'draft', verb: 'publish', confirm: 'Publish the draft {name}', via: 'confirm' },
  'draft-withdraw:': { kind: 'draft', verb: 'withdraw', confirm: 'Withdraw the draft {name}', via: 'confirm' },
  'settings-rollback:': { kind: 'settings', verb: 'publish', confirm: 'Roll back settings to version {name}', via: 'confirm' },
} as const satisfies Record<string, OpSpec>;

export const OP_VERB: Record<string, Verb> = Object.fromEntries(Object.entries(OPS).map(([id, s]) => [id, s.verb]));
// confirmOf: the words an operation's confirm says about name
export const confirmSaid = (s: Pick<OpSpec, 'confirm'>, name: string) => s.confirm.replace('{name}', name);
// actOf: the confirm dialog an action id opens, by its prefix (accept:range: accepts a range: a publish, not a decision)
export const actOf = (id: string): OpSpec | null => (id.startsWith('accept:range:') ? null : (Object.entries(ACTS).find(([p]) => id.startsWith(p))?.[1] ?? null));
