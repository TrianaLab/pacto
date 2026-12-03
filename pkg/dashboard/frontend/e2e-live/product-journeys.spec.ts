import { test, expect } from '@playwright/test';
import { listboxValue, pickOption } from '../e2e/listbox';
import type { Locator, Page } from '@playwright/test';
import {
  fixture, entityUrl, surfaceProvides, CAPABILITY_OPERATIONAL_TARGET,
} from './fixture';

// LIVE Kind PRODUCT ACCEPTANCE in a real browser.
//
// These journeys run against the operator-managed dashboard container in a kind
// cluster (port-forwarded), seeded by tests/acceptance/kind/operational-graph.sh: real
// bundles published to an in-cluster registry, real Pacto CRs reconciled by the
// operator, a real managed observation source and the real Evidence Server. The
// keys they address were DISCOVERED by tests/acceptance/kind/productready through the
// same Product API and handed over in PW_FIXTURE — nothing here constructs an
// identity, and nothing here re-derives a product judgement (reconciliation,
// compliance, retrievability) that the backend already made.
//
// Boundary with the offline suite: e2e/ drives the same frontend against the
// in-browser WASM backend, so it owns exhaustive interaction, a11y and viewport
// coverage against seeded data. This suite owns what only a live cluster can
// prove — that the real bundle, the real HTTP API, the real operator status path
// and real observed evidence render as one coherent product. Neither duplicates
// the other.

// section addresses a PreviewSection by its heading. The component renders a bare
// <section>/<details> with no accessible name of its own, so its canonical test id
// plus its heading is the closest stable handle to what a reader sees.
function section(page: Page, title: string): Locator {
  return page
    .getByTestId('preview-section')
    .filter({ has: page.getByRole('heading', { name: title, exact: true }) });
}

// factValue reads the value beside a labelled fact. The product's fact strips and
// definition lists are label/value pairs (<span>Kind</span><span>observation</span>,
// <dt>Ref</dt><dd>oci://…</dd>), so the value is addressed through the label a
// reader reads, never through a class name.
function factValue(scope: Page | Locator, label: string): Locator {
  return scope.getByText(label, { exact: true }).locator('xpath=following-sibling::*[1]');
}

// copyValue reads an EXACT identifier out of a copyable fact. The copy control renders
// the value and a copy button side by side, so the fact's own text is the identifier
// with the button glyph glued onto it; the <code> is the identifier itself, which is
// what "this digest, exactly" has to be asserted against.
function copyValue(scope: Page | Locator, label: string): Locator {
  return factValue(scope, label).getByRole('code');
}

// openDisclosure expands a <details> by its canonical test id and returns it. It is a
// test id and not an accessible name because a <details> maps to role=group, whose name
// comes from the author only — a summary a reader can see is not a name a role query
// can match. Assertions run against expanded content only: text hidden inside a closed
// disclosure is not something the user was shown. Closed, the element IS its summary,
// so clicking it is clicking the control the reader clicks.
async function openDisclosure(scope: Page | Locator, testid: string): Promise<Locator> {
  const d = scope.getByTestId(testid);
  await expect(d).toBeVisible();
  if (!(await d.evaluate((el) => (el as HTMLDetailsElement).open))) {
    await d.click();
  }
  await expect(d).toHaveJSProperty('open', true);
  return d;
}

// expandSection opens a collapsible PreviewSection. A non-collapsible one is already
// open, so this is a no-op there.
// openFold opens one fold of the service page (#600 P17) by its test id.
async function openFold(page: Page, testid: string) {
  const fold = page.getByTestId(testid);
  await expect(fold).toBeAttached();
  if (!(await fold.evaluate((d) => (d as HTMLDetailsElement).open))) await fold.locator(':scope > summary').click();
  await expect(fold).toHaveJSProperty('open', true);
}

async function expandSection(sec: Locator, title: string) {
  if (await sec.evaluate((el) => el.tagName === 'DETAILS' && !(el as HTMLDetailsElement).open)) {
    await sec.getByRole('heading', { name: title, exact: true }).click();
  }
}

function escapeRe(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

// expectEntityPage asserts WHICH entity is on screen: the heading names the kind and
// the entity (the h1 carries a visually-hidden kind prefix), and the page's own
// Identifier disclosure carries — exactly — the canonical key the fixture discovered.
// Comparing URLs instead would compare escaping schemes, not identity.
async function expectEntityPage(page: Page, kind: string, label: RegExp | string, key: string) {
  const name = typeof label === 'string' ? escapeRe(label) : label.source;
  await expect(page.getByTestId('page-title')).toHaveAccessibleName(
    new RegExp(`^${escapeRe(kind)}:\\s+${name}$`),
  );
  const ident = await openDisclosure(page, 'entity-identifier');
  await expect(copyValue(ident, 'Canonical key')).toHaveText(key);
}

// revisionLabel is how the product names a revision: its service and its version. The
// page header prints exactly this, so a journey that expected a bare version number
// would be asserting about a label the product never writes.
function revisionLabel(service: string, version: string): string {
  return `${service} ${version}`;
}

// A — the overview states where its knowledge came from, and routes to the sources.
test('A: the overview reports every live data source and its health', async ({ page }) => {
  // The data sources band sits in Home's More details when Home shows everything, both opened through the URL.
  await page.goto('/#/fleet?showing=all&more=1');
  await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible();

  // The fleet is seeded, so the overview must never claim there is nothing to track:
  // that is the one knowledge posture the fixture rules out.
  await expect(page.getByText('No services tracked yet.')).toHaveCount(0);
  await expect(page.getByText('Nothing is being tracked yet')).toHaveCount(0);

  const band = page.getByRole('region', { name: 'Data sources' });
  await expect(band).toBeVisible();
  const chips = band.getByRole('navigation', { name: 'Data sources by health' }).getByRole('link');
  // Every source is accounted for here: an unhealthy one keeps its own chip, and once
  // more than three are healthy they fold into one "N available" chip (SourceHealth).
  // The two sources productready proved usable must never read as degraded; the
  // Evidence Server's health is its own to report.
  const folded = band.getByTestId('sources-healthy');
  for (const id of [fixture.ociSource, fixture.observationSource, fixture.evidenceSource]) {
    await expect(chips.filter({ hasText: id }).or(folded).first()).toBeVisible();
  }
  for (const id of [fixture.ociSource, fixture.observationSource]) {
    const chip = chips.filter({ hasText: id });
    if ((await chip.count()) > 0) await expect(chip).toContainText('Available');
  }

  await band.getByRole('link', { name: 'View all data sources' }).click();
  await expect(page).toHaveURL(/#\/fleet\/sources/);
  await page.getByTestId('sources-table').locator('> button').click();
  await expect(page.getByTestId('source-tally')).toBeVisible();
  const list = page.getByTestId('source-list');
  for (const id of [fixture.ociSource, fixture.observationSource, fixture.evidenceSource]) {
    await expect(list.getByRole('listitem').filter({ hasText: id })).toHaveCount(1);
  }
  for (const id of [fixture.ociSource, fixture.observationSource]) {
    await expect(list.getByRole('listitem').filter({ hasText: id })).toContainText('Available');
  }
});

// B — inventory to a service, and the service states its reconciled dependency.
test('B: services search reaches orders, which reconciles its checkout dependency', async ({ page }) => {
  await page.goto('/#/fleet/services');
  await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible();

  await page.getByTestId('svc-search').fill(fixture.ordersName);
  await page.getByTestId('svc-search').press('Enter');
  await page
    .getByTestId('service-list')
    .getByRole('link')
    .filter({ hasText: fixture.ordersName })
    .first()
    .click();

  await expectEntityPage(page, 'Service', fixture.ordersName, fixture.ordersService);
  await openFold(page, 'fold-summary');
  await openFold(page, 'fold-dependencies');

  // The declared dependency and the observed traffic are the same edge here, and the
  // backend already said so: the page must show that verdict, not recompute it.
  const observed = section(page, 'Observed traffic and differences');
  const row = observed.getByRole('listitem').filter({ hasText: fixture.checkoutName });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('Depends on');
  await expect(row).toContainText('Matched');
});

// C — the service's running revision is a real, immutable, retrievable OCI revision
// that declares the checkout dependency. A K8s-synthetic revision could not.
test('C: the orders revision carries real OCI content identity and its declaration', async ({ page }) => {
  await page.goto(entityUrl('service', fixture.ordersService));

  // The way in is whichever list the SURFACE fills. "Revisions in use" means "matched
  // to a running target", so where the surface declares no operational target it is
  // correctly empty and the product opens "All revisions" in its place. Reaching for
  // the empty one instead would report a missing controller as a broken revision page.
  // The revision itself is the same either way, and so is every assertion below: what
  // a revision IS comes out of its OCI content, not out of anything running it.
  const from = surfaceProvides(CAPABILITY_OPERATIONAL_TARGET) ? 'Revisions in use' : 'All revisions';
  if (from === 'All revisions') await openFold(page, 'fold-changes');
  const list = section(page, from);
  await expandSection(list, from);
  await list
    .getByRole('listitem')
    .filter({ hasText: fixture.ordersVersion })
    .first()
    .getByRole('link')
    .click();

  await expectEntityPage(
    page, 'Revision', revisionLabel(fixture.ordersName, fixture.ordersVersion), fixture.ordersRevision,
  );
  await expect(page.getByText('Retrievable content')).toBeVisible();

  // The digest heads the page (About this contract); the full refs fold under Content references.
  await expect(copyValue(page.getByTestId('revision-head'), 'Digest')).toHaveText(/^sha256:[0-9a-f]{64}$/);
  const identity = await openDisclosure(page, 'revision-identity');
  // The resolved ref is pinned to the digest under the registry the fixture published
  // to: this content is addressable again, not a name that may move.
  await expect(copyValue(identity, 'Resolved ref')).toHaveText(
    new RegExp(`^oci://${escapeRe(fixture.domain)}/${escapeRe(fixture.ordersName)}@sha256:[0-9a-f]{64}$`),
  );

  await openFold(page, 'fold-dependencies');
  const declared = page.getByTestId('fold-dependencies');
  const dep = declared.getByRole('listitem').filter({ hasText: fixture.checkoutName });
  await expect(dep).toHaveCount(1);
  await expect(factValue(dep, 'Ref')).toHaveText(`oci://${fixture.domain}/${fixture.checkoutName}`);
  await expect(factValue(dep, 'Required')).toHaveText('No');
  // The range verdict sits inside the Compatibility value so the claim stays on one line.
  await expect(factValue(dep, 'Compatibility')).toHaveText(/^\^\d+\.\d+\.\d+ In range$/);
});

// D — the operational target is its own entity: where the service RUNS, matched to a
// revision. Target and revision are never flattened into one page.
test('D: the checkout target is a distinct entity matched to the running revision', async ({ page }) => {
  // Only where something reconciles a declared contract against a running workload.
  // Skipping is not the same as omitting: the surface DECLARED it has no controller,
  // the gate subtracted these facts from the count it proved, and the report says so.
  test.skip(
    !surfaceProvides(CAPABILITY_OPERATIONAL_TARGET),
    `the ${fixture.surface} surface provides no ${CAPABILITY_OPERATIONAL_TARGET}: nothing there reconciles a Pacto CR`,
  );
  await page.goto(entityUrl('service', fixture.checkoutService));
  await section(page, 'Operational targets').getByRole('listitem').first().getByRole('link').click();

  await expectEntityPage(page, 'Operational target', /.+/, fixture.checkoutTarget);
  // Compliance is stated once, by the header badge, in the product's own vocabulary.
  await expect(page.getByTestId('page-title').locator('xpath=following-sibling::*[1]')).toHaveText(
    /^(Compliant|Not compliant|Warning|Invalid|Unknown|Not evaluated)$/,
  );

  // The target states BOTH identity dimensions, and states them independently. The
  // operator pins this workload to a digest, so the revision match is exact. It writes
  // that pin into status.contract.resolvedRef WITHOUT the oci:// scheme, and a
  // scheme-less ref is not something Pacto's resolver can retrieve content through --
  // so the content dimension is honestly "local", not retrievable. Exact match over
  // non-retrievable content is the documented, deliberate pair (pkg/fleet/ref.go, and
  // TestTargetIdentity_ExactMatch_NonRetrievable pins this exact operator shape); the
  // whole region is asserted so a third claim could not appear between them unnoticed.
  const identity = page.getByRole('region', { name: 'Operational target identity' });
  await expect(identity).toHaveText(
    'Revision match Exact revision match Content Local reference (not retrievable)',
  );
  await expect(factValue(page, 'Service')).toContainText(fixture.checkoutName);
  await expect(factValue(page, 'Data source')).toHaveText(/\S/);

  // The revision it runs is a DIFFERENT entity with its own canonical key — the
  // published revision A, not a copy of the target.
  await factValue(page, 'Running revision').click();
  await expectEntityPage(
    page, 'Revision', revisionLabel(fixture.checkoutName, fixture.checkoutVersionA), fixture.checkoutRevisionA,
  );
  // And THAT revision is the immutable OCI content the operator's digest pin resolved
  // to. This is the K8s -> OCI path closing on itself: the exact match above is a match
  // to content that is addressable again, under the registry the fixture published to.
  const revIdentity = await openDisclosure(page, 'revision-identity');
  await expect(copyValue(revIdentity, 'Resolved ref')).toHaveText(
    new RegExp(`^oci://${escapeRe(fixture.domain)}/${escapeRe(fixture.checkoutName)}@sha256:[0-9a-f]{64}$`),
  );
});

// E — the operational graph is the whole fleet on one map; finding orders focuses it,
// and the diagram it draws has the matched edge to checkout. An honest empty state
// would be a truthful answer to a different question; this fixture has edges.
test('E: the operational graph focuses orders on the map with its matched edge', async ({ page }) => {
  await page.goto('/#/fleet/graph');
  await expect(page.getByTestId('fleet-map')).toBeVisible();
  await expect(page.getByRole('img', { name: /^Dependency map of every service/ })).toBeVisible();

  await page.getByTestId('fleet-map-search').locator('input[type=search]').fill(fixture.ordersName);
  await page.getByTestId('fleet-map-find-option').filter({ hasText: fixture.ordersName }).first().click();

  await expect(page).toHaveURL(/#\/fleet\/graph\/service\/.+/);
  await expect(page.getByTestId('fleet-map-focus')).toContainText(fixture.ordersName);

  // The edge the diagram draws, from the same answer it was drawn from.
  const key = decodeURIComponent(page.url().split('/service/')[1].split('?')[0]);
  const focus = await page.evaluate(async (k) => (await fetch(`/api/fleet/map/focus?service=${encodeURIComponent(k)}`)).json(), key);
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const dep = (focus.edges ?? []).filter((e: any) => e.relation === 'dependency' && `${e.from.label} ${e.to.label}`.includes(fixture.ordersName) && `${e.from.label} ${e.to.label}`.includes(fixture.checkoutName));
  expect(dep).toHaveLength(1);
  expect(dep[0].difference).toBe('matched');
});

// F — the managed observation source is a first-class data source with its own
// identity and its own health, distinct from the snapshot's completeness.
test('F: the managed observation source has its own page, kind and health', async ({ page }) => {
  await page.goto('/#/fleet/sources');
  await page.getByTestId('sources-table').locator('> button').click();
  const search = page.getByRole('searchbox', { name: 'Search data sources' });
  await search.fill(fixture.observationSource);
  await search.press('Enter');
  await page
    .getByTestId('source-list')
    .getByRole('link')
    .filter({ hasText: fixture.observationSource })
    .first()
    .click();

  await expectEntityPage(page, 'Data source', fixture.observationSource, fixture.observationSource);

  const about = page.getByRole('region', { name: 'This data source' });
  // THIS source's health, in a sentence about this source.
  await expect(about).toContainText(
    'This data source answered in full, so everything it holds is in the snapshot.',
  );
  // …which is a different fact from how complete the snapshot is. The snapshot caveat
  // is never inside this section, whichever way it resolves.
  await expect(about.getByText('The fleet snapshot is missing data.')).toHaveCount(0);
  // Offline traces, not K8s, OCI or the Evidence Server.
  await expect(factValue(about, 'Kind')).toHaveText('observation');
  await expect(section(page, 'Product entities contributed')).toBeVisible();
});

// G — a real semantic change between two published revisions, and who it reaches.
test('G: change analysis compares the two published checkout revisions', async ({ page }) => {
  await page.goto(entityUrl('service', fixture.checkoutService));
  await openFold(page, 'fold-changes');
  const all = section(page, 'All revisions');
  await expandSection(all, 'All revisions'); // collapsed while B is published but not running
  await all.getByRole('listitem').filter({ hasText: fixture.checkoutVersionB }).first().getByRole('link').click();
  await expectEntityPage(
    page, 'Revision', revisionLabel(fixture.checkoutName, fixture.checkoutVersionB), fixture.checkoutRevisionB,
  );

  // The action carries this revision over as the LATER side; the earlier side is chosen
  // by canonical key, so the comparison is of content, not of a version string.
  await page.getByRole('link', { name: 'Check a change' }).click();
  await expect.poll(() => listboxValue(page.getByLabel('To', { exact: true }))).toBe(fixture.checkoutRevisionB);
  await pickOption(page.getByLabel('From', { exact: true }), fixture.checkoutRevisionA);
  await page.getByRole('button', { name: 'Compare revisions' }).click();

  const changed = page.getByTestId('changes-what-changed');
  await expect(changed).toBeVisible();
  await expect(page.getByTestId('changes-counts')).toContainText(/[1-9]\d* breaking/);

  const affects = page.getByTestId('changes-what-it-affects');
  await page.getByTestId('changes-consumers').locator('.tt-btn').click();
  await expect(affects.getByRole('row').filter({ hasText: fixture.ordersName })).toHaveCount(1);
});

// H — the remote, signed evidence target survived alongside K8s, OCI and observation.
test('H: the external payments target is reachable and attributed to the Evidence Server', async ({ page }) => {
  await page.goto(entityUrl('service', fixture.evidenceService));
  const targets = section(page, 'Operational targets');
  await expect(targets.getByRole('listitem')).toHaveCount(1); // external: evidence is the only witness
  await targets.getByRole('listitem').first().getByRole('link').click();

  await expectEntityPage(page, 'Operational target', /.+/, fixture.evidenceTarget);
  await expect(
    page
      .getByText(/^(Data source|Contributing data sources)$/)
      .locator('xpath=following-sibling::*[1]')
      .filter({ hasText: fixture.evidenceSource }),
  ).not.toHaveCount(0);
});

// I — delivery stays out of sight: neither deployment installs delivery or signs anyone
// in, so its URL says why instead of showing an empty view, and there is no Delivery
// tab. The page comes first because it renders only once the host has answered the
// capability probe; checking the tab before that would pass on a pending probe.
test('I: delivery stays out of sight without sign-in', async ({ page }) => {
  await page.goto('/#/delivery/inbox');
  await expect(page.getByTestId('delivery-unavailable')).toBeVisible();
  const primary = page.getByRole('navigation', { name: 'Primary' });
  await expect(primary.getByRole('link', { name: /^Home/ })).toBeVisible();
  await expect(primary.getByRole('link', { name: 'Delivery' })).toHaveCount(0);
});
