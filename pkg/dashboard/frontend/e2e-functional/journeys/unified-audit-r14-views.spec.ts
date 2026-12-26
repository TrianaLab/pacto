// Unified audit round 14, lane views: each test walks what a tester hit and the step after it. Pinned without a browser
// as well: R14-11 in src/app/views/arrives/eachKeys.detector.test.ts, R14-12 in src/app/data/metrics.test.ts.
import { test, expect, open, view } from './lib';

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
});
