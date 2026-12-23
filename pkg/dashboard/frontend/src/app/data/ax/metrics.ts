// One windowed, scoped figure per metric and object (unified audit round 6, R6-06, RC13, lane ax). The per-view Metrics
// section (kit/Metrics), the run records page's header (views/ops/ViewRuns) and each drill read an object's figure only
// through here, so the tile, its label and the records it opens are one count of one set: the object's own run records
// for the chosen window, whoever's team it is (the object names its scope, never the address's Showing), with a known
// zero said as 0 and a figure Pacto could not read said Unknown. The names come from the one metric registry
// (data/metrics.ts); promotions are the deploy frequency.
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { fmt, plural } from '../../kit/kit.ts';
import { METRIC, metricLabel, metricSaid } from '../metrics.ts';
import type { Metric, Window } from '../api/ops.ts';

export type ObjKind = 'service' | 'env' | 'group' | 'data';
export type Obj = { service?: string; env?: string; services?: string[] | null; kind?: '' | 'data' };
export type Figure = { metric: NonNullable<Metric>; n: number | null; label: string; href: string };

// the figures that fit each object kind: a data store's are its service's changes only (no gate or delivery figure), a
// group has no one lead time
export const FIGS: Record<ObjKind, NonNullable<Metric>[]> = {
  service: ['promotions', 'leadTime', 'changes', 'blocked', 'changeFailures'],
  env: ['promotions', 'leadTime', 'held', 'changeFailures'],
  group: ['promotions', 'changes', 'changeFailures'],
  data: ['changes'],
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

// figureOf: one metric of one object over window w. Counts read the records' total (the drill's own read); lead time
// reads the object's stats over the whole fleet (never the Showing scope, which hid another team's service) and is null
// with no promotion, which the section says. A read that fails is null: Unknown, never 0.
export async function figureOf(m: NonNullable<Metric>, o: Obj, w = '90'): Promise<number | null> {
  const window = WINDOW_OF[w] ?? '90d';
  const f = filters(o);
  if (m === 'leadTime') {
    if (!f.service) return null;
    const st = await cached(`axstats:${window}:${f.service}`, () => api.stats({ window, service: f.service })).catch(() => null);
    if (!st) return null;
    const g = f.environment ? st.totals?.environments?.find((e) => e.environment === f.environment)?.leadTime : ((st.leadTimeGroups ?? []).find((x) => x.key === 'chain-end') ?? (st.leadTimeGroups ?? []).find((x) => x.key === 'all'))?.leadTime;
    return g?.p50Seconds ?? null;
  }
  const r = await cached(`axfig:${m}:${window}:${JSON.stringify(f)}`, () => api.statsRecords({ window, metric: m, ...f, limit: 1 })).catch(() => null);
  return r ? r.total ?? 0 : null;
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

// recordsHeader: the one sentence above the run records of a figure, the same count the tile says ("4 promotions
// (deploy frequency), last 90 days, payments-api in prod")
export const recordsHeader = (m: NonNullable<Metric>, total: number, chips: string[]) => `${total} ${figureLabel(m, total)}, ${chips.join(', ')}`;

// hours as every lead time rounds them: one decimal under 10
export const hoursOf = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };
export const figureShown = (m: NonNullable<Metric>, n: number | null) => (n == null ? 'Unknown' : METRIC[m].duration ? `${hoursOf(n)} h` : fmt(n));

// A run record as its row reads it (R6-06): a rollback or a restart runs no gate, said as such, never "no gate verdict:
// rollback"; a rollback that succeeded still counts as a change failure, and the row says why; each row opens its own
// Audit record (the service's log around the time it was recorded, the record in view).
type Run = { type?: string; kind?: string; outcome?: string; service?: string; recordedAt?: string; id?: string; newRevision?: string };
export const runGateWord = (r: Run) => `no gate: a ${r.type || r.kind || 'run'} is not gated`;
export function runOutcomeWord(r: Run, metric = '') {
  const o = r.outcome || 'outcome unknown';
  const rollback = /rollback/i.test(r.type || r.kind || '');
  if (rollback && (metric === 'changeFailures' || metric === 'rolledBack')) return `${o}: a rollback undoes a change that failed, so it counts as a change failure`;
  return o;
}
export function runAuditHref(r: Run) {
  const t = r.recordedAt ? Date.parse(r.recordedAt) : NaN;
  const q = new URLSearchParams({ obj: r.service || '', show: 'all' });
  // From and To read on the reader's clock, as the Audit log's fields do (U39)
  const local = (ms: number) => new Date(ms - new Date(ms).getTimezoneOffset() * 6e4).toISOString().slice(0, 16);
  if (!Number.isNaN(t)) { q.set('range', 'custom'); q.set('from', local(t - 6e4)); q.set('to', local(t + 6e4)); }
  if (r.newRevision) q.set('q', r.newRevision);
  return `#/audit?${q}`;
}
