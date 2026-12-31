// Delivery's data (#600, phase M8): orgLadder, dlvModel, lmModel, needsYou and dlvHistory, filled from the
// generated SDK instead of its seed. The environments read (P37d) gives the ladders, the gates on each step, the changes
// moving and the temporary environments; the inbox gives what waits for a person; history and published give the other
// tabs. Nothing is invented: a figure the host does not answer stays out, an unknown stays unknown.
import { drillKey } from './findings.ts';
import { humanText } from '../../kit/human.ts';
import { gateGroup } from '../../kit/vocab.ts';
import { teamKey, teamsSaid } from './identity.ts';
import { fails } from '../status.ts';
import { opConcluded, opHeld } from '../write.ts';
import { is, toneOf, wordOf } from '../states.ts';
import { actionNoun } from '../actions.ts';
import { operationName } from '../../kit/human.ts';
import { markActed, unmarkActed, markSending, unmarkSending, sendingSaid, canvasHref } from '../attention.svelte.ts';
export { sendingSaid };
import { gateDim, gateWords, questionWords, type Check } from '../verdict.ts';
import { checksOf, readStepOf, stepKey, stepOfStage, stepHoldSaid, blockedFail, blockedDim, type StepEvaluation } from './steps.ts';
import { readEnvironments, readClusters } from './fleet.ts';
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryHistory, type DeliveryPublished, type DeliveryOperation, type DeliveryInflight, type DeliveryAutonomy, type DeliveryCaller, type DeliveryProgress, type AuditPage, type ClusterJoinList, type UnknownCheck } from '../../../lib/api.ts';
import { W, signedSaid } from '../../kit/words.ts';
import { actions, windowed, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { toast, toastLive, ui, openDialog, type CodeSpec } from '../../ui.svelte.ts';
import { scopeQuery, homeScope } from './home.ts';
import { ask, cached, forget, settle } from '../core.ts';
import { send } from '../write.ts';
import { refreshFacts, fact } from '../fact.svelte.ts';
import { decisionKey, gateOfRow } from '../factRows.ts';
import type { components } from '../../../lib/generated/schema';
import { envOrder, envOrderOf } from './envOrder.ts';
import { live } from '../../../lib/live.svelte.ts';
import { session, actor } from '../../../lib/session.svelte.ts';
import { localStamp, localTime, plural, decisionHref, complianceWord } from '../../kit/kit.ts';
import { actorWord, sinceText } from '../../../lib/format.ts';
import { decisionRecord, kindPlan, whoDecides } from '../flows/decisionKind.ts';
import { promptOf, decSpec } from '../../kit/prompts.ts';
import { WHO_APPROVES, LEXICON } from '../../kit/vocab.ts';
import { readDrafts, draftNeeds, draftAsked } from './drafts.ts';
import { approvalLine } from '../approvalRule.ts';

type Env = DeliveryEnvironments;
type Row = NonNullable<Env['environments']>[number];
type Moving = NonNullable<Env['moving']>[number];
type Held = NonNullable<DeliveryInbox['held']>[number];

// One gate on a step, as the map draws it: its type (the icon), its short label, its state and its rule in words.
// block: the gate block the published platform map names for the gate on its step; unset for a gate only Stages set
// platform: the read counted it the platform's over the whole step (SegmentGate.platform); absent on a gate the read did not mark
// group: the list the step draws it in, as the server groups a step's gates (SegmentGate.group, pkg/facts GateGroups):
// platform, services, after, '' when another gate of the same name stands for it; proposed: a gate the reader's own draft
// of the platform map adds (edGraph), never live and never counted
// threshold: what the gate needs, as the server serves it (pkg/facts GateThreshold, RC10): a page reads a gate's readiness
// minimum, vulnerability severity and scan age, error budget, waves and soak window here, never out of the rule's words
export type Threshold = components['schemas']['Facts.GateThreshold'];
// RuleWords (RC10): a gate's rule as the server words it, for a reader to read and nothing else. It is no string to the
// compiler (no match, replace, split or number taken out of it, in a module or in a component's markup), so a figure a
// page needs comes from the gate's threshold or its block's values; the template renders it as the words it is
declare const RULE_WORDS: unique symbol;
export type RuleWords = { readonly [RULE_WORDS]: 'the rule in words' };
// ruleWords: the server's rule as RuleWords, where a gate is read off the wire (graphOf, gateOfRow) and where a draft
// words its own gate
export const ruleWords = (s: string): RuleWords => s as unknown as RuleWords;
// ruleSaid: the rule's words as text, for a sentence written out whole (an agent's evidence, a copied line); nothing reads
// a figure out of what it returns (rule.words.arch.test.ts)
export const ruleSaid = (r: RuleWords): string => r as unknown as string;
export type Gate = { type: string; label: string; state: string; rule: RuleWords; stages?: number; holds?: number; block?: string; platform?: boolean; group?: string; blockKind?: string; threshold?: Threshold };
// byGroup: a step's gates in the lists the server put them in (each gate's served group), read only: nothing here
// judges, dedupes or counts a gate
export const byGroup = <G extends { group?: string }>(gs: readonly G[]) => {
  const of = (k: string) => gs.filter((g) => g.group === k);
  return { platform: of('platform'), services: of('services'), after: of('after'), proposed: of('proposed') };
};
// One place an environment runs (a cluster, or a namespace on a host with none), worst state first.
// place: where the read says the service runs there and why (absent where the promoter publishes no installation ladder).
// labels: the cluster's labels as the hub's GitOps or cluster manager states them (inferred); absent when Pacto read none for it.
export type Target = { name: string; group: string; st: 'current' | 'rolling' | 'held' | 'unknown'; why: string; labels?: Record<string, string>; place?: { provenance: string; source: string; evidence: string; confirmedBy: string } };
// One environment of the graph: its upstreams over every ladder, its targets and where it was read from.
// places: where it runs, each <cluster>/<namespace> its Stages run in (the dashboard's own cluster when they name none)
// the services with a Stage in it are the served fact services.staged (pkg/facts), never a list kept here
// stages: the Stages delivering into the environment over every page, the server's count (counts.byEnvironment)
export type Rung = { id: string; name: string; source: string; prov: string; ups: string[]; envs: Target[]; ladders: string[]; places?: string[] };
// held: the changes waiting at each step's gates now, by <from>><to>; unset when none waits
// gatesRead: the platform map and its gate blocks were read, so each gate's block is known (a plan of the map keeps them)
// A served ladder carries no gates (RC60, RC10): a step's gates are read once, by stepGates (ladder.checks), on every page
// that draws the served map. MapLadder is a ladder of the platform map a person edits (data/api/arrives.ts mapOf, edGraph):
// its gates are that document's, the base a draft changes, and only the builder and an open draft read them.
export type Ladder = { id: string; name: string; path: string[]; services: number; provenance: string; source: string; held?: Record<string, number>; gatesRead?: boolean };
// One change on the map: where it is (k: its environment, at: n inside it, c at the gate into it).
export type Tok = {
  id: string; svc: string; ver: string; st: 'moving' | 'running' | 'waiting' | 'held'; why: string; k: number; at: 'n' | 'c';
  from: string | null; lad: string; pi: number; prog?: { done: number; total: number }; you: boolean; key: string; href: string;
  pv: [string, string][]; ns: string; name: string;
  // readiness (convergence round 3, item 10): a candidate a readiness gate refuses, with the score it declares and the one
  // the gate needs, as the step evaluation serves them (StepGateResult score, minScore); never read from the reason's words
  readiness?: { score: number; min: number };
  // the next step up to ask (the autonomy read's proposal for the next Stage); whether the change goes on its own past its
  // step is the served step evaluation's person gate (next: the environment that step goes into), never worked out here
  step: { id: string; label: string } | null; next?: string;
  // what keeps that next Stage from the next level, said before any step is offered (the autonomy read's blockers)
  stops?: string[];
  // the drill that explains a hold a finding causes (a gate that reads one), opened by Why?
  drill?: string;
  // a held change that failed (an errored operation) draws ✕; any other hold draws ▲
  g?: 'err';
};
// owner: who it is for (its declared owner team, else who signed it); team: the team that owns its service, the one whose
// members extend or discard it; canvas: a preview's way back to the canvas, '' for any other
export type Temp = { name: string; service: string; expires: string; expired: boolean; owner: string; team: string; canvas: string };
// stage: the Stage page of a decision's service in the environment it moves into, when the environments read places it
// href (R17-12, RC101): the decision page, the one home of Approve and Reject; every other place links there
export type NeedsYou = { key: string; acts: [string, string][]; held: boolean; owner?: string; href?: string };
const isPromote = (type?: string) => type === 'delivery.pacto.trianalab.io/promote';
export type DlvModel = {
  asOf: string; completeness: string; flat: boolean; rungs: Rung[]; ladders: Ladder[]; temp: Temp[]; toks: Tok[];
  // the environments the promoter proposes from what it found, not confirmed yet (none while its ladder records are unread)
  proposed: { name: string; source: string }[];
  // while no platform map is published: the platform map the installation settings' ladder seeds, the first one to publish
  seed: Record<string, unknown> | null;
  needs: NeedsYou[];
  // what the person asked for that somebody else decides (who asked never decides it): Waiting lists it
  asked: AskedRow[]; pacto: { namespace: string; hub: string; stages: { service: string; environment: string; version: string; verified: boolean }[] } | null;
  hidden: number; unreadable: string[];
  // the newest signed settings declaration (registry/pacto-settings:settings-N@sha256:...): the chart values a ladder read
  // from delivery.environments.ladder lives in; '' when none is published or it cannot be read
  decl: string;
};
// One line of History: what moved where, how it ended and who signed it.
// How a delivery change ended, in the words Delivery History and a Stage page share. '' while it has no outcome (Pending,
// Held, Running, Verifying); failed when it ran and its checks or its apply failed (Failed, Errored); refused when a person
// or a gate turned it down (Rejected); verified or unverified when it succeeded; any other outcome (cancelled, expired,
// superseded, witnessed) in its own word, never as shipped and verified.
export type Outcome = 'verified' | 'unverified' | 'failed' | 'refused' | 'cancelled' | 'expired' | 'superseded' | 'witnessed' | '';
export function outcomeOf(e: { outcome?: string; verification?: string }): Outcome {
  const o = e.outcome || '';
  return o === 'Succeeded' ? (e.verification === 'Verified' ? 'verified' : 'unverified') : o === 'Failed' || o === 'Errored' ? 'failed' : o === 'Rejected' ? 'refused' : (o.toLowerCase() as Outcome);
}
// the status tone of an outcome, the server's (pkg/facts States promotion.outcome, RC06): ok verified, warn not verified,
// err failed or refused, unknown otherwise
export const outcomeTone = (o: Outcome): string => toneOf('promotion.outcome', o);

// stepGates (convergence round 3, item 9, RC10): the gates on one ladder step, as the server serves them (pkg/facts
// ladder.checks over <ladder>/<from>><to>, the one ladder-step key: the step's gates once per gate a change reads, the
// platform map's first, those judged after release apart), the one list the map's markers, a node's ports, the ladder and environment panels and a
// gate's dialog draw. RC60 (lane factunion): the answer is the fact's state, so a step still read or one Pacto cannot tell
// is never drawn as a step with no gate (a caller that wrote `stepGates(..) ?? []` does not compile, fact.typetest.ts).
// Nothing here picks a step's gates from another ladder.
export type StepGatesRead = { state: 'loading' } | { state: 'unknown' } | { state: 'known'; gates: Gate[] };
// knownGates: the gates a draft of the platform map holds locally, known by construction
export const knownGates = (gates: Gate[]): StepGatesRead => ({ state: 'known', gates });
// gatesOfStep: the gates on one step of a ladder, the one reader every page draws them with: a ladder of the platform map a
// person edits (MapLadder: the builder's document, an open draft) holds its own; a served ladder holds none, so its step's
// gates are the served ones (stepGates)
export const gatesOfStep = (l: Ladder | MapLadder, from: string, to: string): StepGatesRead => ('gates' in l ? knownGates(l.gates[`${from}>${to}`] ?? []) : stepGates(l.name, from, to));
export function stepGates(ladder: string, from: string, to: string): StepGatesRead {
  const f = fact('ladder.checks', { object: `${ladder}/${from}>${to}` });
  return f.state === 'known' ? { state: 'known', gates: f.rows.map((r) => { const g = gateOfRow(r); return { ...g, label: gateLabel(g.type, g.threshold) }; }) } : { state: f.state };
}
// gatesSaid: a step's gates in words, their labels; loading and unknown said as such, never as no gate
export const gatesSaid = (g: StepGatesRead) => (g.state === 'loading' ? '…' : g.state !== 'known' ? 'gates unknown' : g.gates.map((x) => x.label).join(', ') || 'no gate');

// SHORT: each gate's short label by its group (the server's gateGroup: waves and an error budget are one rollout), read by
// gateLabel alone (a gate carries its label: no page words it from its type)
const SHORT: Record<string, string> = { check: 'check', impact: 'impact', readiness: 'readiness', person: 'approval', vuln: 'vulnerabilities', rollout: 'rollout', verify: 'verify', soak: 'soak', policy: 'policy', window: 'window', external: 'external', runtime: 'runtime' };
// The gate's short label: the words (check, impact, readiness 70, soak 2h, person, budget, waves), from the threshold the
// server serves (RC10, never its rule's words); the budget's minimum and the number of waves stay in the gate's dialog.
export function gateLabel(type: string, th?: Threshold): string {
  // the minimum the Stages' contracts declare, or the range they span
  if (type === 'readiness' && th?.minScore != null) return `readiness ${th.minScore}${th.maxScore != null ? '–' + th.maxScore : ''}`;
  if (type === 'soak' && th?.window) return `soak ${th.window}`;
  return SHORT[gateGroup(type)] ?? type;
}

const ORDER = ['unknown', 'held', 'rolling', 'current'] as const;
// The labels of each member cluster, by UID and by name, from the candidates the hub matched to it: inferred from its GitOps
// and cluster managers, never signed by the member. null when the clusters read failed; a member with no matched candidate
// has no entry, so its labels stay unknown.
export type ClusterLabels = Map<string, Record<string, string>> | null;
export function clusterLabels(j: ClusterJoinList | null): ClusterLabels {
  if (!j) return null;
  const m = new Map<string, Record<string, string>>();
  for (const c of j.candidates ?? []) if (c.member) { m.set(c.member.uid, c.labels ?? {}); if (c.member.name) m.set(c.member.name, c.labels ?? {}); }
  return m;
}
// targetOf is one Stage row as the place it runs: held when frozen or failed, unknown when its hold is unknown. A row of the
// dashboard's own cluster (no cluster named) runs on the hub when the clusters read names it, else in its namespace.
// a place's mark and its hold in words, by the Stage's one state (delivery.StageState, the row's state), as the server words
// it (pkg/facts States target.state, RC06): paused, failed and frozen hold it, unknown is never counted as current, every
// other state runs (one colon at most, R9-39)
export function targetOf(r: Row, L: ClusterLabels = null, hub = '', held: readonly StepEvaluation[] = []): Target {
  // a paused or frozen hold says itself in the server's words (its step's next sentence, the held read) when one is read
  const said = is('stage.state', r.state, 'holds') ? stepHoldSaid(stepOfStage(held, stepKey(r))) : '';
  const st: Target['st'] = is('target.state', r.state, 'held') ? 'held' : is('target.state', r.state, 'unknown') ? 'unknown' : 'current';
  const why = said || wordOf('target.state', r.state);
  const pl = r.placement; const cl = r.cluster || hub; const labels = cl ? L?.get(cl) : undefined;
  return { name: cl || r.namespace, group: cl ? `cluster ${cl}` : `namespace ${r.namespace}`, st, why, ...(labels ? { labels } : {}), ...(pl ? { place: { provenance: pl.provenance, source: pl.source ?? '', evidence: pl.evidence ?? '', confirmedBy: pl.confirmedBy ?? '' } } : {}) };
}

export { envOrder, envOrderOf, byEnvOrder } from './envOrder.ts';

// The environment graph: every ladder's stations in order, then any environment no ladder passes through.
// gateHolds: what each gate type holds now over every step, the server's figure (never summed here)
export const gateHoldsOf = (env: Pick<Env, 'gateHolds'>): Record<string, number | 'unknown'> => Object.fromEntries((env.gateHolds ?? []).map((h) => [h.type, h.unknown ? 'unknown' as const : h.holds]));
export type MapLadder = Ladder & { gates: Record<string, Gate[]> };
// mapGatesOf: the gates each step of the platform map declares, by ladder id: the document a person edits (mapOf), never a
// page's reading of a served step (stepGates)
export const mapGatesOf = (env: Env): Record<string, Record<string, Gate[]>> => Object.fromEntries((env.ladders ?? []).map((l) => [l.id,
    Object.fromEntries((l.segments ?? []).map((s) => [`${s.from}>${s.to}`, (s.gates ?? []).map((g) => ({ type: g.type, label: gateLabel(g.type, g.threshold), threshold: g.threshold, state: g.state, rule: ruleWords(g.rule), stages: g.stages, holds: g.holds, ...(g.block ? { block: g.block } : {}), ...(typeof g.platform === 'boolean' ? { platform: g.platform } : {}), group: g.group, ...(g.blockKind ? { blockKind: g.blockKind } : {}) }))]))]));
export function graphOf(env: Env, L: ClusterLabels = null, hub = '', held: readonly StepEvaluation[] = []): { rungs: Rung[]; ladders: Ladder[] } {
  const ladders: Ladder[] = (env.ladders ?? []).map((l) => ({
    id: l.id, name: l.name, path: l.stations ?? [], services: l.services, provenance: l.provenance, source: l.source, gatesRead: !!env.gateBlocksRead,
    // the changes held at each step's gate now, as the server counts them over every Stage (never the moving list's page)
    held: Object.fromEntries((l.segments ?? []).filter((s) => s.held > 0).map((s) => [`${s.from}>${s.to}`, s.held])),
  }));
  const order = envOrder(ladders, (env.environments ?? []).map((r) => r.environment));
  const rows = env.environments ?? [];
  const rungs = order.map((id): Rung => {
    const on = ladders.filter((l) => l.path.includes(id));
    const first = on[0];
    // one target per place, its worst state
    const byName = new Map<string, Target>();
    for (const r of rows.filter((x) => x.environment === id)) {
      const t = targetOf(r, L, hub, held); const o = byName.get(t.name);
      if (!o || ORDER.indexOf(t.st) < ORDER.indexOf(o.st)) byName.set(t.name, t);
    }
    return {
      id, name: id, source: first?.provenance ?? 'declared', prov: first?.source ?? 'declared by the Stages that run in it',
      ups: [...new Set(on.flatMap((l) => { const i = l.path.indexOf(id); return i > 0 ? [l.path[i - 1]] : []; }))],
      envs: [...byName.values()], ladders: on.map((l) => l.id),
      places: [...new Set(rows.filter((x) => x.environment === id).map((x) => `${x.cluster || hub || 'the cluster Pacto runs in'}/${x.namespace}`))].sort(),
    };
  });
  return { rungs, ladders };
}

// The delivery read a service's ladder draws (#600 M15e, M15h): one service's Stages (the environment each delivers to, the
// cluster it runs on, the version it runs, whether it holds or Pacto cannot tell) and the ladder they follow with its gates
// per step. A Stage that names no cluster runs where Pacto runs, as graphOf says. When Pacto reads no Stage of the service
// (no promoter answers, or none delivers it), the rungs come from where it runs: the environment each target reports, with
// no gate (no Stage applies one) and why, so the page says so. rolling: the environments a change of it moves into now
// (planned, applying or verifying; a change waiting for a person is not rolling out).
// wait: the version a change waiting there would bring, when the Stage names it (cold test 14 C9: a waiting line names it)
export type IsoDlv = { ladder: Pick<Ladder, 'id' | 'name' | 'path'> | null; order?: string[]; steps?: StepEvaluation[] | null; rows: { env: string; cluster: string; key?: string; state?: Row['state']; tone?: string; ver: string; takes?: string }[]; from: 'stages' | 'targets'; why: string; rolling?: string[]; tones?: Record<string, string> };
export type Placed = { env: string; cluster: string; version: string };
// platform: the platform's one environment order (envOrderOf on the unscoped read); a read scoped to one service names
// only the ladders it follows, so its own order would put the rest last
// runWord: what runs in one environment, in one word set every view reads (unified audit round 1, U06, RC06): its
// compliance as a target reports it, else whether its Stage verified it, never "unknown" beside a header that says the
// Stage verified it, and never "verified" for a version no target reports
// stageTone: the served step.evaluation's tone of the Stages into that environment (pkg/facts), 'ok' once they verified it
export function runWord(o: { comp: string; stageTone: string }): string {
  if (o.comp && o.comp !== 'Unknown') return complianceWord(o.comp);
  return o.stageTone === 'ok' ? 'verified by its Stage' : 'unknown';
}
// a Stage's hold on the drawing, by its one state (a decision waits only on a Stage no freeze or failure holds)
const ROW_HOLD: Record<string, 'frozen' | 'failed'> = { frozen: 'frozen', failed: 'failed' };
// hub: the name of the cluster Pacto runs on, when read, which a Stage that names no cluster runs on
export function isoDlv(env: Env | null, service: string, targets: Placed[] = [], platform?: string[], hub = ''): IsoDlv {
  const ladders = env ? graphOf(env).ladders : [];
  const order = platform ?? envOrderOf(env);
  const ladderOf = (rows: IsoDlv['rows']) => ladders.find((l) => rows.some((r) => l.path.includes(r.env))) ?? null;
  const rolling = [...new Set((env?.moving ?? []).filter((m) => m.service === service && !is('moving.state', m.state, 'waiting')).map((m) => m.environment))];
  // cold test 17 C9: a data operation that waits (a restore) has its own slot (the ladder's waits), never the release gate's
  // each row is one Stage: its key (the step evaluation's) and the state the board counts it in, both the server's; what holds
  // it is said from its step (data/api/steps.ts stepHoldSaid), never worked out here (R10-03: a paused Stage read "waits for
  // a person to decide" while the server said no person decides it)
  const rows = (env?.environments ?? []).filter((r) => r.service === service).map((r) => ({ env: r.environment, cluster: r.cluster || hub || 'the cluster Pacto runs in', key: stepKey(r), state: r.state, tone: r.tone, ver: r.version ?? '', takes: r.takes ?? '' }));
  // each environment's tone as the server draws it (counts.byEnvironment tone, over this service's Stages)
  const tones = Object.fromEntries((env?.counts?.byEnvironment ?? []).map((c) => [c.environment, c.tone]));
  if (rows.length) { const lad = ladderOf(rows); return { ladder: lad && { id: lad.id, name: lad.name, path: lad.path }, rows, order, from: 'stages', why: '', rolling, tones }; }
  const seen = new Set<string>();
  const placed = targets.filter((t) => t.env && !seen.has(t.env + '|' + t.cluster) && !!seen.add(t.env + '|' + t.cluster)).map((t) => ({ env: t.env, cluster: t.cluster, ver: t.version }));
  const lad = ladderOf(placed);
  return { ladder: lad && { id: lad.id, name: lad.name, path: lad.path }, rows: placed, order, from: 'targets', rolling,
    why: env ? `No Stage delivers ${service}, so these are the environments its targets report.` : `Pacto reads no Stage of ${service} here, so these are the environments its targets report.` };
}


// The changes on the map: one token per moving change, at the gate into its environment while it waits or moves along
// the step, inside it while it verifies. A change waiting for this person carries "needs you".
export const LEVELS = ['observe', 'advise', 'auto-nonbreaking', 'autonomous'];
// an autonomy level in words, never the enum
// R14-21 (RC42): read from the one record of the levels (kit/vocab.ts WHO_APPROVES)
export const levelWords = (l: string) => WHO_APPROVES[l]?.name ?? l;
// what a Stage does at a level, as a sentence's verb (unified audit round 1, U47): "payments in prod promotes on its own",
// never "goes to on its own"
const doesWords = (l: string) => WHO_APPROVES[l]?.does ?? `moves to ${levelWords(l)}`;
const onItsOwn = (r: Row) => LEVELS.indexOf(r.level ?? '') >= 2;
// autoReach on the real read: the last environment of the ladder that every Stage of the service there reaches with no
// person, counted from the start; an environment with no Stage Pacto can read stops it (unknown is never "on its own").
// The next step up is the level the autonomy read proposes for that Stage; with the autonomy read given and no proposal there is
// no step to ask for (never a guessed level). Without it, the next level up is offered. A proposal's blockers come first:
// while one stands there is no step to ask for, and stops says each.
export type Proposal = { level: string; stops: string[] };
export function reachOf(svc: string, path: string[], rows: Row[], proposals?: Map<string, Proposal>): { reach: number; step: Tok['step']; stops?: string[] } {
  const at = (e: string) => rows.filter((r) => r.service === svc && r.environment === e);
  let reach = -1;
  while (reach + 1 < path.length) { const rs = at(path[reach + 1]); if (!rs.length || !rs.every(onItsOwn)) break; reach++; }
  const next = path[reach + 1]; const r = next ? at(next)[0] : undefined;
  if (!r) return { reach, step: null };
  const p = proposals?.get(`${r.namespace}/${r.stage}`);
  if (p?.stops.length) return { reach, step: null, stops: p.stops };
  const to = proposals ? p?.level : LEVELS[Math.max(1, LEVELS.indexOf(r.level ?? '') + 1)];
  if (!to) return { reach, step: null };
  return { reach, step: { id: `raise:${r.namespace}/${r.stage}:${to}`, label: LEVELS.indexOf(to) >= 2 ? `Ask to promote into ${next} automatically` : `Ask for “${levelWords(to)}” in ${next}` } };
}

// raiseOf: reachOf's next step up to ask and what stops it, for a token (how far it goes on its own is the served step
// evaluation's, R17-03)
const raiseOf = (svc: string, path: string[], rows: Row[], proposals?: Map<string, Proposal>) => { const { step, stops } = reachOf(svc, path, rows, proposals); return { step, ...(stops ? { stops } : {}) }; };
export function toksOf(moving: Moving[], rungs: Rung[], ladders: Ladder[], mine: Set<string>, rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return moving.filter((m) => idx.has(m.environment)).map((m) => {
    const lad = ladders.find((l) => l.id === m.ladder) ?? ladders.find((l) => l.path.includes(m.environment));
    const pi = lad ? lad.path.indexOf(m.environment) : -1;
    const from = m.from || (lad && pi > 0 ? lad.path[pi - 1] : null);
    const st = wordOf('movingToken.state', m.state, 'moving') as Tok['st'];
    const key = decisionKey(m.namespace, m.name);
    const pv: [string, string][] = [['Stage', m.stage], ['Environment', m.environment]];
    if (from) pv.push(['From', from]);
    if (m.progress) pv.push(['Verify gates', `${m.progress.done} of ${m.progress.total} passed`]);
    // a waiting change names its state on the chip; the server's question is a fact
    if (st === 'waiting' && m.reason) pv.push(['Asks', m.reason]);
    return {
      id: `${m.service}@${m.version || m.name}`, svc: m.service, ver: m.version ?? '', st, why: st === 'waiting' ? `waits for ${mine.has(key) ? 'you' : 'a person'} at the gate` : m.reason || (st === 'running' ? 'verifying' : `promoting to ${m.environment}`),
      k: idx.get(m.environment)!, at: st === 'running' || !from ? 'n' : 'c', from, lad: lad?.id ?? '', pi, prog: m.progress ? { done: m.progress.done, total: m.progress.total } : undefined,
      you: mine.has(key), key, href: decisionHref(m.namespace, m.name), pv, ns: m.namespace, name: m.name,
      next: st === 'running' || !from ? lad?.path[pi + 1] ?? '' : m.environment,
      ...(lad ? raiseOf(m.service, lad.path, rows, proposals) : { step: null }),
    };
  });
}

// The environment a held change moves into: where the environments read places it (an inbox item's to is the artifact
// digest, never a place), else its namespace.
const envAt = new Map<string, string>();
// the namespace of every change the map read, by operation name: a decision page still finds it once it concluded
export const nsOf = new Map<string, string>();
export const envOfHeld = (h: Pick<Held, 'namespace' | 'name'>) => envAt.get(decisionKey(h.namespace, h.name)) || h.namespace;
// What waits for this person: the inbox's held decisions they may answer, each with Approve and Hold.
// The Needs-you line names the change and the decision in a few words (the "billing 1.5.0 → production: confirm
// placement"); the full question is the line's tooltip and the decision page's.
export const T = 'delivery.pacto.trianalab.io/';
export const isRaise = (type?: string) => type === `${T}autonomy` || type === `${T}autonomy-ramp`;
export function needTitle(h: Pick<Held, 'type' | 'service' | 'toVersion' | 'decision' | 'stage'>, env: string): string {
  const svc = h.service || h.stage, what = `${svc}${h.toVersion ? ' ' + h.toVersion : ''}`;
  if (isRaise(h.type)) return `${svc}: promotes automatically into ${env}`;
  if (h.type === `${T}rollback`) return `${svc} → ${env}: roll back${h.toVersion ? ' to ' + h.toVersion : ''}`;
  if (h.type === `${T}trust`) return `${svc}: confirm a new signer`;
  if (h.decision === 'accept-unknown') return `${what} → ${env}: accept the unknown`;
  return `${what} → ${env}`;
}
// In this order: a placement to confirm, then an autonomy raise, then every other decision. A raise only asks
// Approve: leaving it unanswered keeps the Stage as it is.
const needRank = (h: Held) => (isPromote(h.type) ? 0 : isRaise(h.type) ? 1 : 2);
// A change the person asked for that waits for somebody else, as Waiting reads it: "Restore of subscriptions in
// production", waiting for someone else in team billing to approve it.
export type AskedRow = { key: string; title: string; why: string; href: string };
export function askedOf(asked: Held[]): AskedRow[] {
  return asked.map((h) => {
    const env = envOfHeld(h), op = h.type.split('/').pop() ?? '', teams = (h.owners ?? []).map(teamKey);
    return { key: decisionKey(h.namespace, h.name), href: decisionHref(h.namespace, h.name),
      title: isPromote(h.type) ? needTitle(h, env) : `${op.charAt(0).toUpperCase()}${op.slice(1)} of ${h.service || h.stage} in ${env}`,
      why: `Waits for someone else${teams.length ? ` in ${teamsSaid(teams, ' or ')}` : ''} to approve it` };
  });
}
export function needsOf(held: Held[]): NeedsYou[] {
  return held.filter((h) => !h.readOnly).map((h, i) => [h, i] as const).sort(([a, i], [b, j]) => needRank(a) - needRank(b) || i - j).map(([h]) => ({
    key: decisionKey(h.namespace, h.name), held: false, href: decisionHref(h.namespace, h.name),
    // R17-12 (RC101): a decision is approved or rejected on its own page only, so the Delivery chip links there
    acts: [],
    owner: teamKey(h.owners?.[0] ?? ''),
  }));
}

// A change the promoter holds (an errored operation whose Stage stays frozen): nobody approves past it, so its Needs-you line
// offers who breaks and the cause, never Approve, and the map draws it as a held chip.
export function heldOf(errored: Held[]): NeedsYou[] {
  return errored.filter((h) => !h.readOnly).map((h) => ({
    key: decisionKey(h.namespace, h.name), held: true, acts: [],
  }));
}
// A held chip says why first and keeps its autonomy track and next step up, as a moving one does.
export function heldToks(errored: Held[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return errored.flatMap((h): Tok[] => {
    const env = envOfHeld(h); const k = idx.get(env); if (k == null) return [];
    const lad = ladders.find((l) => l.path.includes(env)); const pi = lad ? lad.path.indexOf(env) : -1;
    return [{ id: `${h.service || h.stage}@${h.toVersion || h.name}`, svc: h.service || h.stage, ver: h.toVersion ?? '', st: 'held', g: 'err', why: `failed: ${h.reason || 'its operation errored'}`, k, at: 'n', from: null, lad: lad?.id ?? '', pi,
      you: false, key: decisionKey(h.namespace, h.name), href: decisionHref(h.namespace, h.name), pv: [['Why', h.reason || 'its operation errored, so the Stage stays frozen'], ['Stage', h.stage], ['Environment', env]], ns: h.namespace, name: h.name,
      ...(lad && h.service ? raiseOf(h.service, lad.path, rows, proposals) : { step: null }) }];
  });
}

// A frozen Stage of the caller's services holds whatever comes next (the inbox's frozen list): a held line in Needs you
// that opens the Stage, saying the hold in the server's words (its step's next sentence, GET /api/delivery/steps?held=true)
export function frozenOf(frozen: Row[], held: readonly StepEvaluation[] = []): NeedsYou[] {
  return frozen.map((r) => ({
    key: `frozen:${r.namespace}/${r.stage}`, held: true, acts: [],
  }));
}
// A Stage whose condition holds its step (paused, failed, frozen or on auto-hold: GET /api/delivery/steps?held=true): one held
// chip per Stage that says the hold first, in the server's words (StepEvaluation.next), never a sentence written here. Which
// chips the board draws is the server's (convergence round 4, item 12): Delivery draws the rows of delivery.waiting,
// delivery.moving and todo.decide, which leave out a Stage a failed change already stands for; nothing here dedupes them.
export function holdToks(steps: readonly StepEvaluation[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return steps.flatMap((s): Tok[] => {
    const k = idx.get(s.environment); if (k == null || !s.held) return [];
    const lad = ladders.find((l) => l.path.includes(s.environment));
    return [{ id: `${s.service}@${s.running || s.stage}`, svc: s.service, ver: s.running ?? '', st: 'held', why: s.next, k, at: 'n', from: null, lad: lad?.id ?? '', pi: lad ? lad.path.indexOf(s.environment) : -1,
      you: false, key: `${s.condition}:${s.namespace}/${s.stage}`, href: `#/stages/${encodeURIComponent(s.service)}/${encodeURIComponent(s.environment)}`, pv: [['Why', s.next], ['Stage', s.stage], ['Environment', s.environment]], ns: s.namespace, name: s.stage,
      ...(lad ? raiseOf(s.service, lad.path, rows, proposals) : { step: null }) }];
  });
}

// A Stage whose newest candidate the promoter's plan refuses now (a readiness below the minimum, a version rule): the server's
// step evaluation over every service (GET /api/delivery/steps?blocked=true: State failing, judged on the plan), so the map
// draws it held with the failing gate's reason, the impact gate's result and its remedy, all in the server's words.
export type Blocked = StepEvaluation;
const IMPACT = new Set(['impact']);
export function blockedToks(blocked: Blocked[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return blocked.flatMap((b): Tok[] => {
    const v = blockedFail(b), k = idx.get(b.environment); if (!v || k == null) return [];
    const lad = ladders.find((l) => l.path.includes(b.environment)); const pi = lad ? lad.path.indexOf(b.environment) : -1;
    const imp = (b.gates ?? []).find((g) => IMPACT.has(g.type));
    const ver = b.candidate ?? '', dim = blockedDim(b), why = v.reason || v.rule;
    const rd = v.score != null && v.minScore != null ? { score: v.score, min: v.minScore } : undefined;
    return [{ id: `${b.service}@${ver || b.stage}:blocked`, svc: b.service, ver, st: 'held', why: `waits: ${why}`, k, at: 'n', from: null, lad: lad?.id ?? '', pi,
      you: false, key: `blocked:${b.namespace}/${b.stage}`, href: `#/stages/${encodeURIComponent(b.service)}/${encodeURIComponent(b.environment)}`, ...(dim ? { drill: drillKey(b.service, dim) } : {}), ...(rd ? { readiness: rd } : {}),
      pv: [['Why', why], ['Impact', imp ? `${is('gate.result', imp.result, 'pass') ? '✓' : '?'} ${imp.reason || imp.rule}` : 'not read: the plan judged no impact'], ['Fix', v.remedy || 'fix the cause, then it promotes']], ns: b.namespace, name: b.stage,
      ...(lad ? raiseOf(b.service, lad.path, rows, proposals) : { step: null }) }];
  });
}

// One per temporary environment: several services can run in the same one (a shared preview), so a name is listed once,
// with its earliest declared end.
export function tempOf(env: Env): Temp[] {
  const all = (env.temporary ?? []).map((t) => ({ name: t.name, service: t.service, expires: t.expires ?? '', expired: !!t.expired,
    owner: t.owner ?? '', team: t.team ?? '', canvas: t.name.startsWith('preview-') ? canvasHref(t.name, t.service, t.from) : '' })).sort((a, b) => a.expires.localeCompare(b.expires));
  return all.filter((t, i) => all.findIndex((x) => x.name === t.name) === i);
}

// The installation ladder's proposal: one signed confirmation adds the inferred environments.
// Offered only to a person the apiserver allows to confirm it; the confirmation is signed by whoever runs its command.
export function ladderNeed(l: DeliveryInbox['ladder'] | undefined): NeedsYou | null {
  if (!l?.canConfirm || !l.proposal?.length || l.unread) return null;
  return { key: `ladder:${l.proposalDigest}`, acts: [[`ladder:${l.proposalDigest}`, 'Approve']], held: false, owner: 'platform' };
}
let ladderProposal: DeliveryInbox['ladder'] | undefined;

// A change waiting for a person previews what the decision rests on first: who it touches
// (Impact), the readiness gate on its step and who it waits for; the Stage and environment follow. The readiness gate is
// the one step evaluation's for that change (GET /api/delivery/steps, RC10; convergence round 4, item 11): its result and
// reason as the server judged them for this candidate, never the ladder's gate list.
export function withAsk(toks: Tok[], held: Held[], steps: readonly StepEvaluation[]): Tok[] {
  return toks.map((t) => {
    if (t.st !== 'waiting') return t;
    const h = held.find((x) => decisionKey(x.namespace, x.name) === t.key);
    const ev = steps.find((s) => !!s.operation && decisionKey(s.namespace, s.operation) === t.key);
    const rd = ev?.gates?.find((g) => g.type === 'readiness');
    const ask: [string, string][] = [
      ['Consumers', consumerWords(isRaise(h?.type), h?.consumers).fact],
      ['Readiness', !ev ? 'Pacto has not evaluated this step yet' : rd ? `${wordOf('gate.result', rd.result, rd.result)}: ${rd.reason || rd.rule}` : 'no readiness gate on this step'],
      ['Waiting for', h ? (h.owners?.length ? `a person in ${h.owners.join(', ')}` : 'a person') : 'a person'],
    ];
    return { ...t, pv: [...ask, ...t.pv] };
  });
}
export function modelOf(env: Env, inbox: DeliveryInbox | null, more: { inflight?: DeliveryInflight | null; autonomy?: DeliveryAutonomy | null; clusters?: ClusterJoinList | null; decl?: string; blocked?: Blocked[]; held?: StepEvaluation[]; all?: Row[] } = {}): DlvModel {
  const proposals = more.autonomy ? new Map((more.autonomy.stages ?? []).filter((s) => s.proposal?.level || s.proposal?.blockers?.length).map((s) => [`${s.namespace}/${s.stage}`, { level: s.proposal!.level ?? '', stops: (s.proposal!.blockers ?? []).map((b) => b.message || `${b.subject}: ${b.kind.replaceAll('-', ' ')}`) }])) : undefined;
  const { rungs, ladders } = graphOf(env, clusterLabels(more.clusters ?? null), more.clusters?.hub?.name ?? '', more.held ?? []);
  for (const m of env.moving ?? []) { envAt.set(decisionKey(m.namespace, m.name), m.environment); nsOf.set(m.name, m.namespace); }
  const mine = new Set(needsOf(inbox?.held ?? []).map((n) => n.key));
  ladderProposal = inbox?.ladder ?? undefined;
  const lad = ladderNeed(inbox?.ladder);
  const needs = [...needsOf(inbox?.held ?? []), ...(lad ? [lad] : []), ...heldOf(inbox?.errored ?? []), ...frozenOf(inbox?.frozen ?? [], more.held ?? [])];
  return {
    asOf: env.asOf, completeness: env.completeness, flat: !ladders.length, rungs, ladders, temp: tempOf(env),
    proposed: inbox?.ladder && !inbox.ladder.unread ? (inbox.ladder.proposal ?? []).map((r) => ({ name: r.name, source: r.source })) : [],
    seed: env.ladderSeed ?? null,
    toks: [...withAsk(toksOf(env.moving ?? [], rungs, ladders, mine, env.environments ?? [], proposals), inbox?.held ?? [], more.held ?? []), ...heldToks(inbox?.errored ?? [], rungs, ladders, env.environments ?? [], proposals), ...holdToks(more.held ?? [], rungs, ladders, env.environments ?? [], proposals), ...blockedToks(more.blocked ?? [], rungs, ladders, env.environments ?? [], proposals)], needs,
    pacto: env.pacto?.stages?.length ? { namespace: env.pacto.namespace, hub: env.pacto.hub ?? '', stages: env.pacto.stages.map((r) => ({ service: r.service, environment: r.environment, version: r.version ?? '', verified: r.verified })) } : null,
    hidden: env.hiddenClusters, unreadable: env.unreadable ?? [], asked: askedOf(inbox?.asked ?? []),
    decl: more.decl ?? '',
  };
}

// The Pacto itself fold's line: the hub when
// a member cluster joined this one, the services and the one version they all run, applied once
// every Stage verified it.
export function pactoLine(p: NonNullable<DlvModel['pacto']>): string {
  // one figure, one place (2026-12-29): the fold lists its services; the line names the version they run, never counts them
  const vers = [...new Set(p.stages.map((s) => s.version || '?'))];
  const ver = vers.length > 1 ? `versions ${vers.join(', ')}` : vers[0] === '?' ? 'version unknown' : `${vers[0]} ${p.stages.every((s) => s.verified) ? 'applied' : 'not verified yet'}`;
  return `Pacto itself${p.hub ? `, on hub ${p.hub}` : ''} · ${ver}`;
}

// The artifact's pull reference, as Copy copies it: '' unless the repository and digest are known, the tag only
// when the version is.
export const pullRef = (repo: string, ver: string, digest: string): string => (repo && digest ? `oci://${repo}${ver ? `:${ver}` : ''}@${digest}` : '');

// Every Stage's autonomy, paged within the read's cap (200 per page): each page's Stages joined onto the first answer, so a
// fleet past one page still gets each Stage's proposal and blockers.
export async function readAutonomy(sq: ReturnType<typeof scopeQuery>): Promise<DeliveryAutonomy> {
  const first = await api.deliveryAutonomy({ ...sq, limit: AUTONOMY_PAGE });
  const stages = [...(first.stages ?? [])];
  for (let at = first.page?.nextOffset; at != null;) { const p = await api.deliveryAutonomy({ ...sq, limit: AUTONOMY_PAGE, offset: at }); stages.push(...(p.stages ?? [])); at = p.page?.nextOffset; }
  return { ...first, stages };
}
const AUTONOMY_PAGE = 200;

// The reads, cached per fleet snapshot (the poll empties the cache when the snapshot changes, so live updates re-read).
// Scoped, they follow the address's Showing as Home and Metrics do (Delivery's Now page, the one that draws the chip);
// every other page reads every Stage.
// readRaw takes the scope query itself, so the attention model can read any team's (the team page) the way Delivery does
export const readRaw = (sq: ReturnType<typeof scopeQuery>) => { return cached(`dlv:model:${sq.scope ?? ''}:${sq.teams ?? ''}`, async () => {
  // Needs you is what waits for this person, whichever teams the map shows: the inbox is never scoped, so the page's count is
  // the sidebar's
  // R4-09 (RC60): each part that fails is named in missing, so every count built from it reads unknown, never 0
  const missing: string[] = [];
  const [read, inbox, inflight, autonomy, , clusters, decl, drafts] = await Promise.all([readEnvironments(sq), settle(DLV_PART.inbox, api.deliveryInbox({}), missing), settle(DLV_PART.inflight, api.deliveryInflight(sq), missing), settle(DLV_PART.autonomy, readAutonomy(sq), missing), readCaller(), settle(DLV_PART.clusters, readClusters(), missing), cached('dlv:settings', () => api.blockList({ kind: 'settings', pageSize: 1 })).then((l) => l.blocks?.[0]?.ref ?? '', () => ''), readDrafts()]);
  // a preview this browser just started is listed at once, before the fleet snapshot lists it (startedHere)
  // (read on demand: the preview flow stays out of the first load, firstLoadBudget)
  const here = await (await import('../previews.ts')).startedHere((read.temporary ?? []).map((t) => t.name));
  const env = here.length ? { ...read, temporary: [...(read.temporary ?? []), ...here] } : read;
  // the board pages its services, so the paused Stages and the production Stages are read over every service: a paused
  // Stage is drawn wherever it is. The production Stages whose candidate the plan refuses now are the server's one step
  // evaluation over every service (blocked), kept to the services this scope shows
  const [pausedR, prodR, blockedR, heldR] = await Promise.all([settle(DLV_PART.paused, api.deliveryEnvironments({ ...sq, state: 'paused' }), missing), settle(DLV_PART.prod, api.deliveryEnvironments({ ...sq, tier: 'prod' }), missing), settle(DLV_PART.blocked, cached('dlv:steps:blocked', () => api.deliverySteps({ blocked: true })), missing), settle(DLV_PART.held, cached('dlv:steps:held', () => api.deliverySteps({ held: true })), missing)]);
  const seen = new Set((env.environments ?? []).map((r) => `${r.cluster ?? ''}/${r.namespace}/${r.stage}`));
  const extra = [...(pausedR?.environments ?? []), ...(prodR?.environments ?? [])].filter((r) => { const k = `${r.cluster ?? ''}/${r.namespace}/${r.stage}`; return !seen.has(k) && (seen.add(k), true); });
  const all = [...(env.environments ?? []), ...extra];
  const inScope = new Set(all.map((r) => r.service));
  const blocked: Blocked[] = (blockedR?.steps ?? []).filter((b) => inScope.has(b.service));
  const held = (heldR?.steps ?? []).filter((b) => inScope.has(b.service));
  return { env, inbox, inflight, autonomy, clusters, decl, blocked, held, all, drafts, missing, complete: !missing.length };
}); };
// the parts of Delivery's read, as a notice names them
export const DLV_PART = { inbox: 'the decisions waiting for a person', inflight: 'the changes on their way', autonomy: 'who may move changes on their own', clusters: 'the clusters', paused: 'the paused Stages', prod: 'the production Stages', blocked: 'the production Stages a plan refuses', held: 'the Stages a pause, a failure or a freeze holds' } as const;
export const readModel = async (scoped = false) => {
  const { env, inbox, inflight, autonomy, clusters, decl, blocked, held: heldSteps, all, drafts, missing } = await readRaw(scoped ? scopeQuery() : {});
  setHeld(inbox?.held ?? []);
  lastRows = env?.environments ?? [];
  // the pending agent drafts follow the decisions: each waits for a person to review and sign it
  const m = modelOf(env, inbox, { inflight, autonomy, clusters, decl, blocked, held: heldSteps, all });
  last = needsYou({ ...m, needs: [...m.needs, ...draftNeeds(drafts)], asked: [...m.asked, ...draftAsked(drafts, session.data?.user ?? '')] });
  leftBoard(last, all);
  return { model: last, inbox, env, missing };
};

// ── the undo window: a decision confirmed here says it is on its way and never shows as done before the server stored
// it (cold test 11 C1): its row stays in Needs you without its buttons, its change stays where it is, every count stays
// and each says the decision sends when the Undo window closes. Once written, the server's answer replaces it (settled):
// a change that still waits (another team answers too) says so, and a write that fails says it failed.
export type PendingDecision = { key: string; verb: string; env: string };
const decided = new Map<string, PendingDecision>();
// dlvDone: what the reader decided on a change inside the window ('approved', 'held', 'withdrawn' or '')
export const dlvDone = (key: string): string => ({ approve: 'approved', accept: 'approved', hold: 'rejected', withdraw: 'withdrawn' } as Record<string, string>)[decided.get(key)?.verb ?? ''] ?? '';
// the change the reader just decided on, once: the map hands it focus after it redraws
let focusKey: string | null = null;
export const takeFocus = () => { const k = focusKey; focusKey = null; return k; };
// lmRefresh: the reader's own action redraws at once, wherever they read (never behind the updates bar)
const lmRefresh = () => { live.tick++; };
function decide(p: { verb: string; ns: string; name: string }) {
  const key = decisionKey(p.ns, p.name); const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  const what = h ? `${h.service}${h.toVersion ? ' ' + h.toVersion : ''}` : p.name; const to = h ? envOfHeld(h) : '';
  // R8-08 (RC50): no count moves inside the Undo window: the to-do leaves the counts once the decision is written (done)
  focusKey = key;
  if (p.verb === 'approve' || p.verb === 'accept') watched.set(key, { what, svc: h?.service ?? '', ver: h?.toVersion ?? '', env: to, ns: p.ns, name: p.name });
  decided.set(key, { key, verb: p.verb, env: to });
  markSending(key, p.verb);
  lmRefresh();
}
function undecide(key: string) { decided.delete(key); unmarkSending(key); watched.delete(key); unmarkActed(key); lmRefresh(); }
// cold test 11 C8: a change the person approved leaves the board once it finished; the board says where it went instead of
// dropping it without a word: 'payments-webhooks 1.9.0 runs in prod', linking its record
type Watched = { what: string; svc: string; ver: string; env: string; ns: string; name: string };
const watched = new Map<string, Watched>();
export function leftBoard(M: Pick<DlvModel, 'toks' | 'needs'>, rows: { service?: string; environment: string; version?: string }[], say = toast) {
  for (const [k, w] of watched) {
    if (M.toks.some((t) => t.key === k) || M.needs.some((n) => n.key === k)) continue;
    watched.delete(k);
    const runs = rows.some((r) => r.service === w.svc && r.environment === w.env && (!w.ver || r.version === w.ver));
    // cold test 14 C3: the notice is written from the decision's outcome, never board jargon: where the version runs now and
    // the next decision its service waits on ('1.9.0 now runs in test; prod waits for your approval'), or that it no longer
    // waits and its record says how it ended
    const next = held.find((h) => h.service === w.svc && decisionKey(h.namespace, h.name) !== k);
    const yours = next && M.needs.some((n) => n.key === decisionKey(next.namespace, next.name));
    const then = next ? `; ${envOfHeld(next) || 'the next step'} waits for ${yours ? 'your approval' : 'a person to approve it'}` : '';
    const note = runs ? `${w.what} now runs in ${w.env}${then}.` : `${w.what} no longer waits for ${w.env}: its record says how it ended.`;
    // nobody asked for this notice: it joins a toast still showing (the decision's signed receipt) instead of replacing it
    say(toastLive() && !ui.act ? `${ui.toast} ${note}` : note, { href: decisionHref(w.ns, w.name), ms: 8000 });
  }
}
// once written (or refused), the server's answer replaces the window's: forget the cache and read again
function settled(key: string) { decided.delete(key); unmarkSending(key); forget(); refreshFacts('todo.'); lmRefresh(); }
// needsYou(): what waits for this person, each decision they made inside the undo window marked as on its way: the
// change stays where the server has it, and its row stays without buttons, so no count moves before the server stored it.
export function needsYou(M: DlvModel): DlvModel {
  if (!decided.size) return M;
  const toks = M.toks.map((t): Tok => { const d = decided.get(t.key); return d ? { ...t, why: sendingSaid(d.verb), you: false } : t; });
  return { ...M, needs: M.needs.map((n) => { const d = decided.get(n.key); return d ? { ...n, acts: [] } : n; }), toks };
}
// the model the map last drew, for the suite's orgLadder and lmModel hooks (hooks.ts); null before Delivery first reads
let last: DlvModel | null = null;
// the Stage rows Delivery read last, so an autonomy request names its step in the Stage page's words (R11-27)
let lastRows: Row[] = [];
export const lastModel = () => last;
// who the apiserver says is signed in: the signer every decision names; null when it cannot be read
let caller: DeliveryCaller | null = null;
// the caller readCaller read last, for decision.ts
export const callerNow = () => caller;
export const readCaller = () => cached('dlv:caller', () => api.deliveryCaller()).then((c) => (session.caller = caller = c), () => (caller = null));
export const signerOf = (c: DeliveryCaller | null): [string, string] => ['Signer', c?.user ? `${actorWord(c.user)}${c.class ? ` (${c.class})` : ''}` : 'unknown: Pacto could not read who is signed in'];
export type { AuditPage };
// Published pages on the server, by service. A page number past the end reads the last page (the server's pageOf).
export const PUB_PER = 15;
// It follows the address's Showing, as Now does, so a tab switch keeps the teams the reader chose (delivery-19).
const sqKey = (sq: ReturnType<typeof scopeQuery>) => `${sq.scope ?? ''}:${sq.teams ?? ''}`;
// what reached each environment today (Delivery Now's 'passed' under each environment): today's promotions, not a page of them
// ponytail: up to 200 a day, the history page's most (a larger limit is refused and asked again on every load); past that
// the count reads the newest 200
export const readToday = () => { const sq = scopeQuery(); const d = new Date(); d.setHours(0, 0, 0, 0); return cached(`dlv:today:${sqKey(sq)}:${d.toISOString()}`, () => api.deliveryHistory('', '', { changes: true, since: d.toISOString(), limit: 200, ...sq })); };
export const readPublished = (pg = 1) => { const sq = scopeQuery(); return cached(`dlv:published:${sqKey(sq)}:${pg}`, () => api.deliveryPublished({ offset: (pg - 1) * PUB_PER, limit: PUB_PER, ...sq })); };
// the refused publishes and promotes; null when they cannot be read (unknown, never "none")
export const readRefusals = () => cached('dlv:refusals', () => api.deliveryRefusals()).then((x) => x.refusals ?? [], () => null);
export type { DeliveryHistory, DeliveryPublished, DeliveryInbox };

// ── a decision's page: the operation, what it rests on, who may decide and what runs now ─────────────────────────────
export type Station = { name: string; sub: string; state: string };
// SignsFor: the version and artifact digest a decision signs for (kit/SignsFor.svelte draws it)
export type SignsFor = { version: string; digest: string };
export type DecisionM = {
  ns: string; name: string; title: string; svc: string; ver: string; env: string; asOf: string;
  // the Stage page of the service in that environment; '' when the read names neither
  stageHref?: string;
  // waits: why it waits, in one sentence ('Waiting for you because prod needs a person from team payments-leads to
  // approve'); '' once it no longer waits
  st: 'waiting' | 'done' | 'failed' | 'moving'; status: string; why: string; waits?: string; where: Station[]; plan: string[]; impact: string;
  // asked: who approves a change this reader may not decide, from the approval rule (approvalRule.ts), for its Approvers line
  asked?: { teams: string[]; line: string; me: string };
  facts: [string, string][]; checks?: Check[]; whyYou: string; refusal: string; acts: [string, string][];
  // signsFor: exactly what a decision on a promote signs for, its version and artifact digest (W9 cold approver)
  signsFor?: SignsFor;
  // deciders: the teams the change is asked of (the approval rule's), the owner its decisions are offered by
  deciders?: string[]; withdraw: string; withdrawn: boolean;
  // phase: the operation's state as the server reads it; by: 'pacto' when Pacto proposed it itself (R11-16: the applicability
  // rule of Withdraw, kit/acting.ts the served person.may na, reads both where Withdraw is drawn)
  phase?: string; by?: string; op: NonNullable<DeliveryOperation['operation']> | null;
  // the page's own Code view and command when it reads no Operation (the installation ladder's proposal)
  code?: CodeSpec; cmd?: string;
  // the attempts Pacto refused on this change since it was asked (an agent's approval, #600 M15r); null when the Audit
  // log does not answer (unknown, never none); absent before it is read
  refused?: Refused[] | null;
  // a done step's handover to the next one (handoverOf); absent while it waits or when nothing waits after it
  next?: { text: string; href: string; label?: string } | null;
  // a promotion's operation, what its one change summary reads (cold test 16 C2), before and after Approve alike
  move?: import('../attention.svelte.ts').Move;
  // W9 (D9): what a person reads first, whatever the gates say (the served warnings: an advisory on the open vulnerabilities
  // of the version it moves to, or that Pacto cannot tell them), and while a decision is offered who it is signed as and
  // how (the served signAs); the page draws both as served and judges neither
  warnings?: NonNullable<DeliveryOperation['warnings']>; signAs?: string;
  // W9 cold approver: the gates judged only once it runs (afterSaid) and what the change itself is (changeSaid)
  after?: string; change?: { said: string; href: string } | null;
};
export type Refused = { who: string; at: string; code: string };


// who a change reaches (RC10): the ONE set the server serves on the step evaluation, the inbox and the changes in flight
// (pkg/dashboard changeConsumers: the consumers its impact floor names joined with the services the fleet sees calling the
// service); null when Pacto could not read who calls it. Nothing here joins, reads or counts callers.
export type Consumers = readonly string[] | null | undefined;
export function consumerWords(raise: boolean, c: Consumers): { fact: string; impact: string } {
  if (raise) return { fact: 'none change: this raises autonomy only', impact: '' };
  if (!c) return { fact: 'unknown: Pacto could not read who calls it', impact: 'Pacto could not read which services call it.' };
  return c.length ? { fact: c.join(', '), impact: `Called by ${c.join(', ')}.` } : { fact: 'no service calls it', impact: 'No service calls it.' };
}


// the Operation as YAML for the Code view (data/flows/yaml.ts, which Review and publish reads too)
import { toYaml } from '../flows/yaml.ts';
export { toYaml };

// The installation ladder's proposal as a decision page: what it adds, from what, and the confirmation.
export const ladderId = (l: NonNullable<DeliveryInbox['ladder']>) => `ladder-${(l.proposal ?? []).map((r) => r.name).join('-')}`;
export const ladderHrefOf = (l: NonNullable<DeliveryInbox['ladder']>) => `#/delivery/decisions/${encodeURIComponent(ladderId(l))}`;

// ── a Stage's page: one service in one environment, where it comes from, where it is placed and its promotions ─────────
// level: the Stage's autonomy level as the read states it ('' when it states none); up and down are the autonomy
// operations one level either way (raise:<ns>/<stage>:<level>, the same planned and proposed ask as Next step up), '' at an end
// or with the level unknown (never a guessed level).
export type StageTarget = { label: string; sub: string; tone: string; ns: string; stage: string; level: string };
// one line of a Stage's history: rollback is true on the change that put ver back (the version it rolled back to)
export type Promo = { _muted?: boolean; ver: string; rollback: boolean; outcome: Outcome; by: string; date: string; op?: string };
// The Stage route check (unified audit round 2, V13, RC11): a Stage exists when Pacto read it, when it has a recorded
// promotion, or when the service's delivery places it at that environment (a row there or a step of its ladder). An
// address naming an environment the service never reaches (#/stages/payments/nowhere) is not found, never a full Stage
// with operations. The Stage page and every surface that offers a Stage operation read this one check.
export function stageExists(S: Pick<StageM, 'found' | 'hist' | 'env'>, svc: { dlv?: { rows: { env: string }[]; ladder?: { path: string[] } | null } | null } | null): boolean {
  return !!S.found || S.hist.length > 0 || !!svc?.dlv?.rows.some((r) => r.env === S.env) || !!svc?.dlv?.ladder?.path.includes(S.env);
}
export type StageM = {
  // the served resolved status record of the Stage's environment (pkg/facts status.perEnv), null while unread
  status?: import('../status.ts').Resolved | null;
  svc: string; env: string; asOf: string; completeness: string; tone: string; headline: string;
  // running: what runs in the environment, as step.evaluation serves it; null when Pacto cannot name it (unknown)
  running: string | null;
  // frozen: a person froze the Stage (nothing promotes into it until Unfreeze); null when Pacto reads no Stage
  frozen: boolean | null;
  // targets: each Stage of the service here with its tone (stage.targets); null when Pacto cannot tell them, never none
  from: { label: string; sub: string; href?: string } | null; targets: StageTarget[] | null; hist: Promo[]; found: boolean;
  // the Code view: each Stage of the service in the environment as the environments read answers it
  code: CodeSpec | null;
  // the values file the applier selects (status.applier.values) and the artifact the Stage runs; empty when not read
  values: string; pointer: string;
  // the running artifact's lifecycle on this Stage (delivery-lifecycle): arrived, verified, re-checked, offered; empty when unread
  life: string;
  // why the Stage does not move to its newest candidate (delivery-progress); empty when it would or when unread
  progress: string;
  // the error budget the promoter last read on the Stage (status.errorBudget) in words; absent when it reported none
  budget?: string;
};



// the sha256 digest a digest-pinned ref (oci://…@sha256:…, or a fleet revision key name@sha256:…) names; undefined when none
export const digestOf = (ref?: string) => (ref?.includes('@sha256:') ? ref.slice(ref.indexOf('@') + 1) : undefined);

// One Stage as the Code view shows it: the object the delivery read reports, its status as read
export function stageFile(svc: string, r: NonNullable<DeliveryEnvironments['environments']>[number]) {
  const { namespace, stage, service: _s, environment, offers: _o, ...status } = r;
  return { name: `${stage}.yaml`, kind: 'Stage', text: toYaml({ apiVersion: 'delivery.pacto.trianalab.io/v1', kind: 'Stage', metadata: { name: stage, namespace }, spec: { service: { name: svc }, environment }, status }).trimStart(), nodiff: true };
}


// Promote has one flow: the service's Operations card (OpsGroup), held back by the acting kit's undo window.
// Next step up asks: an autonomy operation one level up, planned on the server, proposed after the window.
const TYPE_AUTONOMY = 'delivery.pacto.trianalab.io/autonomy';
const parseP = (id: string) => { const m = id.match(/^raise:([^/]+)\/([^:]+):(.+)$/); return m ? { ns: m[1], stage: m[2], level: m[3] } : null; };
const reqOf = (p: NonNullable<ReturnType<typeof parseP>>) => ({ namespace: p.ns, stage: p.stage, type: TYPE_AUTONOMY, to: p.level });
// The promote plan's waves and error budget (D-82.3, D-82.4): where the rollout stands wave by wave, and the budget the
// promoter read, observed with its source and time; an unread budget is Unknown with why, never a pass.
type PlanWaves = NonNullable<Awaited<ReturnType<typeof api.deliveryPlan>>['waves']>;
type Budget = NonNullable<Awaited<ReturnType<typeof api.deliveryPlan>>['errorBudget']>;
export const wavesText = (w: PlanWaves) => `wave ${w.current} of ${(w.waves ?? []).length}: ` + (w.waves ?? []).map((x) => `${x.number} ${wordOf('wave.state', x.state)} (${plural((x.stages ?? []).length, 'Stage')})`).join(', ');
export const budgetText = (b: Budget) => b.completeness === 'complete' && b.remaining != null
  ? `${b.remaining < 0 ? `overspent by ${-b.remaining}%` : `${b.remaining}% left`}, observed by ${b.source || b.sourceType || 'a source'} ${sinceText(b.asOf)}`
  : `Unknown: ${b.why || 'no source answered'}`;
export const waveFacts = (pl: { waves?: PlanWaves; errorBudget?: Budget }): [string, string][] => [
  ...(pl.waves?.waves?.length ? [['Waves', wavesText(pl.waves)] as [string, string]] : []),
  ...(pl.errorBudget ? [['Error budget', budgetText(pl.errorBudget)] as [string, string]] : []),
];
export async function raisePlan(id: string, plan = api.deliveryPlan): Promise<ActionPlan | null> {
  const p = parseP(id); if (!p) return null;
  const pl = await plan(reqOf(p));
  const refusedTo = pl.predicted === 'Rejected' ? `Pacto predicts a refusal${pl.question ? `: ${pl.question}` : pl.conflicts?.length ? `: ${pl.conflicts.join('; ')}` : ''}. Nothing is asked.` : '';
  // R11-27 (RC58): the autonomy change names its step (the service into its environment, the Stage page's own words),
  // and its own check reads as Who approves (WHO_APPROVES' home), never a new "Autonomy gate"
  const row = lastRows.find((r) => r.namespace === p.ns && r.stage === p.stage);
  const step = row?.service && row.environment ? `${row.service} into ${row.environment}` : p.stage;
  const gateSaid = (g: string) => (/autonomy/i.test(g) ? LEXICON.whoApproves[0] : `${cap(gateWords(g))} gate`);
  return { refused: refusedTo || undefined, title: `Ask that ${step} ${doesWords(p.level)}`, owner: ownersSaid(pl.floor?.owners), plan: pl.next?.length ? pl.next : [`Predicted: ${pl.predicted}`], impact: pl.floor?.consumers?.length ? `How far it may go on its own is limited by ${pl.floor.consumers.join(', ')}.` : 'No consumer limits how far it may go on its own.', why: pl.question || 'Anyone who may create an operation in this namespace can request it; the cluster API decides.', signed: true, done: `Asked that ${step} ${doesWords(p.level)}`, facts: [...(pl.verdicts ?? []).map((v) => [gateSaid(v.gate), `${wordOf('verdict.result', v.result, v.result)}${v.message ? ': ' + humanText(v.message) : ''}`] as [string, string]), ...waveFacts(pl)] };
}
// Undo inside the window writes nothing; once proposed, the request is withdrawn (delivery-cancel)
export const raiseConfirm = (id: string, propose: typeof api.deliveryPropose = (b) => send('deliveryPropose', b)): Done => {
  const p = parseP(id)!;
  return windowed(() => propose(reqOf(p)), { undoWritten: async (r) => { const n = (r as { metadata?: { name?: string } }).metadata?.name; if (n) await send('deliveryCancel', p.ns, n); }, fail: (e) => refused(e, id) });
};

// ── acting: Approve and Hold on a Needs-you row ─────────────────────────────
// The decision is written only after the 10 s undo window: Undo inside it writes nothing; a refusal after it (a person-only
// decision asked by an agent, an expired sign-in) shows in the toast.
// A decision the acting dialog can plan: an inbox row, or the operation a decision page reads.
type Pending = Pick<Held, 'namespace' | 'name' | 'service' | 'stage'> & Partial<Pick<Held, 'toVersion' | 'fromVersion' | 'to' | 'from' | 'question' | 'reason' | 'consumers' | 'owners' | 'type' | 'actor'>>;
let held: Pending[] = [];
// the decisions held in this session, for decision.ts
export const heldNow = () => held;
// a new inbox read keeps the step gates and the Stage's error budget a decision page read for a change (cold test 10 B1:
// dropping them sent the confirm dialog to a second reading of the gates)
export const setHeld = (h: Pending[]) => { held = h; };
export const remember = (h: Pending) => { held = [...held.filter((x) => x.namespace !== h.namespace || x.name !== h.name), h]; };
const parse = (id: string) => { const m = id.match(/^(approve|accept|hold|withdraw|undo):([^/]+)\/(.+)$/); return m ? { verb: m[1], ns: m[2], name: m[3] } : null; };

export function planOf(id: string): ActionPlan | null {
  const p = parse(id); if (!p) return null;
  const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  if (!h) return null;
  // the confirm step asks person.may of the team the decision waits on (kit/acting.ts wantOf): a plan naming none reads noowner
  return decisionPlanOf(p, h);
}
// ownersSaid is the teams a change is asked of as one owner: person.may answers for any of them (pkg/facts mayOfAny)
const ownersSaid = (o?: readonly string[] | null) => (o ?? []).map(teamKey).join(',');
function decisionPlanOf(p: NonNullable<ReturnType<typeof parse>>, h: Pending): ActionPlan | null {
  const what = `${h.service}${h.toVersion ? ' ' + h.toVersion : ''}`;
  const to = envOfHeld(h);
  const cw = consumerWords(isRaise(h.type), h.consumers);
  const facts: [string, string][] = [['Consumers', cw.fact], ...(isRaise(h.type) && h.question ? [['Evidence', h.question] as [string, string]] : []), ['Environment', to]];
  if (h.owners?.length) facts.push(['Owners', h.owners.join(', ')]);
  // a placement says whose approvals it waits for: the promoter's question, else its teams
  if (p.verb === 'approve' && isPromote(h.type)) facts.push(h.question ? ['Pacto asks', h.question] : ['Approvals', cap(approvalLine(h.owners ?? [], { asker: 'the person who asked' }))]);
  // a raise moves nothing, so it waits at no step: the readiness gate it leaves in place is the one into production on the
  // service's ladder (the "Readiness gate ✓ 78, minimum 75 (production only)"): the step whose served gates hold it, the
  // server placing it on production steps (R15-fields), never a name read for prod
  if (isRaise(h.type)) { const l = last?.ladders.find((x) => x.id === last?.toks.find((t) => t.svc === h.service)?.lad) ?? last?.ladders[0]; const steps = l ? l.path.slice(1).map((e, n) => stepGates(l.name, l.path[n], e)) : []; const s = steps.find((x) => x.state === 'known' && x.gates.some((y) => y.type === 'readiness')) ?? steps.find((x) => x.state !== 'known') ?? null; const g = s?.state === 'known' ? s.gates.find((x) => x.type === 'readiness') : undefined; if (g) facts.push(['Readiness gate', `${wordOf('ladderGate.said', g.state)}: ${g.rule} (production only)`]); else if (s && s.state !== 'known') facts.push(['Readiness gate', s.state === 'loading' ? 'being read' : 'Pacto cannot tell']); }
  facts.push(signerOf(caller));
  // the gates that apply to it are the server's evaluation of its step (decisionPlan adds them, readStepOf), never judged here
  const checks: Check[] = [];
  const why = h.owners?.length ? `${whoDecides(h.owners)}. You may answer for ${h.owners.length === 1 ? 'it' : 'one of them'}.` : 'You did not propose it, and your cluster role lets you decide it.';
  // R10-12 (RC82): a decision that moves no version (a trust, an adopt, a restore) confirms its own kind's record, never a
  // promotion's words and gates; decisionPlan adds the signer the operation names
  const rec = decisionRecord({ type: h.type ?? '', svc: h.service || h.stage, ver: h.toVersion, env: to });
  const owner = ownersSaid(h.owners);
  if (!rec.moves && !isRaise(h.type)) return kindPlan(rec, p.verb, { title: '', owner, plan: [], impact: '', why, signed: true, done: `Rejected by ${actor().name || 'you'}`, facts });
  if (p.verb === 'hold') return { title: `Reject: ${what} does not go to ${to}`, owner, plan: [`${what} stays where it is`, 'The decision is a signed record; anyone with the same rights can ask again'], impact: 'Nothing changes where it runs now.', why, signed: true, done: `Rejected by ${actor().name || 'you'}`, facts, ...(checks.length ? { checks } : {}) };
  if (isRaise(h.type)) return { title: `Approve: ${h.service || h.stage} promotes automatically into ${to}`, owner, plan: [`${h.service || h.stage} promotes into ${to} with no person once its gates pass`, ...(h.question ? [h.question] : [])], impact: `Future ${to} promotions of ${h.service || h.stage} run without a person after verification.`, why, signed: true, done: `Approved: ${h.service || h.stage} promotes automatically into ${to}`, facts, ...(checks.length ? { checks } : {}) };
  return { title: `${p.verb === 'accept' ? 'Accept the unknown' : 'Approve'}: ${rec.action}`, owner, plan: [...rec.plan, ...(h.reason ? [h.reason] : [])], impact: cw.impact, why, signed: true, done: p.verb === 'accept' ? `Accepted: ${what}` : `Approved by ${actor().name || 'you'}`, facts, ...(checks.length ? { checks } : {}) };
}

// The acting dialog's plan: where the map draws no step (a flat organization) the gates are the operation's own verdicts,
// named as the map names them (pacto.readiness is the Readiness gate).
const cap = (x: string) => x[0].toUpperCase() + x.slice(1);
// cold test 17 C9: only a change that moves a version passes release gates; a restore, a backup or any other one-off
// operation is judged by its own checks alone, so it never reads as the release pipeline waiting
export const movesVersion = (type?: string) => /(^|\/)(promote|rollback|override)$/.test(type ?? '');
// cold test 10 B3: Withdraw has its own plan, read from the operation itself, so it plans whatever request it is (a
// restore that never sat in the held list too): 'Withdraw this restore request?', confirmed with Withdraw
// (RC33) what an operation of the type is called is the server's one vocabulary of actions (data/actions.ts)
export const requestWord = (type: string) => { const t = type.split('/').pop() ?? ''; return actionNoun(t, t.replace(/-/g, ' ')).toLowerCase(); };
export function withdrawPlan(A: DeliveryOperation | null): ActionPlan | null {
  const op = A?.operation; if (!op) return null;
  const kind = requestWord(op.spec.type);
  // asked of the teams the request waits on, as its Needs-you row is
  const h = held.find((x) => x.namespace === op.metadata?.namespace && x.name === op.metadata?.name);
  return { title: `Withdraw this ${kind} request?`, owner: ownersSaid(h?.owners), go: 'Withdraw', plan: ['The request closes and nothing runs', 'Its decision keeps a record, as Withdrawn'], impact: 'Nothing changes where it runs now.',
    why: 'Whoever may delete the operation can withdraw it; the apiserver decides.', signed: true, done: `Withdrawn: the ${kind} request` };
}
// cold test 16 C2: the one change summary of a waiting promotion in words (databox.ts changeSummary), from the digests and
// versions its operation moves between and the decisions its Stage superseded; what the confirm dialog, the decision page
// and Home list. [] when Pacto cannot read it.
const sumCache = new Map<string, Promise<string[]>>();
export function summaryOfHeld(h: Pick<Pending, 'namespace' | 'name' | 'service' | 'stage' | 'to' | 'from' | 'toVersion' | 'fromVersion'>): Promise<string[]> {
  const k = decisionKey(h.namespace, h.name);
  if (!sumCache.has(k)) sumCache.set(k, (async () => {
    const { changeSummary, summaryLines } = await import('./databox.ts');
    const env = envOfHeld(h);
    const H = await ask('deliveryHistory', h.namespace, h.stage).catch(() => null); // one read per Stage, however many requests wait there
    const superseded = (H?.histories ?? []).flatMap((x) => x.entries ?? []).filter((e) => is('history.outcome', e.outcome, 'superseded') && e.to).map((e) => H?.versions?.[e.to!] ?? '').filter(Boolean);
    const s = await changeSummary(h.service ?? h.stage, { to: h.to, toVersion: h.toVersion, from: h.from, fromVersion: h.fromVersion, env, superseded });
    return summaryLines(s, env);
  })().catch(() => { sumCache.delete(k); return []; }));
  return sumCache.get(k)!;
}
// W9 (D9, B5): every decision's confirm step, whichever surface offers it (Home's queue, the palette, To decide, the
// decision page: all plan approve:/accept:/hold: here), draws the operation's served warnings first and, for an approve or
// accept-unknown, lists every Unknown the operation serves as accepts, so the write names exactly what the floor asks
export async function decisionPlan(id: string, read = api.deliveryOperation): Promise<ActionPlan | null> {
  const p = parse(id);
  if (p?.verb === 'withdraw') return withdrawPlan(await read(p.ns, p.name).catch(() => null));
  const planned = planOf(id);
  if (!planned || !p) return planned;
  const A = read(p.ns, p.name).catch(() => null); // one read of the operation per confirm step
  const sp = await plannedDecision(planned, p, async () => A);
  const op = await A;
  const warnings = op?.warnings ?? [], accepts = p.verb === 'hold' ? [] : op?.accepts ?? [];
  // W9 cold approver: the confirm step says what the change is, the gates judged only once it runs and who it signs as,
  // from the same reads the decision page draws them from (changeSaid, afterSaid, the served signAs)
  const h = held.find((x) => x.namespace === p.ns && x.name === p.name), env = h ? envOfHeld(h) : '';
  const { changeSaid, afterSaid, acceptWord } = await import('./decision.ts');
  const change = changeSaid(op?.operation, op?.versions, h?.service || h?.stage || '', env, op?.base);
  const after = p.verb === 'hold' ? '' : afterSaid(await readStepOf(p.ns, p.name).catch(() => null), env);
  // W9 cold approver: the confirm step names exactly what it signs for (the artifact's digest beside the version), and
  // the unknowns it accepts are said once, in its tick boxes: the promoter's question would name only some of them
  const digest = op?.operation?.status.plan?.to || op?.operation?.spec.params?.to || '';
  const facts = (sp.facts ?? []).filter(([k]) => !(accepts.length && k === 'Pacto asks'));
  const title = p.verb === 'accept' ? sp.title.replace(/^Accept the unknown\b/, acceptWord(accepts.length)) : sp.title;
  return { ...sp, title, facts, ...(digest && isPromote(h?.type) ? { signsFor: { version: h?.toVersion ?? '', digest } } : {}), ...(warnings.length ? { warnings } : {}), ...(accepts.length ? { accepts } : {}), ...(change ? { change } : {}), ...(after ? { after } : {}), ...(op?.signAs ? { signAs: op.signAs } : {}) };
}
async function plannedDecision(planned: ActionPlan, p: NonNullable<ReturnType<typeof parse>>, read: (ns: string, name: string) => Promise<DeliveryOperation | null>): Promise<ActionPlan> {
  const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  if (h && !decisionRecord({ type: h.type ?? '', svc: '', env: '' }).moves && !isRaise(h.type)) {
    const op = (await read(p.ns, p.name))?.operation;
    return kindPlan(decisionRecord({ type: h.type ?? '', svc: h.service || h.stage, ver: h.toVersion, env: envOfHeld(h), signer: op?.spec.params?.publisher }), p.verb, planned);
  }
  // cold test 13 C7: What will happen lists the infrastructure the version creates or removes where it lands
  const { storesOf, backupFindings, prereqsAt } = await import('./databox.ts');
  const lands = h && (p.verb === 'approve' || p.verb === 'accept') && isPromote(h.type);
  // cold test 14 C5: a database that keeps no backup where the version lands warns here, from the Data section's one record
  // cold test 14 B3: what the version needs that Pacto does not make, from the one rule review and the service page read
  const [fx, stores, pre] = lands ? await Promise.all([summaryOfHeld(h), storesOf(h.service ?? '').catch(() => null), prereqsAt(h.service ?? '', h.to, [envOfHeld(h)])]) : [[], null, []];
  const warns = lands ? backupFindings(h.service ?? '', stores, envOfHeld(h)).map(({ text, href }) => ({ text, href })) : [];
  const sp0 = fx.length ? { ...planned, plan: [planned.plan[0], ...fx, ...planned.plan.slice(1)] } : planned;
  const sp1 = warns.length ? { ...sp0, warns } : sp0;
  const sp = pre.length ? { ...sp1, prereqs: pre } : sp1;
  // RC10: the gates the decision page reads, the server's evaluation of this change's step (readStepOf)
  const cl = h && !isRaise(h.type) ? checksOf(await readStepOf(p.ns, p.name).catch(() => null)) : [];
  // the operation's checks replace a raise's readiness fact, so the confirm step lists what the decision page lists
  return cl.length ? { ...sp, facts: (sp.facts ?? []).filter(([k]) => !k.endsWith(' gate')), checks: cl } : sp;
}

// A refusal only a person can clear (AgentsMayNotApprove) opens the prompt that prepares the decision for a person.
export function refused(e: Error & { code?: string }, id: string) {
  toast(`Not signed: ${e.code ? e.code + ': ' : ''}${e.message}`, 8000);
  if (e.code !== 'AgentsMayNotApprove') return;
  const sp = planOf(id);
  openDialog({ kind: 'prompt', spec: promptOf(decSpec({ title: sp?.title || id, ev: sp?.plan.join('; ') || '', why: 'Only a person may decide this: an agent cannot approve.', act: id, outcome: sp?.title, cmd: 'pacto delivery inbox', mcp: 'pacto_delivery_inbox' })) });
}

// Undo a change that is done: the server's plan (delivery-undo), a rollback bound to it or a promote back; nothing to undo is said.
export async function undoPlan(id: string, ask = api.deliveryUndo): Promise<ActionPlan | null> {
  const p = parse(id); if (!p) return null;
  const u = await ask(p.ns, p.name);
  // R8-08 (RC50): a rollback names the version it returns to (the server reads it from the operation's Stage), never a digest
  const v = (d?: string) => (d && u.versions?.[d]) || 'the version before it';
  if (!u.plan) return { title: `${W.rollBack} ${p.name}`, owner: ownersSaid(held.find((x) => x.namespace === p.ns && x.name === p.name)?.owners), plan: [], impact: u.note, why: u.note, signed: false, done: 'Nothing to roll back' };
  // R10-28 (RC50): keyed by the version it returns to, as the Stage's Roll back is, never by the operation's id, and its rule in plain words
  return { title: `${W.rollBack} to ${v(u.plan.to)}${u.kind === 'promote' ? ' (a promote back)' : ''}`, owner: ownersSaid(u.plan.floor?.owners), plan: u.plan.next?.length ? u.plan.next : [`Predicted: ${u.plan.predicted}`], impact: u.note || '', why: 'Anyone who may create an operation in this namespace can ask for it; the Stage\'s approval rule decides who approves.', signed: true, done: `Rollback proposed: ${p.name}`, facts: [signerOf(caller)] };
}

type Writes = { decide: (ns: string, name: string, d: 'approve' | 'reject' | 'accept-unknown') => Promise<unknown>; cancel: (ns: string, name: string) => Promise<unknown>; undo: (ns: string, name: string) => Promise<unknown>; read: (ns: string, name: string) => Promise<DeliveryOperation | null> };
// the undo of a written decision: the server plans it (delivery-undo) and the plan is proposed as is; nothing planned is said.
// The propose asks what the server planned (UndoOf): reason "undo <name>", and a rollback bound to the change (undoes) or a
// promote back to the version it replaced (to): the intent digest binds them, so any other value is PlanStale
export async function undoWrite(ns: string, name: string) {
  const [u, A] = await Promise.all([api.deliveryUndo(ns, name), api.deliveryOperation(ns, name)]);
  if (!u.plan) throw new Error(u.note || 'there is nothing to undo');
  const how = u.kind === 'rollback' ? { undoes: name } : { to: u.plan.to };
  return send('deliveryPropose', { namespace: ns, stage: A.operation?.spec.stage ?? '', type: u.plan.type, ...how, reason: `undo ${name}`, intentDigest: u.plan.intentDigest } as never);
}
// the reason a person gives on the decision page for rejecting a change (flow audit C13), recorded with the decision
export const rejectNotes = new Map<string, string>();
// W9 (B5): the unknowns a person ticked in the confirm step, by gate and check, as the server served them (each gate's
// accepts): an approve or accept-unknown sends them, so the signed record names exactly what was accepted
export const acceptedUnknowns = new Map<string, UnknownCheck[]>();
const WRITES: Writes = { decide: (ns, name, d) => send('deliveryDecide', ns, name, d, d === 'reject' ? rejectNotes.get(decisionKey(ns, name))?.trim() ?? '' : '', d === 'reject' ? [] : acceptedUnknowns.get(decisionKey(ns, name)) ?? []), cancel: (ns, name) => send('deliveryCancel', ns, name), undo: undoWrite, read: (ns, name) => api.deliveryOperation(ns, name) };
// The decision is written after the undo window. Undo inside it writes nothing; Undo once it is written asks the server for the
// undo (delivery-undo) and proposes it; an undo proposed by mistake is withdrawn with delivery-cancel.
export function confirmOf(id: string, w: Writes = WRITES): Done {
  const p = parse(id)!;
  const write = () => (p.verb === 'withdraw' ? w.cancel(p.ns, p.name) : p.verb === 'undo' ? w.undo(p.ns, p.name) : w.decide(p.ns, p.name, p.verb === 'approve' ? 'approve' : p.verb === 'accept' ? 'accept-unknown' : 'reject'));
  const key = decisionKey(p.ns, p.name);
  if (p.verb !== 'undo') decide(p);
  // the commit store holds it (windowed): leaving the page keeps its clock, leaving the tab commits it (cold test 9 B5)
  return windowed<unknown>(write, {
    undoHeld: () => undecide(key),
    // what the server stored, in words: a change that still waits for another team says who (cold test 11 C1)
    done: () => { markActed(key); settled(key); void w.read(p.ns, p.name).then((o) => { const s = o?.operation?.status; toast(`${signedSaid(actor().name)}${s && opHeld(s) && s.message ? ` ${s.message.replace(/\.?$/, '.')}` : ''}`, 6000); }, () => toast(signedSaid(actor().name), 6000)); },
    fail: (e) => { settled(key); refused(e, id); },
    undoWritten: async (r) => {
      if (p.verb === 'undo') { const n = (r as { metadata?: { name?: string } } | undefined)?.metadata?.name; if (n) await w.cancel(p.ns, n); return; }
      if (p.verb !== 'withdraw') await w.undo(p.ns, p.name);
    },
  });
}

// Confirm the installation ladder's proposal: the server signs one confirmation of exactly this proposal as you
// (delivery-ladder-confirm); a host with no signing for a person refuses with PersonSigningUnavailable, and then confirming
// copies the command that signs it as whoever runs it.
export function ladderPlan(id: string): ActionPlan | null {
  const l = ladderProposal; if (!l || id !== `ladder:${l.proposalDigest}`) return null;
  const names = (l.proposal ?? []).map((r) => r.name).join(', ');
  // the approve:ladder-perf: Consumers, Gate and Signer
  // a new environment is the platform's, as its Review row says (owner platform)
  return { title: `Confirm: add the ${names} environment`, owner: 'platform', plan: [...(l.proposal ?? []).map((r) => `Add ${r.name}${r.upstream ? ` after ${r.upstream}` : ' beside the ladder'}, from ${r.source}`), 'Sign one confirmation of exactly this proposal as you'], impact: `No service moves now; ${names} becomes an environment that Stages can promote to.`, why: 'You may confirm the installation ladder; Pacto counts the signed record.', signed: true, done: `Confirmed ${names}`,
    facts: [['Consumers', 'none: nothing promotes until a service opts in'], ['Gate', 'the gates its Stages declare'], ['Signer', `${caller?.user || 'you'}, as yourself`]] };
}
async function ladderConfirm(id: string): Promise<Done> {
  const l = ladderProposal; if (!l || id !== `ladder:${l.proposalDigest}`) throw new Error('the proposal changed: read it again');
  // as a decision: written after the undo window by the commit store, Undo inside it writes nothing
  return windowed(() => send('deliveryLadderConfirm', l.proposalDigest), {
    done: () => { forget(); refreshFacts('todo.'); lmRefresh(); toast(signedSaid(actor().name), 6000); },
    // a host with no signing for a person: the command signs it, as whoever runs it
    fail: (e: Error & { code?: string }) => toast(e.code === 'PersonSigningUnavailable' ? `Not signed: this dashboard signs nothing as you; run ${l.command}` : `Not done: ${e.message}`, 8000),
  });
}

// The kit's data-act hook: delivery answers its own ids and passes every other id on.
// del:withdraw:<ns>/<name> is the Withdraw of the delete-lifecycle dialog on a decision page: the same withdraw.
const prevPlan = actions.plan, prevConfirm = actions.confirm;
const undel = (id: string) => (id.startsWith('del:withdraw:') ? id.slice(4) : id);
// a decision opened from a page that did not read Delivery (a team's Needs you) reads the held changes and the
// caller first, so it plans as on Delivery
const heldRead = async (id: string) => { const p = parse(id); if (p && p.verb !== 'withdraw' && !held.some((x) => x.namespace === p.ns && x.name === p.name)) await Promise.all([readModel().catch(() => null), readCaller()]); return decisionPlan(id); };
// Home's Review lists the new environment to add too: a page that has not read Delivery reads the proposal first
const ladderRead = async (id: string) => { if (!ladderProposal) await Promise.all([readModel().catch(() => null), readCaller()]); return ladderPlan(id); };
actions.plan = async (i) => { const id = undel(i); return id.startsWith('ladder:') ? ladderRead(id) : id.startsWith('undo:') ? undoPlan(id) : parse(id) ? heldRead(id) : parseP(id) ? raisePlan(id) : prevPlan(id); };
actions.confirm = async (i) => { const id = undel(i); return id.startsWith('ladder:') ? ladderConfirm(id) : parse(id) ? confirmOf(id) : parseP(id) ? raiseConfirm(id) : prevConfirm(id); };
