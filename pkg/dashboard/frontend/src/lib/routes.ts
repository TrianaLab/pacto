/**
 * The route registry: what each page is called and for. Its own module, so its words load
 * with the pages that read them, never in the first download.
 */
import type { Route } from './router.ts';

export interface RouteInfo {
  /** The page title (the h1 of a list page). */
  title: string;
  /** The one-line purpose under the title. */
  purpose: string;
  /** The sidebar item lit on this page (nav.ts); entity pages light theirs by kind. */
  nav?: string;
  /** The route of the approved mockup that draws it. */
  mockup: string;
  /** The same answer from a terminal and an agent (views.yaml cli and mcp). */
  cli?: string;
  mcp?: string;
}

/**
 * ROUTE_REGISTRY is the one place a page reads its title, its purpose line and the
 * sidebar item it belongs to (508-S9 Prerequisite (a) names it). views.test.ts keeps
 * it total over Route['view'] and equal to views.yaml.
 */
export const ROUTE_REGISTRY: Record<Route['view'], RouteInfo> = {
  'fleet-overview': { title: 'Home', purpose: 'What needs you, and the fleet grouped by domain, team or cluster.', nav: 'overview', mockup: '#/', cli: 'fleet overview', mcp: 'pacto_fleet_overview' },
  me: { title: 'Home', purpose: 'Home scoped to you.', nav: 'overview', mockup: '#/me', cli: 'fleet attention', mcp: 'pacto_fleet_attention' },
  fleet: { title: 'Fleet map', purpose: 'Every service and how it connects, full screen.', nav: 'overview', mockup: '#/graph', cli: 'fleet map', mcp: 'pacto_fleet_map' },
  'fleet-services': { title: 'Services', purpose: 'Every service and external system Pacto knows.', nav: 'overview', mockup: '#/services', cli: 'fleet search', mcp: 'pacto_fleet_search' },
  'fleet-externals': { title: 'External systems', purpose: 'The systems your services call that Pacto does not check.', nav: 'overview', mockup: '#/services?tab=externals', cli: 'fleet entities', mcp: 'pacto_fleet_entities' },
  'fleet-owners': { title: 'Owners', purpose: 'Who owns what.', nav: 'overview', mockup: '#/owners', cli: 'fleet entities', mcp: 'pacto_fleet_entities' },
  'fleet-domains': { title: 'Domains', purpose: 'How business domains depend on each other.', nav: 'overview', mockup: '#/domains', cli: 'fleet entities', mcp: 'pacto_fleet_entities' },
  'fleet-entity-list': { title: 'Revisions and targets', purpose: 'Every contract revision or operational target, filtered.', nav: 'overview', mockup: '#/services/invoices/contract', cli: 'fleet versions', mcp: 'pacto_fleet_versions' },
  'fleet-entity': { title: 'Entity', purpose: 'One entity, its status and what it relates to.', mockup: '#/services/invoices', cli: 'fleet entity', mcp: 'pacto_fleet_entity' },
  changes: { title: 'Check a change', purpose: 'What a change breaks before it ships.', nav: 'overview', mockup: '#/changes', cli: 'impact', mcp: 'pacto_impact' },
  'fleet-feed': { title: 'Change feed', purpose: 'What changed in the last 24 hours in your scope.', nav: 'overview', mockup: '#/feed' },
  'fleet-person': { title: 'Person', purpose: 'The teams of a person and what they decided lately.', nav: 'overview', mockup: '#/people/ana' },
  'fleet-offerings': { title: 'Offerings', purpose: 'What the platform offers your services, and the golden paths that start one.', nav: 'offerings', mockup: '#/offerings', cli: 'fleet offerings', mcp: 'pacto_fleet_entities' },
  'fleet-golden-paths': { title: 'Golden paths', purpose: 'Templates a new service starts from.', nav: 'offerings', mockup: '#/offerings?tab=golden-paths', cli: 'fleet entities', mcp: 'pacto_fleet_entities' },
  build: { title: 'Build', purpose: 'Create the blocks your teams use.', nav: 'build', mockup: '#/build' },
  'delivery-inbox': { title: 'Delivery', purpose: 'What waits for a decision.', nav: 'delivery', mockup: '#/delivery', cli: 'delivery inbox', mcp: 'pacto_delivery_inbox' },
  'delivery-environments': { title: 'Delivery environments', purpose: 'Where each version runs.', nav: 'delivery', mockup: '#/delivery/stages', cli: 'delivery environments', mcp: 'pacto_delivery_environments' },
  'delivery-autonomy': { title: 'Delivery autonomy', purpose: 'How much each Stage promotes on its own.', nav: 'delivery', mockup: '#/delivery/autonomy', cli: 'delivery autonomy', mcp: 'pacto_delivery_autonomy' },
  'delivery-change': { title: 'Delivery change', purpose: 'One change, its plan and its decision.', nav: 'delivery', mockup: '#/delivery/decisions/promote-billing', cli: 'delivery explain', mcp: 'pacto_delivery_explain' },
  'delivery-history': { title: 'Delivery history', purpose: 'Every promotion, approval and acceptance, signed.', nav: 'delivery', mockup: '#/delivery/history', cli: 'delivery history', mcp: 'pacto_delivery_history' },
  'delivery-publish': { title: 'Delivery published', purpose: 'The versions published to each Stage.', nav: 'delivery', mockup: '#/delivery/published', cli: 'delivery published', mcp: 'pacto_delivery_published' },
  'delivery-stage': { title: 'Stage', purpose: 'What flows in and out of this Stage.', nav: 'delivery', mockup: '#/stages/billing/production', cli: 'delivery status', mcp: 'pacto_delivery_status' },
  metrics: { title: 'Metrics', purpose: 'What Pacto did for you lately.', nav: 'metrics', mockup: '#/metrics', cli: 'stats', mcp: 'pacto_stats' },
  'metrics-runs': { title: 'Run records', purpose: 'The run records behind each metric.', nav: 'metrics', mockup: '#/metrics/runs', cli: 'stats', mcp: 'pacto_stats' },
  'fleet-sources': { title: 'Data sources', purpose: 'What Pacto can see, and how fresh it is.', nav: 'sources', mockup: '#/sources', cli: 'fleet status', mcp: 'pacto_fleet_status' },
  'fleet-cluster': { title: 'Cluster', purpose: 'What runs in this cluster and what Pacto sees there.', nav: 'sources', mockup: '#/clusters/us-west', cli: 'cluster list', mcp: 'pacto_cluster_list' },
  repository: { title: 'Repository', purpose: 'Whether this repository runs Pacto in CI, and its services.', nav: 'overview', mockup: '#/repositories/github.com/acme/invoices' },
  glossary: { title: 'Glossary', purpose: 'The words this dashboard uses, one sentence each.', mockup: '#/glossary' },
  // The offline `pacto doc` export (legacy host).
  list: { title: 'Services', purpose: 'Every service in this export.', nav: 'services', mockup: '#/services' },
  detail: { title: 'Service', purpose: 'One service in this export.', nav: 'services', mockup: '#/services/invoices' },
  diff: { title: 'Compare', purpose: 'What changed between two versions.', nav: 'compare', mockup: '#/changes' },
  graph: { title: 'Graph', purpose: 'How the services in this export connect.', mockup: '#/graph' },
  owners: { title: 'Owners', purpose: 'Who owns what in this export.', nav: 'owners', mockup: '#/owners' },
  'owner-detail': { title: 'Owner', purpose: 'One owner in this export.', nav: 'owners', mockup: '#/owners/payments-edge' },
  readiness: { title: 'Readiness', purpose: 'How ready each service is for production.', nav: 'readiness', mockup: '#/services/invoices/contract' },
};
