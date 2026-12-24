// The builder's and Build's registry facts (round 11, lane builder; RC12): every figure a builder, Build page, iso drawing
// or the pending drafts strip draws, one key each, spread into the one count registry (data/facts.registry.ts REGISTRY)
// so facts.figures.test.ts and facts.property.test.ts hold them to the same rule as every other fact.
export const BUILDER_FACTS = {
  // R10-07 (RC46): the one pending figure: the drafts a page lists (the server's proposals and this browser's drafts of the
  // page's objects), the bar, the drawer, the send button and every Pending drafts heading alike (pendingDrafts)
  'drafts.pending': { served: true, unit: 'draft', scope: 'view', read: 'facts', what: 'pending drafts the caller sees (GET /api/block/drafts)' },
  'builder.changes': { held: true, unit: 'change', scope: 'object', read: 'drafts', what: 'objects the open draft of one service or the platform map changes against what is published (fields under them a sub-figure)' },
  'builder.connections': { held: true, unit: 'connection', scope: 'object', read: 'drafts', what: 'connections the open draft of one service adds or removes' },
  'catalog.golden': { served: true, unit: 'golden path', scope: 'fleet', read: 'facts', what: 'golden paths the platform declares' },
  'catalog.interfaces': { held: true, unit: 'interface', scope: 'fleet', read: 'block/list', what: 'interfaces the catalog holds, each with the adapters that build it' },
  'build.blocks': { held: true, unit: 'block', scope: 'view', read: 'block/list', what: 'blocks Build > Advanced lists under its search' },
  'environment.offerings': { served: true, unit: 'offering', scope: 'object', read: 'facts', what: 'offerings the published platform map makes available in one environment' },
  'golden.bundled': { served: true, unit: 'offering', scope: 'object', read: 'facts', what: 'offerings a golden path\'s dependencies request' },
  'agent.identities': { served: true, unit: 'identity', many: 'identities', scope: 'object', read: 'facts', what: 'identities one agent access names' },
  'starter.offerings': { served: true, unit: 'offering', scope: 'view', read: 'facts', what: 'starter offerings of one group (catalog/starter)' },
  'change.impact': { held: true, unit: 'service', scope: 'object', read: 'block/plan', what: 'services a planned change moves' },
  'exceptions.inForce': { held: true, unit: 'exception', scope: 'object', read: 'vulnerabilities', what: 'exceptions in force for one advisory' },
  'vex.inForce': { held: true, unit: 'VEX statement', scope: 'object', read: 'vulnerabilities', what: 'trusted VEX statements in force for one advisory' },
  'registry.referrers': { served: true, unit: 'referrer', scope: 'object', read: 'facts', what: 'referrers attached to one artifact (the Audit log)' },
  'settings.changed': { held: true, unit: 'setting', scope: 'person', read: 'settings', what: 'settings the person changed and has not published' },
  'settings.shown': { held: true, unit: 'setting', scope: 'view', read: 'settings', what: 'settings the Settings page shows under its tab or search' },
  'settings.gated': { served: true, unit: 'environment', scope: 'fleet', read: 'facts', what: 'environments a Stage\'s vulnerability gate guards' },
} as const;
