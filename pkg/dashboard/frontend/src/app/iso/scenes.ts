// The isometric scenes (#600 M15e) on real data: the service neighbourhood (service, contract and
// revision pages, Home's Details), one service's delivery ladder (ladderStack, shared by those scenes and the Stage
// page), one ladder on Build and a focused entity page's own focus() spec. Each reads what the page already read; a
// model the API does not answer (a producer, a registry, an agent) is left out, never invented, and a state Pacto cannot
// read is unknown, never fine.
import { pack, blocks, nameUnits, ladderStack, kindOfOffering, entOf, marksSaid, type Group, type INode, type IPlat, type IEdge, type Scene, type Rung, type St } from './geo.ts';
import { detailHref, withQ, complianceTone, plural, domainName, TERMS, andList } from '../kit/kit.ts';
import { possessive } from '../kit/words.ts';
import { builderHref } from '../kit/doors.ts';
import type { FocusSpec, FocusNode } from '../kit/Focus.svelte';
import type { ServiceModel, RingNode } from '../data/api/entity.ts';
import { byEnvOrder, type Gate } from '../data/builder/reads.ts';
import { ownerName } from '../../lib/team.ts';
import { checksOf, stepInto, stepOfStage, stepHoldSaid } from '../data/delivery.ts';
import { fact, factMore, factSaid, type Fact } from '../data/fact.svelte.ts';
import { breaks } from '../data/builder/states.ts';
import { knownTone } from '../data/status.ts';
import { stepChecks, stepTone, gatesWords, checkCountOf, type Check, type CheckCount, type GateState } from '../data/verdict.ts';
import { wordOf, toneOf, rankOf } from '../data/states.ts';
import { callerOfRow, rowText } from '../data/factRows.ts';
// R10-36: a hint names the gesture the reader has: Tap on a touch screen (a coarse pointer, no hover), else Hover
export const pointWord = () => (typeof matchMedia === 'function' && matchMedia('(hover: none)').matches ? 'Tap' : 'Hover');

const enc = encodeURIComponent;

// RC40: the one mark list lives with the drawing's geometry (geo.ts MARKS), read by every Legend
export { MARKS, markOf, type Mark } from './geo.ts';
// the page tones (kit.ts) as the four isometric states, as the server says them (pkg/facts States tone.iso, RC06);
// anything unrecognised is unknown
export const toneSt = (t?: string): St => toneOf('tone.iso', t) as St;
// a compliance status as one of those states, and its order worst first: its tone (pkg/facts States compliance.status)
// drawn as a page tone is (tone.iso), ordered as a tone is (tone.rank); one key for the compliance field (RC06 debt 2)
const compTone = (c?: string) => toneOf('compliance.status', c);
const compSt = (c?: string): St => toneSt(compTone(c));
// a drawing's states, worst first (pkg/facts States isoNode.state)
const stRank = (s: St) => rankOf('isoNode.state', s);
// a step's gates as one drawn barrier (geo.ts ladderStack), from the server's evaluation of the step (RC10, checksOf): its
// first gate's name and how many more, its mark the worst of them (a person's approval it waits for draws as attention: the
// barrier is lowered). It opens that gate on Path to production (?focus=env:<to>/gate:<ladder>:<from>><to>), or the
// ladder's gates when Pacto reads no ladder id
// tone: the step's one tone, served (pkg/facts step.tone for a service's step, ladder.tone for a ladder's), never judged here
// R17-03: a step whose gates the served step evaluation says have not run (no change judged there yet) says so, never
// "state unknown" beside a Stage list that reads the running version compliant
const notRunYet = (f: ReturnType<typeof stepChecks>) => (f.checks.state === 'known' && f.notRun.state === 'known' && f.notHere.state === 'known' && f.checks.total > 0 && f.notRun.total + f.notHere.total === f.checks.total ? 'not run yet' : undefined);
// one figure, one place (2026-12-29): several gates are named Gates, never 'Contract check +5'; the tip lists them
const gateNode = (cs: Check[], env: string, from = '', lad = '', tone = 'unknown', stw?: string): INode | null => { return cs.length ? { kind: 'gate-closed', name: cs.length > 1 ? 'Gates' : cs[0].label, state: toneOf('stepTone.iso', tone) as St, ...(stw ? { stw } : {}), sub: cs.length > 1 ? `${cs.map((c) => c.label).join(', ')} before ${env}` : `gate before ${env}`,
  href: lad && from ? withQ('#/build/path', { focus: `env:${env}/gate:${lad}:${from}>${env}` }) : '#/build/path', act: lad && from ? 'Select to open this gate' : 'Select to open the gates of this ladder' } as INode : null; };
// the platform's ladder on Build (no candidate): each gate on a step in the server's segment state, clear, holding or unknown,
// as the server says it (pkg/facts States ladderGate.tri)
const segChecks = (gs: readonly Gate[]): Check[] => gs.map((g) => ({ gate: g.type, label: g.label, tri: wordOf('ladderGate.tri', g.state, "Can't tell") as Check['tri'], state: wordOf('ladderGate.state', g.state, 'unknown') as GateState, text: `${g.label}: ${g.rule}` }));
const tHref = (key: string) => `#/targets/${key.split('/').map(enc).join('/')}`;
type Builder = () => { nodes: INode[]; plats: IPlat[]; edges: IEdge[]; add: (o: INode) => INode };
const builder: Builder = () => { const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; return { nodes, plats, edges, add: (o) => { o.id = nodes.length; nodes.push(o); return o; } }; };

export type DlvSvc = Pick<ServiceModel, 'name' | 'version' | 'targets' | 'dlv'> & Partial<Pick<ServiceModel, 'security'>>;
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
  // the gates on the step into each rung, as the server evaluated that step for its candidate (RC10); none on the first rung
  const stepAt = (i: number) => (!i ? null : stepInto(d.steps, envs[i]));
  // the isometric drawings stand a barrier only on the drawn ladder's own steps: a step into an environment off its path
  // comes from a rung the line does not draw before it (the strip still lists its gates)
  const checksInto = (i: number): Check[] => (path.indexOf(envs[i]) < 1 ? [] : checksOf(stepAt(i)));
  return { envs, stepAt, checksInto, fromOf };
}
/* ── One service's ladder in two dimensions (the service page, #600 M15h): each environment rung in promotion order, the
   gate on the step into it, the version and compliance of what runs there and its clusters; each rung opens its Stage, or
   its target when no Stage of the service is read. The same delivery read the isometric rungs and the Stage page draw. ── */
// gate: the step's gates with their results as the server evaluated them (checksOf), their one mark and the server's count
// wait: the version that waits there for a decision, when read (cold test 14 C9)
export type LadRow = { env: string; href: string; stage: boolean; vers: string[]; comp: string; stageTone: string; hold: string; wait: string; gate: { checks: Check[]; tone: string; count: CheckCount } | null; clusters: { name: string; href: string }[] };
// stageToneOf: the tone of a served step.evaluation record; unknown while read or when Pacto cannot tell
const stageToneOf = (f: Fact | null) => (f?.state === 'known' ? new URLSearchParams(f.rows[0] ?? '').get('tone') ?? 'unknown' : 'unknown');
export function ladderRows(m: DlvSvc): { from: 'stages' | 'targets'; why: string; ladder: string; rows: LadRow[] } | null {
  const d = m.dlv; if (!d?.rows.length) return null;
  const { envs, stepAt } = rungEnvs(d); const viaT = d.from === 'targets'; const placed = placedRows(m);
  const rows = envs.map((env, i): LadRow => {
    const rs = placed.filter((r) => r.env === env), ts = m.targets.filter((t) => t.env === env), sp = stepAt(i);
    // the worst compliance of what runs there; no target read there is unknown, never compliant
    const comp = ts.length ? ts.map((t) => t.comp).sort((a, b) => rankOf('tone.rank', compTone(a)) - rankOf('tone.rank', compTone(b)))[0] : 'Unknown';
    return { env, stage: !viaT, href: !viaT ? `#/stages/${enc(m.name)}/${enc(env)}` : ts[0] ? tHref(ts[0].key) : '', vers: [...new Set([...rs.map((r) => r.ver), ...ts.map((t) => t.version)].filter(Boolean))], comp,
      // R11-04: verified is the served step.evaluation of the service's Stages into env (pkg/facts: its tone, 'ok' once
      // they verified what runs and nothing holds them), never decided here from the Stage rows
      stageTone: viaT ? 'unknown' : stageToneOf(fact('step.evaluation', { object: `${m.name}/${env}` })),
      // what holds the rung and what waits there for a person, in the server's words: its Stages' steps (RC10)
      hold: rs.map((r) => stepHoldSaid(stepOfStage(d.steps, r.key ?? ''))).find(Boolean) ?? '', wait: rs.map((r) => stepOfStage(d.steps, r.key ?? '')?.waits).find(Boolean) ?? '',
      // RC10: the step's gates with their results for its candidate (or the record of how what runs landed), as the server
      // evaluated them: the list the Stage page and the decision page draw
      gate: sp?.gates?.length ? ((F) => ({ checks: checksOf(sp), count: { ...checkCountOf(F.checks, F.platform, F.services), said: gatesWords(F) }, tone: stepTone(F) }))(stepChecks(m.name, env)) : null,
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
  const { envs, checksInto, fromOf } = rungEnvs(d); const viaT = d.from === 'targets'; const placed = placedRows(m);
  // a cluster reads fine only when a target on it reports its state
  const clNode = (c: string): INode => { const seen = m.targets.some((t) => t.cluster === c && t.comp !== 'Unknown'); return { kind: 'cluster-member', name: c, state: seen ? 'ok' : 'unknown', sub: seen ? 'cluster member' : 'cluster member: no target on it reports its state', href: c === UNNAMED ? null : detailHref('cl', c), kl: 'cluster-member' }; };
  // what runs on a cluster in an environment: the versions its targets report there, else the version its Stage records
  const verOn = (env: string, c: string) => { const tv = [...new Set(m.targets.filter((t) => t.env === env && t.cluster === c && t.version).map((t) => t.version))];
    const v = tv.length ? tv : [...new Set(placed.filter((r) => r.env === env && r.cluster === c && r.ver).map((r) => r.ver))]; return v.length ? `v${v.join(', v')}` : ''; };
  // the service on one cluster in one environment is one entity (stand), whether its Stage or a target draws it
  const stand = (env: string, c: string) => `stand:${m.name}/${env}/${c}`;
  const L = ladderRows(m)!.rows;
  const rungs: Rung[] = envs.map((env, i) => {
    const rows = placed.filter((r) => r.env === env); const gs = checksInto(i); const lr = L[i];
    const cls = [...new Set(rows.map((r) => r.cluster))]; const vs = [...new Set(cls.map((c) => verOn(env, c)).filter(Boolean))]; const v = vs.length ? `runs ${vs.join(', ')} · ` : '';
    // the environment's and each Stage's tone are the server's (counts.byEnvironment tone, StageRow tone), never re-derived
    const st: St = viaT ? compSt(lr.comp) : ((d.tones?.[env] ?? 'unknown') as St);
    return {
      env: viaT ? { kind: 'environment', name: env, state: st, sub: `${v}environment its targets report; no Stage delivers it`, href: lr.href || null, act: 'Select to open its target', kl: 'environment' }
        : { kind: 'environment', name: env, state: st, sub: `${v}environment on the platform map`, href: '#/build/path', kl: 'environment' },
      gate: ((sf) => gateNode(gs, env, i ? fromOf(i) : '', d.ladder?.id ?? '', stepTone(sf), notRunYet(sf)))(stepChecks(m.name, env)), runs: vs.length ? vs.join(', ') : 'nothing read running',
      stages: viaT ? [] : rows.map((r) => ({ n: { kind: 'service', name: verOn(env, r.cluster) || 'nothing read running', ent: stand(env, r.cluster), state: ((r.tone ?? 'unknown') as St), sub: `${m.name} in ${env} on ${r.cluster} · ${stepHoldSaid(stepOfStage(d.steps, r.key ?? '')) ? `Stage: ${stepHoldSaid(stepOfStage(d.steps, r.key ?? ''))}` : 'Stage'}`, href: `#/stages/${enc(m.name)}/${enc(env)}`, act: 'Select to open this Stage', kl: 'Stage' } as INode, cluster: r.cluster })),
      clusters: cls.map(clNode), targets: [], moreHref: lr.href || undefined,
    };
  });
  (opt.targets || (viaT ? m.targets : [])).forEach((t) => { const r = rungs.find((x) => x.env.name === t.env); if (!r) return; if (!r.clusters!.some((x) => x.name === t.cluster)) r.clusters!.push(clNode(t.cluster));
    r.targets!.push({ cluster: t.cluster, n: { kind: 'service', name: verOn(t.env, t.cluster) || 'a version you cannot see', ent: stand(t.env, t.cluster), state: compSt(t.comp), kl: `target · ${t.env}`, sub: `${m.name} in ${t.env} on ${t.cluster} · target ${t.name}`, href: tHref(t.key) } }); });
  // where this revision stands now: the highest rung with a target running it
  const ver = String(opt.ver || m.version).replace(/^v/, '');
  const now = Math.max(-1, ...m.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver).map((t) => rungs.findIndex((r) => r.env.name === t.env)));
  // said: what is happening, in one sentence from the same rungs (the drawing's caption): where it runs, at which version
  // in each environment, and the gates between them
  const one = new Set(rungs.flatMap((r) => r.clusters!.map((c) => c.name)));
  const where = rungs.map((r) => { const cs = r.clusters!.map((c) => c.name); const at = r.runs === 'nothing read running' ? `nothing read running in ${r.env.name}` : `${r.runs} in ${r.env.name}`; return one.size === 1 || !cs.length ? at : `${at} on ${list(cs)}`; });
  const gated = rungs.flatMap((r, i) => { const cs = checksInto(i); if (!cs.length) return []; const between = `between ${fromOf(i)} and ${r.env.name}`;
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
// the models a side draws, worst first when it overflows, and the rest its aggregate lists
function sideOf<T>(list: T[], st: (x: T) => St, max = MAXC): { shown: T[]; rest: T[] } {
  if (list.length <= max) return { shown: list, rest: [] };
  const s = [...list].sort((a, b) => stRank(st(a)) - stRank(st(b)));
  return { shown: s.slice(0, max - 1), rest: s.slice(max - 1) };
}
// groups by domain; past four groups, the domains with one model share one platform
// by team (the fleet view grouped by team): the owner the graph read, or "owner not read", never a guess
function domainGroups(list: X[], nodeOf: (x: X) => INode, by: 'domain' | 'team' = 'domain'): Group[] {
  const keyOf = (x: X) => x.group ?? (by === 'team' ? ownerName(x.team || x.owner || '') || (x.external ? 'no owner' : 'owner not read') : domainName(x.domain));
  const g = new Map<string, X[]>(); list.forEach((x) => { const k = keyOf(x); (g.get(k) || g.set(k, []).get(k)!).push(x); });
  let gs = [...g].map(([label, l]) => ({ label, l }));
  const many = by === 'team' ? 'teams' : 'domains';
  // the shared platform names what it holds, never a count the client makes of them (R11-01, RC12)
  if (gs.length > 4) { const one = gs.filter((x) => x.l.length === 1); if (one.length > 1) gs = [...gs.filter((x) => x.l.length > 1), { label: one.length === gs.length ? `One platform for all ${many}` : `Other ${many}`, l: one.flatMap((x) => x.l) }]; }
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
  const block = (list: X[], x0: number, what: string, note = '', y0 = 0, f: Fact | null = null) => {
    const { shown, rest } = sideOf(list, stOf); const at = new Map<string, INode>();
    // by environment, a model stands in each environment it runs in; its copies after the first are keyed name<TAB>env in
    // at, so each draws its own conduit and a lookup by name finds the first
    const envd = opt.by === 'env' ? shown.flatMap((x): X[] => { const es = x.group ? [] : m.runsIn?.[x.name] ?? []; return es.length ? es.map((group, i) => ({ ...x, group, copy: i > 0 })) : [{ ...x, group: x.group ?? 'Where it runs is not read' }]; }) : shown;
    const gs = domainGroups(envd, (x) => { const n = sv(x, opt.by === 'env' && x.group ? { ent: `${x.external ? 'ext' : 'svc'}:${x.name}@${x.group}` } : {}); at.set(x.copy ? `${x.name}\t${x.group}` : x.name, n); return n; }, opt.by === 'team' ? 'team' : 'domain');
    if (rest.length) {
      const key = what + ':' + nodes.length /* an id unique in the scene, never a figure */, worst = rest.map(stOf).sort((a, b) => stRank(a) - stRank(b))[0];
      // the aggregate's figure is the served fact behind the side (its total past the models drawn); a side no fact counts
      // names what it holds, never a count the client makes (R11-01, RC12)
      // null while the fact is read or when Pacto cannot tell: the aggregate then names what it holds, never a count
      const n = f?.state === 'known' ? factMore(f, shown.length) : null;
      const agg = add({ kind: 'service', name: n ? `+${plural(n, 'more ' + what.replace(/s$/, ''), 'more ' + what)}` : `More ${what}`, state: worst, sub: n ? `${plural(n, what.replace(/s$/, ''), what)} not drawn` : `${what} not drawn`, act: 'Select to list them', href: null, more: key });
      rest.forEach((x) => at.set(x.name, agg));
      more[key] = { title: n ? plural(n, 'more ' + what.replace(/s$/, ''), 'more ' + what) : `More ${what}`, items: rest.map((x) => ({ name: x.name, href: x.href ?? detailHref(x.external ? 'ext' : 'svc', x.name), sub: x.external ? 'external system' : domOf(x), state: stOf(x) })), ...(note ? { note } : {}) };
      gs.push({ label: `More ${what}`, ns: [agg] });
    }
    const b = blocks(gs, x0, y0, SP, PAD); plats.push(...b.plats); return { ...b, at, x0, y0 };
  };
  // a label another conduit of the same side already says waits for hover
  const said = new Set<string>(); const once = (side: string, e: IEdge) => { const k = `${side}:${e.label}`; if (e.label && said.has(k)) e.hover = true; said.add(k); edges.push(e); };
  // a model the graph read names no domain for has its domain unread, never "no domain": it groups under what it is
  const unread = (l: RingNode[], group: string): X[] => l.map((x) => (x.domain ? x : { ...x, group }));
  const own = (x: X): X => (x.team || !m.owners?.[x.name] ? x : { ...x, team: m.owners[x.name] });
  // RC10: the callers are the served set (pkg/facts Callers: declared, observed and routed, each once), each row dressed as
  // served; a caller only a source saw, with no domain read, groups as an observed caller
  const CF = fact(m.callers.key, { object: m.callers.object });
  // callers Pacto cannot tell (or still reads) stand as one unknown node that opens nothing, never as a service nobody calls
  const consAll: X[] = CF.state === 'known' ? CF.rows.map(callerOfRow).map(({ how: _how, ...d }): X => (d.domain || d.recon !== 'observed' ? d : { ...d, group: 'Observed callers' })).map(own)
    : [{ name: CF.state === 'loading' ? 'Reading who calls it' : 'Callers unknown', state: 'unknown', group: 'Who calls it', href: '' }];
  const unres = m.deps.filter((d) => d.unresolved); const depsAll = m.deps.filter((d) => !d.unresolved);
  const deps = depsAll.filter((d) => !d.ext); const exts = depsAll.filter((d) => d.ext);
  const F = opt.far && m.far ? m.far : null;
  const hidden = m.hiddenConsumers ? `${plural(m.hiddenConsumers, 'more caller')} you cannot see.` : '';
  // the callers, and in front of them the callers of its callers (one more hop), so the drawing grows in depth, not in a line
  const xC = 0;
  const c0 = block(consAll, xC, 'callers', hidden, 0, CF);
  if (CF.state !== 'known') Object.assign(c0.at.get(consAll[0].name)!, { sub: CF.state === 'loading' ? 'Pacto is reading who calls it' : 'Pacto cannot tell who calls it', href: null });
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
  drawnOnce(c2.at).forEach(([name, n]) => { const { d } = depX.find((x) => x.name === name.split('\t')[0])!; const brk = breaks(n, d); once('out', { path: toRight(C2 - GAP / 2, n), ...(n.more ? { cls: 'calls', label: '' } : callOf(d, brk ? 'breaking' : 'calls')), ids: `${me.id} ${n.id}` }); });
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
    // every tone, phase word and parts line is the server's (fleet ServiceParts): a head's box is its Worst, its parts' line its Said
    const heads = (S?.heads ?? []).map((h) => add({ kind: kindOfOffering(h.offering ?? ''), name: h.title, state: toneSt(h.worst), sub: `configuration ${h.configuration} · ${h.word}${h.said ? ` · ${h.said}` : ''}`, href: h.offering ? detailHref('off', h.offering) : null, kl: h.said ? `${unfold ? '▾' : '▸'} ${h.said}` : 'offering' }));
    const shared = (S?.shared ?? []).map((x) => add({ kind: kindOfOffering(x.offering ?? ''), name: x.configuration, state: toneSt(x.tone), sub: `${x.title} · shared by ${andList(x.heads ?? [])} · ${x.word}`, href: x.offering ? detailHref('off', x.offering) : null, kl: 'shared part' }));
    const claimed = offNames.map((o) => { const c = m.claims.find((x) => x.offering === o)!; return add({ kind: kindOfOffering(o), name: o, state: toneSt(c.tone), sub: `offering · claim ${c.phase}`, href: detailHref('off', o), kl: 'offering' }); });
    // a configuration whose needs the server could not read leaves the stack partial (S.unread): one unknown box says so,
    // never a stack drawn as complete
    const unread = S?.unread ? [add({ kind: 'service', name: 'Parts unknown', state: 'unknown', stw: "Can't tell: some needs were not read", sub: S.unread, href: null, kl: 'unknown parts' })] : [];
    const offs = [...heads, ...shared, ...claimed, ...unread];
    const po = pack(offs, C1, 0, offs.length); po.y = yBus1 - 1.4 - po.d; offs.forEach((n) => (n.y = po.y + PAD)); const poW = po.w - PAD + 0.5 + nameUnits('Offerings it consumes'); plats.push({ ...po, w: poW, label: 'Offerings it consumes' });
    [...heads, ...claimed].forEach((n) => edges.push({ path: [[me.x!, me.y!], [me.x!, yBus1], [n.x!, yBus1], [n.x!, n.y!]], cls: 'consumes', label: 'consumes', ids: `${me.id} ${n.id}` }));
    // a conduit from a head to what it needs runs along the lane behind the row, so it never crosses a model of the row
    const yL = po.y - 0.5;
    const need = (from: INode, to: INode, label: string) => once('need', { path: [[from.x!, from.y!], [from.x!, yL], [to.x!, yL], [to.x!, to.y!]], cls: 'other', label, ids: `${from.id} ${to.id}` });
    const headAt = new Map((S?.heads ?? []).map((h, i) => [h.configuration, heads[i]]));
    (S?.shared ?? []).forEach((x, i) => (x.heads ?? []).forEach((h) => { const hn = headAt.get(h); if (hn) need(hn, shared[i], `shared by ${andList(x.heads ?? [])}`); }));
    if (unfold) {
      // each head's parts, then each empty need as a dashed socket, on one platform behind the row; past 12, an aggregate
      type U = { n: INode; from: INode | undefined; label: string };
      // a socket opens one sheet: Create new (the builder adds the slot's offering) or Use <existing>, each of the service's
      // other configurations of that offering (the builder opens the need's field on the configuration that needs it, set to that configuration)
      const fillSheet = (e: NonNullable<NonNullable<typeof S>['empty']>[number]) => {
        const key = `fill:${e.configuration}/${e.path}`;
        more[key] = { title: `Fill ${possessive(e.configuration)} ${e.path}: it needs a ${e.offering}`, items: [
          { name: 'Create new', href: builderHref({ svc: m.name, add: e.offering }), sub: `a new ${e.offering} for ${e.configuration}`, state: 'unknown' },
          ...(e.existing ?? []).map((x) => ({ name: `Use ${x}`, href: builderHref({ svc: m.name, focus: e.configuration, field: e.path, set: x }), sub: `${x} is a ${e.offering} of ${m.name}`, state: 'ok' as St })),
        ] };
        return key;
      };
      const at = new Map<string, INode>([...headAt, ...((S!.shared ?? []).map((x, i) => [x.configuration, shared[i]] as [string, INode]))]);
      const items: (() => U)[] = [
        ...(S!.heads ?? []).flatMap((h) => (h.parts ?? []).map((x) => () => { const n = add({ kind: kindOfOffering(x.offering ?? ''), name: x.configuration, state: toneSt(x.tone), sub: `${x.title} · part of ${h.title} · ${x.word}`, href: x.offering ? detailHref('off', x.offering) : null, kl: x.title }); at.set(x.configuration, n); return { n, from: headAt.get(h.configuration), label: 'needs' }; })),
        ...(S!.empty ?? []).map((e) => () => ({ n: add({ kind: kindOfOffering(e.offering), name: `needs a ${e.offering}`, state: 'unknown' as St, stw: 'Empty: nothing fills it yet', glyph: '○', sub: `${e.configuration} needs a ${e.offering} at ${e.path}; nothing fills it yet`, act: 'Select to fill it', href: null, more: fillSheet(e), kl: 'empty need' }), from: at.get(e.configuration) ?? headAt.get((S!.heads ?? []).find((h) => (h.parts ?? []).some((x) => x.configuration === e.configuration))?.configuration ?? ''), label: 'needs' })),
      ];
      const MAXP = 12, shown = items.length > MAXP ? items.slice(0, MAXP - 1) : items;
      const us = shown.map((f) => f());
      if (shown.length < items.length) {
        // the parts not drawn: named in the side panel, never counted here (R11-01, RC12); the box is the worst served tone among them
        const key = 'more:parts', names = [...(S!.heads ?? []).flatMap((h) => (h.parts ?? []).map((x) => ({ name: x.configuration, sub: x.title, state: toneSt(x.tone) }))), ...(S!.empty ?? []).map((e) => ({ name: `needs a ${e.offering}`, sub: `${e.configuration} at ${e.path}`, state: 'unknown' as St }))].slice(shown.length);
        more[key] = { title: 'More parts', items: names.map((x) => ({ ...x, href: null })) };
        us.push({ n: add({ kind: 'service', name: 'More parts', state: names.map((x) => x.state).sort((a, b) => stRank(a) - stRank(b))[0], sub: 'parts not drawn', act: 'Select to list them', href: null, more: key }), from: heads[0], label: 'needs' });
      }
      if (us.length) {
        const label = S!.heads?.length === 1 ? `Parts of ${S!.heads[0].title}` : 'Parts';
        // a near-square grid whose front row stands in line with the row of heads; a conduit leaves the lane behind that row,
        // runs down the lane left of the grid and enters each part from the lane in front of its row, crossing no model
        const x0 = C1 + poW + GAP, pp = pack(us.map((u) => u.n), x0, 0, Math.ceil(Math.sqrt(us.length))), dy = po.y + po.d - pp.d;
        pp.y = dy; us.forEach((u) => (u.n.y! += dy)); plats.push({ ...pp, w: Math.max(pp.w, nameUnits(label)), label });
        const LX = x0 - GAP / 2;
        us.forEach((u) => { if (u.from) once('need', { path: [[u.from.x!, u.from.y!], [u.from.x!, yL], [LX, yL], [LX, rowL(u.n)], [u.n.x!, rowL(u.n)], [u.n.x!, u.n.y!]], cls: 'other', label: u.label, ids: `${u.from.id} ${u.n.id}` }); });
      }
    } else if (S?.heads?.some((h) => h.parts?.length) || S?.empty?.length) partsNote = ' Show one more hop to unfold the parts of each stack.';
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
      ladder: { kind: 'ladder', name: dl.lad?.name || 'no ladder read', state: knownTone(dl.lad), sub: 'the ladder this service follows', href: dl.lad ? withQ('#/build', { focus: 'ladder:' + dl.lad.id }) : null, act: 'Select to open this ladder', kl: 'ladder' } });
    // the service follows the ladder: a conduit between the owner and the golden path down to the ladder, never a slab
    // with nothing on it bridging the gap the dependency columns leave
    const lx = me.x! + SP / 2; edges.push({ path: [[me.x!, me.y!], [lx, me.y!], [lx, head.y!], [head.x!, head.y!]], cls: 'delivers', label: 'follows', ids: `${me.id} ${head.id}` });
  }
  const agg = Object.keys(more).length;
  return { nodes, plats, edges, more, far: !!(m.far && (m.far.callers.length || m.far.callees.length)) || !!(S?.heads?.some((h) => h.parts?.length) || S?.empty?.length), label: `Neighbourhood of ${m.name} as an isometric diagram`,
    note: `Each box is a service, team, offering or environment, standing in its group${agg ? '; select a +N more box to list the rest' : ''}.${hidden ? ' ' + hidden : ''}${dl ? ' ' + dl.said : ''} Drag to pan, scroll or + and − to zoom.${partsNote}` };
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
// pub (R14-05, RC10): the ladder as published (null: the whole ladder is new; undefined: no draft to compare). A step, gate
// or order the draft proposes is drawn in the proposed pattern and said so, never as live; proposedOf is the one comparison
export function proposedOf(lad: Pick<LadIn, 'path' | 'gates'>, pub: Pick<LadIn, 'path' | 'gates'> | null | undefined) {
  if (pub === undefined) return { order: false, steps: new Set<string>(), gates: new Set<string>() };
  const pp = pub?.path ?? [], seg = (p: string[]) => new Set(p.slice(1).map((e, i) => `${p[i]}>${e}`)), ps = seg(pp);
  const steps = new Set(lad.path.filter((e) => !pp.includes(e)));
  const gates = new Set([...seg(lad.path)].filter((k) => !ps.has(k) || JSON.stringify(lad.gates[k] ?? []) !== JSON.stringify(pub?.gates[k] ?? [])));
  return { order: JSON.stringify(lad.path) !== JSON.stringify(pp), steps, gates };
}
export function ladderScene(lad: LadIn, rungs: RungIn[], offerings: OffIn[], pub?: LadIn | null): Scene {
  const { nodes, plats, edges, add } = builder(); const PAD = 1.3, GX = 1.6;
  const pr = proposedOf(lad, pub);
  // a rung's state is the worst of its places, each a target's mark (pkg/facts States target.mark) drawn as its tone is
  const st = (r?: RungIn): St => (r?.envs ?? []).map((e) => toneSt(toneOf('target.mark', e.st))).sort((a, b) => rankOf('isoNode.state', a) - rankOf('isoNode.state', b))[0] ?? 'ok';
  const R: Rung[] = lad.path.map((env, i) => { const r = rungs.find((x) => x.id === env || x.name === env); const gs = i ? lad.gates[`${lad.path[i - 1]}>${env}`] ?? [] : [];
    const cls = [...new Set((r?.envs ?? []).map((e) => e.name))];
    const pEnv = pr.steps.has(env), seg = i ? `${lad.path[i - 1]}>${env}` : '', g0 = gateNode(segChecks(gs), env, i ? lad.path[i - 1] : '', lad.id, i && !pr.gates.has(seg) ? ((f) => (f.state === 'known' && f.rows[0] ? rowText(f.rows[0]) : 'unknown'))(fact('ladder.tone', { object: `${lad.name}/${seg}` })) : 'unknown');
    return { env: { kind: 'environment', name: r?.name || env, state: pEnv ? 'unknown' : st(r), ...(pEnv ? { proposed: true, stw: 'Proposed, not published' } : {}), kl: 'environment', sub: pEnv ? 'proposed environment, not published yet' : r ? 'environment' : 'environment Pacto read no Stage in', href: withQ('#/build', { focus: 'env:' + env }), act: 'Select to open this environment' },
      gate: g0 && pr.gates.has(seg) ? { ...g0, proposed: true, stw: 'Proposed, not published', sub: `proposed gate before ${env}, not published yet` } : g0,
      clusters: cls.map((c) => ({ kind: 'cluster-member', name: c, state: (r!.envs.find((e) => e.name === c)!.st === 'unknown' ? 'unknown' : 'ok') as St, kl: 'runs on', sub: 'cluster member', href: detailHref('cl', c) })) }; });
  const changed = pr.order || pr.steps.size > 0 || pr.gates.size > 0;
  ladderStack({ add, plats, edges, rungs: R, ladder: { kind: 'ladder', name: lad.name, state: changed ? 'unknown' : 'ok', ...(changed ? { proposed: true, stw: 'Proposed, not published' } : {}), kl: `ladder · ${factSaid(fact('ladders.services', { object: lad.name }))} follow it`, sub: changed ? `proposed ${lad.path.join(' → ')}${pub?.path.length ? `; published ${pub.path.join(' → ')}` : '; not published yet'}` : lad.path.join(' → '), href: '#/build/path', act: 'Select to edit this ladder' } });
  const offeredAll = offerings.filter((o) => o.prov !== 'inferred');
  // past seven, six and an aggregate "+N more" that lists the rest in the side panel: a ladder carrying the whole starter
  // catalog stays a short row, never a thin line
  const offered = offeredAll.length > 7 ? offeredAll.slice(0, 6) : offeredAll, restOffs = offeredAll.slice(offered.length);
  const more: NonNullable<Scene['more']> = {};
  if (offered.length) {
    const offs = offered.map((o) => add({ kind: kindOfOffering(o.n), name: o.n, state: o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok', kl: 'offering', sub: `${o.v || 'no version'} · ${o.life || 'active'}`, href: detailHref('off', o.n), act: 'Select to open the offering' }));
    if (restOffs.length) {
      more['more:offerings'] = { title: 'More offerings on this ladder', items: restOffs.map((o) => ({ name: o.n, href: detailHref('off', o.n), sub: `${o.v || 'no version'} · ${o.life || 'active'}`, state: (o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok') as St })) };
      offs.push(add({ kind: 'service', name: 'More offerings', state: 'ok', kl: 'offerings', sub: 'not drawn', href: null, more: 'more:offerings', act: 'Select to list them' }));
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
  return { nodes, plats, edges, label: `Ladder ${lad.name} in isometric`, note: `Ladder ${lad.name}: ${lad.path.join(', ')}, with its gates and the offerings it carries.${changed ? ` Dotted steps and gates are proposed and not published yet${pub?.path.length ? `: what runs is ${pub.path.join(', ')}` : ''}.` : ''} Select a block to open it.`, ...(restOffs.length ? { more } : {}) };
}

/* ── Build, The catalog (W3 P3, #706 4.2): what teams can use, at the offering's level, as boxes in the same scene: each
   interface family a plate of its offerings, the golden paths on a plate of their own (each box marked a golden path).
   A long catalog folds: past CAT_PER boxes a family's plate draws CAT_PER - 1 and a "More in <family>" box that opens the
   family alone (fold), its offerings paged by CAT_PAGE (page); past CAT_FAMS families the rest are listed in the side
   panel, each opening its fold. Every box opens the offering's Build page, where How is this made? steps down. ── */
export type CatOff = { n: string; v: string; life: string; fam?: string; iface?: string };
export type CatGp = { n: string; v: string };
export const CAT_PER = 12, CAT_PAGE = 24, CAT_FAMS = 9;
// the family an offering folds under: its interface's family, else its interface, else none
export const famOf = (o: Pick<CatOff, 'fam' | 'iface'>) => o.fam || o.iface || 'no interface';
export function catalogScene(offs: readonly CatOff[], gps: readonly CatGp[], opt: { fold?: string; page?: number; foldHref: (fam: string, page: number) => string }): Scene & { pages: number } {
  const { nodes, plats, edges, add } = builder();
  const offNode = (o: CatOff): INode => add({ kind: kindOfOffering(o.n, o.fam ?? ''), name: o.n, ent: 'off:' + o.n, state: o.life === 'deprecated' ? 'attention' : o.life === 'unknown' ? 'unknown' : 'ok', kl: 'offering', sub: `${o.v || 'no version'}${o.iface ? ` · implements ${o.iface}` : ''}`, href: `#/build/offer/${enc(o.n)}`, act: 'Select to open the offering' });
  const fams = new Map<string, CatOff[]>();
  for (const o of [...offs].sort((a, b) => a.n.localeCompare(b.n))) { const f = famOf(o); fams.set(f, [...(fams.get(f) ?? []), o]); }
  const groups: Group[] = []; const more: NonNullable<Scene['more']> = {};
  let pages = 1;
  if (opt.fold) {
    const all = fams.get(opt.fold) ?? []; pages = Math.max(1, Math.ceil(all.length / CAT_PAGE));
    const p = Math.min(Math.max(1, Math.floor(opt.page ?? 1) || 1), pages);
    groups.push({ label: opt.fold, ns: all.slice((p - 1) * CAT_PAGE, p * CAT_PAGE).map(offNode) });
  } else {
    const names = [...fams.keys()].sort((a, b) => a.localeCompare(b)), shown = names.length > CAT_FAMS ? names.slice(0, CAT_FAMS - 1) : names;
    for (const f of shown) {
      const list = fams.get(f)!, cut = list.length > CAT_PER;
      const ns = (cut ? list.slice(0, CAT_PER - 1) : list).map(offNode);
      if (cut) ns.push(add({ kind: 'service', name: `More in ${f}`, state: 'ok', kl: 'offerings', sub: 'not drawn here', href: opt.foldHref(f, 1), act: 'Select to open this family' }));
      groups.push({ label: f, ns });
    }
    if (names.length > shown.length) {
      more['more:families'] = { title: 'More interface families', items: names.slice(shown.length).map((f) => ({ name: f, href: opt.foldHref(f, 1), sub: 'interface family', state: 'ok' as St })) };
      groups.push({ label: 'More families', ns: [add({ kind: 'service', name: 'More families', state: 'ok', kl: 'families', sub: 'not drawn', href: null, more: 'more:families', act: 'Select to list them' })] });
    }
    if (gps.length) {
      const g = [...gps].sort((a, b) => a.n.localeCompare(b.n)), cut = g.length > CAT_PER;
      const ns = (cut ? g.slice(0, CAT_PER - 1) : g).map((x) => add({ kind: 'golden-path', name: x.n, ent: 'gp:' + x.n, state: 'ok', kl: 'golden path', sub: `golden path · ${x.v || 'no version'}`, href: `#/build/golden-paths/${enc(x.n)}`, act: 'Select to open the golden path' }));
      if (cut) { more['more:golden'] = { title: 'More golden paths', items: g.slice(CAT_PER - 1).map((x) => ({ name: x.n, href: `#/build/golden-paths/${enc(x.n)}`, sub: 'golden path', state: 'ok' as St })) }; ns.push(add({ kind: 'service', name: 'More golden paths', state: 'ok', kl: 'golden paths', sub: 'not drawn', href: null, more: 'more:golden', act: 'Select to list them' })); }
      groups.push({ label: 'Golden paths', ns });
    }
  }
  plats.push(...blocks(groups, 0, 0).plats);
  const note = opt.fold ? `The offerings of the interface family ${opt.fold}${pages > 1 ? ', one page at a time' : ''}. Select one to open it and see how it is made.` : `Each plate is an interface family with its offerings${gps.length ? ', and the golden paths stand on their own plate' : ''}. A family too long to draw ends on a More box that opens it. Select a box to open it and see how it is made.`;
  return { nodes, plats, edges, label: opt.fold ? `The catalog, family ${opt.fold}, in isometric` : 'The catalog in isometric', note, pages, ...(Object.keys(more).length ? { more } : {}) };
}

/* ── A focused detail page's own focus() spec, drawn in isometric: what points at the entity on the left, the entity on
   its platform in the middle, what it points at on the right ── */
const kindOf = (n: { ent?: string; label: string; sub?: string }) => { const [k, name] = (n.ent || '').split(/:(.*)/); const t = `${n.label} ${n.sub || ''}`.toLowerCase();
  return ({ svc: 'service', ext: 'external', off: kindOfOffering(name || n.label), team: 'owner', cl: 'cluster-member', src: 'source', dom: 'domain', stage: 'stage', chg: 'revision' } as Record<string, string>)[k]
    || (/golden path/.test(t) ? 'golden-path' : /cluster/.test(t) ? 'cluster-member' : /target/.test(t) ? 'target' : /offering/.test(t) ? kindOfOffering(n.label) : /gate|policy/.test(t) ? 'policy' : /repositor/.test(t) ? 'repository' : /team|owner/.test(t) ? 'owner' : /decision|approv/.test(t) ? 'operation' : /external/.test(t) ? 'external' : /image|sbom|scan|advisory/.test(t) ? 'source' : /environment/.test(t) ? 'environment' : 'service'); };
// the routes whose focus figure is drawn in isometric: the focused entity pages of the copy's DETAIL_ROUTES; an owner
// stays 2D (the maintainer's M14 scope: lists only), as do impact, compare, history charts and the overviews
export const ISO_DETAIL = /^\/(offerings|golden-paths|domains|clusters|externals|vulnerabilities|sources|people|targets|repositories)\/[^/]+$/;
// audit r3 W32 (RC40): a plate's short line names what its mark means: of a sub of several facts ('accepts ^16.0.0 · not
// compliant'), the last, the state the ✕, ▲ or ? beside it stands for; the rest stays in the tooltip (sub)
// R11-36: a line cut to fit ends with an ellipsis, so a cut reason never reads as the whole one (the full line is the tooltip)
export const klOf = (sub: string) => { const s = sub.split(' · ').at(-1) ?? ''; return s.length > 30 ? `${s.slice(0, 29).trimEnd()}…` : s; };
// R4-28 (RC40): the caption names each side by its plate's engraved label, never Left or Right (the isometric drawing
// runs diagonally), and a label that is a glossary word says what it means ('Reported by': the data source that showed it)
// R5-23 (RC40): a plate's sentence is read from the list the plate draws: its name, what it means when the glossary knows
// the word, and the models on it by name (a +N more box said as a count), never a template ("what hosts") and never a
// plate that draws nothing
export const plateSaid = (label: string | undefined, drawn: readonly { label: string; more?: unknown; grp?: string }[] = []): string => {
  if (!label || !drawn.length) return '';
  const t = Object.values(TERMS).find(([w]) => w.toLowerCase() === label.toLowerCase());
  // R8-30 (RC40): only the aggregate "+N more" box (its grp a more: key, from side()) is said as a count; a node a page
  // groups for its own reasons (a CVE's revisions by where they run) is a drawn model and is named like every other
  const agg = (n: { grp?: string }) => !!n.grp?.startsWith('more:');
  const names = drawn.filter((n) => !agg(n)).map((n) => n.label), more = drawn.find(agg)?.label.replace(/^\+/, '') ?? '';
  const on = [...names, ...(more ? [more] : [])];
  return ` On the plate “${label}”${t ? ` (${t[1].replace(/\.$/, '').replace(/^./, (c) => c.toLowerCase())})` : ''}: ${on.length > 1 ? `${on.slice(0, -1).join(', ')} and ${on.at(-1)}` : on[0]}.`;
};
// R7-31 (RC40): where the focused entity stands, said from the plates drawn around it, never "in the middle" (the
// isometric drawing runs diagonally, and an entity with one side only sits at its end)
export const centerSaid = (c: string, lt: string, rt: string): string => (lt && rt ? `${c}, between “${lt}” and “${rt}”.` : lt || rt ? `${c}, beside “${lt || rt}”.` : `${c}, on its own plate.`);
export function focusScene(sp: FocusSpec, centerKind?: string | null): Scene {
  const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = []; const SP = 3.2, PAD = 1.3, GAP = 3.4;
  const add = (n: FocusSpec['center'] & { edge?: FocusNode['edge']; pk?: string }, x: number, y: number, extra: Partial<INode> = {}) => { const o: INode = { kind: kindOf(n), name: n.label, state: toneSt(n.tone || 'ok'), kl: klOf(n.sub || ''), sub: n.sub, href: n.href || (n.ent ? detailHref(n.ent.split(':')[0], n.ent.split(':').slice(1).join(':')) : null), ent: n.ent, pk: n.pk, x, y, id: nodes.length, ...extra }; nodes.push(o); return o; };
  // past seven on a side, six, worst first as sideOf draws them, and an aggregate "+N more" that lists the rest in the side
  // panel (and counts what the spec itself folded into a "more" node), so a problem is never folded behind it
  const more: NonNullable<Scene['more']> = {};
  const side = (list: FocusNode[], key: string, title?: string): FocusNode[] => {
    // the aggregate names what it holds, never a count the client makes of a page's rows (R11-01, RC12): the page's own
    // heading carries the served figure
    const all = list.filter((n) => !n.more), folded = list.filter((n) => n.more).map((n) => n.label).join('; ');
    if (all.length <= 7) return all;
    const worst = [...all].sort((a, b) => stRank(toneSt(a.tone || 'ok')) - stRank(toneSt(b.tone || 'ok')));
    const shown = worst.slice(0, 6), rest = worst.slice(shown.length);
    more[key] = { title: `More${title ? ' · ' + title.toLowerCase() : ''}`, items: rest.map((x) => ({ name: x.label, href: x.href || (x.ent ? detailHref(x.ent.split(':')[0], x.ent.split(':').slice(1).join(':')) : null), sub: x.sub, state: toneSt(x.tone || 'ok') })), ...(folded ? { note: `${folded} on the page this drawing is on.` } : {}) };
    return [...shown, { label: 'More', sub: 'not drawn', tone: 'none', grp: key }];
  };
  // one drawn object per entity (maintainer 2026-12-21): an entity a side lists twice is one model, its two lines said
  // together and its worse tone kept; one both sides list stands on the left with a conduit each way
  const key = (n: FocusNode) => n.ent || n.label;
  const once = (list: FocusNode[]) => { const m = new Map<string, FocusNode>(), out: FocusNode[] = [];
    for (const n of list) { if (n.more) { out.push(n); continue; } const o = m.get(key(n)); if (!o) { const c = { ...n }; m.set(key(n), c); out.push(c); continue; }
      o.sub = [...new Set([o.sub, n.sub].filter(Boolean))].join(' · '); if (stRank(toneSt(n.tone || 'ok')) < stRank(toneSt(o.tone || 'ok'))) o.tone = n.tone; }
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
  const said = marksSaid({ nodes, edges });
  return { nodes, plats, edges, more, label: `${sp.center.label} in context, drawn in isometric`, note: `${centerSaid(sp.center.label, L.length ? sp.lt || 'what points at it' : '', R.length ? sp.rt || 'what it points at' : '')}${plateSaid(sp.lt, L)}${plateSaid(sp.rt, R)}${said}${Object.keys(more).length ? ' Select a +N more box to list the rest.' : ''} ${pointWord()} a box for details, select it to open it.` };
}
