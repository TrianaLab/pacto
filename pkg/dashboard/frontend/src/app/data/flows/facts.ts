// The flows lane's registry facts (round 11, lane flows; RC12): every figure the Audit sections, offerings, golden paths and
// environment create draw, one key each, spread into the one count registry (data/facts.registry.ts REGISTRY) so
// facts.figures.test.ts and facts.property.test.ts hold them to the same rule as every other fact.
export const FLOWS_FACTS = {
  'audit.read': { unit: 'event', scope: 'view', read: 'audit', what: 'events an Audit section reads of audit.events, and the subjects it reads them from' },
  'audit.hidden': { unit: 'event', scope: 'view', read: 'audit', what: 'events about the objects in scope that your role may not read (the server\'s hidden count)' },
  'golden.created': { unit: 'service', scope: 'object', read: 'fleet/entities/golden-path', what: 'services created from one golden path that you can see (createdServices.total)' },
  'environment.stages': { unit: 'Stage', scope: 'object', read: 'block/list', what: 'Stages the platform map places in one environment rung' },
} as const;
