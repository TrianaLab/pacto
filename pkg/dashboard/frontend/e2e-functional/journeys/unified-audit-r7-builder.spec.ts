// Unified audit round 7, lane builder: one regression journey per finding, walked to the next step a person takes. RC25
// a builder door keeps its intent across a reload (R7-18), RC40 a drawing's caption from what it draws (R7-31), RC12 one
// figure per set (R7-02), and the Build door cards build at their level (R7-18).
import { test, expect, open, view } from './lib';

test.describe('unified audit round 7: builder doors, drafts and drawings', () => {
  test('[UC-SERVICE-BUILD] edge: R7-18 Try a change keeps its title and trail after a reload, apart from Change', async ({ page }) => {
    await open(page, '#/services/payments-webhooks?edit=1&try=1&from=build');
    const here = view(page).locator('.crumb [aria-current]');
    await expect(here).toHaveText(/Try a change/, { timeout: 30_000 });
    await page.reload();
    await expect(view(page).locator('.crumb [aria-current]')).toHaveText(/Try a change/, { timeout: 30_000 });
    await expect(page).toHaveURL(/try=1/);
  });

  test('[UC-SERVICE-BUILD] edge: R7-18 the service door\'s quick starts all build at its level', async ({ page }) => {
    await open(page, '#/build');
    const qs = view(page).locator('[data-bk-qs="service"]');
    await expect(qs).toBeVisible({ timeout: 30_000 });
    await expect(qs).not.toContainText('Let an agent act');
  });

  test('[UC-SERVICE-BUILD] edge: R7-31 a person\'s drawing says where they stand by the plates around them, never "in the middle"', async ({ page }) => {
    await open(page, '#/people/james.wilson');
    const note = view(page).locator('.iso-note').first();
    await expect(note).toContainText('james.wilson', { timeout: 30_000 });
    await expect(note).not.toContainText('in the middle');
  });
});
