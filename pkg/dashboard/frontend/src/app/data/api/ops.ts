// The port's ops reads (#600, phase M9): Metrics over get-stats, its run records over get-stats-records, the Audit log
// over get-audit (with verify-audit-event and export-audit), Data sources over get-sources, fleet-status,
// fleet-providers and get-fleet-clusters, and Add a cluster over get-fleet-clusters-install. Each read is cached per
// fleet snapshot; a figure the host does not answer stays null and the page says it is unknown, never 0.
import { api, type AuditQuery } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { scopeQuery } from './home.ts';

type S = components['schemas'];
export type Stats = S['StatsAnswer'];
export type StatsRecords = S['StatsRecordsAnswer'];
export type RunRecord = S['Runrecord.Record'];
export type AuditPage = S['Auditlog.Page'];
export type AuditEvent = S['Auditlog.Event'];
export type Window = '7d' | '30d' | '90d';

export const WINDOWS = ['7', '30', '90'] as const;
export const windowOf = (w: string | null): Window => (WINDOWS.includes((w || '') as never) ? (`${w}d` as Window) : '90d');

// Metrics follow the address's Showing, as Home does: your team by default, the teams you chose, or the whole fleet
export const readStats = (window: Window) => { const sq = scopeQuery(); return cached(`stats:${window}:${sq.scope ?? ''}:${sq.teams ?? ''}`, () => api.stats({ window, ...sq })); };

// The run records behind one figure: a gate verdict (clear, unverified, blocked) or any other stats metric, narrowed to
// one bucket of the window when week names it. Paged on the server, 25 to a page as the mockup's list.
export const RUN_PER = 25;
export type Metric = NonNullable<Parameters<typeof api.statsRecords>[0]>['metric'];
export const METRICS: Metric[] = ['breaking', 'protected', 'changes', 'clear', 'blocked', 'unverified', 'held', 'failed', 'rolledBack', 'verificationFailed', 'leadTime', 'coverage'];
export async function readRuns(o: { window: Window; metric: Metric; week?: number; page: number; service?: string }) {
  let since: string | undefined, until: string | undefined;
  if (o.week != null) {
    const b = (await readStats(o.window)).buckets?.[o.week];
    if (b) ({ since, until } = b);
  }
  // the records keep the address's Showing, as the figure they make up does
  const query = { window: o.window, metric: o.metric, since, until, service: o.service || undefined, offset: (o.page - 1) * RUN_PER, limit: RUN_PER, ...scopeQuery() };
  return cached(`runs:${JSON.stringify(query)}`, () => api.statsRecords(query));
}

// The Audit log page for the address's filters: the server filters, counts the facets and the per-day buckets, and pages
// with a cursor. A filter the mockup names (reg, type, act, actor, obj, sig) maps onto the API's parameter.
export const AUD_PER = 25;
export const AUD_KEYS: [mock: string, api: keyof AuditQuery][] = [['reg', 'registry'], ['type', 'kind'], ['act', 'action'], ['actor', 'actor'], ['obj', 'object'], ['sig', 'verdict']];
export const AUD_RANGES: [string, string, number][] = [['1h', 'Last hour', 36e5], ['24h', 'Last 24 hours', 864e5], ['7d', 'Last 7 days', 7 * 864e5], ['30d', 'Last 30 days', 30 * 864e5], ['90d', 'Last 90 days', 90 * 864e5], ['custom', 'Custom…', 0]];
export function auditQuery(p: URLSearchParams, now = Date.now()): AuditQuery {
  const query: AuditQuery = {};
  for (const [k, a] of AUD_KEYS) {
    const v = (p.get(k) || '').split(',').filter(Boolean);
    if (v.length) (query as Record<string, unknown>)[a] = v;
  }
  const range = p.get('range') || '';
  const R = AUD_RANGES.find((r) => r[0] === range);
  if (R?.[2]) query.since = new Date(now - R[2]).toISOString();
  if (range === 'custom') {
    const iso = (s: string | null) => (s ? new Date(s.length === 16 ? s + 'Z' : s).toISOString() : undefined);
    query.since = iso(p.get('from'));
    query.until = iso(p.get('to'));
  }
  const s = (p.get('q') || '').trim();
  if (s) query.match = s;
  return query;
}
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
// An entity's Audit log section shows its newest five events and draws its newest object's chain from this many.
// ponytail: one window for the chain; a section whose object has more events says the chain's oldest are outside the view
export const AUD_CHAIN = 50;
export const readAuditWide = (query: AuditQuery) => readAudit(query, undefined, AUD_WIDE);
export const verifyAudit = (e: AuditEvent) => api.auditVerify({ registry: e.registry, repository: e.repository, digest: e.digest, verdict: e.verdict });
export const exportAudit = (query: AuditQuery, format: 'ndjson' | 'csv') => api.auditExport(query, format);

// The Cost lens: actual spend by one dimension (fleet-cost), one figure per currency, never summed across currencies.
export type Cost = S['Fleet.CostResult'];
export const COST_BY: [mock: string, api: 'owner' | 'service' | 'offering' | 'environment'][] = [['team', 'owner'], ['service', 'service'], ['offering', 'offering'], ['environment', 'environment']];
// the window the address asks (7, 30 or 90 days, 90 by default as Metrics), as fleet-cost names it
export const costWindow = (w: string | null) => (['7', '30', '90'].includes(w || '') ? w : '90') + 'd' as '7d' | '30d' | '90d';
// the grouping the address asks; with none, by service when the scope covers one team and by team otherwise (the mockup's)
export const costBy = (by: string | null, teams: number) => COST_BY.find(([m]) => m === by) ?? COST_BY[teams === 1 ? 1 : 0];
export const readCost = (by: (typeof COST_BY)[number][1], window: '7d' | '30d' | '90d') => cached(`cost:${by}:${window}`, () => api.fleetCost({ by, window, limit: 100 }));

// Data sources: the snapshot's sources and detected providers (fleet-providers, whose meta lists every source with its
// status, as fleet-status does), the host's source switches (get-sources) and the member clusters (get-fleet-clusters;
// null when this host reads no joins).
export type Providers = S['Fleet.ProvidersResult'];
export type SourceState = S['Fleet.SourceState'];
export type ClusterList = S['Delivery.ClusterJoinList'];
export const readSources = () =>
  cached('sources', async () => {
    // ponytail: an advisory id no scan carries reads every revision's evidence state (scanned or why unknown) in one summary
    const [providers, sources, clusters, caps, evidence] = await Promise.all([api.fleetProviders(), api.sources(), api.fleetClusters(), api.capabilities(), api.fleetAffected('CVE-0000-0000', 1).then((a) => a.summary, () => null)]);
    return { providers, sources: sources.sources ?? [], clusters, caps, evidence };
  });
export const readClusterInstall = (from: 'argocd' | 'flux') => cached(`cluster-install:${from}`, () => api.fleetClusterInstall(from));
