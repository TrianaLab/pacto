import { test, expect, type Page } from '@playwright/test';
import { settle } from './ready';

// Who signed each offering: one muted line under the offering's name on the list and on
// each provider card, with the one provenance mark. Its tip opens by keyboard focus,
// and by a tap on a touch screen, where a title alone is unreachable.

const T = 20_000;
const PG_ROW = 'a.entity-link[href$="/fleet/offerings/postgresql"]';

async function pgPublisher(page: Page) {
  await page.goto('/#/fleet/offerings');
  const list = page.getByTestId('offering-list');
  await expect(list).toBeVisible({ timeout: T });
  const line = list.locator('tbody tr').filter({ has: page.locator(PG_ROW) }).locator('th').getByTestId('offering-publisher');
  await expect(line).toBeVisible();
  await settle(page);
  return line;
}

const noSideScroll = (page: Page) => page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1));

test.describe('offering publisher mark', () => {
  test('the list and the offering page show who signed, and the tip opens by focus', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    const line = await pgPublisher(page);
    await expect(line.locator('[title]')).toHaveAttribute('title', /\S/);
    const btn = line.getByRole('button', { name: /^Publisher: / });
    await btn.focus();
    const tip = line.locator('.prov-tip');
    await expect(tip).toBeVisible();
    await expect(tip).toContainText('Signed by');
    await expect(tip).toContainText('The consumable list says whether you may use it.');
    await btn.blur();
    await expect(tip).toBeHidden();

    await page.locator(PG_ROW).click();
    const card = page.getByTestId('offering-provider').first();
    const own = card.getByTestId('provider-publisher');
    await expect(own).toContainText('Publisher', { timeout: T });
    await own.getByRole('button', { name: /^Publisher: / }).focus();
    await expect(own.locator('.prov-tip')).toContainText('Signature');
    expect(await noSideScroll(page)).toBe(true);
  });

  test.describe('phone, touch', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

    test('a tap opens the tip, which stays on screen', async ({ page }) => {
      const line = await pgPublisher(page);
      const btn = line.getByRole('button', { name: /^Publisher: / });
      const hit = (await btn.boundingBox())!;
      expect(hit.width).toBeGreaterThanOrEqual(44);
      await btn.tap();
      const body = line.locator('.help-body');
      await expect(body).toBeVisible();
      const box = (await body.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(390 + 1);
      expect(await noSideScroll(page)).toBe(true);
    });
  });
});
