// Unified audit round 14 (fixed in round 15), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC85 start doors and door intents (R14-01), RC46 Discard draft after a reload (R14-08), RC67 one editor per
// route (R14-17), RC39 one-row drawing bar and the label floor (R14-22).
import { test, expect, open, view, LIVE } from './lib';

const STARTS = ['golden-path', 'scratch', 'workload', 'repo', 'external'];

test.describe('unified audit round 14: the builder', () => {
  test.skip(LIVE, 'the builder journeys keep drafts in the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => { if (!sessionStorage.getItem('r14b')) { Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && k.includes('"canvas"')).forEach((k) => localStorage.removeItem(k)); sessionStorage.setItem('r14b', '1'); } }); });

  test('[UC-SERVICE-BUILD] edge: R14-01 New service offers every start door, and the next step starts one', async ({ page }) => {
    await open(page, '#/build/service?env=test');
    for (const k of STARTS) await expect(view(page).locator(`[data-cb-start="${k}"]`).first(), k).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-startwhy]'), 'a person who may start one reads no refusal').toHaveCount(0);
    await view(page).locator('[data-cb-start="scratch"]').click();
    await expect(view(page).locator('[name="svc.name"]')).toBeVisible();
  });

  test('[UC-SERVICE-BUILD] edge: R14-01 a declare door opens pre-filled from what Pacto saw, never the bare picker', async ({ page }) => {
    await open(page, '#/build/service?declare=1&from=service:legacy-billing');
    await expect(view(page).locator('[data-cb-pickh]'), 'the declare flow opens, not "Which service?"').toHaveCount(0, { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-msg]')).toContainText(/legacy-billing/, { timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: R14-01 an add door waits for the permission and applies, never "still reading" and nothing added', async ({ page }) => {
    await open(page, '#/services/payments-webhooks?edit=1&env=test&add=postgresql&from=offerings');
    const msg = view(page).locator('[data-cb-msg]');
    await expect(msg).toContainText(/postgresql/, { timeout: 30_000 });
    await expect(msg).not.toContainText('still reading who may act');
    await expect(view(page).locator('[data-cb-bar]')).not.toHaveAttribute('data-cb-bar', '0');
  });

  test('[UC-SERVICE-BUILD] edge: R14-08 a kept draft offers Discard draft after a reload, and Discard takes it back', async ({ page }) => {
    // a draft is kept once the person's own input changes the drawing (R12-06): the first add is from the Add list
    await open(page, '#/services/payments-webhooks?edit=1&env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('postgresql'); await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    const bar = view(page).locator('[data-cb-bar]');
    await expect(bar).not.toHaveAttribute('data-cb-bar', '0', { timeout: 30_000 });
    await page.reload();
    await expect(view(page).locator('[data-cb-discard-draft]'), 'the kept draft is the person\'s own, whatever the permission read').toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-discard-draft]').click();
    await expect(bar).toHaveAttribute('data-cb-bar', '0');
  });

  for (const width of [1280, 1440]) {
    test(`[UC-SERVICE-BUILD] edge: R14-22 at ${width} px the drawing's bar is one row and no builder label draws under 8 px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await open(page, '#/services/payments-webhooks?edit=1&env=test');
      await expect(view(page).locator('.cb-room .iso-n[data-name="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
      await page.waitForTimeout(800); // the label pass runs once the face is measured
      const m = await page.evaluate(() => {
        const bar = document.querySelector('main .view.on .cb-room .iso-ui.tl')!, btns = [...bar.querySelectorAll<HTMLElement>('.btn, button')].filter((b) => b.offsetParent);
        const rows = new Set(btns.map((b) => Math.round(b.getBoundingClientRect().top))).size;
        const px = [...document.querySelectorAll<SVGTextElement>('main .view.on .cb-room .pl > text')].map((t) => parseFloat(getComputedStyle(t).fontSize) * Math.abs(t.getScreenCTM()?.a ?? 0)).filter((x) => x > 0);
        return { rows, min: Math.min(...px) };
      });
      expect(m.rows, 'one row of controls over the drawing').toBe(1);
      expect(m.min, 'the smallest label in the loaded face').toBeGreaterThanOrEqual(7.95);
    });
  }
});
