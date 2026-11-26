import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// The change feed (#600 P15) against the built WASM demo: the window and the type are
// URL keys every control changes, each change opens its entity and the table waits
// behind its toggle.
const T = 20_000;

test.describe('the change feed', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/fleet/feed');
    await expect(page.getByTestId('feed-answer')).toContainText(/changes? in the last 24 hours/, { timeout: T });
  });

  test('the window and the type change the route, and the answer follows', async ({ page }) => {
    await page.getByTestId('feed-window').getByRole('link', { name: '7 days' }).click();
    await expect(page).toHaveURL(/#\/fleet\/feed\?window=7d/);
    await expect(page.getByTestId('feed-answer')).toContainText('in the last 7 days', { timeout: T });
    await page.getByTestId('feed-type').getByRole('link', { name: /^Published/ }).click();
    await expect(page).toHaveURL(/type=publish/);
    await expect(page.getByTestId('feed-window').getByRole('link', { name: '7 days' })).toHaveAttribute('aria-current', 'true');
  });

  test('a change opens its entity, and the table opens only on request', async ({ page }) => {
    await expect(page.locator('main table')).toHaveCount(0);
    const link = page.getByTestId('feed-event').locator('a').first();
    if (await link.count()) {
      const href = await link.getAttribute('href');
      await link.click();
      await expect(page).toHaveURL(new RegExp(href!.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
      await page.goBack();
      await expect(page.getByTestId('feed-answer')).toBeVisible({ timeout: T });
    } else {
      await expect(page.getByTestId('feed-empty')).toBeVisible();
    }
    const toggle = page.getByTestId('feed-table').getByRole('button');
    if (await toggle.count()) {
      await toggle.click();
      await expect(page.locator('main table')).toBeVisible();
    }
  });
});
