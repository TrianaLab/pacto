// Unified audit round 14, lane views: each test walks what a tester hit and the step after it. Pinned without a browser
// as well: R14-11 in src/app/views/arrives/eachKeys.detector.test.ts, R14-12 in src/app/data/metrics.test.ts.
import { test, expect, open, view, settled, acceptGates, LIVE, type Page } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();

test.describe('unified audit round 14: views', () => {
  test('[UC-OFFER-AUTHOR] edge: R14-11 the offer, golden-path and agent wizards open on every entry, and the next step does too', async ({ page }) => {
    for (const goal of ['offer', 'golden-path', 'agent']) {
      await open(page, `#/build/new?goal=${goal}&step=1`);
      await expect(view(page).locator('.cf-stepnav'), goal).toBeVisible({ timeout: 30_000 });
      await expect(view(page)).not.toContainText('could not load');
      await expect(view(page)).not.toContainText('svelte.dev');
    }
    // the next step a person takes: pick a found release and go on to Choices
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab="found"]').click();
    await view(page).locator('[data-cfpick^="found|"], [data-cfpick^="run|"]').first().click();
    await open(page, '#/build/new?goal=offer&step=2');
    await expect(view(page)).not.toContainText('could not load');
  });

  test('[UC-APPROVE] edge: R14-10 a decision keeps its page once it stops waiting: the outcome reads, with its Audit record', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s seeded decision');
    test.setTimeout(240_000);
    const id = 'prod/payments-service-promote-cef8df7338ff';
    await open(page, `#/delivery/decisions/${id}`);
    await view(page).locator('.ph [data-act^="approve:"]').click();
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click();
    // once the Undo window closes the write goes; the decision then stops waiting
    await expect(view(page).locator('.ph [data-act^="approve:"]')).toHaveCount(0, { timeout: 60_000 });
    await page.evaluate(() => { location.hash = '#/delivery'; }); await settled(page);
    await page.waitForTimeout(30_000);
    await page.evaluate((h) => { location.hash = h; }, `#/delivery/decisions/${id}`); await settled(page);
    await expect(view(page)).not.toContainText(/not found/i, { timeout: 30_000 });
    await expect(view(page).locator('h1')).toContainText('payments-service');
    await expect(view(page).locator('.ph [data-act^="approve:"]'), 'read-only once decided').toHaveCount(0);
    await expect(view(page).locator('a[href^="#/audit"]').first()).toBeVisible();
    // and after a reload, from a fresh read
    await page.reload(); await settled(page);
    await expect(view(page)).not.toContainText(/not found/i, { timeout: 30_000 });
  });

  test('[UC-APPROVE] edge: R14-10 a refused decision keeps its page read-only, with the reason and its Audit record, after a reload too', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s seeded decision');
    test.setTimeout(240_000);
    const id = 'prod/payments-webhooks-promote-1d2db08ec9';
    await open(page, `#/delivery/decisions/${id}`);
    await view(page).locator('.ph [data-act^="hold:"]').first().click();
    await dialog(page).locator('textarea, input[type=text], input:not([type])').first().fill('not now, the webhooks release waits for the partner window');
    await dialog(page).locator('.btn.primary').first().click();
    await expect(view(page)).toContainText('Rejected by Alice', { timeout: 60_000 });
    for (const fresh of [false, true]) {
      if (fresh) await page.reload(); else await page.evaluate(() => { location.hash = '#/delivery'; });
      await settled(page);
      await page.evaluate((h) => { location.hash = h; }, `#/delivery/decisions/${id}`); await settled(page);
      await expect(view(page)).not.toContainText(/not found/i, { timeout: 30_000 });
      await expect(view(page)).toContainText('Reason: not now');
      await expect(view(page).locator('[data-act^="approve:"], [data-act^="hold:"]'), 'read-only once decided').toHaveCount(0);
      await expect(view(page).getByRole('link', { name: 'See in Audit log' })).toBeVisible();
    }
  });

  test('[UC-PROMOTE] edge: R14-14 Unfreeze and Why waiting? on Delivery are buttons, and each opens what it says', async ({ page }) => {
    test.skip(LIVE, 'the demo\'s seeded frozen Stage');
    await open(page, '#/delivery');
    const w = view(page).locator('#dl-waiting');
    await expect(w.getByRole('link', { name: /^(Unfreeze|Why waiting\?)$/ })).toHaveCount(0);
    await w.getByRole('button', { name: 'Why waiting?' }).first().click();
    await expect(page).toHaveURL(/drill=checks/);
    await open(page, '#/delivery');
    await view(page).locator('#dl-waiting').getByRole('button', { name: 'Unfreeze' }).first().click();
    await expect(page).toHaveURL(/#\/stages\/[^?]+\?op=resume/);
  });
});
