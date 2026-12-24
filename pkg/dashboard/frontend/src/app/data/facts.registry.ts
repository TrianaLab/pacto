// The count registry (unified audit round 10, S0, lane sources; RC12 RC13 RC23). Every figure the dashboard shows (a
// heading, badge, chip, tab, tile, toast, row, drill, metric, the palette, a Home lens, a To do sum, a live region) and the
// CLI and MCP fleet summaries (`pacto fleet`, pacto_fleet_status) maps to exactly ONE named fact here. A fact has:
//   - one server source (read): the one data/api read it is computed from, keyed per snapshot and memoized per revision
//     (data/core.ts cached); its aggregate is computed server-side and paged at the 10k-service scale;
//   - one definition (what: the filter, window and scope it counts), its unit, and its scope;
//   - one selector shape: fact(key, rows, total) answers {key, rows, total, unit, scope}, so a heading and the list it
//     opens are the same answer, and a drill's rows sum to its figure.
// A surface shows a fact through <Num fact="key"> (data-fact=key) or figAttrs(key) (data-fig=key); the static detector
// (facts.figures.test.ts) fails a figure drawn without a key, facts.property.test.ts holds every surface of one fact to one
// number on the demo and the scale fixtures, and facts.arch.test.ts bans the raw counting primitives (countOf, countWhere,
// sumOf) outside data/. The duplicate selector modules of rounds 6 to 9 (data/shell/figures.ts, data/ax/figures.ts,
// data/builder/counts.ts, data/flows/counts.ts, views/ops/ops.ts countWhere/srcAgg/srcTitle) collapsed into this file.
import { plural } from '../kit/kit.ts';
import { complianceTally, tallySaid, sevOf, findingTri } from './verdict.ts';
import { offeringCounts, offeringCountSaid } from './figures.ts';
import type { Catalog, Off } from './api/offerings.ts';
import type { ServiceNames } from './api/entity.ts';
import type { PlatformMap } from './api/arrives.ts';
// the shell lane's page facts (data/shell/facts.ts), one registry with the fleet's
import { SHELL_FACTS } from './shell/facts.ts';
import { BUILDER_FACTS } from './builder/facts.ts';

export type FactScope = 'person' | 'view' | 'fleet' | 'object';
export type FactDef = { unit: string; many?: string; scope: FactScope; order?: number; what: string; read: string; parts?: readonly string[] };

// The registry. read names the server operation (GET path) the fact is computed from; the same path serves the CLI and MCP
// for the fleet facts. A fact with parts is their sum, computed by figSum only.
export const REGISTRY = {
  // ── the reader's own to-dos (the Home badge), and the to-dos a page lists ──
  'todo.own': { unit: 'to-do', scope: 'person', order: 0, read: 'fleet/attention', what: 'everything that waits for you', parts: ['todo.own.decide', 'todo.own.fix', 'todo.own.review'] },
  'todo.own.decide': { unit: 'decision', scope: 'person', order: 1, read: 'fleet/attention', what: 'decisions that wait for you' },
  'todo.own.fix': { unit: 'problem', scope: 'person', order: 2, read: 'fleet/attention', what: 'problems your teams fix' },
  'todo.own.review': { unit: 'review', scope: 'person', order: 3, read: 'fleet/attention', what: 'drafts and sign-offs you review' },
  'todo.view': { unit: 'to-do', scope: 'view', order: 0, read: 'fleet/attention', what: 'the to-dos this page lists', parts: ['todo.decide', 'todo.fix', 'todo.review'] },
  'todo.decide': { unit: 'decision', scope: 'view', order: 1, read: 'fleet/attention', what: 'decisions waiting for a person' },
  'todo.fix': { unit: 'problem', scope: 'view', order: 2, read: 'fleet/attention', what: 'problems to fix' },
  'todo.review': { unit: 'review', scope: 'view', order: 3, read: 'fleet/attention', what: 'drafts and sign-offs to review' },
  // a To do step's reach: the repositories a CI step goes in, in the page's scope (R9-01: never the whole fleet's)
  'todo.repositories': { unit: 'repository', many: 'repositories', scope: 'view', read: 'fleet/entities?kinds=repository', what: 'repositories of the services in scope a To do step names' },
  // ── the fleet map's services (Home, the graph, a team, a domain, Group by) ──
  'services': { unit: 'service', scope: 'view', order: 0, read: 'fleet/overview', what: 'services and the outside systems they call', parts: ['services.declared', 'services.inferred', 'services.external'] },
  'services.declared': { unit: 'service', scope: 'view', order: 1, read: 'fleet/overview', what: 'services with a contract' },
  'services.inferred': { unit: 'service', scope: 'view', order: 2, read: 'fleet/overview', what: 'services Pacto found running with no contract' },
  'services.external': { unit: 'outside system', scope: 'view', order: 3, read: 'fleet/overview', what: 'outside systems the services call' },
  // a service counts once at its worst open finding (the map's node mark), so a header, a filter and a plate agree
  'services.error': { unit: 'service', scope: 'view', read: 'fleet/overview', what: 'services whose worst open finding is an error' },
  'services.warning': { unit: 'service', scope: 'view', read: 'fleet/overview', what: 'services whose worst open finding is a warning' },
  // Group by environment: services per environment, each service once per environment it runs in (never its targets)
  'services.byEnv': { unit: 'service', scope: 'view', read: 'fleet/overview', what: 'services running in one environment' },
  'findings.open': { unit: 'finding', scope: 'view', read: 'fleet/attention', what: 'open findings in scope, paged (first N of M, never a 500 cap)' },
  match: { unit: 'percent', scope: 'view', order: 1, read: 'fleet/overview', what: 'of what Pacto can observe matches its contract' },
  complete: { unit: 'percent', scope: 'view', order: 2, read: 'fleet/overview', what: 'of judged services fully described' },
  // ── the offering catalog ──
  'offerings.declared': { unit: 'offering', scope: 'person', order: 0, read: 'fleet/entities/offering', what: 'offerings the platform declares', parts: ['offerings.requestable', 'offerings.unavailable'] },
  'offerings.requestable': { unit: 'offering', scope: 'person', order: 1, read: 'fleet/entities/offering', what: 'offerings you can add to your services' },
  'offerings.unavailable': { unit: 'offering', scope: 'person', order: 2, read: 'fleet/entities/offering', what: 'declared offerings you cannot add' },
  'offerings.found': { unit: 'offering', scope: 'person', order: 3, read: 'fleet/entities/offering', what: 'offerings Pacto found running with no declaration' },
  'offerings.pending': { unit: 'draft', scope: 'view', read: 'block/drafts', what: 'proposals waiting for review in one catalog section (offerings or golden paths), from the one drafts read' },
  // (R11, lane flows) the services a golden path started (its page, its card in Offerings and its fold alike)
  'golden.created': { unit: 'service', scope: 'object', read: 'fleet/entities/offering', what: 'services created from one golden path' },
  'offering.adapters': { unit: 'adapter', scope: 'object', read: 'fleet/entities/offering', what: 'adapters that implement one offering\'s interface (its How it is built heading)' },
  // ── teams and domains ──
  'team.services': { unit: 'service', scope: 'object', order: 0, read: 'fleet/team', what: 'services the team owns' },
  'domain.services': { unit: 'service', scope: 'object', read: 'fleet/entities/domain', what: 'services the domain holds' },
  // ── platform: ladders, Stages, environments (Build, the platform map, Delivery) ──
  ladders: { unit: 'ladder', scope: 'fleet', read: 'block/list', what: 'ladders the platform map publishes (Show all, Build and the ladder list alike)' },
  'delivery.stages': { unit: 'Stage', scope: 'view', read: 'delivery/environments', what: 'Stages delivering into one environment (the Delivery box and its panel alike)' },
  // (R11, lane ax) Delivery's own figures: a station's places, the temporary environments, the changes in one environment,
  // the changes waiting on Delivery Now and the newest versions listed
  'delivery.targets': { unit: 'target', scope: 'object', read: 'delivery/environments', what: 'places (cluster and namespace) the Stages of one environment run on (the station, its panel and its node alike)' },
  'delivery.temporary': { unit: 'temporary environment', scope: 'fleet', read: 'delivery/environments', what: 'temporary environments the Stages run in (the side node and the temporary panel alike)' },
  'delivery.envChanges': { unit: 'change', scope: 'object', read: 'delivery/environments', what: 'changes moving into or inside one environment' },
  'delivery.waiting': { unit: 'change', scope: 'view', read: 'delivery/inbox', what: 'changes waiting for a person, and those you asked for that wait on someone else (Delivery Now)' },
  'delivery.published': { unit: 'version', scope: 'view', read: 'delivery/published', what: 'newest published versions Delivery lists, paged (the server total when it pages)' },
  'platform.environments': { unit: 'environment', scope: 'fleet', read: 'block/list', what: 'environments the platform map declares' },
  'platform.gates': { unit: 'gate', scope: 'fleet', read: 'block/list', what: 'gates the platform map\'s blocks declare' },
  // ── data sources and clusters ──
  'clusters.fleet': { unit: 'cluster', scope: 'fleet', order: 0, read: 'sources', what: 'clusters Pacto reads (the Clusters tab and its card alike)' },
  'sources.fleet': { unit: 'data source', scope: 'fleet', order: 0, read: 'sources', what: 'data sources connected' },
  'clusters.search': { unit: 'cluster', scope: 'view', read: 'sources', what: 'clusters a Clusters search keeps, of clusters.fleet' },
  'sources.instances': { unit: 'data source', scope: 'object', read: 'sources', what: 'instances of one kind of data source' },
  producers: { unit: 'producer', scope: 'fleet', read: 'block/list', what: 'producers installed that you can see' },
  'touched.byRelation': { unit: 'object', scope: 'view', read: 'block/list', what: 'objects Pacto touches, per relation (managed, adopted, wrapped, observed)' },
  'cluster.workloads': { unit: 'workload', scope: 'object', read: 'fleet/entities/cluster', what: 'workloads found running on one cluster that no contract describes' },
  repositories: { unit: 'repository', many: 'repositories', scope: 'fleet', read: 'fleet/entities?kinds=repository', what: 'repositories Pacto reads (the Repositories tab heading and its pager alike)' },
  'source.namespaces': { unit: 'namespace', scope: 'object', read: 'sources', what: 'namespaces one data source reads, those in your view listed' },
  'cluster.services': { unit: 'service', scope: 'object', read: 'fleet/entities/cluster', what: 'services observed running on one cluster' },
  // ── security ──
  'cve.consumers': { unit: 'consumer', scope: 'object', read: 'fleet/affected', what: 'services that consume an affected revision (every one drawn)' },
  'sbom.missing': { unit: 'service', scope: 'view', read: 'fleet/entities?kinds=service', what: 'services with no SBOM, whose exposure is unknown' },
  // ── Touched and Externals lenses ──
  'touched.observed': { unit: 'service', scope: 'object', read: 'fleet/entities/cluster', what: 'services observed running where an object lives' },
  externals: { unit: 'outside system', scope: 'view', read: 'fleet/overview', what: 'outside systems the services in scope call (every one drawn)' },
  // ── the Audit log: one scope rule for the Audit page, a team, a domain and every Audit section ──
  'audit.events': { unit: 'event', scope: 'view', read: 'audit', what: 'events of the objects in scope (a team\'s services and their decisions), by digest' },
  'audit.registries': { unit: 'registry', many: 'registries', scope: 'fleet', read: 'audit', what: 'registries the Audit log reads' },
  'audit.chains': { unit: 'chain', scope: 'view', read: 'audit', what: 'artifact chains in the filtered events' },
  // (R11, lane flows) the events of the objects in scope the reader's role may not read (a section's hidden count)
  'audit.hidden': { unit: 'event', scope: 'view', read: 'audit', what: 'events about the objects in scope the reader\'s role may not read, counted by the server' },
  // ── metrics: one windowed, scoped fact per metric over joined promote, decision, approval, rollback, publish and backup
  // records (/api/stats); tile, chart end label, drill total and every kit/Metrics section read it ──
  'metric.promotions': { unit: 'promotion', scope: 'view', read: 'stats', what: 'promotions in the window and scope' },
  'metric.leadTime': { unit: 'hour', scope: 'view', read: 'stats', what: 'median lead time of the promotions in the window and scope (its denominator is metric.promotions)' },
  'metric.changeFailures': { unit: 'failed change', scope: 'view', read: 'stats', what: 'changes that failed or rolled back, of the promotions' },
  'metric.backups': { unit: 'backup', scope: 'view', read: 'stats', what: 'backup runs (scheduled and Back up now) in the window and scope, as the data box lists them' },
  'metric.held': { unit: 'operation', scope: 'view', read: 'stats', what: 'operations that waited on a person' },
  'metric.changes': { unit: 'change', scope: 'view', read: 'stats', what: 'contract changes checked in the window and scope' },
  'metric.blocked': { unit: 'change', scope: 'view', read: 'stats', what: 'changes a gate blocked in the window and scope' },
  'metric.records': { unit: 'record', scope: 'view', read: 'stats/records', what: 'run records behind one metric (its drill)' },
  'cost.total': { unit: 'amount', scope: 'view', read: 'fleet/cost', what: 'spend in the window, per currency' },
  // ── the CLI and MCP fleet summary (pacto fleet, pacto_fleet_status) ──
  'fleet.status': { unit: 'service', scope: 'fleet', read: 'fleet/status', what: 'the fleet summary counts the CLI, MCP and Home read from fleet.Query.Status' },
  ...SHELL_FACTS,
  // ── the builder's, Build's and the pending drafts strip's (lane builder, data/builder/facts.ts) ──
  ...BUILDER_FACTS,
} as const satisfies Record<string, FactDef>;
export type FactKey = keyof typeof REGISTRY;
export const factDef = (k: FactKey): FactDef => REGISTRY[k] as FactDef;

// ADOPT: registry facts whose surfaces still count on their own, each with the lane that moves the surface onto the fact
// (data-fact or data-fig). facts.property.test.ts fails a key that is neither drawn nor listed here, and a listed key
// that is drawn now: the list only shrinks.
export const ADOPT: Partial<Record<FactKey, string>> = {
  'todo.repositories': 'shell: views/home To do step',
  'services.warning': 'shell: views/home and views/entity team header, Problems filter, plate',
  'services.byEnv': 'shell: views/home Group by environment',
  'findings.open': 'shell: views/home Problems',
  ladders: 'builder: ServiceBuilder and BuildPath ladder counts; shell: SvcLadder',
  'platform.environments': 'builder: Build',
  'platform.gates': 'builder: Build',
  'cve.consumers': 'builder: views/arrives/ViewVuln',
  'sbom.missing': 'builder: views/arrives/ViewVuln',
  'touched.observed': 'sources: views/ops/TouchedLens (server field pending)',
  externals: 'shell: views/home Externals lens',
  'cost.total': 'sources: views/ops/CostLens',
  'fleet.status': 'CLI and MCP lane: internal/cli fleet and internal/mcp pacto_fleet_status',
  'audit.chains': 'sources: views/ops/AudChain',
};

// metricFact: the registry key of a metric (/api/stats metric name), so every tile, chart and drill of it carries one key
export const metricFact = (m: string): FactKey | undefined => (`metric.${m}` in REGISTRY ? (`metric.${m}` as FactKey) : undefined);

// ── the one selector shape ──
export type Figure<T> = { key?: FactKey; rows: T[]; total: number; unit: string; scope: string };
// fact: the rows a surface draws with their total (the server's when the rows are one page of more), under a key
export function fact<T>(key: FactKey, rows: readonly T[] | null | undefined, total?: number | null): Figure<T> {
  const r = [...(rows ?? [])], d = factDef(key);
  return { key, rows: r, total: Math.max(total ?? 0, r.length), unit: d.unit, scope: d.scope };
}
// factSaid: a fact's figure in words, by its registered unit ("3 services")
export const factSaid = (f: Pick<Figure<unknown>, 'total'> & { key?: FactKey; unit: string }): string => plural(f.total, f.unit, f.key ? factDef(f.key).many : undefined);
// factMore: the rows a folded list keeps under Show more
export const factMore = (f: Pick<Figure<unknown>, 'total'>, shown: number): number => Math.max(0, f.total - shown);
// figSum: a registered sum from its parts' values: the only way a sum fact is computed (unknown when a part is)
export function figSum(k: FactKey, v: Partial<Record<FactKey, number | null>>): number | null {
  const parts = factDef(k).parts as readonly FactKey[] | undefined;
  if (!parts) return v[k] ?? null;
  const xs = parts.map((p) => v[p]);
  return xs.some((x) => x == null) ? null : xs.reduce<number>((a, x) => a + (x as number), 0);
}

// ── the counting primitives: data/ only (facts.arch.test.ts 'helper' fails a view calling them). A view reads a named
// selector built on them, so a figure and the rows it heads are one answer. ──
type Rows<T> = readonly T[] | null | undefined;
export const countOf = <T>(rows: Rows<T>) => rows?.length ?? 0;
export const countWhere = <T>(rows: Rows<T>, p: (x: T) => unknown) => (rows ?? []).filter(p).length;
export const sumOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);
// listSaid: the count heading a list, in words ("3 revisions"); moreSaid: the rows past the first max, '' when none
export const listSaid = <T>(rows: Rows<T>, one: string, many?: string) => plural(countOf(rows), one, many);
export const moreSaid = <T>(rows: Rows<T>, max: number, one: string, many?: string) => (countOf(rows) > max ? plural(countOf(rows) - max, one, many) : '');

// ── the builder's and Build's figures (round 7, R7-02) ──
export type Counted<T> = { rows: readonly T[]; total: number; unit: string; scope: string };
export function counted<T>(rows: readonly T[] | null | undefined, unit: string, scope = '', total?: number): Counted<T> {
  const r = rows ?? [];
  return { rows: r, total: Math.max(total ?? 0, r.length), unit, scope };
}
// fleetServices: the services the fleet holds, each name once; the server's total only when the read stopped before the end
export const fleetServices = (sn: ServiceNames | null): Counted<string> | null => (sn ? counted(sn.names, 'service', 'fleet', sn.more ? sn.total : 0) : null);
// matching: the rows a filter keeps out of all, so a "3 of 11,061" figure follows the filter
export const matching = <T>(all: Counted<T>, keep: (x: T) => boolean): Counted<T> => counted(all.rows.filter(keep), all.unit, all.scope);
// mapFigures: the platform map's environments, ladders and the gates its blocks declare (facts ladders,
// platform.environments, platform.gates: Show all, Build and the ladder list read these)
export function mapFigures(m: PlatformMap) {
  if (!m) return null;
  const gates = m.ladders.flatMap((l) => Object.values(l.gates).flat().filter((g) => g.block));
  return { envs: counted(m.rungs, 'environment', 'platform map'), ladders: counted(m.ladders, 'ladder', 'platform map'), gates: counted(gates, 'gate', 'platform map') };
}
// notOffered: the offerings Pacto found running that nobody offers yet (Build's catalog door)
export const notOffered = (cat: Catalog | null) => (cat ? counted(cat.offerings.filter((o) => o.prov === 'inferred'), 'offering', 'found running') : null);
// varFigures: the environment variables a connection gives the app: what Pacto delivers and what the person adds
export const varFigures = (gets: readonly unknown[], added: readonly unknown[]) => ({ total: gets.length + added.length, delivered: gets.length, added: added.length });
// servicesOn: the services the ladders a change touches hold ("It applies to N services")
export const servicesOn = (ladders: readonly { services?: number }[]) => ladders.reduce((n, l) => n + (l.services || 0), 0);

// ── the flows' figures (round 6, R6-04) ──
// offeringCountsIn: what the person can add and the declared total, over the offerings a filter keeps
export function offeringCountsIn(catalog: Catalog, can: readonly Off[], cannot: readonly Off[], keep: ((o: Off) => boolean) | null, label = ''): { all: number; mine: number; said: string } {
  if (!keep) { const f = offeringCounts(catalog); return { all: f.all, mine: f.mine, said: offeringCountSaid(f) }; }
  const mine = can.filter(keep).length, all = mine + cannot.filter((o) => keep(o) && o.prov === 'declared').length;
  const which = mine === all ? (all === 1 ? 'the one offering' : `all ${all} offerings`) : `${mine} of the ${all} offerings`;
  const said = !all ? `The platform offers nothing in ${label} yet.` : `In ${label}, you can add ${which} the platform offers${mine < all ? '; the rest are under Not available to you' : ''}.`;
  return { all, mine, said };
}
// listOf: rows and their count as one {rows, total}; total: the server's own count when the rows are one page of more
export type RowsOf<T> = { rows: T[]; total: number };
export const listOf = <T>(r: readonly T[] | null | undefined, total?: number): RowsOf<T> => ({ rows: [...(r ?? [])], total: total ?? r?.length ?? 0 });
export const pageHoldsAll = (cat: Pick<Catalog, 'offTotal' | 'offerings'>) => cat.offTotal <= cat.offerings.filter((o) => o.prov === 'declared').length;
export function requestable(catalog: Catalog, O: readonly Off[]): { offerings: Off[]; total: number } {
  const isReq = (o: Off) => o.prov === 'declared' && !!o.requestable;
  return catalog.req ?? { offerings: O.filter(isReq), total: O.filter(isReq).length };
}
export function cannotCounts(catalog: Catalog, cannot: readonly Off[], filtered: boolean): { declared: number; found: number; total: number } {
  const f = offeringCounts(catalog), whole = !!catalog.req && !filtered;
  const decl = cannot.filter((o) => o.prov === 'declared').length, found = cannot.length - decl;
  const declared = whole ? Math.max(decl, f.all - f.mine) : decl, fnd = whole ? Math.max(found, f.found) : found;
  return { declared, found: fnd, total: declared + fnd };
}
export const restCount = (rest: readonly { fields: readonly unknown[] }[]) => rest.reduce((n, g) => n + g.fields.length, 0);
export function settingMatches<I, F>(shown: readonly I[], rest: readonly { fields: readonly F[] }[], hit: (i: I) => boolean, item: (f: F) => I, find: string): number {
  return shown.filter(hit).length + (find.trim() ? rest.reduce((n, g) => n + g.fields.map(item).filter(hit).length, 0) : 0);
}
export const pendingIn = (pending: readonly (readonly [string, ...unknown[]])[], keys: readonly { key: string }[]) => pending.filter(([k]) => keys.some((it) => it.key === k)).length;
export const fixSaid = (errs: readonly unknown[]) => `${listOf(errs).total === 1 ? '1 thing' : `${listOf(errs).total} things`} to fix`;
export function checksSaid(checks: readonly unknown[], waiting: number): string {
  const all = listOf(checks).total;
  return `${all - waiting} of ${all} pass${waiting ? `; ${waiting === 1 ? '1 check waits' : `${waiting} checks wait`} for your choices` : ''}`;
}
export const pendingIn2 = (a: readonly unknown[], b: readonly unknown[]) => listOf(a).total + listOf(b).total;

// ── a drill's figure (R7-13, R8-12, RC21): the one count a drill shows of what it lists, from one classification per row,
// so the text and the drawing's row labels cannot disagree ──
type Sev = { severity?: string | null; category?: string };
export type RowClass = 'err' | 'warn' | 'unknown' | 'ok';
export const checkClass = (severity?: string | null): RowClass => (severity === 'error' ? 'err' : severity === 'warning' ? 'warn' : 'unknown');
export const CHECK_WORD: Record<RowClass, string> = { err: 'Fails', warn: 'Warns', unknown: "Can't tell", ok: 'Passes' };
// R10-05: a finding listed in a drill is never labelled OK; an info finding is a suggestion, in the tally and on its edge
export const FINDING_WORD: Record<RowClass, string> = { err: 'Problem', warn: 'Warning', unknown: "Can't tell", ok: 'Suggestion' };
const findingClass = (it: Sev): RowClass => { const x = it as Parameters<typeof sevOf>[0]; return findingTri(x) === 'OK' ? 'ok' : sevOf(x); };
export function drillFig(items: readonly Sev[], checks: readonly Sev[], runtime: boolean): { n: number; said: string; rows: { cls: RowClass; word: string }[] } {
  if (runtime) {
    const rows = checks.map((c) => { const cls = checkClass(c.severity); return { cls, word: CHECK_WORD[cls] }; });
    const k = (c: RowClass) => rows.filter((r) => r.cls === c).length;
    return { n: rows.length, rows, said: `${plural(rows.length, 'conformance check')}: ${[k('err') ? `${k('err')} fail` : '', k('warn') ? `${k('warn')} warn` : '', k('unknown') ? `${k('unknown')} Pacto can't tell` : ''].filter(Boolean).join(', ')}`.replace(/: $/, '') };
  }
  const rows = items.map((it) => { const cls = findingClass(it); return { cls, word: FINDING_WORD[cls] }; });
  return { n: items.length, rows, said: tallySaid(complianceTally(items as Parameters<typeof complianceTally>[0])) || 'no open finding' };
}

// ── the named selectors of the Sources page, the Audit log and the cluster page (lane sources' own surfaces) ──
// srcAgg: a source kind's instances by state; srcTitle: its heading, counting the clusters it is on from the same rows
type Inst = { st: string; read?: string | null };
// srcAgg: a kind's instances in one line, its worst state and its newest read
export function srcAgg(k: { pc?: boolean; I: readonly Inst[] }) {
  const c = (s: string) => countWhere(k.I, (x) => x.st === s);
  const words: [number, string][] = k.pc ? [[c('ok') + c('partial') + c('unknown'), 'installed'], [c('none'), 'missing']] : [[c('ok'), 'connected'], [c('partial'), 'partial'], [c('unknown'), 'Unknown'], [c('none') + c('found'), 'not connected']];
  const worst = c('partial') || (k.pc && c('none')) ? 'warn' : c('unknown') ? 'unknown' : c('ok') ? 'ok' : 'unknown';
  const reads = k.I.map((x) => x.read).filter((x): x is string => !!x).sort();
  return { n: k.I.length, text: words.filter(([v]) => v).map(([v, w]) => `${v} ${w}`).join(' · '), worst, read: reads.at(-1) };
}
export const srcTitle = (k: { t: string; pc?: boolean; I: readonly Inst[] }) => (k.pc ? `${k.t} · on ${countWhere(k.I, (x) => x.st !== 'none')} of ${plural(k.I.length, 'cluster')}` : k.I.length > 1 ? `${k.t} · ${k.I.length}` : k.t);
// registriesRead: the registries the Audit log read, of all it reads
export const registriesRead = <T extends { state: string }>(regs: Rows<T>) => countWhere(regs, (r) => r.state === 'read');
// byKey: how many rows hold each value of key (a lens's tabs)
export const byKey = <T, K extends string>(rows: Rows<T>, keys: readonly K[], of: (x: T) => string): Record<K, number> => Object.fromEntries(keys.map((k) => [k, countWhere(rows, (x) => of(x) === k)])) as Record<K, number>;
// chainProblems: the events of an artifact chain drawn as a problem
export const chainProblems = <T>(rows: Rows<T>, isProblem: (x: T) => boolean) => countWhere(rows, isProblem);
// newestSaid: an Audit section's ", newest K" when it shows K of its n events (fact audit.events), '' when it shows them all
export const newestSaid = (n: number, shown: Rows<unknown>) => (countOf(shown) && n > countOf(shown) ? `, newest ${countOf(shown)}` : '');
// verdictSums: the changes per newest gate verdict over a metric's buckets (clear, unverified, blocked) and their total, one
// sum for the chart's legend and its answer
export const verdictSums = (wk: Rows<{ c: number; u: number; b: number; t: number }>) => ({ c: sumOf(wk, (x) => x.c), u: sumOf(wk, (x) => x.u), b: sumOf(wk, (x) => x.b), t: sumOf(wk, (x) => x.t) });
// costIn: the amounts of one currency, summed (fact cost.total: the tile, the treemap and the rows read it)
export const costIn = (xs: Rows<{ currency: string; amount: number }>, cur: string) => sumOf(xs, (x) => (x.currency === cur ? x.amount : 0));
// totalOf: a money or figure column's sum over the rows a lens draws, by the one sum rule
export const totalOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => sumOf(rows, f);

// the registered facts (factRegistry.ts): every registry key is a count fact, drawn wherever data-fact or data-fig names it
import type { Fact } from './factRegistry.ts';
export const FACTS: readonly Fact[] = (Object.keys(REGISTRY) as FactKey[]).map((id) => ({ id: `count.${id}`, kind: 'count', selector: 'data/facts.registry.ts#fact', read: REGISTRY[id].read, surfaces: [`data-fact=${id}`, `data-fig=${id}`] }));
