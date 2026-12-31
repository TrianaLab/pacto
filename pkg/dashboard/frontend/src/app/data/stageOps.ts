// The day-2 operations of a Stage and the one rule for which of them apply now (unified audit round 2 V13, round 3 W21,
// RC11). Pure: every surface that offers an operation (the Stage dialog, the palette, a hold's release, a ?op= link) reads
// it, so none offers one the Stage's state rules out. data/api/ops.ts re-exports it.
// The one Stage operation list (unified audit round 2, V13, RC11).
// The DAY2 operations, in its order. type is the delivery operation Pacto plans and proposes for it on the
// service's Stage (pkg/delivery day-2 types). what is the dialog's subtitle, a whole sentence (cold test 15 M5).
// label is what a person asks for, the server's (auditlog Actions Ask, else Noun: data/actions.ts actionAsk), never a word
// kept here.
export const DAY2: [id: string, label: string, what: string, type: string][] = [
  ['promote', actionAsk('promote'), 'It ships the candidate Pacto found for this environment; the plan names who it would break and who is asked', 'delivery.pacto.trianalab.io/promote'],
  ['restart', actionAsk('restart'), 'It rolls the pods one at a time and changes no configuration', 'delivery.pacto.trianalab.io/restart'],
  ['scale-override', actionAsk('scale-override'), 'It sets a temporary replica count that reverts on its own', 'delivery.pacto.trianalab.io/scale-override'],
  ['rotate-secret', actionAsk('rotate-secret'), 'It sets a new value through the secrets store, and consumers can restart', 'delivery.pacto.trianalab.io/rotate-secret'],
  ['pause', actionAsk('pause'), "This service's promotions into this environment wait until it is unfrozen; other services keep moving", 'delivery.pacto.trianalab.io/freeze'],
  ['resume', actionAsk('resume'), "This service's promotions into this environment continue", 'delivery.pacto.trianalab.io/unfreeze'],
  ['rollback', actionAsk('rollback'), 'It goes back to the version that ran before', 'delivery.pacto.trianalab.io/rollback'],
  ['restore', actionAsk('restore'), 'It brings the data back from a backup or from a moment it can return to', 'delivery.pacto.trianalab.io/restore'],
  ['backup', actionAsk('backup'), 'It takes a backup of the database now, outside its schedule', 'delivery.pacto.trianalab.io/backup'],
  ['break-glass', actionAsk('break-glass'), "It grants time-boxed elevated access with a reason, a person's approval and an automatic revoke", 'delivery.pacto.trianalab.io/break-glass'],
];
// the operations on one data box (#452 Lane M item 9): opened from that box's page only (?op=restore&configuration=),
// never listed on a Stage, so a service with no backup policy shows neither
export const ON_BOX = ['restore', 'backup'];
// stageOps (round 3 W21, RC11): the one Stage operation list, filtered by the Stage's state. Every surface that offers a
// day-2 operation (the Stage dialog's row, the palette, a hold's release button, a ?op= link) reads it, so an operation that
// does not apply now is offered nowhere: none without a Stage; Freeze only while it is not frozen and Unfreeze only while
// it is (neither while that is unknown); Roll back only with an undo; Promote only with a candidate and never while the
// Stage is paused (nothing applies until Pacto reads it again) or frozen (R14-05: a frozen Stage offered Promote). Restore and Back up now live on a data box's page.
// env: the environment of the Stage read, where an address that opens one of its operations lands (#/stages/<svc>/<env>?op=)
export type StageState = { stage: boolean; frozen: boolean | null; paused?: boolean; undo?: boolean; promote?: boolean; env?: string };
export type StageOp = (typeof DAY2)[number];
export function stageOps(s: StageState | null | undefined, o: { bgMore?: boolean } = {}): StageOp[] {
  if (!s?.stage) return [];
  return DAY2.filter(([id]) => !ON_BOX.includes(id) && !(o.bgMore && id === 'break-glass')
    && (id !== 'pause' || s.frozen === false) && (id !== 'resume' || s.frozen === true) && (id !== 'rollback' || !!s.undo) && (id !== 'promote' || (!!s.promote && !s.paused && s.frozen !== true)));
}
// a Stage as stageOps reads it: its freeze and pause from the server's step (GET /api/delivery/steps frozen, paused), the
// undo and promote offers from its row; with no step read, its freeze is unknown, so neither Freeze nor Unfreeze is offered
export const stageStateOf = (r: { environment?: string; offers?: { action?: string; available?: boolean }[] | null } | null | undefined, step: { frozen: boolean; paused: boolean } | null | undefined): StageState | null =>
  r ? { stage: true, frozen: step ? step.frozen : null, paused: !!step?.paused, undo: !!r.offers?.some((x) => x.action === 'undo' && x.available), promote: !!r.offers?.some((x) => x.action === 'promote' && x.available), ...(r.environment ? { env: r.environment } : {}) } : null;
// opHref: the address that opens one of a Stage's operations: its Stage page, the one page that operates it (OpsGroup ?op=);
// '' while the environment is unknown, so no surface offers an operation it cannot open
export const opHref = (svc: string, s: StageState | null | undefined, op: string) =>
  s?.env ? `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(s.env)}?op=${op}` : '';
// What releases a held Stage, from the same state: a frozen Stage is released by Unfreeze (a stageOps operation); a paused
// one resumes on its own once Pacto reads it again, so its release is the cluster's data source, never a person's decision.
export type StageRelease = { label: string; op?: string; href?: string; how: string };
export function stageRelease(s: StageState | null | undefined): StageRelease | null {
  if (!s?.stage) return null;
  if (s.paused) return { label: 'Resume: check the cluster\'s data source', href: '#/build/path/sources?focus=src%3Ak8s', how: 'Pacto resumes the Stage on its own once it reads it again; no person decides it' };
  if (s.frozen) return stageOps(s).some(([id]) => id === 'resume') ? { label: 'Unfreeze', op: 'resume', how: 'A person unfreezes it' } : null;
  return null;
}
// an operation the Stage dialog opens from an address (?op=<id>) only when stageOps lists it now
export const opApplies = (id: string, s: StageState | null | undefined, o: { bgMore?: boolean } = {}) => ON_BOX.includes(id) || stageOps(s, o).some(([x]) => x === id);

// the registered fact (factRegistry.ts): who may run each Stage operation (canAct over OP_VERB, kit/acting.ts)
import type { Fact } from './factRegistry.ts';
import { actionAsk } from './actions.ts';
export const FACT: Fact = { id: 'permission.op', kind: 'permission', selector: 'kit/acting.ts#canAct', read: '', surfaces: ['data-op', 'data-op-open', 'data-st-unfreeze', 'data-op-denied'] };

// The day-2 dialog's field verdicts (R15-09, R15-forms): the delivery plan is the one validator. A refusal that names a
// parameter the server names (delivery.AdmitDay2: "Replicas must be between 0 and 10, not 15.") is that field's, any
// other the dialog's own.
import type { FieldRefusal } from '../kit/fieldCheck.svelte.ts';
const PARAM_FIELD: Record<string, string> = { replicas: 'replicas', expiresAt: 'expires', reason: 'reason', minutes: 'dur', role: 'role', pointInTime: 'pitr', snapshot: 'snap', onBehalfOf: 'behalf' };
// R15-fields: a refused plan serves each conflict and failed gate as a refusal (pkg/delivery PlanRefusals: its catalog code
// and the parameter it names, path), the one reading the CLI and MCP get too; the dialog maps that parameter to its field
type Served = { code: string; path?: string; message: string };
export const conflictsAt = (p: { refusals?: Served[] | null }): FieldRefusal[] => (p.refusals ?? []).map((r) => ({ code: r.code, path: PARAM_FIELD[r.path ?? ''] ?? '', message: r.message }));
// the conflicts no field shows, which the plan's callout says: every one but those a served refusal puts at a field. The
// served refusal says its conflict as a sentence (PlanRefusals: a capital letter first, a full stop last), so the two
// are matched by their words
const words = (s: string) => s.replace(/\.$/, '').toLowerCase();
export const looseConflicts = (p: { conflicts?: string[] | null; refusals?: Served[] | null }): string[] => (p.conflicts ?? []).filter((c) => !(p.refusals ?? []).some((r) => PARAM_FIELD[r.path ?? ''] && words(c).endsWith(words(r.message))));
