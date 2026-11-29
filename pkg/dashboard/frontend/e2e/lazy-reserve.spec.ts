import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// A lazily loaded view holds its place while it loads (#600 P36e): the overview's fleet map
// arrives after the page around it, and the section below the map moves less than the
// map's tools and legend (never the ~600px of the canvas) when it does.

test('the overview keeps the fleet map canvas reserved while its code loads', async ({ page }) => {
  let release: () => void = () => {};
  const held = new Promise<void>((r) => { release = r; });
  await page.route(/\/assets\/FleetMap-[^/]*\.js$/, async (route) => { await held; await route.continue(); });
  await appReady(page, '/#/fleet');
  const below = page.locator('main [data-reserve]').locator('xpath=following-sibling::*[1]');
  await expect(page.locator('main [data-reserve]')).toBeVisible({ timeout: 30_000 });
  await expect(below).toBeVisible({ timeout: 30_000 });
  const before = (await below.boundingBox())!.y;
  release();
  await expect(page.getByTestId('fleet-map')).toBeVisible({ timeout: 30_000 });
  const after = (await page.getByTestId('fleet-map').locator('xpath=ancestor::section[contains(@class,"fmw")]/following-sibling::*[1]').boundingBox())!.y;
  expect(Math.abs(after - before), `moved from ${before} to ${after}`).toBeLessThan(160);
});
