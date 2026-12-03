import { test, expect, type Page } from '@playwright/test';
import { pickOption } from './listbox';
import { appReady } from './ready';
import { installScaleFixture } from './layoutGate';

// Browser acceptance for the run records page (#600 P31, `#/metrics/runs`): every primary
// action of the page (the metric picker, the pager, a filter chip, a card's links) changes
// the route, and the table stays behind Search / table view. The scale fixture serves the
// recorded window, as in metrics.spec.ts.

async function openRuns(page: Page, query: string) {
  await page.addInitScript(installScaleFixture);
  await appReady(page, `/#/metrics/runs?${query}`);
  await expect(page.getByRole('heading', { level: 2, name: 'Which runs make up this figure?' })).toBeVisible({ timeout: 30_000 });
}

const total = (page: Page, metric: string) => page.evaluate(async (m) => {
  const w = window as unknown as { __pactoServe: (method: string, path: string, body: string | null) => Promise<{ body: string }> };
  return (JSON.parse((await w.__pactoServe('GET', `/api/stats/records?metric=${m}`, null)).body) as { total: number }).total;
}, metric);

const q = (page: Page) => new URLSearchParams(new URL(page.url()).hash.split('?')[1] ?? '');

test('the metric picker swaps the records and keeps the choice in the URL', async ({ page }) => {
  await openRuns(page, 'metric=blocked');
  await pickOption(page.getByLabel('Records behind'), 'clear');
  await expect.poll(() => q(page).get('metric')).toBe('clear');
  await expect(page.getByTestId('run-card').first()).toContainText('gate clear');
});

test('the pager moves through the records in the URL', async ({ page }) => {
  await openRuns(page, 'metric=clear');
  test.skip((await total(page, 'clear')) <= 25, 'the fixture serves one page of clear records');
  await page.getByTestId('runs-cards-pager-next').click();
  await expect.poll(() => q(page).get('offset')).toBe('25');
  await expect(page.getByTestId('run-card').first()).toBeVisible();
});

test('removing the time chip drops the bucket from the URL', async ({ page }) => {
  await openRuns(page, 'metric=blocked&since=2026-01-01T00:00:00Z&until=2030-01-01T00:00:00Z');
  await page.getByRole('button', { name: 'Remove Time filter' }).click();
  await expect.poll(() => [q(page).get('since'), q(page).get('until')]).toEqual([null, null]);
});

test('a card opens its service and the table waits behind its toggle', async ({ page }) => {
  await openRuns(page, 'metric=blocked');
  const table = page.getByTestId('runs-table');
  await expect(table.locator('table')).toHaveCount(0);
  await table.getByRole('button', { name: /Search \/ table view/ }).click();
  await expect(table.getByTestId('metrics-record').first()).toBeVisible();
  const link = page.getByTestId('run-card').first().locator('.rv-head a').first();
  const href = (await link.getAttribute('href')) ?? '';
  await link.click();
  await expect(page).toHaveURL((u) => u.hash === href);
});
