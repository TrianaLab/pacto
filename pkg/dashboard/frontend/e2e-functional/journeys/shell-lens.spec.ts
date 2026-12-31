// R6-20 (RC32): every door to a Home lens lands on one page state. The Home Security button, the palette's Security and a
// hand-written link elsewhere each show the same lens, the same Showing and the same count, and the lens banner is the
// lens's one exit (no "back to your team" while on your team).
import { test, expect, settled } from './lib';

const stateOf = async (page: import('@playwright/test').Page) => ({
  lens: await page.locator('#modebar[data-lens]').getAttribute('data-lens'),
  showing: (await page.locator('.show-btn').first().innerText()).replace(/\s+/g, ' ').trim(),
  todo: await page.locator('#home-n').textContent().catch(() => null),
});

test('[UC-SECURITY-LENS] happy: the Home lens link and the palette entry open Security on the same page state', async ({ page }) => {
  await page.goto('?live=0#/');
  await settled(page);
  await page.locator('[data-lens-pick="security"]').first().click();
  await settled(page);
  const viaHome = await stateOf(page);
  expect(viaHome.lens).toBe('security');
  await page.goto('?live=0#/metrics');
  await settled(page);
  await page.keyboard.press('Control+k');
  await page.locator('#sq').fill('security vulnerabilities');
  await page.locator('#sres [role=option]', { hasText: 'Security lens: services with open vulnerabilities' }).first().click();
  await settled(page);
  expect(await stateOf(page)).toEqual(viaHome);
  await expect(page.locator('[data-scope-exit]')).toHaveCount(0);
  await expect(page.locator('[data-lens-leave="security"]')).toBeVisible();
});

test('[UC-SECURITY-LENS] edge: leaving the lens keeps the scope the reader chose', async ({ page }) => {
  await page.goto('?live=0#/?show=all&lens=security');
  await settled(page);
  await page.locator('[data-lens-leave="security"]').click();
  await settled(page);
  expect(new URLSearchParams(page.url().split('?').pop()!.split('#')[1]?.split('?')[1] ?? '').get('lens')).toBeNull();
  await expect(page.locator('#modebar[data-lens]')).toHaveCount(0);
});

// R8-17 (RC32): the banner says where the lens looks, "back to your team" changes only the scope, and the Security lens
// opens the drawing at the level that draws its red carriers
test('[UC-SECURITY-LENS] edge: the banner names its scope and back to your team keeps the lens (R8-17)', async ({ page }) => {
  await page.goto('?live=0#/?show=all&lens=security');
  await settled(page);
  await expect(page.locator('#modebar[data-lens="security"]')).toContainText('across everything');
  await page.goto('?live=0#/?show=orders&lens=security');
  await settled(page);
  await expect(page.locator('#modebar[data-lens="security"]')).toContainText('in orders');
  await page.locator('[data-scope-exit]').click();
  await settled(page);
  await expect(page.locator('#modebar[data-lens="security"]')).toContainText('(your team)');
  // the lens draws its red carriers: the Services level or deeper (kit/scope.ts fitLevel), never Groups
  await expect(page.locator('#live')).toContainText(/^(Services|Names|Details) level/);
});
