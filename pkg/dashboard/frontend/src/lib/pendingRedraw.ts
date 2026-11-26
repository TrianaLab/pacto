/**
 * The pages #600 has still to redraw (P11). The no-table rule (a table only behind
 * "Search / table view") and the figure rules of architecture.test.ts apply to a page
 * from the commit that redraws it; until then its entry here exempts it, in the Vitest
 * rules (by its files and the components only they reach) and in the layout gate's
 * noDefaultTable check (by its page id, which App.svelte sets on <main data-page>).
 * Each page phase (P14 to P31) deletes the entries it redraws; P31 leaves this empty.
 *
 * A page id is the route view, and for an entity page the view and the kind
 * (`fleet-entity:service`), since one view draws every kind and phases redraw them apart.
 */
export interface Pending {
  /** The phase of the #600 plan that redraws the page. */
  phase: string;
  /** The page's own source files, relative to src/. */
  files: string[];
}

const ENTITY = 'views/FleetEntityView.svelte';

export const PENDING_REDRAW: Record<string, Pending> = {
  'fleet-overview': { phase: 'P14', files: ['views/FleetOverview.svelte'] },
  fleet: { phase: 'P14', files: ['views/GraphView.svelte'] },
  'fleet-entity:service': { phase: 'P16', files: [ENTITY, 'views/entity/ServiceEntity.svelte', 'views/entity/InferredServiceEntity.svelte'] },
  'fleet-entity:revision': { phase: 'P18', files: [ENTITY, 'views/entity/RevisionEntity.svelte'] },
  'fleet-entity-list': { phase: 'P21', files: ['views/FleetEntityListView.svelte'] },
  'fleet-entity:target': { phase: 'P22', files: [ENTITY, 'views/entity/TargetEntity.svelte'] },
  'fleet-owners': { phase: 'P23', files: ['views/FleetOwnersView.svelte'] },
  'fleet-entity:owner': { phase: 'P23', files: [ENTITY, 'views/entity/OwnerEntity.svelte'] },
  'fleet-services': { phase: 'P24', files: ['views/FleetServicesView.svelte'] },
  'fleet-externals': { phase: 'P24', files: ['views/FleetExternalsView.svelte'] },
  'fleet-entity:external': { phase: 'P24', files: [ENTITY, 'views/entity/ExternalEntity.svelte'] },
  'fleet-domains': { phase: 'P25', files: ['views/FleetDomainsView.svelte'] },
  'fleet-entity:domain': { phase: 'P25', files: [ENTITY, 'views/entity/DomainEntity.svelte'] },
  'fleet-offerings': { phase: 'P26', files: ['views/FleetOfferingsView.svelte'] },
  'fleet-golden-paths': { phase: 'P26', files: ['views/FleetGoldenPathsView.svelte'] },
  'fleet-entity:offering': { phase: 'P26', files: [ENTITY, 'views/entity/OfferingEntity.svelte'] },
  build: { phase: 'P27a', files: ['views/BuildView.svelte'] },
  changes: { phase: 'P28', files: ['views/ChangeAnalysisView.svelte'] },
  'delivery-inbox': { phase: 'P29', files: ['views/DeliveryInboxView.svelte'] },
  'delivery-change': { phase: 'P29', files: ['views/DeliveryChangeView.svelte'] },
  'delivery-environments': { phase: 'P30', files: ['views/DeliveryEnvironmentsView.svelte'] },
  'delivery-autonomy': { phase: 'P30', files: ['views/DeliveryAutonomyView.svelte'] },
  'delivery-history': { phase: 'P30', files: ['views/DeliveryHistoryView.svelte'] },
  'delivery-publish': { phase: 'P30', files: ['views/DeliveryPublishView.svelte'] },
  metrics: { phase: 'P31', files: ['views/FleetMetricsView.svelte'] },
  'fleet-sources': { phase: 'P31', files: ['views/FleetSourcesView.svelte'] },
  'fleet-entity:source': { phase: 'P31', files: [ENTITY, 'views/entity/SourceEntity.svelte'] },
};

/**
 * The offline `pacto doc` export's own views, exempt by path (#600 Out of scope, Q3:
 * the export keeps its tables as the fine-search exception). No live host serves them.
 */
export const LEGACY_VIEWS = ['list', 'detail', 'diff', 'graph', 'owners', 'owner-detail', 'readiness'];
export const isLegacyFile = (rel: string): boolean =>
  rel.startsWith('sections/') || rel === 'components/ServicesTable.svelte' ||
  /^views\/(ServiceListView|ServiceDetailView|OwnersView|OwnerDetailView|ReadinessView|DiffView|GraphPageView)\.svelte$/.test(rel);
