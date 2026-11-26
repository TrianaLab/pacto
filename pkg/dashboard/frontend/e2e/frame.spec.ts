import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// The #600 frame (P10) against the built WASM demo: the sidebar of the approved mockup,
// the scope switch kept across reloads, the "?" dialog, "/" on every page and the old
// routes that left the sidebar still opening their pages.
const T = 20_000;
const primary = (page: Page) => page.getByRole('navigation', { name: 'Primary' }).first();

test.describe('the app frame', () => {
  test('the sidebar lists Home, Build, Offerings, Delivery and Metrics, then Data sources at the bottom', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet');
    const links = primary(page).getByRole('link');
    const names = [/^Home( ?, .+)?$/, 'Build', 'Offerings', 'Delivery', 'Metrics', /^Data sources( ?, .+)?$/];
    await expect(links).toHaveCount(names.length, { timeout: T });
    for (const [i, name] of names.entries()) await expect(links.nth(i)).toHaveAccessibleName(name);
    await expect(primary(page).locator('.nav-group-h')).toHaveCount(0);
    // Data sources sits at the foot of the column.
    const side = await page.getByTestId('sidebar').boundingBox();
    const src = await primary(page).getByRole('link', { name: /^Data sources/ }).boundingBox();
    expect(side!.y + side!.height - (src!.y + src!.height)).toBeLessThan(80);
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

  test('the scope switch keeps its choice across reloads', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet');
    const sw = page.locator('.navbar-right').getByTestId('scope-switch');
    await expect(sw.getByRole('button', { name: 'Fleet' })).toHaveAttribute('aria-pressed', 'true');
    const teams = sw.getByRole('button', { name: 'My teams' });
    if (await teams.getAttribute('popovertarget')) {
      // Nobody's team: the reader chooses one, kept in this browser.
      await teams.click();
      const pop = page.locator('#scope-teams');
      await expect(pop).toContainText('chosen by you');
      await pop.getByRole('checkbox').first().check();
      await pop.getByRole('button', { name: 'Done' }).click();
    } else {
      await teams.click();
    }
    await expect(teams).toHaveAttribute('aria-pressed', 'true');
    await page.reload();
    await expect(page.locator('.navbar-right').getByTestId('scope-switch').getByRole('button', { name: 'My teams' })).toHaveAttribute('aria-pressed', 'true', { timeout: T });
    expect(await page.evaluate(() => localStorage.getItem('pacto.scope'))).toBe('teams');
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
    for (const path of ['/#/fleet/services', '/#/fleet/owners', '/#/fleet/domains', '/#/fleet/changes']) {
      await page.goto(path);
      await expect(page.locator('main h1').first()).toBeVisible({ timeout: T });
      await expect(primary(page).getByRole('link', { name: /^Home/ })).toHaveAttribute('aria-current', 'true');
    }
  });

  test('#/me opens Home, and a page a later phase draws opens its closest page', async ({ page }) => {
    await appReady(page, '/#/me');
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: T });
    await page.goto('/#/fleet/clusters/us-west');
    await expect(page).toHaveURL(/#\/fleet\/sources$/, { timeout: T });
    await page.goto('/#/metrics/runs');
    await expect(page).toHaveURL(/#\/metrics$/, { timeout: T });
  });

  test('the glossary explains the words and the status parts', async ({ page }) => {
    await appReady(page, '/#/glossary?term=stage');
    await expect(page.getByRole('heading', { level: 1, name: 'Glossary' })).toBeVisible({ timeout: T });
    await expect(page.locator('#term-stage')).toHaveClass(/gl-on/);
    await expect(page.getByRole('heading', { name: 'The five parts of a status' })).toBeVisible();
  });
});
