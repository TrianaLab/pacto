import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// Browser acceptance for what the dashboard says an agent did (#640 P5), over the demo's
// story world (a hash route boots it with all three requests run): the proposal line and
// the Audit card on payments-api, the operation a proposal removes, the Audit card beside
// Change analysis, an offering request opened from the URL and the agent's refused
// approval on the production decision. Times are the engine's clock: matched as hh:mm.

const T = 30_000;
const AT = /at \d{2}:\d{2}\./;

async function open(page: Page, hash: string) {
  await appReady(page, `/${hash}`);
}

const noSideScroll = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

test('payments-api names its proposal and who made it, and its Audit card opens the Audit log', async ({ page }) => {
  await open(page, '#/fleet/services/payments-api');
  const line = page.getByTestId('proposal-line');
  await expect(line).toBeVisible({ timeout: T });
  await expect(line).toContainText('1 proposed change: 5.0.0.');
  await expect(line.getByTestId('actor-line')).toHaveText(new RegExp(`^Proposed by an agent for alice@acme\\.io ${AT.source}$`));
  await expect(line.getByTestId('actor-line').locator('bdi').first()).toHaveAttribute('title', 'refunds-agent');

  const card = page.getByTestId('audit-card').first();
  await expect(card.getByTestId('audit-card-row').first()).toBeVisible({ timeout: T });
  expect(await card.getByTestId('audit-card-row').count()).toBeLessThanOrEqual(3);
  await expect(card.getByTestId('audit-card-row').first()).toContainText('an agent on behalf of alice@acme.io');
  for (const a of await card.locator('a.ac-obj').all()) expect(await a.getAttribute('title')).toMatch(/^payments-api@/);
  // Keyboard: the card's last link opens the Audit log narrowed to the object.
  const all = card.getByRole('link', { name: 'Open the Audit log' });
  await all.focus();
  await page.keyboard.press('Enter');
  await expect.poll(() => new URL(page.url()).hash).toBe('#/audit?object=payments-api');
  await expect(page.getByTestId('audit-event').first()).toBeVisible({ timeout: T });
});

test('the proposed version opens the operations it removes, and an operation is selected by its link', async ({ page }) => {
  await open(page, '#/fleet/services/payments-api');
  const line = page.getByTestId('proposal-line');
  await expect(line).toBeVisible({ timeout: T });
  await line.getByRole('link', { name: '5.0.0' }).click();
  await expect.poll(() => new URL(page.url()).hash).toMatch(/^#\/fleet\/revisions\/.*against=/);
  const removed = page.getByTestId('operation-removed');
  await expect(removed).toHaveCount(1, { timeout: T });
  await expect(removed).toHaveText('removed in 5.0.0');
  const row = page.getByTestId('contract-operation').filter({ has: removed });
  await expect(row.locator('a.rt-path')).toHaveText('/v1/refunds');
  await row.locator('a.rt-path').click();
  await expect(row.locator('a.rt-path')).toHaveAttribute('aria-current', 'true');
  await expect.poll(() => new URLSearchParams(new URL(page.url()).hash.split('?')[1]).get('op')).toBe('POST /v1/refunds');
});

test('Change analysis carries the Audit card, a published revision opening its own analysis', async ({ page }) => {
  await open(page, '#/fleet/services/payments-api');
  const card = page.getByTestId('audit-card').first();
  const published = card.getByTestId('audit-card-row').filter({ hasText: 'published' }).first();
  await expect(published).toBeVisible({ timeout: T });
  await published.locator('a.ac-obj').click();
  await expect.poll(() => new URL(page.url()).hash).toMatch(/^#\/fleet\/changes\/payments-api\?old=.+&new=/);
  await expect(page.locator('#sec-affected-consumers')).toBeVisible({ timeout: T });
  await expect(page.getByTestId('audit-card').getByTestId('audit-card-row').first()).toBeVisible({ timeout: T });
});

test('an offering request opens from the URL with who asked, what it chose and its Audit log', async ({ page }) => {
  await open(page, '#/fleet/offerings/postgresql?request=refunds-worker');
  const req = page.getByTestId('offering-request');
  await expect(req).toBeVisible({ timeout: T });
  await expect(req.locator('#oe-request-h')).toHaveText('Request: postgresql for refunds-worker');
  await expect(req.getByTestId('actor-line').first()).toHaveText(new RegExp(`^Requested by an agent for alice@acme\\.io ${AT.source}$`), { timeout: T });
  await expect(req.getByTestId('offering-request-values')).toContainText('small', { timeout: T });
  await expect(req.getByTestId('offering-request-environments')).toContainText('dev');
  const refused = req.getByTestId('audit-card-row').filter({ hasText: 'refused' });
  await expect(refused.getByTestId('audit-card-code')).toHaveText('AgentsMayNotApprove', { timeout: T });
});

test('the production decision says an agent tried to approve and was refused', async ({ page }) => {
  await open(page, '#/delivery/history?namespace=production&stage=refunds-worker');
  const link = page.locator('main a[href^="#/delivery/changes/production/"]').first();
  await expect(link).toBeVisible({ timeout: T });
  await link.click();
  await expect(page.getByTestId('decision-agent-refused')).toHaveText('An agent tried to approve: refused with AgentsMayNotApprove; a person approves production.', { timeout: T });
  await expect(page.getByTestId('audit-card').getByTestId('audit-card-code').first()).toHaveText('AgentsMayNotApprove', { timeout: T });
});

test('long values wrap on a phone and keep their title', async ({ page }) => {
  await open(page, '#/fleet/offerings/postgresql?request=refunds-worker');
  await page.setViewportSize({ width: 360, height: 780 });
  const card = page.getByTestId('offering-request').getByTestId('audit-card');
  await expect(card.getByTestId('audit-card-row').first()).toBeVisible({ timeout: T });
  for (const a of await card.locator('a.ac-obj').all()) expect(await a.getAttribute('title')).toBeTruthy();
  expect(await noSideScroll(page)).toBe(true);
});
