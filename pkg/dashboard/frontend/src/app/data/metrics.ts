// The metric registry (round 3 W09, RC13): one name and one unit per metric, the same set of run records per window and
// scope everywhere. The Metrics page's tiles and charts, each drill (#/metrics/runs?metric=) and the per-view Metrics
// section (kit/Metrics) name a metric only through here, so "Time to prod" and "lead time" can never name one figure
// twice. The server's MetricNames (pkg/runrecord/stats) is the same list; its TestEveryMetricTileEqualsItsDrill holds every
// metric x window x scope to tile == drill length, and metrics.test.ts holds this list to the server's.
import type { Metric } from './api/ops.ts';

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
