// The resolved status of a revision per environment (round 3 W06, RC06): published, approved, delivered, observed and
// conformant, each from its own fact. Nothing here infers one state from another: a Stage
// that applied a version says delivered, never running; a target that reports it says observed; an adapter's conformance
// test says conformant; a fact Pacto did not read is Can't tell, never "no". Every view, card, drawing and review preflight
// that states one of these facts reads it here (status.test.ts holds the view-models to it, and its ratchet fails a new
// raw read of a Stage's or a target's fields outside this module). Environment names come from the platform map
// (data/envName). Pure.
import type { Tri } from './verdict.ts';

// fails, passes: a gate verdict's result as the server answers it (every verdict list reads it here)
export const fails = (v: { result?: string }) => v.result === 'Fail';
export const passes = (v: { result?: string }) => v.result === 'Pass';
export type Resolved = { env: string; published: Tri; approved: Tri; delivered: Tri; observed: Tri; conformant: Tri };
export const STATUS_PARTS = ['published', 'approved', 'delivered', 'observed', 'conformant'] as const;

// (R12, lane facts, RC06) the resolved record is the server's: pkg/facts status.perEnv answers one row per environment,
// "<env>: published=OK delivered=Problem observed=Unknown conformant=OK", each part from its own fact (the registry's
// revisions, the Stage's applied version, the version a target reports, its compliance; approved: the Stage applied it, or a
// decision waits for a person to move it there). This module only reads it into words; no caller assembles the facts.
const TRI: Record<string, Tri> = { OK: 'OK', Problem: 'Problem', Unknown: "Can't tell" };
export function resolvedOf(row: string): Resolved {
  const [env, rest = ''] = row.split(': ');
  const part = (k: string): Tri => TRI[new RegExp(`\\b${k}=(\\w+)`).exec(rest)?.[1] ?? ''] ?? "Can't tell";
  return { env, published: part('published'), approved: part('approved'), delivered: part('delivered'), observed: part('observed'), conformant: part('conformant') };
}
// servedStatus: the served record of one environment from a status.perEnv fact, null while it is read or when Pacto reads
// none for that environment
export const servedStatus = (f: { known: boolean; rows?: string[] | null } | null | undefined, env: string): Resolved | null =>
  (f?.known ? (f.rows ?? []).map(resolvedOf).find((r) => r.env === env) ?? null : null);

// The one sentence a revision's state in one environment reads in, from the five parts. what: '1.2.0' or 'pay 1.2.0'.
export function statusSaid(r: Resolved, what: string): string {
  const w = what || 'a version Pacto cannot name';
  const run = r.observed === 'OK' ? `${w} runs in ${r.env}` : r.delivered === 'OK' ? `${w} is delivered to ${r.env}${r.observed === 'Problem' ? ', and no target reports it' : ', and no target reports it yet'}` : r.delivered === 'Problem' ? `${w} is not delivered to ${r.env}` : `whether ${w} is delivered to ${r.env} is unknown`;
  const conf = r.conformant === 'OK' ? 'it conforms' : r.conformant === 'Problem' ? 'it fails its conformance check' : r.observed === 'OK' || r.delivered === 'OK' ? 'its conformance is unknown' : '';
  return conf ? `${run}; ${conf}` : run;
}

// Where a revision runs, as one rule for "runs in N environments" and "runs nowhere": the environments whose target
// reports it. known is false when an environment's report is unread, so "nowhere" is never said over unread facts.
export function runsIn(rs: readonly Resolved[]): { envs: string[]; known: boolean } {
  return { envs: rs.filter((r) => r.observed === 'OK').map((r) => r.env), known: rs.every((r) => r.observed !== "Can't tell") };
}
// verifiedIn: every Stage row of a rung verified its running version (none read is never verified)
export const verifiedIn = (rs: readonly { verified?: boolean | null }[]) => rs.length > 0 && rs.every((r) => !!r.verified);
// NOT_REPORTED: where a revision runs when no record answers for it yet (a version published and delivered nowhere)
export const NOT_REPORTED = 'no target reports where it runs yet';
export function runsSaid(rs: readonly Resolved[]): string {
  const { envs, known } = runsIn(rs);
  if (envs.length) return `runs in ${envs.join(', ')}${known ? '' : '; elsewhere unknown'}`;
  return known ? 'runs nowhere' : NOT_REPORTED;
}

// the registered fact (factRegistry.ts): a revision's state per environment, one set of status words on every surface
import type { Fact } from './factRegistry.ts';
export const FACT: Fact = { id: 'status.perEnv', kind: 'status', selector: 'data/status.ts#resolvedOf', read: 'facts', surfaces: ['data-st-env', 'data-runs'] };

// pactoStageSaid: one of Pacto's own Stages as its switch reads it: verified (ok) or not verified yet (unknown)
export const pactoStageSaid = (s: { verified?: boolean; version?: string }) => { const ok = !!s.verified; return { status: ok ? 'ok' : 'unknown', word: `${s.version || 'version unknown'} ${ok ? 'verified' : 'not verified yet'}` }; };

// (R9-04, RC06) the state words the shell's views used to infer in place, read here once:
// knownTone: something Pacto read (ok) or could not read (unknown); one rule for a chip, a station and a field
export const knownTone = (read?: unknown): 'ok' | 'unknown' => (read ? 'ok' : 'unknown');
// previewSaid: a temporary environment's state as its button reads it: its phase's word, else ready or starting, or
// unknown when Pacto has not read it (ready null)
export const previewSaid = (p: { ready?: boolean | null; phase?: { word?: string } | null }): string => (p.ready === null ? 'state unknown' : p.phase?.word ?? (p.ready ? 'ready' : 'starting'));
// fieldState: an inferred field as the gap view draws it: proposed (accepted) or kept unknown
export const fieldState = (accepted: boolean) => (accepted ? { word: 'proposed', tone: 'ok' as const, edge: 'proposes', style: 'solid' as const } : { word: 'kept unknown', tone: 'unknown' as const, edge: 'unknown', style: 'dash' as const });
// signsHere: whether the person signs a declaration in this browser (a fresh login signs; anything else names why not)
export const cannotSignWhy = (s?: { mode?: string; reason?: string } | null): string => (s && s.mode !== 'fresh-login' ? s.reason ?? '' : '');

// R9-04 (RC06): which per-environment status parts each registered write may advance. A publish records a version as
// published and nothing more; a person's decision is the only approval; a delivery, an observation and a conformance
// verdict come from the promoter and the provider's report, never from a write this dashboard sends, and a temporary
// environment, a draft or a cluster approval moves no revision's status at all. status.test.ts iterates every operation
// data/write.ts registers, so a new write cannot skip this table.
import type { WriteOp } from './write.ts';
export type StatusPart = (typeof STATUS_PARTS)[number];
export const ADVANCES: Readonly<Record<WriteOp, readonly StatusPart[]>> = {
  blockPublish: ['published'], blockPublishSet: ['published'], blockDraftPublish: ['published'], fleetAcceptExecute: ['published'],
  fleetDeclareAccept: ['published'], fleetCreateServiceAccept: ['published'],
  deliveryDecide: ['approved'],
  blockPreview: [], blockPreviewDiscard: [], blockPreviewExtend: [], blockDraftAsk: [], blockDraftWithdraw: [],
  deliveryPropose: [], deliveryCancel: [], deliveryLadderConfirm: [], fleetClusterApprove: [],
};
// the parts only the promoter and a provider's report advance
export const REPORTED: readonly StatusPart[] = ['delivered', 'observed', 'conformant'];

// R9 (builder, M-S1): a Stage's drawing state from the state the server counts it in (EnvironmentRow.state, the board's and
// the step evaluation's condition), for the isometric scenes (iso/scenes.ts): a state Pacto could not read is unknown, a Stage
// whose state holds what comes next (the server's holding, delivery.StateHolds) is attention, else ok. One rule, never
// re-derived in a drawing.
export type StageFacts = { state?: string; holding?: boolean };
export const stageState = (rs: readonly StageFacts[]): 'unknown' | 'attention' | 'ok' => (rs.some((r) => r.state === 'unknown') ? 'unknown' : rs.some((r) => r.holding) ? 'attention' : 'ok');

// claimPhaseTone: a claim's provisioning phase (data/api/entity.ts claimsOf) as a tone and its word; a phase the provider
// did not report reads Can't tell.
const CLAIM_PHASE: Record<string, [string, string]> = { ready: ['ok', 'OK'], failed: ['err', 'Problem'], provisioning: ['warn', 'Creating'], requested: ['warn', 'Creating'], deleting: ['warn', 'Deleting'] };
export const claimPhaseTone = (phase: string): [string, string] => CLAIM_PHASE[phase] ?? ['unknown', "Can't tell"];

// claimSaid (R11-04, RC06): the provider version a claim names, by the server's range check (data/api/entity.ts claimsOf,
// Dep.rangeStatus): the version it resolves to when the range holds it, never a version outside the range the service
// accepts as if it were its own ("claims postgresql 17.2.0" while it accepts ^16), and no version when the check is unknown
export const claimSaid = (c: { provider: string; version?: string; compatibility: string; range?: string }): string =>
  !c.version ? c.provider : c.range === 'out-of-range' ? `${c.provider} ${c.version}, outside the ${c.compatibility || 'range'} it accepts` : c.range === 'in-range' ? `${c.provider} ${c.version}` : c.provider;
