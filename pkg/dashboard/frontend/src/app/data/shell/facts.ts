// The shell lane's count facts (unified audit round 11, lane shell; RC12 RC13). Every figure a shell page (the frame, Home,
// the entity pages, the map and the shared kit) shows that is not a fleet fact of data/facts.registry.ts is registered here,
// spread into REGISTRY, so it has one key, unit and scope like every other fact: a heading draws it through figAttrs(key)
// or <Num fact=key>, facts.figures.test.ts fails a keyless one, and facts.property.test.ts holds the key to a surface.
// The page selectors below compute every count a page shows once, from the rows it heads, so a view never counts.
import type { FactDef } from '../facts.registry.ts';
// (no value import from the registry: it imports SHELL_FACTS, so a value import back would be a load cycle)
type Rows<T> = readonly T[] | null | undefined;
// the rows of one service page's model a predicate keeps: that page's own figures, over the one detail read it draws
const nWhere = <T>(rows: Rows<T>, p: (x: T) => unknown) => (rows ?? []).filter(p).length;

export const SHELL_FACTS = {
  // ── a service page ──
  'service.environments': { served: true, unit: 'environment', scope: 'object', read: 'facts', what: 'environments a service is delivered to, in promotion order: its Stages\', else where its targets run' },
  'service.uses': { served: true, unit: 'dependency', many: 'dependencies', scope: 'object', read: 'facts', what: 'what a service depends on, each once' },
  'service.data': { unit: 'data store', scope: 'object', read: 'fleet/entities/service', what: 'data stores a service keeps, with the offerings it claims for data' },
  'service.findings': { unit: 'finding', scope: 'object', read: 'fleet/entities/service', what: 'open findings of a service beyond its to do list' },
  'service.callers': { served: true, unit: 'caller', scope: 'object', read: 'facts', what: 'services that call a service (its dependents, then those routed through it as a gateway)' },
  'security.open': { held: true, unit: 'vulnerability', many: 'vulnerabilities', scope: 'object', read: 'vulnerabilities', what: 'open vulnerabilities of a service, every severity' },
  'sbom.licences': { served: true, unit: 'licence', scope: 'object', read: 'facts', what: 'licences the SBOM of a service\'s current revision names' },
  'delete.uses': { unit: 'object', scope: 'object', read: 'fleet/entities/service', what: 'objects that use the object a delete removes' },
  // ── an owner page ──
  'owner.contacts': { unit: 'contact route', scope: 'object', read: 'fleet/team', what: 'contact routes a team declares' },
  'owner.stages': { served: true, unit: 'Stage', scope: 'object', read: 'facts', what: 'Stages delivering a team\'s services' },
  'offering.services': { unit: 'service', scope: 'object', read: 'fleet/team', what: 'services of one team that claim one offering' },
  // ── Home ──
  'teams.attention': { served: true, unit: 'team', scope: 'view', read: 'facts', what: 'teams of the services in scope, most services in error first' },
  'domains.attention': { served: true, unit: 'domain', scope: 'view', read: 'facts', what: 'domains of the services in scope, most services in error first' },
  'security.advisories': { served: true, unit: 'advisory', many: 'advisories', scope: 'view', read: 'facts', what: 'open advisories in the running revisions in scope' },
  'security.carriers': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services in scope that carry an open advisory (the Security lens draws them red)' },
  'security.exceptions': { served: true, unit: 'exception', scope: 'view', read: 'facts', what: 'security exceptions in force in scope' },
} as const satisfies Record<string, FactDef>;

// svcFigs: every count a service page shows, from the model rows it heads
export function svcFigs(m: { targets: readonly { comp: string; cluster: string }[]; completeness: readonly (readonly [string, string])[]; sources: Rows<unknown>; capabilities: Rows<unknown>; limitations: Rows<unknown>; deps: Rows<unknown>; envs?: Rows<{ lifetime?: string; expired?: boolean }> | null }) {
  const E = m.envs ?? [];
  return {
    targets: (m.targets?.length ?? 0), comp: (c: string) => nWhere(m.targets, (t) => t.comp === c), onCluster: (c: string) => nWhere(m.targets, (t) => t.cluster === c),
    sections: (m.completeness?.length ?? 0), declared: nWhere(m.completeness, ([, s]) => s === 'declared'),
    sources: (m.sources?.length ?? 0), capabilities: (m.capabilities?.length ?? 0), limitations: (m.limitations?.length ?? 0), deps: (m.deps?.length ?? 0),
    persistent: nWhere(E, (e) => e.lifetime === 'persistent'), temporary: nWhere(E, (e) => e.lifetime === 'temporary'), expired: nWhere(E, (e) => !!e.expired),
  };
}
// tallyBy: how many rows share each key, with each first row once (a cause list grouped by finding)
export function tallyBy<T>(rows: readonly T[], k: (x: T) => string): { it: T; i: number; n: number }[] {
  const n = new Map<string, number>();
  for (const x of rows) n.set(k(x), (n.get(k(x)) ?? 0) + 1);
  const seen = new Set<string>();
  return rows.flatMap((it, i) => (seen.has(k(it)) ? [] : (seen.add(k(it)), [{ it, i, n: n.get(k(it))! }])));
}
