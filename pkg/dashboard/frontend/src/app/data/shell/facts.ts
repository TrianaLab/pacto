// The shell lane's count facts (unified audit round 11, lane shell; RC12 RC13). Every figure a shell page (the frame, Home,
// the entity pages, the map and the shared kit) shows that is not a fleet fact of data/facts.registry.ts is registered here,
// spread into REGISTRY, so it has one key, unit and scope like every other fact: a heading draws it through figAttrs(key)
// or <Num fact=key>, facts.figures.test.ts fails a keyless one, and facts.property.test.ts holds the key to a surface.
// The page selectors below compute every count a page shows once, from the rows it heads, so a view never counts.
import type { FactDef } from '../facts.registry.ts';
// (no value import from the registry: it imports SHELL_FACTS, so a value import back would be a load cycle)
type Rows<T> = readonly T[] | null | undefined;
const countOf = <T>(rows: Rows<T>) => rows?.length ?? 0;
const countWhere = <T>(rows: Rows<T>, p: (x: T) => unknown) => (rows ?? []).filter(p).length;
const sumOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);

export const SHELL_FACTS = {
  // ── a service page ──
  'service.environments': { unit: 'environment', scope: 'object', read: 'fleet/entities/service', what: 'environments a service runs in, in ladder order (Where it runs)' },
  'service.uses': { unit: 'dependency', many: 'dependencies', scope: 'object', read: 'fleet/entities/service', what: 'what a service uses (dependencies and claimed offerings), less its data stores' },
  'service.data': { unit: 'data store', scope: 'object', read: 'fleet/entities/service', what: 'data stores a service keeps, with the offerings it claims for data' },
  'service.findings': { unit: 'finding', scope: 'object', read: 'fleet/entities/service', what: 'open findings of a service beyond its to do list' },
  'service.callers': { unit: 'caller', scope: 'object', read: 'fleet/entities/service', what: 'services that call a service (Is called by), visible to you' },
  'security.open': { unit: 'vulnerability', many: 'vulnerabilities', scope: 'object', read: 'vulnerabilities', what: 'open vulnerabilities of a service, every severity' },
  'sbom.licences': { unit: 'licence', scope: 'object', read: 'vulnerabilities', what: 'licences a service\'s SBOM names' },
  'delete.uses': { unit: 'object', scope: 'object', read: 'fleet/entities/service', what: 'objects that use the object a delete removes' },
  // ── an owner page ──
  'owner.contacts': { unit: 'contact route', scope: 'object', read: 'fleet/team', what: 'contact routes a team declares' },
  'owner.stages': { unit: 'Stage', scope: 'object', read: 'fleet/team', what: 'Stages delivering a team\'s services' },
  'offering.services': { unit: 'service', scope: 'object', read: 'fleet/team', what: 'services of one team that claim one offering' },
  // ── Home ──
  'teams.attention': { unit: 'team', scope: 'view', read: 'fleet/overview', what: 'teams in scope, ranked by what waits for them' },
  'domains.attention': { unit: 'domain', scope: 'view', read: 'fleet/overview', what: 'domains in scope, ranked by what waits for them' },
  'security.advisories': { unit: 'advisory', many: 'advisories', scope: 'view', read: 'vulnerabilities', what: 'open advisories in the running revisions in scope' },
  'security.carriers': { unit: 'service', scope: 'view', read: 'vulnerabilities', what: 'services in scope that carry an open advisory (the Security lens draws them red)' },
  'security.exceptions': { unit: 'exception', scope: 'view', read: 'vulnerabilities', what: 'security exceptions in force in scope' },
  'clusters.members': { unit: 'member cluster', scope: 'fleet', read: 'sources', what: 'member clusters joined to the hub (Home\'s where it runs card)' },
  'findings.health': { unit: 'health finding', scope: 'view', read: 'fleet/attention', what: 'open health findings in scope (Home\'s health card)' },
  // ── the shared kit's list figures (R11 lane shell, the figure debt drained): each keyed by the list it heads ──
  'list.rest': { unit: 'row', scope: 'object', read: 'fleet/overview', what: 'rows a list holds past the ones it shows ("4 more"), of the list its key names' },
  'list.rows': { unit: 'row', scope: 'object', read: 'fleet/overview', what: 'rows a table view lists, of the table its key names' },
  'step.checks': { unit: 'check', scope: 'object', read: 'delivery/environments', what: 'checks a step runs on a change (a checklist\'s count)' },
  'todo.done': { unit: 'to-do', scope: 'person', read: 'fleet/attention', what: 'to-dos done that the rail lists' },
  'restore.days': { unit: 'day', scope: 'object', read: 'fleet/entities/service', what: 'days back a database can return to any moment of' },
  'drill.callers': { unit: 'caller', scope: 'object', read: 'fleet/neighborhood', what: 'callers a cause affects, declared and observed (Affects)' },
} as const satisfies Record<string, FactDef>;

// svcFigs: every count a service page shows, from the model rows it heads
export function svcFigs(m: { targets: readonly { comp: string; cluster: string }[]; completeness: readonly (readonly [string, string])[]; sources: Rows<unknown>; capabilities: Rows<unknown>; limitations: Rows<unknown>; deps: Rows<unknown>; envs?: Rows<{ lifetime?: string; expired?: boolean }> | null }) {
  const E = m.envs ?? [];
  return {
    targets: countOf(m.targets), comp: (c: string) => countWhere(m.targets, (t) => t.comp === c), onCluster: (c: string) => countWhere(m.targets, (t) => t.cluster === c),
    sections: countOf(m.completeness), declared: countWhere(m.completeness, ([, s]) => s === 'declared'),
    sources: countOf(m.sources), capabilities: countOf(m.capabilities), limitations: countOf(m.limitations), deps: countOf(m.deps),
    persistent: countWhere(E, (e) => e.lifetime === 'persistent'), temporary: countWhere(E, (e) => e.lifetime === 'temporary'), expired: countWhere(E, (e) => !!e.expired),
  };
}
// rowsFig: a list's count where the list itself is the fact's rows (one answer for the heading and the rows below it)
export const rowsFig = <T>(rows: Rows<T>): number => countOf(rows);
// restFig: the rows a list shows past its first max ("4 more")
export const restFig = <T>(rows: Rows<T>, max: number): number => Math.max(0, countOf(rows) - max);
// whereFig: the rows a predicate keeps
export const whereFig = <T>(rows: Rows<T>, p: (x: T) => unknown): number => countWhere(rows, p);
// totalFig: a column's sum over rows
export const totalFig = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined): number => sumOf(rows, f);
// tallyBy: how many rows share each key, with each first row once (a cause list grouped by finding)
export function tallyBy<T>(rows: readonly T[], k: (x: T) => string): { it: T; i: number; n: number }[] {
  const n = new Map<string, number>();
  for (const x of rows) n.set(k(x), (n.get(k(x)) ?? 0) + 1);
  const seen = new Set<string>();
  return rows.flatMap((it, i) => (seen.has(k(it)) ? [] : (seen.add(k(it)), [{ it, i, n: n.get(k(it))! }])));
}
