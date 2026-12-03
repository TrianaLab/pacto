import { test, expect, type Page } from '@playwright/test';
import { listboxValue, pickOption } from './listbox';

// Browser E2E for the product pages against the built WASM demo (real Svelte
// bundle + the dashboard API compiled to wasm, serving the product endpoints). These
// cover the navigation/history/deep-link behaviors that only a real browser exercises:
// the Services product list, service/revision/target/owner/source pages, canonical
// EntityLink navigation between them, breadcrumbs, and filter deep-linking.
//
// Scenarios the small offline demo cannot exercise (same-named services across
// domains, an ambiguous target, an empty fleet, multi-page pagination, the search
// stale-request race) are covered deterministically by the Vitest component suite
// (FleetServicesView / FleetEntityView / FleetMapRail / EntitySearch / router).

const T = 20_000;

async function boot(page: Page) {
  await page.goto('/#/fleet');
  await expect(page.getByRole('navigation', { name: 'Primary' }).first().getByRole('link', { name: /^Home/ })).toBeVisible({ timeout: T });
}

// Open a service page for a service that has deployments and revisions.
async function openPaymentsService(page: Page) {
  // Narrowed by name: the story's services push it off the list's first page.
  await page.goto('/#/fleet/services?text=payments-service');
  await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: T });
  // By canonical key, not by label: the demo publishes same-named services in two
  // domains, so a visible name is not an identity.
  const row = page.locator('.sv-item a.entity-link[href$="/fleet/services/payments-service"]').first();
  await expect(row).toBeVisible({ timeout: T });
  await row.click();
  await expect(page).toHaveURL(/#\/fleet\/services\//);
  // The page-ready signal is the entity's own heading, not its canonical key: the key is
  // ontology a first-time user never needs, so it now lives behind the Identifier
  // disclosure (its continued availability is asserted separately, in L21).
  await expect(page.getByRole('heading', { level: 1, name: /^Service: / })).toBeVisible({ timeout: T });
}

test.describe('WASM demo — product pages', () => {
  test('L1/L22: the palette Services and the canonical EntryPointServices href both open /fleet/services', async ({ page }) => {
    await boot(page);
    // Home hosts the services list (amendment 2026-11-25i): the palette names it.
    await page.keyboard.press('/');
    await page.locator('.cp-panel input').fill('Services');
    // The entity matches arrive after the views and move them down: wait, then click.
    await expect(page.locator('.cp-panel [role="option"]').filter({ hasText: / service$/ }).first()).toBeVisible({ timeout: T });
    await page.getByRole('option', { name: /^Services/ }).click();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services/);
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: T });
    // The backend emits /fleet/services for EntryPointServices; the router resolves it.
    await page.goto('/#/fleet/services');
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: T });
    await expect(page.locator('.sv-item').first()).toBeVisible({ timeout: T });
  });

  test('L3/L20: a service filter survives reload and browser back restores it', async ({ page }) => {
    await boot(page);
    await page.goto('/#/fleet/services');
    await expect(page.getByRole('heading', { name: 'List', exact: true })).toBeVisible({ timeout: T });
    // Apply a compliance-status filter; it lives in the URL.
    await pickOption(page.getByLabel('Filter by compliance status'), 'Compliant');
    await expect(page).toHaveURL(/status=Compliant/, { timeout: T });
    await page.reload();
    await expect(page).toHaveURL(/status=Compliant/, { timeout: T });
    await expect.poll(() => listboxValue(page.getByLabel('Filter by compliance status'))).toBe('Compliant');
    // Navigate away then back: the filtered list is restored.
    await page.goto('/#/fleet');
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: T });
    await page.goBack();
    await expect(page).toHaveURL(/status=Compliant/, { timeout: T });
  });

  test('L9/L10/L11: service navigates to a revision, a deployment and its owner', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    // service -> revision
    const rev = page.locator('a.entity-link[href*="/fleet/revisions/"]').first();
    await expect(rev).toBeVisible({ timeout: T });
    await rev.click();
    await expect(page).toHaveURL(/#\/fleet\/revisions\//);
    await expect(page.getByRole('heading', { level: 1, name: /^Revision: / })).toBeVisible({ timeout: T });

    // back to the service, then service -> deployment
    await openPaymentsService(page);
    const dep = page.locator('a.entity-link[href*="/fleet/targets/"]').first();
    await expect(dep).toBeVisible({ timeout: T });
    await dep.click();
    await expect(page).toHaveURL(/#\/fleet\/targets\//);

    // back to the service, then service -> owner (if the service is owned)
    await openPaymentsService(page);
    const owner = page.locator('a.entity-link[href*="/fleet/owners/"]').first();
    if (await owner.count()) {
      await owner.click();
      await expect(page).toHaveURL(/#\/fleet\/owners\//);
    }
  });

  test('L12/L13: a revision navigates back to its service and to an exact-match target', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    await page.locator('a.entity-link[href*="/fleet/revisions/"]').first().click();
    await expect(page).toHaveURL(/#\/fleet\/revisions\//);
    // revision -> service
    const svc = page.locator('a.entity-link[href*="/fleet/services/"]').first();
    await expect(svc).toBeVisible({ timeout: T });
    await svc.click();
    await expect(page).toHaveURL(/#\/fleet\/services\//);
  });

  // #600 P18: every primary action and card of the contract page changes the route.
  test('L12b: the contract page opens a dependency panel, an interface\'s operations and its targets', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    await page.locator('a.entity-link[href*="/fleet/revisions/"]').first().click();
    await expect(page.getByRole('heading', { level: 1, name: /^Revision: / })).toBeVisible({ timeout: T });
    const fig = page.getByTestId('contract-figure');
    await expect(fig.getByRole('heading', { name: /offer, and what does it need\?$/ })).toBeVisible({ timeout: T });
    // A provider node opens its dependency panel on this page.
    const provider = fig.locator('.ff-side-r a.ff-l').first();
    await provider.click();
    await expect(page).toHaveURL(/[?&]dep=/);
    const panel = page.getByTestId('dependency-panel');
    await expect(panel).toBeVisible({ timeout: T });
    await expect(panel).toContainText('Range');
    await panel.getByTestId('dependency-panel-close').click();
    await expect(page).not.toHaveURL(/[?&]dep=/);
    await expect(panel).toHaveCount(0);
    // An interface node opens the Interfaces fold filtered to its operations.
    const iface = fig.locator('.ff-side-l a.ff-l').first();
    if (await iface.count()) {
      await iface.click();
      await expect(page).toHaveURL(/[?&]iface=/);
      await expect(page.getByTestId('fold-interfaces')).toHaveAttribute('open', '');
    }
    // A Running here card opens its target page.
    const card = page.getByTestId('revision-running').locator('a.entity-link[href*="/fleet/targets/"]').first();
    if (await card.count()) {
      await card.click();
      await expect(page).toHaveURL(/#\/fleet\/targets\//);
    }
  });

  test('L14/L15: a target shows revision-match certainty and content retrievability independently', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    await page.locator('a.entity-link[href*="/fleet/targets/"]').first().click();
    await expect(page).toHaveURL(/#\/fleet\/targets\//);
    // Both identity dimensions are labelled and independent. The payments target uses a
    // mutable version-tag ref that uniquely matches a revision (an INFERRED match), so
    // the revision matches while its content is NOT retrievable — and that pairing must
    // render without being flagged as a contradiction.
    await expect(page.getByText('Revision match', { exact: true })).toBeVisible({ timeout: T });
    await expect(page.getByText('Content', { exact: true })).toBeVisible({ timeout: T });
    await expect(page.locator('.te-identity')).toBeVisible();
  });

  test('L17: an owner navigates to one of its services', async ({ page }) => {
    await boot(page);
    // The Owners list is Home grouped by team (#600 P23): its team list opens the owner.
    await page.goto('/#/fleet/owners');
    await expect(page).toHaveURL(/groupBy=team/, { timeout: T });
    const list = page.getByTestId('team-list');
    await list.locator('summary').click();
    const owner = list.locator('a.tl-name').first();
    await expect(owner).toBeVisible({ timeout: T });
    await owner.click();
    await expect(page).toHaveURL(/#\/fleet\/owners\//);
    const svc = page.locator('[data-testid="owner-service-list"] a.oe-svc').first();
    await expect(svc).toBeVisible({ timeout: T });
    await svc.click();
    await expect(page).toHaveURL(/#\/fleet\/services\//);
  });

  test('L18: a source navigates to a contributed entity', async ({ page }) => {
    await boot(page);
    await page.goto('/#/fleet/sources');
    await expect(page.getByRole('heading', { level: 1, name: 'Data sources' })).toBeVisible({ timeout: T });
    // The "local" source contributes the bundle services/revisions; open it (not the
    // partial edge-cluster source, which contributes nothing here).
    await page.getByTestId('sources-table').locator('> button').click();
    const local = page.locator('.lv-item a.entity-link', { hasText: 'local' }).first();
    await expect(local).toBeVisible({ timeout: T });
    await local.click();
    await expect(page).toHaveURL(/#\/fleet\/sources\//);
    // A contributed entity in the preview list is navigable.
    const entity = page.locator('.ref-list a.entity-link').first();
    await expect(entity).toBeVisible({ timeout: T });
    await entity.click();
    await expect(page).toHaveURL(/#\/fleet\/(services|revisions|targets)\//);
  });

  test('L19: entity breadcrumbs navigate (service page -> Home grouped by domain)', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    // The breadcrumb trail is Overview > Domains > payments > <service>; the Domains list is
    // gone, so clicking Domains lands on Home grouped by domain.
    await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Domains' }).click();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain$/);
    await expect(page.getByTestId('fleet-map-list').getByRole('heading', { name: 'Domains by attention' })).toBeVisible({ timeout: T });
  });

  // Progressive disclosure hides the expert identifier by DEFAULT; it must not remove it.
  test('L21: the canonical key is still exact and copyable, one disclosure away', async ({ page }) => {
    await boot(page);
    await openPaymentsService(page);
    await expect(page.getByText('Canonical key')).toBeHidden();
    await page.locator('details.ev-ident > summary').click();
    await expect(page.getByText('Canonical key')).toBeVisible({ timeout: T });
    await expect(page.locator('.ev-key')).toContainText('payments-service');
  });

  test('L8: an attention filter deep link survives reload', async ({ page }) => {
    await boot(page);
    await page.goto('/#/fleet/attention?severity=error');
    await expect(page.getByTestId('fleet-map-rail-filtered')).toContainText('Severity Error', { timeout: T });
    await page.reload();
    await expect(page).toHaveURL(/severity=error/, { timeout: T });
    await expect(page.getByTestId('fleet-map-rail-filtered')).toContainText('Severity Error', { timeout: T });
  });
});
