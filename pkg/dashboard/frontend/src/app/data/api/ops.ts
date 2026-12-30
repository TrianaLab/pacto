// The port's ops reads (#600, phase M9): Metrics over get-stats, its run records over get-stats-records, the Audit log
// over get-audit (with verify-audit-event and export-audit), Data sources over get-sources, fleet-status,
// fleet-providers and get-fleet-clusters, and Add a cluster over get-fleet-clusters-install. Each read is cached per
// fleet snapshot; a figure the host does not answer stays null and the page says it is unknown, never 0.
import { readClusters, clusterJoined } from './fleet.ts';
import { api, type AuditQuery, type ProductStats } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { is, toneOf } from '../states.ts';
import { scopeQuery } from './home.ts';
import { isoStamp } from '../../kit/kit.ts';

type S = components['schemas'];
export type Stats = ProductStats;
export type StatsRecords = S['StatsRecordsAnswer'];
export type RunRecord = S['Runrecord.Record'];
export type AuditPage = S['Auditlog.Page'];
export type AuditEvent = S['Auditlog.Event'];
export type Window = '7d' | '30d' | '90d' | 'month';

// the windows Metrics offers, by the address's ?window=: a number of days back, or month, the calendar month to date
// (unified audit round 1, U14: "this month's change failure rate"); the server reads month from its first day in UTC
export const WINDOWS = ['7', '30', '90', 'month'] as const;
export const windowOf = (w: string | null): Window => (w === 'month' ? 'month' : WINDOWS.includes((w || '') as never) ? (`${w}d` as Window) : '90d');
// the window in words inside a sentence ("in the last 30 days", "this month")
export const windowWords = (w: string) => (w === 'month' ? 'this month' : `in the last ${w} days`);
// the same window as pacto stats takes it (--since)
export const windowSince = (w: Window, now = new Date()) => (w === 'month' ? `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, '0')}-01` : w);

// Metrics follow the address's Showing, as Home does: your team by default, the teams you chose, or the whole fleet
// service: Metrics of one service (?svc=, unified audit round 1, U14)
export const readStats = (window: Window, service = '') => { const sq = scopeQuery(); return cached(`stats:${window}:${sq.scope ?? ''}:${sq.teams ?? ''}:${service}`, () => api.stats({ window, ...sq, ...(service ? { service } : {}) })); };

// The run records behind one figure: a gate verdict (clear, unverified, blocked) or any other stats metric, narrowed to
// one bucket of the window when week names it. Paged on the server, 25 to a page
export const RUN_PER = 25;
// The environment scope of the records that name no environment (pkg/runrecord/stats EnvironmentUnknown): a fact or a
// records read scoped to it counts them in their own labelled bucket, never under a named environment and never as 0
export const ENV_UNKNOWN = '(unknown)';
export type Metric = NonNullable<Parameters<typeof api.statsRecords>[0]>['metric'];
export const METRICS: Metric[] = ['breaking', 'protected', 'changes', 'clear', 'blocked', 'unverified', 'held', 'failed', 'rolledBack', 'verificationFailed', 'changeFailures', 'promotions', 'leadTime', 'coverage', 'backups'];
export async function readRuns(o: { window: Window; metric: Metric; week?: number; page: number; service?: string; services?: string; domain?: string; cluster?: string; environment?: string; environments?: string; configuration?: string; group?: string }) {
  let since: string | undefined, until: string | undefined;
  if (o.week != null) {
    const b = (await readStats(o.window)).buckets?.[o.week];
    if (b) ({ since, until } = b);
  }
  // the records keep the address's Showing, as the figure they make up does
  const query = { window: o.window, metric: o.metric, since, until, service: o.service || undefined, services: o.services || undefined, domain: o.domain || undefined, cluster: o.cluster || undefined, environment: o.environment || undefined, environments: o.environments || undefined, configuration: o.configuration || undefined, group: o.group || undefined, offset: (o.page - 1) * RUN_PER, limit: RUN_PER, ...scopeQuery() };
  return cached(`runs:${JSON.stringify(query)}`, () => api.statsRecords(query));
}

// An object's own figures (kit/Metrics.svelte) read data/metrics.ts (R6-06).

// The Audit log page for the address's filters: the server filters, counts the facets and the per-day buckets, and pages
// with a cursor. A filter the address names (reg, type, act, actor, obj, sig) maps onto the API's parameter.
export const AUD_PER = 25;
export const AUD_KEYS = [['reg', 'registry'], ['type', 'kind'], ['act', 'action'], ['actor', 'actor'], ['obj', 'object'], ['sig', 'verdict'], ['env', 'environment'], ['did', 'did']] as const satisfies readonly (readonly [mock: string, api: keyof AuditQuery])[];
// AUD_FILTERS (RC33): every address key the Audit log's read takes but its free-text search (q): the filters above, the
// window, a custom window's ends and the Showing. A link that carries a page's filters to the Audit log writes each one
// (Record<AudFilter, string>), so a filter added here fails to compile in every link that leaves it out
export const AUD_FILTERS = [...AUD_KEYS.map(([k]) => k), 'range', 'from', 'to', 'show'] as const;
export type AudFilter = (typeof AUD_FILTERS)[number];
export const AUD_RANGES: [string, string, number][] = [['1h', 'Last hour', 36e5], ['24h', 'Last 24 hours', 864e5], ['yesterday', 'Yesterday', 0], ['7d', 'Last 7 days', 7 * 864e5], ['30d', 'Last 30 days', 30 * 864e5], ['90d', 'Last 90 days', 90 * 864e5], ['month', 'This month', 0], ['custom', 'Custom…', 0]];
// auditFilters is q as get-audit's query string, its keys sorted and lists comma-joined, the page and cursor left out: the
// object of the fact audit.events and its parts audit.events.<group>, so a figure is taken over exactly the read the page lists
export function auditFilters(q: AuditQuery): string {
  const out = new URLSearchParams();
  for (const [k, v] of Object.entries(q).sort(([a], [b]) => a.localeCompare(b))) {
    if (k === 'limit' || k === 'cursor' || v == null || v === '') continue;
    out.set(k, Array.isArray(v) ? v.join(',') : String(v));
  }
  return out.toString();
}
export function auditQuery(p: URLSearchParams, now = Date.now()): AuditQuery {
  const query: AuditQuery = {};
  for (const [k, a] of AUD_KEYS) {
    const v = (p.get(k) || '').split(',').filter(Boolean);
    if (v.length) (query as Record<string, unknown>)[a] = v;
  }
  const range = p.get('range') || '';
  const R = AUD_RANGES.find((r) => r[0] === range);
  if (R?.[2]) query.since = new Date(now - R[2]).toISOString();
  // Yesterday: the whole local day before today
  if (range === 'yesterday') { const d = new Date(now); d.setHours(0, 0, 0, 0); query.until = d.toISOString(); d.setDate(d.getDate() - 1); query.since = d.toISOString(); }
  // This month: from the month's first day in UTC, as Metrics' month window reads it, so the two count one number (U14)
  if (range === 'month') { const d = new Date(now); query.since = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), 1)).toISOString(); }
  if (range === 'custom') {
    // the From and To fields read on the reader's clock as every time on the page (U39): 2026-11-23T03:00 is local
    const iso = (s: string | null) => { const t = s ? Date.parse(s) : NaN; return Number.isNaN(t) ? undefined : new Date(t).toISOString(); };
    query.since = iso(p.get('from'));
    query.until = iso(p.get('to'));
  }
  const s = (p.get('q') || '').trim();
  if (s) query.match = s;
  // the Showing filter of the page at the address (U37): the Audit log, its export and Metrics' promotions read one scope;
  // a drill's object filter replaces the default scope (unified audit round 2, V11, RC33): Open in Audit log from an
  // object lists that object's events whoever's team they are, unless the address picks a Showing itself
  return { ...query, ...(scopeLifted(p) ? {} : scopeQuery()) };
}
// scopeLifted: the address drills into objects and picks no Showing, so the default scope does not hide their events; the
// page says so beside its filters
export const scopeLifted = (p: URLSearchParams) => !!p.get('obj') && !p.get('show');
export const readAudit = (query: AuditQuery, cursor?: string, limit = AUD_PER) => {
  const q2 = { ...query, limit, ...(cursor ? { cursor } : {}) };
  return cached(`audit:${JSON.stringify(q2)}`, () => api.audit(q2));
};
// The page p of the filtered log: the API pages by cursor, so pages before p are read once each (and cached).
export async function readAuditPage(query: AuditQuery, page: number): Promise<{ page: AuditPage; at: number }> {
  let cur: string | undefined;
  let a = await readAudit(query);
  let at = 1;
  while (at < page && a.next) {
    cur = a.next;
    a = await readAudit(query, cur);
    at++;
  }
  return { page: a, at };
}
// The chain view and a zoomed event's referrers read one wide page of the filtered log (the API's largest); when the log
// holds more, the page says the oldest events are not in the view.
export const AUD_WIDE = 1000;
export const readAuditWide = (query: AuditQuery) => readAudit(query, undefined, AUD_WIDE);
export const verifyAudit = (e: AuditEvent) => api.auditVerify({ registry: e.registry, repository: e.repository, digest: e.digest, verdict: e.verdict, accepted: e.accepted ?? [], approvedPast: e.approvedPast ?? [] });
// an export's times on the reader's clock with their offset, as every time on the page reads (unified audit round 1, U39,
// RC34): the server writes UTC, and a file read beside the page would disagree by the reader's offset. A zero time
// (0001-01-01, a dangling referrer's) stays as it is; verify parses either form.
export const localTimes = (text: string) => text.replace(/\b(?!0001-)\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z\b/g, (t) => isoStamp(t));
// the export's row count is the server's (X-Pacto-Rows, auditExport rows); nothing here counts the file's lines
export const exportAudit = async (query: AuditQuery, format: 'ndjson' | 'csv') => { const r = await api.auditExport(query, format); return { text: localTimes(r.text), rows: r.rows }; };

// The Cost lens: actual spend by one dimension (fleet-cost), one figure per currency, never summed across currencies.
export type Cost = S['Fleet.CostResult'];
export const COST_BY: [mock: string, api: 'owner' | 'service' | 'offering' | 'environment'][] = [['team', 'owner'], ['service', 'service'], ['offering', 'offering'], ['environment', 'environment']];
// the window the address asks (7, 30 or 90 days, 90 by default as Metrics), as fleet-cost names it
// R9-02 (RC13): the window is kept across the Metrics tabs; OpenCost reports whole windows of days, so This month reads the
// shortest one that holds the month to date (30 days), which the Cost lens says (costMonthSaid)
export const costWindow = (w: string | null) => (w === 'month' ? '30' : ['7', '30', '90'].includes(w || '') ? w : '90') + 'd' as '7d' | '30d' | '90d';
export const costMonthSaid = (w: string | null) => (w === 'month' ? 'OpenCost reports whole windows of days, so This month shows the last 30 days, which hold the month to date.' : '');
// the grouping the address asks; with none, by service when the scope covers one team and by team otherwise
export const costBy = (asked: string | null, teams: number) => COST_BY.find(([m]) => m === asked) ?? COST_BY[teams === 1 ? 1 : 0];
// owners: the teams the Showing filter names (none: the whole fleet you can read)
export const readCost = (by: (typeof COST_BY)[number][1], window: '7d' | '30d' | '90d', owners: string[] = []) => cached(`cost:${by}:${window}:${owners.join(',')}`, () => api.fleetCost({ by, window, limit: 100, ...(owners.length ? { owner: owners } : {}) }));

// Data sources: the snapshot's sources and detected providers (fleet-providers, whose meta lists every source with its
// status, as fleet-status does), the host's source switches (get-sources) and the member clusters (get-fleet-clusters;
// null when this host reads no joins).
export type Providers = S['Fleet.ProvidersResult'];
export type SourceState = S['Fleet.SourceState'];
// The sidebar's count reads this on every poll, so it carries no evidence: the SBOMs and scans block reads readEvidence on
// the Data sources page alone.
export const readSources = () =>
  cached('sources', async () => {
    const [providers, sources, clusters, caps] = await Promise.all([api.fleetProviders(), api.sources(), readClusters(), api.capabilities()]);
    return { providers, sources: sources.sources ?? [], clusters, caps };
  });
// Every revision's evidence state (scanned or why unknown), the overview's tally; null when Pacto could not read it.
export const readEvidence = () => cached('sources:evidence', () => api.fleetOverview().then((o) => o.evidence, () => null));
// One cluster list (round 3 W35, RC37): the members (removed ones gone) and the clusters Pacto found outside them, each
// once. A found cluster that already called home (by its name or its display name) is a member, never "found" too: the
// Data sources banner and Add a cluster read this one selector, so they never name different clusters.
type ClustersAnswer = NonNullable<SrcData['clusters']>;
export const clusterName = (c: { name?: string; uid: string }) => c.name || c.uid;
export const clusterMembers = (CL: ClustersAnswer | null | undefined) => (CL?.clusters ?? []).filter((c) => !is('cluster.state', c.state, 'removed'));
export const foundClusters = (CL: ClustersAnswer | null | undefined) => {
  const ms = clusterMembers(CL).map(clusterName);
  return (CL?.candidates ?? []).filter((c) => c.match === 'unmatched' && !ms.includes(c.displayName || c.name) && !ms.includes(c.name));
};
// The joined clusters (the hub too) no Crossplane instance Pacto reads covers: where Install it starts an install. With
// no instance read at all, where Crossplane runs is unknown, so no cluster is named. Data sources and Build > The
// catalog's producers read this one selector (round 6 moved Install it to the catalog and left its clusters behind).
export function crossplaneBare(d: SrcData | null | undefined): string[] {
  if (!d) return [];
  const I = srcModel(d).find((k) => k.id === 'crossplane')?.I ?? [];
  if (!I.length) return [];
  const CL = d.clusters;
  return [CL?.hub.name, ...clusterMembers(CL).filter(clusterJoined).map(clusterName)].filter((n): n is string => !!n && !I.some((x) => x.scope.includes(n) || x.scope.includes(`cluster ${n}`)));
}
export const readClusterInstall = (from: 'argocd' | 'flux') => cached(`cluster-install:${from}`, () => api.fleetClusterInstall(from));

// ── Data sources: the model of the kinds of source and their instances (the Data sources page and the sidebar count) ──
export type SrcData = Awaited<ReturnType<typeof readSources>>;
type Caps = S['CapabilitiesOutputBody'];
// One instance of a kind of source: its name, where it reads, what it covers, its state and when it last answered.
// a source's instance state from its served tone (pkg/facts States source.status): fine connects, a warning is partial
const srcInstOf = (tone: string): SrcInst['st'] => (tone === 'ok' ? 'ok' : tone === 'warn' ? 'partial' : 'unknown');
export type SrcInst = { n: string; ep: string; scope: string[]; st: 'ok' | 'partial' | 'unknown' | 'found' | 'none'; miss?: string; read?: string; prov?: string; why?: string; cl?: string; src?: string };
// A node of the map is a kind with its instances.
export type SrcKind = { id: string; t: string; g: string; I: SrcInst[]; pc?: boolean };
// The SRC_GROUPS: each role and the kinds it holds.
export const SRC_GROUPS: [gid: string, title: string, ids: string[]][] = [['clu', 'Clusters', ['k8s']], ['reg', 'Registry', ['oci']], ['ci', 'CI', ['ci']], ['dlv', 'Delivery', ['flux', 'argocd']], ['por', 'Portals', ['backstage']], ['prv', 'Provisioning', ['crossplane']], ['inv', 'Inventory', ['tfstate', 'cloud']], ['obs', 'Observability', ['traces', 'opencost']], ['ins', 'Pacto installations', ['pacto']]];
// Which snapshot source kinds each node reads.
export const KIND_OF: Record<string, string> = { kubernetes: 'k8s', 'kubernetes-workloads': 'k8s', 'kubernetes-linked': 'k8s', mesh: 'k8s', observation: 'k8s', 'target-snapshot': 'k8s', detection: 'k8s', oci: 'oci', local: 'oci', 'evidence-http': 'oci', 'backstage-catalog': 'backstage', traces: 'traces', 'otlp-receiver': 'traces', opencost: 'opencost', 'pacto-installation': 'pacto' };
// The tools installed per cluster.
const PERCL = ['opencost'];
const SRC_META: Record<string, [string, string]> = { k8s: ['Kubernetes cluster', 'workloads, mesh edges and egress'], oci: ['Registry (OCI)', 'contracts, blocks and evidence'], ci: ['CI publisher trust', 'the CI identity whose publishes Pacto trusts'], argocd: ['Argo CD', 'what it applies, and candidate clusters'], flux: ['Flux', 'what a Stage applies'], backstage: ['Backstage', 'catalog links and inferred owners'], crossplane: ['Crossplane', 'offerings created as cloud resources'], tfstate: ['Terraform state', 'managed cloud resources and their owners'], cloud: ['Cloud inventory', 'resources no contract declares'], traces: ['Grafana', 'observed calls between services'], opencost: ['OpenCost', 'cost per namespace, workload and label'], pacto: ['Pacto installation', 'other installations read into this one'] };
export function srcModel(d: SrcData): SrcKind[] {
  const caps = d.caps as Caps | null;
  const I: Record<string, SrcInst[]> = {};
  const add = (id: string, x: SrcInst) => (I[id] ??= []).push(x);
  for (const s of d.providers.meta.sources ?? []) {
    const id = KIND_OF[s.kind];
    if (id) add(id, { n: s.id, src: s.id, ep: s.ref || '', scope: [s.kind + (s.namespaces?.length ? ` in ${s.namespaces.join(', ')}` : '')], st: srcInstOf(toneOf('source.status', s.status)), miss: s.error?.message || (is('source.status', s.status, 'stale') ? 'stale' : undefined), read: s.lastSuccessfulSync, cl: s.cluster?.name || (PERCL.includes(id) ? s.id.split(':')[1] : undefined) });
  }
  // an applier or engine covers the clusters it was detected in; how Pacto detected it is the detail, never the line
  // (catalog-26)
  const where = (id: string) => {
    const c = [...new Set((d.providers.providers ?? []).filter((p) => p.name.toLowerCase() === id && p.cluster).map((p) => `cluster ${p.cluster}`))];
    return c.length ? c : ['the clusters Pacto reads'];
  };
  for (const a of caps?.installation?.delivery?.appliers ?? []) add(a.manager, { n: a.manager, ep: '', scope: where(a.manager), why: a.source || undefined, st: 'ok', prov: `${a.mode}, ${a.provenance}` });
  const pv = caps?.installation?.provisioning;
  if (pv?.engine) add(pv.engine, { n: pv.engine, ep: '', scope: where(pv.engine), why: pv.source || undefined, st: 'ok', prov: pv.provenance, read: pv.asOf || undefined });
  for (const s of d.sources) {
    const id = s.type === 'terraform' ? 'tfstate' : s.type === 'cloud-inventory' ? 'cloud' : '';
    if (id) add(id, { n: s.type, ep: '', scope: [s.cluster ? `cluster ${s.cluster}` : 'the clusters Pacto reads'], prov: s.reason || undefined, st: !s.enabled ? 'none' : srcInstOf(toneOf('source.coverage', s.coverage)) });
  }
  // the SRC_PERCL: a tool installed per cluster (OpenCost) is one instance per joined cluster, installed where a
  // source of it reads that cluster and missing elsewhere; a source of a cluster that has not joined is listed too
  const joined = d.clusters ? [d.clusters.hub.name || 'hub', ...(d.clusters.clusters ?? []).filter(clusterJoined).map((c) => c.name || c.uid)] : [];
  for (const id of PERCL) {
    const on = new Map((I[id] ?? []).map((x) => [x.cl || x.n, x] as const));
    if (!joined.length) continue;
    I[id] = [...new Set([...joined, ...on.keys()])].map((c) => on.get(c) ?? { n: c, ep: '', scope: [`cluster ${c}`], st: 'none' });
  }
  return SRC_GROUPS.flatMap(([, , ids]) => ids).map((id) => ({ id, t: SRC_META[id][0], g: SRC_META[id][1], I: I[id] ?? [], pc: PERCL.includes(id) && !!joined.length }));
}
// The sources that did not answer: an instance Pacto reads and could not reach. Only these put the dot on Data sources;
// a kind never connected is a gap, never down.
export const srcDown = (K: SrcKind[]) => K.flatMap((k) => k.I.filter((x) => x.st === 'unknown').map((x) => x.n.replace(/^[a-z-]+:/, '')));
// What the sources that did not answer read (each kind's words), so Home says what may be missing (r4 M1)
export const srcAffects = (K: SrcKind[]) => [...new Set(K.filter((k) => k.I.some((x) => x.st === 'unknown')).map((k) => k.g))];
// srcGap(): the Data sources page's one sentence (#600 M16 phase 11): what you cannot see without the kinds nothing
// connects, and which sources did not answer, in place of the coverage counts.
export function srcGap(K: SrcKind[]): string {
  const and = (l: string[], w = 'and') => (l.length > 1 ? `${l.slice(0, -1).join(', ')} ${w} ${l.at(-1)}` : l[0] ?? '');
  const miss = K.filter((k) => !k.I.some((x) => x.st === 'ok' || x.st === 'partial')), down = srcDown(K);
  const a = miss.length ? `Without ${and(miss.map((k) => k.t))} you cannot see ${and(miss.map((k) => k.g), 'or')}` : '';
  const b = down.length ? `${and(down)} did not answer, so what ${down.length > 1 ? 'they read' : 'it reads'} is unknown` : '';
  return a || b ? `${[a, b].filter(Boolean).join('; ')}.` : 'Pacto reads every kind of source it knows.';
}

// The one Stage operation list and its state filter live in data/stageOps.ts (pure, so the palette reads it too)
export { DAY2, ON_BOX, stageOps, stageStateOf, stageRelease, opApplies, type StageState, type StageOp, type StageRelease } from '../stageOps.ts';
import { DAY2, ON_BOX } from '../stageOps.ts';
// The Stage's operations in words, for a surface that points at the Stage (the environment panel): never a promise of one
// no Stage has
// R5-33 (RC11): the sentence that lists a Stage's operations reads the one list (DAY2) and the one rule's conditions
// (stageOps): the ones a Stage always offers, then each conditional one with when it applies, so it never promises Roll
// back on a Stage with nothing to undo
const STAGE_WHEN: Record<string, string> = { promote: 'promote when a candidate waits', pause: 'freeze', rollback: 'roll back once a change it can undo ran' };
export const STAGE_OPS_SAID = ((ls: string[]) => `${ls.slice(0, -1).join(', ')} or ${ls.at(-1)}`)(DAY2.filter(([id]) => !ON_BOX.includes(id) && id !== 'resume' && id !== 'break-glass').map(([id, l]) => STAGE_WHEN[id] ?? l.toLowerCase()));
