// Unified audit round 10 (fixed in round 11), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC46 one draft per object and source with one pending count (R10-07), RC25 builder doors keep their intent
// across a reload (R10-08), RC64 the planned change is what is published (R10-06).
import { test, expect, open, settled, view } from './lib';

// a new service's draft started from the golden path http-service, as the builder keeps it in the one draft store
const seedGpDraft = (page: import('@playwright/test').Page) => page.evaluate(() => {
  const id = 'cvr11', scope = 'payments-http-service';
  const value = { id, env: 'test', scope, at: '2026-12-24T08:00:00Z', nodes: [{ id: 'n1', kind: 'service', name: scope, start: { k: 'golden-path', ref: 'r', gp: 'http-service' } }], edges: [] };
  localStorage.setItem(`pacto.draft:canvas:${id}`, JSON.stringify({ kind: 'canvas', name: id, target: { kind: 'service', name: scope }, rev: '', base: null, value, asked: null, at: Date.now(), since: Date.parse(value.at), fleet: '' }));
});

test.describe('unified audit round 10: builder drafts, doors and the planned change', () => {
  test('[UC-SERVICE-BUILD] edge: R10-07 a golden path that already started a draft offers it back, and Build lists it once with Discard', async ({ page }) => {
    await open(page, '#/build');
    await seedGpDraft(page);
    await open(page, '#/build/service?gp=http-service&from=build');
    const back = view(page).locator('[data-cb-offerback="http-service"]');
    await expect(back).toContainText('payments-http-service', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-restart="http-service"]')).toBeVisible();
    await expect(view(page).locator('[data-cb-resume="payments-http-service"]')).toHaveCount(1);
    // the next step: Build lists the one draft, and it can be thrown away from there
    await open(page, '#/build');
    const rows = view(page).locator('.pend-drafts [data-draft-local]');
    await expect(rows).toHaveCount(1, { timeout: 30_000 });
    await view(page).locator('.pend-drafts [data-draft-discard]').first().click();
    await expect(rows).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: R11-07 a golden path\'s card pressed again moves focus to its draft\'s Continue', async ({ page }) => {
    await open(page, '#/build');
    await seedGpDraft(page);
    await open(page, '#/build/service?gp=http-service&from=build');
    await expect(view(page).locator('[data-cb-offerback="http-service"]')).toContainText('payments-http-service', { timeout: 30_000 });
    await view(page).locator('[data-cb-gp="http-service"]').click();
    await expect(view(page).locator('[data-cb-resume="payments-http-service"]')).toBeFocused();
  });

  test('[UC-DECLARE] edge: R10-08 a declare draft survives a reload under its own title, with its changes', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await view(page).locator('[data-declare-door]').first().click({ timeout: 30_000 });
    await expect(view(page).locator('h1.cb-h1')).toHaveText('Describe legacy-billing in a contract', { timeout: 30_000 });
    await expect(page).toHaveURL(/[?&]draft=/, { timeout: 30_000 });
    await page.reload();
    await settled(page);
    await expect(view(page).locator('h1.cb-h1')).toHaveText('Describe legacy-billing in a contract', { timeout: 30_000 });
    // the draft is open again, never the blank picker of a new service
    await expect(view(page).locator('[data-cb-pickh]')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-author]')).toBeVisible({ timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: R10-08 Build\'s Add a cache asks which existing service gets it, as Offerings does', async ({ page }) => {
    await open(page, '#/build');
    await view(page).getByRole('link', { name: 'Add a cache to a service' }).first().click({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-pickh]')).toHaveText('Which service gets a cache?', { timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: R10-08 a service another team owns offers Propose a change, which opens its builder', async ({ page }) => {
    await open(page, '#/services/subscriptions');
    const door = view(page).locator('[data-svc-change]');
    await expect(door).toHaveText(/^(Change|Propose a change)$/, { timeout: 30_000 });
    await door.click();
    await expect(page).toHaveURL(/#\/services\/subscriptions\?edit=1/);
  });

  test('[UC-OFFER-AUTHOR] edge: R10-06 an offering from an interface implements it: Review never refuses an interface it shows, and says no raw JSON', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab=iface]').click();
    await view(page).getByRole('button', { name: /^postgresql 1\.1\.0/ }).click();
    await view(page).locator('[data-cff=name]').fill('pg-r11');
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    await page.locator('select[data-cfadapter=default] option').nth(2).waitFor({ state: 'attached', timeout: 30_000 });
    await page.evaluate(() => { const e = document.querySelector<HTMLSelectElement>('select[data-cfadapter=default]')!; e.selectedIndex = 2; e.dispatchEvent(new Event('change', { bubbles: true })); });
    await view(page).locator('[data-cff=owner]').fill('payments');
    await view(page).locator('[data-cff=owner]').press('Escape');
    await view(page).locator('[data-cfnext="3"]').click();
    const main = view(page);
    await expect(main).toContainText('Ready to publish', { timeout: 30_000 });
    await expect(main).not.toContainText(/implements no interface|names no digest/);
    await expect(main.locator('.cf-sents')).not.toContainText(/[{}]/);
  });
});
