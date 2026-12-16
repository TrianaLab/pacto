// Delivery's data (#600, phase M8): orgLadder, dlvModel, lmModel, needsYou and dlvHistory, filled from the
// generated SDK instead of its seed. The environments read (P37d) gives the ladders, the gates on each step, the changes
// moving and the temporary environments; the inbox gives what waits for a person; history and published give the other
// tabs. Nothing is invented: a figure the host does not answer stays out, an unknown stays unknown.
import { actorWord } from '../../../lib/format.ts';
import { markActed, unmarkActed, canvasHref } from '../attention.svelte.ts';
import { gateDim, changeGates, checkCount, gateWords, questionWords, type Check, type CheckCount } from '../verdict.ts';
import { readEnvironments, readClusters } from './fleet.ts';
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryHistory, type DeliveryPublished, type DeliveryOperation, type DeliveryBlame, type DeliveryLifecycle, type DeliveryInflight, type DeliveryAutonomy, type DeliveryCaller, type DeliveryTrust, type DeliveryProgress, type AuditPage, type ClusterJoinList } from '../../../lib/api.ts';
import { W, signedSaid } from '../../kit/words.ts';
import { actions, windowed, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { toast, openDialog, type CodeSpec } from '../../ui.svelte.ts';
import { scopeQuery } from './home.ts';
import { cached, forget } from '../core.ts';
import { frame, loadInbox } from '../frame.svelte.ts';
import { live } from '../../../lib/live.svelte.ts';
import { session, actor } from '../../../lib/session.svelte.ts';
import { localStamp, plural, decisionHref, short } from '../../kit/kit.ts';
import { promptOf, decSpec } from '../../kit/prompts.ts';
import { GATE_WORDS } from '../../kit/vocab.ts';
import { readDrafts, draftNeeds } from './drafts.ts';

type Env = DeliveryEnvironments;
type Row = NonNullable<Env['environments']>[number];
type Moving = NonNullable<Env['moving']>[number];
type Held = NonNullable<DeliveryInbox['held']>[number];

// One gate on a step, as the map draws it: its type (the icon), its short label, its state and its rule in words.
// block: the gate block the published platform map names for the gate on its step; unset for a gate only Stages set
// platform: the read counted it the platform's over the whole step (splitChecks); absent on a gate the read did not mark
export type Gate = { type: string; label: string; state: string; rule: string; stages: number; block?: string; platform?: boolean };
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
  // the drill that explains a hold a finding causes (a gate that reads one), opened by Why?
  drill?: string;
  // a held change that failed (an errored operation) draws ✕; any other hold draws ▲
  g?: 'err';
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
  movingTotal: number; needs: NeedsYou[]; pacto: { namespace: string; hub: string; stages: { service: string; environment: string; version: string; verified: boolean }[] } | null;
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
function targetOf(r: Row, L: ClusterLabels = null, hub = ''): Target {
  const st: Target['st'] = r.heldUnknown ? 'unknown' : r.frozen || r.failed || r.paused ? 'held' : 'current';
  const why = r.frozen ? `held: ${r.frozenReason || 'frozen'}` : r.heldUnknown ? 'unknown: never counted as current' : r.failed ? 'held: its last change failed' : r.paused ? 'held: paused' : '';
  const pl = r.placement; const cl = r.cluster || hub; const labels = cl ? L?.get(cl) : undefined;
  return { name: cl || r.namespace, group: cl ? `cluster ${cl}` : `namespace ${r.namespace}`, st, why, ...(labels ? { labels } : {}), ...(pl ? { place: { provenance: pl.provenance, source: pl.source ?? '', evidence: pl.evidence ?? '', confirmedBy: pl.confirmedBy ?? '' } } : {}) };
}

// envOrder is the platform's one environment order, which every list of environments follows (cold test 5 C6). Each
// environment stands at its place along its ladder (the first at 0, the last at 1), so parallel ladders line up from
// first to last step instead of one ladder after another; at the same place a longer ladder's environment comes first,
// then the order the platform lists them. One no ladder passes through goes last. byEnvOrder sorts any list of
// environment names by it, a name the order does not know last, in the order given.
// ponytail: an environment on several ladders takes its latest place; a graph rank replaces this if ladders branch.
export function envOrder(ladders: { path: string[] }[], more: string[] = []): string[] {
  const ids = [...new Set([...ladders.flatMap((l) => l.path), ...more].filter(Boolean))];
  const at = new Map<string, [number, number]>();
  for (const l of ladders) l.path.forEach((e, i) => { const p = l.path.length > 1 ? i / (l.path.length - 1) : 0; const o = at.get(e); if (!o || p > o[0]) at.set(e, [p, -l.path.length]); });
  const key = (e: string) => at.get(e) ?? [2, 0];
  return [...ids].sort((a, b) => key(a)[0] - key(b)[0] || key(a)[1] - key(b)[1]);
}
// envOrderOf is envOrder on one environments read (its ladders' stations, then the environments it lists)
export const envOrderOf = (env: Pick<Env, 'ladders' | 'environments'> | null): string[] => envOrder((env?.ladders ?? []).map((l) => ({ path: l.stations ?? [] })), (env?.environments ?? []).map((r) => r.environment));
export const byEnvOrder = (names: string[], order: string[]): string[] => { const at = (e: string) => { const i = order.indexOf(e); return i < 0 ? order.length : i; }; return [...names].sort((a, b) => at(a) - at(b)); };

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
      places: [...new Set(rows.filter((x) => x.environment === id).map((x) => `${x.cluster || hub || 'this cluster'}/${x.namespace}`))].sort(),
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
export type IsoDlv = { ladder: Pick<Ladder, 'id' | 'name' | 'path' | 'gates'> | null; order?: string[]; rows: { env: string; cluster: string; held: boolean; unknown: boolean; ver: string }[]; from: 'stages' | 'targets'; why: string; rolling?: string[] };
export type Placed = { env: string; cluster: string; version: string };
// platform: the platform's one environment order (envOrderOf on the unscoped read); a read scoped to one service names
// only the ladders it follows, so its own order would put the rest last
export function isoDlv(env: Env | null, service: string, targets: Placed[] = [], platform?: string[]): IsoDlv {
  const ladders = env ? graphOf(env).ladders : [];
  const order = platform ?? envOrderOf(env);
  const ladderOf = (rows: IsoDlv['rows']) => ladders.find((l) => rows.some((r) => l.path.includes(r.env))) ?? null;
  const rolling = [...new Set((env?.moving ?? []).filter((m) => m.service === service && m.state !== 'waiting').map((m) => m.environment))];
  const rows = (env?.environments ?? []).filter((r) => r.service === service).map((r) => ({ env: r.environment, cluster: r.cluster || 'this cluster', held: r.failed || r.frozen || r.held > 0, unknown: !!r.heldUnknown, ver: r.version ?? '' }));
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
const LEVELS = ['observe', 'advise', 'auto-nonbreaking', 'autonomous'];
// an autonomy level in words, never the enum
const LEVEL_W: Record<string, string> = { observe: 'observe only', advise: 'advise', 'auto-nonbreaking': 'on its own for non-breaking changes', autonomous: 'on its own' };
export const levelWords = (l: string) => LEVEL_W[l] ?? l;
const onItsOwn = (r: Row) => LEVELS.indexOf(r.level ?? '') >= 2;
// autoReach on the real read: the last environment of the ladder that every Stage of the service there reaches with no
// person, counted from the start; an environment with no Stage Pacto can read stops it (unknown is never "on its own").
// The next step up is the level the autonomy read proposes for that Stage; with the autonomy read given and no proposal there is
// no step to ask for (never a guessed level). Without it, the next level up is offered.
export function reachOf(svc: string, path: string[], rows: Row[], proposals?: Map<string, string>): { reach: number; step: Tok['step'] } {
  const at = (e: string) => rows.filter((r) => r.service === svc && r.environment === e);
  let reach = -1;
  while (reach + 1 < path.length) { const rs = at(path[reach + 1]); if (!rs.length || !rs.every(onItsOwn)) break; reach++; }
  const next = path[reach + 1]; const r = next ? at(next)[0] : undefined;
  if (!r) return { reach, step: null };
  const to = proposals ? proposals.get(`${r.namespace}/${r.stage}`) : LEVELS[Math.max(1, LEVELS.indexOf(r.level ?? '') + 1)];
  if (!to) return { reach, step: null };
  return { reach, step: { id: `raise:${r.namespace}/${r.stage}:${to}`, label: LEVELS.indexOf(to) >= 2 ? `Next step up: on its own to ${next}` : `Next step up: ${to} in ${next}` } };
}

export function toksOf(moving: Moving[], rungs: Rung[], ladders: Ladder[], mine: Set<string>, rows: Row[] = [], proposals?: Map<string, string>): Tok[] {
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
const nsOf = new Map<string, string>();
const envOfHeld = (h: Pick<Held, 'namespace' | 'name'>) => envAt.get(opKey(h.namespace, h.name)) || h.namespace;
// What waits for this person: the inbox's held decisions they may answer, each with Approve and Hold.
// The Needs-you line names the change and the decision in a few words (the "billing 1.5.0 → production: confirm
// placement"); the full question is the line's tooltip and the decision page's.
const T = 'delivery.pacto.trianalab.io/';
export const isRaise = (type?: string) => type === `${T}autonomy` || type === `${T}autonomy-ramp`;
export function needTitle(h: Pick<Held, 'type' | 'service' | 'toVersion' | 'decision' | 'stage'>, env: string): string {
  const svc = h.service || h.stage, what = `${svc}${h.toVersion ? ' ' + h.toVersion : ''}`;
  if (isRaise(h.type)) return `${svc}: on its own to ${env}`;
  if (h.type === `${T}rollback`) return `${svc} → ${env}: roll back${h.toVersion ? ' to ' + h.toVersion : ''}`;
  if (h.type === `${T}trust`) return `${svc}: confirm a new signer`;
  if (h.decision === 'accept-unknown') return `${what} → ${env}: accept the unknown`;
  return `${what} → ${env}`;
}
// In this order: a placement to confirm, then an autonomy raise, then every other decision. A raise only asks
// Approve: leaving it unanswered keeps the Stage as it is.
const needRank = (h: Held) => (isPromote(h.type) ? 0 : isRaise(h.type) ? 1 : 2);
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
export function heldToks(errored: Held[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, string>): Tok[] {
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
// a frozen Stage's reason as the promoter states it ('frozen by alice while the batch window runs')
const frozenWhy = (why?: string) => (!why ? 'frozen' : /^frozen\b/i.test(why) ? why : `frozen: ${why}`);
export function frozenToks(frozen: Row[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, string>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return frozen.flatMap((r): Tok[] => {
    const k = idx.get(r.environment); if (k == null) return [];
    const lad = ladders.find((l) => l.path.includes(r.environment));
    return [{ id: `${r.service}@${r.version || r.stage}`, svc: r.service, ver: r.version ?? '', st: 'held', why: frozenWhy(r.frozenReason), k, at: 'n', from: null, lad: lad?.id ?? '', pi: lad ? lad.path.indexOf(r.environment) : -1,
      you: false, key: `frozen:${r.namespace}/${r.stage}`, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, pv: [['Why', `the Stage is frozen${r.frozenReason ? ': ' + r.frozenReason : ''}; nothing promotes into it until it is unfrozen`], ['Stage', r.stage], ['Environment', r.environment]], ns: r.namespace, name: r.stage,
      ...(lad ? reachOf(r.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// A Stage whose promoter is down or degraded (the board row's paused, from the promoter heartbeat or the DeliveryPaused it
// reported): a held chip on the map that says why first, and that what it shows is Unknown, never counted as passed
// ("paused: promoter not seen").
const mins = (at?: string) => { const t = at ? Date.parse(at) : NaN; return Number.isNaN(t) ? '' : ` for ${Math.max(1, Math.round((Date.now() - t) / 6e4))} minutes (as of ${new Date(t).toISOString().slice(11, 16)})`; };
export function pausedToks(rows: Row[], rungs: Rung[], ladders: Ladder[], proposals?: Map<string, string>): Tok[] {
  const idx = new Map(rungs.map((r, i) => [r.id, i]));
  return rows.flatMap((r): Tok[] => {
    const p = r.paused; const k = idx.get(r.environment); if (!p || k == null) return [];
    const lad = ladders.find((l) => l.path.includes(r.environment));
    const why = p.reason === 'PromoterNotSeen' ? `paused: Pacto in this cluster has not reported${mins(p.asOf)}` : `paused: ${p.message}`;
    return [{ id: `${r.service}@${r.version || r.stage}`, svc: r.service, ver: r.version ?? '', st: 'held', why, k, at: 'n', from: null, lad: lad?.id ?? '', pi: lad ? lad.path.indexOf(r.environment) : -1,
      you: false, key: `paused:${r.namespace}/${r.stage}`, href: `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`, pv: [['Why', `${p.message}; nothing is applied until Pacto in this cluster reports again`], ['Unknown', 'never counted as passed'], ...(r.frozen ? [['Frozen', r.frozenReason || 'frozen'] as [string, string]] : []), ['Stage', r.stage], ['Environment', r.environment]], ns: r.namespace, name: r.stage,
      ...(lad ? reachOf(r.service, lad.path, rows, proposals) : { reach: -1, step: null }) }];
  });
}

// A Stage whose newest candidate the promoter's plan refuses (the progress read's PlanRejected: a readiness below the
// minimum, a version rule): the change waits there until its cause is fixed, so the map draws it held, with why, the impact
// the plan read and the fix.
export type Blocked = { row: Row; p: DeliveryProgress };
export function blockedToks(blocked: Blocked[], rungs: Rung[], ladders: Ladder[], rows: Row[] = [], proposals?: Map<string, string>): Tok[] {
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
      ['Consumers', consumerWords(isRaise(h?.type), h ? h.consumers ?? [] : null).fact],
      ['Readiness', rd ? `${GST[rd.state] ?? rd.state}: ${rd.label}` : 'no readiness gate on this step'],
      ['Waiting for', h ? (h.owners?.length ? `a person in ${h.owners.join(', ')}` : 'a person') : 'a person'],
    ];
    return { ...t, pv: [...ask, ...t.pv] };
  });
}
export function modelOf(env: Env, inbox: DeliveryInbox | null, more: { inflight?: DeliveryInflight | null; autonomy?: DeliveryAutonomy | null; clusters?: ClusterJoinList | null; decl?: string; blocked?: Blocked[]; all?: Row[] } = {}): DlvModel {
  const proposals = more.autonomy ? new Map((more.autonomy.stages ?? []).filter((s) => s.proposal?.level).map((s) => [`${s.namespace}/${s.stage}`, s.proposal!.level!])) : undefined;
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
    hidden: env.hiddenClusters ?? 0, unreadable: env.unreadable ?? [],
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

// The reads, cached per fleet snapshot (the poll empties the cache when the snapshot changes, so live updates re-read).
// Scoped, they follow the address's Showing as Home and Metrics do (Delivery's Now page, the one that draws the chip);
// every other page reads every Stage.
// readRaw takes the scope query itself, so the attention model can read any team's (the team page) the way Delivery does
export const readRaw = (sq: ReturnType<typeof scopeQuery>) => { return cached(`dlv:model:${sq.scope ?? ''}:${sq.teams ?? ''}`, async () => {
  // Needs you is what waits for this person, whichever teams the map shows: the inbox is never scoped, so the page's count is
  // the sidebar's
  const [env, inbox, inflight, autonomy, , clusters, decl, drafts] = await Promise.all([readEnvironments(sq), api.deliveryInbox({}).catch(() => null), api.deliveryInflight(sq).catch(() => null), api.deliveryAutonomy({ limit: 500, ...sq }).catch(() => null), readCaller(), readClusters().catch(() => null), cached('dlv:settings', () => api.blockList({ kind: 'settings', pageSize: 1 })).then((l) => l.blocks?.[0]?.ref ?? '', () => ''), readDrafts()]);
  // the board pages its services, so the paused Stages and the production Stages are read over every service: a paused
  // Stage is drawn wherever it is, and a production Stage whose newest candidate waits is read for why (the progress read
  // plans each one)
  // ponytail: the first page of each (25 services) and 12 progress reads; page them if a fleet holds more at once. A
  // progress read is cached per Stage, so the scoped and the whole model of one page never ask one Stage twice
  const [pausedR, prodR] = await Promise.all([api.deliveryEnvironments({ ...sq, state: 'paused' }).catch(() => null), api.deliveryEnvironments({ ...sq, tier: 'prod' }).catch(() => null)]);
  const seen = new Set((env.environments ?? []).map((r) => `${r.cluster ?? ''}/${r.namespace}/${r.stage}`));
  const extra = [...(pausedR?.environments ?? []), ...(prodR?.environments ?? [])].filter((r) => { const k = `${r.cluster ?? ''}/${r.namespace}/${r.stage}`; return !seen.has(k) && (seen.add(k), true); });
  const all = [...(env.environments ?? []), ...extra];
  const waiting = all.filter((r) => r.candidate && r.candidate !== r.pointer && !r.paused && !r.frozen && /prod/i.test(r.environment)).slice(0, 12);
  const blocked = (await Promise.all(waiting.map((r) => cached(`dlv:progress:${r.cluster ?? ''}/${r.namespace}/${r.stage}`, () => api.deliveryProgress(r.namespace, r.stage, r.cluster || undefined)).then((p) => ({ row: r, p }), () => null)))).filter((b): b is Blocked => !!b && !!b.p.reasons?.some((x) => x.code === 'PlanRejected'));
  return { env, inbox, inflight, autonomy, clusters, decl, blocked, all, drafts };
}); };
export const readModel = async (scoped = false) => {
  const { env, inbox, inflight, autonomy, clusters, decl, blocked, all, drafts } = await readRaw(scoped ? scopeQuery() : {});
  setHeld(inbox?.held ?? []);
  // the pending agent drafts follow the decisions: each waits for a person to review and sign it
  const m = modelOf(env, inbox, { inflight, autonomy, clusters, decl, blocked, all });
  last = needsYou({ ...m, needs: [...m.needs, ...draftNeeds(drafts)] });
  return { model: last, inbox, env };
};

// ── the undo window: a decision confirmed here shows at once, as the reader will see it once it is
// signed: its row leaves Needs you, its change moves into the environment (approved) or turns into a hold marker (held),
// Just now gains the line. Nothing is written until the window ends; Undo inside it puts everything back.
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
  if (!decided.has(key) && frame.inbox != null && held.some((x) => x.namespace === p.ns && x.name === p.name)) frame.inbox = Math.max(0, frame.inbox - 1);
  focusKey = key; markActed(key);
  decided.set(key, { key, verb: p.verb, text, svc: h?.service ?? '', env: to, at: localStamp(new Date().toISOString()) });
  lmRefresh();
}
function undecide(key: string) { if (decided.delete(key) && frame.inbox != null) frame.inbox++; unmarkActed(key); lmRefresh(); }
// once written (or refused), the server's answer replaces the window's: forget the cache and read again
function settled(key: string) { decided.delete(key); forget(); void loadInbox(); lmRefresh(); }
// needsYou(): what waits for this person, without what they decided inside the undo window, and every change
// on the map as that decision leaves it.
export function needsYou(M: DlvModel): DlvModel {
  if (!decided.size) return M;
  const toks = M.toks.flatMap((t): Tok[] => {
    const d = decided.get(t.key); if (!d) return [t];
    if (d.verb === 'withdraw') return [];
    if (d.verb === 'hold') return [{ ...t, st: 'held', why: 'rejected by you: signing once the Undo window closes', you: false }];
    return [{ ...t, st: 'running', at: 'n', why: 'approved by you: starting once the Undo window closes', you: false }];
  });
  return { ...M, needs: M.needs.filter((n) => !decided.has(n.key)), toks };
}
// the model the map last drew, for the suite's orgLadder and lmModel hooks (hooks.ts); null before Delivery first reads
let last: DlvModel | null = null;
export const lastModel = () => last;
// who the apiserver says is signed in: the signer every decision names; null when it cannot be read
let caller: DeliveryCaller | null = null;
export const readCaller = () => cached('dlv:caller', () => api.deliveryCaller()).then((c) => (session.caller = caller = c), () => (caller = null));
const signerOf = (c: DeliveryCaller | null): [string, string] => ['Signer', c?.user ? `${c.user}${c.class ? ` (${c.class})` : ''}` : 'unknown: Pacto could not read who is signed in'];
export type { AuditPage };
// Published pages on the server, by service. A page number past the end reads the last page (the server's pageOf).
export const PUB_PER = 15;
// It follows the address's Showing, as Now does, so a tab switch keeps the teams the reader chose (delivery-19).
const sqKey = (sq: ReturnType<typeof scopeQuery>) => `${sq.scope ?? ''}:${sq.teams ?? ''}`;
// what reached each environment today (Delivery Now's 'passed' under each environment): today's promotions, not a page of them
// ponytail: up to 500 a day; past that the count reads the newest 500
export const readToday = () => { const sq = scopeQuery(); const d = new Date(); d.setHours(0, 0, 0, 0); return cached(`dlv:today:${sqKey(sq)}:${d.toISOString()}`, () => api.deliveryHistory('', '', { changes: true, since: d.toISOString(), limit: 500, ...sq })); };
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
  facts: [string, string][]; checks?: Check[]; count?: CheckCount; whyYou: string; refusal: string; acts: [string, string][]; withdraw: string; withdrawn: boolean; op: NonNullable<DeliveryOperation['operation']> | null;
  // the page's own Code view and command when it reads no Operation (the installation ladder's proposal)
  code?: CodeSpec; cmd?: string;
  // the change page that reads who breaks (fleet-impact), when the plan names the versions it moves between
  breaks: string;
  // the attempts Pacto refused on this change since it was asked (an agent's approval, #600 M15r); null when the Audit
  // log does not answer (unknown, never none); absent before it is read
  refused?: Refused[] | null;
  // a done step's handover to the next one (handoverOf); absent while it waits or when nothing waits after it
  next?: { text: string; href: string } | null;
};
export type Refused = { who: string; at: string; code: string };
// refusedOn: the refused events about the change's service since the change was asked, who and when, newest first as the
// Audit log answers them; null when it does not answer
export async function refusedOn(op: NonNullable<DeliveryOperation['operation']>, svc: string): Promise<Refused[] | null> {
  if (!svc) return [];
  const since = op.metadata?.creationTimestamp;
  const p = await api.audit({ object: [svc], action: ['refused'], ...(since ? { since } : {}), limit: 20 }).catch(() => null);
  return p ? (p.events ?? []).map((e) => ({ who: e.actor || 'someone unnamed', at: e.time, code: e.code ?? '' })) : null;
}
const RESULT: Record<string, string> = { Pass: '✓ passed', Fail: '✕ failed', Unknown: '? unknown' };
// why a held change offers this person no decision, in words (the code stays in the fact)
const REFUSAL: Record<string, string> = {
  AgentsMayNotApprove: 'You are an agent: you may prepare this decision, and a person decides it.', OwnChange: 'You proposed it, so you may not decide it. You can withdraw it.',
  NotYourTeam: 'Only a person in one of the teams it is asked of may decide it.', FreshLoginRequired: 'Sign in again to decide: the Stage asks for a fresh login.',
  NoApprovalRights: 'You may not create approvals in this namespace.', PolicyUnknown: 'Pacto could not read the published identity policy, so it offers no decision.',
  DecisionsNotServed: 'This session may not decide.',
};

// where to find an operation named by the address: an inbox row, a moving change or a Stage held on it ("ns/name" as is)
export function locate(id: string, env: Env, inbox: DeliveryInbox | null): { ns: string; name: string } | null {
  const k = id.indexOf('/');
  if (k > 0) return { ns: id.slice(0, k), name: id.slice(k + 1) };
  const h = inbox?.held?.find((x) => x.name === id) ?? env.moving?.find((x) => x.name === id) ?? env.environments?.find((x) => x.heldOperation === id);
  return h ? { ns: h.namespace, name: id } : null;
}

// which source judges a signer, in words (the read's ruleSource)
const RULE_W: Record<string, string> = { rule: 'the installation\'s publisher rule', policy: 'the signed publisher policy', none: 'none: only a person\'s pin accepts a signer', unknown: 'unknown: Pacto could not read the publisher trust config' };
// Who calls the service a decision moves, as every fact, impact and count of it says it (cold test 5 C6): the consumers
// the decision names, else the services the fleet sees calling it (callersOf), so the confirm step never says none while
// a service calls it. null: neither read answered.
export async function fleetCallers(svc: string): Promise<string[] | null> {
  const { loadIso, callersOf } = await import('./entity.ts');
  const m = await loadIso(svc).catch(() => null);
  return m ? callersOf(m).map((c) => c.name) : null;
}
export function consumerWords(raise: boolean, c: string[] | null): { fact: string; impact: string } {
  if (raise) return { fact: 'none change: this raises autonomy only', impact: '' };
  if (!c) return { fact: 'unknown: Pacto could not read who calls it', impact: 'Pacto could not read which services call it.' };
  return c.length ? { fact: c.join(', '), impact: `${plural(c.length, 'service')} call${c.length === 1 ? 's' : ''} it: ${c.join(', ')}.` } : { fact: 'no service calls it', impact: 'No service calls it.' };
}
export function decisionOf(A: DeliveryOperation, M: DlvModel, env: Env, blame: DeliveryBlame | null, more: { callers?: string[] | null; caller?: DeliveryCaller | null; trust?: DeliveryTrust | null; item?: Pick<Held, 'consumers'> | null } = {}): DecisionM {
  const op = A.operation!;
  const ns = op.metadata.namespace ?? '', name = op.metadata.name ?? '', s = op.status, plan = s.plan;
  const row = env.environments?.find((r) => r.namespace === ns && r.stage === op.spec.stage);
  const mv = env.moving?.find((m) => m.namespace === ns && m.name === name);
  // an environment operation runs on no Stage (its environment names it)
  const stage = op.spec.stage ?? '';
  const svc = row?.service || mv?.service || stage, where0 = A.environment || row?.environment || mv?.environment || stage;
  // a concluded change keeps its version (r4 M7): the plan's, the moving change's, the version of the digest it moved to,
  // else the one this page read while it waited
  const ver = plan?.toVersion || mv?.version || A.versions?.[plan?.to || s.pointer?.after || op.spec.params?.to || ''] || held.find((h) => h.namespace === ns && h.name === name)?.toVersion || '';
  const what = `${svc}${ver ? ' ' + ver : ''}`;
  const may = new Set(A.actions ?? []);
  const waiting = s.phase === 'Held' && !s.outcome;
  const st: DecisionM['st'] = waiting ? 'waiting' : s.outcome === 'Succeeded' ? 'done' : s.outcome ? 'failed' : 'moving';
  const accept = may.has('accept-unknown') && !may.has('approve');
  const type = op.spec.type, raise = isRaise(type);
  // a digest in the server's prose reads as the version it names (the full digest stays in the facts and the Code view)
  const prose = (t: string) => t.replace(/sha256:[0-9a-f]{6,}/g, ver || 'this artifact');
  const title = raise ? `${svc} on its own to ${where0}` : type === `${T}rollback` ? `Roll ${svc} back${ver ? ' to ' + ver : ''} in ${where0}` : type === `${T}trust` ? `A new signer for ${svc}` : `${what} to ${where0}`;
  const mayDecide = may.has('approve') || may.has('accept-unknown');
  const status = waiting ? (mayDecide ? 'Waiting for you.' : 'Waiting for a person.')
    : st === 'done' ? `Done${s.times?.finished ? ' at ' + localStamp(s.times.finished) : ''}: ${what} moved into ${where0}${s.verification ? ', ' + s.verification.toLowerCase() : ''}.`
      : st === 'failed' ? `${s.outcome}: ${s.message || s.reason || 'nothing changed on the Stage'}.` : `${s.phase || 'Pending'}: ${s.message || 'Pacto is moving it'}.`;
  const lad = M.ladders.find((l) => l.id === mv?.ladder) ?? M.ladders.find((l) => l.path.includes(where0));
  const path = lad ? lad.path : [where0];
  const ri = path.indexOf(where0);
  // inside the undo window the page reads as the reader decided it (the Approve result, cold test 4 C2)
  const key = `${ns}/${name}`;
  const dd = waiting ? dlvDone(key) : '';
  // where it is, in plain words: the step it waits at (or the Approve just given), the steps it passed, and a step still
  // ahead pending, never a green check (cold test 4, C2)
  const here = st === 'done' ? 'runs here' : st === 'failed' ? (s.outcome || 'failed').toLowerCase() : dd === 'approved' ? 'approved, starting' : dd === 'rejected' ? 'rejected' : waiting ? (mayDecide ? 'waits for your approval' : 'waits for a person to approve') : (s.phase || 'moving').toLowerCase();
  const where = path.map((r, k): Station => ({ name: r, sub: r === where0 ? here : k === ri + 1 ? 'next, after its gate' : '', state: r === where0 ? (st === 'failed' ? 'err' : st === 'done' ? 'ok' : waiting ? 'wait' : 'unknown') : k < ri ? 'ok' : 'pending' }));
  const consumers = plan?.floor?.consumers?.length ? plan.floor.consumers : more.item?.consumers ?? [];
  const cw = consumerWords(raise, consumers.length || more.callers === undefined ? consumers : more.callers);
  // the figure answers in the map's words; the server's own
  // explanation is the first fact
  const long = prose(A.explanation?.summary || s.message || '');
  const facts: [string, string][] = [...(long ? [['Why', long] as [string, string]] : []), ['Consumers', cw.fact]];
  const q = s.question || plan?.question || '';
  const gates = stepGatesOf(M.ladders, where0, mv?.ladder);
  const checks = decisionChecklist(A, gates);
  if (plan?.floor?.owners?.length) facts.push(['Approvals', `${(s.approvedTeams ?? []).length} of ${plural(plan.floor.owners.length, 'team')}: ${plan.floor.owners.join(', ')}`]);
  // the promoter's own proposal reads as Pacto's, after the step before passed
  facts.push(['Proposed by', s.actorClass === 'controller' || /:pacto-operator-delivery$/.test(op.spec.actor.user) ? `Pacto after ${lad?.path[(lad?.path.indexOf(where0) ?? 0) - 1] ?? 'the step before'} passed` : actorWord(`${op.spec.actor.user}${op.spec.onBehalfOf ? ' on behalf of ' + op.spec.onBehalfOf.user : ''}`)]);
  // what runs there by its version, and who put it there in words (r4 M12); the digest stays in Details and the Code view
  if (blame) facts.push(['Running now', `${row?.version || A.versions?.[blame.digest] || short(blame.digest) || 'unknown'}${blame.change?.actor ? ', put there by ' + actorWord(blame.change.actor) : ''}${blame.completeness !== 'complete' ? ' (Pacto read only part of its history)' : ''}`]);
  const refusal = waiting && !may.has('approve') && !may.has('accept-unknown') ? A.decisionRefusal || '' : '';
  if (refusal) facts.push(['Your decision', refusal]);
  if (waiting) facts.push(signerOf(more.caller ?? null));
  // which source judges the artifact's signer: the installation's rule, the signed policy or only a person's pin
  if (more.trust) facts.push(['Signer rule', `${RULE_W[more.trust.ruleSource] ?? more.trust.ruleSource}${(more.trust.ruleSource === 'none' || more.trust.ruleSource === 'unknown') && more.trust.noRule ? '. ' + more.trust.noRule : ''}`]);
  const whyYou = refusal ? REFUSAL[refusal] || `Pacto offers you no decision: ${refusal}.`
    : waiting && more.caller?.class === 'agent' ? REFUSAL.AgentsMayNotApprove
    : plan?.floor?.owners?.length ? `One person in each of these teams decides: ${plan.floor.owners.join(', ')}. You are offered the decision because you may answer for one of them.` : 'You may decide it: you did not propose it, and the apiserver allows it.';
  const fail = checks.find((c) => c.tri === 'Problem');
  const owners = plan?.floor?.owners ?? [];
  const rd = (A.explanation?.verdicts ?? plan?.verdicts ?? []).find((v) => v.gate === 'pacto.readiness' && v.result === 'Fail')?.citation;
  const waits = !waiting ? '' : rd?.score != null && rd.minScore != null ? `Waiting because readiness is ${rd.score} and ${where0} requires ${rd.minScore}.`
    : fail ? `Waiting because a gate does not pass: ${fail.text}.`
    : `Waiting for ${mayDecide ? 'you' : 'a person'} because ${/did not raise|\bagent\b/i.test(q) ? 'an agent raised it and ' : ''}${where0} needs a person${owners.length ? ` from team ${owners.join(', ')}` : ''} to approve.`;
  // inside the undo window no second decision is offered
  if (waiting) remember({ namespace: ns, name, service: svc, stage, toVersion: ver, to: where0, question: s.question || plan?.question, reason: s.reason, consumers, owners: plan?.floor?.owners, type, gates });
  const acts: [string, string][] = [];
  if (waiting && may.has('approve')) acts.push([`approve:${key}`, 'Approve']);
  if (waiting && may.has('accept-unknown')) acts.push([`accept:${key}`, 'Accept the unknown']);
  if (waiting && may.has('reject')) acts.push([`hold:${key}`, 'Reject']);
  // a change that is done can be undone: the server plans the rollback (delivery-undo), proposed after the window
  if (st === 'done' && !A.undoneBy) acts.push([`undo:${key}`, W.rollBack]);
  const from = plan?.from && A.versions?.[plan.from];
  if (dd === 'approved' || dd === 'rejected') { acts.length = 0; }
  return {
    ns, name, title, svc, ver, env: where0, stage, asOf: env.asOf, stageHref: (row?.service || mv?.service) && (A.environment || row?.environment || mv?.environment) ? `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(where0)}` : '', st: dd === 'approved' ? 'moving' : st, status: dd ? `${dd === 'approved' ? 'Approved' : dd === 'rejected' ? 'Rejected' : 'Withdrawn'} by ${actor().name || 'you'}, ${dd === 'approved' ? 'starting' : 'signed'} once the Undo window closes.` : status, waits: dd ? '' : waits, why: dd === 'approved' ? `${what} is approved: it moves into ${where0} once the Undo window closes` : dd === 'rejected' ? `${what} is rejected: it stays out of ${where0}` : waiting ? `${what} waits for ${mayDecide ? 'your approval' : 'a person to approve it'} to move into ${where0}` : st === 'done' ? `${ver || svc} runs in ${where0}` : st === 'failed' ? `${what}: ${(s.outcome || 'failed').toLowerCase()} in ${where0}` : `${what}: ${(s.phase || 'pending').toLowerCase()} into ${where0}`, where,
    plan: !waiting ? [] : [raise ? `${svc} promotes into ${where0} with no person once its gates pass` : `${what} moves into ${where0} once ${plan?.floor?.owners?.length ? 'a person in every team asked approves' : 'a person approves'}`, ...(raise && q ? [prose(q)] : []), ...(s.times?.approvalDeadline ? [`If nobody decides by ${localStamp(s.times.approvalDeadline)}, it concludes Expired and nothing changes on the Stage`] : [])],
    impact: raise ? `Future ${where0} promotions of ${svc} run without a person after verification.` : cw.impact,
    facts, checks, ...(gates.length ? { count: checkCount(gates) } : {}), whyYou, refusal, acts, withdraw: may.has('cancel') ? `withdraw:${key}` : '', withdrawn: dlvDone(key) === 'withdrawn', op,
    breaks: from && ver && from !== ver ? `#/services/${encodeURIComponent(svc)}/contract?compare=${encodeURIComponent(from)}..${encodeURIComponent(ver)}` : '',
  };
}

// handoverOf: a done step hands over to the next one (cold test 4 C2): the waiting decision of the same service and version
// in another environment, in words from the data ("Test is done; prod now needs your approval"); null when none waits
export function handoverOf(D: Pick<DecisionM, 'st' | 'svc' | 'ver' | 'env' | 'ns' | 'name'>, inbox: Pick<DeliveryInbox, 'held'> | null, envOf: (h: Held) => string): { text: string; href: string } | null {
  if (D.st !== 'done' || !D.ver) return null;
  const hs = (inbox?.held ?? []).filter((h) => h.service === D.svc && h.toVersion === D.ver && !(h.namespace === D.ns && h.name === D.name));
  const h = hs.find((x) => !x.readOnly) ?? hs[0];
  if (!h) return null;
  return { text: `${D.env.charAt(0).toUpperCase()}${D.env.slice(1)} is done; ${envOf(h)} now needs ${h.readOnly ? 'a person\'s approval' : 'your approval'}`, href: decisionHref(h.namespace, h.name) };
}

// the Operation as YAML for the Code view: the server's object, keys as the server names them
export function toYaml(v: unknown, ind = ''): string {
  if (v === null || v === undefined) return 'null';
  if (Array.isArray(v)) return v.length ? v.map((x) => `\n${ind}- ${toYaml(x, ind + '  ').replace(/^\n\s*/, '')}`).join('') : '[]';
  if (typeof v === 'object') { const e = Object.entries(v as object).filter(([, x]) => x !== undefined && x !== '' && x !== null); return e.length ? e.map(([k, x]) => `\n${ind}${k}: ${toYaml(x, ind + '  ')}`.replace(/: \n/, ':\n')).join('') : '{}'; }
  return typeof v === 'string' && (/^[\s\-?:,[\]{}#&*!|>'"%@`]|: |\s#|\s$/.test(v) || /^(true|false|null|~|[-+.\d][\d.eE+-]*)$/i.test(v) || !v) ? JSON.stringify(v) : String(v);
}

// ponytail: History pages of 200 Stages, at most 10 (2000 Stages); a decision past them reads as not found
async function inHistory(id: string): Promise<{ ns: string; name: string } | null> {
  const seen = new Set<string>();
  for (let offset = 0, i = 0; i < 10; i++) {
    const h = await api.deliveryHistory('', '', { limit: 200, offset }).catch(() => null);
    const sh = h?.histories?.find((x) => x.entries?.some((e) => e.operation === id));
    if (sh) return { ns: sh.namespace, name: id };
    for (const x of h?.histories ?? []) seen.add(x.namespace);
    if (!h?.page?.nextOffset) break;
    offset = h.page.nextOffset;
  }
  // the unfiltered history names only each Stage's newest change: an older one (a rollback's promote, an incident's first
  // step) is asked for by name in each namespace the history lists
  for (const ns of seen) {
    const A = await api.deliveryOperation(ns, id).catch(() => null);
    if (A?.operation) return { ns, name: id };
  }
  return null;
}
// The installation ladder's proposal as a decision page: what it adds, from what, and the confirmation.
const ladderId = (l: NonNullable<DeliveryInbox['ladder']>) => `ladder-${(l.proposal ?? []).map((r) => r.name).join('-')}`;
export const ladderHrefOf = (l: NonNullable<DeliveryInbox['ladder']>) => `#/delivery/decisions/${encodeURIComponent(ladderId(l))}`;
export function ladderDecision(l: NonNullable<DeliveryInbox['ladder']>, c: DeliveryCaller | null): DecisionM {
  const P = l.proposal ?? []; const names = P.map((r) => r.name).join(', '); const from = P.map((r) => r.source).join('; ');
  const may = !!l.canConfirm && !l.unread;
  return {
    ns: '', name: ladderId(l), title: `Add the ${names} environment`, svc: '', ver: '', env: names, stage: '', asOf: l.asOf, st: 'waiting',
    status: may ? 'Waiting for you.' : 'Waiting for a person.', why: `proposed from ${from}: confirm it`,
    where: [...new Set(P.map((r) => r.upstream).filter((u): u is string => !!u))].map((u) => ({ name: u, sub: 'it promotes from here', state: 'ok' })).concat(P.map((r) => ({ name: r.name, sub: `proposed from ${r.source}: confirm it`, state: 'unknown' }))),
    plan: [...P.map((r) => `Add ${r.name}${r.upstream ? ` after ${r.upstream}` : ' beside the ladder'}, from ${r.source}`), 'Services can promote into it through the gates its Stages declare'],
    impact: `No service moves now; ${names} becomes an environment that Stages can promote to.`,
    facts: [['Consumers', 'none: nothing promotes until a service opts in'], ['Proposal', short(l.proposalDigest)], ...(l.unread ? [['Ladder records', `read in part: ${l.unread}`] as [string, string]] : []), signerOf(c)],
    whyYou: may ? 'You may approve the installation ladder; the apiserver checks the signed confirmation when it is applied.' : l.unread ? `Nothing can be confirmed until the ladder records are read: ${l.unread}.` : 'The apiserver does not allow you to approve the installation ladder.',
    refusal: '', acts: may ? [[`ladder:${l.proposalDigest}`, 'Approve']] : [], withdraw: '', withdrawn: false, op: null, breaks: '',
    code: { title: `Ladder proposal ${names}`, ref: `environmentladder/${short(l.proposalDigest)}`, cmd: l.command, mcp: 'pacto_delivery_inbox', files: [{ name: 'ladder-proposal.yaml', kind: 'Ladder proposal', text: toYaml({ proposal: P, proposalDigest: l.proposalDigest, asOf: l.asOf, completeness: l.completeness }).trimStart(), nodiff: true }] },
    cmd: 'pacto delivery inbox',
  };
}
export async function readDecision(id: string): Promise<DecisionM | null> {
  const { model, inbox, env } = await readModel();
  if (id.startsWith('ladder-')) { const l = inbox?.ladder; if (!l?.proposal?.length || ladderId(l) !== id) return null; await readCaller(); return ladderDecision(l, caller); }
  // a concluded change leaves the inbox and the map: the namespace it was last read in, else the History page that lists it
  const at = locate(id, env, inbox) ?? (nsOf.has(id) ? { ns: nsOf.get(id)!, name: id } : await inHistory(id));
  if (!at) return null;
  const A = await api.deliveryOperation(at.ns, at.name).catch((e: { status?: number }) => { if (e.status === 404) return null; throw e; });
  if (!A?.operation) return null;
  const [blame, trust] = await Promise.all([(A.operation.spec.stage ? api.deliveryBlame(at.ns, A.operation.spec.stage) : Promise.resolve(null)).catch(() => null), cached('dlv:trust', () => api.deliveryTrust({ limit: 1 })).catch(() => null), readCaller()]);
  const item = inbox?.held?.find((x) => x.namespace === at.ns && x.name === at.name) ?? null;
  const D0 = decisionOf(A, model, env, blame, { caller, trust, item });
  // a decision that names no consumer says who the fleet sees calling the service (consumerWords)
  const D = D0 && !(A.operation.status.plan?.floor?.consumers?.length || item?.consumers?.length) ? decisionOf(A, model, env, blame, { callers: await fleetCallers(D0.svc), caller, trust, item }) : D0;
  return D && { ...D, refused: await refusedOn(A.operation, D.svc), next: handoverOf(D, inbox, envOfHeld) };
}

// ── a Stage's page: one service in one environment, where it comes from, where it is placed and its promotions ─────────
// level: the Stage's autonomy level as the read states it ('' when it states none); up and down are the autonomy
// operations one level either way (raise:<ns>/<stage>:<level>, the same planned and proposed ask as Next step up), '' at an end
// or with the level unknown (never a guessed level).
export type StageTarget = { label: string; sub: string; tone: string; ns: string; stage: string; level: string; up: string; down: string };
// one line of a Stage's history: rollback is true on the change that put ver back (the version it rolled back to)
export type Promo = { _muted?: boolean; ver: string; rollback: boolean; outcome: Outcome; by: string; date: string; rec: string };
export type StageM = {
  svc: string; env: string; asOf: string; completeness: string; running: string; tone: string; headline: string;
  // frozen: a person froze the Stage (nothing promotes into it until Unfreeze); null when Pacto reads no Stage
  frozen: boolean | null;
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

// The running artifact's lifecycle on one Stage in words: when it arrived, whether it verified here, its newest re-check,
// whether it was offered downstream and whether it is signed. An answer Pacto could not read stays out.
export function lifeOf(L: DeliveryLifecycle | null, ns: string, stage: string): string {
  const st = L?.stages?.find((x) => x.namespace === ns && x.stage === stage);
  if (!L || !st) return '';
  const arrived = st.events?.find((e) => e.role === 'arrived');
  const at = (t?: string) => localStamp(t);
  const out = [arrived ? `arrived ${at(arrived.finished || arrived.applied || arrived.since)}` : '', st.verified ? `verification ${st.verified.toLowerCase()}` : '', st.lastCheck ? 're-checked since' : '', st.offered ? 'offered downstream' : '', L.signature ? L.signature : ''].filter(Boolean);
  return `${L.version || short(L.digest)}: ${out.join(', ')}${st.completeness && st.completeness !== 'complete' ? ' (Pacto read only part of its history)' : ''}`;
}

export function stageOf(svc: string, envName: string, env: Env, H: DeliveryHistory | null, more: { life?: DeliveryLifecycle | null; progress?: DeliveryProgress | null } = {}): StageM {
  const rows = (env.environments ?? []).filter((r) => r.service === svc && r.environment === envName);
  const running = [...new Set(rows.map((r) => r.version || '').filter(Boolean))].join(', ');
  const targets = rows.map((r): StageTarget => {
    const t = targetOf(r);
    const tone = t.st === 'current' ? (r.verified ? 'ok' : 'unknown') : t.st === 'held' ? 'warn' : 'unknown';
    const i = LEVELS.indexOf(r.level ?? ''); const at = (j: number) => (i >= 0 && LEVELS[j] ? `raise:${r.namespace}/${r.stage}:${LEVELS[j]}` : '');
    return { label: `${t.name} · ${r.stage}`, sub: t.why || (r.verified ? `${r.version || 'running'} verified` : `${r.version || 'version unknown'} not verified yet`), tone, ns: r.namespace, stage: r.stage, level: i >= 0 ? r.level! : '', up: at(i + 1), down: at(i - 1) };
  });
  const bad = targets.find((t) => t.tone === 'warn') ?? targets.find((t) => t.tone === 'unknown');
  const up = rows.find((r) => r.upstream)?.upstream;
  const from = !up ? null : up.kind === 'stage' && up.environment ? { label: up.environment, sub: `the Stage ${up.namespace}/${up.stage}`, href: `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(up.environment)}` } : { label: 'artifact feed', sub: up.repository || 'its source repository' };
  const hist: Promo[] = [];
  for (const sh of H?.histories ?? []) for (const e of sh.entries ?? []) {
    if (e.type && !/promote|rollback|override/.test(e.type)) continue;
    hist.push({ ver: (e.to && H?.versions?.[e.to]) || short(e.to || ''), rollback: /rollback/.test(e.type || ''), outcome: outcomeOf(e), by: e.actorClass === 'controller' ? 'automatic' : e.actor || 'unknown', date: (e.finished || e.applied || e.since || '').slice(0, 10), rec: e.record || '' });
  }
  hist.sort((a, b) => b.date.localeCompare(a.date));
  return {
    svc, env: envName, asOf: env.asOf, completeness: env.completeness, running, found: rows.length > 0, frozen: rows.length ? rows.some((r) => !!r.frozen) : null,
    life: rows[0] ? lifeOf(more.life ?? null, rows[0].namespace, rows[0].stage) : '', progress: more.progress?.summary || '',
    tone: !rows.length ? 'unknown' : bad?.tone ?? 'ok', from, targets, hist,
    values: rows[0]?.applier?.values ?? '', pointer: rows[0]?.pointer ?? '',
    code: rows.length ? { title: `${svc} → ${envName}`, ref: `stage/${svc}/${envName}`, digest: digestOf(rows[0].contractRef || rows[0].revision), cmd: `pacto delivery status --service ${svc}`, mcp: 'pacto_delivery_environments', files: rows.map((r) => stageFile(svc, r)) } : null,
    headline: !rows.length ? `Pacto sees no Stage of ${svc} in ${envName}: unknown, not absent.` : bad ? `${bad.label}: ${bad.sub}` : `Running ${running || 'a version Pacto cannot name'}, verified in every placed target`,
  };
}

// the sha256 digest a digest-pinned ref (oci://…@sha256:…, or a fleet revision key name@sha256:…) names; undefined when none
const digestOf = (ref?: string) => (ref?.includes('@sha256:') ? ref.slice(ref.indexOf('@') + 1) : undefined);

// One Stage as the Code view shows it: the object the delivery read reports, its status as read
export function stageFile(svc: string, r: NonNullable<DeliveryEnvironments['environments']>[number]) {
  const { namespace, stage, service: _s, environment, offers: _o, ...status } = r;
  return { name: `${stage}.yaml`, kind: 'Stage', text: toYaml({ apiVersion: 'delivery.pacto.trianalab.io/v1', kind: 'Stage', metadata: { name: stage, namespace }, spec: { service: { name: svc }, environment }, status }).trimStart(), nodiff: true };
}

export async function readStage(svc: string, envName: string): Promise<StageM> {
  const env = await readEnvironments({ service: svc });
  const rows = (env.environments ?? []).filter((r) => r.service === svc && r.environment === envName);
  const r0 = rows[0], ver = r0?.version;
  const [H, life, progress] = r0 ? await Promise.all([
    api.deliveryHistory(r0.namespace, r0.stage).catch(() => null),
    ver ? api.deliveryLifecycle({ service: svc, version: ver }).catch(() => null) : null,
    api.deliveryProgress(r0.namespace, r0.stage).catch(() => null),
  ]) : [null, null, null];
  const budget = rows.find((r) => r.errorBudget)?.errorBudget;
  return { ...stageOf(svc, envName, env, H, { life, progress }), ...(budget ? { budget: budgetText(budget) } : {}) };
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
  return { refused: refusedTo || undefined, title: `Ask: ${p.stage} goes to ${levelWords(p.level)}`, plan: pl.next?.length ? pl.next : [`Predicted: ${pl.predicted}`], impact: pl.floor?.consumers?.length ? `${plural(pl.floor.consumers.length, 'consumer')} ${pl.floor.consumers.length === 1 ? 'decides' : 'decide'} the floor: ${pl.floor.consumers.join(', ')}.` : 'No consumer makes the floor.', why: pl.question || 'Anyone who may create an operation in this namespace can request it; the apiserver decides.', signed: true, done: `Asked: ${p.stage} to ${levelWords(p.level)}`, facts: [...(pl.verdicts ?? []).map((v) => [`${cap(gateWords(v.gate))} gate`, `${RESULT[v.result] ?? v.result}${v.message ? ': ' + v.message : ''}`] as [string, string]), ...waveFacts(pl)] };
}
// Undo inside the window writes nothing; once proposed, the request is withdrawn (delivery-cancel)
export const raiseConfirm = (id: string, propose = api.deliveryPropose): Done => {
  const p = parseP(id)!;
  return windowed(() => propose(reqOf(p)), { undoWritten: async (r) => { const n = (r as { metadata?: { name?: string } }).metadata?.name; if (n) await api.deliveryCancel(p.ns, n); }, fail: (e) => refused(e, id) });
};

// ── acting: Approve and Hold on a Needs-you row ─────────────────────────────
// The decision is written only after the 10 s undo window: Undo inside it writes nothing; a refusal after it (a person-only
// decision asked by an agent, an expired sign-in) shows in the toast.
// A decision the acting dialog can plan: an inbox row, or the operation a decision page reads.
// gates: the gates on the step it moves along, as its decision page read them (stepGatesOf)
type Pending = Pick<Held, 'namespace' | 'name' | 'service' | 'stage'> & Partial<Pick<Held, 'toVersion' | 'to' | 'question' | 'reason' | 'consumers' | 'owners' | 'type'>> & { gates?: Gate[] };
let held: Pending[] = [];
export const setHeld = (h: Pending[]) => { held = h; };
const remember = (h: Pending) => { held = [...held.filter((x) => x.namespace !== h.namespace || x.name !== h.name), h]; };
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
  const cw = consumerWords(isRaise(h.type), h.consumers?.length || callers === undefined ? h.consumers ?? [] : callers);
  const facts: [string, string][] = [['Consumers', cw.fact], ...(isRaise(h.type) && h.question ? [['Evidence', h.question] as [string, string]] : []), ['Stage', h.stage]];
  if (h.owners?.length) facts.push(['Owners', h.owners.join(', ')]);
  // a placement says whose approvals it waits for: the promoter's question, else its teams
  if (p.verb === 'approve' && isPromote(h.type)) facts.push(h.question ? ['Pacto asks', h.question] : ['Approvals', (h.owners?.length ? `one person in each of ${h.owners.join(', ')}` : 'one person other than the requester')]);
  // a raise moves nothing, so it waits at no step: the readiness gate it leaves in place is the one into production on the
  // service's ladder (the "Readiness gate ✓ 78, minimum 75 (production only)")
  if (isRaise(h.type)) { const l = last?.ladders.find((x) => x.id === last?.toks.find((t) => t.svc === h.service)?.lad) ?? last?.ladders[0]; const g = l && Object.entries(l.gates).find(([k]) => /prod/i.test(k.split('>')[1] ?? ''))?.[1].find((x) => x.type === 'readiness'); if (g) facts.push(['Readiness gate', `${GATE_ST[g.state] ?? g.state}: ${g.rule} (production only)`]); }
  facts.push(signerOf(caller));
  // the gates that apply to it, as its decision page lists them (decisionPlan adds the operation's own checks)
  const gs = gatesOfHeld(h), checks = isRaise(h.type) ? [] : changeGates(gs);
  const why = h.owners?.length ? `One person in each of these teams decides: ${h.owners.join(', ')}. You may answer for one of them.` : 'You did not propose it, and the apiserver allows you to decide it.';
  if (p.verb === 'withdraw') return { title: `Withdraw request: ${what} to ${to}`, plan: ['The request closes; nothing promotes', 'The signed record shows who withdrew it'], impact: 'Nothing changes where it runs now.', why: 'Whoever may delete the operation can withdraw it; the apiserver decides.', signed: true, done: `Withdrawn: ${what}`, facts, ...(checks.length ? { checks } : {}) };
  if (p.verb === 'hold') return { title: `Reject: ${what} does not go to ${to}`, plan: [`${what} stays where it is`, 'The decision is a signed record; anyone with the same rights can ask again'], impact: 'Nothing changes where it runs now.', why, signed: true, done: `Rejected by ${actor().name || 'you'}`, facts, ...(checks.length ? { checks } : {}) };
  if (isRaise(h.type)) return { title: `Approve: ${h.service || h.stage} reaches ${to} on its own`, plan: [`${h.service || h.stage} promotes into ${to} with no person once its gates pass`, ...(h.question ? [h.question] : [])], impact: `Future ${to} promotions of ${h.service || h.stage} run without a person after verification.`, why, signed: true, done: `Approved: ${h.service || h.stage} on its own to ${to}`, facts, ...(checks.length ? { checks } : {}) };
  return { title: `${p.verb === 'accept' ? 'Accept the unknown' : 'Approve'}: ${what} to ${to}`, plan: [`${what} moves into ${to}`, ...(h.reason ? [h.reason] : [])], impact: cw.impact, why, signed: true, done: p.verb === 'accept' ? `Accepted: ${what}` : `Approved by ${actor().name || 'you'}, starting in 10 s`, facts, ...(checks.length ? { checks } : {}) };
}

// The acting dialog's plan: where the map draws no step (a flat organization) the gates are the operation's own verdicts,
// named as the map names them (pacto.readiness is the Readiness gate).
const cap = (x: string) => x[0].toUpperCase() + x.slice(1);
// The decision's checklist, from the verdict source: the decision page and its confirm step both draw exactly this list,
// the gates on its step with the operation's own release check results (changeGates; a digest in a check's words reads
// as the version it names).
export function decisionChecklist(A: DeliveryOperation | null, gs: readonly Gate[] = []): Check[] {
  const op = A?.operation; if (!op) return [];
  const plan = op.status.plan; const ver = plan?.toVersion || '';
  return changeGates(gs, A.explanation?.verdicts ?? plan?.verdicts, op.status.question || plan?.question || '', (t) => questionWords(t, ver));
}
export async function decisionPlan(id: string, read = api.deliveryOperation): Promise<ActionPlan | null> {
  const p = parse(id); const h = p && held.find((x) => x.namespace === p.ns && x.name === p.name);
  const sp = planOf(id, h && !h.consumers?.length && h.service ? await fleetCallers(h.service) : undefined);
  if (!sp || !p || p.verb === 'withdraw') return sp;
  const cl = decisionChecklist(await read(p.ns, p.name).catch(() => null), h && !isRaise(h.type) ? gatesOfHeld(h) : []);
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
  const v = (d?: string) => (d && u.versions?.[d]) || short(d || '');
  if (!u.plan) return { title: `${W.rollBack} ${p.name}`, plan: [], impact: u.note || 'There is nothing to undo: the Stage no longer runs this change.', why: u.note || '', signed: false, done: 'Nothing to roll back' };
  return { title: `${W.rollBack} to ${v(u.plan.to)}: undoes ${p.name}${u.kind === 'promote' ? ' (a promote back)' : ''}`, plan: u.plan.next?.length ? u.plan.next : [`Predicted: ${u.plan.predicted}`], impact: u.note || '', why: 'Anyone who may create an operation in this namespace can propose the undo; the floor decides who approves.', signed: true, done: `Rollback proposed: ${p.name}`, facts: [signerOf(caller)] };
}

const WINDOW = 10000;
type Writes = { decide: (ns: string, name: string, d: 'approve' | 'reject' | 'accept-unknown') => Promise<unknown>; cancel: (ns: string, name: string) => Promise<unknown>; undo: (ns: string, name: string) => Promise<unknown> };
// the undo of a written decision: the server plans it (delivery-undo) and the plan is proposed as is; nothing planned is said.
// The propose asks what the server planned (UndoOf): reason "undo <name>", and a rollback bound to the change (undoes) or a
// promote back to the version it replaced (to): the intent digest binds them, so any other value is PlanStale
export async function undoWrite(ns: string, name: string) {
  const [u, A] = await Promise.all([api.deliveryUndo(ns, name), api.deliveryOperation(ns, name)]);
  if (!u.plan) throw new Error(u.note || 'there is nothing to undo');
  const how = u.kind === 'rollback' ? { undoes: name } : { to: u.plan.to };
  return api.deliveryPropose({ namespace: ns, stage: A.operation?.spec.stage ?? '', type: u.plan.type, ...how, reason: `undo ${name}`, intentDigest: u.plan.intentDigest } as never);
}
const WRITES: Writes = { decide: (ns, name, d) => api.deliveryDecide(ns, name, d), cancel: (ns, name) => api.deliveryCancel(ns, name), undo: undoWrite };
// The decision is written after the undo window. Undo inside it writes nothing; Undo once it is written asks the server for the
// undo (delivery-undo) and proposes it; an undo proposed by mistake is withdrawn with delivery-cancel.
export function confirmOf(id: string, w: Writes = WRITES): Done {
  const p = parse(id)!;
  let undone = false, written: Promise<unknown> | null = null;
  const write = () => (p.verb === 'withdraw' ? w.cancel(p.ns, p.name) : p.verb === 'undo' ? w.undo(p.ns, p.name) : w.decide(p.ns, p.name, p.verb === 'approve' ? 'approve' : p.verb === 'accept' ? 'accept-unknown' : 'reject'));
  const key = opKey(p.ns, p.name);
  if (p.verb !== 'undo') decide(p);
  const t = setTimeout(() => { if (!undone) { written = write(); written.then(() => { settled(key); toast(signedSaid(actor().name), 6000); }, (e: Error & { code?: string }) => { settled(key); refused(e, id); }); } }, WINDOW);
  return { undo: async () => {
    undone = true; clearTimeout(t);
    if (!written) { undecide(key); return; }
    const r = (await written) as { metadata?: { name?: string } } | undefined;
    if (p.verb === 'undo') { if (r?.metadata?.name) await w.cancel(p.ns, r.metadata.name); return; }
    if (p.verb !== 'withdraw') await w.undo(p.ns, p.name);
  } };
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
  // as a decision: written after the undo window, Undo inside it writes nothing
  let undone = false;
  const t = setTimeout(() => {
    if (undone) return;
    api.deliveryLadderConfirm(l.proposalDigest).then(() => { forget(); void loadInbox(); lmRefresh(); toast(signedSaid(actor().name), 6000); },
      // a host with no signing for a person: the command signs it, as whoever runs it
      (e: Error & { code?: string }) => toast(e.code === 'PersonSigningUnavailable' ? `Not signed: this dashboard signs nothing as you; run ${l.command}` : `Not done: ${e.message}`, 8000));
  }, WINDOW);
  return { undo: async () => { undone = true; clearTimeout(t); } };
}

// The kit's data-act hook: delivery answers its own ids and passes every other id on.
// del:withdraw:<ns>/<name> is the Withdraw of the delete-lifecycle dialog on a decision page: the same withdraw.
const prevPlan = actions.plan, prevConfirm = actions.confirm;
const undel = (id: string) => (id.startsWith('del:withdraw:') ? id.slice(4) : id);
// a decision opened from a page that did not read Delivery (a team's Needs you) reads the held changes and the
// caller first, so it plans as on Delivery
const heldRead = async (id: string) => { const p = parse(id); if (p && !held.some((x) => x.namespace === p.ns && x.name === p.name)) await Promise.all([readModel().catch(() => null), readCaller()]); return decisionPlan(id); };
// Home's Review lists the new environment to add too: a page that has not read Delivery reads the proposal first
const ladderRead = async (id: string) => { if (!ladderProposal) await Promise.all([readModel().catch(() => null), readCaller()]); return ladderPlan(id); };
actions.plan = async (i) => { const id = undel(i); return id.startsWith('ladder:') ? ladderRead(id) : id.startsWith('undo:') ? undoPlan(id) : parse(id) ? heldRead(id) : parseP(id) ? raisePlan(id) : prevPlan(id); };
actions.confirm = async (i) => { const id = undel(i); return id.startsWith('ladder:') ? ladderConfirm(id) : parse(id) ? confirmOf(id) : parseP(id) ? raiseConfirm(id) : prevConfirm(id); };
