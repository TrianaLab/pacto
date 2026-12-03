import { test, expect } from '@playwright/test';

/**
 * The owner page and the person page (#600 P23) in the WASM demo: the Team card leads,
 * every primary action on both pages changes the route, and a person's page leads back
 * to their teams.
 */
const T = 30_000;
const TEAM = '/#/fleet/owners/team%3Acatalog-team';

test.describe('WASM demo — a team, met first, and the people on it', () => {
  test('the owner page leads with the Team card, and a member opens their person page', async ({ page }) => {
    await page.goto(TEAM);
    const card = page.getByTestId('team-card');
    await expect(card).toBeVisible({ timeout: T });
    // The Team card comes before the services it owns.
    const order = await page.evaluate(() => {
      const a = document.querySelector('[data-testid="team-card"]');
      const b = document.querySelector('[data-testid="owner-services"]');
      return !!a && !!b && !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    });
    expect(order).toBe(true);
    // lena.fischer is the DRI the catalog team's contracts name.
    const lena = card.getByRole('link', { name: 'lena.fischer' });
    await expect(card.locator('[data-testid="team-member"]').filter({ has: page.getByRole('link', { name: 'lena.fischer' }) }).getByTestId('team-role')).toHaveText('DRI');
    await lena.click();
    await expect(page).toHaveURL(/#\/fleet\/people\/lena\.fischer$/, { timeout: T });
    await expect(page.getByTestId('person-figure')).toContainText('Which teams does lena.fischer belong to', { timeout: T });

    // The person's team opens the team again.
    await page.getByTestId('person-figure').getByRole('link', { name: 'catalog-team' }).click();
    await expect(page).toHaveURL(/#\/fleet\/owners\/team%3Acatalog-team$/, { timeout: T });
  });

  test('every service it owns is a card that opens the service, and Show narrows in the URL', async ({ page }) => {
    await page.goto(TEAM);
    const list = page.getByTestId('owner-service-list');
    await expect(list.locator('.oe-svc').first()).toBeVisible({ timeout: T });
    await page.getByTestId('owner-show').getByRole('link', { name: 'Needs someone' }).click();
    await expect(page).toHaveURL(/[?&]ts=problems/, { timeout: T });
    await page.getByTestId('owner-show').getByRole('link', { name: 'All' }).click();
    await expect(page).not.toHaveURL(/ts=/, { timeout: T });
    const first = list.locator('.oe-svc').first();
    const name = (await first.locator('bdi').innerText()).trim();
    await first.click();
    await expect(page).toHaveURL(/#\/fleet\/services\//, { timeout: T });
    await expect(page.locator('main h1')).toContainText(name, { timeout: T });
  });

  test('who relies on the team: each team on the figure opens its own page', async ({ page }) => {
    await page.goto(TEAM);
    const fig = page.getByTestId('owner-relations');
    await expect(fig).toContainText('Who relies on catalog-team', { timeout: T });
    const link = fig.locator('a.ff-l').first();
    if (await link.count()) {
      const href = await link.getAttribute('href');
      await link.click();
      await expect(page).toHaveURL(new RegExp(`${(href ?? '').replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`), { timeout: T });
      await expect(page.getByTestId('team-card')).toBeVisible({ timeout: T });
    }
  });
});
