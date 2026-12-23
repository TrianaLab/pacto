// R6-09 (RC52): an address that names an object the fleet does not hold is the shared not-found, never a record drawn for
// it, and an old address lands on the page that answers its question.
import { test, expect, settled } from './lib';

test('[UC-SEARCH] edge: a request for a service that does not exist is the shared not-found', async ({ page }) => {
  await page.goto('?live=0#/offerings/requests/nope.postgresql');
  await settled(page);
  await expect(page.locator('main h1').first()).toHaveText('Service not found');
  await expect(page.locator('main')).not.toContainText('postgresql for nope');
  await expect(page.locator('main a', { hasText: 'Your requests' }).first()).toBeVisible();
});

test('[UC-SEARCH] happy: the old autonomy address lands on Delivery, which says who approves', async ({ page }) => {
  await page.goto('?live=0#/delivery/autonomy');
  await settled(page);
  await expect(page).toHaveURL(/#\/delivery(\?|$)/);
  await expect(page.locator('[data-moved-from]')).toBeVisible();
});
