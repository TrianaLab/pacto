// The canonical identity of every entity the live Kind fixture published.
//
// Nothing in this directory constructs a key. A ServiceKey is domain-escaped, a
// RevisionKey is a ServiceKey plus a content id, a TargetKey is scope/kind/name:
// re-deriving those escapes in TypeScript would be a second implementation of the
// identity rules that could agree with itself while disagreeing with the product.
// tests/acceptance/kind/productready discovers them through /api/fleet/entities, proves each
// one resolves, and hands them here verbatim in PW_FIXTURE — so the browser layer
// addresses exactly the entities the backend published, and a journey that navigates
// somewhere else fails instead of quietly asserting about a different entity.

export interface LiveFixture {
  snapshotId: string;
  domain: string;
  // Where the fixture is deployed, and what that platform cannot produce. Compose
  // has no controller, so no Pacto CR is reconciled into an operational target
  // there; the journey that addresses one skips with that reason in the report
  // rather than being quietly absent from a shorter run.
  surface: string;
  missingCapabilities: string[];
  checkoutService: string;
  ordersService: string;
  evidenceService: string;
  checkoutRevisionA: string;
  checkoutRevisionB: string;
  ordersRevision: string;
  checkoutTarget: string;
  ordersTarget: string;
  evidenceTarget: string;
  ociSource: string;
  observationSource: string;
  evidenceSource: string;
  checkoutVersionA: string;
  checkoutVersionB: string;
  ordersVersion: string;
  checkoutName: string;
  ordersName: string;
  // #452 composable blocks: the name of a service whose configurations fold under a head (a stack) and of a service
  // whose collector sends to it, when the scenario publishes them: tests/acceptance/kind/scenarios/composable-blocks.yaml
  // hands them over and runs J alone (K waits on the offering and interface revisions its fleet lacks); absent in productready's fixture (operational-graph publishes no stack), where
  // those journeys skip with that reason
  stackName?: string;
  collectorName?: string;
}

function load(): LiveFixture {
  const raw = process.env.PW_FIXTURE;
  if (!raw) {
    // Failing at import time is deliberate: a live run without the fixture would
    // otherwise silently degrade into the smoke check this suite replaced.
    throw new Error(
      'PW_FIXTURE is not set. The live product journeys run only against the Kind '
      + 'fixture: `make test-acceptance-kind-operational-graph` publishes it from '
      + 'tests/acceptance/kind/productready.',
    );
  }
  return JSON.parse(raw) as LiveFixture;
}

export const fixture: LiveFixture = load();

// CAPABILITY_OPERATIONAL_TARGET is scenario.CapabilityOperationalTarget. The gate
// writes the string it declares; this side only compares.
export const CAPABILITY_OPERATIONAL_TARGET = 'operational-target';

export function surfaceProvides(capability: string): boolean {
  return !(fixture.missingCapabilities ?? []).includes(capability);
}

// The dashboard's own route grammar (src/app/router.ts): an entity page is addressed by its name, the way a reader
// follows a link; the page resolves the name to the key the fixture discovered, and the journeys compare the two.
export function entityUrl(area: 'services' | 'sources' | 'externals', name: string): string {
  return `#/${area}/${encodeURIComponent(name)}`;
}
