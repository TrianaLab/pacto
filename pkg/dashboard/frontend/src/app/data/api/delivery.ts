// Delivery's data (#600, phase M8): the mockup's orgLadder, dlvModel, lmModel, needsYou and dlvHistory, filled from the
// generated SDK instead of its seed. The environments read (P37d) gives the ladders, the gates on each step, the changes
// moving and the temporary environments; the inbox gives what waits for a person; history and published give the other
// tabs. Nothing is invented: a figure the host does not answer stays out, an unknown stays unknown.
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryHistory, type DeliveryPublished } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { actions, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { toast } from '../../ui.svelte.ts';

type Env = DeliveryEnvironments;
type Row = NonNullable<Env['environments']>[number];
type Moving = NonNullable<Env['moving']>[number];
type Held = NonNullable<DeliveryInbox['held']>[number];

// One gate on a step, as the map draws it: its type (the icon), its short label, its state and its rule in words.
export type Gate = { type: string; label: string; state: string; rule: string; stages: number };
// One place an environment runs (a cluster, or a namespace on a host with none), worst state first.
export type Target = { name: string; group: string; st: 'current' | 'rolling' | 'held' | 'unknown'; why: string };
// One environment of the graph: its upstreams over every ladder, its targets and where it was read from.
export type Rung = { id: string; name: string; source: string; prov: string; ups: string[]; envs: Target[]; ladders: string[] };
export type Ladder = { id: string; name: string; colour: number; path: string[]; gates: Record<string, Gate[]>; services: number; provenance: string; source: string };
// One change on the map (the mockup's token): where it is (k: its environment, at: n inside it, c at the gate into it).
export type Tok = {
  id: string; svc: string; ver: string; st: 'moving' | 'running' | 'waiting' | 'held'; why: string; k: number; at: 'n' | 'c';
  from: string | null; lad: string; pi: number; prog?: { done: number; total: number }; you: boolean; key: string; href: string;
  pv: [string, string][]; ns: string; name: string;
};
export type Temp = { name: string; service: string; expires: string; expired: boolean; st: 'running' | 'expired' };
export type NeedsYou = { key: string; title: string; ev: string; acts: [string, string][]; href: string; held: boolean };
export type DlvModel = {
  asOf: string; completeness: string; flat: boolean; rungs: Rung[]; ladders: Ladder[]; temp: Temp[]; toks: Tok[];
  movingTotal: number; needs: NeedsYou[]; pacto: { namespace: string; stages: { service: string; environment: string; version: string; verified: boolean }[] } | null;
  hidden: number; unreadable: string[];
};
// One line of History: what moved where, how it ended and who signed it (the mockup's dlvHistory entry).
export type HEntry = { _muted?: boolean; at: string; text: string; svc: string; env: string; outcome: 'verified' | 'refused' | 'unverified' | ''; by: string; auto: boolean; ref: string; digest: string; cls: string; href: string };

// The gate's short label: the mockup's words (check, impact, readiness 70, soak 2h, person), read from its rule.
export function gateLabel(type: string, rule: string): string {
  if (type === 'readiness') { const m = rule.match(/(\d+)/); return m ? `readiness ${m[1]}` : 'readiness'; }
  if (type === 'soak') { const m = rule.match(/(\d+)\s*(h|m|min)/i); return m ? `soak ${m[1]}${m[2][0].toLowerCase()}` : 'soak'; }
  return type;
}

const ORDER = ['unknown', 'held', 'rolling', 'current'] as const;
// targetOf is one Stage row as the place it runs: held when frozen or failed, unknown when its hold is unknown.
function targetOf(r: Row): Target {
  const st: Target['st'] = r.heldUnknown ? 'unknown' : r.frozen || r.failed || r.paused ? 'held' : 'current';
  const why = r.frozen ? `held: ${r.frozenReason || 'frozen'}` : r.heldUnknown ? 'unknown: never counted as current' : r.failed ? 'held: its last change failed' : r.paused ? 'held: paused' : '';
  return { name: r.cluster || r.namespace, group: r.cluster ? `cluster ${r.cluster}` : `namespace ${r.namespace}`, st, why };
}

// The environment graph: every ladder's stations in order, then any environment no ladder passes through.
export function graphOf(env: Env): { rungs: Rung[]; ladders: Ladder[] } {
  const ladders: Ladder[] = (env.ladders ?? []).map((l) => ({
    id: l.id, name: l.name, colour: l.colour, path: l.stations ?? [], services: l.services, provenance: l.provenance, source: l.source,
    gates: Object.fromEntries((l.segments ?? []).map((s) => [`${s.from}>${s.to}`, (s.gates ?? []).map((g) => ({ type: g.type, label: gateLabel(g.type, g.rule), state: g.state, rule: g.rule, stages: g.stages }))])),
  }));
  const ids: string[] = [];
  const add = (id: string) => { if (id && !ids.includes(id)) ids.push(id); };
  ladders.forEach((l) => l.path.forEach(add));
  (env.environments ?? []).forEach((r) => add(r.environment));
  const rows = env.environments ?? [];
  const rungs = ids.map((id): Rung => {
    const on = ladders.filter((l) => l.path.includes(id));
    const first = on[0];
    // one target per place, its worst state
    const byName = new Map<string, Target>();
    for (const r of rows.filter((x) => x.environment === id)) {
      const t = targetOf(r); const o = byName.get(t.name);
      if (!o || ORDER.indexOf(t.st) < ORDER.indexOf(o.st)) byName.set(t.name, t);
    }
    return {
      id, name: id, source: first?.provenance ?? 'declared', prov: first?.source ?? 'declared by the Stages that run in it',
      ups: [...new Set(on.flatMap((l) => { const i = l.path.indexOf(id); return i > 0 ? [l.path[i - 1]] : []; }))],
      envs: [...byName.values()], ladders: on.map((l) => l.id),
    };
  });
  return { rungs, ladders };
}

const TOK_ST: Record<string, Tok['st']> = { moving: 'moving', verifying: 'running', waiting: 'waiting' };
const opKey = (ns: string, name: string) => `${ns}/${name}`;

// The changes on the map: one token per moving change, at the gate into its environment while it waits or moves along
// the step, inside it while it verifies. A change waiting for this person carries "needs you".
export function toksOf(moving: Moving[], rungs: Rung[], ladders: Ladder[], mine: Set<string>): Tok[] {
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
    return {
      id: `${m.service}@${m.version || m.name}`, svc: m.service, ver: m.version ?? '', st, why: m.reason || (st === 'waiting' ? 'waits for a person at the gate' : st === 'running' ? 'verifying' : `promoting to ${m.environment}`),
      k: idx.get(m.environment)!, at: st === 'running' || !from ? 'n' : 'c', from, lad: lad?.id ?? '', pi, prog: m.progress ? { done: m.progress.done, total: m.progress.total } : undefined,
      you: mine.has(key), key, href: `#/delivery/decisions/${encodeURIComponent(m.name)}`, pv, ns: m.namespace, name: m.name,
    };
  });
}

// What waits for this person: the inbox's held decisions they may answer, each with Approve and Hold.
export function needsOf(held: Held[]): NeedsYou[] {
  return held.filter((h) => !h.readOnly).map((h) => ({
    key: opKey(h.namespace, h.name),
    title: `${h.service}${h.toVersion ? ' ' + h.toVersion : ''} → ${h.to || h.stage}: ${h.question || 'waits for your decision'}`,
    ev: h.reason || '', held: false, href: `#/delivery/decisions/${encodeURIComponent(h.name)}`,
    acts: [[`approve:${opKey(h.namespace, h.name)}`, 'Approve'], [`hold:${opKey(h.namespace, h.name)}`, 'Hold']],
  }));
}

export function tempOf(env: Env): Temp[] {
  return (env.temporary ?? []).map((t) => ({ name: t.name, service: t.service, expires: t.expires ?? '', expired: !!t.expired, st: (t.expired ? 'expired' : 'running') as Temp['st'] })).sort((a, b) => a.expires.localeCompare(b.expires));
}

export function modelOf(env: Env, inbox: DeliveryInbox | null): DlvModel {
  const { rungs, ladders } = graphOf(env);
  const needs = needsOf(inbox?.held ?? []);
  const mine = new Set(needs.map((n) => n.key));
  return {
    asOf: env.asOf, completeness: env.completeness, flat: !ladders.length, rungs, ladders, temp: tempOf(env),
    toks: toksOf(env.moving ?? [], rungs, ladders, mine), movingTotal: env.movingTotal ?? 0, needs,
    pacto: env.pacto?.stages?.length ? { namespace: env.pacto.namespace, stages: env.pacto.stages.map((r) => ({ service: r.service, environment: r.environment, version: r.version ?? '', verified: r.verified })) } : null,
    hidden: env.hiddenClusters ?? 0, unreadable: env.unreadable ?? [],
  };
}

// History newest first: every Stage's records, each named by its service, the version it moved to and the environment.
export function historyOf(h: DeliveryHistory): HEntry[] {
  const out: HEntry[] = [];
  for (const sh of h.histories ?? []) for (const e of sh.entries ?? []) {
    const svc = sh.stage?.service?.name || sh.stage?.name || '';
    const env = sh.stage?.environment || '';
    const ver = (e.to && h.versions?.[e.to]) || '';
    const outcome: HEntry['outcome'] = e.outcome === 'Failed' || e.outcome === 'Rejected' || e.outcome === 'Errored' ? 'refused' : e.verification === 'Verified' ? 'verified' : e.outcome === 'Succeeded' ? 'unverified' : '';
    out.push({
      at: (e.finished || e.applied || e.since || '').slice(0, 16).replace('T', ' '), text: `${svc}${ver ? ' ' + ver : ''} → ${env}`, svc, env, outcome,
      by: e.actor || '', auto: e.actorClass === 'controller', ref: e.record || '', digest: e.to || '', cls: outcome === 'refused' ? 'h-err' : outcome === 'unverified' ? 'h-warn' : '',
      href: `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(env)}`,
    });
  }
  return out.sort((a, b) => b.at.localeCompare(a.at));
}

// The reads, cached per fleet snapshot (the poll empties the cache when the snapshot changes, so live updates re-read).
export const readModel = () => cached('dlv:model', async () => {
  const [env, inbox] = await Promise.all([api.deliveryEnvironments(), api.deliveryInbox().catch(() => null)]);
  setHeld(inbox?.held ?? []);
  return { model: modelOf(env, inbox), inbox };
});
export const readHistory = () => cached('dlv:history', () => api.deliveryHistory());
export const readPublished = () => cached('dlv:published', () => api.deliveryPublished());
// the refused publishes and promotes; null when they cannot be read (unknown, never "none")
export const readRefusals = () => cached('dlv:refusals', () => api.deliveryRefusals()).then((x) => x.refusals ?? [], () => null);
export type { DeliveryHistory, DeliveryPublished, DeliveryInbox };

// ── acting: Approve and Hold on a Needs-you row (the mockup's confirm-then-undo window) ─────────────────────────────
// The decision is written only after the 10 s undo window: Undo inside it writes nothing; a refusal after it (a person-only
// decision asked by an agent, an expired sign-in) shows in the toast.
let held: Held[] = [];
export const setHeld = (h: Held[]) => { held = h; };
const parse = (id: string) => { const m = id.match(/^(approve|hold):([^/]+)\/(.+)$/); return m ? { verb: m[1], ns: m[2], name: m[3] } : null; };

export function planOf(id: string): ActionPlan | null {
  const p = parse(id); if (!p) return null;
  const h = held.find((x) => x.namespace === p.ns && x.name === p.name);
  if (!h) return null;
  const what = `${h.service}${h.toVersion ? ' ' + h.toVersion : ''}`;
  const facts: [string, string][] = [['Consumers', h.consumers?.length ? h.consumers.join(', ') : 'none listed'], ['Stage', h.stage]];
  if (h.owners?.length) facts.push(['Owners', h.owners.join(', ')]);
  return p.verb === 'approve'
    ? { title: `Approve: ${what} to ${h.to || h.stage}`, plan: [`${what} moves into ${h.to || h.stage}`, ...(h.reason ? [h.reason] : [])], impact: h.consumers?.length ? `${h.consumers.length} consumers move with it.` : '', why: h.question || 'It waits for a person.', signed: true, done: `Approved: ${what}`, facts }
    : { title: `Hold: keep ${what} out of ${h.to || h.stage}`, plan: [`${what} stays where it is`, 'The decision is a signed record; anyone with the same rights can ask again'], impact: 'Nothing changes where it runs now.', why: h.question || 'It waits for a person.', signed: true, done: `Held: ${what}`, facts };
}

const WINDOW = 10000;
export function confirmOf(id: string, write = (ns: string, name: string, d: 'approve' | 'reject') => api.deliveryDecide(ns, name, d)): Done {
  const p = parse(id)!;
  let undone = false;
  const t = setTimeout(() => { if (!undone) void write(p.ns, p.name, p.verb === 'approve' ? 'approve' : 'reject').catch((e: Error & { code?: string }) => toast(`Not signed: ${e.code ? e.code + ': ' : ''}${e.message}`, 8000)); }, WINDOW);
  return { undo: async () => { undone = true; clearTimeout(t); } };
}

// The kit's data-act hook: delivery answers its own ids and passes every other id on.
const prevPlan = actions.plan, prevConfirm = actions.confirm;
actions.plan = async (id) => (parse(id) ? planOf(id) : prevPlan(id));
actions.confirm = async (id) => (parse(id) ? confirmOf(id) : prevConfirm(id));
