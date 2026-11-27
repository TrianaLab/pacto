import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// #600 P22: the target, Stage and cluster pages. Each page's primary marks and cards
// change the route on click, and the headlines come from the status model.
const T = 30_000;
const TARGET = '/#/fleet/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11%2Fprod%2FDeployment%2Fpayments-service';

test('the target page leads with its strip and figure, and its cluster opens the cluster page', async ({ page }) => {
  await appReady(page, TARGET);
  await expect(page.getByTestId('status-strip')).toBeVisible({ timeout: T });
  await expect(page.getByTestId('target-figure').getByRole('heading', { name: 'Does what runs match what the contract declares?' })).toBeVisible();
  await expect(page.getByTestId('target-coverage')).toContainText(/evaluated|No conformance check applies/);
  // The header and the strip tell one truth.
  const state = await page.getByTestId('header-state').getAttribute('data-state');
  const worst = page.getByTestId('status-strip').locator('.ss-worst');
  if (await worst.count()) await expect(worst).toHaveAttribute('data-state', state ?? '');
  await page.getByTestId('target-cluster').getByRole('link').click();
  await expect(page).toHaveURL(/#\/fleet\/clusters\//, { timeout: T });
  await expect(page.getByTestId('cluster-headline')).toBeVisible({ timeout: T });
});

test('the cluster page names its channel and opens a namespace of targets', async ({ page }) => {
  await appReady(page, '/#/fleet/sources');
  await page.getByTestId('source-cluster').filter({ hasText: 'us-west' }).getByTestId('source-cluster-link').click();
  await expect(page).toHaveURL(/#\/fleet\/clusters\//, { timeout: T });
  await expect(page.getByTestId('page-title')).toContainText('us-west', { timeout: T });
  await expect(page.getByTestId('cluster-channel-line')).toContainText('Down');
  await page.goto('/#/fleet/clusters/eu-prod');
  const card = page.getByTestId('cluster-namespace-list').locator('a.cv-ns').first();
  await expect(card).toBeVisible({ timeout: T });
  await card.click();
  await expect(page).toHaveURL(/#\/fleet\/targets\?.*cluster=/, { timeout: T });
});

test('the Stage page draws what flows in and out and opens a signed record', async ({ page }) => {
  await appReady(page, '/#/delivery/stages/prod/payments');
  const head = page.getByTestId('stage-headline');
  await expect(head).toBeVisible({ timeout: T });
  // A Stage with a target that does not conform never reads compliant everywhere.
  if ((await head.getAttribute('data-state')) === 'err') await expect(head).not.toContainText('compliant in every');
  await expect(page.getByTestId('stage-figure').getByRole('heading', { name: /What flows into .+, and where does it go\?/ })).toBeVisible();
  await expect(page.getByTestId('stage-changes').locator('> li').first()).toBeVisible({ timeout: T });
  const rec = page.locator('.sv-rec').first();
  if (await rec.count()) {
    await rec.click();
    await expect(page).toHaveURL(/record=/);
    await expect(page.getByTestId('record-panel')).toBeVisible({ timeout: T });
  }
  // A placed target or a feeding Stage in the figure opens its page.
  const mark = page.getByTestId('stage-figure').locator('a[href*="/fleet/targets/"], a[href*="/delivery/stages/"]').first();
  if (await mark.count()) {
    const href = await mark.getAttribute('href');
    await mark.click();
    await expect(page).toHaveURL(new RegExp(href!.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '$'), { timeout: T });
  }
});
