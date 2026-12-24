// The count registry (unified audit round 10, S0, lane sources; RC12 RC13 RC23). Every figure the dashboard shows (a
// heading, badge, chip, tab, tile, toast, row, drill, metric, the palette, a Home lens, a To do sum, a live region) and the
// CLI and MCP fleet summaries (`pacto fleet`, pacto_fleet_status) maps to exactly ONE named fact here. A fact has:
//   - one server source (read): the one data/api read it is computed from, keyed per snapshot and memoized per revision
//     (data/core.ts cached); its aggregate is computed server-side and paged at the 10k-service scale;
//   - one definition (what: the filter, window and scope it counts), its unit, and its scope;
//   - one reader: a SERVED fact (served: true) is computed by one Go function per key (pkg/facts) from the fleet snapshot and
//     the run records, served at GET /api/facts and read by the CLI (`pacto fleet facts`) and MCP (pacto_fleet_facts) too;
//     the client reads it with fact(key, scope) (data/fact.svelte.ts), which takes no rows and no total, so a heading and
//     the list it opens are one answer and a team's figure is a subset of the fleet's (tests/factstest);
//   - a HELD figure (held: true) counts a list one page holds and draws whole, which no server answers (the person's
//     unsaved draft, a search box's matches, a plan just asked for): heldFigure(key, rows) on exactly one component
//     (facts.held.test.ts), so no second surface can count it another way.
// A surface shows a fact through <Num fact="key"> (data-fact=key) or figAttrs(key) (data-fig=key); the static detector
// (facts.figures.test.ts) fails a figure drawn without a key, facts.property.test.ts holds every surface of one fact to one
// number on the demo and the scale fixtures, and facts.arch.test.ts bans every generic counting helper (countOf, countWhere,
// sumOf, listSaid, counted, rowsFig, whereFig, todoFigs, decideFig and the like) everywhere, data/ included, with no allowlist. The duplicate selector modules of rounds 6 to 9 (data/shell/figures.ts, data/ax/figures.ts,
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
export type FactDef = { unit: string; many?: string; scope: FactScope; order?: number; what: string; read: string; parts?: readonly string[]; served?: true; held?: true };

// The registry. read names the server operation (GET path) the fact is computed from; the same path serves the CLI and MCP
// for the fleet facts. A fact with parts is their sum, computed by figSum only.
export const REGISTRY = {
  // ── the reader's own to-dos (the Home badge), and the to-dos a page lists ──
  'todo.own': { served: true, unit: 'to-do', scope: 'person', order: 0, read: 'facts', what: 'everything that waits for you', parts: ['todo.own.decide', 'todo.own.fix', 'todo.own.review'] },
  'todo.own.decide': { served: true, unit: 'decision', scope: 'person', order: 1, read: 'facts', what: 'decisions that wait for you' },
  'todo.own.fix': { served: true, unit: 'problem', scope: 'person', order: 2, read: 'facts', what: 'problems your teams fix' },
  'todo.own.review': { served: true, unit: 'review', scope: 'person', order: 3, read: 'facts', what: 'drafts and sign-offs you review' },
  'todo.view': { served: true, unit: 'to-do', scope: 'view', order: 0, read: 'facts', what: 'the to-dos this page lists', parts: ['todo.decide', 'todo.fix', 'todo.review'] },
  'todo.decide': { served: true, unit: 'decision', scope: 'view', order: 1, read: 'facts', what: 'decisions waiting for a person' },
  'todo.fix': { served: true, unit: 'problem', scope: 'view', order: 2, read: 'facts', what: 'problems to fix' },
  'todo.review': { served: true, unit: 'review', scope: 'view', order: 3, read: 'facts', what: 'drafts and sign-offs to review' },
  // a To do step's reach: the repositories a CI step goes in, in the page's scope (R9-01: never the whole fleet's)
  'todo.repositories': { served: true, unit: 'repository', many: 'repositories', scope: 'view', read: 'facts', what: 'repositories of the services in scope a To do step names' },
  // ── the fleet map's services (Home, the graph, a team, a domain, Group by) ──
  'services': { served: true, unit: 'service', scope: 'view', order: 0, read: 'facts', what: 'services and the outside systems they call', parts: ['services.declared', 'services.inferred', 'services.external'] },
  'services.declared': { served: true, unit: 'service', scope: 'view', order: 1, read: 'facts', what: 'services with a contract' },
  'services.inferred': { served: true, unit: 'service', scope: 'view', order: 2, read: 'facts', what: 'services Pacto found running with no contract' },
  'services.external': { served: true, unit: 'outside system', scope: 'view', order: 3, read: 'facts', what: 'outside systems the services call' },
  // a service counts once at its worst open finding (the map's node mark), so a header, a filter and a plate agree
  'services.error': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services whose worst open finding is an error' },
  'services.warning': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services whose worst open finding is a warning' },
  // Group by environment: services per environment, each service once per environment it runs in (never its targets)
  'services.problem': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services whose worst open finding is an error or a warning (services.error plus services.warning)' },
  'services.byEnv': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services running in one environment' },
  'findings.error': { served: true, unit: 'error', scope: 'view', read: 'facts', what: 'open findings in scope whose severity is error (a drill\'s fleet level)' },
  'findings.open': { served: true, unit: 'finding', scope: 'view', read: 'facts', what: 'open findings in scope, paged (first N of M, never a 500 cap)' },
  match: { unit: 'percent', scope: 'view', order: 1, read: 'fleet/overview', what: 'of what Pacto can observe matches its contract' },
  complete: { unit: 'percent', scope: 'view', order: 2, read: 'fleet/overview', what: 'of judged services fully described' },
  // ── the offering catalog ──
  'offerings.declared': { unit: 'offering', scope: 'person', order: 0, read: 'fleet/entities/offering', what: 'offerings the platform declares', parts: ['offerings.requestable', 'offerings.unavailable'] },
  'offerings.requestable': { unit: 'offering', scope: 'person', order: 1, read: 'fleet/entities/offering', what: 'offerings you can add to your services' },
  'offerings.unavailable': { unit: 'offering', scope: 'person', order: 2, read: 'fleet/entities/offering', what: 'declared offerings you cannot add' },
  'offerings.found': { unit: 'offering', scope: 'person', order: 3, read: 'fleet/entities/offering', what: 'offerings Pacto found running with no declaration' },
  'offerings.pending': { unit: 'draft', scope: 'view', read: 'block/drafts', what: 'proposals waiting for review in one catalog section (offerings or golden paths), from the one drafts read' },
  'offering.adapters': { unit: 'adapter', scope: 'object', read: 'fleet/entities/offering', what: 'adapters that implement one offering\'s interface (its How it is built heading)' },
  // ── teams and domains ──
  'team.services': { served: true, unit: 'service', scope: 'object', order: 0, read: 'facts', what: 'services the team owns' },
  'domain.services': { served: true, unit: 'service', scope: 'object', read: 'facts', what: 'services the domain holds' },
  // ── platform: ladders, Stages, environments (Build, the platform map, Delivery) ──
  ladders: { served: true, unit: 'ladder', scope: 'fleet', read: 'facts', what: 'ladders the platform map publishes (Show all, Build and the ladder list alike)' },
  'delivery.stages': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'Stages delivering into one environment (the Delivery box and its panel alike)' },
  // (R11, lane ax) Delivery's own figures: a station's places, the temporary environments, the changes in one environment,
  // the changes waiting on Delivery Now and the newest versions listed
  'delivery.targets': { served: true, unit: 'target', scope: 'object', read: 'facts', what: 'places (a member cluster, else a namespace here) the Stages of one environment run on (the station, its panel and its node alike)' },
  'delivery.temporary': { served: true, unit: 'temporary environment', scope: 'fleet', read: 'facts', what: 'temporary environments the Stages run in (the side node and the temporary panel alike)' },
  'delivery.envChanges': { served: true, unit: 'change', scope: 'object', read: 'facts', what: 'version changes on their way into one environment' },
  'delivery.waiting': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'Stages a change is stopped at: paused, failed, frozen, on auto-hold or waiting for a person (the one Stage state)' },
  'delivery.candidates': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'production Stages with a newer candidate and nothing holding them' },
  'delivery.published': { held: true, unit: 'version', scope: 'view', read: 'delivery/published', what: 'newest published versions Delivery lists, paged (the server total when it pages)' },
  'platform.environments': { served: true, unit: 'environment', scope: 'fleet', read: 'facts', what: 'environments the platform map declares' },
  'platform.gates': { served: true, unit: 'gate', scope: 'fleet', read: 'facts', what: 'gates the platform map\'s blocks declare' },
  // ── data sources and clusters ──
  'clusters.fleet': { served: true, unit: 'cluster', scope: 'fleet', order: 0, read: 'facts', what: 'clusters Pacto reads (the Clusters tab and its card alike)' },
  'sources.fleet': { unit: 'data source', scope: 'fleet', order: 0, read: 'sources', what: 'data sources connected' },
  'clusters.search': { unit: 'cluster', scope: 'view', read: 'sources', what: 'clusters a Clusters search keeps, of clusters.fleet' },
  'sources.instances': { unit: 'data source', scope: 'object', read: 'sources', what: 'instances of one kind of data source' },
  producers: { unit: 'producer', scope: 'fleet', read: 'block/list', what: 'producers installed that you can see' },
  'touched.byRelation': { unit: 'object', scope: 'view', read: 'block/list', what: 'objects Pacto touches, per relation (managed, adopted, wrapped, observed)' },
  'cluster.workloads': { unit: 'workload', scope: 'object', read: 'fleet/entities/cluster', what: 'workloads found running on one cluster that no contract describes' },
  repositories: { served: true, unit: 'repository', many: 'repositories', scope: 'fleet', read: 'facts', what: 'repositories Pacto reads (the Repositories tab heading and its pager alike)' },
  'source.namespaces': { unit: 'namespace', scope: 'object', read: 'sources', what: 'namespaces one data source reads, those in your view listed' },
  'cluster.services': { served: true, unit: 'service', scope: 'object', read: 'facts', what: 'services observed running on one cluster' },
  // ── security ──
  'cve.consumers': { served: true, unit: 'consumer', scope: 'object', read: 'facts', what: 'services that consume an affected revision (every one drawn)' },
  'sbom.missing': { served: true, unit: 'service', scope: 'view', read: 'facts', what: 'services with no SBOM, whose exposure is unknown' },
  // ── the Audit log: one scope rule for the Audit page, a team, a domain and every Audit section ──
  'audit.events': { unit: 'event', scope: 'view', read: 'audit', what: 'events of the objects in scope (a team\'s services and their decisions), by digest' },
  'audit.registries': { held: true, unit: 'registry', many: 'registries', scope: 'fleet', read: 'audit', what: 'registries the Audit log reads' },
  'audit.chains': { held: true, unit: 'chain', scope: 'view', read: 'audit', what: 'artifact chains in the filtered events' },
  // ── metrics: one windowed, scoped fact per metric over joined promote, decision, approval, rollback, publish and backup
  // records (/api/stats); tile, chart end label, drill total and every kit/Metrics section read it ──
  'metric.promotions': { served: true, unit: 'promotion', scope: 'view', read: 'facts', what: 'promotions in the window and scope' },
  'metric.leadTime': { served: true, unit: 'hour', scope: 'view', read: 'facts', what: 'median lead time of the promotions in the window and scope (its denominator is metric.promotions)' },
  'metric.changeFailures': { served: true, unit: 'failed change', scope: 'view', read: 'facts', what: 'changes that failed or rolled back, of the promotions' },
  'metric.backups': { served: true, unit: 'backup', scope: 'view', read: 'facts', what: 'backup runs (scheduled and Back up now) in the window and scope, as the data box lists them' },
  'metric.held': { served: true, unit: 'operation', scope: 'view', read: 'facts', what: 'operations that waited on a person' },
  'metric.changes': { served: true, unit: 'change', scope: 'view', read: 'facts', what: 'contract changes checked in the window and scope' },
  'metric.blocked': { served: true, unit: 'change', scope: 'view', read: 'facts', what: 'changes a gate blocked in the window and scope' },
  'metric.records': { unit: 'record', scope: 'view', read: 'stats/records', what: 'run records behind one metric (its drill)' },
  'cost.total': { unit: 'amount', scope: 'view', read: 'fleet/cost', what: 'spend in the window, per currency' },
  // ── the CLI and MCP fleet summary (pacto fleet, pacto_fleet_status) ──
  'fleet.status': { served: true, unit: 'service', scope: 'fleet', read: 'facts', what: 'the fleet summary counts the CLI, MCP and Home read from fleet.Query.Status' },
  // ── round 12 (lane facts): the served facts of the RC10, RC06, RC02 and RC46 records (pkg/facts) ──
  'starter.groups': { served: true, unit: 'group', scope: 'fleet', read: 'facts', what: 'groups of the starter catalog that hold an offering' },
  'environment.draftOfferings': { held: true, unit: 'offering', scope: 'object', read: 'block/drafts', what: 'offerings the open platform-map draft makes available in one environment, before it is published' },
  'step.gates': { served: true, unit: 'gate', scope: 'object', read: 'facts', what: 'gate blocks on one ladder step (<ladder>/<from>><to>): the ladder, the decision page, Delivery and Code read one evaluation' },
  'step.held': { served: true, unit: 'decision', scope: 'object', read: 'facts', what: 'decisions waiting on one service\'s step into one environment (<service>/<environment>)' },
  'stages.paused': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'Stages whose promoter is paused' },
  'stages.frozen': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'Stages that are frozen' },
  'stages.waiting': { served: true, unit: 'Stage', scope: 'view', read: 'facts', what: 'Stages with a change waiting for a person' },
  'status.perEnv': { served: true, unit: 'environment', scope: 'object', read: 'facts', what: 'one resolved status per environment of one service ("prod: NonCompliant")' },
  'person.actions': { served: true, unit: 'action', scope: 'object', read: 'facts', what: 'what the caller may ask for on one Stage (<service>/<environment>)' },
  'person.refused': { served: true, unit: 'action', scope: 'object', read: 'facts', what: 'what the caller may not ask for on one Stage, each with why' },
  'drafts.review': { served: true, unit: 'draft', scope: 'person', read: 'facts', what: 'pending drafts the caller may publish' },
  'domain.calledBy': { served: true, unit: 'domain', scope: 'object', read: 'facts', what: 'domains whose services call one domain\'s' },
  'domain.calls': { served: true, unit: 'domain', scope: 'object', read: 'facts', what: 'domains one domain\'s services call' },
  'domain.teams': { served: true, unit: 'team', scope: 'object', read: 'facts', what: 'teams that own one domain\'s services' },
  'service.versions': { served: true, unit: 'version', scope: 'object', read: 'facts', what: 'versions of a service\'s revisions, newest first (its Overview and Changes alike)' },
  // ── round 12 (lane facts): the figures each page draws from its own server answer, keyed so a second surface is held to one number ──
  'audit.read': { unit: 'event', scope: 'view', read: 'audit', what: 'events of the objects in scope this section reads, of the Audit log\'s total' },
  'audit.hidden': { unit: 'event', scope: 'view', read: 'audit', what: 'events about the objects in scope your role may not read: counted, never named' },
  'step.checks': { unit: 'check', scope: 'object', read: 'delivery/environments', what: 'checks that apply to one step (its checklist)' },
  'drawing.rest': { held: true, unit: 'node', scope: 'object', read: 'fleet/map/focus', what: 'nodes a focus drawing folds past the ones it draws' },
  'todo.done': { unit: 'record', scope: 'person', read: 'audit', what: 'records of what was done today' },
  'table.rows': { held: true, unit: 'row', scope: 'view', read: 'fleet/entities', what: 'rows the fine-search table holds' },
  'services.read': { unit: 'service', scope: 'fleet', read: 'fleet/entities', what: 'services the name read finds, the server\'s total when it pages (the builder\'s pickers)' },
  'map.services': { unit: 'service', scope: 'view', read: 'fleet/map', what: 'services the fleet map draws in this view (its fine search pages them)' },
  'map.rows': { unit: 'row', scope: 'view', read: 'fleet/map', what: 'rows the fleet table lists, the server\'s total when it pages' },
  'offering.consumers': { unit: 'service', scope: 'object', read: 'fleet/entities/offering', what: 'services that use one offering' },
  'catalog.starters': { unit: 'offering', scope: 'fleet', read: 'block/list?source=catalogs', what: 'starter offerings The catalog has not added yet' },
  'path.ladders': { held: true, unit: 'ladder', scope: 'object', read: 'block/drafts', what: 'ladders the open platform-map draft holds, and its Stages' },
  'create.found': { unit: 'unit', scope: 'view', read: 'fleet/entities', what: 'running units Pacto found that the create flow offers' },
  'create.starters': { unit: 'starter', scope: 'view', read: 'block/list?source=catalogs', what: 'starters the create flow offers' },
  'create.interfaces': { unit: 'interface', scope: 'view', read: 'block/list', what: 'interfaces with an adapter the create flow offers' },
  'create.kinds': { unit: 'kind', scope: 'view', read: 'fleet/entities', what: 'kinds a producer defines that the create flow offers' },
  'create.releases': { unit: 'release', scope: 'view', read: 'fleet/entities', what: 'running releases Pacto reads' },
  'create.teams': { unit: 'team', scope: 'view', read: 'fleet/entities', what: 'teams an offering may be offered to' },
  'builder.paletteGroup': { held: true, unit: 'item', scope: 'object', read: 'block/list', what: 'items one palette group lists under its search' },
  'registry.hidden': { unit: 'event', scope: 'view', read: 'audit', what: 'events that name a service outside your view' },
  'registry.versions': { unit: 'version', scope: 'object', read: 'audit', what: 'versions one repository holds' },
  'repo.runs': { unit: 'run', scope: 'object', read: 'stats/records', what: 'CI runs of one repository' },
  'settings.rest': { unit: 'setting', scope: 'view', read: 'block/list', what: 'settings of values.schema.json not shown under a tab' },
  'advisory.revisions': { unit: 'revision', scope: 'object', read: 'fleet/affected', what: 'revisions one advisory affects past this page' },
  'history.revisions': { unit: 'revision', scope: 'object', read: 'fleet/history', what: 'revisions the history window matches, of the service\'s' },
  'change.refusals': { unit: 'refusal', scope: 'object', read: 'fleet/impact', what: 'refusals a planned change meets' },
  'change.unlisted': { unit: 'consumer', scope: 'object', read: 'fleet/impact', what: 'consumers a change affects that the answer does not list' },
  'environment.stages': { served: true, unit: 'Stage', scope: 'object', read: 'facts', what: 'Stages of one environment' },
  'environment.services': { served: true, unit: 'service', scope: 'object', read: 'facts', what: 'services with a Stage in one environment (what a gate into it would hold)' },
  'gate.stages': { served: true, unit: 'Stage', scope: 'object', read: 'facts', what: 'Stages into one environment that declare one gate kind' },
  'ladder.steps': { held: true, unit: 'step', scope: 'object', read: 'block/list', what: 'steps of one ladder' },
  'backup.moments': { unit: 'moment', scope: 'object', read: 'fleet/backups', what: 'moments a database can return to' },
  'contract.sections': { unit: 'section', scope: 'object', read: 'fleet/entities/revision', what: 'sections of a contract revision' },
  'contract.environments': { unit: 'environment', scope: 'object', read: 'fleet/entities/revision', what: 'environments a contract declares past this answer' },
  'revision.sbom': { unit: 'package', scope: 'object', read: 'fleet/entities/revision', what: 'packages and licences a revision\'s SBOM names' },
  'contract.limitations': { unit: 'limitation', scope: 'object', read: 'fleet/entities/revision', what: 'limitations of a revision past this answer' },
  'contract.lines': { unit: 'line', scope: 'object', read: 'fleet/revisions/document', what: 'lines of a revision\'s pacto.yaml' },
  'target.unchecked': { unit: 'check', scope: 'object', read: 'fleet/target', what: 'checks of a target no source reports' },
  'findings.health': { unit: 'finding', scope: 'view', read: 'fleet/overview', what: 'health findings in scope' },
  'golden.services': { unit: 'service', scope: 'object', read: 'fleet/entities/offering', what: 'services created from one golden path' },
  'gate.holdsNow': { served: true, unit: 'change', scope: 'object', read: 'facts', what: 'decisions waiting for a person to move a change into one environment (a gate into it keeps them waiting now)' },
  // ── round 12 (lane facts): lists one page holds and draws whole, counted by heldFigure in that one component ──
  'builder.gateways': { held: true, unit: 'gateway', scope: 'view', read: 'block/list', what: 'the shared gateways the builder palette offers' },
  'builder.muted': { held: true, unit: 'offering', scope: 'view', read: 'block/list', what: 'palette offerings not offered here' },
  'builder.palette': { held: true, unit: 'item', scope: 'view', read: 'block/list', what: 'items one palette group lists under its search' },
  'builder.services': { held: true, unit: 'service', scope: 'view', read: 'block/list', what: 'services the builder palette offers to call' },
  'chain.referrers': { held: true, unit: 'referrer', scope: 'view', read: 'audit', what: 'referrers of one artifact chain block' },
  'chain.subjects': { held: true, unit: 'revision', scope: 'view', read: 'audit', what: 'revisions one chain block refers to' },
  'connection.variables': { held: true, unit: 'variable', scope: 'view', read: 'block/connection', what: 'variables a connection gives the app in the open draft' },
  'cost.top': { held: true, unit: 'workload', scope: 'view', read: 'fleet/cost', what: 'largest spenders a cost chart draws' },
  'delivery.unreadable': { held: true, unit: 'cluster', scope: 'view', read: 'delivery/environments', what: 'clusters Delivery could not read' },
  'diff.changes': { held: true, unit: 'change', scope: 'view', read: 'diff', what: 'changes a range diff lists' },
  'diff.rangeChanges': { held: true, unit: 'range change', scope: 'view', read: 'diff', what: 'dependency ranges a diff changes' },
  'diff.removedOperations': { held: true, unit: 'removed operation', scope: 'view', read: 'diff', what: 'operations a diff removes' },
  'diff.sections': { held: true, unit: 'section', scope: 'view', read: 'diff', what: 'diff sections past the known ones' },
  'drill.stages': { held: true, unit: 'Stage', scope: 'view', read: 'delivery/environments', what: 'Stages a drill reads for one service' },
  'entity.candidates': { held: true, unit: 'entity', many: 'entities', scope: 'view', read: 'fleet/entities', what: 'entities a search names' },
  'environment.placement': { held: true, unit: 'cluster', scope: 'view', read: 'delivery/environments', what: 'clusters an environment draft places on' },
  'environment.targetsFound': { held: true, unit: 'target', scope: 'view', read: 'delivery/environments', what: 'targets an environment grid lists under its search' },
  'external.attention': { held: true, unit: 'item', scope: 'view', read: 'fleet/attention', what: 'attention items of one outside system on this page' },
  'externals.rows': { held: true, unit: 'row', scope: 'view', read: 'fleet/entities/external', what: 'outside systems the External systems fold lists' },
  'externals.unclaimed': { held: true, unit: 'outside system', scope: 'view', read: 'fleet/entities/external', what: 'outside systems no consumer claims, on this page' },
  'form.advanced': { held: true, unit: 'setting', scope: 'view', read: 'block/get', what: 'settings a form folds under Advanced' },
  'form.folded': { held: true, unit: 'setting', scope: 'view', read: 'block/get', what: 'settings a form folds under More settings' },
  'form.items': { held: true, unit: 'item', scope: 'view', read: 'block/get', what: 'items a list field holds in the form' },
  'gate.after': { held: true, unit: 'check', scope: 'view', read: 'delivery/environments', what: 'checks a gate draft runs after release' },
  'gate.steps': { held: true, unit: 'step', scope: 'view', read: 'delivery/environments', what: 'steps a gate draft turns off' },
  'gate.uses': { held: true, unit: 'environment', scope: 'view', read: 'delivery/environments', what: 'environments a gate draft is used in' },
  'history.groups': { held: true, unit: 'group', scope: 'view', read: 'fleet/history', what: 'groups one history page lists' },
  'impl.unlistedAccounts': { held: true, unit: 'account', scope: 'view', read: 'block/get', what: 'accounts an implementation plan does not list' },
  'inferred.agentDrafts': { held: true, unit: 'draft', scope: 'view', read: 'fleet/entities/service', what: 'unsigned declaration drafts an agent planned' },
  'inferred.parts': { held: true, unit: 'part', scope: 'view', read: 'fleet/entities/service', what: 'parts an inferred service drawing shows' },
  'offering.environments': { held: true, unit: 'environment', scope: 'view', read: 'fleet/entities/offering', what: 'environments an offering page lists' },
  'owner.problems': { held: true, unit: 'problem', scope: 'view', read: 'fleet/team', what: 'problems a team page lists beyond its to do list' },
  'owner.problemsRead': { held: true, unit: 'problem', scope: 'view', read: 'fleet/team', what: 'problems a team page read' },
  'owner.serviceGroup': { held: true, unit: 'service', scope: 'view', read: 'fleet/team', what: 'services of one group on a team page' },
  'owner.teamChoices': { held: true, unit: 'team', scope: 'view', read: 'fleet/team', what: 'teams an owner form offers past the first' },
  'owner.unknownDependencies': { held: true, unit: 'dependency', many: 'dependencies', scope: 'view', read: 'fleet/team', what: 'dependencies on services with no owner' },
  'person.teams': { held: true, unit: 'team', scope: 'view', read: 'fleet/people/x', what: 'teams that name a person' },
  'plan.checks': { held: true, unit: 'check', scope: 'view', read: 'block/get', what: 'checks a plan could not pass alone' },
  'plan.deltas': { held: true, unit: 'change', scope: 'view', read: 'block/get', what: 'changes a plan lists past the first' },
  'platform.built': { held: true, unit: 'block', scope: 'view', read: 'block/list', what: 'blocks built, as Build draws them' },
  'port.lines': { held: true, unit: 'consumer line', scope: 'view', read: 'diff', what: 'consumer lines a portability check lists' },
  'port.live': { held: true, unit: 'live resource', scope: 'view', read: 'diff', what: 'live resources a rebind touches' },
  'port.rebinds': { held: true, unit: 'rebind', scope: 'view', read: 'diff', what: 'rebinds a portability check lists' },
  'preview.runs': { held: true, unit: 'change', scope: 'view', read: 'block/preview/state', what: 'changes a preview runs' },
  'producer.uses': { held: true, unit: 'block', scope: 'view', read: 'block/list', what: 'blocks one producer renders' },
  'security.expiringSoon': { held: true, unit: 'exception', scope: 'view', read: 'fleet/overview', what: 'exceptions in force that expire soon' },
  'service.fixes': { held: true, unit: 'fix', scope: 'view', read: 'fleet/attention', what: 'fixes a service page offers' },
  'source.foundClusters': { held: true, unit: 'cluster', scope: 'view', read: 'sources', what: 'clusters a source setup found' },
  'source.instanceHits': { held: true, unit: 'instance', scope: 'view', read: 'sources', what: 'instances a Sources search keeps' },
  'source.limitations': { held: true, unit: 'limitation', scope: 'view', read: 'sources', what: 'limitations of one data source' },
  'stage.extraGates': { held: true, unit: 'extra gate', scope: 'view', read: 'delivery/environments', what: 'gates services add to a Stage' },
  'step.ladders': { held: true, unit: 'ladder', scope: 'view', read: 'delivery/environments', what: 'ladders that share one step' },
  'team.members': { held: true, unit: 'member', scope: 'view', read: 'fleet/team', what: 'members of one team' },
  'touched.shown': { held: true, unit: 'object', scope: 'view', read: 'block/list', what: 'objects a Touched search keeps' },
  'versions.listed': { held: true, unit: 'version', scope: 'view', read: 'fleet/versions', what: 'versions one list draws (an offering\'s engine)' },
  ...SHELL_FACTS,
  // ── the builder's, Build's and the pending drafts strip's (lane builder, data/builder/facts.ts) ──
  ...BUILDER_FACTS,
} as const satisfies Record<string, FactDef>;
export type FactKey = keyof typeof REGISTRY;
export const factDef = (k: FactKey): FactDef => REGISTRY[k] as FactDef;

// metricFact: the registry key of a metric (/api/stats metric name), so every tile, chart and drill of it carries one key
export const metricFact = (m: string): FactKey | undefined => (`metric.${m}` in REGISTRY ? (`metric.${m}` as FactKey) : undefined);

// ── the one reader ── fact(key, scope) for a served key (data/fact.svelte.ts); heldFigure for a held key
export { fact, factSaid, factN, factMore, type Fact, type FactScope as FactAt } from './fact.svelte.ts';
export type ServedKey = { [K in FactKey]: (typeof REGISTRY)[K] extends { served: true } ? K : never }[FactKey];
export type HeldKey = { [K in FactKey]: (typeof REGISTRY)[K] extends { held: true } ? K : never }[FactKey];
// heldFigure: the figure of a list one page holds and draws whole (a held key: the person's draft, a search's matches, a
// plan just asked for), under its key and unit; no server answers it, and only one component draws it (facts.held.test.ts)
export const heldFigure = <T>(key: HeldKey, rows: readonly T[]): { key: HeldKey; rows: readonly T[]; total: number; unit: string; known: true } => ({ key, rows, total: rows.length, unit: factDef(key).unit, known: true });
// heldSaid: a held figure in words, by its registered unit
export const heldSaid = (f: { key: HeldKey; total: number }): string => plural(f.total, factDef(f.key).unit, factDef(f.key).many);
// figSum: a registered sum from its parts' values: the only way a sum fact is computed (unknown when a part is)
export function figSum(k: FactKey, v: Partial<Record<FactKey, number | null>>): number | null {
  const parts = factDef(k).parts as readonly FactKey[] | undefined;
  if (!parts) return v[k] ?? null;
  const xs = parts.map((p) => v[p]);
  return xs.some((x) => x == null) ? null : xs.reduce<number>((a, x) => a + (x as number), 0);
}

// ── the builder's and Build's figures (round 7, R7-02) ──
type Rows<T> = readonly T[] | null | undefined;
export type Counted<T> = { rows: readonly T[]; total: number; unit: string; scope: string };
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
  const c = (s: string) => k.I.filter((x) => x.st === s).length;
  const words: [number, string][] = k.pc ? [[c('ok') + c('partial') + c('unknown'), 'installed'], [c('none'), 'missing']] : [[c('ok'), 'connected'], [c('partial'), 'partial'], [c('unknown'), 'Unknown'], [c('none') + c('found'), 'not connected']];
  const worst = c('partial') || (k.pc && c('none')) ? 'warn' : c('unknown') ? 'unknown' : c('ok') ? 'ok' : 'unknown';
  const reads = k.I.map((x) => x.read).filter((x): x is string => !!x).sort();
  return { n: k.I.length, text: words.filter(([v]) => v).map(([v, w]) => `${v} ${w}`).join(' · '), worst, read: reads.at(-1) };
}
export const srcTitle = (k: { t: string; pc?: boolean; I: readonly Inst[] }) => (k.pc ? `${k.t} · on ${k.I.filter((x) => x.st !== 'none').length} of ${plural(k.I.length, 'cluster')}` : k.I.length > 1 ? `${k.t} · ${k.I.length}` : k.t);
// registriesRead: the registries the Audit log read, of all it reads
export const registriesRead = <T extends { state: string }>(regs: Rows<T>) => (regs ?? []).filter((r) => r.state === 'read').length;
// byKey: how many rows hold each value of key (a lens's tabs)
export const byKey = <T, K extends string>(rows: Rows<T>, keys: readonly K[], of: (x: T) => string): Record<K, number> => Object.fromEntries(keys.map((k) => [k, (rows ?? []).filter((x) => of(x) === k).length])) as Record<K, number>;
// chainProblems: the events of an artifact chain drawn as a problem
export const chainProblems = <T>(rows: Rows<T>, isProblem: (x: T) => boolean) => (rows ?? []).filter(isProblem).length;
// newestSaid: an Audit section's ", newest K" when it shows K of its n events (fact audit.events), '' when it shows them all
export const newestSaid = (n: number, shown: Rows<unknown>) => (shown?.length && n > shown.length ? `, newest ${shown.length}` : '');
// verdictSums: the changes per newest gate verdict over a metric's buckets (clear, unverified, blocked) and their total, one
// sum for the chart's legend and its answer
export const verdictSums = (wk: Rows<{ c: number; u: number; b: number; t: number }>) => (wk ?? []).reduce((a, x) => ({ c: a.c + x.c, u: a.u + x.u, b: a.b + x.b, t: a.t + x.t }), { c: 0, u: 0, b: 0, t: 0 });
// costIn: the amounts of one currency, summed (fact cost.total: the tile, the treemap and the rows read it)
export const costIn = (xs: Rows<{ currency: string; amount: number }>, cur: string) => (xs ?? []).reduce((a, x) => a + (x.currency === cur ? x.amount : 0), 0);
// totalOf: a money or figure column's sum over the rows a lens draws, by the one sum rule
export const totalOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);

// the registered facts (factRegistry.ts): every registry key is a count fact, drawn wherever data-fact or data-fig names it
import type { Fact } from './factRegistry.ts';
export const FACTS: readonly Fact[] = (Object.keys(REGISTRY) as FactKey[]).map((id) => ({ id: `count.${id}`, kind: 'count', selector: 'data/facts.registry.ts#fact', read: REGISTRY[id].read, surfaces: [`data-fact=${id}`, `data-fig=${id}`] }));
