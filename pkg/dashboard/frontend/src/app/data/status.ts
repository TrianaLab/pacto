// The resolved status of a revision per environment (round 3 W06, RC06): published, approved, delivered, observed and
// conformant, each OK, Problem or Can't tell, each from its own fact. Nothing here infers one state from another: a Stage
// that applied a version says delivered, never running; a target that reports it says observed; an adapter's conformance
// test says conformant; a fact Pacto did not read is Can't tell, never "no". Every view, card, drawing and review preflight
// that states one of these facts reads it here (status.test.ts holds the view-models to it, and its ratchet fails a new
// raw read of a Stage's or a target's fields outside this module). Environment names come from the platform map
// (data/envName). Pure.
import type { Tri } from './verdict.ts';

// What Pacto read about one revision in one environment. undefined or null: not read. delivered and observed are the
// version the Stage applied and the version a target reports ('' when Pacto read that none is there).
export type EnvFacts = {
  env: string;
  published?: boolean | null;
  approved?: boolean | null;
  delivered?: string | null;
  observed?: string | null;
  conformant?: boolean | null;
};
export type Resolved = { env: string; published: Tri; approved: Tri; delivered: Tri; observed: Tri; conformant: Tri };
export const STATUS_PARTS = ['published', 'approved', 'delivered', 'observed', 'conformant'] as const;

const tri = (b: boolean | null | undefined): Tri => (b == null ? "Can't tell" : b ? 'OK' : 'Problem');
// a version fact against the revision asked about: no revision named asks whether any version is there
const at = (v: string | null | undefined, ver: string): Tri => (v == null ? "Can't tell" : tri(ver ? v === ver : v !== ''));

export function resolvedStatus(f: EnvFacts, ver = ''): Resolved {
  return { env: f.env, published: tri(f.published), approved: tri(f.approved), delivered: at(f.delivered, ver), observed: at(f.observed, ver), conformant: tri(f.conformant) };
}

// A delivery environment row as facts: the Stage applied its version (delivered); a verified row's target reports that
// version (observed); an unverified one has not reported it yet, which is Can't tell, never "not running".
export type RowLike = { environment: string; version?: string | null; verified?: boolean | null };
export const factsOfRow = (r: RowLike): EnvFacts => ({ env: r.environment, delivered: r.version ?? null, observed: r.verified ? r.version ?? null : null });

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
export function runsSaid(rs: readonly Resolved[]): string {
  const { envs, known } = runsIn(rs);
  if (envs.length) return `runs in ${envs.join(', ')}${known ? '' : '; elsewhere unknown'}`;
  return known ? 'runs nowhere' : 'no target reports where it runs yet';
}

// the registered fact (factRegistry.ts): a revision's state per environment, one set of status words on every surface
import type { Fact } from './factRegistry.ts';
export const FACT: Fact = { id: 'status.perEnv', kind: 'status', selector: 'data/status.ts#resolvedStatus', read: 'deliveryService', surfaces: ['data-st-env', 'data-runs'] };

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

// R9 (builder, M-S1): a Stage's drawing state from its own facts, for the isometric scenes (iso/scenes.ts): a fact Pacto did
// not read is unknown, a change waiting there for a person is attention, else ok; the version that waits, when read; and a
// read object (a ladder) is ok once Pacto read it, unknown when it did not. One rule, never re-derived in a drawing.
export type StageFacts = { held?: boolean; unknown?: boolean; wait?: string };
export const stageState = (rs: readonly StageFacts[]): 'unknown' | 'attention' | 'ok' => (rs.some((r) => r.unknown) ? 'unknown' : rs.some((r) => r.held) ? 'attention' : 'ok');
export const stageWaits = (rs: readonly StageFacts[]): string => rs.find((r) => r.held && r.wait)?.wait ?? '';
// stageWaitsOn: a change waits at this Stage for a person to decide
export const stageWaitsOn = (r: StageFacts): boolean => !!r.held;

// claimPhaseTone: a claim's provisioning phase (data/api/entity.ts claimsOf) as a tone and its word; a phase the provider
// did not report reads Can't tell.
const CLAIM_PHASE: Record<string, [string, string]> = { ready: ['ok', 'OK'], failed: ['err', 'Problem'], provisioning: ['warn', 'Creating'], requested: ['warn', 'Creating'], deleting: ['warn', 'Deleting'] };
export const claimPhaseTone = (phase: string): [string, string] => CLAIM_PHASE[phase] ?? ['unknown', "Can't tell"];

// R11-04 (RC06): what publishing leaves to delivery, from each environment's Stage policy as the status record reads it.
// own: the Stage there takes a change on its own (true), waits for a person (false) or Pacto did not read it (null). A
// version a Stage takes on its own is never said to wait for an approval (payments-worker 1.6.0 "waits for an approval
// into test and prod" ran in both seconds later), and an unread policy says either, never one of them.
import { andList } from '../kit/kit.ts';
export type EnvPolicy = { env: string; own: boolean | null };
export function deliverySaid(envs: readonly (string | EnvPolicy)[] | null): string {
  const lead = 'Publishing does not deliver it';
  if (envs && !envs.length) return `${lead}: it runs nowhere until you choose where, and then each place you choose waits for an approval.`;
  if (!envs) return `${lead}: each environment then takes it as its Stage's policy says, on its own or once a person approves.`;
  const ps = envs.map((e) => (typeof e === 'string' ? { env: e, own: null } : e));
  const own = ps.filter((p) => p.own === true).map((p) => p.env), asks = ps.filter((p) => p.own === false).map((p) => p.env), unread = ps.filter((p) => p.own == null).map((p) => p.env);
  const parts = [own.length ? `${andList(own)} ${own.length === 1 ? 'takes' : 'take'} it on ${own.length === 1 ? 'its' : 'their'} own` : '', asks.length ? `it waits for an approval into ${andList(asks)}` : '', unread.length ? `${andList(unread)} ${unread.length === 1 ? 'takes' : 'take'} it as ${unread.length === 1 ? 'its Stage\'s' : 'their Stages\''} policy says, on ${unread.length === 1 ? 'its' : 'their'} own or once a person approves` : ''].filter(Boolean);
  return `${lead}: ${parts.join('; ')}.`;
}
// the Stage policies the one environments read (data/api/fleet.ts readEnvironments) reported, by service and environment:
// autonomous and not held for a person takes a change on its own; observe, advise or held for a person waits for one; an
// auto-nonbreaking Stage (whether a change is breaking is the plan's) and a frozen one are not said either way
const policies = new Map<string, boolean | null>();
export type PolicyRow = { service?: string; environment?: string; level?: string; autoHold?: boolean; frozen?: boolean };
export const policyOfRow = (r: PolicyRow): boolean | null => (r.frozen ? null : r.autoHold || r.level === 'observe' || r.level === 'advise' ? false : r.level === 'autonomous' ? true : null);
export function knowPolicies(rows: readonly PolicyRow[] | null | undefined): void {
  for (const r of rows ?? []) if (r.service && r.environment) { const k = `${r.service}/${r.environment}`, p = policyOfRow(r); policies.set(k, policies.has(k) && policies.get(k) !== p ? null : p); }
}
export const policyOf = (svc: string, env: string): boolean | null => policies.get(`${svc}/${env}`) ?? null;
// deliveryOf: where a service runs with each environment's policy, for deliverySaid
export const deliveryOf = (svc: string, envs: readonly string[] | null): EnvPolicy[] | null => (envs ? envs.map((env) => ({ env, own: svc ? policyOf(svc, env) : null })) : null);
