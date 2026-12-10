// The isometric scenes (#600 M15e) on real data: the service neighbourhood (service, contract and
// revision pages, Home's Details), one service's delivery ladder (ladderStack, shared by those scenes and the Stage
// page), one ladder on Build and a focused entity page's own focus() spec. Each reads what the page already read; a
// model the API does not answer (a producer, a registry, an agent) is left out, never invented, and a state Pacto cannot
// read is unknown, never fine.
import { pack, ladderStack, kindOfOffering, type INode, type IPlat, type IEdge, type Scene, type Rung, type St } from './geo.ts';
import { detailHref, withQ, complianceTone, plural } from '../kit/kit.ts';
import type { FocusSpec, FocusNode } from '../kit/Focus.svelte';
import type { ServiceModel } from '../data/api/entity.ts';
import type { Gate } from '../data/api/delivery.ts';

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
   delivery, clusters. Conduits run in lanes between node columns, so a conduit never crosses a model and a label never
   sits on one. ── */
type X = { name: string; state?: string; domain?: string; external?: boolean };
// a call's label and class: the range it accepts, and a call a source observed that no contract declares is inferred
// (dotted, muted), never drawn as a declared one
const callOf = (c: { compatibility?: string; recon?: string }, cls: string) => (c.recon === 'observed' ? { cls: `${cls} inferred`, label: 'inferred' } : { cls, label: c.compatibility ? `accepts ${c.compatibility}` : 'calls' });
export function neighbourhood(m: ServiceModel, opt: { ver?: string; state?: St; targets?: ServiceModel['targets'] } = {}): Scene {
  const { nodes, plats, edges, add } = builder();
  const SP = 2.9, PAD = 1.3, GAP = 3.2;
  const sv = (x: X, extra: Partial<INode> = {}) => add({ kind: x.external ? 'external' : 'service', name: x.name, state: x.external ? 'ok' : toneSt(x.state), sub: x.external ? 'external system' : x.domain || 'no domain', href: detailHref(x.external ? 'ext' : 'svc', x.name), ...extra });
  const byDom = (list: X[]) => { const g = new Map<string, X[]>(); list.forEach((x) => { const k = x.domain || 'no domain'; (g.get(k) || g.set(k, []).get(k)!).push(x); }); return [...g]; };
  const stack = (groups: [string, INode[], Partial<IPlat>][], x0: number, cols: number) => { let y = 0, w = 0; for (const [label, ns, extra] of groups) { const p = pack(ns, x0, y, cols); plats.push({ ...p, label, ...extra }); y += p.d + 1.2; w = Math.max(w, p.w); } return { h: y, w }; };
  const MAXC = 12; const consAll = m.consumers; const cons = consAll.slice(0, MAXC);
  const unres = m.deps.filter((d) => d.unresolved); const depsAll = m.deps.filter((d) => !d.unresolved);
  const deps = depsAll.filter((d) => !d.ext).slice(0, MAXC); const exts = depsAll.filter((d) => d.ext);
  const cols0 = cons.length > 3 ? 2 : 1, cols2 = deps.length > 3 ? 2 : 1;
  // column 0: the callers, grouped by domain
  const consN = cons.map((c) => ({ ...c, n: sv(c) }));
  const c0 = stack(byDom(cons).map(([d, l]): [string, INode[], Partial<IPlat>] => [d, l.map((c) => consN.find((x) => x.name === c.name)!.n), { count: consAll.filter((c) => (c.domain || 'no domain') === d).length }]), 0, cols0);
  const W0 = Math.max(c0.w, (cols0 - 1) * SP + 2 * PAD);
  // column 1: the service on its domain platform, its owner and the golden path it came from; the bus row runs at me.y
  const C1 = W0 + GAP;
  const me = sv({ name: m.name, state: m.state, domain: m.domain }, { sel: true, sub: `${m.team || 'no owner'} · ${m.domain || 'no domain'}`, kl: opt.ver ? `revision ${opt.ver}${opt.ver === m.version ? ' · running' : ''}` : `contract v${m.version || '?'}`, ...(opt.state ? { state: opt.state, kind: 'revision', name: `${m.name} ${opt.ver}` } : {}) }); me.x = C1 + PAD; me.y = -1.2;
  const team = add({ kind: 'owner', name: m.team || 'no owner', state: m.team ? 'ok' : 'attention', sub: 'owner', href: detailHref('team', m.team), kl: 'owner', x: me.x, y: me.y + SP });
  const gp = m.origin ? add({ kind: 'golden-path', name: m.origin.path, state: 'ok', sub: `created from ${m.origin.revision}`, href: `#/golden-paths/${enc(m.origin.path)}`, kl: 'golden path', x: me.x + SP, y: me.y + SP }) : null;
  plats.push({ x: C1, y: me.y - PAD, w: SP + 2 * PAD, d: SP + 2 * PAD + 0.5, label: m.domain || 'no domain' });
  // column 2: dependencies by domain; column 3: outside the fleet
  const C2 = C1 + SP + 2 * PAD + GAP;
  const depX = deps.map((d) => ({ d, x: { name: d.name, state: d.status ? complianceTone(d.status) : 'unknown', domain: d.domain } as X }));
  const depN = new Map<string, INode>();
  const c2 = stack(byDom(depX.map((e) => e.x)).map(([dm, l]): [string, INode[], Partial<IPlat>] => [dm, l.map((x) => { const n = sv(x); depN.set(x.name, n); return n; }), { count: l.length }]), C2, cols2);
  const W2 = Math.max(c2.w, (cols2 - 1) * SP + 2 * PAD); const C3 = C2 + W2 + GAP;
  const out = [...exts.map((d) => sv({ name: d.name, external: true })), ...unres.map((d) => add({ kind: 'service', name: d.name, state: 'breaking', sub: 'unresolved: no service in your fleet provides it', kl: 'unresolved' }))];
  const c3 = out.length ? stack([['Outside your fleet', out, { out: true }]], C3, 1) : { h: 0 };
  // lanes: callers climb a lane beside their column to the bus row and enter the service from the left
  const laneOf = (n: INode) => (cols0 === 2 && n.x! < PAD + 0.1 ? n.x! + SP / 2 : W0 + GAP / 2); // between the two caller columns, or in the gap
  consN.forEach((c) => { const { n } = c; const L = laneOf(n); edges.push({ path: [[n.x!, n.y!], [L, n.y!], [L, me.y!], [me.x!, me.y!]], ...callOf(c, 'called'), ids: `${n.id} ${me.id}` }); });
  // dependencies leave along the bus row, drop down a lane and enter from the left
  const depLane = (n: INode) => (cols2 === 2 && n.x! > C2 + PAD + 0.1 ? n.x! - SP / 2 : C2 - GAP / 2);
  depX.forEach(({ d }) => { const n = depN.get(d.name); if (!n) return; const L = depLane(n); const brk = n.state === 'breaking' || d.rangeStatus === 'out-of-range'; edges.push({ path: [[me.x!, me.y!], [L, me.y!], [L, n.y!], [n.x!, n.y!]], ...callOf(d, brk ? 'breaking' : 'calls'), ids: `${me.id} ${n.id}` }); });
  out.forEach((n) => { const L = C3 - GAP / 2; edges.push({ path: [[me.x!, me.y!], [L, me.y!], [L, n.y!], [n.x!, n.y!]], cls: n.kind === 'external' ? 'calls' : 'breaking', label: n.kind === 'external' ? 'calls out' : 'unresolved', ids: `${me.id} ${n.id}` }); });
  edges.push({ path: [[team.x!, team.y!], [me.x!, me.y!]], cls: 'other', label: 'owns', ids: `${team.id} ${me.id}` });
  if (gp) edges.push({ path: [[gp.x!, gp.y!], [gp.x!, me.y! + 0.45], [me.x!, me.y! + 0.45]], cls: 'other', label: 'created from', ids: `${gp.id} ${me.id}` });
  // back rows: the offerings it consumes and the services that provide them (its claims)
  const yBus1 = me.y! - PAD - 1.4;
  const offNames = [...new Set(m.claims.map((c) => c.offering))];
  if (offNames.length) {
    const PH: Record<string, St> = { ready: 'ok', provisioning: 'attention', requested: 'attention', deleting: 'attention', failed: 'breaking' };
    const offs = offNames.map((o) => { const c = m.claims.find((x) => x.offering === o)!; return add({ kind: kindOfOffering(o), name: o, state: PH[c.phase] ?? 'unknown', sub: `offering · claim ${c.phase}`, href: detailHref('off', o), kl: 'offering' }); });
    const po = pack(offs, C1, 0, offs.length); po.y = yBus1 - 1.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); plats.push({ ...po, label: 'Offerings it consumes' });
    offs.forEach((n) => edges.push({ path: [[me.x!, me.y!], [me.x!, yBus1], [n.x!, yBus1], [n.x!, n.y!]], cls: 'consumes', label: 'consumes', ids: `${me.id} ${n.id}` }));
    const pn = [...new Set(m.claims.map((c) => c.provider).filter(Boolean))];
    if (pn.length) {
      const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', sub: 'provides an offering it consumes', href: detailHref('svc', p), kl: 'provider' }));
      const yBus2 = po.y - 1.4; const pp = pack(prods, C1, 0, prods.length); pp.y = yBus2 - 1.4 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, label: 'Providers' });
      offs.forEach((o) => { const c = m.claims.find((x) => x.offering === o.name)!; const pr = prods[pn.indexOf(c.provider)]; if (pr) edges.push({ path: [[pr.x!, pr.y!], [pr.x!, yBus2], [o.x!, yBus2], [o.x!, o.y!]], cls: 'provisions', label: 'provides', ids: `${pr.id} ${o.id}` }); });
    }
  }
  // front: delivery as one nested composition (ladderStack), under the service, which a conduit joins to its ladder: the ladder, its
  // environment rungs with their Stages, clusters and targets, the gates on the steps, and where this revision stands now
  const dl = deliveryRungs(m, opt);
  if (dl) {
    const front = me.y! - PAD + SP + 2 * PAD + 0.5; const y0 = Math.max(front, c2.h, c3.h) + 1.4; // only the columns the ladder runs under
    const { head } = ladderStack({ add, plats, edges, x0: C1 - 0.35, y0, ...dl,
      ladder: { kind: 'ladder', name: dl.lad?.name || 'no ladder read', state: dl.lad ? 'ok' : 'unknown', sub: 'the ladder this service follows', href: dl.lad ? withQ('#/build', { focus: 'ladder:' + dl.lad.id }) : null, act: 'Select to open this ladder', kl: 'ladder' } });
    // the service follows the ladder: a conduit between the owner and the golden path down to the ladder, never a slab
    // with nothing on it bridging the gap the dependency columns leave
    const lx = me.x! + SP / 2; edges.push({ path: [[me.x!, me.y!], [lx, me.y!], [lx, head.y!], [head.x!, head.y!]], cls: 'delivers', label: 'follows', ids: `${me.id} ${head.id}` });
  }
  const more = consAll.length - cons.length;
  return { nodes, plats, edges, label: `Neighbourhood of ${m.name} as an isometric diagram: ${nodes.length} models`, note: `${plural(nodes.length, 'model')} on ${plural(plats.length, 'platform')}${more > 0 ? `; ${plural(more, 'more caller', 'more callers')} in the table view` : ''}. Drag to pan, scroll or + and − to zoom.` };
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
    const po = pack(offs, 3.6 + GX, 0, offs.length, 3.4, PAD); po.y = -3.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); plats.push({ ...po, label: 'Offerings on this ladder' });
    // who provides each: the services its consumable names, else the producer the fleet read; one Pacto cannot name is left out
    const provOf = (o: OffIn) => (o.src.startsWith('provided by ') ? o.src.slice(12).split(', ')[0] : o.producer || '');
    const pn = [...new Set(offered.map(provOf).filter(Boolean))];
    if (pn.length) {
      const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', kl: 'provider', sub: 'provides an offering on this ladder', href: '#/sources', act: 'Select to open producers in Data sources' }));
      const yBus = po.y - 1.3; const pp = pack(prods, po.x, 0, prods.length, 3.4, PAD); pp.y = yBus - 1.3 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, label: 'Providers' });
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
  const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; const SP = 3.2, PAD = 1.3, GAP = 4.2;
  const add = (n: FocusSpec['center'] & { edge?: FocusNode['edge']; pk?: string }, x: number, y: number, extra: Partial<INode> = {}) => { const o: INode = { kind: kindOf(n), name: n.label, state: toneSt(n.tone || 'ok'), kl: (n.sub || '').split(' · ')[0].slice(0, 30), sub: n.sub, href: n.href || (n.ent ? detailHref(n.ent.split(':')[0], n.ent.split(':').slice(1).join(':')) : null), ent: n.ent, pk: n.pk, x, y, id: nodes.length, ...extra }; nodes.push(o); return o; };
  const L = (sp.left || []).filter((n) => !n.more).slice(0, 7), R = (sp.right || []).filter((n) => !n.more).slice(0, 7); const rows = Math.max(L.length, R.length, 1);
  const cy = PAD + ((rows - 1) * SP) / 2; const xL = 0, xC = (L.length ? 2 * PAD + GAP : 0), xR = xC + 2 * PAD + GAP;
  const c = add(sp.center, xC + PAD, cy, { sel: true, kind: centerKind || kindOf(sp.center) });
  const col = (list: FocusNode[], x0: number, label?: string) => { if (!list.length) return []; const ns = list.map((n, i) => add(n, x0 + PAD, PAD + i * SP + (rows - list.length) * SP / 2)); plats.push({ x: x0, y: ns[0].y! - PAD, w: 2 * PAD, d: (list.length - 1) * SP + 2 * PAD + 0.5, label: label || '' }); return ns; };
  const ln = col(L, xL, sp.lt), rn = col(R, xR, sp.rt); plats.push({ x: xC, y: cy - PAD, w: 2 * PAD, d: 2 * PAD + 0.5, label: sp.center.label });
  const ecls = (n: FocusNode) => (n.edge?.tone === 'err' || n.tone === 'err' ? 'breaking' : n.edge?.style === 'dash' ? 'other' : null);
  L.forEach((n, i) => { const a = ln[i]; const lane = xL + 2 * PAD + GAP / 2; edges.push({ path: [[a.x!, a.y!], [lane, a.y!], [lane, c.y!], [c.x!, c.y!]], cls: ecls(n) || 'called', label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${a.id} ${c.id}` }); });
  R.forEach((n, i) => { const b = rn[i]; const lane = xR - GAP / 2; edges.push({ path: [[c.x!, c.y!], [lane, c.y!], [lane, b.y!], [b.x!, b.y!]], cls: ecls(n) || (/^offering/.test(b.kind) ? 'consumes' : 'calls'), label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${c.id} ${b.id}` }); });
  const more = (sp.left || []).concat(sp.right || []).find((n) => n.more);
  return { nodes, plats, edges, label: `${sp.center.label} in context, drawn in isometric`, note: `${sp.center.label} in the middle.${sp.lt ? ` Left: ${sp.lt.toLowerCase()}.` : ''}${sp.rt ? ` Right: ${sp.rt.toLowerCase()}.` : ''}${more ? ` ${more.label} in the table view.` : ''} Hover a model for details, select it to open it.` };
}
