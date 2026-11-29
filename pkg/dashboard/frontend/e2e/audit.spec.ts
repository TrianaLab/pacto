import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// Browser acceptance for the Audit log (#600 P31b, `#/audit`) over the demo's seeded
// history: an unreachable registry reads Unknown, the filters live in the URL, Chain draws
// the dangling referrer and the invalid signature as breaks, the export downloads exactly
// the filters and a zoomed event verifies again in place.

const q = (page: Page) => new URLSearchParams(new URL(page.url()).hash.split('?')[1] ?? '');

async function openAudit(page: Page, query = '') {
  await appReady(page, `/#/audit${query ? `?${query}` : ''}`);
  await expect(page.getByTestId('audit-registries')).toBeVisible({ timeout: 30_000 });
}

test('the sidebar pins the Audit log beside Data sources', async ({ page }) => {
  await appReady(page, '/#/fleet');
  await page.getByRole('link', { name: 'Audit log' }).first().click();
  await expect.poll(() => new URL(page.url()).hash).toBe('#/audit');
  await expect(page.getByTestId('audit-stream')).toBeVisible({ timeout: 30_000 });
});

test('an unreachable registry is Unknown, never an empty list', async ({ page }) => {
  await openAudit(page);
  await expect(page.getByTestId('audit-registries')).toContainText('harbor.labs.acme.io');
  await expect(page.getByTestId('audit-registries')).toContainText('Unknown: not read');
  await openAudit(page, 'registry=harbor.labs.acme.io');
  await expect(page.getByTestId('audit-unknown')).toContainText(/missing here means unknown, not none/i);
  await expect(page.getByTestId('audit-export')).toContainText('Export Unknown');
});

test('a filter goes into the URL and narrows the stream', async ({ page }) => {
  await openAudit(page);
  const all = await page.getByTestId('audit-event').count();
  await page.getByTestId('audit-filter-action').click();
  await page.getByRole('option', { name: /^promoted/ }).click();
  await page.keyboard.press('Escape');
  await expect.poll(() => q(page).get('action')).toBe('promoted');
  await expect(page.getByTestId('audit-event').first()).toContainText('promoted');
  expect(await page.getByTestId('audit-event').count()).toBeLessThanOrEqual(all);
});

test('Chain draws the dangling referrer and the invalid signature as breaks', async ({ page }) => {
  await openAudit(page, 'show=chain&range=all');
  const chain = page.getByTestId('audit-chain');
  await expect(chain).toContainText('missing subject', { timeout: 30_000 });
  await expect(chain).toContainText('invalid: the signature does not match the content');
  await chain.getByRole('button', { name: 'Only problems' }).click();
  await expect.poll(() => q(page).get('problems')).toBe('1');
  await chain.getByRole('button', { name: 'Next problem' }).click();
  await expect(page.locator('[data-audit-problem]:focus')).toHaveCount(1);
});

test('the export downloads exactly the filters under a name that says them', async ({ page }) => {
  await openAudit(page, 'action=approved&range=all');
  await expect(page.getByTestId('audit-export')).toContainText(/Export \d+ rows?/);
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('audit-export-ndjson').click()]);
  expect(download.suggestedFilename()).toMatch(/^pacto-audit_action-approved_start\.\.\d{4}-\d{2}-\d{2}\.ndjson$/);
});

test('a zoomed event keeps its place and verifies again', async ({ page }) => {
  await openAudit(page, 'range=all');
  await page.getByTestId('audit-event').nth(2).getByRole('link', { name: /^Details/ }).click();
  const zoom = page.getByTestId('audit-zoom');
  await expect(zoom).toBeInViewport({ timeout: 30_000 });
  await expect.poll(() => q(page).get('focus')).toMatch(/^sha256:/);
  await zoom.getByTestId('audit-verify').click();
  await expect(zoom.getByTestId('audit-verified')).toContainText(/Still holds|Does not hold/);
});

test('j and k step between the problems of the Chain', async ({ page }) => {
  await openAudit(page, 'show=chain&range=all');
  await expect(page.getByTestId('audit-chain')).toContainText('missing subject', { timeout: 30_000 });
  await page.keyboard.press('j');
  const first = await page.evaluate(() => document.activeElement?.textContent);
  await expect(page.locator('[data-audit-problem]:focus')).toHaveCount(1);
  await page.keyboard.press('j');
  await page.keyboard.press('k');
  expect(await page.evaluate(() => document.activeElement?.textContent)).toBe(first);
});

test('a Chain zoom steps to the neighbouring revisions', async ({ page }) => {
  await openAudit(page, 'show=chain&range=all');
  const chain = page.getByTestId('audit-chain');
  // The story's objects (payments-api, refunds-worker) are the newest and
  // published one revision each in the tab, so step through a seeded one.
  await chain.locator('[data-testid="audit-chain-object"]:not([aria-label^="payments-api,"]):not([aria-label^="refunds-worker,"])').first().locator('.ch-blk').nth(1).click();
  const nb = page.getByTestId('audit-neighbours');
  await expect(nb).toBeVisible({ timeout: 30_000 });
  const before = q(page).get('focus');
  await nb.getByRole('link', { name: /^Earlier revision/ }).click();
  await expect.poll(() => q(page).get('focus')).not.toBe(before);
  await expect(page.getByTestId('audit-zoom')).toBeInViewport();
});

test('Save this view keeps the filters under a name', async ({ page }) => {
  await openAudit(page, 'action=approved&range=all');
  await page.getByTestId('audit-save').click();
  const saved = page.getByTestId('audit-saved');
  await expect(saved.getByRole('link', { name: 'approved · all time' })).toBeVisible();
  await openAudit(page);
  await saved.getByRole('link', { name: 'approved · all time' }).click();
  await expect.poll(() => q(page).get('action')).toBe('approved');
});

test('the volume strip stacks by action group and keys each in words', async ({ page }) => {
  await openAudit(page, 'range=all');
  const strip = page.getByTestId('audit-strip');
  await expect(strip.locator('rect.t-info').first()).toBeAttached();
  await strip.getByText('How to read this').click();
  await expect(strip.getByTestId('how-to-read')).toContainText('approved, promoted or provisioned');
});
