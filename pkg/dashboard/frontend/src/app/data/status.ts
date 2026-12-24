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

// R9 (builder, M-S1): a Stage's drawing state from its own facts, for the isometric scenes (iso/scenes.ts): a fact Pacto did
// not read is unknown, a change waiting there for a person is attention, else ok; the version that waits, when read; and a
// read object (a ladder) is ok once Pacto read it, unknown when it did not. One rule, never re-derived in a drawing.
export type StageFacts = { held?: boolean; unknown?: boolean; wait?: string };
export const stageState = (rs: readonly StageFacts[]): 'unknown' | 'attention' | 'ok' => (rs.some((r) => r.unknown) ? 'unknown' : rs.some((r) => r.held) ? 'attention' : 'ok');
export const stageWaits = (rs: readonly StageFacts[]): string => rs.find((r) => r.held && r.wait)?.wait ?? '';
// stageWaitsOn: a change waits at this Stage for a person to decide
export const stageWaitsOn = (r: StageFacts): boolean => !!r.held;
export const readState = (x: unknown): 'ok' | 'unknown' => (x ? 'ok' : 'unknown');
