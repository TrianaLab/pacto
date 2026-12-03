import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';
import { openCoverage, openMoreDetails } from './home';

// Home over the fleet (#600 P14): the one map, its full screen, the pillars and the
// folded details. Every primary action and card on the page changes the route on click.

const T = 30_000;
const home = (page: Page) => page.getByRole('heading', { level: 1, name: 'Home', exact: true });

async function openHome(page: Page, hash = '#/fleet?showing=all') {
  await appReady(page, `/${hash}`);
  await expect(home(page)).toBeVisible({ timeout: T });
  await expect(page.getByTestId('fleet-map-summary')).toBeVisible({ timeout: T });
}

test.describe('Home over the fleet', () => {
  test('asks the question in its answer, shows no table and says the map in words', async ({ page }) => {
    await openHome(page);
    await openCoverage(page);
    await expect(page.getByTestId('overview-answer')).toContainText(/^Is anything wrong\? /);
    await expect(page.locator('main table:visible')).toHaveCount(0);
    await expect(page.getByTestId('fleet-map-level')).toHaveText(/^Level \d, [A-Z][a-z]+: \d+ (domain|domains); /);
    await expect(page.getByTestId('fleet-map-list').getByRole('listitem').first()).toBeVisible();
    // The table view is the fine search: opening it shows the domains.
    await page.getByTestId('overview-table').getByRole('button').click();
    await expect(page.getByTestId('overview-by-domain')).toBeVisible();
  });

  test('full screen opens the same map and Exit full screen comes back with its state', async ({ page }) => {
    await openHome(page, '#/fleet?groupBy=team');
    await page.getByRole('link', { name: 'Fleet map, full screen' }).click();
    await expect(page).toHaveURL(/#\/fleet\/graph\?groupBy=team$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Fleet map' })).toBeVisible({ timeout: T });
    await page.getByRole('link', { name: 'Exit full screen' }).click();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=team$/);
    await expect(home(page)).toBeVisible({ timeout: T });
  });

  test('a group in the list, a pillar link, the sources tile and Check a change each open their page', async ({ page }) => {
    await openHome(page);
    const group = page.getByTestId('fleet-map-list').getByRole('link').first();
    const href = await group.getAttribute('href');
    expect(href).toMatch(/^#\/fleet\/domains\//);
    await group.click();
    await expect(page).toHaveURL(new RegExp(`${href!.replace(/[?]/g, '\\?')}$`));

    await openHome(page);
    await page.getByTestId('pillar-impact').getByRole('link', { name: 'Check a change' }).click();
    await expect(page).toHaveURL(/#\/fleet\/changes$/);

    await openHome(page);
    await page.getByTestId('pillar-context').getByRole('link').first().click();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services&declaration=declared$/);

    await openHome(page);
    await openCoverage(page);
    await page.getByTestId('figure-sources').getByRole('link', { name: 'Data sources' }).click();
    await expect(page).toHaveURL(/#\/fleet\/sources$/);

    await openHome(page);
    await page.locator('.page-hd-action', { hasText: 'Check a change' }).click();
    await expect(page).toHaveURL(/#\/fleet\/changes$/);
  });

  test('More details stays open across a reload and Back', async ({ page }) => {
    await openHome(page);
    await openMoreDetails(page);
    await expect(page.locator('#sec-posture')).toBeVisible();
    await page.reload();
    await expect(page.getByTestId('overview-more')).toHaveAttribute('open', '');
    await page.locator('#sec-sources').getByRole('link', { name: 'View all data sources' }).click();
    await expect(page).toHaveURL(/#\/fleet\/sources$/);
    await page.goBack();
    await expect(page.getByTestId('overview-more')).toHaveAttribute('open', '', { timeout: T });
  });
});
