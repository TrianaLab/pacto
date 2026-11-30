import { test, expect, type Page } from '@playwright/test';
import { listboxOptions, listboxValue, pickOption } from './listbox';
import { appReady } from './ready';

// The #600 frame (P10) against the built WASM demo: the sidebar of the approved mockup,
// no scope control in the top bar and Home's own filter kept across reloads, the "?" dialog, "/" on every page and the old
// routes that left the sidebar still opening their pages.
const T = 20_000;
const primary = (page: Page) => page.getByRole('navigation', { name: 'Primary' }).first();

test.describe('the app frame', () => {
  test('the sidebar lists Home, Build, Offerings, Delivery and Metrics, then Data sources, the Audit log and Settings at the bottom', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet');
    const links = primary(page).getByRole('link');
    // Settings is last, as in the approved mockup (#600 P37-0).
    const names = [/^Home( ?, .+)?$/, 'Build', 'Offerings', 'Delivery', 'Metrics', /^Data sources( ?, .+)?$/, 'Audit log', 'Settings'];
    await expect(links).toHaveCount(names.length, { timeout: T });
    for (const [i, name] of names.entries()) await expect(links.nth(i)).toHaveAccessibleName(name);
    await expect(primary(page).locator('.nav-group-h')).toHaveCount(0);
    // Settings sits at the foot of the column and opens its page.
    const side = await page.getByTestId('sidebar').boundingBox();
    const settings = await primary(page).getByRole('link', { name: 'Settings' }).boundingBox();
    expect(side!.y + side!.height - (settings!.y + settings!.height)).toBeLessThan(80);
    await primary(page).getByRole('link', { name: 'Settings' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible({ timeout: T });
    await expect(primary(page).getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page');
  });

  // #600 P37-0: an address no page answers says so instead of showing Home in its place.
  test('an unknown address opens the not-found page with the way Home', async ({ page }) => {
    await appReady(page, '/#/build/registry');
    await expect(page.getByRole('heading', { level: 1, name: 'Page not found' })).toBeVisible({ timeout: T });
    await expect(page.getByTestId('not-found')).toContainText('#/build/registry');
    await expect(page).toHaveURL(/#\/build\/registry$/);
    await page.getByTestId('not-found').getByRole('link', { name: 'Go to Home' }).click();
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: T });
  });

  test('"[" collapses the sidebar and the choice survives a reload', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet');
    await expect(page.getByTestId('sidebar')).toHaveAttribute('data-rail', 'open');
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    await page.keyboard.press('[');
    await expect(page.getByTestId('sidebar')).toHaveAttribute('data-rail', 'rail');
    await page.reload();
    await expect(page.getByTestId('sidebar')).toHaveAttribute('data-rail', 'rail', { timeout: T });
  });

  test('the sidebar starts collapsed under 1180px', async ({ page }) => {
    await page.setViewportSize({ width: 1100, height: 900 });
    await appReady(page, '/#/fleet');
    await expect(page.getByTestId('sidebar')).toHaveAttribute('data-rail', 'rail');
  });

  test('the top bar has no scope control; Home filters itself and keeps it across reloads (amendment 26g)', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet');
    await expect(page.getByTestId('scope-switch')).toHaveCount(0);
    // Nobody is signed in in the demo: Home starts on everything, with what waits for you on top.
    const chip = page.getByTestId('showing-chip');
    // A searchable listbox: Everything first, then the teams.
    const field = chip.getByRole('combobox', { name: 'Showing:', exact: true });
    await expect(field).toBeVisible({ timeout: T });
    await expect(page.getByTestId('waiting-for-you')).toBeVisible();
    expect(await listboxValue(field)).toBe('');
    expect((await listboxOptions(field))[0].label).toBe('Everything');
    await pickOption(field, { index: 1 });
    await expect(page).toHaveURL(/[?&]showing=/, { timeout: T });
    await expect(page.getByTestId('mywork-answer')).toBeVisible({ timeout: T });
    // Several teams at once (amendment 26i): one comma list in the URL, summed up on the control.
    await pickOption(field, { index: 2 });
    await expect(page).toHaveURL(/[?&]showing=[^&]*%2C/, { timeout: T });
    await expect(field).toHaveText(/and 1 more/);
    await page.keyboard.press('Escape');
    await page.reload();
    await expect(page.getByTestId('mywork-answer')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('waiting-for-you')).toBeVisible();
    await page.getByTestId('showing-clear').click();
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: T });
    await expect(page.getByTestId('overview-answer')).toBeVisible({ timeout: T });
  });

  test('"?" opens the shortcuts, keeps focus inside and gives it back', async ({ page }) => {
    await appReady(page, '/#/fleet');
    const search = page.getByTestId('navbar-search');
    await search.focus();
    await page.keyboard.press('?');
    const dialog = page.getByRole('dialog', { name: 'Keyboard shortcuts' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Close' })).toBeFocused();
    for (let i = 0; i < 4; i++) {
      await page.keyboard.press('Tab');
      expect(await page.evaluate(() => !!document.activeElement?.closest('dialog') || document.activeElement === document.body)).toBe(true);
    }
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(search).toBeFocused();
  });

  for (const path of ['/#/fleet', '/#/fleet/offerings', '/#/metrics', '/#/fleet/sources', '/#/glossary', '/#/build']) {
    test(`"/" opens the palette on ${path}`, async ({ page }) => {
      await appReady(page, path);
      await page.locator('main h1').first().waitFor({ timeout: T });
      await page.keyboard.press('/');
      await expect(page.getByRole('dialog', { name: 'Command palette' })).toBeVisible();
    });
  }

  test('the old routes open their pages with their new item lit', async ({ page }) => {
    await appReady(page, '/#/fleet/golden-paths');
    await expect(page.getByRole('heading', { level: 1, name: 'Golden paths' })).toBeVisible({ timeout: T });
    await expect(primary(page).getByRole('link', { name: 'Offerings' })).toHaveAttribute('aria-current', 'true');
    await page.goto('/#/fleet/graph');
    await expect(page.getByTestId('fleet-map-summary')).toBeVisible({ timeout: T });
    await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'true');
    // The Owners list folded into Home grouped by team (#600 P23).
    await page.goto('/#/fleet/owners');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=team$/, { timeout: T });
    await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'page');
    // The Domains list folded into Home grouped by domain (#600 P25).
    await page.goto('/#/fleet/domains');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain$/, { timeout: T });
    await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'page');
    // The Services list folded into Home too (#600 P24): Home is the page.
    await page.goto('/#/fleet/services');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&/, { timeout: T });
    await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'page');
    await page.goto('/#/fleet/changes');
    await expect(page.locator('main h1').first()).toBeVisible({ timeout: T });
    await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'true');
  });

  test('#/me opens Home, and the cluster and run records pages open as their own', async ({ page }) => {
    await appReady(page, '/#/me');
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: T });
    // The cluster page has its own page now (#600 P22).
    await page.goto('/#/fleet/clusters/us-west');
    await expect(page.getByTestId('page-title')).toContainText('us-west', { timeout: T });
    // The run records have their own page too (#600 P31).
    await page.goto('/#/metrics/runs');
    await expect(page.getByRole('heading', { level: 1, name: 'Run records' })).toBeVisible({ timeout: T });
  });

  test('the glossary explains the words and the status parts', async ({ page }) => {
    await appReady(page, '/#/glossary?term=stage');
    await expect(page.getByRole('heading', { level: 1, name: 'Glossary' })).toBeVisible({ timeout: T });
    await expect(page.locator('#term-stage')).toHaveClass(/gl-on/);
    await expect(page.getByRole('heading', { name: 'The five parts of a status' })).toBeVisible();
  });

  // #600 P37a: the shared affordances of the approved mockup.
  test.describe('a first visit', () => {
    test.use({ storageState: { cookies: [], origins: [] } });
    test('opens dark with the Start here strip, and Got it keeps it away', async ({ page }) => {
      await page.emulateMedia({ colorScheme: 'light' });
      await appReady(page, '/#/fleet');
      await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
      const hint = page.getByRole('navigation', { name: 'Start here' });
      await expect(hint.getByRole('listitem')).toHaveCount(3, { timeout: T });
      await hint.getByRole('button', { name: 'Got it' }).click();
      await expect(hint).toHaveCount(0);
      await page.reload();
      await expect(primary(page).getByRole('link', { name: /^Home/ })).toBeVisible({ timeout: T });
      await expect(page.getByRole('navigation', { name: 'Start here' })).toHaveCount(0);
    });
  });

  test('the sidebar footer says the level, and Agents tells what an agent can do on the page', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet/sources');
    await expect(page.getByTestId('side-foot')).toContainText('Level unknown');
    await page.getByTestId('agents-button').click();
    const d = page.getByRole('dialog', { name: 'Agents on this page' });
    await expect(d).toBeVisible({ timeout: T });
    await expect(d).toContainText('pacto_fleet_status');
    await d.getByRole('button', { name: /^Agent prompt: / }).click();
    const ap = page.getByRole('dialog', { name: 'Agent prompt' });
    await expect(ap).toContainText('pacto fleet status');
    await page.keyboard.press('Escape');
    await expect(ap).toHaveCount(0);
  });

  test('the palette runs Agents on this page', async ({ page }) => {
    await appReady(page, '/#/fleet');
    await page.keyboard.press('Control+k');
    const palette = page.getByRole('dialog', { name: 'Command palette' });
    await palette.getByRole('combobox').fill('connect one');
    await palette.getByRole('option', { name: /^Agents: what an agent can do here/ }).click();
    await expect(page.getByRole('dialog', { name: 'Agents on this page' })).toBeVisible({ timeout: T });
  });
});
