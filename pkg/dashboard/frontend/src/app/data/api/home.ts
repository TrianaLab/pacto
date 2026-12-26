// Home's data (#600, phase M4): the getters the Home, feed and drill builders read, filled from the generated SDK
// and cached per fleet snapshot. A figure the host does not answer stays unknown; nothing is seeded.
import { teamKey } from './identity.ts';
import type { write } from '../write.ts';
import { clusterPending } from '../flows/states.ts';
import { api, type ApiError, type ProductAttentionList, type ProductOverview } from '../../../lib/api.ts';
import { actions, openAct, canAct, mayNow, objRef, OP_VERB, door, type Verb } from '../../kit/acting.ts';
import type { Problem, ActionPlan } from '../../kit/prompts.ts';
import { palette, type PaletteItem } from '../../ui.svelte.ts';
import { actor } from '../../../lib/session.svelte.ts';
import { signedSaid } from '../../kit/words.ts';
import { cached, soft } from '../core.ts';
import type { FactScope } from '../fact.svelte.ts';
import { readTeams, readClusters, readEnvironments } from './fleet.ts';
import { resolve } from './entity.ts';
import { frame } from '../frame.svelte.ts';
import { SCOPE, scope, showParam, ownerKey, ownTeam, onShowPage, showTeams } from '../../kit/scope.ts';
import { teamLabel } from '../attention.svelte.ts';
import { fmt, plural, complianceTone, detailHref, addDataHref } from '../../kit/kit.ts';
import { appHref, hrefFor } from '../../router.ts';
import type { components } from '../../../lib/generated/schema';
import { DIM, itemPk, itemHref, svcOf } from './findings.ts';
import { sevOf, questionWords } from '../verdict.ts';
import { NOT_REPORTED } from '../status.ts';
import { stageStateOf } from '../stageOps.ts';
import { readSteps, stepOfStage, stepKey } from './steps.ts';
import { searchIndex, hitKind, hitHref } from '../shell/search.ts';
export { DIM, itemPk } from './findings.ts';

// The entity pages of the dashboard's scheme: the API's /fleet/<kind>/<key> hrefs land on #/<kind>/<key>, as REDIRECTS would.

// The scope a read asks for, always as owner keys: the reader's team (the "me" is the first of their teams, not
// the API's me, which keeps only the services naming the person), the teams they chose, or everything (fleet).
export function scopeQuery(): { scope?: 'me' | 'teams' | 'fleet'; teams?: string } {
  const s = SCOPE.get();
  if (s === 'fleet') return {};
  if (s === 'me') return { scope: 'teams', teams: ownTeam() };
  const teams = showParam().split(',').filter((t) => t && !t.startsWith('inst:'));
  return teams.length ? { scope: 'teams', teams: teams.map(ownerKey).join(',') } : scope.teams.length ? { scope: 'teams' } : {};
}

// homeScope: the address's Showing as a fact's scope (data/fact.svelte.ts), the same teams scopeQuery reads
export function homeScope(): FactScope {
  const q = scopeQuery();
  return q.teams ? { team: q.teams } : q.scope === 'teams' ? { team: scope.teams.map(ownerKey).join(',') } : {};
}

// attScope: the scope the attention count is for. A page that scopes reads the address's Showing; every other page counts
// for the reader's team, so the Home badge reads the same number wherever the reader is.
export function attScope(): [ReturnType<typeof scopeQuery>, string] {
  if (onShowPage()) return [scopeQuery(), SCOPE.get() === 'fleet' ? 'all teams' : teamLabel(showTeams())];
  return ownScope();
}
// ownScope: the reader's own scope, whatever the page shows (W11 RC32): the Home badge counts it and never reads a page's
// Showing, lens or filters
export function ownScope(): [ReturnType<typeof scopeQuery>, string] {
  const t = ownTeam();
  return t ? [{ scope: 'teams', teams: t }, teamLabel(scope.teams.slice(0, 1))] : [{}, 'all teams'];
}

// ── Home's sections ──
// Each read is optional: a host without delivery, run records or a feed answers null, and the section says it does not
// know instead of drawing nothing or zero.
// readAttention: the attention list of the address's scope, the problems beside every fleet drawing and Home's tiles read
// the first page (ATTENTION_PAGE); readAttentionPage reads the next ones and the served fact findings.open says first N of M; the severities
// and categories are the server's whole tally
export function readAttention(): Promise<ProductAttentionList> {
  const sq = scopeQuery();
  return cached(`attention:${sq.scope ?? ''}:${sq.teams ?? ''}`, () => api.fleetAttention({ ...sq, limit: ATTENTION_PAGE }));
}
// R9-22 (RC23, fact findings.open): the open findings page by page, never a silent 500 cap: readAttentionPage reads the
// page at offset (the server pages, nextOffset says there is more); the figure is the served fact findings.open
// (fact('findings.open', homeScope())), so a list says "first N of M" and offers the next page
export const ATTENTION_PAGE = 500;
export function readAttentionPage(offset: number): Promise<ProductAttentionList> {
  const sq = scopeQuery();
  return offset ? cached(`attention:${sq.scope ?? ''}:${sq.teams ?? ''}:${offset}`, () => api.fleetAttention({ ...sq, limit: ATTENTION_PAGE, offset })) : readAttention();
}
// attentionTally: the address's attention counts alone (a limit=1 read: severities, categories and the total, no list)
export function attentionTally(): Promise<ProductAttentionList> {
  const sq = scopeQuery();
  return cached(`attention1:${sq.scope ?? ''}:${sq.teams ?? ''}`, () => api.fleetAttention({ ...sq, limit: 1 }));
}
const decisionOf = (stageOf: (ns: string, stage: string) => string) => (d: NonNullable<Awaited<ReturnType<typeof api.deliveryInflight>>['decisions']>[number]): Decision =>
  ({ name: d.name, title: d.question ? questionWords(d.question, d.toVersion ?? '') : promoteTitle(d), why: d.reason ?? '', outcome: decisionAction(d.type), service: d.service ?? '', mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}`, stage: stageOf(d.namespace, d.stage) });
// act is the decision's data-act id, approve:<namespace>/<name>, the id Delivery's confirmation plans
// stage: the Stage page the decision is about, from the delivery read ('' when it names none Pacto can place)
export type Decision = { name: string; title: string; why: string; outcome: string; service: string; mayDecide: boolean; act: string; stage?: string };
// k: which total it is; n: its count
export type Win = { t: string; s: string; h: string; k?: 'breaking' | 'gates' | 'consumers'; n?: number };
export type HomeExtra = {
  inflight: { decisions: Decision[]; complete: boolean } | null;
  wins: Win[] | null;
  externals: { rows: { key: string; label: string; href: string; consumers: number; owner: string; unclaimed: boolean }[]; total: number } | null;
  teams: string[];
  clusters: { hub: string; members: number; pending: string } | null;
  // what the signed-in person did today, from the Audit log by actor; no person, no list
  done?: { t: string; at: string }[] | null;
  // the child installations this one reads (fleet-status), each with its domains; null when the read fails
  installations?: { name: string; ok: boolean; total: number; asOf: string; doms: [string, number][] }[] | null;
  // the open advisories the running revisions carry (the overview's security section); null when no source reads evidence
  sec?: NonNullable<ProductOverview['security']> | null;
};

// readBlocks counts what Build draws (RenderOvLead reads it after the page draws, so Home never waits on it): environments, ladders and gates from Build's map read; offerings and golden paths
// from the server's totals (limit=1 reads), never one detail read per offering; found are the ones Pacto inferred and
// nobody declared yet. A read that fails leaves its kinds out.
export type Blocks = { t: string; built: number; found: number }[] | null;
export async function readBlocks(): Promise<Blocks> {
  const { readMap } = await import('./arrives.ts');
  const [m, off, inf, gp] = await Promise.all([
    readMap(),
    soft(cached('home:offerings', () => api.fleetEntities({ kinds: ['offering'], limit: 1 }))),
    // an inferred offering a person accepted is the declared one: the server counts them over the whole list
    soft(cached('home:offerings-inferred', () => api.fleetEntities({ kinds: ['offering'], declaration: 'inferred', limit: 1 }))),
    soft(cached('home:golden', () => api.fleetEntities({ kinds: ['service'], template: 'only', limit: 1 }))),
  ]);
  if (!m && !off && !gp) return null;
  const B: { t: string; built: number; found: number }[] = [];
  if (m) B.push({ t: 'Environments', built: m.rungs.length, found: 0 }, { t: 'Ladders', built: m.ladders.length, found: 0 }, { t: 'Gates', built: m.gates.length, found: 0 });
  if (off) B.push({ t: 'Offerings', built: off.total ?? 0, found: inf ? (inf.total ?? 0) - (inf.aggregate?.acceptedOfferings ?? 0) : 0 });
  if (gp) B.push({ t: 'Golden paths', built: gp.total ?? 0, found: gp.inferredTemplates?.total ?? 0 });
  return B;
}

// The held operation's type is the delivery API's full type name; its `outcome` is how a concluded change ended, never
// the action a person takes, so the button reads the per-type verb in plain words: a promote asks to promote.
const PROMOTE = 'delivery.pacto.trianalab.io/promote';
const promoteTitle = (d: { service?: string; toVersion?: string; to?: string; stage: string }) => `Promote ${d.service ?? ''} ${d.toVersion ?? ''} to ${d.to || d.stage}`.replace(/\s+/g, ' ');
export const decisionAction = (type: string) => (type === PROMOTE ? 'Promote' : 'Approve');
// winsOf on the server's run-record totals: what Pacto stopped, cleared and protected in the window, each one a real
// count that opens its own list; a total the host does not answer is left out, never shown as zero. The gate verdicts are
// served metric facts and not on the stats answer (RC13, lib/api.ts ProductStats).
export function winsOf(t: NonNullable<Awaited<ReturnType<typeof api.stats>>['totals']> | undefined): Win[] {
  if (!t) return [];
  const W: Win[] = [];
  if (t.breakingCaught?.distinct) W.push({ k: 'breaking', n: t.breakingCaught.distinct, t: `${plural(t.breakingCaught.distinct, 'breaking change')} stopped at the gate before production`, s: `Caught in ${plural(t.breakingCaught.runs, 'run')}`, h: '#/metrics' });
  if (t.consumersProtected?.count) W.push({ t: `${plural(t.consumersProtected.count, 'consumer')} checked on every change`, s: t.consumersProtected.unknown ? `${fmt(t.consumersProtected.unknown)} more could not be checked` : 'Each one was checked before the change shipped', h: '#/metrics' });
  return W;
}

// the teams the Showing filter offers: the label of every owner that answers for a service today, once (two owners can
// share a label). An owner only an older revision names (team/payments and payments-team before payments) owns nothing to show (metrics-17).
export async function homeExtra(asOf: string, full = false): Promise<HomeExtra> {
  const sq = scopeQuery();
  const k = `${sq.scope ?? ''}:${sq.teams ?? ''}`;
  // an as-of time that does not parse reads as now, never a thrown RangeError (the taint detector sends one)
  const at = Number.isNaN(Date.parse(asOf)) ? new Date() : new Date(asOf);
  const since = new Date(at.getTime() - 864e5).toISOString();
  const who = frame.user?.email;
  const day = at.toISOString().slice(0, 10) + 'T00:00:00Z';
  const fleetWide = SCOPE.get() === 'fleet';
  // Now and what is in flight move without a new fleet snapshot (a promoter steps on its own), so every read asks again.
  const infP = soft(api.deliveryInflight(sq));
  // where each decision's Stage is, so its row opens that Stage page too: the Stages of the decisions' services only, so a
  // large fleet's every Stage is never read for a handful of rows
  const dlvP = full ? Promise.resolve(null) : infP.then(async (inf) => {
    const svcs = [...new Set((inf?.decisions ?? []).map((d) => d.service ?? '').filter(Boolean))].slice(0, 20);
    if (!svcs.length) return null;
    const rs = await Promise.all(svcs.map((service) => soft(readEnvironments({ service }))));
    return { environments: rs.flatMap((r) => r?.environments ?? []) };
  });
  const [inf, stats, ext, owners, cl, aud, st, ov, dlv] = await Promise.all([
    infP,
    // the full-screen map draws no lead and no closing line: their wins, audit and blocks are not read there
    full ? Promise.resolve(null) : soft(cached(`home:stats:${k}`, () => api.stats({ ...sq, since, until: asOf || undefined }))),
    full ? Promise.resolve(null) : soft(cached('home:externals', () => api.fleetEntities({ kinds: ['external'], sort: 'consumers', limit: 60 }))),
    readTeams(),
    soft(readClusters()),
    who && !full ? soft(api.audit({ actor: [who], since: day, limit: 20 })) : Promise.resolve(null),
    fleetWide ? soft(cached('home:status', () => api.fleetStatus())) : Promise.resolve(null),
    soft(cached('home:overview', () => api.fleetOverview())),
    dlvP,
  ]);
  const stageOf = (ns: string, stage: string) => { const r = dlv?.environments?.find((x) => x.namespace === ns && x.stage === stage && x.service); return r ? `#/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}` : ''; };
  if (inf) palDecisions((inf.decisions ?? []).map((d) => ({ title: d.question ? questionWords(d.question, d.toVersion ?? '') : promoteTitle(d), outcome: decisionAction(d.type), mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}` })));
  return {
    inflight: inf && {
      complete: inf.completeness === 'complete',
      decisions: (inf.decisions ?? []).map(decisionOf(stageOf)),
    },
    wins: stats && winsOf(stats.totals),
    externals: ext && { total: ext.total, rows: (ext.entities ?? []).map((e) => ({ key: e.key, label: e.label, href: appHref(e.href), consumers: e.consumers ?? 0, owner: e.owner ?? '', unclaimed: !!e.unclaimed })) },
    teams: owners ?? [],
    clusters: cl ? { hub: cl.hub?.name ?? '', members: (cl.clusters ?? []).length, pending: cl.canApprove ? (cl.clusters ?? []).filter(clusterPending).map((c) => c.name || c.uid)[0] ?? '' : '' } : null,
    // the newest 20 of the day, and the day's true total the fold states (a busy day has more than it lists)
    done: aud && Object.assign((aud.events ?? []).map((e) => ({ t: [e.action || e.kind, e.object].filter(Boolean).join(' '), at: e.time })), { total: aud.total ?? null }),
    sec: ov?.security ?? null,
    installations: st && (st.installations ?? []).map((g) => ({ name: g.name, ok: !g.error && g.completeness !== 'unknown', total: g.total, asOf: g.asOf ?? '', doms: (g.domains ?? []).map((d) => [d.domain, (d.services ?? []).length] as [string, number]) })),
  };
}

// ── The teams list and the List fold (groupRows('team') and ovList, on the map's tallies and fleet-entities) ──
type MapAns = Awaited<ReturnType<typeof api.fleetMap>>;
type MapGrp = NonNullable<MapAns['groups']>[number];
const SPECIAL_KINDS = new Set(['external', 'unowned', 'none', 'unknown', 'other']);
// a team row; errors and warnings are null (unknown) when the map nests teams in their domain and tallies only the domain
export type TeamRow = { _muted?: boolean; key: string; k: string; n: number; err: number | null; warn: number | null; dom: string; worst: string };
export const worstOf = (g: MapGrp, label: (c: string) => string) => (g.attention?.worst?.[0] ? `${label(g.attention.worst[0].category)} ${fmt(g.attention.worst[0].count)}` : '');
export function teamRows(map: MapAns, label: (c: string) => string): TeamRow[] {
  const gs = (map.groups ?? []).filter((g) => !SPECIAL_KINDS.has(g.kind));
  const rows = map.nested
    ? gs.flatMap((g) => (g.subs ?? []).map((sb) => ({ key: sb.key, k: sb.label || sb.key, n: sb.services, err: null, warn: null, dom: g.label || g.key, worst: '' })))
    : gs.map((g) => ({ key: g.key, k: g.label || g.key, n: g.services, err: g.attention.errors, warn: g.attention.warnings, dom: '', worst: worstOf(g, label) }));
  return rows.sort((a, b) => (b.err ?? -1) - (a.err ?? -1) || (b.warn ?? -1) - (a.warn ?? -1) || b.n - a.n);
}
export const unownedOf = (map: MapAns) => (map.groups ?? []).find((g) => g.kind === 'unowned')?.services ?? 0;
export type ListRow = { _muted?: boolean; name: string; href: string; status: string; inferred: boolean; team: string; domain: string };
export type ListPage = { rows: ListRow[]; total: number };
// listPage reads one page of 50 services for the List fold's fine search, in the address's scope
export async function listPage(text: string, page: number, lens = ''): Promise<ListPage> {
  const sq = scopeQuery();
  // the inferred lens lists only the services nobody declared (the server filters, so the pager counts them); an
  // inferred service has no owner yet, so it is listed whatever team the page shows
  const declaration = lens === 'inferred' ? 'inferred' as const : undefined;
  if (declaration) sq.scope = sq.teams = undefined;
  // fleet-entities names the reader scope viewScope: its scope is the target scope, which teams is not
  const r = await cached(`home:list:${sq.scope ?? ''}:${sq.teams ?? ''}:${text}:${page}:${declaration ?? ''}`, () => api.fleetEntities({ kinds: ['service'], text: text || undefined, sort: 'health', offset: (page - 1) * 50, limit: 50, viewScope: sq.scope, teams: sq.teams, declaration }));
  return {
    total: r.total,
    rows: (r.entities ?? []).map((e) => ({ name: e.label, href: appHref(e.href), status: complianceTone(e.status), inferred: e.declaration === 'inferred', team: e.owner ?? '', domain: e.businessDomain ?? '' })),
  };
}

// The Repositories fold: the repositories of the address's scope with the CI that
// calls Pacto in each and its last plan, filtered by a segment (?rf) and a search (?rq), and the tally the segments count.
export type RepoRow = { _muted?: boolean; k: string; caller: string; plan: string; n: number; owners: string[] };
export type ReposAnswer = { rows: RepoRow[]; total: number; tally: components['schemas']['Fleet.RepositoryTally'] | null; all: number; partial: boolean; asOf: string };
const RF: Record<string, { caller?: 'workflow' | 'old'; noCi?: boolean; plan?: 'blocked' | 'unverified' }> = { workflow: { caller: 'workflow' }, old: { caller: 'old' }, gap: { noCi: true }, blocked: { plan: 'blocked' }, unverified: { plan: 'unverified' } };
// ponytail: one read of at most 200 repositories, paged in the page; a larger fleet says it shows the first 200
export async function reposOf(text: string, rf: string): Promise<ReposAnswer> {
  const sq = scopeQuery(), base = { kinds: ['repository' as const], viewScope: sq.scope, teams: sq.teams };
  const sk = `${sq.scope ?? ''}:${sq.teams ?? ''}`;
  const [all, r] = await Promise.all([
    cached(`home:repos:${sk}`, () => api.fleetEntities({ ...base, limit: 200 })),
    text || RF[rf] ? cached(`home:repos:${sk}:${text}:${rf}`, () => api.fleetEntities({ ...base, ...RF[rf], text: text || undefined, limit: 200 })) : null,
  ]);
  const l = r ?? all;
  return {
    rows: (l.entities ?? []).map((e) => ({ k: e.label || e.key, caller: e.repositoryFacts?.caller ?? 'unknown', plan: e.repositoryFacts?.plan.state ?? 'unknown', n: e.repositoryFacts?.servicesTotal ?? 0, owners: e.repositoryFacts?.owners ?? [] })),
    total: l.total, tally: all.aggregate?.repositories ?? null, all: all.total,
    partial: [all, l].some((x) => x.truncated || x.meta?.completeness === 'partial'), asOf: all.meta?.asOf ?? '',
  };
}

// ── Problems and the drill ──
type AttItem = NonNullable<ProductAttentionList['items']>[number];
// payoffText: why fixing it pays, in payoffOf words for the service, then the server's next step
const PAYOFF: Record<string, (n: string) => string> = {
  runtime: (n) => `Fix this so what runs matches what ${n} agreed with its callers`,
  contract: (n) => `Fix this so ${n} can publish again and its callers get checked on every change`,
  health: (n) => `Fix this to restore the health evidence the callers of ${n} rely on`,
};
export function payoffText(name: string, dim: string, pk: string, next?: string): string {
  const why = pk.startsWith('range:') ? `Fix this so the next publish of ${name} clears the gate` : PAYOFF[dim]?.(name) ?? '';
  return [why, next ?? ''].filter(Boolean).join('. ');
}
// problemsOf: one row per service and dimension, worst first, as probRows reads them; the payoff
// (payoffOf) is the server's next step and the source that found it
export function problemsOf(items: AttItem[]): Problem[] {
  const seen = new Map<string, Problem>();
  for (const it of items) {
    if (it.severity === 'info') continue;
    const pk = itemPk(it);
    if (seen.has(pk)) continue;
    const name = svcOf(it);
    const dim = (DIM[it.category] ?? [it.category])[0];
    seen.set(pk, { v: { name, team: it.owner || it.entity?.owner }, pk, href: itemHref(it), text: `${name} ${it.summary}`, sev: sevOf(it), dim, payoff: { text: payoffText(name, dim, pk, it.nextStep), origin: it.source ?? '', score: it.severity === 'error' ? 2 : 1 }, ...(it.nextAction ? { accept: it.nextAction.verb === 'accept' } : {}) });
  }
  return [...seen.values()];
}
// drillItems: the findings a drill key names, out of the attention list
// (an undeclared call and a contract gap open the service's dependency and completeness findings)
const DRILL_DIM: Record<string, string> = { range: 'deps', undecl: 'deps', gap: 'knowledge' };
const STRIP: Record<string, string[]> = { deps: ['deps', 'lifecycle'], contract: ['contract', 'readiness'], runtime: ['runtime', 'evidence'] };
export type DrillMatch = { svc: string; dim: string; label: string; items: AttItem[]; ent?: { kind: string; key: string } };
export function drillItems(key: string, items: AttItem[]): DrillMatch | null {
  const [type, s0, d0] = key.split(':');
  // an entity that is no service (ent:<kind>:<key>): its own findings, by kind and key
  if (type === 'ent') {
    const k = s0 && d0 ? decodeURIComponent(d0) : '';
    if (!k) return null;
    const hit = items.filter((it) => it.entity?.kind === s0 && it.entity.key === k);
    return { svc: hit[0]?.entity?.label || k, dim: '', label: 'its findings', items: hit, ent: { kind: s0, key: k } };
  }
  // the short alias: a bare range opens the first service with a dependency outside its range
  const svc = s0 || (type === 'range' ? items.find((it) => it.category === 'out-of-range') : undefined)?.service;
  if (!['checks', 'range', 'undecl', 'gap'].includes(type) || !svc) return null;
  const dim = DRILL_DIM[type] ?? d0;
  // a status strip's dimension folds several finding dimensions (entity.ts statusOf): its mark opens all of them
  const dims = STRIP[dim ?? ''] ?? [dim];
  const hit = items.filter((it) => svcOf(it) === svc && (!dim || dims.includes((DIM[it.category] ?? [it.category])[0])) && (type !== 'range' || it.category === 'out-of-range'));
  const lbl = Object.values(DIM).find(([d]) => d === dim)?.[1] ?? dim ?? 'its checks';
  return { svc, dim: dim ?? '', label: lbl, items: hit };
}
// The drill reads its own service's attention, not the page's: a drill opened from a link can name a service outside the
// page's scope. A runtime drill lists each non-compliant target's findings ("<code> in <env>")
// drill does; a target Pacto cannot read adds none.
// drillEntAttention: the findings of an entity that is no service, read by its kind and key (fleet-attention kind/key)
export { drillEntAttention } from './entity.ts';
export async function drillAttention(svc: string) {
  // a service in a domain is keyed <domain>/<name>: the name resolves to its key first
  const r = await resolve('service', svc).catch(() => null);
  const k = r && 'key' in r ? r.key : svc;
  return cached(`drill:att:${k}`, () => api.fleetAttention({ service: k, limit: 100 }));
}
// subject: the object the check is about (an interface, a dependency), which names its fix (data/fix.ts checkStepOf); target:
// the target that reports it, so its parent drift item lists it as a child (R5-15)
export type DrillFinding = { code: string; env: string; path: string; message: string; severity: string; by: string; at: string; subject?: { kind?: string; name?: string }; target: string };
// R6-15 (RC21): every check a target reports, never the first two of each: the drill over a service page and over Home read
// this one list, so both name the same checks (a target with three failing checks once read as two on one and three on the other)
export async function drillFindings(items: AttItem[]): Promise<DrillFinding[]> {
  const ts = items.filter((it) => it.category === 'non-compliant' && it.entity?.kind === 'target' && it.entity.key).slice(0, 6);
  const ds = await Promise.all(ts.map((it) => cached(`det:target:${it.entity!.key}`, () => api.fleetEntityDetail('target', it.entity!.key)).catch(() => null)));
  return ds.flatMap((d, i) => {
    type Ev = { source?: string; collector?: string; observedAt?: string };
    const t = (d as { target?: { scope?: string; findings?: { items?: { severity?: string; code?: string; contractPath?: string; message?: string; subject?: { kind?: string; name?: string }; evidenceRefs?: { items?: Ev[] | null } }[] | null } } } | null)?.target;
    const env = ts[i].entity?.environment || t?.scope || ts[i].entity!.key.split('/')[1] || '';
    return (t?.findings?.items ?? []).map((f) => { const e = f.evidenceRefs?.items?.[0]; return { code: f.code ?? '', env, path: f.contractPath ?? '', message: f.message ?? '', severity: f.severity ?? 'warning', by: e?.collector || e?.source || '', at: e?.observedAt ?? '', subject: f.subject, target: ts[i].entity!.key }; });
  });
}
// the drill's fleet level is the domains as discs and Show impact names the service's Stages
// (its impactLevel): the domain map and the delivery environments, each read once per snapshot
export const drillDomains = () => cached('drill:dom', () => api.fleetMap({ groupBy: 'domain' }));
export const drillStages = (svc: string) => readEnvironments({ service: svc });
export const drillNeighborhood = (svc: string, kind = 'service') => cached(`drill:nb:${kind}:${svc}`, () => api.fleetNeighborhood({ kind: kind as never, key: svc, direction: 'both', depth: 1, maxNodes: 40 }));

// ── The palette's index ──
// Each keystroke waits 200 ms, then asks fleet-entities for the text; the hits join the palette's items (one result
// per concept, the rest folded) and replace the previous search's hits. Actions and recent items stay as they are.
// a golden path is a service with a template, and each catalog kind opens its own page (#600 M15l D15)
type Ref = NonNullable<Awaited<ReturnType<typeof api.fleetEntities>>['entities']>[number];
export const paletteItem = (e: Ref): PaletteItem => {
  const k = hitKind(e);
  // a published service no target reports yet says so (cold test 2, B3): it is found the moment it is published. Cold test
  // 14 C10: in the words the service page uses for the same fact, since a Stage may deliver it while no target reports it
  // round 3 W06 (RC06): the fleet's target count is what targets report, never whether a Stage delivered it, so the words
  // come from the resolved status (data/status.ts) and say only that no target reports where it runs
  const undelivered = k === 'Service' && e.kind === 'service' && !e.targets;
  // R8-10 (RC15): an external system says which services call it, so 'stripe' relates Stripe to the services behind it
  const calls = e.kind === 'external' && e.consumers != null ? plural(e.consumers, 'service calls', 'services call') + ' it' : '';
  return { k, t: e.label, s: [e.owner, e.domain, calls].filter(Boolean).join(' · '), state: undelivered ? NOT_REPORTED : undefined, h: hitHref(e), mine: !!e.owner && scope.teams.includes(e.owner) };
};
let palT: ReturnType<typeof setTimeout> | undefined;
let palSeq = 0;
// each decision you may take, in its button's words ("Approve: raise ...", "Confirm placement: promote ..."); it opens
// the same confirmation as its button on Home
export function palDecisions(decs: { title: string; outcome: string; mayDecide: boolean; act: string }[]) {
  const acts = decs.filter((d) => d.mayDecide).map((d): PaletteItem => ({ k: 'Action', t: `${d.outcome}: ${d.title.replace(/^./, (c) => c.toLowerCase())}`, h: `act:${d.act}`, s: 'approve decide confirm placement promote deliver', signs: true }));
  palette.items = palette.items.filter((x) => !x.h.startsWith('act:')).concat(acts);
}
// The Stages whose words match what was typed ("Stage payments-service production"), each opening its Stage page, from the
// delivery read every page shares (cached per snapshot); at most 20, and none when Pacto reads no promoter. The read pages
// its services, so each typed word (but a start of "Stage") asks for the services whose name holds it: a fleet of more
// services than one page still finds its Stage.
export async function stageItems(text: string): Promise<PaletteItem[]> {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const qs = [...new Set(words.filter((w) => !'stage'.startsWith(w)))].slice(0, 3);
  const reads = await Promise.all((qs.length ? qs : ['']).map((q) => readEnvironments(q ? { q } : {}).catch(() => null)));
  const seen = new Set<string>();
  return reads.flatMap((env) => env?.environments ?? []).filter((r) => r.service && !seen.has(r.service + '/' + r.environment) && !!seen.add(r.service + '/' + r.environment))
    .map((r): PaletteItem => ({ k: 'Stage', t: `Stage ${r.service} ${r.environment}`, of: r.service, s: `${r.service} as it runs in ${r.environment}${r.version || r.cluster ? `: ${[r.version, r.cluster].filter(Boolean).join(' on ')}` : ''}`, h: hrefFor(`/stages/${encodeURIComponent(r.service)}/${encodeURIComponent(r.environment)}`) }))
    .filter((x) => words.every((w) => x.t.toLowerCase().includes(w) || 'stage'.startsWith(w))).slice(0, 20);
}
// The advisories whose id or package matches what was typed, each opening its page (#600 M15l): the open ones the
// overview names (cached per snapshot), and a typed CVE or GHSA id the overview does not name still opens its page, which
// says who it affects or that no signed SBOM carries it.
export async function advisoryItems(text: string): Promise<PaletteItem[]> {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const ov = await cached('home:overview', () => api.fleetOverview()).catch(() => null);
  const href = (id: string) => '#/vulnerabilities/' + encodeURIComponent(id);
  const hits = (ov?.security?.advisories ?? []).map((a): PaletteItem => ({ k: 'Advisory', t: a.id, s: [a.package, a.severity].filter(Boolean).join(' · '), h: href(a.id) }))
    .filter((x) => words.every((w) => x.t.toLowerCase().includes(w) || (x.s ?? '').toLowerCase().includes(w))).slice(0, 20);
  const t = text.trim();
  const typed = /^cve-\d{4}-\d{4,}$/i.test(t) ? t.toUpperCase() : /^ghsa(-[0-9a-z]{4}){3}$/i.test(t) ? 'GHSA' + t.slice(4).toLowerCase() : '';
  return typed && !hits.some((x) => x.t === typed) ? [{ k: 'Advisory', t: typed, s: 'open the advisory', h: href(typed) }, ...hits] : hits;
}
// The environments and ladders whose names match what was typed, each opening its panel on the Delivery map (#600 M15l),
// from the same delivery read; and the clusters by name, each opening its cluster page (flow audit C10)
export async function placeItems(text: string): Promise<PaletteItem[]> {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const [env, cl] = await Promise.all([readEnvironments({}).catch(() => null), Promise.resolve().then(readClusters).catch(() => null)]);
  const ok = (t: string) => words.every((w) => t.toLowerCase().includes(w));
  const clusters = [cl?.hub?.name, ...(cl?.clusters ?? []).map((c) => c.name)].filter((x): x is string => !!x);
  return [...clusters.map((n): PaletteItem => ({ k: 'Cluster', t: n, s: 'cluster', h: `#/clusters/${encodeURIComponent(n)}` })),
    ...(env?.environmentNames ?? []).map((n): PaletteItem => ({ k: 'Environment', t: n, s: 'environment', h: `#/delivery?focus=${encodeURIComponent('env:' + n)}` })),
    ...(env?.ladders ?? []).map((l): PaletteItem => ({ k: 'Ladder', t: l.name, s: `ladder · ${(l.stations ?? []).join(' → ')}`, h: `#/delivery?focus=${encodeURIComponent('ladder:' + l.id)}` }))].filter((x) => ok(x.t)).slice(0, 20);
}
// addsOne (R4-21, RC15): an Add command that searches the builder for a kind (find=cache) adds the offering itself (add=)
// when the catalog holds exactly one of that kind, the same address Request on its Offerings card opens; with several,
// the builder's search picks one
export async function addsOne(it: PaletteItem): Promise<PaletteItem> {
  const m = /[?&]find=([a-z]+)/.exec(it.h);
  if (!m || it.k !== 'Action') return it;
  const one = await cached(`pal:one:${m[1]}`, () => api.fleetEntities({ kinds: ['offering'], text: m[1], limit: 2 })).then((r) => (r.entities?.length === 1 ? r.entities[0].label : ''), () => '');
  return one ? { ...it, h: it.h.replace(m[0], `${m[0][0]}add=${encodeURIComponent(one)}`) } : it;
}
// the palette's commands and terms load with the palette's first search, never in the first load (its budget)
const palMod = () => import('../../palette.ts');
export function installPalette(wait = 200) {
  palette.items = [];
  const base = palMod().then((P) => { palette.items = [...P.PAL_ACTIONS, ...P.PAL_SETTINGS, ...P.PAL_TERMS, ...palette.items]; });
  // the static Add commands take the one offering of their kind once the catalog answers (addsOne)
  void base.then(async () => { const by = new Map((await Promise.all(palette.items.filter((x) => /[?&]find=/.test(x.h)).map(async (x) => [x.h, await addsOne(x)] as const))).filter(([h, y]) => y.h !== h)); if (by.size) palette.items = palette.items.map((x) => by.get(x.h) ?? x); });
  palette.run = (h: string) => { if (h.startsWith('act:')) void openAct(h.slice(4)); };
  void api.deliveryInflight({}).then((inf) => palDecisions((inf.decisions ?? []).map((d) => ({ title: d.question ? questionWords(d.question, d.toVersion ?? '') : promoteTitle(d), outcome: decisionAction(d.type), mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}` })))).catch(() => {});
  palette.query = (text: string) => {
    clearTimeout(palT);
    const s = text.trim().replace(/@.*$/, '');
    const seq = ++palSeq;
    // the palette says it is loading until this search answers, and that it failed when the fleet search did not answer
    // (cold test 5 M9). ponytail: Stages, advisories and places add to the fleet search and fail quietly
    palette.pending = s.length >= 2; palette.failed = false; palette.total = 0;
    palT = setTimeout(async () => {
      let failed = false;
      try {
        // a restore search names its service besides the verb: "restore payments-webhooks" looks for payments-webhooks
        const [{ asksRestore, searchWords, svcCommands, opCommands, offCommands, envWord }] = await Promise.all([palMod(), base]);
        // the words that name an object (W20): never the verb or the kind word typed beside it
        const restore = asksRestore(s), ft = searchWords(s), asksOp = !restore && ft !== s.trim();
        let found = 0;
        const [raw, stages, advs, places] = s.length < 2 ? [[], [], [], []] : await Promise.all([ft.length < 2 ? [] : searchIndex(ft).then((r) => { found = r.total; return r.entities; }).catch(() => { failed = true; return []; }), stageItems(s), advisoryItems(s), placeItems(s)]);
        // R8-10 (RC15): an object ranks before its parts, so a Stage the search found brings its service as a result
        // when the fleet search did not list it (a page of 40 among thousands of names)
        const parents = [...new Set(stages.map((x) => x.of ?? '').filter((n) => n && !raw.some((e) => e.kind === 'service' && e.label === n)))].map((n): PaletteItem => ({ k: 'Service', t: n, h: hrefFor(`/services/${encodeURIComponent(n)}`) }));
        const ents = [...raw.map(paletteItem), ...parents];
        // the service page you are on, and each service the search names, bring their commands (Change, Add a database, …)
        // (only while that service exists: a removed one's old page brings no Change or Deliver, cold test 4 C14)
        const at = /^#\/services\/([^/?]+)/.exec(location.hash)?.[1];
        const here = at && (await resolve('service', decodeURIComponent(at)).catch(() => null)) ? at : undefined;
        // (a named service only when the search names exactly one, so its commands never crowd out the other results)
        // (R4-32: a service that backs an offering of the same name is the offering, so it brings no service commands)
        const svcHits = ents.filter((e) => e.k === 'Service' && !ents.some((o) => o.k === 'Offering' && o.t === e.t)).map((e) => e.t), exact = svcHits.filter((t) => t === ft);
        const named = [...new Set([...(here ? [decodeURIComponent(here)] : []), ...(exact.length ? exact : svcHits.length === 1 || asksOp ? svcHits.slice(0, 3) : [])])];
        // only a service the person may change brings Change and Add (cold test 4 M11): its owner as the search read it
        // R13-01 (RC85): every permission here is asked of the service itself (its ObjRef): the server reads its owner
        // R12-01: the one served permission (person.may) awaited, never read while it loads
        // RC85: an answer Pacto could not get this time still offers the command, a link whose page reads the answer again
        // before it acts (door, R14-01); only a refusal drops it
        const may = new Map(await Promise.all(named.map(async (n) => [n, door(await mayNow({ ref: objRef('service', n), verb: 'edit' }))] as const)));
        // R7-11: an environment the search names ('freeze payments prod') picks that Stage
        const want = envWord(s);
        // each named service's Stage as stageOps reads it, so only the operations that apply now are offered (W21 RC11):
        // its prod-tier Stage, else its one Stage
        // R8-10: with no environment named and no production Stage, each of its Stages (up to three) brings its operations
        const stagesOf = new Map(await Promise.all(named.map(async (n) => [n, await Promise.all([readEnvironments({ service: n }), readSteps(n).catch(() => null)]).then(([e, steps]) => { const m = (e.environments ?? []).filter((x) => x.service === n); const t = e.environmentTiers ?? {}; const one = want ? m.find((x) => x.environment === want || t[x.environment] === (want === 'production' ? 'prod' : want)) : m.find((x) => t[x.environment] === 'prod'); return (one ? [one] : want ? [] : m.slice(0, 3)).map((x) => stageStateOf(x, stepOfStage(steps, stepKey(x)))); }, () => [])] as const)));
        const stageOf = new Map([...stagesOf].map(([n, l]) => [n, l[0] ?? null] as const));
        // and their data stores' backup commands (Restore, Backups, Add a backup); a search that asks to restore with no
        // service named lists the boxes a backup covers (cold test 2, B4)
        // databox.ts loads with the first search that needs it, outside the first load
        const { storesOf, backedServices, boxCommands, boxHref } = await import('./databox.ts');
        // a restore that names no service exactly lists the backed-up boxes, even when its word finds one service by its
        // summary (the backup service says restore)
        const wide = restore && !exact.length && !here;
        const boxed = wide ? await backedServices() : named;
        const stores = await Promise.all(boxed.map(async (n) => [n, (await storesOf(n).catch(() => null)) ?? []] as const));
        const boxCmds = stores.flatMap(([n, st]) => boxCommands(n, st, wide));
        // a restore of a service with nothing to restore says why and offers what fixes it (cold test 5 C1): restore lives
        // on a data box's page, so it needs a database that is published and delivered; Add data when the person may add one
        const noData = restore && !wide ? stores.filter(([, st]) => !st.some((b) => b.backed)).map(([n, st]): PaletteItem => (st.length
          ? { k: 'Action', t: `Restore ${n}: add a backup to its data first`, h: boxHref(n, st[0].name), s: 'restore backup' }
          : { k: 'Action', t: may.get(n) ? `Restore ${n}: add data first` : `Restore ${n}: it has no database yet`, h: may.get(n) ? addDataHref(n) : detailHref('svc', n), s: 'restore needs a database that is published and delivered' })) : [];
        // an offering the search names exactly, or the one it finds, brings its Change the adapter (cold test 11 m10)
        const offHits = ents.filter((e) => e.k === 'Offering').map((e) => e.t), offNamed = offHits.includes(ft) ? offHits.filter((t) => t === ft) : offHits.length === 1 ? offHits : [];
        // every Stage operation is offered only when the one permission check allows it (canAct)
        await Promise.all(named.flatMap((n) => [...new Set(Object.values(OP_VERB))].map((verb) => mayNow({ ref: objRef('service', n), verb: verb as Verb }))));
        const can = (n: string) => (op: string) => door(canAct(objRef('service', n), op, n));
        const hits = [...noData, ...named.flatMap((n) => [...svcCommands(n, may.get(n) ?? false, stageOf.get(n), can(n)), ...(may.get(n) ? (stagesOf.get(n) ?? []).slice(1).flatMap((st) => opCommands(n, st, can(n))) : [])]), ...offNamed.flatMap(offCommands), ...boxCmds, ...ents, ...stages, ...advs, ...places];
        const sure = await Promise.all(hits.map(addsOne));
        if (seq !== palSeq) return;
        palette.items = palette.items.filter((x) => !x.kw?.startsWith('search:')).concat(sure.map((h) => ({ ...h, kw: 'search:' + s })));
        // what the fleet holds for these words, counted by the server, so the palette says how many it did not list
        palette.total = found + stages.length + advs.length + places.length;
      } catch { failed = true; } finally { if (seq === palSeq) { palette.pending = false; palette.failed = failed; } }
    }, wait);
  };
}

// ── Accept range ──
// accept:range:<service> plans "accept the proposed ranges" for that service; confirming signs the reviewed plan by its
// intent digest, with the signed-in person's identity. A refusal (from the answer or an ApiError) names its code and the
// command and MCP tool that do it instead; nothing is accepted client-side.
// the refusal table loads when a refusal arrives: this module is in the first load
const refusalText = async (r: { message?: string; code?: string; cli?: string; command?: string }) => (await import('../refusal.ts')).refusalLine({ ...r, cli: r.cli || r.command });
const digests = new Map<string, { intentDigest: string; signTicket?: string }>();
// ownerOfService is the team that owns svc as the fleet names it ('' when Pacto reads none)
export const ownerOfService = async (svc: string): Promise<string> =>
  teamKey((await Promise.resolve().then(() => api.fleetEntities({ name: svc, kinds: ['service'], limit: 1 })).catch(() => null))?.entities?.[0]?.owner ?? '');
export async function acceptPlan(id: string): Promise<ActionPlan | null> {
  const svc = id.replace(/^accept:range:/, '');
  if (svc === id) return null;
  let a: Awaited<ReturnType<typeof api.fleetAccept>>;
  // a plan Pacto cannot make offers no Accept button: the dialog says why and what to do instead
  // the confirm asks the one permission answer of the team that owns the service (kit/acting.ts wantOf)
  const owner = await ownerOfService(svc);
  const cannot = (why: string): ActionPlan => ({ title: `Accept range on ${svc}`, owner, plan: ['Nothing is accepted: Pacto could not plan it.'], impact: '', why: '', signed: false, done: 'Not accepted', refused: why });
  try { a = await api.fleetAccept(`service:${svc}`); } catch (e) { return cannot(await refusalText(e as ApiError)); }
  if (a.refusal || !a.plan) return cannot(a.refusal ? await refusalText(a.refusal) : 'Pacto proposes no range to accept.');
  digests.set(svc, { intentDigest: a.plan.intentDigest, signTicket: a.execute?.signTicket });
  return {
    title: `Accept the proposed ranges on ${a.plan.service} ${a.plan.version}`, owner, signed: true, done: 'Range accepted',
    plan: (a.plan.ranges ?? []).map((r) => `${r.field}: ${r.value}${r.proposed ? ` → ${r.proposed}` : ''}`).concat(a.plan.notes ?? []),
    impact: a.command ? `The same with the CLI: ${a.command}` : '', why: a.plan.whoMayAccept,
  };
}
export async function acceptConfirm(id: string): Promise<{ receipt?: string; said?: string } | null> {
  const svc = id.replace(/^accept:range:/, '');
  if (svc === id) return null;
  const p = digests.get(svc), intentDigest = p?.intentDigest;
  if (!intentDigest) throw new Error('Pacto has no plan of this acceptance yet: close this and open Accept range again');
  // every publish asks for a fresh sign-in first (data/freshSignIn.ts)
  const m = await import('../freshSignIn.ts');
  if (!(await m.freshSignIn([p], 'this revision'))) return { said: m.NOT_SIGNED };
  let w: Awaited<ReturnType<typeof write<'fleetAcceptExecute'>>>;
  // the one write path (data/write.ts) reads the accepted revision back before the receipt says it
  try { w = await (await import('../write.ts')).write('fleetAcceptExecute', { serviceKey: `service:${svc}`, intentDigest, mode: 'sign' }); } catch (e) { throw new Error(await refusalText(e as ApiError)); }
  const a = w.result;
  if (a.refusal) throw new Error(await refusalText(a.refusal as never));
  return { receipt: a.record ? (w.visible ? signedSaid(actor().name) : `${signedSaid(actor().name)} Pacto does not read it back yet: it shows on ${svc} on the next snapshot.`) : a.state };
}
// installAccept chains Accept range in front of whatever plans the other actions (delivery decisions and so on)
// A decision's id (approve:<namespace>/<name>) is planned by Delivery's data layer; on a page that has not loaded it yet
// (Home's queue, the palette) it loads first and plans, so the confirmation is the same on every page.
let dlv: Promise<unknown> | null = null;
export function installAccept() {
  const plan = actions.plan, confirm = actions.confirm;
  const mine = async (id: string): Promise<ActionPlan | null> => {
    if (id.startsWith('accept:range:')) return acceptPlan(id);
    if (!dlv && /^[a-z]+:[^/]+\/./.test(id)) {
      // Delivery plans from what it read (the held changes and who you are), so it reads them as its own page does
      dlv = import('./delivery.ts').then((d) => Promise.all([d.readModel().catch(() => null), d.readCaller()]));
      await dlv;
      if (actions.plan !== mine) return actions.plan(id);
    }
    return plan(id);
  };
  actions.plan = mine;
  actions.confirm = async (id) => (id.startsWith('accept:range:') ? (await acceptConfirm(id))! : confirm(id));
}
