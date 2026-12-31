// The count registry (unified audit round 10, S0, lane sources; RC12 RC13 RC23). Every figure the dashboard shows (a
// heading, badge, chip, tab, tile, toast, row, drill, metric, the palette, a Home lens, a To do sum, a live region) and the
// CLI and MCP fleet summaries (`pacto fleet`, pacto_fleet_status) maps to exactly ONE named fact here. A fact has:
//   - one server source (read): the one data/api read it is computed from, keyed per snapshot and memoized per revision
//     (data/core.ts cached); its aggregate is computed server-side and paged at the 10k-service scale;
//   - one definition (what: the filter, window and scope it counts) and its scope; its unit is the server's alone (the
//     fact answer's unit, pkg/facts), never a second copy here (convergence round 4, item 17);
//   - one reader: a SERVED fact (served: true) is computed by one Go function per key (pkg/facts) from the fleet snapshot and
//     the run records, served at GET /api/facts and read by the CLI (`pacto fleet facts`) and MCP (pacto_fleet_facts) too;
//     the client reads it with fact(key, scope) (data/fact.svelte.ts), which takes no rows and no total, so a heading and
//     the list it opens are one answer and a team's figure is a subset of the fleet's (tests/factstest);
//   - there is no second tier (convergence round 1, item 2): a list only one page holds (the person's draft, a search box's
//     matches, a plan just asked for) is listed with no figure, or its figure is a served key; nothing counts it here.
// A surface shows a fact through <Num fact="key"> (data-fact=key) or figAttrs(key) (data-fig=key); the static detector
// (facts.figures.test.ts) fails a figure drawn without a key, tests/factstest (Go, over the real handlers) holds every surface of one fact to one
// number on the demo and the scale fixtures, and facts.arch.test.ts bans every generic counting helper (countOf, countWhere,
// sumOf, listSaid, counted, rowsFig, whereFig, todoFigs, decideFig and the like) everywhere, data/ included, with no allowlist. The duplicate selector modules of rounds 6 to 9 (data/shell/figures.ts, data/ax/figures.ts,
// data/builder/counts.ts, data/flows/counts.ts, views/ops/ops.ts countWhere/srcAgg/srcTitle) collapsed into this file.
import { plural } from '../kit/kit.ts';
import { sevOf, findingTri } from './verdict.ts';
import { toneOf, wordOf } from './states.ts';
import type { Catalog, Off } from './api/offerings.ts';
import type { ServiceNames } from './api/entity.ts';
import type { PlatformMap } from './api/arrives.ts';
// the shell lane's page facts (data/shell/facts.ts), one registry with the fleet's
import { SHELL_FACTS } from './shell/facts.ts';
import { SAYS } from './facts.says.ts';
import { BUILDER_FACTS } from './builder/facts.ts';

export type FactScope = 'person' | 'view' | 'fleet' | 'object';
// says: the words a figure of the key counts by, one and many, where the server's unit names a thing several keys count
// (data/facts.says.ts, a leaf the facts client reads at load): every figure and sentence of the key says them
// person (R17-04, RC02): the answer depends on who reads it (pkg/facts Def.PersonScoped: its addressed relation in testdata/facts-relations.json):
// a figure of it is the reader's own and is drawn only in a sentence addressed to them; every other key is the fleet's
export type FactDef = { scope: FactScope; order?: number; what: string; read: string; parts?: readonly string[]; served: true; person?: true; says?: readonly [one: string, many: string] };

// The registry. read names the server operation (GET path) the fact is computed from; the same path serves the CLI and MCP
// for the fleet facts. A fact with parts is their sum, served whole by pkg/facts (todo.own, todo.view) and read with fact().
export const REGISTRY = {
  // ── round 13 (lane facts): the Data sources and Clusters figures, the Settings search, the chain and drill rows ──
  'clusters.listed': { served: true, scope: 'fleet', read: 'facts', what: 'clusters of the one clusters read: the hub, each member and each found one' },
  'clusters.pending': { served: true, scope: 'fleet', read: 'facts', what: 'members of the clusters read that wait for a person to approve them' },
  'clusters.found': { served: true, scope: 'fleet', read: 'facts', what: 'clusters the hub\'s managers name that no member is' },
  'clusters.members': { served: true, scope: 'fleet', read: 'facts', what: 'member clusters of the clusters read, joined or pending' },
  'clusters.joined': { served: true, scope: 'fleet', read: 'facts', what: 'the hub and the approved members of the clusters read' },
  'service.claims': { served: true, scope: 'object', read: 'facts', what: 'each offering one service claims, with its provisioning phase, tone and word' },
  'sources.connected': { served: true, scope: 'fleet', read: 'facts', what: 'data sources that answered (the snapshot\'s sourceCounts available)' },
  'sources.down': { served: true, scope: 'fleet', read: 'facts', what: 'data sources that did not answer in full, by name (sources.fleet less sources.connected)' },
  'source.namespaces': { served: true, scope: 'object', read: 'facts', what: 'namespaces one data source read that the reader may see, every one' },
  // ── the reader's own to-dos (the Home badge), and the to-dos a page lists ──
  'todo.own': { served: true, person: true, scope: 'person', order: 0, read: 'facts', what: 'your To decide: everything that waits for your answer', parts: ['todo.own.decide', 'todo.own.drafts'] },
  'todo.own.decide': { served: true, person: true, scope: 'person', order: 1, read: 'facts', what: 'decisions that wait for you' },
  'todo.own.drafts': { served: true, person: true, scope: 'person', order: 2, read: 'facts', what: 'drafts that wait for you to publish or confirm' },
  'todo.view': { served: true, person: true, scope: 'view', order: 0, read: 'facts', what: 'To decide on this page: its decisions and its drafts', parts: ['todo.decide', 'todo.drafts'] },
  'todo.decide': { served: true, person: true, scope: 'view', order: 1, read: 'facts', what: 'decisions waiting for you' },
  'todo.drafts': { served: true, person: true, scope: 'view', order: 2, read: 'facts', what: 'drafts waiting for you to publish or confirm' },
  // the problems the reader fixes: the Problems lens's and the service page's list, never part of To decide (#706 C8)
  'todo.fix': { served: true, person: true, scope: 'view', read: 'facts', what: 'problems to fix', says: SAYS['todo.fix'] },
  // #706 B8: the published services with no Stage, each with where it is delivered first (Delivery's Not delivered yet)
  'services.undelivered': { served: true, scope: 'view', read: 'facts', what: 'published services no Stage delivers yet, each with its first environment' },
  // a To do step's reach: the repositories a CI step goes in, in the page's scope (R9-01: never the whole fleet's)
  'repositories.inScope': { served: true, scope: 'view', read: 'facts', what: 'repositories the services in scope are built from' },
  'todo.repositories': { served: true, scope: 'view', read: 'facts', what: 'repositories in scope with no CI connected: Home\'s next action' },
  'services.noRepository': { served: true, scope: 'view', read: 'facts', what: 'services with a contract no repository names, so whether they have CI is unknown' },
  // ── the fleet map's services (Home, the graph, a team, a domain, Group by) ──
  'services': { served: true, scope: 'view', order: 0, read: 'facts', what: 'services in scope, declared and inferred: a team\'s, a domain\'s, a cluster\'s and an environment\'s services in their scope (object: a search, part of a name; the Show filter of a list is the key it lists, services, services.problem or services.inferred)', parts: ['services.declared', 'services.inferred'] },
  'services.declared': { served: true, scope: 'view', order: 1, read: 'facts', what: 'services with a contract' },
  'services.inferred': { served: true, scope: 'view', order: 2, read: 'facts', what: 'services Pacto found running with no contract (object: a search, part of a name)' },
  'services.unowned': { served: true, scope: 'fleet', read: 'facts', what: 'services no revision declares an owner of (the No owner lens)' },
  'services.external': { served: true, scope: 'view', order: 3, read: 'facts', what: 'outside systems the services call' },
  // a service counts once at its worst open finding (the map's node mark), so a header, a filter and a plate agree
  'services.error': { served: true, scope: 'view', read: 'facts', what: 'services whose worst open finding is an error' },
  'services.warning': { served: true, scope: 'view', read: 'facts', what: 'services whose worst open finding is a warning' },
  // Group by environment: services per environment, each service once per environment it runs in (never its targets)
  'services.problem': { served: true, scope: 'view', read: 'facts', what: 'services whose worst open finding is an error or a warning (services.error plus services.warning; object: a search, part of a name)', parts: ['services.error', 'services.warning'], says: SAYS['services.problem'] },
  'findings.error': { served: true, scope: 'view', read: 'facts', what: 'open findings in scope whose severity is error (a drill\'s fleet level)' },
  'findings.open': { served: true, scope: 'view', read: 'facts', what: 'open findings in scope, paged (first N of M, never a 500 cap)' },
  match: { served: true, scope: 'view', order: 1, read: 'facts', what: 'of what Pacto can observe matches its contract' },
  complete: { served: true, scope: 'view', order: 2, read: 'facts', what: 'of judged services fully described' },
  // ── the offering catalog ──
  'offerings.declared': { served: true, scope: 'person', order: 0, read: 'facts', what: 'offerings the platform declares', parts: ['offerings.requestable', 'offerings.unavailable'] },
  'offerings.requestable': { served: true, scope: 'person', order: 1, read: 'facts', what: 'offerings you can add to your services' },
  'offerings.unavailable': { served: true, scope: 'person', order: 2, read: 'facts', what: 'declared offerings you cannot add' },
  'offerings.found': { served: true, scope: 'person', order: 3, read: 'facts', what: 'offerings Pacto found running with no declaration' },
  'offerings.notAvailable': { served: true, scope: 'person', read: 'facts', what: 'offerings you cannot add: the declared ones you may not add, then what Pacto found running (the Not available to you fold)', parts: ['offerings.unavailable', 'offerings.found'] },
  'offerings.all': { served: true, scope: 'person', read: 'facts', what: 'every offering the catalog lists: the ones you can add, then the ones under Not available to you (the count sentence\'s total)', parts: ['offerings.requestable', 'offerings.notAvailable'] },
  // ── teams and domains ──
  // ── platform: ladders, Stages, environments (Build, the platform map, Delivery) ──
  ladders: { served: true, scope: 'view', read: 'facts', what: 'ladders the platform map publishes (Show all, Build and the ladder list alike); under a team scope the ones that team follows (Delivery Now\'s "3 of 7")' },
  'delivery.stages': { served: true, scope: 'view', read: 'facts', what: 'Stages delivering the services in scope: a team\'s, a domain\'s and an environment\'s Stages in their scope (the Delivery box and its panel, the team page and the Build path alike)' },
  // (R11, lane ax) Delivery's own figures: a station's places, the temporary environments, the changes in one environment,
  // the changes waiting on Delivery Now and the newest versions listed
  'delivery.targets': { served: true, scope: 'view', read: 'facts', what: 'places (a member cluster, else a namespace here) the Stages of one environment run on (the station, its panel and its node alike)' },
  'delivery.temporary': { served: true, scope: 'view', read: 'facts', what: 'temporary environments the Stages run in (the side node and the temporary panel alike)' },
  'delivery.envChanges': { served: true, scope: 'view', read: 'facts', what: 'version changes on their way into one environment' },
  'environment.verifiedToday': { served: true, scope: 'object', read: 'facts', what: 'promotions verified into one environment since the start of today (the live map\'s station)' },
  'delivery.waiting': { served: true, person: true, scope: 'view', read: 'facts', what: 'changes stopped on their way: a failed change, a Stage a pause, failure, freeze or auto-hold holds, a candidate a plan refuses, what you asked for that somebody else decides (Delivery Now\'s Waiting heading and its rows)' },
  'delivery.moving': { served: true, scope: 'view', read: 'facts', what: 'changes on their way and not waiting for a person: planned, applying or verifying (Delivery Now\'s Moving now heading and its rows)' },
  'delivery.candidates': { served: true, scope: 'view', read: 'facts', what: 'production Stages with a newer candidate and nothing holding them' },
  'platform.environments': { served: true, scope: 'fleet', read: 'facts', what: 'environments the platform map declares' },
  'platform.gates': { served: true, scope: 'fleet', read: 'facts', what: 'gates the platform map\'s blocks declare' },
  // ── data sources and clusters ──
  'clusters.fleet': { served: true, scope: 'fleet', order: 0, read: 'facts', what: 'clusters Pacto reads (the Clusters tab and its card alike)' },
  'sources.fleet': { served: true, scope: 'fleet', order: 0, read: 'facts', what: 'data sources connected' },
  'touched.byRelation': { served: true, scope: 'fleet', read: 'facts', what: 'objects Pacto touches, per relation (managed, adopted, wrapped, observed)' },
  repositories: { served: true, scope: 'fleet', read: 'facts', what: 'repositories Pacto reads (the Repositories tab heading and its pager alike)' },
  // ── security ──
  'cve.consumers': { served: true, scope: 'object', read: 'facts', what: 'services that consume an affected revision (every one drawn)' },
  'cve.missingSbom': { served: true, scope: 'object', read: 'facts', what: 'services an advisory cannot be judged on for want of an SBOM, each once' },
  'security.unknown': { served: true, scope: 'view', read: 'facts', what: 'running services whose revision reads unknown (no SBOM or no fresh scan), never clean' },
  'sbom.missing': { served: true, scope: 'view', read: 'facts', what: 'services with no SBOM, whose exposure is unknown' },
  // ── the Audit log: one scope rule for the Audit page, a team, a domain and every Audit section ──
  'audit.registries': { served: true, scope: 'fleet', read: 'facts', what: 'registries the Audit log reads' },
  'audit.registriesRead': { served: true, scope: 'fleet', read: 'facts', what: 'registries the Audit log read in full' },
  'audit.registriesUnread': { served: true, scope: 'fleet', read: 'facts', what: 'registries the Audit log could not read in full: their events are unknown' },
  // object: the page's filters as get-audit's query string, the very read the page lists; the parts share it, so the whole
  // and its parts are one request and one read of the log, and the legend adds up to the heading at every moment
  'audit.events': { served: true, scope: 'object', order: 0, read: 'facts', what: 'events the Audit log\'s filters select (its heading, its export count and every Audit section\'s total)', parts: ['audit.events.pub', 'audit.events.ok', 'audit.events.op', 'audit.events.warn', 'audit.events.err', 'audit.events.neutral'] },
  'audit.events.pub': { served: true, scope: 'object', order: 1, read: 'facts', what: 'events published, signed, imported or evidence, of those the Audit log\'s filters select' },
  'audit.events.ok': { served: true, scope: 'object', order: 2, read: 'facts', what: 'events approved, promoted or provisioned, of those the Audit log\'s filters select' },
  'audit.events.op': { served: true, scope: 'object', order: 3, read: 'facts', what: 'events restarted, scaled, frozen, backed up or restored, of those the Audit log\'s filters select' },
  'audit.events.warn': { served: true, scope: 'object', order: 4, read: 'facts', what: 'events waiting, emergency access or changed without a plan, of those the Audit log\'s filters select' },
  'audit.events.err': { served: true, scope: 'object', order: 5, read: 'facts', what: 'events refused, of those the Audit log\'s filters select' },
  'audit.events.neutral': { served: true, scope: 'object', order: 6, read: 'facts', what: 'events retired, deleted or of any other action, of those the Audit log\'s filters select' },
  // ── metrics: one windowed, scoped fact per metric over joined promote, decision, approval, rollback, publish and backup
  // records (/api/stats); tile, chart end label, drill total and every kit/Metrics section read it ──
  'metric.promotions': { served: true, scope: 'view', read: 'facts', what: 'promotions in the window and scope' },
  'metric.leadTime': { served: true, scope: 'view', read: 'facts', what: 'median lead time of the promotions in the window and scope (its denominator is metric.promotions)' },
  'metric.changeFailures': { served: true, scope: 'view', read: 'facts', what: 'changes that failed or rolled back, of the promotions' },
  'metric.backups': { served: true, scope: 'view', read: 'facts', what: 'backup runs (scheduled and Back up now) in the window and scope, as the data box lists them' },
  'metric.held': { served: true, scope: 'view', read: 'facts', what: 'operations that waited on a person' },
  'metric.changes': { served: true, scope: 'view', read: 'facts', what: 'contract changes checked in the window and scope' },
  'metric.blocked': { served: true, scope: 'view', read: 'facts', what: 'changes a gate blocked in the window and scope' },
  'metric.breaking': { served: true, scope: 'view', read: 'facts', what: 'changes a diff or impact run caught BREAKING in the window and scope' },
  'metric.breakingByService': { served: true, scope: 'view', read: 'facts', what: 'the services whose breaking changes Pacto caught in the window, most first, with how many' },
  'metric.consumersProtected': { served: true, scope: 'view', read: 'facts', what: 'consumers the blocked changes of the window held back, one row per consumer' },
  'metric.consumersUnchecked': { served: true, scope: 'view', read: 'facts', what: 'consumers of the blocked changes no impact run could check, one row per consumer' },
  'metric.clear': { served: true, scope: 'view', read: 'facts', what: 'changes whose newest gate verdict is clear, in the window and scope' },
  'metric.unverified': { served: true, scope: 'view', read: 'facts', what: 'changes whose newest gate verdict is unverified, in the window and scope' },
  // ── the CLI and MCP fleet summary (pacto fleet, pacto_fleet_status) ──
  'fleet.status': { served: true, scope: 'fleet', read: 'facts', what: 'the services each installation holds, from fleet.Query.Status: Home\'s Installations, pacto fleet status and pacto_fleet_status read it' },
  // ── round 12 (lane facts): the served facts of the RC10, RC06, RC02 and RC46 records (pkg/facts) ──
  'starter.groups': { served: true, scope: 'fleet', read: 'facts', what: 'groups of the starter catalog that hold an offering' },
  'stages.paused': { served: true, scope: 'view', read: 'facts', what: 'Stages whose promoter is paused' },
  'stages.frozen': { served: true, scope: 'view', read: 'facts', what: 'Stages that are frozen' },
  'stages.waiting': { served: true, person: true, scope: 'view', read: 'facts', what: 'Stages with a change waiting for you' },
  // RC02: the decisions waiting for a person, whoever they wait for (the fleet's, never the reader's To do)
  'decisions.waiting': { served: true, scope: 'view', read: 'facts', what: 'decisions waiting for a person' },
  // RC02: the problems in scope their owners fix, whoever reads them (never the reader's To do): a view-only person's Fix list
  'problems.open': { served: true, scope: 'view', read: 'facts', what: 'problems their owners fix', says: SAYS['problems.open'] },
  'status.perEnv': { served: true, scope: 'object', read: 'facts', what: 'one resolved status per environment of one service ("prod: NonCompliant")' },
  'person.actions': { served: true, person: true, scope: 'object', read: 'facts', what: 'what the caller may ask for on one Stage (<service>/<environment>)' },
  'person.refused': { served: true, person: true, scope: 'object', read: 'facts', what: 'what the caller may not ask for on one Stage, each with why' },
  'drafts.review': { served: true, person: true, scope: 'person', read: 'facts', what: 'pending drafts the caller may publish' },
  'domain.calledBy': { served: true, scope: 'object', read: 'facts', what: 'domains whose services call one domain\'s' },
  'domain.calls': { served: true, scope: 'object', read: 'facts', what: 'domains one domain\'s services call' },
  // ── round 12 (lane facts): the figures each page draws from its own server answer, keyed so a second surface is held to one number ──
  'offering.consumers': { served: true, scope: 'object', read: 'facts', what: 'services that use one offering' },
  'services.staged': { served: true, scope: 'view', read: 'facts', what: 'services with a Stage in one environment (what a gate into it would hold)' },
  'gate.stages': { served: true, scope: 'object', read: 'facts', what: 'Stages into one environment that declare one gate kind' },
  'findings.health': { served: true, scope: 'view', read: 'facts', what: 'health findings in scope' },
  'findings.unowned': { served: true, scope: 'view', read: 'facts', what: 'findings of no owner in scope (Home\'s context pillar)' },
  'findings.outOfRange': { served: true, scope: 'view', read: 'facts', what: 'dependencies out of their declared range in scope (Home\'s impact pillar)' },
  // a drill's four-state tally (object: the drill key): the distinct findings of its subject by the state each draws
  'drill.error': { served: true, scope: 'object', read: 'facts', what: 'distinct findings of a drill\'s subject that draw as a problem' },
  'drill.warning': { served: true, scope: 'object', read: 'facts', what: 'distinct findings of a drill\'s subject that draw as a warning' },
  'drill.unknown': { served: true, scope: 'object', read: 'facts', what: 'distinct findings of a drill\'s subject Pacto cannot tell (their evidence)' },
  'drill.ok': { served: true, scope: 'object', read: 'facts', what: 'distinct findings of a drill\'s subject that are suggestions' },
  'golden.services': { served: true, scope: 'object', read: 'facts', what: 'services created from one golden path' },
  'gate.holdsNow': { served: true, scope: 'view', read: 'facts', what: 'decisions waiting for a person to move a change into one environment (a gate into it keeps them waiting now)' },
  'service.versionStates': { served: true, scope: 'object', read: 'facts', what: 'versions of one service, each with its one state (running, next, older, unpublished) where it runs and its revision key: a service\'s one version list (B7)' },
  'service.stages': { served: true, scope: 'object', read: 'facts', what: 'Stages of one service (a drill and its page)' },
  'externals.unclaimed': { served: true, scope: 'view', read: 'facts', what: 'outside systems no declared contract claims' },
  'security.expiringSoon': { served: true, scope: 'view', read: 'facts', what: 'exceptions in force that expire within 7 days' },
  'step.evaluation': { served: true, scope: 'object', read: 'facts', what: 'the one record of the step into a service\'s environment (<service>/<environment>): found, tone, the target that sets it, freeze, pause, versions it runs, its gates and their results, the approvals recorded and who the change reaches' },
  'stage.targets': { served: true, scope: 'object', read: 'facts', what: 'each Stage of a service in one environment with its tone and why' },
  'ladders.services': { served: true, scope: 'object', read: 'facts', what: 'services with a Stage on any of some ladders (whom a change to them reaches)' },
  'team.unknownDependencies': { served: true, scope: 'object', read: 'facts', what: 'dependencies between a team\'s services and services no team owns (object: <owner key>|callers or |callees)' },
  'team.members': { served: true, scope: 'object', read: 'facts', what: 'members of one team (object: its owner key), as its page lists them' },
  'step.ladders': { served: true, scope: 'object', read: 'facts', what: 'ladders that share one step' },
  // one contract change's portability (object: <service key>|<from revision key>|<to revision key>), as its impact lists it
  'impact.rebinds': { served: true, scope: 'object', read: 'facts', what: 'producers.yaml paths whose adapter one contract change replaces' },
  'impact.portLines': { served: true, scope: 'object', read: 'facts', what: 'consumer configurations one contract change leaves non-portable or reaches' },
  ...SHELL_FACTS,
  // ── the builder's, Build's and the pending drafts strip's (lane builder, data/builder/facts.ts) ──
  ...BUILDER_FACTS,
} as const satisfies Record<string, FactDef>;
// R17 rule 7: the relations between keys are the server's (pkg/facts Relations, testdata/facts-relations.json); a sum's parts
// here are held to its declaration there (facts.registry.test.ts), and the behavioural detector reads that list itself
export type FactKey = keyof typeof REGISTRY;
export const factDef = (k: FactKey): FactDef => REGISTRY[k] as FactDef;

// ── one figure, one place (maintainer decision 2026-12-29) ── every key is counted on ONE screen, its home (pkg/facts
// homes.go, written to testdata/facts-homes.json by TestHomesGolden). Every other screen links there with no number, or
// draws the identical fact (same key and scope) through FactFig; fact-divergence rule 8 holds the rendered pages to it
import HOMES_JSON from './testdata/facts-homes.json' with { type: 'json' };
import { pageKey } from '../pageKey.ts';
export const HOMES: Readonly<Record<string, string>> = HOMES_JSON;
export const homeOf = (k: FactKey): string => HOMES[k];
// atHomeOf: whether a page's address shows key's home, by the router's one same-page rule (pageKey: a page's tabs are that
// page, its query its filter; a home's ":name" is any one object, a trailing "*" any rest): a shared component (Delivery's
// environment panel, drawn on Delivery and on Build's map) draws a figure only where the key is counted
const segsOf = (hash: string) => pageKey(hash.replace(/^#/, '').split('?')[0] || '/').split('/');
export const atHomeOf = (k: FactKey, path: string): boolean => { const h = HOMES[k]; if (!h) return false; const a = segsOf(path), b = segsOf(h); const rest = b.at(-1) === '*' && b.length > 1;
  if (rest) b.pop(); return (rest ? a.length >= b.length : a.length === b.length) && b.every((s, i) => s === a[i] || (s.startsWith(':') || s === '*') && !!a[i]); };

// metricFact: the registry key of a metric (/api/stats metric name), so every tile, chart and drill of it carries one key
export const metricFact = (m: string): FactKey | undefined => (`metric.${m}` in REGISTRY ? (`metric.${m}` as FactKey) : undefined);

// ── the one reader ── fact(key, scope) for every key (data/fact.svelte.ts)
export { fact, factSaid, factMore, type Fact, type FactKnown, type FactScope as FactAt } from './fact.svelte.ts';
export type ServedKey = { [K in FactKey]: (typeof REGISTRY)[K] extends { served: true } ? K : never }[FactKey];

// ── the builder's and Build's figures (round 7, R7-02) ──
type Rows<T> = readonly T[] | null | undefined;
export type Counted<T> = { rows: readonly T[]; total: number; unit: string; scope: string };

// ── the flows' figures (round 6, R6-04) ──
// ── a drill's figure (R7-13, R8-12, RC21): the one count a drill shows of what it lists, from one classification per row,
// so the text and the drawing's row labels cannot disagree ──
type Sev = { severity?: string | null; category?: string };
export type RowClass = 'err' | 'warn' | 'unknown' | 'ok';
export const checkClass = (severity?: string | null): RowClass => toneOf('severity.rank', severity) as RowClass;
// R10-05: a finding listed in a drill is never labelled OK; an info finding is a suggestion, in the tally and on its edge:
// a check's and a finding's word are the server's (pkg/facts States tone.check, tone.finding, RC06)
const findingClass = (it: Sev): RowClass => { const x = it as Parameters<typeof sevOf>[0]; return toneOf('tri.tone', findingTri(x)) === 'ok' ? 'ok' : sevOf(x); };
// drillRows: each row a drill lists, classified once (its tone and its word), so the drawing's row labels and the figure
// the drill words from these rows (RenderDrill) cannot disagree; it counts nothing
export function drillRows(items: readonly Sev[], checks: readonly Sev[], runtime: boolean): { cls: RowClass; word: string }[] {
  if (runtime) return checks.map((c) => { const cls = checkClass(c.severity); return { cls, word: wordOf('tone.check', cls) }; });
  return items.map((it) => { const cls = findingClass(it); return { cls, word: wordOf('tone.finding', cls) }; });
}

// the registered facts (factRegistry.ts): every registry key is a count fact, drawn wherever data-fact or data-fig names it
import type { Fact } from './factRegistry.ts';
export const FACTS: readonly Fact[] = (Object.keys(REGISTRY) as FactKey[]).map((id) => ({ id: `count.${id}`, kind: 'count', selector: 'data/facts.registry.ts#fact', read: REGISTRY[id].read, surfaces: [`data-fact=${id}`, `data-fig=${id}`] }));
