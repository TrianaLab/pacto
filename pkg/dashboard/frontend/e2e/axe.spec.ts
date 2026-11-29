import { test, expect, type Page } from '@playwright/test';
import { appReady, settle } from './ready';
import AxeBuilder from '@axe-core/playwright';
import { ROUTES, deadButtonProblems, detectorProblems, installScaleFixture, liveTickProblems, loaded, openStateProblems, topbarProblems } from './layoutGate';

// Automated WCAG A/AA accessibility gate over
// representative REAL product states of the built WASM demo, in BOTH themes. It is wired
// into the blocking dashboard browser CI (playwright, desktop project). NO rule is
// blanket-disabled -- color-contrast is now ENFORCED (the design tokens were measured and
// deepened so every rendered text pair clears AA 4.5:1 in dark and light; see tokens.css).
// Every WCAG 2.0, 2.1 and 2.2 A and AA rule, contrast and target-size included, is asserted
// here (#600 P35).
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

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

// Every route of the layout matrix (#600 P35), on the scale fixture, in both themes at
// 1440x900: axe with every WCAG 2.2 A and AA rule and the mockup's static detector rules
// (no raw uid, encoded lines at 3:1, centred labels, matching sibling buttons, distinct
// labels, metro markers on their line). In the dark theme it also runs the interactive
// rules: nothing paints over the top bar when scrolled, each popover, listbox, menu,
// dialog and disclosure opened in turn passes axe and the detectors and moves nothing
// (the open-state sweep), a live tick remounts nothing the reader has open
// (noRemountOnLiveTick), and every button does something (noDeadButton). The routes'
// own states are the table toggled open, a drill and a dialog. The routes on 3000 and
// 10000 generated services run only in the full layout matrix.
for (const r of ROUTES.filter((x) => !x.full)) {
  for (const theme of ['dark', 'light'] as const) {
    test.describe(`every route (${theme})`, () => {
      test.use({ colorScheme: theme, viewport: { width: 1440, height: 900 } });
      test(r.name, async ({ page }) => {
        test.setTimeout(theme === 'dark' ? 300_000 : 120_000);
        if (!r.fleet) await page.addInitScript(installScaleFixture);
        if (theme === 'light') await lightTheme(page);
        const open = async () => {
          await appReady(page);
          if (r.open) await r.open(page);
          else await page.goto(`/${r.hash}`);
          await loaded(page);
          await settle(page);
        };
        await open();
        const problems: string[] = [];
        const results = await new AxeBuilder({ page }).withTags(TAGS).analyze();
        for (const v of results.violations) problems.push(`axe ${v.id} on ${v.nodes.slice(0, 3).map((n) => `${n.target.join(' ')} (${n.any[0]?.message ?? n.failureSummary ?? ''})`).join(', ')}`);
        problems.push(...await detectorProblems(page));
        if (theme === 'dark') {
          problems.push(...await topbarProblems(page));
          // The route's own state (a zoom, a drill, a panel) through a live tick, then each open state.
          problems.push(...await liveTickProblems(page));
          problems.push(...await openStateProblems(page, open));
          problems.push(...await deadButtonProblems(page, open));
        }
        expect(problems, `${r.name} (${theme})`).toEqual([]);
      });
    });
  }
}
