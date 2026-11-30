import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';
import { openMoreDetails } from './home';

// Browser E2E for the fleet information architecture against the built WASM
// demo (real Svelte bundle + real dashboard API compiled to wasm, serving the
// product endpoints /api/fleet/overview and /api/fleet/entities). These cover the
// navigation workflows that only a real browser exercises: the overview landing,
// actionable navigation, global search, deep-link reload and browser back. No
// physical-device testing is claimed — these run headless in CI's chromium.

// "/" opens the palette, whose first row opens the entity search (A4).
async function openSearch(page: Page) {
  await page.keyboard.press('/');
  await expect(page.locator('.cp-panel')).toBeVisible({ timeout: 10_000 });
  await page.keyboard.press('Enter');
  await expect(page.getByRole('combobox', { name: 'Search services, revisions and targets' })).toBeVisible({ timeout: 10_000 });
}

// The hash changes on click, but the overview stays mounted for the instant before the
// entity view renders (and the entity view has no h1 while its detail is loading), so
// sampling "the h1" straight after a click can still read the overview's. Wait for the
// entity's own heading instead of whatever happens to be on screen.
async function entityHeading(page: Page): Promise<string> {
  const h1 = page.getByRole('heading', { level: 1 });
  await expect(h1).not.toHaveText('Home', { timeout: 20_000 });
  return (await h1.textContent()) || '';
}

test.describe('WASM demo — fleet product IA', () => {
  test('scenario 1: /fleet loads the operational overview from the product endpoint', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet?showing=all');
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
    // The fleet-posture distributions prove it consumed the product overview, not a
    // graph: revision-match certainty is a whole-population aggregate that only the
    // overview endpoint reports.
    await openMoreDetails(page);
    await expect(page.getByRole('heading', { name: 'Revision-match certainty' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible();
  });

  test('scenario 4: an overview summary tile navigates to its exact filtered view', async ({ page }) => {
    await page.goto('/#/fleet?showing=all');
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
    // The lead attention tile is always present and links to the attention list.
    await openMoreDetails(page);
    await page.getByRole('link', { name: /need attention/ }).click();
    await expect(page).toHaveURL(/#\/fleet\/attention/);
    await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible({ timeout: 20_000 });
  });

  test('scenario 5: a degraded source on the overview is visible and navigable', async ({ page }) => {
    await page.goto('/#/fleet?showing=all');
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
    // The demo's snapshot is partial (a source is unavailable); its chip links to the
    // source detail.
    await openMoreDetails(page);
    const chip = page.locator('a.sh-chip').first();
    await expect(chip).toBeVisible({ timeout: 20_000 });
    await chip.click();
    await expect(page).toHaveURL(/#\/fleet\/sources\//);
  });

  test('scenario 6/8-10: global search finds an entity and opens it by canonical identity', async ({ page }) => {
    await appReady(page);
    await openSearch(page);
    await page.getByRole('combobox', { name: 'Search services, revisions and targets' }).fill('payment');
    const result = page.getByTestId('search-result').first();
    await expect(result).toBeVisible({ timeout: 20_000 });
    await result.click();
    // Opened an exact entity route (any kind). The canonical key is still there, one
    // disclosure away; the page-ready signal is the entity's own heading.
    await expect(page).toHaveURL(/#\/fleet\/(services|revisions|targets|owners|sources|domains)\//);
    expect(await entityHeading(page)).not.toBe('');
  });

  test('scenario 11 + 13: a deep-linked entity route survives a reload (encoded key round-trips)', async ({ page }) => {
    await appReady(page);
    await openSearch(page);
    await page.getByRole('combobox', { name: 'Search services, revisions and targets' }).fill('payment');
    await page.getByTestId('search-result').first().click();
    const heading = await entityHeading(page);
    const url = page.url();
    expect(url).toMatch(/#\/fleet\//);
    await page.reload();
    // The same entity resolves after a reload from the deep link alone.
    await expect(page).toHaveURL(url);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(heading, { timeout: 20_000 });
  });

  test('scenario 12: browser back returns from an entity to the overview', async ({ page }) => {
    await page.goto('/#/fleet');
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
    await openSearch(page);
    await page.getByRole('combobox', { name: 'Search services, revisions and targets' }).fill('payment');
    await page.getByTestId('search-result').first().click();
    await entityHeading(page);
    await page.goBack();
    await expect(page.getByRole('heading', { level: 1, name: 'Home', exact: true })).toBeVisible({ timeout: 20_000 });
  });
});
