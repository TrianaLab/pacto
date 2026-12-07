import { test, expect, type Page } from '@playwright/test';
import { settle } from './ready';

// 515-S14: a building block imported from another installation shows where it came
// from and both suite verdicts inside the publisher mark it already has, on the
// offering page and the offering row. The demo's postgresql-ha was imported from the
// acme-platform catalog (examples/demo/source_starter.go). No new block, column or route.

const T = 20_000;
const PG_ROW = 'a.entity-link[href$="/fleet/offerings/postgresql"]';
const noSideScroll = (page: Page) => page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1));

test.describe('imported offering provenance', () => {
  for (const width of [390, 1280]) {
    test(`the provider mark names the catalog and both verdicts at ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto('/#/fleet/offerings/postgresql');
      const card = page.getByTestId('offering-provider').filter({ hasText: 'postgresql-ha' });
      const line = card.getByTestId('provider-publisher');
      await expect(line).toBeVisible({ timeout: T });
      await settle(page);
      // A long publisher wraps or clips with its full value in a title.
      await expect(line.locator('.cell-clip')).toHaveAttribute('title', /^claims key:/);
      await line.getByRole('button', { name: /^Publisher: / }).focus();
      const tip = line.locator('.prov-tip');
      await expect(tip).toContainText('Imported from acme-platform.');
      await expect(tip).toContainText(/Tested here: passed \(\d{4}-\d{2}-\d{2}\), publisher: passed\./);
      // Each import line is a line of its own.
      expect(await tip.evaluate((el) => getComputedStyle(el).whiteSpace)).toBe('pre-line');
      expect(await tip.evaluate((el) => { const r = el.getBoundingClientRect(); return r.left >= 0 && r.right <= document.documentElement.clientWidth; })).toBe(true);
      expect(await noSideScroll(page)).toBe(true);
      // The other provider was not imported: its mark says nothing of an import.
      const own = page.getByTestId('offering-provider').filter({ hasNotText: 'postgresql-ha' }).getByTestId('provider-publisher');
      await own.getByRole('button', { name: /^Publisher: / }).focus();
      await expect(own.locator('.prov-tip')).not.toContainText('Imported');
    });
  }

  test('the offering row names the catalog its providers were imported from', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto('/#/fleet/offerings');
    const line = page.getByTestId('offering-list').locator('tbody tr').filter({ has: page.locator(PG_ROW) }).getByTestId('offering-publisher');
    await expect(line).toBeVisible({ timeout: T });
    await settle(page);
    await line.getByRole('button', { name: /^Publisher: / }).focus();
    await expect(line.locator('.prov-tip')).toContainText('Imported from acme-platform.');
  });
});
