import { test, expect, type Locator, type Page } from '@playwright/test';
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

  test('a provider whose signature was not read is never named a signer, nor said checked', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto('/#/fleet/offerings');
    const list = page.getByTestId('offering-list');
    await expect(list).toBeVisible({ timeout: T });
    const line = list.getByTestId('offering-publisher').filter({ has: page.getByRole('button', { name: 'Publisher: not checked', exact: true }) }).first();
    await expect(line).toBeVisible({ timeout: T });
    await settle(page);
    await line.getByRole('button', { name: 'Publisher: not checked', exact: true }).focus();
    const tip = line.locator('.prov-tip');
    await expect(tip).toContainText('Providers not checked. Signature unknown: no source checked these signatures.');
    await expect(tip).not.toContainText('Signed by');
    await expect(tip).not.toContainText('checked against');
  });

  test('a golden path with no readiness checks says so, and the tip opens by focus', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto('/#/fleet/golden-paths');
    const list = page.getByTestId('golden-path-list');
    await expect(list).toBeVisible({ timeout: T });
    const line = list.locator('tbody tr').filter({ has: page.locator('a.entity-link[href*="http-service"]') }).getByTestId('path-no-readiness');
    await expect(line).toContainText('No readiness checks');
    await settle(page);
    await line.getByRole('button', { name: 'No readiness checks' }).focus();
    await expect(line.locator('.prov-tip')).toContainText('Services created from it start without readiness checks.');

    await page.locator('a.entity-link[href*="http-service"]').first().click();
    const own = page.getByTestId('golden-path-no-readiness');
    await expect(own).toContainText('No readiness checks', { timeout: T });
    await own.getByRole('button', { name: 'No readiness checks' }).focus();
    await expect(own.locator('.prov-tip')).toBeVisible();
    expect(await noSideScroll(page)).toBe(true);
  });

  test('postgresql names both signers, and a golden path with readiness checks says nothing', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    const line = await pgPublisher(page);
    await expect(line).toContainText('trianalab');
    await expect(line).toContainText(/key:[0-9a-f]{12}/);
    await page.goto('/#/fleet/golden-paths');
    const list = page.getByTestId('golden-path-list');
    const worker = list.locator('tbody tr').filter({ has: page.locator('a.entity-link[href*="queue-worker"]') });
    await expect(worker).toHaveCount(1, { timeout: T });
    await expect(worker.getByTestId('path-no-readiness')).toHaveCount(0);
  });

  test('an expiring resource raises attention and its Resources row says when', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto('/#/fleet/attention?category=provisioning');
    const item = page.getByTestId('fleet-map-rail-item').filter({ hasText: 'Resource expires soon' });
    await expect(item).toHaveCount(1, { timeout: T });
    await expect(item).toContainText('gift-cards');
    await expect(item).toContainText('expires');

    await page.goto('/#/fleet/services/gift-cards');
    const list = page.getByTestId('service-resources');
    await expect(list).toBeVisible({ timeout: T });
    await expect(list.getByTestId('resource-status').filter({ hasText: 'production' }).first()).toContainText('expires');
    expect(await noSideScroll(page)).toBe(true);
  });

  test.describe('phone, touch', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

    // A tap opens mark's tip, a 44px target whose body stays on screen.
    async function tapOpens(page: Page, mark: Locator, name: string | RegExp) {
      const btn = mark.getByRole('button', { name });
      await btn.scrollIntoViewIfNeeded();
      const hit = (await btn.boundingBox())!;
      expect(hit.width).toBeGreaterThanOrEqual(44);
      await btn.tap();
      const body = mark.locator('.help-body');
      await expect(body).toBeVisible();
      const box = (await body.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(390 + 1);
      expect(await noSideScroll(page)).toBe(true);
    }

    test('a tap opens each mark\'s tip, which stays on screen', async ({ page }) => {
      await tapOpens(page, await pgPublisher(page), /^Publisher: /);

      await page.locator(PG_ROW).click();
      const own = page.getByTestId('offering-provider').first().getByTestId('provider-publisher');
      await expect(own).toContainText('Publisher', { timeout: T });
      await tapOpens(page, own, /^Publisher: /);

      await page.goto('/#/fleet/golden-paths');
      const line = page.getByTestId('golden-path-list').locator('tbody tr').filter({ has: page.locator('a.entity-link[href*="http-service"]') }).getByTestId('path-no-readiness');
      await expect(line).toBeVisible({ timeout: T });
      await settle(page);
      await tapOpens(page, line, 'No readiness checks');
    });
  });
});
