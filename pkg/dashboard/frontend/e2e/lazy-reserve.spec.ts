import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// A lazily loaded view holds its place while it loads (#600 P36e): the overview's fleet map
// arrives after the page around it, and its placeholder already holds the canvas's block
// size where the map then starts, so the canvas (~600px) never pushes the page down. Only
// the map's own tools, legend and ranked list, which follow its answer, add to it.

test('the overview keeps the fleet map canvas reserved while its code loads', async ({ page }) => {
  let release: () => void = () => {};
  const held = new Promise<void>((r) => { release = r; });
  await page.route(/\/assets\/FleetMap-[^/]*\.js$/, async (route) => { await held; await route.continue(); });
  await appReady(page, '/#/fleet');
  const reserve = page.locator('main [data-reserve]');
  await expect(reserve).toBeVisible({ timeout: 30_000 });
  const before = (await reserve.boundingBox())!;
  expect(before.height, 'the placeholder holds a block size').toBeGreaterThan(400);
  release();
  const canvas = page.getByTestId('fleet-map');
  await expect(canvas).toBeVisible({ timeout: 30_000 });
  const map = (await canvas.locator('xpath=ancestor::section[contains(@class,"fmw")]').boundingBox())!;
  const after = (await canvas.boundingBox())!;
  expect(Math.abs(map.y - before.y), `the map starts where its placeholder did (${before.y} vs ${map.y})`).toBeLessThan(2);
  expect(Math.abs(after.height - before.height), `the canvas is ${after.height}px, its placeholder held ${before.height}px`).toBeLessThan(2);
});
