// The metric registry (round 3 W09, RC13; round 11 R10-02 merged data/ax/metrics.ts in, so one module holds every metric's
// name, window, scope, figure, drill and records header): one name and one unit per metric, the same set of run records per window and
// scope everywhere. The Metrics page's tiles and charts, each drill (#/metrics/runs?metric=) and the per-view Metrics
// section (kit/Metrics) name a metric only through here, so "Time to prod" and "lead time" can never name one figure
// twice. The server's MetricNames (pkg/runrecord/stats) is the same list; its TestEveryMetricTileEqualsItsDrill holds every
// metric x window x scope to tile == drill length, and metrics.test.ts holds this list to the server's.
import { factNow, type Fact, type FactScope as FactAt } from './fact.svelte.ts';
import { metricFact } from './facts.registry.ts';
import { fmt, plural } from '../kit/kit.ts';
import { gateWords } from './verdict.ts';
import { hoursOf, hoursText } from '../../lib/format.ts';
import type { Metric, Window } from './api/ops.ts';
import { api } from '../../lib/api.ts';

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

// R12-03 (RC13): a section's figure is the served metric over the object's own scope (figureOf: every environment when the
// object names none), and its drill keeps exactly that scope: no environment group is added, so a drill never narrows to prod
// the object's own filters as the records read takes them; a data store's figures are its own box's, in every environment
const filters = (o: Obj) => ({ service: o.service || undefined, services: o.services?.length ? o.services.join(',') : undefined, environment: o.kind === 'data' ? undefined : o.env || undefined, configuration: o.kind === 'data' && o.box ? o.box : undefined });

// drillHref: the run records one figure opens, with the same window and object, so the drill's total is the figure
export function drillHref(m: NonNullable<Metric>, o: Obj, w = '90') {
  const f = filters(o);
  // a team's figure keeps its team as the drill's Showing, so the records are the scope read the figure counted
  const q = new URLSearchParams({ metric: m, window: w, show: o.scope?.teams || 'all' });
  if (f.service) q.set('svc', f.service);
  if (f.services) q.set('svcs', f.services);
  // a domain's or a cluster's figure keeps its scope: the drill reads the records of the services in it, as the figure does
  if (o.domain) q.set('dom', o.domain);
  if (o.cluster) q.set('clu', o.cluster);
  if (f.environment) q.set('env', f.environment);
  if (f.configuration) q.set('box', f.configuration);
  return `#/metrics/runs?${q}`;
}

// figureOf: one metric of one object over window w, from the very read its drill makes (the records behind the metric, for
// the same window and object), so the tile and the drill's header are one figure by construction (R7-03, RC13): a count is
// the records' total, lead time is the median of the promotions those records list (never the record count, which adds
// each publish record) and is null with no joined promotion, which the section says. A read that fails is null: Unknown,
// never 0.
// factSeconds: a served duration fact's figure (its value, in hours) in seconds; null when it has none
export const factSeconds = (f: Fact): number | null => (f.state === 'known' && f.value != null ? Math.round(f.value * 3600) : null);
export async function figureOf(m: NonNullable<Metric>, o: Obj, w = '90'): Promise<number | null> {
  const window = WINDOW_OF[w] ?? '90d';
  // R14-04 (RC13): a group named by its services and by no team (an offering's consumers, a cluster's or a domain's
  // services) has no served scope of its own: its figure is the very read its drill makes (the records of those services),
  // so the tile is the drill's total by construction (postgresql's figure read the fleet's 577 over a drill of 382). A read
  // that fails, or that read no record at all, is Unknown, never 0.
  if (o.services?.length && !o.team && !o.domain && !o.cluster && !o.service) {
    const r = await api.statsRecords({ window, metric: m, services: o.services.join(','), offset: 0, limit: 1 }).catch(() => null);
    if (!r || !r.recordsRead) return null;
    return METRIC[m].duration ? (r.leadTime?.p50Seconds ?? null) : r.total;
  }
  const key = metricFact(m);
  if (!key) return null;
  // (R12, lane facts, RC13) every figure is the served metric (GET /api/facts, the one Go function per metric `pacto fleet
  // facts` and pacto_fleet_facts answer too) over the object's scope: its service and environment, its data box
  // (configuration, R11-02: the box's own backup runs), or its team, domain or cluster, and the window (month included),
  // read through the facts client (fact.svelte.ts); a read that fails or does not know is null, Unknown, never 0
  const sc = Object.fromEntries(Object.entries({ service: o.service, env: o.kind === 'data' ? '' : o.env, configuration: o.kind === 'data' ? o.box : '', team: o.team, domain: o.domain, cluster: o.cluster }).filter(([, v]) => v));
  const x = await factNow(key, { ...sc, window: window as FactAt['window'] });
  if (x.state !== 'known') return null;
  return METRIC[m].duration ? factSeconds(x) : x.total;
}

// figuresOf: every figure that fits the object, each with its label, the drill it opens and the environments it counts
// (a fact names the one environment it was taken over; none is every environment)
export const figuresOf = (o: Obj, w = '90'): Promise<Figure[]> =>
  Promise.all(FIGS[kindOf(o)].map(async (metric) => { const n = await figureOf(metric, o, w); return { metric, n, label: figureLabel(metric, n), href: drillHref(metric, o, w), envs: [] }; }));

// the chips a figure and its records carry: the window and the object, so a figure never reads as the fleet's
// R11-02 (RC13): the environment is always named, so a page's strip (every environment) and Metrics' tiles (the chain-end
// environments they name) never read as two counts of one thing; envs: the environments a drill keeps, when it keeps some
export function chipsOf(o: Obj, w = '90', label = '', envs: readonly string[] = []): string[] {
  const c = [windowSaid(w)];
  if (o.service) c.push(o.service);
  else if (label) c.push(label);
  // the services a scope names, by name (never a client count of them: the figure's own scope is the server's)
  else if (o.services?.length) c.push(`${o.services.slice(0, 3).join(', ')}${o.services.length > 3 ? ' and more' : ''}`);
  else if (o.domain) c.push(`domain ${o.domain}`);
  else if (o.cluster) c.push('one cluster');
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
  // R12-03: "over N" carries its reason: the promotions a lead time is taken over are those that joined a publish record,
  // and the records listed beside them are those publish records
  return `${lead?.p50Seconds == null ? 'Unknown' : hoursText(lead.p50Seconds)} ${metricLabel(m, true)} over ${plural(n, 'promotion')} that joined a publish record${total > n ? ` (the other ${total - n} listed are their publish records)` : ''}, ${chips.join(', ')}`;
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
// R14-12 (RC33): a run opens its own record by its id (the operation's uid every decision record of it names, io.pacto.run),
// never the events around its time: a failed run opened the promotion a minute away, "promoted, verified"
export const runAuditHref = (r: Run) => `#/audit?${new URLSearchParams({ q: r.id || '', show: 'all' })}`;

// ── The delivered figures (round 1 U14, round 3 W09, R11-02): the server counts them (get-stats delivery, the records read) ──
// rateSaid: a rate in words; a non-zero rate never reads 0% (4 of 8,878 is "under 1%"), no promotion reads null
export const rateSaid = (c: { rate: number | null; bad: number }): string | null => (c.rate == null ? null : c.bad && c.rate === 0 ? 'under 1%' : `${c.rate}%`);
// bucketUnit: the unit one chart bucket covers, the axis's own ("per day" under daily buckets, never "per week")
export const bucketUnit = (B: readonly { days: number }[] | null | undefined): 'week' | 'day' => ((B ?? []).some((b) => b.days >= 7) ? 'week' : 'day');
