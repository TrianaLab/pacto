// Unified audit round 5, lane builder: one regression journey per finding, each over the shared rule that fixes its class
// and walked to the next step a person takes. RC08 a golden-path start is the service it makes (R5-02), RC25 every
// builder door says its intent and keeps its origin (R5-27), RC09 one declare door (R5-29), RC26 the path taken one level
// down and the producer goal's one home (R5-26), RC40 a repository's runs drawn first (R5-23).
import { test, expect, open, view } from './lib';

test.describe('unified audit round 5: builder doors, declare, levels and drawings', () => {
  test('[UC-SERVICE-BUILD] edge: R5-02 a golden-path start is coded as the service it makes, with every file its plan generates', async ({ page }) => {
    await open(page, '#/offerings?tab=start');
    await view(page).locator('[data-gp-start="http-service"]').first().click();
    // R6-24 (RC25): the heading follows the door (Start from http-service), as the trail does
    await expect(view(page).locator('h1.cb-h1')).toContainText('Start from http-service', { timeout: 30_000 });
    // the policy the golden path promises is drawn with the service
    await expect(view(page).locator('.iso-svg [data-key]').filter({ hasText: /http/i }).first()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('.cb-head [data-code-btn], .cb-head button', { hasText: 'Code' }).first().click();
    const code = page.locator('[role=dialog]').last();
    await expect(code).toContainText('from the golden path http-service');
    await expect(code).not.toContainText(/\d+-golden-path-/);
  });

  test('[UC-SERVICE-BUILD] edge: R5-27 adding an offering from Offerings says so in the trail and keeps Offerings marked once a service is picked', async ({ page }) => {
    await open(page, '#/build/service?add=redis&from=offerings');
    await expect(view(page).locator('.crumb [aria-current]')).toHaveText('Add redis to a service', { timeout: 30_000 });
    await expect(view(page).locator('.crumb a').first()).toHaveText('Offerings');
    await open(page, '#/services/payments-webhooks?edit=1&add=redis&from=offerings');
    await expect(view(page).locator('.crumb [aria-current]')).toHaveText('Add redis', { timeout: 30_000 });
    await expect(view(page).locator('.crumb a').first()).toHaveText('Offerings');
    await expect(page.locator('[data-route="offerings"]')).toHaveAttribute('aria-current', /page|true/);
  });

  test('[UC-DECLARE] edge: R5-29 ?declare=1 alone opens the declare flow on a workload start listing what Pacto found', async ({ page }) => {
    await open(page, '#/build/service?declare=1');
    await expect(view(page).locator('[data-cb-foundh], [data-cb-found-none]').first()).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('.crumb [aria-current]')).toHaveText(/Describe/);
    const w = view(page).locator('[data-cb-foundw]').first();
    if (await w.count()) { await w.click(); await expect(page).toHaveURL(/declare=1/); await expect(page, 'the door adopts the namespace/kind/name, never the label').toHaveURL(/adopt=[^&]+%2F[^&]+%2F/); }
  });

  test('[UC-ADD-CLUSTER] edge: R5-26 the producer goal opens Add a cluster; a level stepped down from the builder trails the path taken', async ({ page }) => {
    await open(page, '#/build?goal=producer');
    await expect(page).toHaveURL(/#\/sources\/add-cluster/);
    await open(page, '#/build/offer/postgresql?tab=built&back=%23%2Fservices%2Fpayments-webhooks%3Fedit%3D1&from=payments-webhooks');
    const crumb = view(page).locator('.crumb').first();
    await expect(crumb).toContainText('payments-webhooks');
    await expect(crumb).toContainText('Edit');
    await expect(crumb).not.toContainText('A service');
  });

  test('[UC-SERVICE-BUILD] edge: R5-23 a repository\'s runs are drawn as marks, the list behind Show as a list', async ({ page }) => {
    await open(page, '#/repositories/github.com/trianalab/orders-service');
    const strip = view(page).locator('[data-run-strip]');
    await expect(strip.locator('a').first()).toHaveAttribute('aria-label', /orders-service/, { timeout: 30_000 });
    await expect(view(page).locator('[data-run-list]')).not.toHaveAttribute('open', '');
  });
});
