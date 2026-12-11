// The isometric scenes (#600 M15e) on real data: the service neighbourhood (service, contract and
// revision pages, Home's Details), one service's delivery ladder (ladderStack, shared by those scenes and the Stage
// page), one ladder on Build and a focused entity page's own focus() spec. Each reads what the page already read; a
// model the API does not answer (a producer, a registry, an agent) is left out, never invented, and a state Pacto cannot
// read is unknown, never fine.
import { pack, blocks, nameUnits, ladderStack, kindOfOffering, type Group, type INode, type IPlat, type IEdge, type Scene, type Rung, type St } from './geo.ts';
import { detailHref, withQ, complianceTone, plural } from '../kit/kit.ts';
import type { FocusSpec, FocusNode } from '../kit/Focus.svelte';
import type { ServiceModel, RingNode } from '../data/api/entity.ts';
import type { Gate } from '../data/api/delivery.ts';
import { groupCount, isSpecial, nodeVisibility, ribbonCount, type Lens, type MapGroup, type MapNode, type MapRibbon } from '../../lib/fleetMap/lens.ts';
import { nodeEmphasis, ribbonEmphasis, type Mode } from '../../lib/fleetMap/modes.ts';

const enc = encodeURIComponent;
// the page tones (kit.ts) as the four isometric states; anything unrecognised is unknown
const TONE: Record<string, St> = { err: 'breaking', warn: 'attention', unknown: 'unknown', inferred: 'unknown', none: 'unknown', ok: 'ok', reference: 'ok' };
export const toneSt = (t?: string): St => TONE[t ?? ''] ?? 'unknown';
const TC: Record<string, St> = { NonCompliant: 'breaking', Warning: 'attention', Unknown: 'unknown', Compliant: 'ok' };
const gateSt = (gs: Gate[]): St => (gs.some((g) => g.state === 'holding') ? 'attention' : gs.some((g) => g.state !== 'clear') ? 'unknown' : 'ok');
const tHref = (key: string) => `#/targets/${key.split('/').map(enc).join('/')}`;
type Builder = () => { nodes: INode[]; plats: IPlat[]; edges: IEdge[]; add: (o: INode) => INode };
const builder: Builder = () => { const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; return { nodes, plats, edges, add: (o) => { o.id = nodes.length; nodes.push(o); return o; } }; };

export type DlvSvc = Pick<ServiceModel, 'name' | 'version' | 'targets' | 'dlv'>;
const CW: Record<string, number> = { NonCompliant: 0, Warning: 1, Unknown: 2, Compliant: 3 };
// the environments of a service's ladder in its promotion order (then any it runs in off the ladder), and the gates on the
// step into each: the ladder's own gates, never one when the rungs come from its targets (no Stage applies a gate)
function rungEnvs(d: NonNullable<DlvSvc['dlv']>) {
  const path = d.ladder?.path ?? [];
  const envs = [...new Set([...path.filter((e) => d.rows.some((r) => r.env === e)), ...d.rows.map((r) => r.env)])];
  const gatesInto = (i: number): Gate[] => { if (!i || !d.ladder) return []; const pi = path.indexOf(envs[i]); return d.ladder.gates[`${pi > 0 ? path[pi - 1] : envs[i - 1]}>${envs[i]}`] ?? []; };
  return { envs, gatesInto };
}
/* ── One service's ladder in two dimensions (the service page, #600 M15h): each environment rung in promotion order, the
   gate on the step into it, the version and compliance of what runs there and its clusters; each rung opens its Stage, or
   its target when no Stage of the service is read. The same delivery read the isometric rungs and the Stage page draw. ── */
export type LadRow = { env: string; href: string; stage: boolean; vers: string[]; comp: string; held: boolean; unknown: boolean; gate: { label: string; tone: string } | null; clusters: { name: string; href: string }[] };
export function ladderRows(m: DlvSvc): { from: 'stages' | 'targets'; why: string; ladder: string; rows: LadRow[] } | null {
  const d = m.dlv; if (!d?.rows.length) return null;
  const { envs, gatesInto } = rungEnvs(d); const viaT = d.from === 'targets';
  const rows = envs.map((env, i): LadRow => {
    const rs = d.rows.filter((r) => r.env === env), ts = m.targets.filter((t) => t.env === env), gs = gatesInto(i);
    // the worst compliance of what runs there; no target read there is unknown, never compliant
    const comp = ts.length ? ts.map((t) => t.comp).sort((a, b) => (CW[a] ?? 2) - (CW[b] ?? 2))[0] : 'Unknown';
    return { env, stage: !viaT, href: !viaT ? `#/stages/${enc(m.name)}/${enc(env)}` : ts[0] ? tHref(ts[0].key) : '', vers: [...new Set([...rs.map((r) => r.ver), ...ts.map((t) => t.version)].filter(Boolean))], comp,
      held: rs.some((r) => r.held), unknown: rs.some((r) => r.unknown),
      gate: gs.length ? { label: gs.map((g) => g.label).join(', '), tone: gs.some((g) => g.state === 'holding') ? 'warn' : gs.every((g) => g.state === 'clear') ? 'ok' : 'unknown' } : null,
      clusters: [...new Set(rs.map((r) => r.cluster))].map((c) => ({ name: c, href: c === 'this cluster' ? '' : detailHref('cl', c) })) };
  });
  return { from: d.from, why: d.why, ladder: d.ladder?.name ?? '', rows };
}
/* ── One service's delivery ladder as ladderStack rungs, shared by the service, contract and revision scenes and the
   Stage page: its environments in the ladder's promotion order, each with its Stages, the clusters they run on and the
   targets running there (opt.targets), the gates on the ladder's step into each, and where this revision stands now.
   When no Stage of the service is read, the rungs are where its targets run: no Stage, no gate, each rung its targets. ── */
export function deliveryRungs(m: DlvSvc, opt: { ver?: string; targets?: ServiceModel['targets'] } = {}) {
  const d = m.dlv; if (!d?.rows.length) return null;
  const { envs, gatesInto } = rungEnvs(d); const viaT = d.from === 'targets';
  // a cluster reads fine only when a target on it reports its state
  const clNode = (c: string): INode => { const seen = m.targets.some((t) => t.cluster === c && t.comp !== 'Unknown'); return { kind: 'cluster-member', name: c, state: seen ? 'ok' : 'unknown', sub: seen ? 'cluster member' : 'cluster member: no target on it reports its state', href: c === 'this cluster' ? null : detailHref('cl', c), kl: 'cluster-member' }; };
  const L = ladderRows(m)!.rows;
  const rungs: Rung[] = envs.map((env, i) => {
    const rows = d.rows.filter((r) => r.env === env); const gs = gatesInto(i); const lr = L[i]; const v = lr.vers.length ? `runs v${lr.vers.join(', v')} · ` : '';
    const st: St = viaT ? TC[lr.comp] ?? 'unknown' : rows.some((r) => r.unknown) ? 'unknown' : rows.some((r) => r.held) ? 'attention' : 'ok';
    return {
      env: viaT ? { kind: 'environment', name: env, state: st, sub: `${v}environment its targets report; no Stage delivers it`, href: lr.href || null, act: 'Select to open its target', kl: 'environment' }
        : { kind: 'environment', name: env, state: st, sub: `${v}environment on the platform map`, href: '#/build/environments', kl: 'environment' },
      gate: gs.length ? { kind: 'policy', name: gs.length > 1 ? `${gs[0].label} +${gs.length - 1}` : gs[0].label, state: gateSt(gs), sub: `gate before ${env}`, href: '#/build/environments', act: 'Select to open the gates of this ladder', kl: 'policy' } : null,
      stages: viaT ? [] : rows.map((r) => ({ n: { kind: 'stage', name: rows.length > 1 ? `${env} (${r.cluster})` : env, state: r.unknown ? 'unknown' : r.held ? 'attention' : 'ok', sub: r.held ? 'Stage: holds a change' : 'Stage', href: `#/stages/${enc(m.name)}/${enc(env)}`, act: 'Select to open this Stage', kl: 'Stage' } as INode, cluster: r.cluster })),
      clusters: [...new Set(rows.map((r) => r.cluster))].map(clNode), targets: [], moreHref: lr.href || undefined,
    };
  });
  (opt.targets || (viaT ? m.targets : [])).forEach((t) => { const r = rungs.find((x) => x.env.name === t.env); if (!r) return; if (!r.clusters!.some((x) => x.name === t.cluster)) r.clusters!.push(clNode(t.cluster));
    r.targets!.push({ cluster: t.cluster, n: { kind: 'target', name: t.name, state: TC[t.comp] ?? 'unknown', kl: `target · ${t.env}`, sub: `${t.version || 'a version you cannot see'} on ${t.cluster}`, href: tHref(t.key) } }); });
  // where this revision stands now: the highest rung with a target running it
  const ver = String(opt.ver || m.version).replace(/^v/, '');
  const now = Math.max(-1, ...m.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver).map((t) => rungs.findIndex((r) => r.env.name === t.env)));
  return { rungs, now, nowLabel: now < 0 ? '' : `now · v${ver}`, label: d.ladder ? `Ladder ${d.ladder.name}` : 'Ladder', lad: d.ladder };
}

/* ── Service neighbourhood: callers, the service, its dependencies, the offerings it consumes and who provides them,
   delivery and clusters; on request one more hop on each side. Callers and callees group by domain (or by team) on compact platforms
   (blocks: a grid per platform, the platforms in rows and columns), worst first; past MAXC a side draws an aggregate
   "+N more" model that lists the rest in the side panel. Conduits run in the lanes between model rows and between
   blocks, so a conduit never crosses a model; a label another conduit of its side already says waits for hover. ── */
type X = RingNode & { external?: boolean; group?: string; compatibility?: string; recon?: string; team?: string; owner?: string; copy?: boolean };
// a call's label and class: the range it accepts, and a call a source observed that no contract declares is inferred
// (dotted, muted), never drawn as a declared one
const callOf = (c: { compatibility?: string; recon?: string }, cls: string) => (c.recon === 'observed' ? { cls: `${cls} inferred`, label: 'inferred' } : { cls, label: c.compatibility ? `accepts ${c.compatibility}` : 'calls' });
const MAXC = 16;
const RANK: Record<St, number> = { breaking: 0, attention: 1, unknown: 2, ok: 3 };
// the models a side draws, worst first when it overflows, and the rest its aggregate lists
function sideOf<T>(list: T[], st: (x: T) => St, max = MAXC): { shown: T[]; rest: T[] } {
  if (list.length <= max) return { shown: list, rest: [] };
  const s = [...list].sort((a, b) => RANK[st(a)] - RANK[st(b)]);
  return { shown: s.slice(0, max - 1), rest: s.slice(max - 1) };
}
// groups by domain; past four groups, the domains with one model share one platform
// by team (the fleet view grouped by team): the owner the graph read, or "owner not read", never a guess
function domainGroups(list: X[], nodeOf: (x: X) => INode, by: 'domain' | 'team' = 'domain'): Group[] {
  const keyOf = (x: X) => x.group ?? (by === 'team' ? x.team || x.owner || (x.external ? 'no owner' : 'owner not read') : x.domain || 'no domain');
  const g = new Map<string, X[]>(); list.forEach((x) => { const k = keyOf(x); (g.get(k) || g.set(k, []).get(k)!).push(x); });
  let gs = [...g].map(([label, l]) => ({ label, l }));
  const many = by === 'team' ? 'teams' : 'domains';
  if (gs.length > 4) { const one = gs.filter((x) => x.l.length === 1); if (one.length > 1) gs = [...gs.filter((x) => x.l.length > 1), { label: `${one.length} ${one.length === gs.length ? '' : 'other '}${many}`, l: one.flatMap((x) => x.l) }]; }
  return gs.map(({ label, l }) => ({ label, ns: l.map(nodeOf), extra: { count: l.length } }));
}
export function neighbourhood(m: ServiceModel, opt: { ver?: string; state?: St; targets?: ServiceModel['targets']; far?: boolean; by?: 'domain' | 'team' | 'env' } = {}): Scene {
  const { nodes, plats, edges, add } = builder();
  const SP = 2.9, PAD = 1.3, GAP = 3.2, H = SP / 2;
  const more: NonNullable<Scene['more']> = {};
  const domOf = (x: X) => x.domain || (x.group && x.group !== 'Outside your fleet' ? 'domain not read' : 'no domain');
  const stOf = (x: X): St => (x.external ? 'ok' : toneSt(x.inferred ? 'inferred' : x.state));
  const sv = (x: X, extra: Partial<INode> = {}) => add({ kind: x.external ? 'external' : 'service', name: x.name, state: stOf(x), sub: x.external ? 'external system' : x.inferred ? `${domOf(x)} · inferred: no contract yet` : domOf(x), href: x.href ?? detailHref(x.external ? 'ext' : 'svc', x.name), ...extra });
  // a side: its drawn models on a block at x0, its aggregate on its own platform, and the node each name is drawn as
  const block = (list: X[], x0: number, what: string, note = '', y0 = 0) => {
    const { shown, rest } = sideOf(list, stOf); const at = new Map<string, INode>();
    // by environment, a model stands in each environment it runs in; its copies after the first are keyed name<TAB>env in
    // at, so each draws its own conduit and a lookup by name finds the first
    const envd = opt.by === 'env' ? shown.flatMap((x): X[] => { const es = x.group ? [] : m.runsIn?.[x.name] ?? []; return es.length ? es.map((group, i) => ({ ...x, group, copy: i > 0 })) : [{ ...x, group: x.group ?? 'Where it runs is not read' }]; }) : shown;
    const gs = domainGroups(envd, (x) => { const n = sv(x); at.set(x.copy ? `${x.name}\t${x.group}` : x.name, n); return n; }, opt.by === 'team' ? 'team' : 'domain');
    if (rest.length) {
      const key = `${what}:${nodes.length}`, worst = rest.map(stOf).sort((a, b) => RANK[a] - RANK[b])[0];
      const agg = add({ kind: 'service', name: `+${rest.length.toLocaleString('en-US')} more`, state: worst, sub: `${plural(rest.length, what.replace(/s$/, ''), what)} not drawn`, act: 'Select to list them', href: null, more: key });
      rest.forEach((x) => at.set(x.name, agg));
      more[key] = { title: `${plural(rest.length, 'more ' + what.replace(/s$/, ''), 'more ' + what)}`, items: rest.map((x) => ({ name: x.name, href: x.href ?? detailHref(x.external ? 'ext' : 'svc', x.name), sub: x.external ? 'external system' : domOf(x), state: stOf(x) })), ...(note ? { note } : {}) };
      gs.push({ label: `More ${what}`, ns: [agg] });
    }
    const b = blocks(gs, x0, y0, SP, PAD); plats.push(...b.plats); return { ...b, at, x0, y0 };
  };
  // a label another conduit of the same side already says waits for hover
  const said = new Set<string>(); const once = (side: string, e: IEdge) => { const k = `${side}:${e.label}`; if (e.label && said.has(k)) e.hover = true; said.add(k); edges.push(e); };
  // a model the graph read names no domain for has its domain unread, never "no domain": it groups under what it is
  const unread = (l: RingNode[], group: string): X[] => l.map((x) => (x.domain ? x : { ...x, group }));
  const own = (x: X): X => (x.team || !m.owners?.[x.name] ? x : { ...x, team: m.owners[x.name] });
  const consAll: X[] = [...m.consumers, ...unread(m.seenCallers ?? [], 'Observed callers')].map(own);
  const unres = m.deps.filter((d) => d.unresolved); const depsAll = m.deps.filter((d) => !d.unresolved);
  const deps = depsAll.filter((d) => !d.ext); const exts = depsAll.filter((d) => d.ext);
  const F = opt.far && m.far ? m.far : null;
  const hidden = m.hiddenConsumers ? `${plural(m.hiddenConsumers, 'more caller')} you cannot see.` : '';
  // the callers, and in front of them the callers of its callers (one more hop), so the drawing grows in depth, not in a line
  const xC = 0;
  const c0 = block(consAll, xC, 'callers', hidden);
  const fc = F?.callers.length ? block(unread(F.callers, 'Callers of callers'), xC, 'callers of callers', F.callersTotal > F.callers.length ? `${(F.callersTotal - F.callers.length).toLocaleString('en-US')} more Pacto does not list here: open a caller to see its callers.` : '', c0.h + GAP) : null;
  const W0 = xC + Math.max(c0.w, fc?.w ?? 0);
  // the service on its domain platform, its owner and the golden path it came from; the bus row runs at me.y
  const C1 = W0 + GAP;
  const me = sv({ name: m.name, state: m.state, domain: m.domain }, { sel: true, sub: `${m.team || 'no owner'} · ${m.domain || 'no domain'}`, kl: opt.ver ? `revision ${opt.ver}${opt.ver === m.version ? ' · running' : ''}` : `contract v${m.version || '?'}`, ...(opt.state ? { state: opt.state, kind: 'revision', name: `${m.name} ${opt.ver}` } : {}) }); me.x = C1 + PAD; me.y = -1.2;
  const team = add({ kind: 'owner', name: m.team || 'no owner', state: m.team ? 'ok' : 'attention', sub: 'owner', href: detailHref('team', m.team), kl: 'owner', x: me.x, y: me.y + SP });
  const gp = m.origin ? add({ kind: 'golden-path', name: m.origin.path, state: 'ok', sub: `created from ${m.origin.revision}`, href: `#/golden-paths/${enc(m.origin.path)}`, kl: 'golden path', x: me.x + SP, y: me.y + SP }) : null;
  plats.push({ x: C1, y: me.y - PAD, w: Math.max(SP + 2 * PAD, nameUnits(m.domain || 'no domain')), d: SP + 2 * PAD + 0.5, label: m.domain || 'no domain' });
  // its dependencies, then one more hop, then what is outside the fleet
  const C2 = C1 + Math.max(SP + 2 * PAD, nameUnits(m.domain || 'no domain')) + GAP;
  const depX: (X & { d: (typeof deps)[number] })[] = deps.map((d) => ({ d, name: d.name, state: d.status ? complianceTone(d.status) : 'unknown', domain: d.domain, compatibility: d.compatibility, recon: d.recon, team: d.owner || m.owners?.[d.name] }));
  const c2 = block(depX, C2, 'dependencies');
  const fe = F?.callees.length ? block(unread(F.callees, 'Dependencies of dependencies'), C2, 'dependencies of dependencies', F.calleesTotal > F.callees.length ? `${(F.calleesTotal - F.callees.length).toLocaleString('en-US')} more Pacto does not list here: open a dependency to see its dependencies.` : '', c2.h + GAP) : null;
  const C3 = C2 + Math.max(c2.w, fe?.w ?? 0) + GAP;
  const outX: X[] = [...exts.map((d) => ({ name: d.name, external: true, group: 'Outside your fleet' })), ...unres.map((d) => ({ name: d.name, state: 'err', group: 'Outside your fleet', href: '' }))];
  const c3 = outX.length ? block(outX, C3, 'outside the fleet') : null;
  c3?.plats.forEach((p) => (p.out = true));
  // unresolved: no service provides it, so it opens nothing
  unres.forEach((d) => { const n = c3!.at.get(d.name)!; if (n.more) return; Object.assign(n, { sub: 'unresolved: no service in your fleet provides it', kl: 'unresolved', href: null, state: 'breaking' }); });
  // routes: a model leaves along the lane under its row, so a conduit never crosses a model
  const rowL = (n: INode) => n.y! + H;
  const fromLeft = (n: INode, L: number, to: INode) => [[n.x!, n.y!], [n.x!, rowL(n)], [L, rowL(n)], [L, to.y!], [to.x!, to.y!]];
  const toRight = (L: number, n: INode) => [[me.x!, me.y!], [L, me.y!], [L, rowL(n)], [n.x!, rowL(n)], [n.x!, n.y!]];
  const drawnOnce = (at: Map<string, INode>) => { const seen = new Set<INode>(); return [...at].filter(([, n]) => !seen.has(n) && seen.add(n)); };
  drawnOnce(c0.at).forEach(([name, n]) => { const c = consAll.find((x) => x.name === name.split('\t')[0])!; once('in', { path: fromLeft(n, W0 + GAP / 2, me), ...(n.more ? { cls: 'called', label: '' } : callOf(c, 'called')), ids: `${n.id} ${me.id}` }); });
  drawnOnce(c2.at).forEach(([name, n]) => { const { d } = depX.find((x) => x.name === name.split('\t')[0])!; const brk = n.state === 'breaking' || d.rangeStatus === 'out-of-range'; once('out', { path: toRight(C2 - GAP / 2, n), ...(n.more ? { cls: 'calls', label: '' } : callOf(d, brk ? 'breaking' : 'calls')), ids: `${me.id} ${n.id}` }); });
  if (c3) drawnOnce(c3.at).forEach(([, n]) => once('ext', { path: toRight(C3 - GAP / 2, n), cls: n.kind === 'external' ? 'calls' : 'breaking', label: n.more ? '' : n.kind === 'external' ? 'calls out' : 'unresolved', ids: `${me.id} ${n.id}` }));
  // one more hop: a caller's caller leaves along its row lane to the lane outside the callers' left edge and enters its
  // caller from the lane under that caller's row; a dependency's dependency is reached the same way on the right
  const LF = xC - GAP / 2, LG = C3 - GAP / 2;
  if (F && fc) F.links.forEach(([a, b]) => { const f = fc.at.get(a), n = c0.at.get(b); if (!f || !n) return; once('far-in', { path: [[f.x!, f.y!], [f.x!, rowL(f)], [LF, rowL(f)], [LF, rowL(n)], [n.x!, rowL(n)], [n.x!, n.y!]], cls: 'called', label: 'calls', ids: `${f.id} ${n.id}` }); });
  if (F && fe) F.links.forEach(([a, b]) => { const n = c2.at.get(a), g = fe.at.get(b); if (!n || !g) return; once('far-out', { path: [[n.x!, n.y!], [n.x!, rowL(n)], [LG, rowL(n)], [LG, rowL(g)], [g.x!, rowL(g)], [g.x!, g.y!]], cls: 'calls', label: 'calls', ids: `${n.id} ${g.id}` }); });
  edges.push({ path: [[team.x!, team.y!], [me.x!, me.y!]], cls: 'other', label: 'owns', ids: `${team.id} ${me.id}` });
  if (gp) edges.push({ path: [[gp.x!, gp.y!], [gp.x!, me.y! + 0.45], [me.x!, me.y! + 0.45]], cls: 'other', label: 'created from', ids: `${gp.id} ${me.id}` });
  // back rows: the offerings it consumes and the services that provide them (its claims)
  const yBus1 = me.y! - PAD - 1.4;
  const offNames = [...new Set(m.claims.map((c) => c.offering))];
  if (offNames.length) {
    const PH: Record<string, St> = { ready: 'ok', provisioning: 'attention', requested: 'attention', deleting: 'attention', failed: 'breaking' };
    // the offerings and providers rows: a conduit enters each model through the platform's front face, so the name runs past the last
    const offs = offNames.map((o) => { const c = m.claims.find((x) => x.offering === o)!; return add({ kind: kindOfOffering(o), name: o, state: PH[c.phase] ?? 'unknown', sub: `offering · claim ${c.phase}`, href: detailHref('off', o), kl: 'offering' }); });
    const po = pack(offs, C1, 0, offs.length); po.y = yBus1 - 1.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); plats.push({ ...po, w: po.w - PAD + 0.5 + nameUnits('Offerings it consumes'), label: 'Offerings it consumes' });
    offs.forEach((n) => edges.push({ path: [[me.x!, me.y!], [me.x!, yBus1], [n.x!, yBus1], [n.x!, n.y!]], cls: 'consumes', label: 'consumes', ids: `${me.id} ${n.id}` }));
    const pn = [...new Set(m.claims.map((c) => c.provider).filter(Boolean))];
    if (pn.length) {
      const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', sub: 'provides an offering it consumes', href: detailHref('svc', p), kl: 'provider' }));
      const yBus2 = po.y - 1.4; const pp = pack(prods, C1, 0, prods.length); pp.y = yBus2 - 1.4 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, w: pp.w - PAD + 0.5 + nameUnits('Providers'), label: 'Providers' });
      offs.forEach((o) => { const c = m.claims.find((x) => x.offering === o.name)!; const pr = prods[pn.indexOf(c.provider)]; if (pr) edges.push({ path: [[pr.x!, pr.y!], [pr.x!, yBus2], [o.x!, yBus2], [o.x!, o.y!]], cls: 'provisions', label: 'provides', ids: `${pr.id} ${o.id}` }); });
    }
  }
  // front: delivery as one nested composition (ladderStack), under the service, which a conduit joins to its ladder: the ladder, its
  // environment rungs with their Stages, clusters and targets, the gates on the steps, and where this revision stands now
  const dl = deliveryRungs(m, opt);
  if (dl) {
    const front = me.y! - PAD + SP + 2 * PAD + 0.5; const y0 = Math.max(front, fe ? fe.y0 + fe.h : c2.h, c3?.h ?? 0) + 1.4; // only the blocks the ladder runs under
    const { head } = ladderStack({ add, plats, edges, x0: C1 - 0.35, y0, ...dl,
      ladder: { kind: 'ladder', name: dl.lad?.name || 'no ladder read', state: dl.lad ? 'ok' : 'unknown', sub: 'the ladder this service follows', href: dl.lad ? withQ('#/build', { focus: 'ladder:' + dl.lad.id }) : null, act: 'Select to open this ladder', kl: 'ladder' } });
    // the service follows the ladder: a conduit between the owner and the golden path down to the ladder, never a slab
    // with nothing on it bridging the gap the dependency columns leave
    const lx = me.x! + SP / 2; edges.push({ path: [[me.x!, me.y!], [lx, me.y!], [lx, head.y!], [head.x!, head.y!]], cls: 'delivers', label: 'follows', ids: `${me.id} ${head.id}` });
  }
  const agg = Object.keys(more).length;
  return { nodes, plats, edges, more, far: !!(m.far && (m.far.callers.length || m.far.callees.length)), label: `Neighbourhood of ${m.name} as an isometric diagram: ${nodes.length} models`,
    note: `${plural(nodes.length, 'model')} on ${plural(plats.length, 'platform')}${agg ? '; select a +N more model to list the rest' : ''}.${hidden ? ' ' + hidden : ''} Drag to pan, scroll or + and − to zoom.` };
}

/* ── One service's Stages (the Stage page): the same ladder the service scenes draw, expanded to every cluster and every
   target. The service heads it; each environment rung opens that Stage. ── */
export function stagesScene(m: DlvSvc & { state: string }): Scene {
  const { nodes, plats, edges, add } = builder();
  const dl = deliveryRungs(m, { targets: m.targets }); if (!dl) return { nodes, plats, edges, label: `${m.name} has no Stages`, note: `${m.name} declares no Stages.` };
  const viaT = m.dlv!.from === 'targets';
  if (!viaT) dl.rungs.forEach((r) => Object.assign(r.env, { href: `#/stages/${enc(m.name)}/${enc(r.env.name)}`, act: 'Select to open this Stage', sub: `Stage ${m.name} → ${r.env.name}` }));
  ladderStack({ add, plats, edges, ...dl, expanded: true, ladder: { kind: 'service', name: m.name, state: toneSt(m.state), sub: `contract v${m.version || '?'}`, href: detailHref('svc', m.name), sel: true } });
  return { nodes, plats, edges, label: `${m.name} along its Stages`, note: `${m.name}: ${dl.rungs.map((r) => r.env.name).join(', ')}, every cluster and target. ${viaT ? m.dlv!.why + ' Select an environment to open its target.' : 'Select an environment to open its Stage.'}` };
}

/* ── Build, one ladder (the 2D drill ?focus=ladder:<id>): its environments climb in order, its gates stand on the steps
   between them, and the blocks it offers sit behind it: offerings and the services that provide them. ── */
export type LadIn = { id: string; name: string; path: string[]; gates: Record<string, Gate[]>; services: number };
export type RungIn = { id: string; name: string; envs: { name: string; st: string }[] };
export type OffIn = { n: string; v: string; life: string; prov: string; src: string; producer?: string };
export function ladderScene(lad: LadIn, rungs: RungIn[], offerings: OffIn[]): Scene {
  const { nodes, plats, edges, add } = builder(); const PAD = 1.3, GX = 1.6;
  const st = (r?: RungIn): St => (r?.envs.some((e) => e.st === 'held') ? 'attention' : r?.envs.some((e) => e.st === 'unknown') ? 'unknown' : 'ok');
  const R: Rung[] = lad.path.map((env, i) => { const r = rungs.find((x) => x.id === env || x.name === env); const gs = i ? lad.gates[`${lad.path[i - 1]}>${env}`] ?? [] : [];
    const cls = [...new Set((r?.envs ?? []).map((e) => e.name))];
    return { env: { kind: 'environment', name: r?.name || env, state: st(r), kl: 'environment', sub: r ? 'environment' : 'environment Pacto read no Stage in', href: withQ('#/build', { focus: 'env:' + env }), act: 'Select to open this environment' },
      gate: gs.length ? { kind: 'policy', name: gs.length > 1 ? `${gs[0].label} +${gs.length - 1}` : gs[0].label, state: gateSt(gs), kl: 'policy', sub: `gate before ${env}`, href: '#/build/environments', act: 'Select to open the gates of this ladder' } : null,
      clusters: cls.map((c) => ({ kind: 'cluster-member', name: c, state: (r!.envs.find((e) => e.name === c)!.st === 'unknown' ? 'unknown' : 'ok') as St, kl: 'runs on', sub: 'cluster member', href: detailHref('cl', c) })) }; });
  ladderStack({ add, plats, edges, rungs: R, ladder: { kind: 'ladder', name: lad.name, state: 'ok', kl: `ladder · ${lad.services.toLocaleString('en-US')} services follow it`, sub: `${lad.path.length} steps`, href: '#/build/environments', act: 'Select to edit this ladder' } });
  const offered = offerings.filter((o) => o.prov !== 'inferred');
  if (offered.length) {
    const offs = offered.map((o) => add({ kind: kindOfOffering(o.n), name: o.n, state: o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok', kl: 'offering', sub: `${o.v || 'no version'} · ${o.life || 'active'}`, href: detailHref('off', o.n), act: 'Select to open the offering' }));
    const po = pack(offs, 3.6 + GX, 0, offs.length, 3.4, PAD); po.y = -3.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); plats.push({ ...po, w: po.w - PAD + 0.5 + nameUnits('Offerings on this ladder'), label: 'Offerings on this ladder' });
    // who provides each: the services its consumable names, else the producer the fleet read; one Pacto cannot name is left out
    const provOf = (o: OffIn) => (o.src.startsWith('provided by ') ? o.src.slice(12).split(', ')[0] : o.producer || '');
    const pn = [...new Set(offered.map(provOf).filter(Boolean))];
    if (pn.length) {
      const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', kl: 'provider', sub: 'provides an offering on this ladder', href: '#/sources', act: 'Select to open producers in Data sources' }));
      const yBus = po.y - 1.3; const pp = pack(prods, po.x, 0, prods.length, 3.4, PAD); pp.y = yBus - 1.3 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, w: pp.w - PAD + 0.5 + nameUnits('Providers'), label: 'Providers' });
      offs.forEach((o, i) => { const pr = prods[pn.indexOf(provOf(offered[i]))]; if (!pr) return; const ly = yBus + (i % 3) * 0.25 - 0.25; edges.push({ path: [[pr.x!, pr.y!], [pr.x!, ly], [o.x!, ly], [o.x!, o.y!]], cls: 'provisions', label: 'provides', ids: `${pr.id} ${o.id}` }); });
    }
  }
  return { nodes, plats, edges, label: `Ladder ${lad.name} in isometric: ${nodes.length} models`, note: `Ladder ${lad.name}: ${lad.path.join(', ')}, with its gates and the offerings it carries. Select a block to open it.` };
}

/* ── A focused detail page's own focus() spec, drawn in isometric: what points at the entity on the left, the entity on
   its platform in the middle, what it points at on the right ── */
const kindOf = (n: { ent?: string; label: string; sub?: string }) => { const [k, name] = (n.ent || '').split(/:(.*)/); const t = `${n.label} ${n.sub || ''}`.toLowerCase();
  return ({ svc: 'service', ext: 'external', off: kindOfOffering(name || n.label), team: 'owner', cl: 'cluster-member', src: 'source', dom: 'domain', stage: 'stage', chg: 'revision' } as Record<string, string>)[k]
    || (/golden path/.test(t) ? 'golden-path' : /cluster/.test(t) ? 'cluster-member' : /target/.test(t) ? 'target' : /offering/.test(t) ? kindOfOffering(n.label) : /gate|policy/.test(t) ? 'policy' : /repositor/.test(t) ? 'repository' : /team|owner/.test(t) ? 'owner' : /decision|approv/.test(t) ? 'operation' : /external/.test(t) ? 'external' : /image|sbom|scan|advisory/.test(t) ? 'source' : /environment/.test(t) ? 'environment' : 'service'); };
// the routes whose focus figure is drawn in isometric: the focused entity pages of the copy's DETAIL_ROUTES; an owner
// stays 2D (the maintainer's M14 scope: lists only), as do impact, compare, history charts and the overviews
export const ISO_DETAIL = /^\/(offerings|golden-paths|domains|clusters|externals|vulnerabilities|sources|people|targets|repositories)\/[^/]+$/;
export function focusScene(sp: FocusSpec, centerKind?: string | null): Scene {
  const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; const SP = 3.2, PAD = 1.3, GAP = 3.4;
  const add = (n: FocusSpec['center'] & { edge?: FocusNode['edge']; pk?: string }, x: number, y: number, extra: Partial<INode> = {}) => { const o: INode = { kind: kindOf(n), name: n.label, state: toneSt(n.tone || 'ok'), kl: (n.sub || '').split(' · ')[0].slice(0, 30), sub: n.sub, href: n.href || (n.ent ? detailHref(n.ent.split(':')[0], n.ent.split(':').slice(1).join(':')) : null), ent: n.ent, pk: n.pk, x, y, id: nodes.length, ...extra }; nodes.push(o); return o; };
  // past seven on a side, six and an aggregate "+N more" that lists the rest in the side panel (and counts what the spec
  // itself folded into a "more" node)
  const more: NonNullable<Scene['more']> = {};
  const side = (list: FocusNode[], key: string, title?: string): FocusNode[] => {
    const all = list.filter((n) => !n.more), folded = list.filter((n) => n.more).reduce((a, n) => a + (parseInt(n.label.replace(/[^\d]/g, ''), 10) || 0), 0);
    if (all.length <= 7 && !folded) return all;
    const shown = all.slice(0, 6), rest = all.slice(shown.length);
    const n = rest.length + folded; if (!n) return shown;
    more[key] = { title: `${n.toLocaleString('en-US')} more${title ? ' · ' + title.toLowerCase() : ''}`, items: rest.map((x) => ({ name: x.label, href: x.href || (x.ent ? detailHref(x.ent.split(':')[0], x.ent.split(':').slice(1).join(':')) : null), sub: x.sub, state: toneSt(x.tone || 'ok') })), ...(folded ? { note: `${folded.toLocaleString('en-US')} more on the page this drawing is on.` } : {}) };
    return [...shown, { label: `+${n.toLocaleString('en-US')} more`, sub: `${n.toLocaleString('en-US')} not drawn`, tone: 'none', grp: key }];
  };
  const L = side(sp.left || [], 'more:left', sp.lt), R = side(sp.right || [], 'more:right', sp.rt); const rows = Math.max(L.length, R.length, 1);
  // each column as wide as its engraved name, its models on its middle line
  const wOf = (label?: string) => Math.max(2 * PAD, label ? nameUnits(label) : 0), wL = wOf(sp.lt), wC = wOf(sp.center.label), wR = wOf(sp.rt);
  const cy = PAD + ((rows - 1) * SP) / 2; const xL = 0, xC = (L.length ? wL + GAP : 0), xR = xC + wC + GAP;
  const c = add(sp.center, xC + wC / 2, cy, { sel: true, kind: centerKind || kindOf(sp.center) });
  const col = (list: FocusNode[], x0: number, w: number, label?: string) => { if (!list.length) return []; const ns = list.map((n, i) => add(n, x0 + w / 2, PAD + i * SP + (rows - list.length) * SP / 2, n.grp && more[n.grp] ? { more: n.grp, kind: 'service', href: null, act: 'Select to list them' } : {})); plats.push({ x: x0, y: ns[0].y! - PAD, w, d: (list.length - 1) * SP + 2 * PAD + 0.5, label: label || '' }); return ns; };
  const ln = col(L, xL, wL, sp.lt), rn = col(R, xR, wR, sp.rt); plats.push({ x: xC, y: cy - PAD, w: wC, d: 2 * PAD + 0.5, label: sp.center.label });
  const ecls = (n: FocusNode) => (n.edge?.tone === 'err' || n.tone === 'err' ? 'breaking' : n.edge?.style === 'dash' ? 'other' : null);
  L.forEach((n, i) => { const a = ln[i]; const lane = xL + wL + GAP / 2; edges.push({ path: [[a.x!, a.y!], [lane, a.y!], [lane, c.y!], [c.x!, c.y!]], cls: ecls(n) || 'called', label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${a.id} ${c.id}` }); });
  R.forEach((n, i) => { const b = rn[i]; const lane = xR - GAP / 2; edges.push({ path: [[c.x!, c.y!], [lane, c.y!], [lane, b.y!], [b.x!, b.y!]], cls: ecls(n) || (/^offering/.test(b.kind) ? 'consumes' : 'calls'), label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${c.id} ${b.id}` }); });
  return { nodes, plats, edges, more, label: `${sp.center.label} in context, drawn in isometric`, note: `${sp.center.label} in the middle.${sp.lt ? ` Left: ${sp.lt.toLowerCase()}.` : ''}${sp.rt ? ` Right: ${sp.rt.toLowerCase()}.` : ''}${Object.keys(more).length ? ' Select a +N more model to list the rest.' : ''} Hover a model for details, select it to open it.` };
}

/* ── The whole fleet (#600 M15n3): one platform per group of the address's grouping (domain, team or environment), its
   services standing on it worst first, the dependencies between groups as conduits. Grouped by environment, each
   environment platform carries its clusters as platforms of their own and every target stands on the cluster it runs
   on, the ladder > environment > cluster nesting the Stage pages draw. A group whose services are not read yet stands
   one model that counts them (its state unknown unless the group's tally says worse); past maxModels a group draws an
   aggregate "+N more" model, past MAXG the smallest groups share one platform whose model lists them. The lens hides
   what it does not show; a mode dims what it does not emphasise, never removes it. ── */
export type FleetGroupBy = 'domain' | 'team' | 'environment';
export type FleetIn = {
  groups: MapGroup[]; ribbons?: MapRibbon[]; groupBy: FleetGroupBy; lens: Lens; mode?: Mode;
  // the nodes read so far of one group (undefined: not read yet) and how many it holds
  page: (key: string) => { nodes: MapNode[]; total: number } | undefined;
  // the service a problem in the list beside the drawing points at: its model stands out
  hi?: string;
  // Show inferred: false leaves the services no contract declares out
  inferred?: boolean;
  // a cluster's name by the id its target keys carry (the answer's meta.clusters); absent, the id
  clusterName?: (id: string) => string | undefined;
};
const MAXG = 20;
// the models a group draws: more when few groups share the drawing, never fewer than seven, so twenty groups with their
// platforms and conduits stay within the 200 items a view draws at once (e2e/stress.spec.ts MAX_ITEMS)
const maxModels = (groups: number) => Math.max(7, Math.min(36, Math.floor(108 / Math.max(1, groups))));
// the groups a lens shows, the ones drawn (worst and largest first, special groups last) and the ones folded into one
function groupOrder(groups: MapGroup[], lens: Lens) {
  const shown = groups.filter((g) => groupCount(g, lens) > 0);
  const weight = (g: MapGroup) => (g.attention?.errors ?? 0) * 1e6 + (g.attention?.warnings ?? 0) * 1e3 + groupCount(g, lens);
  const order = [...shown].sort((a, b) => (isSpecial(a) ? 1 : 0) - (isSpecial(b) ? 1 : 0) || weight(b) - weight(a));
  const drawn = order.length > MAXG ? order.slice(0, MAXG - 1) : order;
  return { shown, drawn, folded: order.slice(drawn.length) };
}
/** drawnGroups: the keys of the groups the whole-fleet scene draws, whose first page the view reads. */
export const drawnGroups = (groups: MapGroup[], lens: Lens) => groupOrder(groups, lens).drawn.map((g) => g.key);
const GRP_HREF: Record<FleetGroupBy, (g: MapGroup) => string | null> = {
  domain: (g) => (isSpecial(g) ? null : detailHref('dom', g.label || g.key)), team: (g) => (isSpecial(g) ? null : detailHref('team', g.label || g.key)), environment: () => '#/build/environments',
};
// a node's state: the worse of its compliance and its worst attention item; an inferred one is unknown, never fine
export const nodeSt = (n: MapNode): St => {
  if (n.external) return 'ok';
  const s = n.inferred ? 'unknown' : toneSt(complianceTone(n.status)); const a: St = n.severity === 'error' ? 'breaking' : n.severity === 'warning' ? 'attention' : 'ok';
  return RANK[a] < RANK[s] ? a : s;
};
// a group's tally as a state, for the model that stands for services not read yet
const groupSt = (g: MapGroup): St => (g.attention?.errors ? 'breaking' : g.attention?.warnings ? 'attention' : 'unknown');
// a target key names its cluster first when the snapshot holds more than one cluster
export const clusterOfKey = (key: string) => { const p = key.split('/'); if (p.length < 4) return 'this cluster'; try { return decodeURIComponent(p[0]); } catch { return p[0]; } };
const fmtN = (n: number) => n.toLocaleString('en-US');
export function fleetScene(f: FleetIn): Scene {
  const { nodes, plats, edges, add } = builder();
  const SP = 2.9, PAD = 1.3, GAP = 1.6, IN = 0.45, ZC = 0.4;
  const more: NonNullable<Scene['more']> = {};
  const what = f.groupBy === 'environment' ? 'target' : 'service';
  const { shown: shownGroups, drawn, folded } = groupOrder(f.groups, f.lens);
  const MAXM = maxModels(drawn.length);
  const nodeOf = (n: MapNode, g: MapGroup): INode => {
    const vis = nodeVisibility(n, f.lens); const name = n.label || n.name || n.key;
    const sub = n.external ? 'external system' : n.inferred ? `${g.label || g.key} · inferred: no contract yet` : `${n.version ? 'v' + n.version + ' · ' : ''}${n.owner || 'no owner'}`;
    return add({ kind: n.external ? 'external' : 'service', name, state: nodeSt(n), sub, href: detailHref(n.external ? 'ext' : 'svc', n.name || name), pk: n.key,
      dim: vis === 2 || !nodeEmphasis(n, f.mode ?? null), halo: !!f.hi && f.hi === (n.name || name), sel: !!f.hi && f.hi === (n.name || name), act: 'Select to focus the drawing on it' });
  };
  // a group's models: what is read, worst first, the rest in one aggregate; nothing read yet is one counting model
  const modelsOf = (g: MapGroup, list?: MapNode[], max = MAXM): INode[] => {
    const total = groupCount(g, f.lens);
    if (!list) return [add({ kind: 'service', name: plural(total, what), state: groupSt(g), sub: `${g.label || g.key}: reading its ${what}s`, href: null, act: 'Pacto is still reading them' })];
    const vis = list.filter((n) => nodeVisibility(n, f.lens) !== 0 && (f.inferred !== false || !n.inferred)).sort((a, b) => RANK[nodeSt(a)] - RANK[nodeSt(b)]);
    const { shown, rest } = sideOf(vis, nodeSt, max);
    const ns = shown.map((n) => nodeOf(n, g)); const left = Math.max(rest.length, total - shown.length);
    if (left > 0) {
      const key = `group:${g.key}`; const st = rest.length ? rest.map(nodeSt).sort((a, b) => RANK[a] - RANK[b])[0] : groupSt(g);
      ns.push(add({ kind: 'service', name: `+${left.toLocaleString('en-US')} more`, state: st, sub: `${plural(left, what)} of ${g.label || g.key} not drawn`, act: 'Select to list them', href: null, more: key }));
      more[key] = { title: `${plural(left, 'more ' + what)} in ${g.label || g.key}`, items: rest.map((n) => ({ name: n.label || n.name || n.key, href: detailHref(n.external ? 'ext' : 'svc', n.name || n.key), sub: n.external ? 'external system' : n.owner || 'no owner', state: nodeSt(n) })),
        ...(left > rest.length ? { note: `${(left - rest.length).toLocaleString('en-US')} more Pacto has not listed here: open ${g.label || g.key} to see every one.` } : {}) };
    }
    return ns;
  };
  const at = new Map<string, IPlat>(); // a drawn group's platform, by its index in groups, for the conduits
  if (f.groupBy !== 'environment') {
    const gs: Group[] = drawn.map((g) => ({ label: g.label || g.key, ns: modelsOf(g, f.page(g.key)?.nodes), extra: { count: groupCount(g, f.lens), href: GRP_HREF[f.groupBy](g), aria: `Open ${g.label || g.key}, ${plural(g.services, what)}`, state: groupSt(g) === 'unknown' ? undefined : groupSt(g) } }));
    if (folded.length) { const key = 'groups:more'; const worst = folded.map(groupSt).sort((a, b) => RANK[a] - RANK[b])[0];
      gs.push({ label: `${plural(folded.length, 'more ' + f.groupBy)}`, ns: [add({ kind: 'service', name: `+${folded.length.toLocaleString('en-US')} more`, state: worst, sub: `${plural(folded.length, f.groupBy)} not drawn`, act: 'Select to list them', href: null, more: key })] });
      more[key] = { title: `${plural(folded.length, 'more ' + f.groupBy)}`, items: folded.map((g) => ({ name: g.label || g.key, href: GRP_HREF[f.groupBy](g), sub: plural(groupCount(g, f.lens), what), state: groupSt(g) })) }; }
    const b = blocks(gs, 0, 0, SP, PAD, GAP); plats.push(...b.plats); drawn.forEach((g, i) => at.set(g.key, b.plats[i]));
  } else {
    // each environment: its clusters packed as a block on the environment's base, then the environments shelf-packed
    const envs = drawn.map((g) => {
      const list = f.page(g.key)?.nodes; const cl = new Map<string, MapNode[]>();
      (list ?? []).forEach((n) => { const id = clusterOfKey(n.key), c = f.clusterName?.(id) || id; (cl.get(c) || cl.set(c, []).get(c)!).push(n); });
      const ps: IPlat[] = []; const ns0 = nodes.length;
      // an environment shares its models among its clusters, worst first; past eight clusters the rest share one platform
      const rank = (l: MapNode[]) => Math.min(...l.map((n) => RANK[nodeSt(n)]));
      const cls = [...cl].sort((a, b) => rank(a[1]) - rank(b[1]) || b[1].length - a[1].length);
      const shownC = cls.length > 8 ? cls.slice(0, 7) : cls, restC = cls.slice(shownC.length), per = Math.max(3, Math.ceil(MAXM / Math.max(1, shownC.length)));
      const cgs: Group[] = shownC.map(([c, l]) => ({ label: c, ns: modelsOf({ ...g, key: `${g.key}/${c}`, label: `${g.label || g.key} on ${c}`, services: l.length, inferred: l.filter((n) => n.inferred).length }, l, per), extra: { href: detailHref('cl', c), aria: `Open cluster ${c}`, title: `cluster ${c} · ${plural(l.length, 'target')}` } }));
      if (restC.length) { const key = `clusters:${g.key}`; const all = restC.flatMap(([, l]) => l);
        cgs.push({ label: plural(restC.length, 'more cluster'), ns: [add({ kind: 'cluster-member', name: `+${fmtN(restC.length)} more`, state: all.map(nodeSt).sort((a, b) => RANK[a] - RANK[b])[0], sub: `${plural(restC.length, 'cluster')} of ${g.label || g.key} not drawn`, act: 'Select to list them', href: null, more: key })] });
        more[key] = { title: `${plural(restC.length, 'more cluster')} in ${g.label || g.key}`, items: restC.map(([c, l]) => ({ name: c, href: detailHref('cl', c), sub: plural(l.length, 'target'), state: l.map(nodeSt).sort((a, b) => RANK[a] - RANK[b])[0] })) }; }
      const inner = list ? blocks(cgs, IN, IN, SP, PAD, 1)
        : blocks([{ label: 'clusters not read yet', ns: modelsOf(g) }], IN, IN, SP, PAD, 1);
      // the counting model stands for the whole environment: its cluster platform says so
      ps.push(...inner.plats.map((p) => ({ ...p, z: ZC, h: ZC })));
      return { g, ps, ns: nodes.slice(ns0), w: Math.max(inner.w + 2 * IN, nameUnits(`${g.label || g.key} · ${groupCount(g, f.lens)}`) + 0.6), d: inner.h + 2 * IN };
    });
    const side = Math.max(0, ...envs.map((e) => e.w), Math.sqrt(envs.reduce((a, e) => a + (e.w + GAP) * (e.d + GAP), 0)));
    let x = 0, y = 0, row = 0;
    for (const e of envs) {
      if (x > 0 && x + e.w > side + 1e-6) { x = 0; y += row + GAP; row = 0; }
      e.ns.forEach((n) => { n.x! += x; n.y! += y; n.z = ZC; }); e.ps.forEach((p) => { p.x += x; p.y += y; });
      const base: IPlat = { x, y, w: e.w, d: e.d, label: e.g.label || e.g.key, count: groupCount(e.g, f.lens), nameAlways: true, cls: 'base', href: GRP_HREF.environment(e.g), aria: `Environment ${e.g.label || e.g.key}, ${plural(e.g.services, what)}: open the environments`, state: groupSt(e.g) === 'unknown' ? undefined : groupSt(e.g) };
      plats.push(base, ...e.ps); at.set(e.g.key, base); x += e.w + GAP; row = Math.max(row, e.d);
    }
    if (folded.length) { const key = 'groups:more'; const n = add({ kind: 'service', name: `+${folded.length.toLocaleString('en-US')} more`, state: folded.map(groupSt).sort((a, b) => RANK[a] - RANK[b])[0], sub: `${plural(folded.length, 'environment')} not drawn`, act: 'Select to list them', href: null, more: key });
      const p = pack([n], x, y, 1, SP, PAD); plats.push({ ...p, w: Math.max(p.w, nameUnits(`${folded.length} more environments`)), label: `${plural(folded.length, 'more environment')}` });
      more[key] = { title: plural(folded.length, 'more environment'), items: folded.map((g) => ({ name: g.label || g.key, href: '#/build/environments', sub: plural(groupCount(g, f.lens), 'target'), state: groupSt(g) })) }; }
  }
  // the dependencies between drawn groups, the strongest first: from the calling platform's front to the called one's
  const idx = new Map(f.groups.map((g, i) => [i, g.key]));
  const rib = (f.ribbons ?? []).map((r) => ({ r, a: at.get(idx.get(r.from) ?? ''), b: at.get(idx.get(r.to) ?? ''), n: ribbonCount(r, f.lens) }))
    .filter((x) => x.a && x.b && x.a !== x.b && x.n > 0).sort((p, q) => (q.r.problems ?? 0) - (p.r.problems ?? 0) || q.n - p.n).slice(0, 16);
  for (const { r, a, b } of rib) {
    const ax = a!.x + a!.w / 2, ay = a!.y + a!.d, bx = b!.x + b!.w / 2, by = b!.y + b!.d;
    const emph = !f.mode || ribbonEmphasis(r, f.mode) > 0;
    edges.push({ path: [[ax, ay], [ax, Math.max(ay, by) + 0.5], [bx, Math.max(ay, by) + 0.5], [bx, by]], cls: `${r.problems ? 'breaking' : 'calls'}${(r.observedOnly ?? 0) > (r.matched ?? 0) ? ' inferred' : ''}${emph ? '' : ' dim'}`, label: '' });
  }
  const svc = nodes.filter((n) => !n.more && n.href).length;
  return { nodes, plats, edges, more, label: `The fleet grouped by ${f.groupBy} as an isometric diagram: ${plural(drawn.length, f.groupBy)}, ${plural(svc, what)} drawn`,
    note: `${plural(shownGroups.length, f.groupBy)}${folded.length ? `, ${fmtN(drawn.length)} drawn` : ''}. Select a model to focus on it.` };
}
