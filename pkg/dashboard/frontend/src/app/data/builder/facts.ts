// The builder's and Build's registry facts (round 11, lane builder; RC12): every figure a builder, Build page, iso drawing
// or the pending drafts strip draws, one key each, spread into the one count registry (data/facts.registry.ts REGISTRY)
// so facts.figures.test.ts and facts.property.test.ts hold them to the same rule as every other fact.
export const BUILDER_FACTS = {
  // R10-07 (RC46): the one pending figure: the drafts a page lists (the server's proposals and this browser's drafts of the
  // page's objects), the bar, the drawer, the send button and every Pending drafts heading alike (pendingDrafts)
  'drafts.pending': { served: true, unit: 'draft', scope: 'view', read: 'facts', what: 'pending drafts the caller sees (GET /api/block/drafts)' },
  'catalog.golden': { served: true, unit: 'golden path', scope: 'fleet', read: 'facts', what: 'golden paths the platform declares' },
  'environment.offerings': { served: true, unit: 'offering', scope: 'object', read: 'facts', what: 'offerings the published platform map makes available in one environment' },
  'golden.bundled': { served: true, unit: 'offering', scope: 'object', read: 'facts', what: 'offerings a golden path\'s dependencies request' },
  'agent.identities': { served: true, unit: 'identity', many: 'identities', scope: 'object', read: 'facts', what: 'identities one agent access names' },
  'starter.offerings': { served: true, unit: 'offering', scope: 'view', read: 'facts', what: 'starter offerings of one group (catalog/starter)' },
  'registry.referrers': { served: true, unit: 'referrer', scope: 'object', read: 'facts', what: 'referrers attached to one artifact (the Audit log)' },
  'settings.gated': { served: true, unit: 'environment', scope: 'fleet', read: 'facts', what: 'environments a Stage\'s vulnerability gate guards' },
} as const;
