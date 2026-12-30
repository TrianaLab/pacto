// Unified audit round 12 (fixed in round 13), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC86 shared blocks only from the registry (R12-07), RC67 editors read the draft (R12-16), RC39 layout
// in view (R12-23), RC40 marks with their unit (R12-24), RC63 one undo and hints that retire (R12-25), RC37 one found list
// (R12-30), RC90 one How is this made? (R12-33).
import { test, expect, open, settled, view, LIVE } from './lib';

test.describe('unified audit round 12: the builder, Build pages and drawings', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && /"kind":"canvas"/.test(localStorage.getItem(k) ?? '')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] edge: R12-07 a shared gateway whose certificate does not cover the service is not offered, and the gateways sit in one group', async ({ page }) => {
    await open(page, '#/services/payments-webhooks?edit=1&env=test');
    const q = view(page).locator('[data-cb-pq]');
    await expect(q).toBeVisible({ timeout: 30_000 });
    await q.fill('gateway');
    await expect(view(page).locator('[data-cb-palsvc="edge-gateway"]'), 'not offered').toHaveCount(0);
    await view(page).locator('[data-cb-showmuted]').check();
    await expect(view(page).locator('[data-cb-palsvc="edge-gateway"]')).toHaveAttribute('data-cb-gwwhy', /^not offered/, { timeout: 15_000 });
    await expect(view(page).locator('[data-cb-gwgrp]'), 'one place for gateways').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: R12-16 a golden path\'s open slot closes once the draft holds it, so Choose never loops', async ({ page }) => {
    await open(page, '#/build/service?gp=http-service&from=build');
    await expect(view(page).locator('.cb-room .iso-n[data-name="database"]')).toBeVisible({ timeout: 30_000 });
    // the template drew the database and the policy: nothing is left to choose
    await expect(view(page).locator('[data-cb-msgact="gp-open"]')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-msg]')).not.toContainText('leaves database');
  });

  test('[UC-SERVICE-BUILD] edge: R12-33 a service with nothing selected says how to step down and what the next level changes', async ({ page }) => {
    await open(page, '#/services/payments-webhooks?edit=1&env=test');
    const said = view(page).locator('[data-cb-stepdown-said]').first();
    await expect(said).toContainText(/^How is this made\? Select a block payments-webhooks uses: one level down, the offering: /, { timeout: 30_000 });
    await open(page, '#/build/offer/postgresql');
    await expect(view(page).locator('[data-cb-stepdown-said]').first(), 'the offering\'s overview carries the same step down').toContainText('How is this made? One level down, the interface');
  });

  test('[UC-SERVICE-BUILD] edge: R12-23 the builder at a phone\'s width never scrolls sideways', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, '#/services/payments-webhooks?edit=1&env=test');
    await expect(view(page).getByRole('combobox', { name: 'Showing what runs in' })).toBeVisible({ timeout: 30_000 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  });

  test('[UC-HOME] edge: R12-23 R12-24 full screen keeps the zoom controls in view, and an outside system\'s disc says its unit', async ({ page }) => {
    await open(page, '#/?full=1');
    await settled(page);
    const z = page.locator('#zfit');
    await expect(z).toBeVisible({ timeout: 30_000 });
    const b = (await z.boundingBox())!;
    expect(b.y + b.height, 'the fit button sits inside the viewport').toBeLessThanOrEqual(page.viewportSize()!.height);
    await open(page, '#/');
    await settled(page);
    await page.locator('#ov-ext summary').first().click();
    // one figure, one place (W1): the disc draws no number; its size is the consumer count, said with its unit in its title
    await expect(view(page).locator('.cdot').first()).toHaveAttribute('title', /: \d+ consumers?, /);
  });

  test('[UC-OFFER-ACCEPT] edge: R12-30 what Pacto found is one list by kind, and a portal\'s template is saved as a golden path', async ({ page }) => {
    await open(page, '#/build/catalog');
    await expect(view(page).locator('[data-bk-found-h]')).toBeVisible({ timeout: 30_000 });
    const tpl = view(page).locator('[data-bk-found-flow="golden-path"]').first();
    if (await tpl.count()) {
      await expect(tpl).toHaveText('Save as a golden path');
      await expect(tpl).toHaveAttribute('href', /goal=golden-path/);
    }
    for (const a of await view(page).locator('[data-bk-found-flow="offer"]').all()) await expect(a).toHaveText('Offer it');
  });
});
