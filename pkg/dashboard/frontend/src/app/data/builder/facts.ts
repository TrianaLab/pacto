// The builder's and Build's registry facts (round 11, lane builder; RC12): every figure a builder, Build page, iso drawing
// or the pending drafts strip draws, one key each, spread into the one count registry (data/facts.registry.ts REGISTRY)
// so facts.figures.test.ts and facts.registry.test.ts hold them to the same rule as every other fact.
export const BUILDER_FACTS = {
  // R10-07 (RC46): the one pending figure: the drafts a page lists (the server's proposals and this browser's drafts of the
  // page's objects), the bar, the drawer, the send button and every Pending drafts heading alike (pendingDrafts)
  'drafts.pending': { served: true, scope: 'person', read: 'facts', what: 'pending drafts the caller sees (GET /api/block/drafts)' },
  'catalog.golden': { served: true, scope: 'fleet', read: 'facts', what: 'golden paths the platform declares' },
  'environment.offerings': { served: true, scope: 'object', read: 'facts', what: 'offerings the published platform map makes available in one environment' },
  'golden.bundled': { served: true, scope: 'object', read: 'facts', what: 'offerings a golden path\'s dependencies request' },
  // R17-12: every agent (a service exposing tools) with the autonomy level of each of its Stages (Build › The platform › Agent access)
  'agents.autonomy': { served: true, scope: 'fleet', read: 'facts', what: 'every agent and the autonomy level of each of its Stages' },
  'agent.identities': { served: true, scope: 'object', read: 'facts', what: 'identities one agent access names' },
  'starter.offerings': { served: true, scope: 'object', read: 'facts', what: 'starter offerings of one group (catalog/starter)' },
  'registry.referrers': { served: true, scope: 'object', read: 'facts', what: 'referrers attached to one artifact (the Audit log)' },
  'registry.held': { served: true, scope: 'object', read: 'facts', what: 'the published revision the registry index holds of one service (object: its name): declare, the builder\'s Add list and the route panel read it' },
  'settings.gated': { served: true, scope: 'fleet', read: 'facts', what: 'environments a Stage\'s vulnerability gate guards' },
} as const;
