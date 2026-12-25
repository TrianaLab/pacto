// The metric registry (round 3 W09, RC13; round 11 R10-02 merged data/ax/metrics.ts in, so one module holds every metric's
// name, window, scope, figure, drill and records header): one name and one unit per metric, the same set of run records per window and
// scope everywhere. The Metrics page's tiles and charts, each drill (#/metrics/runs?metric=) and the per-view Metrics
// section (kit/Metrics) name a metric only through here, so "Time to prod" and "lead time" can never name one figure
// twice. The server's MetricNames (pkg/runrecord/stats) is the same list; its TestEveryMetricTileEqualsItsDrill holds every
// metric x window x scope to tile == drill length, and metrics.test.ts holds this list to the server's.
import { api } from '../../lib/api.ts';
import { cached } from './core.ts';
import { metricFact, factDef } from './facts.registry.ts';
import { fmt, plural } from '../kit/kit.ts';
import { gateWords } from './verdict.ts';
import { hoursOf, hoursText } from '../../lib/format.ts';
import type { Metric, Window } from './api/ops.ts';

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
// box: a data store's configuration (its data box), whose own backup runs its figures count (R11-02)
// scope: the Showing scope the Metrics page reads (a page's own section reads its object, whoever's team it is)
export type Obj = { service?: string; env?: string; services?: string[] | null; team?: string; domain?: string; cluster?: string; kind?: '' | 'data'; box?: string; scope?: { scope?: 'me' | 'teams' | 'fleet'; teams?: string } };
// envs: the environments the server resolved the figure over (its chain end), the ones its chip names
export type Figure = { metric: NonNullable<Metric>; n: number | null; label: string; href: string; envs: string[] };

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

// R11-02 (RC13): the delivery figures of an object with no one environment read the chain end, the one environment set
// the server resolves for get-stats' lead-time chart too (group=chain-end), so a page's section, the Metrics page and
// their drills count one set of promotions with one denominator, and say which environments
export const DELIVERY: readonly NonNullable<Metric>[] = ['promotions', 'leadTime', 'changeFailures'];
// the object's own filters as the records read takes them; a data store's figures are its service's, in every environment
const filters = (o: Obj, m?: NonNullable<Metric>) => ({ service: o.service || undefined, services: o.services?.length ? o.services.join(',') : undefined, environment: o.kind === 'data' ? undefined : o.env || undefined, configuration: o.kind === 'data' && o.box ? o.box : undefined, group: m && DELIVERY.includes(m) && !o.env && o.kind !== 'data' ? 'chain-end' : undefined });

// drillHref: the run records one figure opens, with the same window and object, so the drill's total is the figure
export function drillHref(m: NonNullable<Metric>, o: Obj, w = '90') {
  const f = filters(o, m);
  // a team's figure keeps its team as the drill's Showing, so the records are the scope read the figure counted
  const q = new URLSearchParams({ metric: m, window: w, show: o.scope?.teams || 'all' });
  if (f.service) q.set('svc', f.service);
  if (f.services) q.set('svcs', f.services);
  if (f.environment) q.set('env', f.environment);
  if (f.configuration) q.set('box', f.configuration);
  if (f.group) q.set('group', f.group);
  return `#/metrics/runs?${q}`;
}

// figureOf: one metric of one object over window w, from the very read its drill makes (the records behind the metric, for
// the same window and object), so the tile and the drill's header are one figure by construction (R7-03, RC13): a count is
// the records' total, lead time is the median of the promotions those records list (never the record count, which adds
// each publish record) and is null with no joined promotion, which the section says. A read that fails is null: Unknown,
// never 0.
// factSeconds: a served duration fact's figure (its value, in hours) in seconds; null when it has none
export const factSeconds = (f: { known: boolean; value?: number | null } | null | undefined): number | null => (f?.known && f.value != null ? Math.round(f.value * 3600) : null);
type Answer = Awaited<ReturnType<typeof api.statsRecords>>;
// answerOf: the records read behind a figure (null when it fails), the drill's own read
const answerOf = (m: NonNullable<Metric>, o: Obj, w = '90'): Promise<Answer | null> => {
  const window = WINDOW_OF[w] ?? '90d';
  const f = { ...filters(o, m), ...(o.scope ?? {}) };
  return cached(`axfig:${m}:${window}:${JSON.stringify(f)}`, () => api.statsRecords({ window, metric: m, ...f, limit: 1 })).catch(() => null);
};
const valueOf = (m: NonNullable<Metric>, r: Answer | null): number | null => (!r ? null : METRIC[m].duration ? r.leadTime?.p50Seconds ?? null : r.total ?? 0);
export async function figureOf(m: NonNullable<Metric>, o: Obj, w = '90'): Promise<number | null> {
  // (R11-02) a data box's figures count its own box's runs, a scope only the records read takes (configuration): that read
  // answers them, the one its drill makes
  if (o.box) return valueOf(m, await answerOf(m, o, w));
  const window = WINDOW_OF[w] ?? '90d';
  const key = metricFact(m);
  if (!key) return null;
  // (R12, lane facts, RC13) every figure is the served metric (GET /api/facts, the one Go function per metric `pacto fleet
  // facts` and pacto_fleet_facts answer too) over the object's scope: its service and environment, or its team, domain or
  // cluster, and the window (month included); a read that fails or does not know is null, Unknown, never 0
  const sc = Object.fromEntries(Object.entries({ service: o.service, env: o.kind === 'data' ? '' : o.env, team: o.team, domain: o.domain, cluster: o.cluster }).filter(([, v]) => v)) as { service?: string; env?: string; team?: string; domain?: string; cluster?: string };
  const a = await cached(`axfact:${m}:${window}:${JSON.stringify(sc)}`, () => api.facts({ keys: key, window: window as '7d' | '30d' | '90d' | 'month', ...sc, rows: 0 })).catch(() => null);
  const x = a?.facts?.[0];
  if (!x?.known) return null;
  return METRIC[m].duration ? factSeconds(x) : x.total;
}

// figuresOf: every figure that fits the object, each with its label, the drill it opens and the environments it counts
export const figuresOf = (o: Obj, w = '90'): Promise<Figure[]> =>
  Promise.all(FIGS[kindOf(o)].map(async (metric) => { const n = await figureOf(metric, o, w), envs = o.box ? (await answerOf(metric, o, w))?.environments ?? [] : []; return { metric, n, label: figureLabel(metric, n), href: drillHref(metric, o, w), envs }; }));

// the chips a figure and its records carry: the window and the object, so a figure never reads as the fleet's
// R11-02 (RC13): the environment is always named, so a page's strip (every environment) and Metrics' tiles (the chain-end
// environments they name) never read as two counts of one thing; envs: the environments a drill keeps, when it keeps some
export function chipsOf(o: Obj, w = '90', label = '', envs: readonly string[] = []): string[] {
  const c = [windowSaid(w)];
  if (o.service) c.push(o.service);
  else if (label) c.push(label);
  else if (o.services?.length) c.push(plural(o.services.length, 'service'));
  if (o.box) c.push(`data box ${o.box}`);
  if (o.kind !== 'data') c.push(o.env || (envs.length ? envs.join(' and ') : 'every environment'));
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

// hours as every lead time rounds them: one decimal under 10
export { hoursOf };
export const figureShown = (m: NonNullable<Metric>, n: number | null) => (n == null ? 'Unknown' : METRIC[m].duration ? hoursText(n) : fmt(n));

// A run record as its row reads it (R6-06, R7-03): an operation reads the gates the promoter recorded on it (the approval
// among them), so a promote that passed Approval says so; a rollback or a restart runs no gate, said as such; a promote
// with none recorded says that, never "a promote is not gated". A rollback that succeeded counts as a change failure only
// when it undid no failed promote (the server's one count), and the row says why; each row opens its own Audit record.
type Run = { type?: string; kind?: string; outcome?: string; service?: string; environment?: string; recordedAt?: string; id?: string; newRevision?: string; gates?: { gate: string; result: string }[] | null; heldFor?: string };
// runEnvWord (R11-02, RC13): the environment a run ran in, so a row and its drawer say where the figure's run counted: an
// operation names its environment (or says it recorded none); a CI check (diff, impact, publish) runs before any
export const runEnvWord = (r: Run) => r.environment || (r.kind === 'operation' ? 'not recorded' : `none: a CI record${r.kind ? ` (${r.kind})` : ''} runs before any environment`);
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

// ── The delivered figures (round 1 U14, round 3 W09, R11-02): the server counts them (get-stats delivery, the records read) ──
// rateSaid: a rate in words; a non-zero rate never reads 0% (4 of 8,878 is "under 1%"), no promotion reads null
export const rateSaid = (c: { rate: number | null; bad: number }): string | null => (c.rate == null ? null : c.bad && c.rate === 0 ? 'under 1%' : `${c.rate}%`);
// bucketUnit: the unit one chart bucket covers, the axis's own ("per day" under daily buckets, never "per week")
export const bucketUnit = (B: readonly { days: number }[] | null | undefined): 'week' | 'day' => ((B ?? []).some((b) => b.days >= 7) ? 'week' : 'day');
