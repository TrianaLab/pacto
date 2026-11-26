import { test, expect, type Page, type Locator } from '@playwright/test';
import { openFold } from './serviceFolds';

// The service page as one place for a service's whole context (#458), against the
// built WASM demo: facts, targets with their environment, expected dependencies,
// delivery, configuration content, signatures and the revision's provenance. The
// demo's registries are memory sources, so signatures read "not checked" here; the
// other signature states are pinned by the Go and Vitest suites.

const T = 20_000;
const WIDE_FONT = '*{font-family: Verdana, "DejaVu Sans", sans-serif !important}';

async function openPaymentsService(page: Page) {
  // Narrowed by name: the story's services push it off the list's first page.
  await page.goto('/#/fleet/services?text=payments-service');
  await expect(page.getByRole('heading', { name: 'Services' })).toBeVisible({ timeout: T });
  const row = page.locator('.sv-item a.entity-link[href$="/fleet/services/payments-service"]').first();
  await expect(row).toBeVisible({ timeout: T });
  await row.click();
  await expect(page.getByRole('heading', { level: 1, name: /^Service: / })).toBeVisible({ timeout: T });
}

// Nothing on the page is wider than the viewport, and long registry or schema strings
// wrap inside their cells instead of overflowing them.
async function expectNoOverflow(page: Page, cells: Locator) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(1280);
  const over = await cells.evaluateAll((els) =>
    els.filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => el.textContent?.trim() ?? ''));
  expect(over).toEqual([]);
}

test.describe('WASM demo — service context', () => {
  // The demo builds its own fleet, so the page's own answer decides whether the owner
  // value carries the provenance mark: exactly when it is set and not declared.
  test('the owner value marks a provenance other than declared', async ({ page }) => {
    await openPaymentsService(page);
    await expect(page.getByTestId('service-owner')).toBeVisible();
    const provenance = await page.evaluate(async () =>
      ((await (await fetch('/api/fleet/entities/service?key=payments-service')).json()).service?.ownership?.provenance ?? '') as string);
    const mark = page.getByTestId('service-owner').getByTestId('owner-provenance');
    if (provenance && provenance !== 'declared') {
      await expect(mark).toBeVisible();
      await expect(mark.getByRole('button', { name: 'About owner provenance' })).toBeVisible();
    } else {
      await expect(mark).toHaveCount(0);
    }
  });

  // #600 P16: the first screen tells one truth and every mark on it navigates.
  test('leads with its status, what needs attention, what is around it and where it runs', async ({ page }) => {
    await openPaymentsService(page);
    const strip = page.getByTestId('status-strip');
    await expect(strip).toBeVisible();
    await expect(strip.locator('.ss-cell')).toHaveCount(5);
    // The header state is the strip's worst part: the cell marked worst, else every part ok.
    const header = await page.getByTestId('header-state').getAttribute('data-state');
    const worst = await strip.locator('.ss-worst').getAttribute('data-state').catch(() => null);
    expect(header).toBe(worst ?? 'ok');
    await expect(page.getByTestId('entity-answer')).toHaveCount(0);
    await expect(page.getByTestId('service-attention')).toBeVisible();
    await expect(page.getByTestId('service-attention').getByText('Reading what needs attention')).toHaveCount(0, { timeout: T });
    const fig = page.getByTestId('service-neighbourhood');
    await expect(fig.getByRole('heading', { name: 'What is around payments-service, and does every version fit?' })).toBeVisible();
    for (const id of ['where-by-stage', 'where-by-state', 'where-by-cluster']) await expect(page.getByTestId(id)).toBeVisible();

    // A neighbour in the figure opens its own page.
    const neighbour = fig.locator('a.ff-l').first();
    await expect(neighbour).toBeVisible();
    const to = await neighbour.getAttribute('href');
    await neighbour.click();
    await expect(page).toHaveURL(new RegExp(`${(to ?? '').replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));

    // A place in Where it runs opens the target list it counts.
    await openPaymentsService(page);
    await page.getByTestId('where-row').first().locator('a').click();
    await expect(page).toHaveURL(/#\/fleet\/targets\?service=payments-service/);
  });

  test('the service page states every fact, including the missing ones', async ({ page }) => {
    await openPaymentsService(page);

    for (const id of ['service-domain', 'service-owner', 'service-contract']) {
      await expect(page.getByTestId(id)).toBeVisible();
    }
    // Everything else sits one fold away (#600 P17).
    await openFold(page, 'fold-evidence');
    for (const id of ['service-capabilities', 'service-sources']) await expect(page.getByTestId(id)).toBeVisible();
    await expect(page.getByTestId('service-contract').locator('a.entity-link')).toHaveAttribute('href', /\/fleet\/revisions\/.*payments-service/);
    await expect(page.getByTestId('service-sources')).toContainText('k8s-production');
    await openFold(page, 'fold-resources');
    const resources = page.getByTestId('service-resources');
    await expect(resources.locator('a.rl-chip', { hasText: /^postgresql$/ }).first()).toHaveAttribute('href', /\/fleet\/offerings\/postgresql$/);

    // Every operational target names its environment or says it is unknown.
    const targets = page.getByTestId('service-target-list').locator('li.ref-row');
    expect(await targets.count()).toBeGreaterThan(0);
    for (const row of await targets.all()) await expect(row.locator('.pl-env')).toHaveText(/\S/);

    // The Expected dependencies total is the Declared dependencies drift count.
    await openFold(page, 'fold-dependencies');
    await openFold(page, 'fold-summary');
    const deps = page.getByTestId('service-dependencies');
    await expect(deps).toBeVisible();
    const declared = page.locator('.se-drift li').filter({ hasText: 'Declared dependencies' });
    await expect(declared).toBeVisible();
    const n = (await declared.locator('b').innerText()).trim();
    await expect(deps.getByTestId('preview-count')).toHaveText(new RegExp(`of ${n}$`));

    // payments-service has no Stage; audit-log and notification-worker do.
    const delivery = page.getByTestId('service-delivery');
    await expect(delivery.getByText('No Stages for this service. Delivery is opt-in per service.', { exact: true })).toBeVisible({ timeout: T });

    // The configuration content is read from the bundle.
    await openFold(page, 'fold-contract');
    const config = page.getByTestId('service-configuration');
    await expect(config.locator('.cl-name', { hasText: /^app$/ })).toBeVisible();
    await config.locator('details.sc > summary').first().click();
    await expect(config.locator('.sc-kv dt').first()).toBeVisible();

    await expect(page.getByTestId('signatures-not-checked')).toHaveText('No source that read these revisions checks signatures.');

    // The current revision: provenance not checked, configuration content rendered.
    await page.getByTestId('service-contract').locator('a.entity-link').click();
    await expect(page.getByRole('heading', { level: 1, name: /^Revision: / })).toBeVisible({ timeout: T });
    await page.locator('details.re-prov > summary').click();
    await expect(page.getByTestId('bundle-provenance')).toContainText('Not checked.');
    const revConfig = page.locator('details').filter({ has: page.getByRole('heading', { name: 'Configuration', exact: true }) });
    await revConfig.locator('summary').first().click();
    await revConfig.locator('details.sc > summary').first().click();
    await expect(revConfig.locator('.sc-kv > div').first()).toBeVisible();
  });

  test('the folds open on a click and their cards and links change the route (#600 P17)', async ({ page }) => {
    await openPaymentsService(page);
    const self = page.url();
    // A dependent card opens that service.
    await openFold(page, 'fold-dependencies');
    const card = page.getByTestId('dependents-cards').locator('.cl-card a.entity-link').first();
    const to = await card.getAttribute('href');
    await card.click();
    await expect(page).toHaveURL(new RegExp(`${(to ?? '').replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
    // A resource's offering chip opens the offering.
    await page.goto(self);
    await openFold(page, 'fold-resources');
    await page.getByTestId('service-resources').locator('a.rl-chip').first().click();
    await expect(page).toHaveURL(/#\/fleet\/offerings\//);
    // A source in Evidence opens its page.
    await page.goto(self);
    await openFold(page, 'fold-evidence');
    await page.getByTestId('service-sources').locator('a.entity-link').first().click();
    await expect(page).toHaveURL(/#\/fleet\/sources\//);
  });

  test('the Delivery links open the board and the history narrowed to the exact service', async ({ page }) => {
    await openPaymentsService(page);
    const delivery = page.getByTestId('service-delivery');
    await expect(delivery.getByRole('link', { name: 'Delivery history' })).toHaveAttribute('href', /^#\/delivery\/history\?service=payments-service(&domain=|$)/, { timeout: T });
    await delivery.getByRole('link', { name: 'Open in Delivery' }).click();
    const filter = page.getByTestId('delivery-service-filter');
    await expect(filter).toContainText('Only the Stages of payments-service', { timeout: T });
    await filter.getByRole('link', { name: 'Show every service' }).click();
    await expect(page.getByTestId('delivery-service-filter')).toHaveCount(0);
    await expect(page).toHaveURL(/#\/delivery\/environments$/);
  });

  test('the service and revision pages hold their layout at 1280px with a wide font', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await openPaymentsService(page);
    await page.addStyleTag({ content: WIDE_FONT });
    await expect(page.getByTestId('service-delivery').getByText('No Stages for this service. Delivery is opt-in per service.')).toBeVisible({ timeout: T });
    await openFold(page, 'fold-contract');
    const config = page.getByTestId('service-configuration');
    await config.locator('details.sc > summary').first().click();
    await expect(config.locator('.sc-kv').first()).toBeVisible();

    // No two facts overlap.
    const boxes = (await Promise.all((await page.locator('.se-fact').all()).map((f) => f.boundingBox()))).filter((b) => b !== null);
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i], b = boxes[j];
        const overlap = a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
        expect(overlap, `facts ${i} and ${j} overlap`).toBe(false);
      }
    }

    // Every environment lies inside its target row.
    const rows = page.getByTestId('service-target-list').locator('li.ref-row');
    for (const row of await rows.all()) {
      const r = await row.boundingBox();
      const e = await row.locator('.pl-env').boundingBox();
      expect(r && e).toBeTruthy();
      expect(e!.x).toBeGreaterThanOrEqual(r!.x - 1);
      expect(e!.x + e!.width).toBeLessThanOrEqual(r!.x + r!.width + 1);
    }
    await expectNoOverflow(page, page.locator('.sc-kv dt, .sc-kv dd, .se-sig-signer'));

    await page.getByTestId('service-contract').locator('a.entity-link').click();
    await expect(page.getByRole('heading', { level: 1, name: /^Revision: / })).toBeVisible({ timeout: T });
    await page.locator('details.re-prov > summary').click();
    await expect(page.getByTestId('bundle-provenance')).toBeVisible();
    await expectNoOverflow(page, page.locator('.sc-kv dt, .sc-kv dd, .bp-v'));
  });
});
