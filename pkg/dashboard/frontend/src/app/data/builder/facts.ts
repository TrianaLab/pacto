// The builder's and Build's registry facts (round 11, lane builder; RC12): every figure a builder, Build page, iso drawing
// or the pending drafts strip draws, one key each, spread into the one count registry (data/facts.registry.ts REGISTRY)
// so facts.figures.test.ts and facts.property.test.ts hold them to the same rule as every other fact.
export const BUILDER_FACTS = {
  // R10-07 (RC46): the one pending figure: the drafts a page lists (the server's proposals and this browser's drafts of the
  // page's objects), the bar, the drawer, the send button and every Pending drafts heading alike (pendingDrafts)
  'drafts.pending': { unit: 'draft', scope: 'view', read: 'drafts', what: 'drafts of the objects a page shows: proposals waiting for review and drafts in this browser not sent yet' },
  'builder.changes': { unit: 'change', scope: 'object', read: 'drafts', what: 'objects the open draft of one service or the platform map changes against what is published (fields under them a sub-figure)' },
  'builder.connections': { unit: 'connection', scope: 'object', read: 'drafts', what: 'connections the open draft of one service adds or removes' },
  'catalog.golden': { unit: 'golden path', scope: 'fleet', read: 'fleet/entities/offering', what: 'golden paths the platform declares' },
  'catalog.interfaces': { unit: 'interface', scope: 'fleet', read: 'block/list', what: 'interfaces the catalog holds, each with the adapters that build it' },
  'build.blocks': { unit: 'block', scope: 'view', read: 'block/list', what: 'blocks Build > Advanced lists under its search' },
  'environment.offerings': { unit: 'offering', scope: 'object', read: 'block/list', what: 'offerings available in one environment' },
  'golden.bundled': { unit: 'offering', scope: 'object', read: 'block/list', what: 'offerings one golden path bundles' },
  'agent.identities': { unit: 'identity', many: 'identities', scope: 'object', read: 'block/list', what: 'identities one agent access names' },
  'starter.offerings': { unit: 'offering', scope: 'view', read: 'catalog/starter', what: 'starter offerings of one group' },
  'change.impact': { unit: 'service', scope: 'object', read: 'block/plan', what: 'services a planned change moves' },
  'exceptions.inForce': { unit: 'exception', scope: 'object', read: 'vulnerabilities', what: 'exceptions in force for one advisory' },
  'vex.inForce': { unit: 'VEX statement', scope: 'object', read: 'vulnerabilities', what: 'trusted VEX statements in force for one advisory' },
  'registry.referrers': { unit: 'referrer', scope: 'object', read: 'registry', what: 'referrers attached to one artifact' },
  'settings.changed': { unit: 'setting', scope: 'person', read: 'settings', what: 'settings the person changed and has not published' },
  'settings.shown': { unit: 'setting', scope: 'view', read: 'settings', what: 'settings the Settings page shows under its tab or search' },
  'settings.gated': { unit: 'environment', scope: 'fleet', read: 'block/list', what: 'environments a gate guards' },
  // R11 (RC12): the figures the builder's pages drew with no key, each on its own fact now (facts.figures.debt.builder.ts is 0)
  'offering.consumers': { unit: 'service', scope: 'object', read: 'fleet/entities/offering', what: 'services that use one offering' },
  'environment.ladders': { unit: 'ladder', scope: 'object', read: 'block/list', what: 'ladders that step through one environment' },
  'environment.stages': { unit: 'Stage', scope: 'object', read: 'delivery/environments', what: 'Stages that deliver into one environment' },
  'create.picks': { unit: 'start', scope: 'object', read: 'fleet/entities/offering', what: 'starts one tab of a create flow offers (found, starter, interface)' },
  'create.kinds': { unit: 'kind', scope: 'fleet', read: 'fleet/entities/offering', what: 'kinds your clusters can create that a producer defines' },
  'create.releases': { unit: 'release', scope: 'fleet', read: 'fleet/entities/workload', what: 'running releases Pacto reads, paged' },
  'teams.all': { unit: 'team', scope: 'fleet', read: 'fleet/teams', what: 'teams Pacto knows' },
  'builder.palette': { unit: 'item', scope: 'view', read: 'fleet/entities/offering', what: 'items one group of the builder\'s Add list holds' },
  'builder.services': { unit: 'service', scope: 'fleet', read: 'fleet/overview', what: 'services a builder can connect to, of the whole fleet' },
  'builder.previewRuns': { unit: 'change', scope: 'object', read: 'block/preview', what: 'changes a preview of one draft runs' },
  'registry.hidden': { unit: 'event', scope: 'object', read: 'registry', what: 'registry events that name a service outside your view' },
  'registry.versions': { unit: 'version', scope: 'object', read: 'registry', what: 'versions one repository holds' },
  'repo.runs': { unit: 'run', scope: 'object', read: 'fleet/entities?kinds=repository', what: 'CI runs one repository recorded' },
  'cve.revisions': { unit: 'revision', scope: 'object', read: 'fleet/affected', what: 'affected revisions of one advisory past the first page' },
  'risks.accepted': { unit: 'exception', scope: 'fleet', read: 'vulnerabilities', what: 'accepted risks (exceptions) in force across the fleet' },
} as const;
