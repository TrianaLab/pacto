// The metric registry (round 3 W09, RC13; round 11 R10-02 merged data/ax/metrics.ts in, so one module holds every metric's
// name, window, scope, figure, drill and records header): one name and one unit per metric, the same set of run records per window and
// scope everywhere. The Metrics page's tiles and charts, each drill (#/metrics/runs?metric=) and the per-view Metrics
// section (kit/Metrics) name a metric only through here, so "Time to prod" and "lead time" can never name one figure
// twice. The server's MetricNames (pkg/runrecord/stats) is the same list; its TestEveryMetricTileEqualsItsDrill holds every
// metric x window x scope to tile == drill length, and metrics.test.ts holds this list to the server's.
import { api } from '../../lib/api.ts';
import { cached } from './core.ts';
import { fmt, plural } from '../kit/kit.ts';
import { gateWords } from './verdict.ts';
import { hoursOf, hoursText } from '../../lib/format.ts';
import type { Metric, Window } from './api/ops.ts';
import { matchOfCoverage } from '../../lib/fleetHeadline.ts';

export type MetricDef = { name: string; unit: string; many?: string; duration?: boolean };
export const METRIC: Record<NonNullable<Metric>, MetricDef> = {
  breaking: { name: 'breaking changes caught', unit: 'breaking change' },
  protected: { name: 'consumers protected', unit: 'consumer' },
  changes: { name: 'changes checked', unit: 'change' },
  clear: { name: 'changes cleared', unit: 'change' },
  blocked: { name: 'stopped at the gate', unit: 'change' },
  unverified: { name: 'changes not verified', unit: 'change' },
  held: { name: 'waited on a person', unit: 'promotion' },
  failed: { name: 'failed promotions', unit: 'promotion' },
  rolledBack: { name: 'rollbacks', unit: 'rollback' },
  verificationFailed: { name: 'failed verification', unit: 'promotion' },
  changeFailures: { name: 'change failures', unit: 'change failure' },
  promotions: { name: 'promotions', unit: 'promotion' },
  leadTime: { name: 'lead time', unit: 'hour', duration: true },
  coverage: { name: 'coverage', unit: 'service' },
  backups: { name: 'backups', unit: 'backup' },
};
// the label a tile or a strip shows: the metric's one name ('typical lead time' is its median)
export const metricLabel = (m: NonNullable<Metric>, typical = false) => (METRIC[m].duration && typical ? `typical ${METRIC[m].name}` : METRIC[m].name);
// R5-39: the label beside a count agrees with it: 1 promotion, 1 change checked, never "1 promotions"
export const metricSaid = (m: NonNullable<Metric>, n: number | null | undefined, typical = false) => { const l = metricLabel(m, typical); return n === 1 ? l.replace(`${METRIC[m].unit}s`, METRIC[m].unit) : l; };

// ── One windowed, scoped figure per metric and object (round 6 R6-06, RC13; moved from data/ax/metrics.ts in round 11). The
// per-view Metrics section (kit/Metrics), the run records page's header (views/ops/ViewRuns) and each drill read an object's
// figure only through here, so the tile, its label and the records it opens are one count of one set: the object's own run
// records for the chosen window, with a known zero said as 0 and a figure Pacto could not read said Unknown. ──
export type ObjKind = 'service' | 'env' | 'group' | 'data';
export type Obj = { service?: string; env?: string; services?: string[] | null; kind?: '' | 'data' };
export type Figure = { metric: NonNullable<Metric>; n: number | null; label: string; href: string };

// the figures that fit each object kind: a data store's are its backups and its service's changes (no gate or delivery
// figure; R7-03: it read "0 changes checked" with no backup figure), a
// group has no one lead time
export const FIGS: Record<ObjKind, NonNullable<Metric>[]> = {
  service: ['promotions', 'leadTime', 'changes', 'blocked', 'changeFailures'],
  env: ['promotions', 'leadTime', 'held', 'changeFailures'],
  group: ['promotions', 'changes', 'changeFailures'],
  data: ['backups', 'changes'],
};
export const kindOf = (o: Obj): ObjKind => (o.kind === 'data' ? 'data' : o.env ? 'env' : o.service ? 'service' : 'group');

// the windows a figure is read over, as the address's ?window= names them, in words
export const WINDOW_OF: Record<string, Window> = { '7': '7d', '30': '30d', '90': '90d', month: 'month' };
export const windowSaid = (w: string) => (w === 'month' ? 'this month' : `last ${w} days`);

// DEPLOY_FREQUENCY: the name the promotions figure is known by, said beside it (DORA's deploy frequency)
export const DEPLOY_FREQUENCY = 'deploy frequency';
export const figureLabel = (m: NonNullable<Metric>, n: number | null) => (n == null ? metricLabel(m, true) : metricSaid(m, n, true)) + (m === 'promotions' ? ` (${DEPLOY_FREQUENCY})` : '');

// the object's own filters as the records read takes them; a data store's figures are its service's, in every environment
const filters = (o: Obj) => ({ service: o.service || undefined, services: o.services?.length ? o.services.join(',') : undefined, environment: o.kind === 'data' ? undefined : o.env || undefined });

// drillHref: the run records one figure opens, with the same window and object, so the drill's total is the figure
export function drillHref(m: NonNullable<Metric>, o: Obj, w = '90') {
  const f = filters(o);
  const q = new URLSearchParams({ metric: m, window: w, show: 'all' });
  if (f.service) q.set('svc', f.service);
  if (f.services) q.set('svcs', f.services);
  if (f.environment) q.set('env', f.environment);
  return `#/metrics/runs?${q}`;
}

// figureOf: one metric of one object over window w, from the very read its drill makes (the records behind the metric, for
// the same window and object), so the tile and the drill's header are one figure by construction (R7-03, RC13): a count is
// the records' total, lead time is the median of the promotions those records list (never the record count, which adds
// each publish record) and is null with no joined promotion, which the section says. A read that fails is null: Unknown,
// never 0.
export async function figureOf(m: NonNullable<Metric>, o: Obj, w = '90'): Promise<number | null> {
  const window = WINDOW_OF[w] ?? '90d';
  const f = filters(o);
  const r = await cached(`axfig:${m}:${window}:${JSON.stringify(f)}`, () => api.statsRecords({ window, metric: m, ...f, limit: 1 })).catch(() => null);
  if (!r) return null;
  return METRIC[m].duration ? r.leadTime?.p50Seconds ?? null : r.total ?? 0;
}

// figuresOf: every figure that fits the object, each with its label and the drill it opens
export const figuresOf = (o: Obj, w = '90'): Promise<Figure[]> =>
  Promise.all(FIGS[kindOf(o)].map(async (metric) => { const n = await figureOf(metric, o, w); return { metric, n, label: figureLabel(metric, n), href: drillHref(metric, o, w) }; }));

// the chips a figure and its records carry: the window and the object, so a figure never reads as the fleet's
export function chipsOf(o: Obj, w = '90', label = ''): string[] {
  const c = [windowSaid(w)];
  if (o.service) c.push(o.service);
  else if (label) c.push(label);
  else if (o.services?.length) c.push(plural(o.services.length, 'service'));
  if (o.env && o.kind !== 'data') c.push(o.env);
  return c;
}

// recordsHeader: the one sentence above the run records of a figure, the same figure the tile says ("4 promotions
// (deploy frequency), last 90 days, payments-api in prod"). A duration says its value over the promotions it is taken over
// ("3.7 h typical lead time over 211 promotions"), never the record count as the figure (R7-03).
export type LeadFigure = { p50Seconds?: number | null; joined?: number } | null | undefined;
export function recordsHeader(m: NonNullable<Metric>, total: number, chips: string[], lead?: LeadFigure) {
  if (!METRIC[m].duration) return `${total} ${figureLabel(m, total)}, ${chips.join(', ')}`;
  const n = lead?.joined ?? 0;
  return `${lead?.p50Seconds == null ? 'Unknown' : hoursText(lead.p50Seconds)} ${metricLabel(m, true)} over ${plural(n, 'promotion')}, ${chips.join(', ')}`;
}

// leadGroupEnvs (R9-02, RC13, fact metric.leadTime): the environments a lead-time group pools (the chain end, or every
// environment when none is one), the very set its drill reads (?envs=), so the tile and the records it opens are one figure
export function leadGroupEnvs(envs: readonly { environment: string; chainEnd?: boolean }[] | null | undefined, key: string): string[] {
  const all = envs ?? [];
  return (key === 'chain-end' ? all.filter((e) => e.chainEnd) : all).map((e) => e.environment);
}
// hours as every lead time rounds them: one decimal under 10
export { hoursOf };
export const figureShown = (m: NonNullable<Metric>, n: number | null) => (n == null ? 'Unknown' : METRIC[m].duration ? hoursText(n) : fmt(n));

// A run record as its row reads it (R6-06, R7-03): an operation reads the gates the promoter recorded on it (the approval
// among them), so a promote that passed Approval says so; a rollback or a restart runs no gate, said as such; a promote
// with none recorded says that, never "a promote is not gated". A rollback that succeeded counts as a change failure only
// when it undid no failed promote (the server's one count), and the row says why; each row opens its own Audit record.
type Run = { type?: string; kind?: string; outcome?: string; service?: string; recordedAt?: string; id?: string; newRevision?: string; gates?: { gate: string; result: string }[] | null; heldFor?: string };
export function runGateWord(r: Run): string {
  const g = r.gates ?? [];
  if (g.length) {
    const by = (res: string) => g.filter((x) => x.result === res).map((x) => gateWords(x.gate)); // R7-26: gate ids in words
    const parts = [['passed', by('Pass')], ['failed', by('Fail')], ['unknown', by('Unknown')]].filter(([, n]) => n.length).map(([w, n]) => `${(n as string[]).join(', ')} ${w}`);
    return parts.join(' · ');
  }
  const t = r.type || r.kind || 'run';
  return t === 'promote' ? 'no gate result recorded' : `no gate: a ${t} is not gated`;
}
export function runOutcomeWord(r: Run, metric = '') {
  const o = r.outcome || 'outcome unknown';
  const rollback = /rollback/i.test(r.type || r.kind || '');
  if (rollback && (metric === 'changeFailures' || metric === 'rolledBack')) return `${o}: a rollback undoes a change that failed, so it counts as a change failure`;
  return o;
}
// the value a drill row adds to its figure (R7-03): behind lead time, the promotion's own lead time
export const runValueWord = (row: { leadSeconds?: number | null }, m: string) => (m === 'leadTime' && row.leadSeconds != null ? `lead time ${hoursText(row.leadSeconds)}` : '');
export function runAuditHref(r: Run) {
  const t = r.recordedAt ? Date.parse(r.recordedAt) : NaN;
  const q = new URLSearchParams({ obj: r.service || '', show: 'all' });
  // From and To read on the reader's clock, as the Audit log's fields do (U39)
  const local = (ms: number) => new Date(ms - new Date(ms).getTimezoneOffset() * 6e4).toISOString().slice(0, 16);
  if (!Number.isNaN(t)) { q.set('range', 'custom'); q.set('from', local(t - 6e4)); q.set('to', local(t + 6e4)); }
  if (r.newRevision) q.set('q', r.newRevision);
  return `#/audit?${q}`;
}

// ── The delivered figures (round 1 U14, round 3 W09; moved here from views/ops/ops.ts in round 11, R10-02) ──
// The change failure rate over a window (unified audit round 1, U14, RC13): promotions that failed or were rolled back, of
// the promotions in the window, summed over every environment; rate null when the window holds no promotion, so the
// figure reads "no data in this window", never 0% or a figure from outside it.
type Ratio = { count: number; of: number };
// R7-03 (RC13): the change failures are the server's one count (stats changeFailures: a failed promote and the rollback
// that undid it are one failure), the same set its drill lists; never failed + rolled back summed here, which counted
// one incident twice
export function changeFailure(envs: readonly { failed?: Ratio; changeFailures?: Ratio }[] | null | undefined): { rate: number | null; bad: number; of: number } {
  const of = (envs ?? []).reduce((n, e) => n + (e.failed?.of ?? 0), 0), bad = (envs ?? []).reduce((n, e) => n + (e.changeFailures?.count ?? 0), 0);
  return { rate: of ? Math.round((100 * bad) / of) : null, bad, of };
}
export type Delivered = { promotions: number | null; cfr: ReturnType<typeof changeFailure>; ttp: number | null };
// (R10-02, RC13) envs: the environments the lead time is taken over (leadGroupEnvs: the chain end, or every environment),
// so the promotions, the change failure rate and the lead time count one environment set, and each drill passes it on
export function deliveredOf(totals: { environments?: readonly { environment?: string; failed?: Ratio; changeFailures?: Ratio }[] | null } | null | undefined, ttpP50: number | null | undefined, envs?: readonly string[] | null): Delivered {
  if (!totals) return { promotions: null, cfr: { rate: null, bad: 0, of: 0 }, ttp: ttpP50 ?? null };
  const cfr = changeFailure(envs?.length ? (totals.environments ?? []).filter((e) => envs.includes(e.environment ?? '')) : totals.environments);
  return { promotions: cfr.of, cfr, ttp: cfr.of ? ttpP50 ?? null : null };
}
// rateSaid: a rate in words; a non-zero rate never reads 0% (4 of 8,878 is "under 1%"), no promotion reads null
export const rateSaid = (c: { rate: number | null; bad: number }): string | null => (c.rate == null ? null : c.bad && c.rate === 0 ? 'under 1%' : `${c.rate}%`);
// bucketUnit: the unit one chart bucket covers, the axis's own ("per day" under daily buckets, never "per week")
export const bucketUnit = (B: readonly { days: number }[] | null | undefined): 'week' | 'day' => ((B ?? []).some((b) => b.days >= 7) ? 'week' : 'day');

// ── The coverage trend (R11-02, RC13): match and completeness per bucket, from the run records' coverage only. The Metrics
// page's "Is the fleet getting easier to check?" chart and each Home figure's "Over time" read this one selector, so a chart
// is never drawn where the figure's block says no record carries it (the page once added the snapshot as the last point). ──
type CovBucket = { coverage?: { match?: Parameters<typeof matchOfCoverage>[0]; contracts?: { judged?: number; fullyDescribed?: number } | null } | null };
// completeness is the share of judged services fully described, so the percent agrees with the fraction beside it
export const completePercent = (c?: { judged?: number; fullyDescribed?: number } | null) => (c?.judged ? Math.round((100 * (c.fullyDescribed ?? 0)) / c.judged) : null);
export function coverageTrend(B: readonly CovBucket[] | null | undefined): { match: (number | null)[]; complete: (number | null)[]; known: boolean } {
  const match = (B ?? []).map((b) => matchOfCoverage(b.coverage?.match)?.percent ?? null), complete = (B ?? []).map((b) => completePercent(b.coverage?.contracts));
  return { match, complete, known: [...match, ...complete].some((x) => x != null) };
}
