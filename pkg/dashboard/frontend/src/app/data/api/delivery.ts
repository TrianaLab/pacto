// Delivery's data (#600, phase M8): orgLadder, dlvModel, lmModel, needsYou and dlvHistory, filled from the
// generated SDK instead of its seed. The environments read (P37d) gives the ladders, the gates on each step, the changes
// moving and the temporary environments; the inbox gives what waits for a person; history and published give the other
// tabs. Nothing is invented: a figure the host does not answer stays out, an unknown stays unknown.
import { humanText } from '../../kit/human.ts';
import { operationName } from '../../kit/human.ts';
import { markActed, unmarkActed, markSending, unmarkSending, sendingSaid, canvasHref } from '../attention.svelte.ts';
export { sendingSaid };
import { gateDim, changeGates, gateWords, questionWords, type Check, type CheckCount } from '../verdict.ts';
import { readEnvironments, readClusters } from './fleet.ts';
import { teamsSaid } from './identity.ts';
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryHistory, type DeliveryPublished, type DeliveryOperation, type DeliveryInflight, type DeliveryAutonomy, type DeliveryCaller, type DeliveryProgress, type AuditPage, type ClusterJoinList } from '../../../lib/api.ts';
import { W, signedSaid } from '../../kit/words.ts';
import { actions, windowed, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { toast, toastLive, ui, openDialog, type CodeSpec } from '../../ui.svelte.ts';
import { scopeQuery } from './home.ts';
import { ask, cached, forget, settle } from '../core.ts';
import { send } from '../write.ts';
import { loadInbox } from '../frame.svelte.ts';
import { envOrder, envOrderOf } from './envOrder.ts';
import { live } from '../../../lib/live.svelte.ts';
import { session, actor } from '../../../lib/session.svelte.ts';
import { localStamp, localTime, plural, decisionHref, short, complianceWord } from '../../kit/kit.ts';
import { actorWord } from '../../../lib/format.ts';
import { recordedOutcome } from '../flows/outcome.ts';
import { decisionRecord, kindPlan, whoDecides } from '../flows/decisionKind.ts';
import { promptOf, decSpec } from '../../kit/prompts.ts';
import { GATE_WORDS, NOTHING_TO_UNDO } from '../../kit/vocab.ts';
import { readDrafts, draftNeeds, draftAsked } from './drafts.ts';
import { approvalLine } from '../approvalRule.ts';
import type { RowHold } from '../ax/gates.ts';

type Env = DeliveryEnvironments;
type Row = NonNullable<Env['environments']>[number];
type Moving = NonNullable<Env['moving']>[number];
type Held = NonNullable<DeliveryInbox['held']>[number];

// One gate on a step, as the map draws it: its type (the icon), its short label, its state and its rule in words.
// block: the gate block the published platform map names for the gate on its step; unset for a gate only Stages set
// platform: the read counted it the platform's over the whole step (splitChecks); absent on a gate the read did not mark
// measured: on a decision, the value its own Stage read for the gate (the error budget left)
export type Gate = { type: string; label: string; state: string; rule: string; stages: number; block?: string; platform?: boolean; measured?: number; here?: boolean };
// One place an environment runs (a cluster, or a namespace on a host with none), worst state first.
// place: where the read says the service runs there and why (absent where the promoter publishes no installation ladder).
// labels: the cluster's labels as the hub's GitOps or cluster manager states them (inferred); absent when Pacto read none for it.
export type Target = { name: string; group: string; st: 'current' | 'rolling' | 'held' | 'unknown'; why: string; labels?: Record<string, string>; place?: { provenance: string; source: string; evidence: string; confirmedBy: string } };
// One environment of the graph: its upstreams over every ladder, its targets and where it was read from.
// places: where it runs, each <cluster>/<namespace> its Stages run in (the dashboard's own cluster when they name none)
// svcs: the services with a Stage in it, each opening its Stage page (the station's dialog lists them)
export type Rung = { id: string; name: string; source: string; prov: string; ups: string[]; envs: Target[]; ladders: string[]; places?: string[]; svcs?: string[] };
// held: the changes waiting at each step's gates now, by <from>><to>; unset when none waits
// gatesRead: the platform map and its gate blocks were read, so each gate's block is known (a plan of the map keeps them)
export type Ladder = { id: string; name: string; colour: number; path: string[]; gates: Record<string, Gate[]>; services: number; provenance: string; source: string; held?: Record<string, number>; gatesRead?: boolean };
// One change on the map: where it is (k: its environment, at: n inside it, c at the gate into it).
export type Tok = {
  id: string; svc: string; ver: string; st: 'moving' | 'running' | 'waiting' | 'held'; why: string; k: number; at: 'n' | 'c';
  from: string | null; lad: string; pi: number; prog?: { done: number; total: number }; you: boolean; key: string; href: string;
  pv: [string, string][]; ns: string; name: string;
  // on its own: how far along its ladder it goes with no person (-1: not even the first), and the next step up to ask
  reach: number; step: { id: string; label: string } | null;
  // what keeps that next Stage from the next level, said before any step is offered (the autonomy read's blockers)
  stops?: string[];
  // the drill that explains a hold a finding causes (a gate that reads one), opened by Why?
  drill?: string;
  // a held change that failed (an errored operation) draws ✕; any other hold draws ▲
  g?: 'err';
  // R11-03 (RC10): a Stage's own state (a freeze or a pause) drawn on the map as a held chip: a state of the step, never a
  // candidate, so no Waiting count, ladder count or decision list counts it (nowCounts)
  hold?: 'frozen' | 'paused';
};
// owner: who it is for (its declared owner team, else who signed it); canvas: a preview's way back to the canvas, '' for any other
export type Temp = { name: string; service: string; expires: string; expired: boolean; st: 'running' | 'expired'; owner: string; canvas: string };
// stage: the Stage page of a decision's service in the environment it moves into, when the environments read places it
export type NeedsYou = { key: string; title: string; ev: string; acts: [string, string][]; href: string; held: boolean; svc?: string; stage?: string };
const isPromote = (type?: string) => type === 'delivery.pacto.trianalab.io/promote';
export type DlvModel = {
  asOf: string; completeness: string; flat: boolean; rungs: Rung[]; ladders: Ladder[]; temp: Temp[]; toks: Tok[];
  // the environments the promoter proposes from what it found, not confirmed yet (none while its ladder records are unread)
  proposed: { name: string; source: string }[];
  // while no platform map is published: the platform map the installation settings' ladder seeds, the first one to publish
  seed: Record<string, unknown> | null;
  movingTotal: number; needs: NeedsYou[];
  // what the person asked for that somebody else decides (who asked never decides it): Waiting lists it
  asked: AskedRow[]; pacto: { namespace: string; hub: string; stages: { service: string; environment: string; version: string; verified: boolean }[] } | null;
  hidden: number; unreadable: string[];
  // the in-flight read's counts over every Stage the caller can read (the map draws only the changes it can place); null when unread
  counts: { moving: number; atGate: number; held: number; needYou: number } | null;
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
// the status tone of an outcome: ok verified, warn not verified, err failed or refused, unknown otherwise
export const outcomeTone = (o: Outcome): string => (o === 'verified' ? 'ok' : o === 'unverified' ? 'warn' : o === 'failed' || o === 'refused' ? 'err' : 'unknown');
export type HEntry = { _muted?: boolean; at: string; text: string; svc: string; env: string; outcome: Outcome; by: string; auto: boolean; ref: string; digest: string; cls: string; href: string; op?: string };

// The gate's short label: the words (check, impact, readiness 70, soak 2h, person, budget, waves), read from
// its rule; the budget's minimum and the number of waves stay in the rule the gate's dialog shows.
// The server's "(on N of M Stages)" suffix is a count of Stages, never the gate's own figure.
export function gateLabel(type: string, full: string): string {
  const rule = full.replace(/ \(on \d+ of \d+ Stages\)$/, '');
  // the minimum the Stages' contracts declare, or the range they span ("of 70 to 90, by Stage")
  if (type === 'readiness') { const m = rule.match(/(\d+)(?: to (\d+))?/); return m ? `readiness ${m[1]}${m[2] ? '–' + m[2] : ''}` : 'readiness'; }
  if (type === 'soak') { const m = rule.match(/(\d+)\s*(h|m|min)/i); return m ? `soak ${m[1]}${m[2][0].toLowerCase()}` : 'soak'; }
  return GATE_WORDS[type]?.short ?? type;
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
export function targetOf(r: Row, L: ClusterLabels = null, hub = ''): Target {
  const st: Target['st'] = r.heldUnknown ? 'unknown' : r.frozen || r.failed || r.paused ? 'held' : 'current';
  // one colon at most (R9-39): the hold says itself, never "held: frozen by ana: why"
  const why = r.frozen ? frozenWhy(r.frozenReason) : r.heldUnknown ? 'unknown: never counted as current' : r.failed ? 'its last change failed' : r.paused ? 'paused' : '';
  const pl = r.placement; const cl = r.cluster || hub; const labels = cl ? L?.get(cl) : undefined;
  return { name: cl || r.namespace, group: cl ? `cluster ${cl}` : `namespace ${r.namespace}`, st, why, ...(labels ? { labels } : {}), ...(pl ? { place: { provenance: pl.provenance, source: pl.source ?? '', evidence: pl.evidence ?? '', confirmedBy: pl.confirmedBy ?? '' } } : {}) };
}

export { envOrder, envOrderOf, byEnvOrder } from './envOrder.ts';

// The environment graph: every ladder's stations in order, then any environment no ladder passes through.
export function graphOf(env: Env, L: ClusterLabels = null, hub = ''): { rungs: Rung[]; ladders: Ladder[] } {
  const ladders: Ladder[] = (env.ladders ?? []).map((l) => ({
    id: l.id, name: l.name, colour: l.colour, path: l.stations ?? [], services: l.services, provenance: l.provenance, source: l.source, gatesRead: !!env.gateBlocksRead,
    gates: Object.fromEntries((l.segments ?? []).map((s) => [`${s.from}>${s.to}`, (s.gates ?? []).map((g) => ({ type: g.type, label: gateLabel(g.type, g.rule), state: g.state, rule: g.rule, stages: g.stages, ...(g.block ? { block: g.block } : {}), ...(typeof g.platform === 'boolean' ? { platform: g.platform } : {}) }))])),
    held: (env.moving ?? []).filter((m) => m.ladder === l.id && m.state === 'waiting').reduce<Record<string, number>>((o, m) => { const i = (l.stations ?? []).indexOf(m.environment); if (i > 0) { const k = `${l.stations![i - 1]}>${m.environment}`; o[k] = (o[k] ?? 0) + 1; } return o; }, {}),
  }));
  const order = envOrder(ladders, (env.environments ?? []).map((r) => r.environment));
  const rows = env.environments ?? [];
  const rungs = order.map((id): Rung => {
    const on = ladders.filter((l) => l.path.includes(id));
    const first = on[0];
    // one target per place, its worst state
    const byName = new Map<string, Target>();
    for (const r of rows.filter((x) => x.environment === id)) {
      const t = targetOf(r, L, hub); const o = byName.get(t.name);
      if (!o || ORDER.indexOf(t.st) < ORDER.indexOf(o.st)) byName.set(t.name, t);
    }
    return {
      id, name: id, source: first?.provenance ?? 'declared', prov: first?.source ?? 'declared by the Stages that run in it',
      ups: [...new Set(on.flatMap((l) => { const i = l.path.indexOf(id); return i > 0 ? [l.path[i - 1]] : []; }))],
      envs: [...byName.values()], ladders: on.map((l) => l.id),
      places: [...new Set(rows.filter((x) => x.environment === id).map((x) => `${x.cluster || hub || 'the cluster Pacto runs in'}/${x.namespace}`))].sort(),
      svcs: [...new Set(rows.filter((x) => x.environment === id && x.service).map((x) => x.service))].sort(),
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
export type IsoDlv = { ladder: Pick<Ladder, 'id' | 'name' | 'path' | 'gates'> | null; order?: string[]; rows: { env: string; cluster: string; held: boolean; hold?: RowHold['hold']; holdWhy?: string; unknown: boolean; ver: string; wait?: string; verified?: boolean }[]; from: 'stages' | 'targets'; why: string; rolling?: string[] };
export type Placed = { env: string; cluster: string; version: string };
// platform: the platform's one environment order (envOrderOf on the unscoped read); a read scoped to one service names
// only the ladders it follows, so its own order would put the rest last
// runWord: what runs in one environment, in one word set every view reads (unified audit round 1, U06, RC06): its
// compliance as a target reports it, else whether its Stage verified it, never "unknown" beside a header that says the
// Stage verified it, and never "verified" for a version no target reports
export function runWord(o: { comp: string; verified: boolean }): string {
  if (o.comp && o.comp !== 'Unknown') return complianceWord(o.comp);
  return o.verified ? 'verified by its Stage' : 'unknown';
}
// hub: the name of the cluster Pacto runs on, when read, which a Stage that names no cluster runs on
export function isoDlv(env: Env | null, service: string, targets: Placed[] = [], platform?: string[], hub = ''): IsoDlv {
  const ladders = env ? graphOf(env).ladders : [];
  const order = platform ?? envOrderOf(env);
  const ladderOf = (rows: IsoDlv['rows']) => ladders.find((l) => rows.some((r) => l.path.includes(r.env))) ?? null;
  const rolling = [...new Set((env?.moving ?? []).filter((m) => m.service === service && m.state !== 'waiting').map((m) => m.environment))];
  // cold test 17 C9: a data operation that waits (a restore) has its own slot (the ladder's waits), never the release gate's
  const rows = (env?.environments ?? []).filter((r) => r.service === service).map((r) => { const rel = r.held > 0 && heldIsRelease(r); return { env: r.environment, cluster: r.cluster || hub || 'the cluster Pacto runs in', held: r.failed || r.frozen || rel, hold: r.frozen ? 'frozen' as const : r.failed ? 'failed' as const : rel ? 'decision' as const : '' as const, holdWhy: r.frozen ? frozenWhy(r.frozenReason) : '', unknown: !!r.heldUnknown, ver: r.version ?? '', wait: rel ? waitSubject(r) : '', verified: !!r.verified }; });
  if (rows.length) { const lad = ladderOf(rows); return { ladder: lad && { id: lad.id, name: lad.name, path: lad.path, gates: lad.gates }, rows, order, from: 'stages', why: '', rolling }; }
  const seen = new Set<string>();
  const placed = targets.filter((t) => t.env && !seen.has(t.env + '|' + t.cluster) && !!seen.add(t.env + '|' + t.cluster)).map((t) => ({ env: t.env, cluster: t.cluster, held: false, unknown: false, ver: t.version }));
  const lad = ladderOf(placed);
  return { ladder: lad && { id: lad.id, name: lad.name, path: lad.path, gates: {} }, rows: placed, order, from: 'targets', rolling,
    why: env ? `No Stage delivers ${service}, so these are the environments its targets report.` : `Pacto reads no Stage of ${service} here, so these are the environments its targets report.` };
}

const TOK_ST: Record<string, Tok['st']> = { moving: 'moving', verifying: 'running', waiting: 'waiting' };
const opKey = (ns: string, name: string) => `${ns}/${name}`;

// The changes on the map: one token per moving change, at the gate into its environment while it waits or moves along
// the step, inside it while it verifies. A change waiting for this person carries "needs you".
export const LEVELS = ['observe', 'advise', 'auto-nonbreaking', 'autonomous'];
// an autonomy level in words, never the enum
const LEVEL_W: Record<string, string> = { observe: 'observe only', advise: 'advice only', 'auto-nonbreaking': 'on its own for non-breaking changes', autonomous: 'on its own' };
export const levelWords = (l: string) => LEVEL_W[l] ?? l;
// what a Stage does at a level, as a sentence's verb (unified audit round 1, U47): "payments in prod promotes on its own",
// never "goes to on its own"
const DOES_W: Record<string, string> = { observe: 'only observes', advise: 'only advises', 'auto-nonbreaking': 'promotes non-breaking changes on its own', autonomous: 'promotes on its own' };
const doesWords = (l: string) => DOES_W[l] ?? `moves to ${levelWords(l)}`;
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
  return { reach, step: { id: `raise:${r.namespace}/${r.stage}:${to}`, label: LEVELS.indexOf(to) >= 2 ? `Ask to promote into ${next} automatically` : `Ask for ${levelWords(to)} in ${next}` } };
}

export function toksOf(moving: Moving[], rungs: Rung[], ladders: Ladder[], mine: Set<string>, rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return moving.filter((m) => idx.has(m.environment)).map((m) => {
    const lad = ladders.find((l) => l.id === m.ladder) ?? ladders.find((l) => l.path.includes(m.environment));
    const pi = lad ? lad.path.indexOf(m.environment) : -1;
    const from = m.from || (lad && pi > 0 ? lad.path[pi - 1] : null);
    const st = TOK_ST[m.state] ?? 'moving';
    const key = opKey(m.namespace, m.name);
    const pv: [string, string][] = [['Stage', m.stage], ['Environment', m.environment]];
    if (from) pv.push(['From', from]);
    if (m.progress) pv.push(['Verify gates', `${m.progress.done} of ${m.progress.total} passed`]);
    // a waiting change names its state on the chip; the server's question is a fact
    if (st === 'waiting' && m.reason) pv.push(['Asks', m.reason]);
    return {
      id: `${m.service}@${m.version || m.name}`, svc: m.service, ver: m.version ?? '', st, why: st === 'waiting' ? `waits for ${mine.has(key) ? 'you' : 'a person'} at the gate` : m.reason || (st === 'running' ? 'verifying' : `promoting to ${m.environment}`),
      k: idx.get(m.environment)!, at: st === 'running' || !from ? 'n' : 'c', from, lad: lad?.id ?? '', pi, prog: m.progress ? { done: m.progress.done, total: m.progress.total } : undefined,
      you: mine.has(key), key, href: decisionHref(m.namespace, m.name), pv, ns: m.namespace, name: m.name,
      ...(lad ? reachOf(m.service, lad.path, rows, proposals) : { reach: -1, step: null }),
    };
  });
}

// The environment a held change moves into: where the environments read places it (an inbox item's to is the artifact
// digest, never a place), else its namespace.
const envAt = new Map<string, string>();
// the namespace of every change the map read, by operation name: a decision page still finds it once it concluded
export const nsOf = new Map<string, string>();
export const envOfHeld = (h: Pick<Held, 'namespace' | 'name'>) => envAt.get(opKey(h.namespace, h.name)) || h.namespace;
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
    const env = envOfHeld(h), op = h.type.split('/').pop() ?? '', teams = (h.owners ?? []).map((o) => o.replace(/^team-/, ''));
    return { key: opKey(h.namespace, h.name), href: decisionHref(h.namespace, h.name),
      title: isPromote(h.type) ? needTitle(h, env) : `${op.charAt(0).toUpperCase()}${op.slice(1)} of ${h.service || h.stage} in ${env}`,
      why: `Waits for someone else${teams.length ? ` in ${teamsSaid(teams, ' or ')}` : ''} to approve it` };
  });
}
export function needsOf(held: Held[]): NeedsYou[] {
  return held.filter((h) => !h.readOnly).map((h, i) => [h, i] as const).sort(([a, i], [b, j]) => needRank(a) - needRank(b) || i - j).map(([h]) => ({
    key: opKey(h.namespace, h.name),
    title: needTitle(h, envOfHeld(h)),
    ev: [h.question, h.reason].filter(Boolean).join(' ') || 'waits for your decision', held: false, href: decisionHref(h.namespace, h.name), svc: h.service,
    stage: h.service && envAt.has(opKey(h.namespace, h.name)) ? `#/stages/${encodeURIComponent(h.service)}/${encodeURIComponent(envAt.get(opKey(h.namespace, h.name))!)}` : '',
    acts: [[`approve:${opKey(h.namespace, h.name)}`, 'Approve'], ...(isRaise(h.type) ? [] : [[`hold:${opKey(h.namespace, h.name)}`, 'Reject'] as [string, string]])],
  }));
}

// A change the promoter holds (an errored operation whose Stage stays frozen): nobody approves past it, so its Needs-you line
// offers who breaks and the cause, never Approve, and the map draws it as a held chip.
const shortCause = (r: string) => { const m = r.match(/readiness (\d+)/); return m ? `readiness ${m[1]}` : /break/i.test(r) ? 'breaks consumers' : /rolled back/i.test(r) ? 'rolled back' : 'it failed'; };
export function heldOf(errored: Held[]): NeedsYou[] {
  return errored.filter((h) => !h.readOnly).map((h) => ({
    key: opKey(h.namespace, h.name), title: `${h.service || h.stage}${h.toVersion ? ' ' + h.toVersion : ''}: failed, ${shortCause(h.reason || '')}`,
    ev: h.reason || 'its operation errored and the Stage stays frozen', held: true, href: decisionHref(h.namespace, h.name), svc: h.service, acts: [],
  }));
}
// A held chip says why first and keeps its autonomy track and next step up, as a moving one does.
export function heldToks(errored: Held[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return errored.flatMap((h): Tok[] => {
    const env = envOfHeld(h); const k = idx.get(env); if (k == null) return [];
    const lad = ladders.find((l) => l.path.includes(env)); const pi = lad ? lad.path.indexOf(env) : -1;
    return [{ id: `${h.service || h.stage}@${h.toVersion || h.name}`, svc: h.service || h.stage, ver: h.toVersion ?? '', st: 'held', g: 'err', why: `failed: ${h.reason || 'its operation errored'}`, k, at: 'n', from: null, lad: lad?.id ?? '', pi,
      you: false, key: opKey(h.namespace, h.name), href: decisionHref(h.namespace, h.name), pv: [['Why', h.reason || 'its operation errored, so the Stage stays frozen'], ['Stage', h.stage], ['Environment', env]], ns: h.namespace, name: h.name,
      ...(lad && h.service ? reachOf(h.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// A frozen Stage of the caller's services holds whatever comes next (the inbox's frozen list): a held line in Needs you
// that opens the Stage (why it is frozen and who froze it), and a held chip on the map.
export function frozenOf(frozen: Row[]): NeedsYou[] {
  return frozen.map((r) => ({
    key: `frozen:${r.namespace}/${r.stage}`, title: `${r.service}${r.version ? ' ' + r.version : ''}: frozen in ${r.environment}`,
    ev: frozenWhy(r.frozenReason), held: true, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, svc: r.service, acts: [],
  }));
}
// holdWhy (round 3 W10, W14): a Stage's frozen or paused reason in words, one rule for every surface. The promoter writes
// '<operation>: frozen: <reason>' (pkg/delivery lifecycle.go); the operation's generated name reads as the operation
// ('Freeze of payments'), an empty reason says none was given, and a reason a person wrote stays as written
export function holdWhy(raw: string | null | undefined, word: 'frozen' | 'paused' = 'frozen'): string {
  const t = (raw ?? '').trim();
  if (!t) return `${word}, no reason given`;
  // R6-05 (RC10): a freeze names the person who asked for it ("<op>: frozen by <person>: why"): the person is the actor
  const m = t.match(/^([a-z0-9][a-z0-9.-]*-\d+(?:-[a-z-]+)?):\s*(?:(?:frozen|paused)(?: by ([^:\s]+))?:?\s*)?(.*)$/);
  if (!m) return /^(frozen|paused)\b/i.test(t) ? t : `${word}: ${t}`;
  const op = operationName(m[1]), who = m[2], why = m[3].trim();
  return `${word} by ${who || (op === m[1] ? 'an operation' : op)}${why ? `: ${why}` : ', no reason given'}`;
}
const frozenWhy = (why?: string) => holdWhy(why, 'frozen');
export function frozenToks(frozen: Row[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return frozen.flatMap((r): Tok[] => {
    const k = idx.get(r.environment); if (k == null) return [];
    const lad = ladders.find((l) => l.path.includes(r.environment));
    return [{ id: `${r.service}@${r.version || r.stage}`, svc: r.service, ver: r.version ?? '', st: 'held', hold: 'frozen', why: frozenWhy(r.frozenReason), k, at: 'n', from: null, lad: lad?.id ?? '', pi: lad ? lad.path.indexOf(r.environment) : -1,
      you: false, key: `frozen:${r.namespace}/${r.stage}`, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, pv: [['Why', `${frozenWhy(r.frozenReason)}; nothing promotes into it until it is unfrozen`], ['Stage', r.stage], ['Environment', r.environment]], ns: r.namespace, name: r.stage,
      ...(lad ? reachOf(r.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// A Stage whose promoter is down or degraded (the board row's paused, from the promoter heartbeat or the DeliveryPaused it
// reported): a held chip on the map that says why first, and that what it shows is Unknown, never counted as passed
// ("paused: promoter not seen").
const mins = (at?: string) => { const t = at ? Date.parse(at) : NaN; return Number.isNaN(t) ? '' : ` for ${Math.max(1, Math.round((Date.now() - t) / 6e4))} minutes (as of ${localTime(t)})`; };
export function pausedToks(rows: Row[], rungs: Rung[], ladders: Ladder[], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return rows.flatMap((r): Tok[] => {
    const p = r.paused; const k = idx.get(r.environment); if (!p || k == null) return [];
    const lad = ladders.find((l) => l.path.includes(r.environment));
    const why = p.reason === 'PromoterNotSeen' ? `paused: Pacto in ${r.cluster || 'its cluster'} has not reported${mins(p.asOf)}` : holdWhy(p.message, 'paused');
    return [{ id: `${r.service}@${r.version || r.stage}`, svc: r.service, ver: r.version ?? '', st: 'held', hold: 'paused', why, k, at: 'n', from: null, lad: lad?.id ?? '', pi: lad ? lad.path.indexOf(r.environment) : -1,
      you: false, key: `paused:${r.namespace}/${r.stage}`, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, pv: [['Why', `${p.message}; nothing is applied until Pacto in ${r.cluster || 'its cluster'} reports again`], ['Unknown', 'never counted as passed'], ...(r.frozen ? [['Frozen', frozenWhy(r.frozenReason)] as [string, string]] : []), ['Stage', r.stage], ['Environment', r.environment]], ns: r.namespace, name: r.stage,
      ...(lad ? reachOf(r.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// A Stage whose newest candidate the promoter's plan refuses (the progress read's PlanRejected: a readiness below the
// minimum, a version rule): the change waits there until its cause is fixed, so the map draws it held, with why, the impact
// the plan read and the fix.
export type Blocked = { row: Row; p: DeliveryProgress };
export function blockedToks(blocked: Blocked[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, Proposal>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return blocked.flatMap(({ row: r, p }): Tok[] => {
    const why = p.reasons?.find((x) => x.code === 'PlanRejected'); const k = idx.get(r.environment); if (!why || k == null) return [];
    const lad = ladders.find((l) => l.path.includes(r.environment)); const pi = lad ? lad.path.indexOf(r.environment) : -1;
    const v = p.plan?.verdicts?.find((x) => x.result === 'Fail'); const imp = p.plan?.verdicts?.find((x) => x.gate === 'pacto.impact');
    const ver = r.candidateVersion || (p.candidate ? p.versions?.[p.candidate] : '') || '';
    const dim = gateDim(v?.gate ?? '');
    const cause = v?.gate === 'pacto.readiness' && v.citation?.score ? `readiness ${v.citation.score} below ${v.citation.minScore}` : (v?.message || why.message);
    return [{ id: `${r.service}@${ver || r.stage}:blocked`, svc: r.service, ver, st: 'held', why: `waits: ${cause}`, k, at: 'n', from: null, lad: lad?.id ?? '', pi,
      you: false, key: `blocked:${r.namespace}/${r.stage}`, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, ...(dim ? { drill: `checks:${r.service}:${dim}` } : {}),
      pv: [['Why', v?.message || why.message], ['Impact', imp ? `${imp.result === 'Pass' ? '✓' : '?'} ${imp.message}` : 'not read: the plan judged no impact'], ['Fix', v?.gate === 'pacto.readiness' ? `finish the readiness claims${v.citation?.missing ? ` (${v.citation.missing})` : ''}, then it promotes` : why.fix || 'fix the cause, then it promotes']], ns: r.namespace, name: r.stage,
      ...(lad ? reachOf(r.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// One per temporary environment: several services can run in the same one (a shared preview), so a name is listed once,
// with its earliest declared end.
export function tempOf(env: Env): Temp[] {
  const all = (env.temporary ?? []).map((t) => ({ name: t.name, service: t.service, expires: t.expires ?? '', expired: !!t.expired, st: (t.expired ? 'expired' : 'running') as Temp['st'],
    owner: t.owner ?? '', canvas: t.name.startsWith('preview-') ? canvasHref(t.name, t.service, t.from) : '' })).sort((a, b) => a.expires.localeCompare(b.expires));
  return all.filter((t, i) => all.findIndex((x) => x.name === t.name) === i);
}

// The installation ladder's proposal: one signed confirmation adds the inferred environments.
// Offered only to a person the apiserver allows to confirm it; the confirmation is signed by whoever runs its command.
export function ladderNeed(l: DeliveryInbox['ladder'] | undefined): NeedsYou | null {
  if (!l?.canConfirm || !l.proposal?.length || l.unread) return null;
  const names = l.proposal.map((r) => r.name).join(', ');
  return { key: `ladder:${l.proposalDigest}`, title: `${names}: a new environment to add`, ev: `Proposed from ${l.proposal.map((r) => r.source).join('; ')}. One signed confirmation adds it.`, acts: [[`ladder:${l.proposalDigest}`, 'Approve']], href: ladderHrefOf(l), held: false };
}
let ladderProposal: DeliveryInbox['ladder'] | undefined;

// A change waiting for a person previews what the decision rests on first: who it touches
// (Impact), the readiness gate on its step and who it waits for; the Stage and environment follow.
const GST: Record<string, string> = { clear: 'passed', holding: 'holding', unknown: 'unknown' };
export function withAsk(toks: Tok[], held: Held[], ladders: Ladder[]): Tok[] {
  return toks.map((t) => {
    if (t.st !== 'waiting') return t;
    const h = held.find((x) => opKey(x.namespace, x.name) === t.key);
    const l = ladders.find((x) => x.id === t.lad); const rd = t.from && l ? (l.gates[`${t.from}>${l.path[t.pi]}`] ?? []).find((g) => g.type === 'readiness') : undefined;
    const ask: [string, string][] = [
      ['Consumers', consumerWords(isRaise(h?.type), h ? consumersOf(h.service ?? '', h.consumers) : null).fact],
      ['Readiness', rd ? `${GST[rd.state] ?? rd.state}: ${rd.label}` : 'no readiness gate on this step'],
      ['Waiting for', h ? (h.owners?.length ? `a person in ${h.owners.join(', ')}` : 'a person') : 'a person'],
    ];
    return { ...t, pv: [...ask, ...t.pv] };
  });
}
export function modelOf(env: Env, inbox: DeliveryInbox | null, more: { inflight?: DeliveryInflight | null; autonomy?: DeliveryAutonomy | null; clusters?: ClusterJoinList | null; decl?: string; blocked?: Blocked[]; all?: Row[] } = {}): DlvModel {
  const proposals = more.autonomy ? new Map((more.autonomy.stages ?? []).filter((s) => s.proposal?.level || s.proposal?.blockers?.length).map((s) => [`${s.namespace}/${s.stage}`, { level: s.proposal!.level ?? '', stops: (s.proposal!.blockers ?? []).map((b) => b.message || `${b.subject}: ${b.kind.replaceAll('-', ' ')}`) }])) : undefined;
  const fl = more.inflight;
  const { rungs, ladders } = graphOf(env, clusterLabels(more.clusters ?? null), more.clusters?.hub?.name ?? '');
  for (const m of env.moving ?? []) { envAt.set(opKey(m.namespace, m.name), m.environment); nsOf.set(m.name, m.namespace); }
  const mine = new Set(needsOf(inbox?.held ?? []).map((n) => n.key));
  ladderProposal = inbox?.ladder ?? undefined;
  const lad = ladderNeed(inbox?.ladder);
  const needs = [...needsOf(inbox?.held ?? []), ...(lad ? [lad] : []), ...heldOf(inbox?.errored ?? []), ...frozenOf(inbox?.frozen ?? [])];
  return {
    asOf: env.asOf, completeness: env.completeness, flat: !ladders.length, rungs, ladders, temp: tempOf(env),
    proposed: inbox?.ladder && !inbox.ladder.unread ? (inbox.ladder.proposal ?? []).map((r) => ({ name: r.name, source: r.source })) : [],
    seed: env.ladderSeed ?? null,
    toks: [...withAsk(toksOf(env.moving ?? [], rungs, ladders, mine, env.environments ?? [], proposals), inbox?.held ?? [], ladders), ...heldToks(inbox?.errored ?? [], rungs, ladders, env.environments ?? [], proposals), ...pausedToks(more.all ?? env.environments ?? [], rungs, ladders, proposals), ...frozenToks((inbox?.frozen ?? []).filter((r) => !r.paused && !(more.all ?? env.environments)?.some((x) => x.paused && x.namespace === r.namespace && x.stage === r.stage)), rungs, ladders, env.environments ?? [], proposals), ...blockedToks(more.blocked ?? [], rungs, ladders, env.environments ?? [], proposals)], movingTotal: env.movingTotal ?? 0, needs,
    pacto: env.pacto?.stages?.length ? { namespace: env.pacto.namespace, hub: env.pacto.hub ?? '', stages: env.pacto.stages.map((r) => ({ service: r.service, environment: r.environment, version: r.version ?? '', verified: r.verified })) } : null,
    hidden: env.hiddenClusters ?? 0, unreadable: env.unreadable ?? [], asked: askedOf(inbox?.asked ?? []),
    counts: fl ? { moving: fl.moving, atGate: fl.atGate, held: fl.held, needYou: fl.needYou } : null, decl: more.decl ?? '',
  };
}

// The Pacto itself fold's line: the hub when
// a member cluster joined this one, the services and the one version they all run, applied once
// every Stage verified it.
export function pactoLine(p: NonNullable<DlvModel['pacto']>): string {
  const svcs = new Set(p.stages.map((s) => s.service)).size, vers = [...new Set(p.stages.map((s) => s.version || '?'))];
  const ver = vers.length > 1 ? plural(vers.length, 'version') : vers[0] === '?' ? 'version unknown' : `${vers[0]} ${p.stages.every((s) => s.verified) ? 'applied' : 'not verified yet'}`;
  return `Pacto itself${p.hub ? `, on hub ${p.hub}` : ''} · ${plural(svcs, 'service')}, ${ver}`;
}

// The artifact's pull reference, as Copy copies it: '' unless the repository and digest are known, the tag only
// when the version is.
export const pullRef = (repo: string, ver: string, digest: string): string => (repo && digest ? `oci://${repo}${ver ? `:${ver}` : ''}@${digest}` : '');

// History newest first: every Stage's records, each named by its service, the version it moved to and the environment.
export function historyOf(h: DeliveryHistory): HEntry[] {
  const out: HEntry[] = [];
  for (const sh of h.histories ?? []) for (const e of sh.entries ?? []) {
    const svc = sh.stage?.service?.name || sh.stage?.name || '';
    const env = sh.stage?.environment || '';
    const ver = (e.to && h.versions?.[e.to]) || '';
    const repo = (e.to && h.repositories?.[e.to]) || '';
    // an autonomy change moves a level, not a digest: there is no reference to copy
    const dg = /^sha256:/.test(e.to || '') ? e.to! : '';
    const outcome = outcomeOf(e);
    out.push({
      at: localStamp(e.finished || e.applied || e.since || ''), text: `${svc}${ver ? ' ' + ver : ''} → ${env}`, svc, env, outcome,
      by: e.actor || '', auto: e.actorClass === 'controller', ref: pullRef(repo, ver, dg), digest: dg, op: e.operation || '', cls: outcomeTone(outcome) === 'err' ? 'h-err' : outcome === 'unverified' ? 'h-warn' : '',
      href: `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(env)}`,
    });
  }
  return out.sort((a, b) => b.at.localeCompare(a.at));
}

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
  // Stage is drawn wherever it is, and a production Stage whose newest candidate waits is read for why (the progress read
  // plans each one)
  // ponytail: the first page of each (25 services) and 12 progress reads; page them if a fleet holds more at once. A
  // progress read is cached per Stage, so the scoped and the whole model of one page never ask one Stage twice
  const [pausedR, prodR] = await Promise.all([settle(DLV_PART.paused, api.deliveryEnvironments({ ...sq, state: 'paused' }), missing), settle(DLV_PART.prod, api.deliveryEnvironments({ ...sq, tier: 'prod' }), missing)]);
  const seen = new Set((env.environments ?? []).map((r) => `${r.cluster ?? ''}/${r.namespace}/${r.stage}`));
  const extra = [...(pausedR?.environments ?? []), ...(prodR?.environments ?? [])].filter((r) => { const k = `${r.cluster ?? ''}/${r.namespace}/${r.stage}`; return !seen.has(k) && (seen.add(k), true); });
  const all = [...(env.environments ?? []), ...extra];
  const waiting = all.filter((r) => r.candidate && r.candidate !== r.pointer && !r.paused && !r.frozen && /prod/i.test(r.environment)).slice(0, 12);
  const blocked = (await Promise.all(waiting.map((r) => cached(`dlv:progress:${r.cluster ?? ''}/${r.namespace}/${r.stage}`, () => api.deliveryProgress(r.namespace, r.stage, r.cluster || undefined)).then((p) => ({ row: r, p }), () => null)))).filter((b): b is Blocked => !!b && !!b.p.reasons?.some((x) => x.code === 'PlanRejected'));
  return { env, inbox, inflight, autonomy, clusters, decl, blocked, all, drafts, missing, complete: !missing.length };
}); };
// the parts of Delivery's read, as a notice names them
export const DLV_PART = { inbox: 'the decisions waiting for a person', inflight: 'the changes on their way', autonomy: 'who may move changes on their own', clusters: 'the clusters', paused: 'the paused Stages', prod: 'the production Stages' } as const;
export const readModel = async (scoped = false) => {
  const { env, inbox, inflight, autonomy, clusters, decl, blocked, all, drafts, missing } = await readRaw(scoped ? scopeQuery() : {});
  setHeld(inbox?.held ?? []);
  lastRows = all;
  // the pending agent drafts follow the decisions: each waits for a person to review and sign it
  const m = modelOf(env, inbox, { inflight, autonomy, clusters, decl, blocked, all });
  last = needsYou({ ...m, needs: [...m.needs, ...draftNeeds(drafts)], asked: [...m.asked, ...draftAsked(drafts, session.data?.user ?? '')] });
  leftBoard(last, all);
  return { model: last, inbox, env, missing };
};

// ── the undo window: a decision confirmed here says it is on its way and never shows as done before the server stored
// it (cold test 11 C1): its row stays in Needs you without its buttons, its change stays where it is, every count stays
// and each says the decision sends when the Undo window closes. Once written, the server's answer replaces it (settled):
// a change that still waits (another team answers too) says so, and a write that fails says it failed.
export type PendingDecision = { key: string; verb: string; text: string; svc: string; env: string; at: string };
const decided = new Map<string, PendingDecision>();
// dlvDone: what the reader decided on a change inside the window ('approved', 'held', 'withdrawn' or '')
export const dlvDone = (key: string): string => ({ approve: 'approved', accept: 'approved', hold: 'rejected', withdraw: 'withdrawn' } as Record<string, string>)[decided.get(key)?.verb ?? ''] ?? '';
// the change the reader just decided on, once: the map hands it focus after it redraws
let focusKey: string | null = null;
export const takeFocus = () => { const k = focusKey; focusKey = null; return k; };
// lmRefresh: the reader's own action redraws at once, wherever they read (never behind the updates bar)
const lmRefresh = () => { live.tick++; };
function decide(p: { verb: string; ns: string; name: string }) {
  const key = opKey(p.ns, p.name); const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  const what = h ? `${h.service}${h.toVersion ? ' ' + h.toVersion : ''}` : p.name; const to = h ? envOfHeld(h) : '';
  const text = p.verb === 'hold' ? `You rejected ${what}${to ? ' for ' + to : ''}` : p.verb === 'withdraw' ? `You withdrew ${what}${to ? ' to ' + to : ''}` : `You ${p.verb === 'accept' ? 'accepted the unknown of' : 'approved'} ${what}${to ? ' to ' + to : ''}`;
  // R8-08 (RC50): no count moves inside the Undo window: the to-do leaves the counts once the decision is written (done)
  focusKey = key;
  if (p.verb === 'approve' || p.verb === 'accept') watched.set(key, { what, svc: h?.service ?? '', ver: h?.toVersion ?? '', env: to, ns: p.ns, name: p.name });
  decided.set(key, { key, verb: p.verb, text, svc: h?.service ?? '', env: to, at: localStamp(new Date().toISOString()) });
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
    const next = held.find((h) => h.service === w.svc && opKey(h.namespace, h.name) !== k);
    const yours = next && M.needs.some((n) => n.key === opKey(next.namespace, next.name));
    const then = next ? `; ${envOfHeld(next) || 'the next step'} waits for ${yours ? 'your approval' : 'a person to approve it'}` : '';
    const note = runs ? `${w.what} now runs in ${w.env}${then}.` : `${w.what} no longer waits for ${w.env}: its record says how it ended.`;
    // nobody asked for this notice: it joins a toast still showing (the decision's signed receipt) instead of replacing it
    say(toastLive() && !ui.act ? `${ui.toast} ${note}` : note, { href: decisionHref(w.ns, w.name), ms: 8000 });
  }
}
// once written (or refused), the server's answer replaces the window's: forget the cache and read again
function settled(key: string) { decided.delete(key); unmarkSending(key); forget(); void loadInbox(); lmRefresh(); }
// needsYou(): what waits for this person, each decision they made inside the undo window marked as on its way: the
// change stays where the server has it, and its row stays without buttons, so no count moves before the server stored it.
export function needsYou(M: DlvModel): DlvModel {
  if (!decided.size) return M;
  const toks = M.toks.map((t): Tok => { const d = decided.get(t.key); return d ? { ...t, why: sendingSaid(d.verb), you: false } : t; });
  return { ...M, needs: M.needs.map((n) => { const d = decided.get(n.key); return d ? { ...n, acts: [], ev: sendingSaid(d.verb) } : n; }), toks };
}
// the model the map last drew, for the suite's orgLadder and lmModel hooks (hooks.ts); null before Delivery first reads
let last: DlvModel | null = null;
// every Stage row the model read, so the one gate evaluator reads a Stage's error budget wherever it is asked from
let lastRows: DeliveryEnvironments['environments'] = [];
const leftOf = (ns: string, stage: string) => lastRows?.find((r) => r.namespace === ns && r.stage === stage)?.errorBudget?.remaining;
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
export type DecisionM = {
  ns: string; name: string; title: string; svc: string; ver: string; env: string; stage: string; asOf: string;
  // the Stage page of the service in that environment; '' when the read names neither
  stageHref?: string;
  // waits: why it waits, in one sentence ('Waiting for you because prod needs a person from team payments-leads to
  // approve'); '' once it no longer waits
  st: 'waiting' | 'done' | 'failed' | 'moving'; status: string; why: string; waits?: string; where: Station[]; plan: string[]; impact: string;
  // asked: who approves a change this reader may not decide, from the approval rule (approvalRule.ts), for its Approvers line
  asked?: { teams: string[]; line: string; me: string };
  facts: [string, string][]; checks?: Check[]; count?: CheckCount; whyYou: string; refusal: string; acts: [string, string][]; withdraw: string; withdrawn: boolean; op: NonNullable<DeliveryOperation['operation']> | null;
  // the page's own Code view and command when it reads no Operation (the installation ladder's proposal)
  code?: CodeSpec; cmd?: string;
  // the change page that reads who breaks (fleet-impact), when the plan names the versions it moves between
  breaks: string;
  // the attempts Pacto refused on this change since it was asked (an agent's approval, #600 M15r); null when the Audit
  // log does not answer (unknown, never none); absent before it is read
  refused?: Refused[] | null;
  // a done step's handover to the next one (handoverOf); absent while it waits or when nothing waits after it
  next?: { text: string; href: string; label?: string } | null;
  // a promotion's operation, what its one change summary reads (cold test 16 C2), before and after Approve alike
  move?: import('../attention.svelte.ts').Move;
};
export type Refused = { who: string; at: string; code: string };
const RESULT: Record<string, string> = { Pass: '✓ passed', Fail: '✕ failed', Unknown: '? unknown' };


// Who calls the service a decision moves, as every fact, impact and count of it says it (cold test 5 C6): the consumers
// the decision names, else the services the fleet sees calling it (callersOf), so the confirm step never says none while
// a service calls it. null: neither read answered.
export async function fleetCallers(svc: string): Promise<string[] | null> {
  const { loadIso, callersOf } = await import('./entity.ts');
  const m = await loadIso(svc).catch(() => null);
  const c = m ? callersOf(m).map((x) => x.name) : null;
  callersSeen.set(svc, c);
  return c;
}
// the fleet's callers of each service read so far, so every surface (the board's popover, the decision, its confirm step)
// counts a change's consumers by the one rule (cold test 11 C6: the popover said none while the dialog said 1)
const callersSeen = new Map<string, string[] | null>();
// consumersOf: who calls the service a change moves: the consumers it names, else the fleet's callers; undefined while
// they are read (the surface redraws once they are)
export function consumersOf(svc: string, named?: string[] | null): string[] | null | undefined {
  if (named?.length) return named;
  if (!callersSeen.has(svc)) { callersSeen.set(svc, undefined as never); void fleetCallers(svc).then(() => lmRefresh(), () => {}); return undefined; }
  return callersSeen.get(svc);
}
export function consumerWords(raise: boolean, c: string[] | null | undefined): { fact: string; impact: string } {
  if (raise) return { fact: 'none change: this raises autonomy only', impact: '' };
  if (c === undefined) return { fact: 'Pacto is reading who calls it', impact: 'Pacto is reading which services call it.' };
  if (!c) return { fact: 'unknown: Pacto could not read who calls it', impact: 'Pacto could not read which services call it.' };
  return c.length ? { fact: c.join(', '), impact: `${plural(c.length, 'service calls', 'services call')} it: ${c.join(', ')}.` } : { fact: 'no service calls it', impact: 'No service calls it.' };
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
export type StageTarget = { label: string; sub: string; tone: string; ns: string; stage: string; level: string; up: string; down: string };
// one line of a Stage's history: rollback is true on the change that put ver back (the version it rolled back to)
export type Promo = { _muted?: boolean; ver: string; rollback: boolean; outcome: Outcome; by: string; date: string; rec: string };
// The Stage route check (unified audit round 2, V13, RC11): a Stage exists when Pacto read it, when it has a recorded
// promotion, or when the service's delivery places it at that environment (a row there or a step of its ladder). An
// address naming an environment the service never reaches (#/stages/payments/nowhere) is not found, never a full Stage
// with operations. The Stage page and every surface that offers a Stage operation read this one check.
export function stageExists(S: Pick<StageM, 'found' | 'hist' | 'env'>, svc: { dlv?: { rows: { env: string }[]; ladder?: { path: string[] } | null } | null } | null): boolean {
  return !!S.found || S.hist.length > 0 || !!svc?.dlv?.rows.some((r) => r.env === S.env) || !!svc?.dlv?.ladder?.path.includes(S.env);
}
export type StageM = {
  svc: string; env: string; asOf: string; completeness: string; running: string; tone: string; headline: string;
  // frozen: a person froze the Stage (nothing promotes into it until Unfreeze); null when Pacto reads no Stage
  frozen: boolean | null;
  // frozenWhy: the freeze's reason as the Stage records it (holdWhy words it), empty when it is not frozen
  frozenWhy: string;
  // paused: why the Stage's promoter reports it paused (it cannot see the applier or the registry, so nothing applies);
  // '' when it is not (round 3 W14/W21, RC10: every hold carries its reason and what releases it)
  paused?: string;
  from: { label: string; sub: string; href?: string } | null; targets: StageTarget[]; hist: Promo[]; found: boolean;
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
const WAVE_ST: Record<string, string> = { verified: '✓ verified', failed: '✕ failed', pending: '⧗ pending' };
export const wavesText = (w: PlanWaves) => `wave ${w.current} of ${(w.waves ?? []).length}: ` + (w.waves ?? []).map((x) => `${x.number} ${WAVE_ST[x.state] ?? x.state} (${plural((x.stages ?? []).length, 'Stage')})`).join(', ');
export const budgetText = (b: Budget) => b.completeness === 'complete' && b.remaining != null
  ? `${b.remaining < 0 ? `overspent by ${-b.remaining}%` : `${b.remaining}% left`}, observed by ${b.source || b.sourceType || 'a source'} at ${localStamp(b.asOf)}`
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
  // and its own check reads as Who approves, never a new "Autonomy gate"
  const row = lastRows?.find((r) => r.namespace === p.ns && r.stage === p.stage);
  const step = row?.service && row.environment ? `${row.service} into ${row.environment}` : p.stage;
  const gateSaid = (g: string) => (/autonomy/i.test(g) ? 'Who approves' : `${cap(gateWords(g))} gate`);
  return { refused: refusedTo || undefined, title: `Ask that ${step} ${doesWords(p.level)}`, plan: pl.next?.length ? pl.next : [`Predicted: ${pl.predicted}`], impact: pl.floor?.consumers?.length ? `${plural(pl.floor.consumers.length, 'consumer')} ${pl.floor.consumers.length === 1 ? 'limits' : 'limit'} how far it may go on its own: ${pl.floor.consumers.join(', ')}.` : 'No consumer limits how far it may go on its own.', why: pl.question || 'Anyone who may create an operation in this namespace can request it; the cluster API decides.', signed: true, done: `Asked that ${step} ${doesWords(p.level)}`, facts: [...(pl.verdicts ?? []).map((v) => [gateSaid(v.gate), `${RESULT[v.result] ?? v.result}${v.message ? ': ' + humanText(v.message) : ''}`] as [string, string]), ...waveFacts(pl)] };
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
// gates: the gates on the step it moves along, as its decision page read them (stepGatesOf)
type Pending = Pick<Held, 'namespace' | 'name' | 'service' | 'stage'> & Partial<Pick<Held, 'toVersion' | 'fromVersion' | 'to' | 'from' | 'question' | 'reason' | 'consumers' | 'owners' | 'type' | 'actor'>> & { gates?: Gate[]; left?: number };
let held: Pending[] = [];
// the decisions held in this session, for decision.ts
export const heldNow = () => held;
// what waits on a Stage, named from its decision record (cold test 14 C9, 15 M7): a promotion by the version it brings, any
// other request by what it is and who asked ('the restore asked by Alice'); '' when the record is not read
// whether what waits on a Stage is a release (a promotion, or nothing Pacto can name), not a one-off data operation
export function heldIsRelease(r: { namespace?: string; heldOperation?: string }): boolean {
  const h = held.find((x) => x.namespace === r.namespace && x.name === r.heldOperation);
  return !h || !h.type || isPromote(h.type);
}
export function waitSubject(r: { namespace?: string; heldOperation?: string; candidateVersion?: string }): string {
  const h = held.find((x) => x.namespace === r.namespace && x.name === r.heldOperation);
  if (!h || !h.type || isPromote(h.type)) return r.candidateVersion ?? h?.toVersion ?? '';
  return `the ${requestWord(h.type)}${h.actor ? ` asked by ${actorWord(h.actor)}` : ''}`;
}
// a new inbox read keeps the step gates and the Stage's error budget a decision page read for a change (cold test 10 B1:
// dropping them sent the confirm dialog to a second reading of the gates)
export const setHeld = (h: Pending[]) => { const was = new Map(held.map((x) => [`${x.namespace}/${x.name}`, x])); held = h.map((x) => { const w = was.get(`${x.namespace}/${x.name}`); return w && !x.gates ? { ...x, ...(w.gates ? { gates: w.gates } : {}), ...(w.left != null ? { left: w.left } : {}) } : x; }); };
export const remember = (h: Pending) => { held = [...held.filter((x) => x.namespace !== h.namespace || x.name !== h.name), h]; };
const parse = (id: string) => { const m = id.match(/^(approve|accept|hold|withdraw|undo):([^/]+)\/(.+)$/); return m ? { verb: m[1], ns: m[2], name: m[3] } : null; };

// The gates on the step into env a change moves along (its ladder's, else the first ladder through env), from the read the
// map drew; none where no ladder steps into env. The decision page and its confirm step list them through changeGates.
export function stepGatesOf(ladders: readonly Ladder[], env: string, lad = ''): Gate[] {
  const l = ladders.find((x) => x.id === lad && x.path.includes(env)) ?? ladders.find((x) => x.path.includes(env)); const i = l ? l.path.indexOf(env) : -1;
  return l && i > 0 ? l.gates[`${l.path[i - 1]}>${env}`] ?? [] : [];
}
const GATE_ST: Record<string, string> = { clear: '✓ clear', holding: '⧗ holding', unknown: '? unknown' };
// a held change's step gates: the ones its decision page read, else the map's for its step
const gatesOfHeld = (h: Pending) => h.gates ?? stepGatesOf(last?.ladders ?? [], envOfHeld(h), last?.toks.find((t) => t.key === opKey(h.namespace, h.name))?.lad);
export function planOf(id: string, callers?: string[] | null): ActionPlan | null {
  const p = parse(id); if (!p) return null;
  const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  if (!h) return null;
  const what = `${h.service}${h.toVersion ? ' ' + h.toVersion : ''}`;
  const to = envOfHeld(h);
  const cw = consumerWords(isRaise(h.type), callers === undefined ? consumersOf(h.service ?? '', h.consumers) : h.consumers?.length ? h.consumers : callers);
  const facts: [string, string][] = [['Consumers', cw.fact], ...(isRaise(h.type) && h.question ? [['Evidence', h.question] as [string, string]] : []), ['Environment', to]];
  if (h.owners?.length) facts.push(['Owners', h.owners.join(', ')]);
  // a placement says whose approvals it waits for: the promoter's question, else its teams
  if (p.verb === 'approve' && isPromote(h.type)) facts.push(h.question ? ['Pacto asks', h.question] : ['Approvals', cap(approvalLine(h.owners ?? [], { asker: 'the person who asked' }))]);
  // a raise moves nothing, so it waits at no step: the readiness gate it leaves in place is the one into production on the
  // service's ladder (the "Readiness gate ✓ 78, minimum 75 (production only)")
  if (isRaise(h.type)) { const l = last?.ladders.find((x) => x.id === last?.toks.find((t) => t.svc === h.service)?.lad) ?? last?.ladders[0]; const g = l && Object.entries(l.gates).find(([k]) => /prod/i.test(k.split('>')[1] ?? ''))?.[1].find((x) => x.type === 'readiness'); if (g) facts.push(['Readiness gate', `${GATE_ST[g.state] ?? g.state}: ${g.rule} (production only)`]); }
  facts.push(signerOf(caller));
  // the gates that apply to it, as its decision page lists them (decisionPlan adds the operation's own checks)
  const gs = gatesOfHeld(h), checks = isRaise(h.type) ? [] : changeGates(gs);
  const why = h.owners?.length ? `${whoDecides(h.owners)}. You may answer for ${h.owners.length === 1 ? 'it' : 'one of them'}.` : 'You did not propose it, and your cluster role lets you decide it.';
  // R10-12 (RC82): a decision that moves no version (a trust, an adopt, a restore) confirms its own kind's record, never a
  // promotion's words and gates; decisionPlan adds the signer the operation names
  const rec = decisionRecord({ type: h.type ?? '', svc: h.service || h.stage, ver: h.toVersion, env: to });
  if (!rec.moves && !isRaise(h.type)) return kindPlan(rec, p.verb, { title: '', plan: [], impact: '', why, signed: true, done: `Rejected by ${actor().name || 'you'}`, facts });
  if (p.verb === 'hold') return { title: `Reject: ${what} does not go to ${to}`, plan: [`${what} stays where it is`, 'The decision is a signed record; anyone with the same rights can ask again'], impact: 'Nothing changes where it runs now.', why, signed: true, done: `Rejected by ${actor().name || 'you'}`, facts, ...(checks.length ? { checks } : {}) };
  if (isRaise(h.type)) return { title: `Approve: ${h.service || h.stage} promotes automatically into ${to}`, plan: [`${h.service || h.stage} promotes into ${to} with no person once its gates pass`, ...(h.question ? [h.question] : [])], impact: `Future ${to} promotions of ${h.service || h.stage} run without a person after verification.`, why, signed: true, done: `Approved: ${h.service || h.stage} promotes automatically into ${to}`, facts, ...(checks.length ? { checks } : {}) };
  return { title: `${p.verb === 'accept' ? 'Accept the unknown' : 'Approve'}: ${rec.action}`, plan: [...rec.plan, ...(h.reason ? [h.reason] : [])], impact: cw.impact, why, signed: true, done: p.verb === 'accept' ? `Accepted: ${what}` : `Approved by ${actor().name || 'you'}`, facts, ...(checks.length ? { checks } : {}) };
}

// The acting dialog's plan: where the map draws no step (a flat organization) the gates are the operation's own verdicts,
// named as the map names them (pacto.readiness is the Readiness gate).
const cap = (x: string) => x[0].toUpperCase() + x.slice(1);
// The decision's checklist, from the verdict source: the decision page and its confirm step both draw exactly this list,
// the gates on its step with the operation's own release check results (changeGates; a digest in a check's words reads
// as the version it names).
// cold test 10 B1: this is the ONE gate evaluator. The decision page, its confirm dialog, the service's strip (through the
// record it leaves, gateRecordOf) and the finished record all read a change's gates from here, so no two of them can say
// a gate passes and fails at once. gs: the raw gates on the change's step as the map reads them; left: the error budget
// the change's own Stage read, when it read one.
// the step's gates for this one change: the step's error budget gate reads this change's Stage's own budget; a step gate
// this change's own plan did not judge (no error budget or waves verdict among the ones the promoter wrote for its Stage)
// is another Stage's on the step: it stays in the list the service's strip counts, and it never holds this change
// cold test 17 B1: the vulnerability gate too: a Stage that opts into it always leaves its verdict in the plan
const OWN: Record<string, [string, string]> = { budget: ['pacto.errorbudget', 'the Stage of this change sets no error budget gate'], waves: ['pacto.waves', 'the Stage of this change moves in one wave'],
  vuln: ['pacto.vulnerabilities', 'the Stage of this change runs no vulnerability check'] };
function ownGates<G extends Gate>(gs: readonly G[], vs: readonly { gate: string }[], left?: number | null): G[] {
  return gs.map((g) => {
    const min = g.type === 'budget' && left != null ? Number(g.rule.match(/(\d+)%/)?.[1]) : NaN;
    if (Number.isFinite(min)) return { ...g, state: left! >= min ? 'clear' : 'holding', measured: left! };
    const own = OWN[g.type];
    return own && vs.length && !vs.some((v) => v.gate === own[0]) ? { ...g, state: 'clear', rule: own[1], here: false } : g;
  });
}
// cold test 17 C9: only a change that moves a version passes release gates; a restore, a backup or any other one-off
// operation is judged by its own checks alone, so it never reads as the release pipeline waiting
export const movesVersion = (type?: string) => /(^|\/)(promote|rollback|override)$/.test(type ?? '');
// the gate records of the change waiting on each service's step, as the one evaluator last answered them: the service's
// strip draws these where a change of the service waits, so it says what the decision page and its dialog say
const gateRec = new Map<string, Check[]>();
export const gateRecordOf = (svc: string, env: string): Check[] | null => gateRec.get(`${svc}\n${env}`) ?? null;
export function decisionChecklist(A: DeliveryOperation | null, gs: readonly Gate[] = [], left?: number | null, at?: { svc: string; env: string }): Check[] {
  const op = A?.operation; if (!op) return [];
  const plan = op.status.plan; const ver = plan?.toVersion || '';
  const vs = A.explanation?.verdicts ?? plan?.verdicts ?? [];
  // one approver for the header, the gate and the dialog (cold test 6, C1): the teams the plan's floor names decide
  const who = plan?.floor?.owners ?? [];
  // cold test 8 C1: the operation's own record answers once a person decided it: the approval reads who approved and when,
  // and a gate they accepted reads accepted by them, never the step's hourglass or Can't tell after it moved
  const said = (d: string) => (op.status.approvals ?? []).filter((a) => a.decision === d);
  // who approved and when they decided: the access review taken as they decided (accessAt), never their earlier sign-in
  // as if it were the approval's (cold test 11 C9: it read 13:03 beside the Audit log's 13:06); the sign-in time only when
  // no review time was recorded
  const whoWhen = (as: { by: string; authTime?: string; accessAt?: string }[]) => { const at = as[0].accessAt || as[0].authTime; return `${as.map((a) => actorWord(a.by)).join(', ')}${at ? ' at ' + localStamp(at) : ''}`; };
  const approved = said('approve'), accepted = said('accept-unknown');
  // R11-03 (RC10): the step's hold (the operation read's hold, delivery_step.go) is part of the one evaluation: while the
  // Stage is paused nobody is asked, so the approval never reads "waits for a person" on any surface that lists it
  const paused = (A as { hold?: { kind?: string } }).hold?.kind === 'paused' && op.status.phase === 'Held' && !op.status.outcome;
  const out = changeGates(movesVersion(op.spec.type) ? ownGates(gs, vs, left) : [], vs, op.status.question || plan?.question || '', (t) => questionWords(t, ver))
    .map((c): Check => {
      if (c.gate === 'person' && approved.length) return { gate: c.gate, label: c.label, tri: 'OK', state: 'pass', by: whoWhen(approved), text: `${c.label}: approved by ${whoWhen(approved)}` };
      if (c.gate === 'person' && paused) return { ...c, tri: "Can't tell", state: 'unknown', wait: undefined, text: `${c.label}: nobody is asked while the Stage is paused` };
      // a decision that stopped waiting (expired, superseded, rejected, cancelled) no longer waits for anyone (U44, U06: one
      // resolved state): its approval reads who was asked and that nobody decided
      const over = op.status.phase === 'Concluded' && !approved.length;
      // R7-07 (RC50): a person who rejected it answered: the gate says who, when and why (data/flows/outcome.ts), never nobody
      const rec = recordedOutcome(op.status.approvals);
      if (c.gate === 'person' && rec?.decision === 'reject') return { gate: c.gate, label: c.label, tri: 'Problem', state: 'fail', by: rec.by, text: `${c.label}: ${rec.text}` };
      if (c.gate === 'person' && over) return { ...c, tri: "Can't tell", state: 'unknown', wait: undefined, text: `${c.label}: ${who.length ? `${teamsSaid(who)} was asked; ` : ''}nobody approved before it ${String(op.status.outcome ?? 'ended').toLowerCase() === 'expired' ? 'expired' : 'ended'}` };
      if (c.gate === 'person' && who.length) return { ...c, text: `${c.label}: ${c.tri === 'OK' ? 'OK' : `waits for a person from ${teamsSaid(who)}`}` };
      // cold test 9 B1: a gate a person decided past (an unknown accepted, a failing budget approved) reads accepted by them,
      // with what it measured, never as a pass
      // cold test 10 B1: once a person approved past it the gate reads accepted by them at once, moved or not
      const past = c.tri === "Can't tell" ? accepted.length ? accepted : approved : c.tri === 'Problem' ? approved : [];
      if (!c.wait && past.length) return { ...c, tri: 'OK', state: 'accepted', by: whoWhen(past), remedy: undefined, text: `${c.label}: ${c.tri === 'Problem' ? (c.why ? c.why[0].toUpperCase() + c.why.slice(1) : 'it did not pass') : 'Pacto could not tell'}, accepted by ${whoWhen(past)}` };
      return c;
    });
  if (at && movesVersion(op.spec.type)) { const k = `${at.svc}\n${at.env}`; if ((op.status.phase === 'Held' && !op.status.outcome) || op.status.outcome === 'Succeeded') gateRec.set(k, out); else gateRec.delete(k); } // a delivered change keeps its record (R18-25)
  return out;
}
// cold test 10 B3: Withdraw has its own plan, read from the operation itself, so it plans whatever request it is (a
// restore that never sat in the held list too): 'Withdraw this restore request?', confirmed with Withdraw
const REQ_W: Record<string, string> = { promote: 'promotion', 'scale-override': 'scale', 'rotate-secret': 'secret rotation', 'break-glass': 'emergency access', freeze: 'freeze', unfreeze: 'unfreeze' };
export const requestWord = (type: string) => { const t = type.split('/').pop() ?? ''; return REQ_W[t] ?? t.replace(/-/g, ' '); };
export function withdrawPlan(A: DeliveryOperation | null): ActionPlan | null {
  const op = A?.operation; if (!op) return null;
  const kind = requestWord(op.spec.type);
  return { title: `Withdraw this ${kind} request?`, go: 'Withdraw', plan: ['The request closes and nothing runs', 'Its decision keeps a record, as Withdrawn'], impact: 'Nothing changes where it runs now.',
    why: 'Whoever may delete the operation can withdraw it; the apiserver decides.', signed: true, done: `Withdrawn: the ${kind} request` };
}
// cold test 16 C2: the one change summary of a waiting promotion in words (databox.ts changeSummary), from the digests and
// versions its operation moves between and the decisions its Stage superseded; what the confirm dialog, the decision page
// and Home list. [] when Pacto cannot read it.
const sumCache = new Map<string, Promise<string[]>>();
export function summaryOfHeld(h: Pick<Pending, 'namespace' | 'name' | 'service' | 'stage' | 'to' | 'from' | 'toVersion' | 'fromVersion'>): Promise<string[]> {
  const k = `${h.namespace}/${h.name}`;
  if (!sumCache.has(k)) sumCache.set(k, (async () => {
    const { changeSummary, summaryLines } = await import('./databox.ts');
    const env = envOfHeld(h);
    const H = await ask('deliveryHistory', h.namespace, h.stage).catch(() => null); // one read per Stage, however many requests wait there
    const superseded = (H?.histories ?? []).flatMap((x) => x.entries ?? []).filter((e) => e.outcome === 'Superseded' && e.to).map((e) => H?.versions?.[e.to!] ?? '').filter(Boolean);
    const s = await changeSummary(h.service ?? h.stage, { to: h.to, toVersion: h.toVersion, from: h.from, fromVersion: h.fromVersion, env, superseded });
    return summaryLines(s, env);
  })().catch(() => { sumCache.delete(k); return []; }));
  return sumCache.get(k)!;
}
export async function decisionPlan(id: string, read = api.deliveryOperation): Promise<ActionPlan | null> {
  const p = parse(id);
  if (p?.verb === 'withdraw') return withdrawPlan(await read(p.ns, p.name).catch(() => null));
  const h = p && held.find((x) => x.namespace === p.ns && x.name === p.name);
  const planned = planOf(id, h && !h.consumers?.length && h.service ? await fleetCallers(h.service) : undefined);
  if (!planned || !p) return planned;
  if (h && !decisionRecord({ type: h.type ?? '', svc: '', env: '' }).moves && !isRaise(h.type)) {
    const op = (await read(p.ns, p.name).catch(() => null))?.operation;
    return kindPlan(decisionRecord({ type: h.type ?? '', svc: h.service || h.stage, ver: h.toVersion, env: envOfHeld(h), signer: op?.spec.params?.publisher }), p.verb, planned);
  }
  // cold test 13 C7: What will happen lists the infrastructure the version creates or removes where it lands
  const { storesOf, backupFindings, prereqsAt, gateFactsOf, withFacts } = await import('./databox.ts');
  const lands = h && (p.verb === 'approve' || p.verb === 'accept') && isPromote(h.type);
  // cold test 14 C5: a database that keeps no backup where the version lands warns here, from the Data section's one record
  // cold test 14 B3: what the version needs that Pacto does not make, from the one rule review and the service page read
  const [fx, stores, pre] = lands ? await Promise.all([summaryOfHeld(h), storesOf(h.service ?? '').catch(() => null), prereqsAt(h.service ?? '', h.to, [envOfHeld(h)])]) : [[], null, []];
  const warns = lands ? backupFindings(h.service ?? '', stores, envOfHeld(h)).map(({ text, href }) => ({ text, href })) : [];
  const sp0 = fx.length ? { ...planned, plan: [planned.plan[0], ...fx, ...planned.plan.slice(1)] } : planned;
  const sp1 = warns.length ? { ...sp0, warns } : sp0;
  const sp = pre.length ? { ...sp1, prereqs: pre } : sp1;
  // cold test 16 C4: the gates the decision page reads, with the same readiness and vulnerability facts
  const facts = h && !isRaise(h.type) ? await gateFactsOf(h.service ?? h.stage, h.to).catch(() => null) : null;
  const cl = decisionChecklist(await read(p.ns, p.name).catch(() => null), h && !isRaise(h.type) ? withFacts(gatesOfHeld(h), facts) : [], h ? h.left ?? leftOf(h.namespace, h.stage) : null, h ? { svc: h.service ?? h.stage, env: envOfHeld(h) } : undefined);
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
  if (!u.plan) return { title: `${W.rollBack} ${p.name}`, plan: [], impact: u.note || NOTHING_TO_UNDO, why: u.note || '', signed: false, done: 'Nothing to roll back' };
  // R10-28 (RC50): keyed by the version it returns to, as the Stage's Roll back is, never by the operation's id, and its rule in plain words
  return { title: `${W.rollBack} to ${v(u.plan.to)}${u.kind === 'promote' ? ' (a promote back)' : ''}`, plan: u.plan.next?.length ? u.plan.next : [`Predicted: ${u.plan.predicted}`], impact: u.note || '', why: 'Anyone who may create an operation in this namespace can ask for it; the Stage\'s approval rule decides who approves.', signed: true, done: `Rollback proposed: ${p.name}`, facts: [signerOf(caller)] };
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
const WRITES: Writes = { decide: (ns, name, d) => send('deliveryDecide', ns, name, d, d === 'reject' ? rejectNotes.get(opKey(ns, name))?.trim() ?? '' : ''), cancel: (ns, name) => send('deliveryCancel', ns, name), undo: undoWrite, read: (ns, name) => api.deliveryOperation(ns, name) };
// The decision is written after the undo window. Undo inside it writes nothing; Undo once it is written asks the server for the
// undo (delivery-undo) and proposes it; an undo proposed by mistake is withdrawn with delivery-cancel.
export function confirmOf(id: string, w: Writes = WRITES): Done {
  const p = parse(id)!;
  const write = () => (p.verb === 'withdraw' ? w.cancel(p.ns, p.name) : p.verb === 'undo' ? w.undo(p.ns, p.name) : w.decide(p.ns, p.name, p.verb === 'approve' ? 'approve' : p.verb === 'accept' ? 'accept-unknown' : 'reject'));
  const key = opKey(p.ns, p.name);
  if (p.verb !== 'undo') decide(p);
  // the commit store holds it (windowed): leaving the page keeps its clock, leaving the tab commits it (cold test 9 B5)
  return windowed<unknown>(write, {
    undoHeld: () => undecide(key),
    // what the server stored, in words: a change that still waits for another team says who (cold test 11 C1)
    done: () => { markActed(key); settled(key); void w.read(p.ns, p.name).then((o) => { const s = o?.operation?.status; toast(`${signedSaid(actor().name)}${s?.phase === 'Held' && s.message ? ` ${s.message.replace(/\.?$/, '.')}` : ''}`, 6000); }, () => toast(signedSaid(actor().name), 6000)); },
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
  return { title: `Confirm: add the ${names} environment`, plan: [...(l.proposal ?? []).map((r) => `Add ${r.name}${r.upstream ? ` after ${r.upstream}` : ' beside the ladder'}, from ${r.source}`), 'Sign one confirmation of exactly this proposal as you'], impact: `No service moves now; ${names} becomes an environment that Stages can promote to.`, why: 'You may confirm the installation ladder; Pacto counts the signed record.', signed: true, done: `Confirmed ${names}`,
    facts: [['Consumers', 'none: nothing promotes until a service opts in'], ['Gate', 'the gates its Stages declare'], ['Signer', `${caller?.user || 'you'}, as yourself`]] };
}
async function ladderConfirm(id: string): Promise<Done> {
  const l = ladderProposal; if (!l || id !== `ladder:${l.proposalDigest}`) throw new Error('the proposal changed: read it again');
  // as a decision: written after the undo window by the commit store, Undo inside it writes nothing
  return windowed(() => send('deliveryLadderConfirm', l.proposalDigest), {
    done: () => { forget(); void loadInbox(); lmRefresh(); toast(signedSaid(actor().name), 6000); },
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
