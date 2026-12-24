// The resolved status of a revision per environment (round 3 W06, RC06): published, approved, delivered, observed and
// conformant, each from its own fact. Nothing here infers one state from another: a Stage
// that applied a version says delivered, never running; a target that reports it says observed; an adapter's conformance
// test says conformant; a fact Pacto did not read is Can't tell, never "no". Every view, card, drawing and review preflight
// that states one of these facts reads it here (status.test.ts holds the view-models to it, and its ratchet fails a new
// raw read of a Stage's or a target's fields outside this module). Environment names come from the platform map
// (data/envName). Pure.
// The record itself is the server's (pkg/delivery RunStatus on every Stage row, StageRow.runStatus): delivered and observed,
// each ok, problem or unknown from its own fact, and the one sentence (said) the dashboard, the CLI and MCP say. No client
// function builds it from a row's fields.
export const STATUS_PARTS = ['published', 'approved', 'delivered', 'observed', 'conformant'] as const;

// the registered fact (factRegistry.ts): a revision's state per environment, one set of status words on every surface
import type { Fact } from './factRegistry.ts';
export const FACT: Fact = { id: 'status.perEnv', kind: 'status', selector: 'data/api/decision.ts#stageOf', read: 'delivery/environments (StageRow.runStatus)', surfaces: ['data-st-env', 'data-runs'] };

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
// that is held (paused, failed, frozen, on auto-hold or waiting for a person) is attention, else ok. One rule, never
// re-derived in a drawing.
export type StageFacts = { state?: string };
const HELD_STATES = new Set(['paused', 'failed', 'frozen', 'autohold', 'waiting']);
export const stageState = (rs: readonly StageFacts[]): 'unknown' | 'attention' | 'ok' => (rs.some((r) => r.state === 'unknown') ? 'unknown' : rs.some((r) => HELD_STATES.has(r.state ?? '')) ? 'attention' : 'ok');

// claimPhaseTone: a claim's provisioning phase (data/api/entity.ts claimsOf) as a tone and its word; a phase the provider
// did not report reads Can't tell.
const CLAIM_PHASE: Record<string, [string, string]> = { ready: ['ok', 'OK'], failed: ['err', 'Problem'], provisioning: ['warn', 'Creating'], requested: ['warn', 'Creating'], deleting: ['warn', 'Deleting'] };
export const claimPhaseTone = (phase: string): [string, string] => CLAIM_PHASE[phase] ?? ['unknown', "Can't tell"];
