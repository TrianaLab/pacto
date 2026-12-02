import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';
import { installScaleFixture } from './layoutGate';

// The adoption surfaces (511-S9) on the scale fixture's adoption answers
// (window.__pactoAdoption), so they need no demo data: the Delivery view's Adoption
// block, the operation page's Objects figure and the service page's Adoption line,
// with delivery on and off.

const T = 30_000;
const UID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/;

async function withAdoptions(page: Page, mode: true | 'nodelivery' = true) {
  await page.addInitScript(installScaleFixture);
  await page.addInitScript((m) => { (window as unknown as { __pactoAdoption?: unknown }).__pactoAdoption = m; }, mode);
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

async function block(page: Page) {
  await page.goto('/#/delivery/environments');
  const b = page.getByTestId('adoption-block');
  await expect(b).toBeVisible({ timeout: T });
  await b.locator(':scope > summary').click();
  return b;
}

test('the Adoption block draws one figure per application and its card opens the change', async ({ page }) => {
  await withAdoptions(page);
  const b = await block(page);
  await expect(b.getByTestId('adoption-unlisted')).toContainText('Applications in vault');
  await expect(b.getByTestId('adoption-figure')).toHaveCount(25); // the OCIOps rows of the first page of 50
  await expect(b.getByTestId('adoption-table')).toHaveCount(0);
  await b.getByTestId('adoption-operation').first().click();
  await expect(page).toHaveURL(/#\/delivery\/changes\/test\/pay-agent-promote-17$/);
});

test('a live update queues behind the n updates bar until the reader applies it', async ({ page }) => {
  await withAdoptions(page);
  const b = await block(page);
  const card = b.getByTestId('adoption-operation').first();
  await expect(card).toContainText('a person approves the source switch');
  await page.evaluate(() => {
    (window as unknown as { __pactoAdoptionLive?: boolean }).__pactoAdoptionLive = true;
    window.dispatchEvent(new Event('pacto:refresh'));
  });
  const bar = b.getByTestId('adoption-updates');
  await expect(bar).toHaveText('1 update · Apply', { timeout: T });
  await expect(card).toContainText('a person approves the source switch');
  await bar.click();
  await expect(card).toContainText('approved, applying');
  await expect(bar).toHaveCount(0);
});

test('no raw uid in labels on the four adoption routes', async ({ page }) => {
  await withAdoptions(page);
  const b = await block(page);
  expect(await b.innerText()).not.toMatch(UID);
  for (const [hash, id] of [['/#/fleet', 'first-value'], ['/#/delivery/changes/test/pay-agent-promote-17', 'objects-diff'], ['/#/fleet/services/payments-service', 'adoption-line']]) {
    await page.goto(hash);
    const el = page.getByTestId(id).first();
    await expect(el).toBeVisible({ timeout: T });
    expect(await el.innerText(), id).not.toMatch(UID);
  }
});

test('a refused switch shows its code, closest value and the CLI and MCP equivalent', async ({ page }) => {
  await withAdoptions(page);
  const b = await block(page);
  const r = b.getByTestId('refusal').first();
  await expect(r).toHaveAttribute('data-code', 'NoSignedBundle');
  await expect(r.getByTestId('refusal-next')).toContainText('pacto block plan adoption/');
  await r.locator('summary').click();
  await expect(r.getByTestId('refusal-closest')).toContainText('oci');
  await expect(r.getByTestId('refusal-mcp')).toContainText('pacto_block_plan');
});

test('the table waits behind its toggle, and Show more reads the next page', async ({ page }) => {
  await withAdoptions(page);
  const b = await block(page);
  await b.getByTestId('adoption-table-toggle').click();
  await expect(b.getByTestId('adoption-table').locator('tbody tr')).toHaveCount(25);
  await b.getByTestId('adoption-more').click();
  await expect(b.getByTestId('adoption-table').locator('tbody tr')).toHaveCount(50, { timeout: T });
});

test('the operation page shows the objects diff and the source switch', async ({ page }) => {
  await withAdoptions(page);
  await page.goto('/#/delivery/changes/test/pay-agent-promote-17');
  const f = page.getByTestId('objects-diff');
  await expect(f).toBeVisible({ timeout: T });
  await expect(f.getByTestId('objects-changed')).toContainText('spec.template.spec.containers');
  await expect(f.getByTestId('objects-unknown')).toContainText('a chart template Pacto does not render');
  await expect(f.getByTestId('objects-source')).toContainText('oci://ghcr.io/acme/');
});

for (const mode of [true, 'nodelivery'] as const) {
  test(`the service page says its adoption step${mode === 'nodelivery' ? ' with delivery off' : ''}`, async ({ page }) => {
    await withAdoptions(page, mode);
    await page.goto('/#/fleet/services/payments-service');
    const line = page.getByTestId('adoption-line').first();
    await expect(line).toContainText('Adoption: OCIOps · switch waits for a person', { timeout: T });
    await expect(line.locator('a')).toHaveCount(mode === 'nodelivery' ? 0 : 1);
  });
}

for (const theme of ['dark', 'light'] as const) {
  test.describe(`axe (${theme})`, () => {
    test.use({ colorScheme: theme });
    test.beforeEach(async ({ page }) => {
      if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
    });
    test('the four adoption routes have no violations', async ({ page }) => {
      await withAdoptions(page);
      await block(page);
      await audit(page, 'delivery, adoption block');
      await page.goto('/#/fleet');
      await expect(page.getByTestId('first-value')).toBeVisible({ timeout: T });
      await audit(page, 'my work, first value');
      await page.goto('/#/delivery/changes/test/pay-agent-promote-17');
      await expect(page.getByTestId('objects-diff')).toBeVisible({ timeout: T });
      await audit(page, 'operation, objects diff');
      await page.goto('/#/fleet/services/payments-service');
      await expect(page.getByTestId('adoption-line').first()).toBeVisible({ timeout: T });
      await audit(page, 'service page, adoption line');
    });
  });
}
