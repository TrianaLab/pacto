import { test, expect, type Page } from '@playwright/test';
import { appReady, settle } from './ready';
import AxeBuilder from '@axe-core/playwright';

// Automated WCAG A/AA accessibility gate over
// representative REAL product states of the built WASM demo, in BOTH themes. It is wired
// into the blocking dashboard browser CI (playwright, desktop project). NO rule is
// blanket-disabled -- color-contrast is now ENFORCED (the design tokens were measured and
// deepened so every rendered text pair clears AA 4.5:1 in dark and light; see tokens.css).
// Every WCAG 2.0/2.1 A and AA rule, contrast included, is asserted here.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

async function audit(page: Page, testInfo: { title: string }) {
  await settle(page);
  const results = await new AxeBuilder({ page })
    .withTags(TAGS)
    .analyze();
  expect(results.violations, `${testInfo.title}: ${JSON.stringify(results.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

// lightTheme forces the light palette before load (the app reads pacto-theme early), so the
// same product state can be contrast-audited in light as well as the default dark.
async function lightTheme(page: Page) {
  await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
}

test.describe('WCAG A/AA axe gate over product states', () => {
  // Headless Chromium prefers light, and the app honors prefers-color-scheme, so without
  // this the "default" audits would silently run LIGHT. Emulate a dark preference so these
  // tests genuinely exercise the DARK palette; the LIGHT tests below force light via
  // localStorage (which wins over the media preference).
  test.use({ colorScheme: 'dark' });

  test('Operational Overview', async ({ page }, ti) => {
    await appReady(page);
    await page.goto('/#/fleet');
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Services list', async ({ page }, ti) => {
    await page.goto('/#/fleet/services');
    await expect(page.getByRole('heading', { name: 'Every service' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Service detail', async ({ page }, ti) => {
    await page.goto('/#/fleet/services/payments-service');
    await expect(page.getByTestId('graph-legend').or(page.locator('.ev-body'))).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Attention (the Overview with its list open and filtered)', async ({ page }, ti) => {
    await page.goto('/#/fleet/attention?severity=error');
    await expect(page.getByTestId('fleet-map-rail-filtered')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Change analysis', async ({ page }, ti) => {
    await page.goto('/#/fleet/changes/payments-service');
    await expect(page.getByRole('heading', { level: 1, name: /· Changes$/ })).toBeVisible({ timeout: 20_000 });
    // Audit the SETTLED page, not the transient "Loading service revisions..." spinner
    // (whose fadeIn is caught mid-animation otherwise): the selector is enabled once the
    // revision universe has loaded.
    await expect(page.locator('#impact-old-rev')).toBeEnabled({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Operational Graph: the fleet map full screen', async ({ page }, ti) => {
    await page.goto('/#/fleet/graph');
    await expect(page.getByTestId('fleet-map-summary')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Fleet map in focus on a service', async ({ page }, ti) => {
    await page.goto('/#/fleet/graph/service/payments-service');
    await expect(page.getByTestId('fleet-map-focus')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  // A service focus is the map; an external, revision, target or owner focus keeps the neighbourhood.
  test('Focused visual graph', async ({ page }, ti) => {
    await page.goto('/#/fleet/graph/external/parcel-carrier');
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Graph quick-inspection drawer open', async ({ page }, ti) => {
    await page.goto('/#/fleet/graph/external/parcel-carrier');
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await page.getByTestId('graph-textalt').locator('summary').click();
    await page.getByTestId('graph-node-item').first().click();
    await expect(page.getByTestId('graph-drawer')).toBeVisible();
    await audit(page, ti);
  });

  // A degraded data source: the source-health tones, the two landmarks in the page
  // (contents rail and the health chip strip), and an error box drawn in the err
  // palette -- the highest contrast risk on the page and the one a reader most needs
  // to be able to read.
  test('Data source detail (degraded)', async ({ page }, ti) => {
    await page.goto('/#/fleet/sources/edge-cluster');
    await expect(page.getByRole('heading', { level: 2, name: 'Reported failure' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('Data sources inventory (health tally + filters)', async ({ page }, ti) => {
    await page.goto('/#/fleet/sources');
    await expect(page.getByTestId('source-map')).toBeVisible({ timeout: 20_000 });
    await page.getByTestId('sources-table').locator('> button').click();
    await expect(page.getByTestId('source-tally')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  // ── Light theme: BOTH themes must clear AA contrast ──────────────────────
  // The badge/score/accent-heavy states are the highest contrast risk in light mode.
  test('LIGHT: Operational Overview', async ({ page }, ti) => {
    await lightTheme(page);
    await page.goto('/#/fleet');
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('LIGHT: Attention (severity groups beside the map)', async ({ page }, ti) => {
    await lightTheme(page);
    await page.goto('/#/fleet/attention');
    await expect(page.getByTestId('fleet-map-rail-item').first()).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('LIGHT: Services list (status badges + links)', async ({ page }, ti) => {
    await lightTheme(page);
    await page.goto('/#/fleet/services');
    await expect(page.getByRole('heading', { name: 'Every service' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('LIGHT: Data source detail (degraded) + inventory tally', async ({ page }, ti) => {
    await lightTheme(page);
    await page.goto('/#/fleet/sources/edge-cluster');
    await expect(page.getByRole('heading', { level: 2, name: 'Reported failure' })).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
    await page.goto('/#/fleet/sources');
    await expect(page.getByTestId('source-map')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });

  test('LIGHT: Focused visual graph (active segmented controls + legend)', async ({ page }, ti) => {
    await lightTheme(page);
    await page.goto('/#/fleet/graph/external/parcel-carrier');
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await audit(page, ti);
  });
});
