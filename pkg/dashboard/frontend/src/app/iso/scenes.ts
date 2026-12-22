// The isometric scenes (#600 M15e) on real data: the service neighbourhood (service, contract and
// revision pages, Home's Details), one service's delivery ladder (ladderStack, shared by those scenes and the Stage
// page), one ladder on Build and a focused entity page's own focus() spec. Each reads what the page already read; a
// model the API does not answer (a producer, a registry, an agent) is left out, never invented, and a state Pacto cannot
// read is unknown, never fine.
import { pack, blocks, nameUnits, ladderStack, kindOfOffering, entOf, type Group, type INode, type IPlat, type IEdge, type Scene, type Rung, type St } from './geo.ts';
import { detailHref, withQ, complianceTone, plural, domainName, andList } from '../kit/kit.ts';
import type { FocusSpec, FocusNode } from '../kit/Focus.svelte';
import type { ServiceModel, RingNode } from '../data/api/entity.ts';
import { byEnvOrder, gateRecordOf, type Gate } from '../data/api/delivery.ts';
import { checkCount, changeGates, gatesTone, gatesSaid, type Check, type CheckCount } from '../data/verdict.ts';

const enc = encodeURIComponent;
// the page tones (kit.ts) as the four isometric states; anything unrecognised is unknown
const TONE: Record<string, St> = { err: 'breaking', warn: 'attention', unknown: 'unknown', inferred: 'unknown', none: 'unknown', ok: 'ok', reference: 'ok' };
export const toneSt = (t?: string): St => TONE[t ?? ''] ?? 'unknown';
const TC: Record<string, St> = { NonCompliant: 'breaking', Warning: 'attention', Unknown: 'unknown', Compliant: 'ok' };
// a step's gates as one drawn barrier (geo.ts ladderStack), from the gates that apply to a change on it (changeGates): its
// first gate's name and how many more, its mark the worst of them (a person's approval it waits for draws as attention: the
// barrier is lowered). It opens that gate on Path to production (?focus=env:<to>/gate:<ladder>:<from>><to>), or the
// ladder's gates when Pacto reads no ladder id
const GT: Record<string, St> = { warn: 'attention', wait: 'attention', unknown: 'unknown', ok: 'ok' };
const gateNode = (gs: Gate[], env: string, from = '', lad = ''): INode | null => { const cs = changeGates(gs); return cs.length ? { kind: 'gate-closed', name: cs.length > 1 ? `${cs[0].label} +${cs.length - 1}` : cs[0].label, state: GT[gatesTone(cs)], sub: `gate before ${env}`,
  href: lad && from ? withQ('#/build/path', { focus: `env:${env}/gate:${lad}:${from}>${env}` }) : '#/build/path', act: lad && from ? 'Select to open this gate' : 'Select to open the gates of this ladder' } as INode : null; };
const tHref = (key: string) => `#/targets/${key.split('/').map(enc).join('/')}`;
type Builder = () => { nodes: INode[]; plats: IPlat[]; edges: IEdge[]; add: (o: INode) => INode };
const builder: Builder = () => { const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; return { nodes, plats, edges, add: (o) => { o.id = nodes.length; nodes.push(o); return o; } }; };

export type DlvSvc = Pick<ServiceModel, 'name' | 'version' | 'targets' | 'dlv'> & Partial<Pick<ServiceModel, 'security'>>;
const CW: Record<string, number> = { NonCompliant: 0, Warning: 1, Unknown: 2, Compliant: 3 };
// the environments of a service's ladder in its promotion order (then any it runs in off the ladder), and the gates on the
// step into each: the ladder's own gates, never one when the rungs come from its targets (no Stage applies a gate)
// One cluster, one name (maintainer 2026-12-21): a Stage that names no cluster runs where Pacto runs, which the delivery
// read calls 'this cluster' when it cannot name it; when the targets the service runs as in that environment name exactly
// one cluster, that is the one, so it is never drawn twice under two names
export const UNNAMED = 'this cluster';
export function placedRows(m: DlvSvc) {
  return (m.dlv?.rows ?? []).map((r) => { if (r.cluster !== UNNAMED) return r; const cs = [...new Set(m.targets.filter((t) => t.env === r.env && t.cluster).map((t) => t.cluster))]; return cs.length === 1 ? { ...r, cluster: cs[0] } : r; });
}
const list = (a: string[]) => (a.length < 2 ? a.join('') : `${a.slice(0, -1).join(', ')} and ${a.at(-1)}`);
function rungEnvs(d: NonNullable<DlvSvc['dlv']>) {
  const path = d.ladder?.path ?? [];
  // the platform's one environment order (cold test 5 C6), else the service's ladder, then the order read
  const envs = byEnvOrder([...new Set(d.rows.map((r) => r.env))], d.order ?? path);
  const fromOf = (i: number) => { const pi = path.indexOf(envs[i]); return pi > 0 ? path[pi - 1] : envs[i - 1]; };
  const gatesInto = (i: number): Gate[] => (!i || !d.ladder ? [] : d.ladder.gates[`${fromOf(i)}>${envs[i]}`] ?? []);
  return { envs, gatesInto, fromOf };
}
/* ── One service's ladder in two dimensions (the service page, #600 M15h): each environment rung in promotion order, the
   gate on the step into it, the version and compliance of what runs there and its clusters; each rung opens its Stage, or
   its target when no Stage of the service is read. The same delivery read the isometric rungs and the Stage page draw. ── */
// gate: the gates that apply to a change on the step into env (changeGates), their one mark and the count rule's count
// wait: the version that waits there for a decision, when read (cold test 14 C9)
export type LadRow = { env: string; href: string; stage: boolean; vers: string[]; comp: string; verified: boolean; held: boolean; unknown: boolean; wait: string; gate: { checks: Check[]; tone: string; count: CheckCount } | null; clusters: { name: string; href: string }[] };
// the service's open vulnerabilities, null when no source read them (cold test 14 C14: a passing check names them)
const openOf = (m: DlvSvc) => (m.security ? Object.values(m.security.open).reduce((a, b) => a + b, 0) : null);
export function ladderRows(m: DlvSvc): { from: 'stages' | 'targets'; why: string; ladder: string; rows: LadRow[] } | null {
  const d = m.dlv; if (!d?.rows.length) return null;
  const { envs, gatesInto } = rungEnvs(d); const viaT = d.from === 'targets'; const placed = placedRows(m);
  const rows = envs.map((env, i): LadRow => {
    const rs = placed.filter((r) => r.env === env), ts = m.targets.filter((t) => t.env === env), gs = gatesInto(i);
    // the worst compliance of what runs there; no target read there is unknown, never compliant
    const comp = ts.length ? ts.map((t) => t.comp).sort((a, b) => (CW[a] ?? 2) - (CW[b] ?? 2))[0] : 'Unknown';
    return { env, stage: !viaT, href: !viaT ? `#/stages/${enc(m.name)}/${enc(env)}` : ts[0] ? tHref(ts[0].key) : '', vers: [...new Set([...rs.map((r) => r.ver), ...ts.map((t) => t.version)].filter(Boolean))], comp, verified: rs.length > 0 && rs.every((r) => !!r.verified),
      held: rs.some((r) => r.held), unknown: rs.some((r) => r.unknown), wait: rs.find((r) => r.held && r.wait)?.wait ?? '',
      // a change of the service waiting here reads its gates from the one evaluator's record (cold test 10 B1)
      gate: gs.length ? (({ checks }) => ({ checks, count: { ...checkCount(gs), text: String(checks.length), said: gatesSaid(checks) }, tone: gatesTone(checks) }))({ checks: (rs.some((r) => r.held) && gateRecordOf(m.name, env)) || changeGates(gs.map((g) => ({ ...g, open: openOf(m) }))) }) : null,
      clusters: [...new Set(rs.map((r) => r.cluster))].map((c) => ({ name: c, href: c === UNNAMED ? '' : detailHref('cl', c) })) };
  });
  return { from: d.from, why: d.why, ladder: d.ladder?.name ?? '', rows };
}
// Where version runs (cold test 10 C16): the environments of Where it runs whose rung runs it, from the same rows, so a
// route, a data store or a header never names an environment that still runs an older version.
export const versionRunsIn = (m: DlvSvc, version: string): string[] => (ladderRows(m)?.rows ?? []).filter((r) => r.vers.includes(version)).map((r) => r.env);
/* ── One service's delivery ladder as ladderStack rungs, shared by the service, contract and revision scenes and the
   Stage page: its environments in the ladder's promotion order, each with its Stages, the clusters they run on and the
   targets running there (opt.targets), the gates on the ladder's step into each, and where this revision stands now.
   When no Stage of the service is read, the rungs are where its targets run: no Stage, no gate, each rung its targets. ── */
export function deliveryRungs(m: DlvSvc, opt: { ver?: string; targets?: ServiceModel['targets'] } = {}) {
  const d = m.dlv; if (!d?.rows.length) return null;
  const { envs, gatesInto, fromOf } = rungEnvs(d); const viaT = d.from === 'targets'; const placed = placedRows(m);
  // a cluster reads fine only when a target on it reports its state
  const clNode = (c: string): INode => { const seen = m.targets.some((t) => t.cluster === c && t.comp !== 'Unknown'); return { kind: 'cluster-member', name: c, state: seen ? 'ok' : 'unknown', sub: seen ? 'cluster member' : 'cluster member: no target on it reports its state', href: c === UNNAMED ? null : detailHref('cl', c), kl: 'cluster-member' }; };
  // what runs on a cluster in an environment: the versions its targets report there, else the version its Stage records
  const verOn = (env: string, c: string) => { const tv = [...new Set(m.targets.filter((t) => t.env === env && t.cluster === c && t.version).map((t) => t.version))];
    const v = tv.length ? tv : [...new Set(placed.filter((r) => r.env === env && r.cluster === c && r.ver).map((r) => r.ver))]; return v.length ? `v${v.join(', v')}` : ''; };
  // the service on one cluster in one environment is one entity (stand), whether its Stage or a target draws it
  const stand = (env: string, c: string) => `stand:${m.name}/${env}/${c}`;
  const L = ladderRows(m)!.rows;
  const rungs: Rung[] = envs.map((env, i) => {
    const rows = placed.filter((r) => r.env === env); const gs = gatesInto(i); const lr = L[i];
    const cls = [...new Set(rows.map((r) => r.cluster))]; const vs = [...new Set(cls.map((c) => verOn(env, c)).filter(Boolean))]; const v = vs.length ? `runs ${vs.join(', ')} · ` : '';
    const st: St = viaT ? TC[lr.comp] ?? 'unknown' : rows.some((r) => r.unknown) ? 'unknown' : rows.some((r) => r.held) ? 'attention' : 'ok';
    return {
      env: viaT ? { kind: 'environment', name: env, state: st, sub: `${v}environment its targets report; no Stage delivers it`, href: lr.href || null, act: 'Select to open its target', kl: 'environment' }
        : { kind: 'environment', name: env, state: st, sub: `${v}environment on the platform map`, href: '#/build/path', kl: 'environment' },
      gate: gateNode(gs, env, i ? fromOf(i) : '', d.ladder?.id ?? ''), runs: vs.length ? vs.join(', ') : 'nothing read running',
      stages: viaT ? [] : rows.map((r) => ({ n: { kind: 'service', name: verOn(env, r.cluster) || 'nothing read running', ent: stand(env, r.cluster), state: r.unknown ? 'unknown' : r.held ? 'attention' : 'ok', sub: `${m.name} in ${env} on ${r.cluster} · ${r.held ? 'Stage: a change waits here for a person to decide' : 'Stage'}`, href: `#/stages/${enc(m.name)}/${enc(env)}`, act: 'Select to open this Stage', kl: 'Stage' } as INode, cluster: r.cluster })),
      clusters: cls.map(clNode), targets: [], moreHref: lr.href || undefined,
    };
  });
  (opt.targets || (viaT ? m.targets : [])).forEach((t) => { const r = rungs.find((x) => x.env.name === t.env); if (!r) return; if (!r.clusters!.some((x) => x.name === t.cluster)) r.clusters!.push(clNode(t.cluster));
    r.targets!.push({ cluster: t.cluster, n: { kind: 'service', name: verOn(t.env, t.cluster) || 'a version you cannot see', ent: stand(t.env, t.cluster), state: TC[t.comp] ?? 'unknown', kl: `target · ${t.env}`, sub: `${m.name} in ${t.env} on ${t.cluster} · target ${t.name}`, href: tHref(t.key) } }); });
  // where this revision stands now: the highest rung with a target running it
  const ver = String(opt.ver || m.version).replace(/^v/, '');
  const now = Math.max(-1, ...m.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver).map((t) => rungs.findIndex((r) => r.env.name === t.env)));
  // said: what is happening, in one sentence from the same rungs (the drawing's caption): where it runs, at which version
  // in each environment, and the gates between them
  const one = new Set(rungs.flatMap((r) => r.clusters!.map((c) => c.name)));
  const where = rungs.map((r) => { const cs = r.clusters!.map((c) => c.name); const at = r.runs === 'nothing read running' ? `nothing read running in ${r.env.name}` : `${r.runs} in ${r.env.name}`; return one.size === 1 || !cs.length ? at : `${at} on ${list(cs)}`; });
  const gated = rungs.flatMap((r, i) => { const cs = i ? changeGates(gatesInto(i)) : []; if (!cs.length) return []; const between = `between ${fromOf(i)} and ${r.env.name}`;
    return [cs.length > 1 ? `the ${cs[0].label} gate and ${cs.length - 1} more stand ${between}` : `the ${cs[0].label} gate stands ${between}`]; });
  const said = `${m.name} runs ${one.size === 1 ? `on cluster ${[...one][0]}: ` : ''}${list(where)}${gated.length ? `, and ${list(gated)}` : ''}.`;
  return { rungs, now, said, label: d.ladder ? `Ladder ${d.ladder.name}` : 'Ladder', lad: d.ladder };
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
  const keyOf = (x: X) => x.group ?? (by === 'team' ? x.team || x.owner || (x.external ? 'no owner' : 'owner not read') : domainName(x.domain));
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
  const domOf = (x: X) => x.domain || (x.group && x.group !== 'Outside your fleet' ? 'domain not read' : domainName());
  const stOf = (x: X): St => (x.external ? 'ok' : toneSt(x.inferred ? 'inferred' : x.state));
  const sv = (x: X, extra: Partial<INode> = {}) => add({ kind: x.external ? 'external' : 'service', name: x.name, state: stOf(x), sub: x.external ? 'external system' : x.inferred ? `${domOf(x)} · inferred: no contract yet` : domOf(x), href: x.href ?? detailHref(x.external ? 'ext' : 'svc', x.name), ...extra });
  // a side: its drawn models on a block at x0, its aggregate on its own platform, and the node each name is drawn as
  const block = (list: X[], x0: number, what: string, note = '', y0 = 0) => {
    const { shown, rest } = sideOf(list, stOf); const at = new Map<string, INode>();
    // by environment, a model stands in each environment it runs in; its copies after the first are keyed name<TAB>env in
    // at, so each draws its own conduit and a lookup by name finds the first
    const envd = opt.by === 'env' ? shown.flatMap((x): X[] => { const es = x.group ? [] : m.runsIn?.[x.name] ?? []; return es.length ? es.map((group, i) => ({ ...x, group, copy: i > 0 })) : [{ ...x, group: x.group ?? 'Where it runs is not read' }]; }) : shown;
    const gs = domainGroups(envd, (x) => { const n = sv(x, opt.by === 'env' && x.group ? { ent: `${x.external ? 'ext' : 'svc'}:${x.name}@${x.group}` } : {}); at.set(x.copy ? `${x.name}\t${x.group}` : x.name, n); return n; }, opt.by === 'team' ? 'team' : 'domain');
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
  const me = sv({ name: m.name, state: m.state, domain: m.domain }, { sel: true, sub: `${m.team || 'no owner'} · ${domainName(m.domain)}`, kl: opt.ver ? `revision ${opt.ver}${opt.ver === m.version ? ' · running' : ''}` : `contract v${m.version || '?'}`, ...(opt.state ? { state: opt.state, kind: 'revision', name: `${m.name} ${opt.ver}` } : {}) }); me.x = C1 + PAD; me.y = -1.2;
  const team = add({ kind: 'owner', name: m.team || 'no owner', state: m.team ? 'ok' : 'attention', sub: 'owner', href: detailHref('team', m.team), kl: 'owner', x: me.x, y: me.y + SP });
  const gp = m.origin ? add({ kind: 'golden-path', name: m.origin.path, state: 'ok', sub: `created from ${m.origin.revision}`, href: `#/golden-paths/${enc(m.origin.path)}`, kl: 'golden path', x: me.x + SP, y: me.y + SP }) : null;
  plats.push({ x: C1, y: me.y - PAD, w: Math.max(SP + 2 * PAD, nameUnits(domainName(m.domain))), d: SP + 2 * PAD + 0.5, label: domainName(m.domain) });
  // its dependencies, then one more hop, then what is outside the fleet
  const C2 = C1 + Math.max(SP + 2 * PAD, nameUnits(domainName(m.domain))) + GAP;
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
  // back rows: the offerings it consumes and the services that provide them (its claims). A composed service's heads
  // (#452 composable blocks, Stack) stand in the same row: each head is one box, its offering's title and how many parts it
  // holds; a part two heads need folds under neither and stands beside them with a conduit to each. With one more hop the
  // parts unfold behind the row, each its own box joined to its head, and each required need left empty is a dashed socket.
  const yBus1 = me.y! - PAD - 1.4;
  const offNames = [...new Set(m.claims.map((c) => c.offering))];
  const S = m.stack;
  const unfold = !!(opt.far && S);
  let partsNote = '';
  if (offNames.length || S) {
    const PH: Record<string, St> = { ready: 'ok', provisioning: 'attention', requested: 'attention', deleting: 'attention', failed: 'breaking' };
    const phSt = (p: string): St => PH[p.toLowerCase()] ?? 'unknown';
    const worst = (ss: St[]): St => ss.reduce<St>((a, b) => (RANK[b] < RANK[a] ? b : a), 'ok');
    const emptyOf = (names: string[]) => (S?.empty ?? []).filter((e) => names.includes(e.configuration));
    // the folded head: its title, and its parts' phases in one line ("10 parts, all Ready"); an empty need of it is attention
    const heads = (S?.heads ?? []).map((h) => {
      const all = [h, ...h.parts], notReady = h.parts.filter((x) => x.phase !== 'Ready').length;
      const said = h.parts.length ? `${plural(h.parts.length, 'part')}, ${notReady ? `${notReady.toLocaleString('en-US')} not Ready` : 'all Ready'}` : '';
      const st = worst([...all.map((x) => phSt(x.phase)), ...(emptyOf(all.map((x) => x.name)).length ? ['attention' as St] : [])]);
      return add({ kind: kindOfOffering(h.offering), name: h.title, state: st, sub: `configuration ${h.name} · ${h.phase}${said ? ` · ${said}` : ''}`, href: h.offering ? detailHref('off', h.offering) : null, kl: said ? `${unfold ? '▾' : '▸'} ${said}` : 'offering' });
    });
    const shared = (S?.shared ?? []).map((x) => add({ kind: kindOfOffering(x.offering), name: x.name, state: phSt(x.phase), sub: `${x.title} · shared by ${andList(x.heads)} · ${x.phase}`, href: x.offering ? detailHref('off', x.offering) : null, kl: 'shared part' }));
    // the offerings and providers rows: a conduit enters each model through the platform's front face, so the name runs past the last
    const claimed = offNames.map((o) => { const c = m.claims.find((x) => x.offering === o)!; return add({ kind: kindOfOffering(o), name: o, state: PH[c.phase] ?? 'unknown', sub: `offering · claim ${c.phase}`, href: detailHref('off', o), kl: 'offering' }); });
    const offs = [...heads, ...shared, ...claimed];
    const po = pack(offs, C1, 0, offs.length); po.y = yBus1 - 1.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); const poW = po.w - PAD + 0.5 + nameUnits('Offerings it consumes'); plats.push({ ...po, w: poW, label: 'Offerings it consumes' });
    [...heads, ...claimed].forEach((n) => edges.push({ path: [[me.x!, me.y!], [me.x!, yBus1], [n.x!, yBus1], [n.x!, n.y!]], cls: 'consumes', label: 'consumes', ids: `${me.id} ${n.id}` }));
    // a conduit from a head to what it needs runs along the lane behind the row, so it never crosses a model of the row
    const yL = po.y - 0.5;
    const need = (from: INode, to: INode, label: string) => once('need', { path: [[from.x!, from.y!], [from.x!, yL], [to.x!, yL], [to.x!, to.y!]], cls: 'other', label, ids: `${from.id} ${to.id}` });
    const headAt = new Map((S?.heads ?? []).map((h, i) => [h.name, heads[i]]));
    (S?.shared ?? []).forEach((x, i) => x.heads.forEach((h) => { const hn = headAt.get(h); if (hn) need(hn, shared[i], `shared by ${andList(x.heads)}`); }));
    if (unfold) {
      // each head's parts, then each empty need as a dashed socket, on one platform behind the row; past 12, an aggregate
      type U = { n: INode; from: INode | undefined; label: string };
      // a socket opens one sheet: Create new (the builder adds the slot's offering) or Use <existing>, each of the service's
      // other configurations of that offering (the builder opens the need's field on the configuration that needs it, set to that configuration)
      const fillSheet = (e: (typeof S.empty)[number]) => {
        const key = `fill:${e.configuration}/${e.path}`, svc = enc(m.name);
        more[key] = { title: `Fill ${e.configuration}'s ${e.path}: it needs a ${e.offering}`, items: [
          { name: 'Create new', href: withQ(`#/services/${svc}`, { edit: '1', add: e.offering }), sub: `a new ${e.offering} for ${e.configuration}`, state: 'unknown' },
          ...e.existing.map((x) => ({ name: `Use ${x}`, href: withQ(`#/services/${svc}`, { edit: '1', focus: e.configuration, field: e.path, set: x }), sub: `${x} is a ${e.offering} of ${m.name}`, state: 'ok' as St })),
        ] };
        return key;
      };
      const at = new Map<string, INode>([...headAt, ...(S!.shared.map((x, i) => [x.name, shared[i]] as [string, INode]))]);
      const items: (() => U)[] = [
        ...S!.heads.flatMap((h) => h.parts.map((x) => () => { const n = add({ kind: kindOfOffering(x.offering), name: x.name, state: phSt(x.phase), sub: `${x.title} · part of ${h.title} · ${x.phase}`, href: x.offering ? detailHref('off', x.offering) : null, kl: x.title }); at.set(x.name, n); return { n, from: headAt.get(h.name), label: 'needs' }; })),
        ...S!.empty.map((e) => () => ({ n: add({ kind: kindOfOffering(e.offering), name: `needs a ${e.offering}`, state: 'unknown' as St, stw: 'Empty: nothing fills it yet', glyph: '○', sub: `${e.configuration} needs a ${e.offering} at ${e.path}; nothing fills it yet`, act: 'Select to fill it', href: null, more: fillSheet(e), kl: 'empty need' }), from: at.get(e.configuration) ?? headAt.get(S!.heads.find((h) => h.parts.some((x) => x.name === e.configuration))?.name ?? ''), label: 'needs' })),
      ];
      const MAXP = 12, shown = items.length > MAXP ? items.slice(0, MAXP - 1) : items, rest = items.length - shown.length;
      const us = shown.map((f) => f());
      if (rest) {
        const key = 'more:parts', names = [...S!.heads.flatMap((h) => h.parts.map((x) => ({ name: x.name, sub: x.title, state: phSt(x.phase) }))), ...S!.empty.map((e) => ({ name: `needs a ${e.offering}`, sub: `${e.configuration} at ${e.path}`, state: 'unknown' as St }))].slice(shown.length);
        more[key] = { title: plural(rest, 'more part'), items: names.map((x) => ({ ...x, href: null })) };
        us.push({ n: add({ kind: 'service', name: `+${rest.toLocaleString('en-US')} more`, state: worst(names.map((x) => x.state)), sub: `${plural(rest, 'part')} not drawn`, act: 'Select to list them', href: null, more: key }), from: heads[0], label: 'needs' });
      }
      if (us.length) {
        const label = S!.heads.length === 1 ? `Parts of ${S!.heads[0].title}` : 'Parts';
        // a near-square grid whose front row stands in line with the row of heads; a conduit leaves the lane behind that row,
        // runs down the lane left of the grid and enters each part from the lane in front of its row, crossing no model
        const x0 = C1 + poW + GAP, pp = pack(us.map((u) => u.n), x0, 0, Math.ceil(Math.sqrt(us.length))), dy = po.y + po.d - pp.d;
        pp.y = dy; us.forEach((u) => (u.n.y! += dy)); plats.push({ ...pp, w: Math.max(pp.w, nameUnits(label)), label });
        const LX = x0 - GAP / 2;
        us.forEach((u) => { if (u.from) once('need', { path: [[u.from.x!, u.from.y!], [u.from.x!, yL], [LX, yL], [LX, rowL(u.n)], [u.n.x!, rowL(u.n)], [u.n.x!, u.n.y!]], cls: 'other', label: u.label, ids: `${u.from.id} ${u.n.id}` }); });
      }
    } else if (S?.heads.some((h) => h.parts.length) || S?.empty.length) partsNote = ' Show one more hop to unfold the parts of each stack.';
    if (claimed.length) {
      const pn = [...new Set(m.claims.map((c) => c.provider).filter(Boolean))];
      if (pn.length) {
        const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', sub: 'provides an offering it consumes', href: detailHref('svc', p), kl: 'provider' }));
        const yBus2 = po.y - 1.4; const pp = pack(prods, C1, 0, prods.length); pp.y = yBus2 - 1.4 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, w: pp.w - PAD + 0.5 + nameUnits('Providers'), label: 'Providers' });
        claimed.forEach((o) => { const c = m.claims.find((x) => x.offering === o.name)!; const pr = prods[pn.indexOf(c.provider)]; if (pr) edges.push({ path: [[pr.x!, pr.y!], [pr.x!, yBus2], [o.x!, yBus2], [o.x!, o.y!]], cls: 'provisions', label: 'provides', ids: `${pr.id} ${o.id}` }); });
      }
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
  return { nodes, plats, edges, more, far: !!(m.far && (m.far.callers.length || m.far.callees.length)) || !!(S?.heads.some((h) => h.parts.length) || S?.empty.length), label: `Neighbourhood of ${m.name} as an isometric diagram: ${plural(nodes.length, 'box', 'boxes')}`,
    note: `Each box is a service, team, offering or environment: ${plural(nodes.length, 'box', 'boxes')} in ${plural(plats.length, 'group')}${agg ? '; select a +N more box to list the rest' : ''}.${hidden ? ' ' + hidden : ''}${dl ? ' ' + dl.said : ''} Drag to pan, scroll or + and − to zoom.${partsNote}` };
}

/* ── One service's Stages (the Stage page): the same ladder the service scenes draw, expanded to every cluster and every
   target. The service heads it; each environment rung opens that Stage. ── */
export function stagesScene(m: DlvSvc & { state: string }): Scene {
  const { nodes, plats, edges, add } = builder();
  const dl = deliveryRungs(m, { targets: m.targets }); if (!dl) return { nodes, plats, edges, label: `${m.name} has no Stages`, note: `${m.name} declares no Stages.` };
  const viaT = m.dlv!.from === 'targets';
  if (!viaT) dl.rungs.forEach((r) => Object.assign(r.env, { href: `#/stages/${enc(m.name)}/${enc(r.env.name)}`, act: 'Select to open this Stage', sub: `Stage ${m.name} → ${r.env.name}` }));
  ladderStack({ add, plats, edges, ...dl, expanded: true, ladder: { kind: 'service', name: m.name, state: toneSt(m.state), sub: `contract v${m.version || '?'}`, href: detailHref('svc', m.name), sel: true } });
  return { nodes, plats, edges, label: `${m.name} along its Stages`, note: `${dl.said} ${viaT ? m.dlv!.why + ' Select an environment to open its target.' : 'Select an environment to open its Stage.'}` };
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
      gate: gateNode(gs, env, i ? lad.path[i - 1] : '', lad.id),
      clusters: cls.map((c) => ({ kind: 'cluster-member', name: c, state: (r!.envs.find((e) => e.name === c)!.st === 'unknown' ? 'unknown' : 'ok') as St, kl: 'runs on', sub: 'cluster member', href: detailHref('cl', c) })) }; });
  ladderStack({ add, plats, edges, rungs: R, ladder: { kind: 'ladder', name: lad.name, state: 'ok', kl: `ladder · ${lad.services.toLocaleString('en-US')} services follow it`, sub: `${lad.path.length} steps`, href: '#/build/path', act: 'Select to edit this ladder' } });
  const offeredAll = offerings.filter((o) => o.prov !== 'inferred');
  // past seven, six and an aggregate "+N more" that lists the rest in the side panel: a ladder carrying the whole starter
  // catalog stays a short row, never a thin line
  const offered = offeredAll.length > 7 ? offeredAll.slice(0, 6) : offeredAll, restOffs = offeredAll.slice(offered.length);
  const more: NonNullable<Scene['more']> = {};
  if (offered.length) {
    const offs = offered.map((o) => add({ kind: kindOfOffering(o.n), name: o.n, state: o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok', kl: 'offering', sub: `${o.v || 'no version'} · ${o.life || 'active'}`, href: detailHref('off', o.n), act: 'Select to open the offering' }));
    if (restOffs.length) {
      more['more:offerings'] = { title: `${restOffs.length.toLocaleString('en-US')} more · offerings on this ladder`, items: restOffs.map((o) => ({ name: o.n, href: detailHref('off', o.n), sub: `${o.v || 'no version'} · ${o.life || 'active'}`, state: (o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok') as St })) };
      offs.push(add({ kind: 'service', name: `+${restOffs.length.toLocaleString('en-US')} more`, state: 'ok', kl: 'offerings', sub: `${restOffs.length.toLocaleString('en-US')} not drawn`, href: null, more: 'more:offerings', act: 'Select to list them' }));
    }
    const po = pack(offs, 3.6 + GX, 0, offs.length, 3.4, PAD); po.y = -3.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); plats.push({ ...po, w: po.w - PAD + 0.5 + nameUnits('Offerings on this ladder'), label: 'Offerings on this ladder' });
    // who provides each: the services its consumable names, else the producer the fleet read; one Pacto cannot name is left out
    const provOf = (o: OffIn) => (o.src.startsWith('provided by ') ? o.src.slice(12).split(', ')[0] : o.producer || '');
    const pn = [...new Set(offered.map(provOf).filter(Boolean))];
    if (pn.length) {
      const prods = pn.map((p) => add({ kind: 'producer', name: p, state: 'ok', kl: 'provider', sub: 'provides an offering on this ladder', href: '#/sources', act: 'Select to open producers in Data sources' }));
      const yBus = po.y - 1.3; const pp = pack(prods, po.x, 0, prods.length, 3.4, PAD); pp.y = yBus - 1.3 - pp.d; prods.forEach((n) => (n.y = pp.y + PAD)); plats.push({ ...pp, w: pp.w - PAD + 0.5 + nameUnits('Providers'), label: 'Providers' });
      offs.forEach((o, i) => { if (!offered[i]) return; const pr = prods[pn.indexOf(provOf(offered[i]))]; if (!pr) return; const ly = yBus + (i % 3) * 0.25 - 0.25; edges.push({ path: [[pr.x!, pr.y!], [pr.x!, ly], [o.x!, ly], [o.x!, o.y!]], cls: 'provisions', label: 'provides', ids: `${pr.id} ${o.id}` }); });
    }
  }
  return { nodes, plats, edges, label: `Ladder ${lad.name} in isometric: ${plural(nodes.length, 'box', 'boxes')}`, note: `Ladder ${lad.name}: ${lad.path.join(', ')}, with its gates and the offerings it carries. Select a block to open it.`, ...(restOffs.length ? { more } : {}) };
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
  // past seven on a side, six, worst first as sideOf draws them, and an aggregate "+N more" that lists the rest in the side
  // panel (and counts what the spec itself folded into a "more" node), so a problem is never folded behind it
  const more: NonNullable<Scene['more']> = {};
  const side = (list: FocusNode[], key: string, title?: string): FocusNode[] => {
    const all = list.filter((n) => !n.more), folded = list.filter((n) => n.more).reduce((a, n) => a + (parseInt(n.label.replace(/[^\d]/g, ''), 10) || 0), 0);
    if (all.length <= 7 && !folded) return all;
    const worst = [...all].sort((a, b) => RANK[toneSt(a.tone || 'ok')] - RANK[toneSt(b.tone || 'ok')]);
    const shown = worst.slice(0, 6), rest = worst.slice(shown.length);
    const n = rest.length + folded; if (!n) return shown;
    more[key] = { title: `${n.toLocaleString('en-US')} more${title ? ' · ' + title.toLowerCase() : ''}`, items: rest.map((x) => ({ name: x.label, href: x.href || (x.ent ? detailHref(x.ent.split(':')[0], x.ent.split(':').slice(1).join(':')) : null), sub: x.sub, state: toneSt(x.tone || 'ok') })), ...(folded ? { note: `${folded.toLocaleString('en-US')} more on the page this drawing is on.` } : {}) };
    return [...shown, { label: `+${n.toLocaleString('en-US')} more`, sub: `${n.toLocaleString('en-US')} not drawn`, tone: 'none', grp: key }];
  };
  // one drawn object per entity (maintainer 2026-12-21): an entity a side lists twice is one model, its two lines said
  // together and its worse tone kept; one both sides list stands on the left with a conduit each way
  const key = (n: FocusNode) => n.ent || n.label;
  const once = (list: FocusNode[]) => { const m = new Map<string, FocusNode>(), out: FocusNode[] = [];
    for (const n of list) { if (n.more) { out.push(n); continue; } const o = m.get(key(n)); if (!o) { const c = { ...n }; m.set(key(n), c); out.push(c); continue; }
      o.sub = [...new Set([o.sub, n.sub].filter(Boolean))].join(' · '); if (RANK[toneSt(n.tone || 'ok')] < RANK[toneSt(o.tone || 'ok')]) o.tone = n.tone; }
    return out.filter((n) => n.more || key(n) !== key(sp.center)); };
  const lAll = once(sp.left || []), lKeys = new Set(lAll.map(key));
  const rAll = once(sp.right || []), both = rAll.filter((n) => !n.more && lKeys.has(key(n)));
  const L = side(lAll, 'more:left', sp.lt), R = side(rAll.filter((n) => !both.includes(n)), 'more:right', sp.rt); const rows = Math.max(L.length, R.length, 1);
  // each column as wide as its engraved name, its models on its middle line
  const wOf = (label?: string) => Math.max(2 * PAD, label ? nameUnits(label) : 0), wL = wOf(sp.lt), wC = wOf(sp.center.label), wR = wOf(sp.rt);
  const cy = PAD + ((rows - 1) * SP) / 2; const xL = 0, xC = (L.length ? wL + GAP : 0), xR = xC + wC + GAP;
  const c = add(sp.center, xC + wC / 2, cy, { sel: true, kind: centerKind || kindOf(sp.center) });
  const col = (list: FocusNode[], x0: number, w: number, label?: string) => { if (!list.length) return []; const ns = list.map((n, i) => add(n, x0 + w / 2, PAD + i * SP + (rows - list.length) * SP / 2, n.grp && more[n.grp] ? { more: n.grp, kind: 'service', href: null, act: 'Select to list them' } : {})); plats.push({ x: x0, y: ns[0].y! - PAD, w, d: (list.length - 1) * SP + 2 * PAD + 0.5, label: label || '' }); return ns; };
  const ln = col(L, xL, wL, sp.lt), rn = col(R, xR, wR, sp.rt); plats.push({ x: xC, y: cy - PAD, w: wC, d: 2 * PAD + 0.5, label: '', ent: entOf(c) }); // the entity's own area: its plate names it, a signpost would name it twice
  const ecls = (n: FocusNode) => (n.edge?.tone === 'err' || n.tone === 'err' ? 'breaking' : n.edge?.style === 'dash' ? 'other' : null);
  L.forEach((n, i) => { const a = ln[i]; const lane = xL + wL + GAP / 2; edges.push({ path: [[a.x!, a.y!], [lane, a.y!], [lane, c.y!], [c.x!, c.y!]], cls: ecls(n) || 'called', label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${a.id} ${c.id}` }); });
  R.forEach((n, i) => { const b = rn[i]; const lane = xR - GAP / 2; edges.push({ path: [[c.x!, c.y!], [lane, c.y!], [lane, b.y!], [b.x!, b.y!]], cls: ecls(n) || (/^offering/.test(b.kind) ? 'consumes' : 'calls'), label: i && !ecls(n) ? '' : (n.edge?.label || '').slice(0, 26), ids: `${c.id} ${b.id}` }); });
  both.forEach((n) => { const i = L.findIndex((x) => key(x) === key(n)); const a = ln[i]; if (!a) return; const lane = xL + wL + GAP / 2 + 0.4; edges.push({ path: [[c.x!, c.y! + 0.4], [lane, c.y! + 0.4], [lane, a.y! + 0.4], [a.x!, a.y! + 0.4]], cls: ecls(n) || 'calls', label: '', ids: `${c.id} ${a.id}` }); });
  return { nodes, plats, edges, more, label: `${sp.center.label} in context, drawn in isometric`, note: `${sp.center.label} in the middle.${sp.lt ? ` Left: ${sp.lt.toLowerCase()}.` : ''}${sp.rt ? ` Right: ${sp.rt.toLowerCase()}.` : ''}${Object.keys(more).length ? ' Select a +N more box to list the rest.' : ''} Hover a box for details, select it to open it.` };
}
