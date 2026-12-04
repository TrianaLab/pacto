// Home's data (#600, phase M4): the getters the mockup's Home, feed and drill builders read, filled from the generated SDK
// and cached per fleet snapshot. A figure the host does not answer stays unknown; nothing is seeded.
import { api, type ApiError, type FeedAnswer, type FeedEvent, type ProductAttentionList } from '../../../lib/api.ts';
import { actions, openAct } from '../../kit/acting.ts';
import { promptOf, pageSpec, type Problem, type ActionPlan } from '../../kit/prompts.ts';
import { palette, copyText, type PaletteItem } from '../../ui.svelte.ts';
import { cached } from '../core.ts';
import { resolve } from './entity.ts';
import { frame } from '../frame.svelte.ts';
import { SCOPE, scope, showParam, ownerKey } from '../../kit/scope.ts';
import { fmt, plural, withQ } from '../../kit/kit.ts';
import type { components } from '../../../lib/generated/schema';

// The entity pages of the mockup scheme: the API's /fleet/<kind>/<key> hrefs land on #/<kind>/<key>, as REDIRECTS would.
export const hrefOf = (h?: string) => (!h ? '' : '#' + h.replace(/^#/, '').replace(/^\/fleet\/(services|externals|owners|domains|offerings|sources|changes)\//, '/$1/'));

// The scope a read asks for, always as owner keys: the reader's team (the mockup's "me" is the first of their teams, not
// the API's me, which keeps only the services naming the person), the teams they chose, or everything (fleet).
export function scopeQuery(): { scope?: 'me' | 'teams' | 'fleet'; teams?: string } {
  const s = SCOPE.get();
  if (s === 'fleet') return {};
  if (s === 'me') return { scope: 'teams', teams: ownerKey(scope.teams[0]) };
  const teams = showParam().split(',').filter((t) => t && !t.startsWith('inst:'));
  return teams.length ? { scope: 'teams', teams: teams.map(ownerKey).join(',') } : scope.teams.length ? { scope: 'teams' } : {};
}

export const FEED_TYPES = ['publish', 'promotion', 'approval', 'ownership', 'status'] as const;
export const FEED_WINDOWS = ['1h', '24h', '7d'] as const;
export type FeedWindow = (typeof FEED_WINDOWS)[number];
export type FeedRow = { at: string; type: string; text: string; href: string; key: string };
export type FeedPage = { rows: FeedRow[]; total: number; counts: Record<string, number>; hidden: number; complete: boolean; since: string; asOf: string; completeness: string; limitations: string[] };

// two changes of one entity can share a second and a type, so the position keeps every row's key distinct
const row = (e: FeedEvent, i: number): FeedRow => ({ at: e.at, type: e.type, text: e.text, href: hrefOf(e.entity?.href), key: `${e.at}|${e.type}|${e.entity?.key ?? ''}|${i}` });

// feedPage reads the change feed far enough to show page p of per rows: the API pages by cursor, so the pages before it
// are read once (200 at a time) and cached with the snapshot. The total, the counts and what is hidden are the server's.
// ponytail: walks cursors from the start for page p; a server offset param would make deep pages O(1).
export async function feedPage(window: FeedWindow, type: string, p: number, per: number): Promise<FeedPage> {
  const sq = scopeQuery();
  const ask = (cursor: string) => cached(`feed:${window}:${type}:${sq.scope ?? ''}:${sq.teams ?? ''}:${cursor}`, () => api.fleetFeed({ window, type: (type || undefined) as FeedEvent['type'] | undefined, cursor: cursor || undefined, pageSize: 200, ...sq }));
  let a: FeedAnswer = await ask('');
  const first = a;
  const evs = [...(a.events ?? [])];
  while (evs.length < p * per && a.nextCursor) {
    a = await ask(a.nextCursor);
    evs.push(...(a.events ?? []));
  }
  return {
    rows: evs.map((e, i) => row(e, i)), total: first.total, counts: first.counts ?? {}, hidden: first.hidden ?? 0, complete: first.complete, since: first.since,
    asOf: first.meta?.asOf ?? '', completeness: first.meta?.completeness ?? '', limitations: (first.meta?.limitations ?? []).map((l) => l.message ?? l.code ?? '').filter(Boolean),
  };
}

// ── Home's sections (the mockup's homeNow, wfyMount, renderOvLead, winsOf, ovFolds and showOpts) ──
// Each read is optional: a host without delivery, run records or a feed answers null, and the section says it does not
// know instead of drawing nothing or zero.
// act is the decision's data-act id, approve:<namespace>/<name>, the id Delivery's confirmation plans
export type Decision = { name: string; title: string; why: string; outcome: string; service: string; mayDecide: boolean; act: string };
export type Move = { text: string; href: string; at: string };
export type Win = { t: string; s: string; h: string };
export type HomeExtra = {
  inflight: { moving: number; atGate: number; held: number; needYou: number; decisions: Decision[]; complete: boolean } | null;
  now: Move[] | null;
  wins: Win[] | null;
  externals: { rows: { key: string; label: string; href: string; consumers: number; owner: string; unclaimed: boolean }[]; total: number } | null;
  teams: string[];
  clusters: { hub: string; members: number; pending: string } | null;
  // what the signed-in person did today, from the Audit log by actor (the mockup's Done today); no person, no list
  done?: { t: string; at: string }[] | null;
  // the mockup's platformBlocks() on Home showing everything: each kind of block Build draws, built and found; null when
  // Pacto reads neither the environments nor the catalog
  blocks?: { t: string; built: number; found: number }[] | null;
  // the child installations this one reads (fleet-status), each with its domains; null when the read fails
  installations?: { name: string; ok: boolean; total: number; asOf: string; doms: [string, number][] }[] | null;
};

// readBlocks counts what Build draws (its own reads, loaded with Build's chunk): environments, ladders, gates, offerings
// and golden paths; found are the ones Pacto inferred and nobody declared yet. A read that fails leaves its kinds out.
async function readBlocks(): Promise<HomeExtra['blocks']> {
  const { readMap, readCatalog } = await import('./arrives.ts');
  const [m, c] = await Promise.all([readMap(), readCatalog()]);
  if (!m && !c) return null;
  const B: { t: string; built: number; found: number }[] = [];
  if (m) B.push({ t: 'Environments', built: m.rungs.length, found: 0 }, { t: 'Ladders', built: m.ladders.length, found: 0 }, { t: 'Gates', built: m.gates.length, found: 0 });
  if (c) {
    const n = <T extends { prov: string }>(xs: T[], p: string) => xs.filter((x) => x.prov === p).length;
    B.push({ t: 'Offerings', built: n(c.offerings, 'declared'), found: n(c.offerings, 'inferred') }, { t: 'Golden paths', built: n(c.golden, 'declared'), found: n(c.golden, 'inferred') });
  }
  return B;
}

const soft = <T>(p: Promise<T>): Promise<T | null> => p.catch(() => null);
// The held operation's type is the delivery API's full type name; its `outcome` is how a concluded change ended, never
// the action a person takes, so the button reads the mockup's per-type verb: a promote asks to confirm its placement.
const PROMOTE = 'delivery.pacto.trianalab.io/promote';
const promoteTitle = (d: { service?: string; toVersion?: string; to?: string; stage: string }) => `Promote ${d.service ?? ''} ${d.toVersion ?? ''} to ${d.to || d.stage}`.replace(/\s+/g, ' ');
export const decisionAction = (type: string) => (type === PROMOTE ? 'Confirm placement' : 'Approve');
// winsOf on the server's run-record totals: what Pacto stopped, cleared and protected in the window, each one a real
// count that opens its own list; a total the host does not answer is left out, never shown as zero.
export function winsOf(t: NonNullable<Awaited<ReturnType<typeof api.stats>>['totals']> | undefined): Win[] {
  if (!t) return [];
  const W: Win[] = [];
  if (t.breakingCaught?.distinct) W.push({ t: `${plural(t.breakingCaught.distinct, 'breaking change')} stopped at the gate before production`, s: `Caught in ${plural(t.breakingCaught.runs, 'run')}`, h: '#/metrics' });
  if (t.gates?.clear) W.push({ t: `${plural(t.gates.clear, 'change')} went through the gate`, s: `${fmt(t.gates.blocked)} blocked, ${fmt(t.gates.unverified)} unverified`, h: withQ('#/feed', { ty: 'promotion' }) });
  if (t.consumersProtected?.count) W.push({ t: `${plural(t.consumersProtected.count, 'consumer')} checked on every change`, s: t.consumersProtected.unknown ? `${fmt(t.consumersProtected.unknown)} more could not be checked` : 'Each one was checked before the change shipped', h: '#/metrics' });
  return W;
}

// the teams the Showing filter offers: every owner that owns a service now, its label once (two owners can share a
// label). An owner row counts only current claims, so a name only an older revision carries (a handed-over team, a
// renamed one) owns nothing and is not offered (home-22); its owner page still answers.
export const readTeams = async (): Promise<string[]> => [...new Set(((await soft(cached('home:owners', () => api.fleetEntities({ kinds: ['owner'], sort: 'name', limit: 500 }))))?.entities ?? []).filter((o) => o.services).map((o) => o.label).filter(Boolean))];
export async function homeExtra(asOf: string): Promise<HomeExtra> {
  const sq = scopeQuery();
  const k = `${sq.scope ?? ''}:${sq.teams ?? ''}`;
  const since = new Date(new Date(asOf || Date.now()).getTime() - 864e5).toISOString();
  const who = frame.user?.email;
  const day = (asOf || new Date().toISOString()).slice(0, 10) + 'T00:00:00Z';
  const fleetWide = SCOPE.get() === 'fleet';
  const [inf, stats, feed, ext, owners, cl, aud, blocks, st] = await Promise.all([
    // Now and what is in flight move without a new fleet snapshot (a promoter steps on its own), so every read asks again.
    soft(api.deliveryInflight(sq)),
    soft(cached(`home:stats:${k}`, () => api.stats({ ...sq, since, until: asOf || undefined }))),
    soft(api.fleetFeed({ window: '24h', pageSize: 3, ...sq })),
    soft(cached('home:externals', () => api.fleetEntities({ kinds: ['external'], sort: 'consumers', limit: 60 }))),
    readTeams(),
    soft(cached('home:clusters', () => api.fleetClusters())),
    who ? soft(api.audit({ actor: [who], since: day, limit: 20 })) : Promise.resolve(null),
    fleetWide ? soft(readBlocks()) : Promise.resolve(null),
    fleetWide ? soft(cached('home:status', () => api.fleetStatus())) : Promise.resolve(null),
  ]);
  if (inf) palDecisions((inf.decisions ?? []).map((d) => ({ title: d.question || promoteTitle(d), outcome: decisionAction(d.type), mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}` })));
  return {
    inflight: inf && {
      moving: inf.moving, atGate: inf.atGate, held: inf.held, needYou: inf.needYou, complete: inf.completeness === 'complete',
      decisions: (inf.decisions ?? []).map((d) => ({ name: d.name, title: d.question || promoteTitle(d), why: d.reason ?? '', outcome: decisionAction(d.type), service: d.service ?? '', mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}` })),
    },
    now: feed && (feed.events ?? []).slice(0, 3).map((e) => ({ text: e.text, href: hrefOf(e.entity?.href) || '#/feed', at: e.at })),
    wins: stats && winsOf(stats.totals),
    externals: ext && { total: ext.total, rows: (ext.entities ?? []).map((e) => ({ key: e.key, label: e.label, href: hrefOf(e.href), consumers: e.consumers ?? 0, owner: e.owner ?? '', unclaimed: !!e.unclaimed || !e.owner })) },
    teams: owners,
    clusters: cl ? { hub: cl.hub?.name ?? '', members: (cl.clusters ?? []).length, pending: cl.canApprove ? (cl.clusters ?? []).filter((c) => c.state === 'pending').map((c) => c.name || c.uid)[0] ?? '' : '' } : null,
    done: aud && (aud.events ?? []).map((e) => ({ t: [e.action || e.kind, e.object].filter(Boolean).join(' '), at: e.time })),
    blocks,
    installations: st && (st.installations ?? []).map((g) => ({ name: g.name, ok: !g.error && g.completeness !== 'unknown', total: g.total, asOf: g.asOf ?? '', doms: (g.domains ?? []).map((d) => [d.domain, (d.services ?? []).length] as [string, number]) })),
  };
}

// ── The teams list and the List fold (the mockup's groupRows('team') and ovList, on the map's tallies and fleet-entities) ──
type MapAns = Awaited<ReturnType<typeof api.fleetMap>>;
type MapGrp = NonNullable<MapAns['groups']>[number];
const SPECIAL_KINDS = new Set(['external', 'unowned', 'none', 'unknown', 'other']);
// a team row; errors and warnings are null (unknown) when the map nests teams in their domain and tallies only the domain
export type TeamRow = { _muted?: boolean; k: string; n: number; err: number | null; warn: number | null; dom: string; worst: string };
export const worstOf = (g: MapGrp, label: (c: string) => string) => (g.attention?.worst?.[0] ? `${label(g.attention.worst[0].category)} ${fmt(g.attention.worst[0].count)}` : '');
export function teamRows(map: MapAns, label: (c: string) => string): TeamRow[] {
  const gs = (map.groups ?? []).filter((g) => !SPECIAL_KINDS.has(g.kind));
  const rows = map.nested
    ? gs.flatMap((g) => (g.subs ?? []).map((sb) => ({ k: sb.label || sb.key, n: sb.services, err: null, warn: null, dom: g.label || g.key, worst: '' })))
    : gs.map((g) => ({ k: g.label || g.key, n: g.services, err: g.attention.errors, warn: g.attention.warnings, dom: '', worst: worstOf(g, label) }));
  return rows.sort((a, b) => (b.err ?? -1) - (a.err ?? -1) || (b.warn ?? -1) - (a.warn ?? -1) || b.n - a.n);
}
export const unownedOf = (map: MapAns) => (map.groups ?? []).find((g) => g.kind === 'unowned')?.services ?? 0;
export type ListRow = { _muted?: boolean; name: string; href: string; status: string; inferred: boolean; team: string; domain: string };
export type ListPage = { rows: ListRow[]; total: number };
const ST_OF: Record<string, string> = { Compliant: 'ok', Warning: 'warn', NonCompliant: 'err', Invalid: 'err', Unknown: 'unknown', Reference: 'reference' };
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
    rows: (r.entities ?? []).map((e) => ({ name: e.label, href: hrefOf(e.href), status: ST_OF[e.status ?? ''] ?? 'unknown', inferred: e.declaration === 'inferred', team: e.owner ?? '', domain: e.businessDomain ?? '' })),
  };
}

// The Repositories fold (the mockup's reposFacet, 508-S9): the repositories of the address's scope with the CI that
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

// ── Problems and the drill (the mockup's problemOfSvc and drillModel over fleet-attention and fleet-neighborhood) ──
type AttItem = NonNullable<ProductAttentionList['items']>[number];
// the dimension of a finding, as the mockup's drill keys name it (checks:<service>:<dimension>)
export const DIM: Record<string, [dim: string, label: string]> = {
  'non-compliant': ['runtime', 'Runtime conforms'], invalid: ['contract', 'Contract valid'], health: ['health', 'Health'], 'out-of-range': ['deps', 'Dependencies in range'],
  undeclared: ['deps', 'Dependencies in range'], unresolved: ['deps', 'Dependencies in range'], readiness: ['readiness', 'Readiness'], knowledge: ['knowledge', 'Contract complete'],
  stale: ['evidence', 'Evidence current'], unknown: ['evidence', 'Evidence current'], unowned: ['owner', 'Owned'], cluster: ['cluster', 'Cluster reachable'],
  lifecycle: ['lifecycle', 'Lifecycle'], 'golden-path': ['template', 'Golden path current'], provisioning: ['provisioning', 'Provisioned'], 'cross-environment': ['environments', 'Environments agree'],
};
const svcOf = (it: AttItem) => it.service || it.entity?.label || it.label;
export const itemPk = (it: AttItem) => (it.category === 'out-of-range' ? `range:${svcOf(it)}` : `checks:${svcOf(it)}:${(DIM[it.category] ?? [it.category])[0]}`);
const SEV: Record<string, string> = { error: 'err', warning: 'warn', info: 'unknown' };
// payoffText: why fixing it pays, in the mockup's payoffOf words for the service, then the server's next step
const PAYOFF: Record<string, (n: string) => string> = {
  runtime: (n) => `Fix this so what runs matches what ${n} agreed with its callers`,
  contract: (n) => `Fix this so ${n} can publish again and its callers get checked on every change`,
  health: (n) => `Fix this to restore the health evidence the callers of ${n} rely on`,
};
export function payoffText(name: string, dim: string, pk: string, next?: string): string {
  const why = pk.startsWith('range:') ? `Fix this so the next publish of ${name} clears the gate` : PAYOFF[dim]?.(name) ?? '';
  return [why, next ?? ''].filter(Boolean).join('. ');
}
// problemsOf: one row per service and dimension, worst first, as the mockup's probRows reads them; the payoff (the
// mockup's payoffOf) is the server's next step and the source that found it
export function problemsOf(items: AttItem[]): Problem[] {
  const seen = new Map<string, Problem>();
  for (const it of items) {
    if (it.severity === 'info') continue;
    const pk = itemPk(it);
    if (seen.has(pk)) continue;
    const name = svcOf(it);
    const dim = (DIM[it.category] ?? [it.category])[0];
    seen.set(pk, { v: { name, team: it.entity?.owner }, pk, text: `${name} ${it.summary}`, sev: SEV[it.severity], dim, payoff: { text: payoffText(name, dim, pk, it.nextStep), origin: it.source ?? '', score: it.severity === 'error' ? 2 : 1 } });
  }
  return [...seen.values()];
}
// drillItems: the findings a drill key names, out of the attention list
// (an undeclared call and a contract gap open the service's dependency and completeness findings)
const DRILL_DIM: Record<string, string> = { range: 'deps', undecl: 'deps', gap: 'knowledge' };
export function drillItems(key: string, items: AttItem[]): { svc: string; dim: string; label: string; items: AttItem[] } | null {
  const [type, s0, d0] = key.split(':');
  // the mockup's short alias: a bare range opens the first service with a dependency outside its range
  const svc = s0 || (type === 'range' ? items.find((it) => it.category === 'out-of-range') : undefined)?.service;
  if (!['checks', 'range', 'undecl', 'gap'].includes(type) || !svc) return null;
  const dim = DRILL_DIM[type] ?? d0;
  const hit = items.filter((it) => svcOf(it) === svc && (!dim || (DIM[it.category] ?? [it.category])[0] === dim) && (type !== 'range' || it.category === 'out-of-range'));
  const lbl = Object.values(DIM).find(([d]) => d === dim)?.[1] ?? dim ?? 'its checks';
  return { svc, dim: dim ?? '', label: lbl, items: hit };
}
// The drill reads its own service's attention, not the page's: a drill opened from a link can name a service outside the
// page's scope. A runtime drill lists each non-compliant target's findings ("<code> in <env>"), as the mockup's checks
// drill does; a target Pacto cannot read adds none.
export async function drillAttention(svc: string) {
  // a service in a domain is keyed <domain>/<name>: the name resolves to its key first
  const r = await resolve('service', svc).catch(() => null);
  const k = r && 'key' in r ? r.key : svc;
  return cached(`drill:att:${k}`, () => api.fleetAttention({ service: k, limit: 100 }));
}
export type DrillFinding = { code: string; env: string; path: string; message: string; severity: string; by: string; at: string };
export async function drillFindings(items: AttItem[]): Promise<DrillFinding[]> {
  const ts = items.filter((it) => it.category === 'non-compliant' && it.entity?.kind === 'target' && it.entity.key).slice(0, 6);
  const ds = await Promise.all(ts.map((it) => cached(`det:target:${it.entity!.key}`, () => api.fleetEntityDetail('target', it.entity!.key)).catch(() => null)));
  return ds.flatMap((d, i) => {
    type Ev = { source?: string; collector?: string; observedAt?: string };
    const t = (d as { target?: { scope?: string; findings?: { items?: { severity?: string; code?: string; contractPath?: string; message?: string; evidenceRefs?: { items?: Ev[] | null } }[] | null } } } | null)?.target;
    const env = ts[i].entity?.environment || t?.scope || ts[i].entity!.key.split('/')[1] || '';
    return (t?.findings?.items ?? []).slice(0, 2).map((f) => { const e = f.evidenceRefs?.items?.[0]; return { code: f.code ?? '', env, path: f.contractPath ?? '', message: f.message ?? '', severity: f.severity ?? 'warning', by: e?.collector || e?.source || '', at: e?.observedAt ?? '' }; });
  }).slice(0, 6);
}
// the drill's fleet level is the domains as discs (the mockup's fleetLevel) and Show impact names the service's Stages
// (its impactLevel): the domain map and the delivery environments, each read once per snapshot
export const drillDomains = () => cached('drill:dom', () => api.fleetMap({ groupBy: 'domain' }));
export const drillStages = (svc: string) => cached(`dlv:env:${svc}`, () => api.deliveryEnvironments({ service: svc }));
export const drillNeighborhood = (svc: string) => cached(`drill:nb:${svc}`, () => api.fleetNeighborhood({ kind: 'service', key: svc, direction: 'both', depth: 1, maxNodes: 40 }));

// ── The palette's index (the mockup's paletteIndex over the server's entity search) ──
// Each keystroke waits 200 ms, then asks fleet-entities for the text; the hits join the palette's items under the
// mockup's groups (PAL_G) and replace the previous search's hits. Actions and recent items stay as they are.
const PAL_K: Record<string, string> = { service: 'Service', external: 'External system', owner: 'Owner', domain: 'Domain', offering: 'Offering' };
type Ref = NonNullable<Awaited<ReturnType<typeof api.fleetEntities>>['entities']>[number];
export const paletteItem = (e: Ref): PaletteItem => ({
  k: e.kind === 'service' && e.declaration === 'inferred' ? 'Inferred service' : PAL_K[e.kind] ?? 'Service',
  t: e.label, s: [e.owner, e.domain].filter(Boolean).join(' · '), h: hrefOf(e.href), mine: !!e.owner && scope.teams.includes(e.owner),
});
let palT: ReturnType<typeof setTimeout> | undefined;
let palSeq = 0;
// The mockup's palette commands (paletteIndex's acts): the same words, each one a place or a command the dashboard runs;
// the keywords match and are never shown. The decisions waiting for you join them (palDecisions).
const PAL_ACTS: PaletteItem[] = ([
  ['Create in Build: offering, golden path, environment, gate (a block)', '#/build/new?step=1', 'new environment, offering, golden path, gate, agent access or integration', 1],
  ['Create an offering', '#/build/new?goal=offer&step=1'], ['Create a golden path', '#/build/new?goal=golden-path&step=1'], ['Create a gate', '#/build/new?goal=gate&step=1'],
  ['Home grouped by domain', '#/?group=domain', 'services domains map list', 1], ['Home grouped by team', '#/?group=team', 'owners teams who owns what', 1], ['Home grouped by cluster', '#/?group=cluster', 'clusters hub members', 1],
  ['Open settings', '#/settings', 'installation parameters, chart values, Helm, OIDC, agents'], ['Go to Home', '#/', 'home my work overview start page', 1], ['Home: everything', '#/?show=all'],
  ['Check a change', '#/changes', 'who would a change break? impact compare revisions'], ['Go to the change feed', '#/feed'], ['Go to the Inbox', '#/delivery'], ['Open the glossary', '#/glossary'],
  ['Show everything on Home', 'scope:fleet'], ['Show my team on Home', 'scope:me'], ['Switch theme', 'theme'], ['Show keyboard shortcuts', 'help'],
  ['Copy agent prompt for this page', 'ap:page'], ['Agents: what an agent can do here, and connect one', 'ap:agents'],
] as [string, string, string?, number?][]).map(([t, h, s, pin]) => ({ k: 'Action', t, h, ...(s ? { s } : {}), ...(pin ? { pin } : {}) }));
// each decision you may take, as the mockup words it ("Approve: raise ...", "Confirm placement: promote ..."); it opens
// the same confirmation as its button on Home
export function palDecisions(decs: { title: string; outcome: string; mayDecide: boolean; act: string }[]) {
  const acts = decs.filter((d) => d.mayDecide).map((d): PaletteItem => ({ k: 'Action', t: `${d.outcome}: ${d.title.replace(/^./, (c) => c.toLowerCase())}`, h: `act:${d.act}`, s: 'approve decide confirm placement promote' }));
  palette.items = palette.items.filter((x) => !x.h.startsWith('act:')).concat(acts);
}
export function installPalette(wait = 200) {
  palette.items = palette.items.filter((x) => x.k !== 'Action').concat(PAL_ACTS);
  palette.run = (h: string) => {
    if (h === 'scope:fleet') location.hash = '#/?show=all';
    else if (h === 'scope:me') location.hash = '#/';
    else if (h === 'ap:page') copyText(promptOf(pageSpec()).text);
    else if (h.startsWith('act:')) void openAct(h.slice(4));
  };
  void api.deliveryInflight({}).then((inf) => palDecisions((inf.decisions ?? []).map((d) => ({ title: d.question || promoteTitle(d), outcome: decisionAction(d.type), mayDecide: d.mayDecide, act: `approve:${d.namespace}/${d.name}` })))).catch(() => {});
  palette.query = (text: string) => {
    clearTimeout(palT);
    const s = text.trim().replace(/@.*$/, '');
    const seq = ++palSeq;
    palT = setTimeout(async () => {
      const hits = s.length < 2 ? [] : await api.fleetEntities({ text: s, kinds: ['service', 'external', 'owner', 'domain', 'offering'], limit: 40 }).then((r) => (r.entities ?? []).map(paletteItem)).catch(() => []);
      if (seq !== palSeq) return;
      palette.items = palette.items.filter((x) => !x.kw?.startsWith('search:')).concat(hits.map((h) => ({ ...h, kw: 'search:' + s })));
    }, wait);
  };
}

// ── Accept range (the mockup's actionSpec/openDialog over fleet-accept, then fleet-accept-execute) ──
// accept:range:<service> plans "accept the proposed ranges" for that service; confirming signs the reviewed plan by its
// intent digest, with the signed-in person's identity. A refusal (from the answer or an ApiError) names its code and the
// command and MCP tool that do it instead; nothing is accepted client-side.
const refusalText = (r: { message?: string; code?: string; cli?: string; command?: string; mcp?: string }) =>
  `${r.message || 'Pacto refused'}${r.code ? ` (${r.code})` : ''}.${r.cli || r.command ? ` Run ${r.cli || r.command}` : ''}${r.mcp ? ` or ${r.mcp}` : ''}${r.cli || r.command ? '.' : ''}`;
const digests = new Map<string, string>();
export async function acceptPlan(id: string): Promise<ActionPlan | null> {
  const svc = id.replace(/^accept:range:/, '');
  if (svc === id) return null;
  let a: Awaited<ReturnType<typeof api.fleetAccept>>;
  try { a = await api.fleetAccept(`service:${svc}`); } catch (e) { const r = e as ApiError; return { title: `Accept range on ${svc}`, plan: [refusalText(r)], impact: '', why: '', signed: false, done: 'Not accepted' }; }
  if (a.refusal || !a.plan) return { title: `Accept range on ${svc}`, plan: [a.refusal ? refusalText(a.refusal) : 'Pacto proposes no range to accept.'], impact: '', why: '', signed: false, done: 'Not accepted' };
  digests.set(svc, a.plan.intentDigest);
  return {
    title: `Accept the proposed ranges on ${a.plan.service} ${a.plan.version}`, signed: true, done: 'Range accepted',
    plan: (a.plan.ranges ?? []).map((r) => `${r.field}: ${r.value}${r.proposed ? ` → ${r.proposed}` : ''}`).concat(a.plan.notes ?? []),
    impact: a.command ? `The same with the CLI: ${a.command}` : '', why: a.plan.whoMayAccept,
  };
}
export async function acceptConfirm(id: string): Promise<{ receipt?: string } | null> {
  const svc = id.replace(/^accept:range:/, '');
  if (svc === id) return null;
  const intentDigest = digests.get(svc);
  if (!intentDigest) throw new Error('plan the acceptance first');
  let a: Awaited<ReturnType<typeof api.fleetAcceptExecute>>;
  try { a = await api.fleetAcceptExecute({ serviceKey: `service:${svc}`, intentDigest, mode: 'sign' }); } catch (e) { throw new Error(refusalText(e as ApiError)); }
  if (a.refusal) throw new Error(refusalText(a.refusal as never));
  return { receipt: a.record ? `Signed record ${a.record}` : a.state };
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
