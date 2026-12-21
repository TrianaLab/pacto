// Cold test round 16, the data and preview lane, with unified audit U19: a temporary environment has one identity (its
// id stays in the address, so a reload opens the same one), its status speaks plainly with terminal commands under
// Details and logs in a docked area (C12, C13), the picker names it whole (M8) and the palette names the action as the
// builder's button does (U19).
import { type Page } from '@playwright/test';
import { test, expect, view, settled, LIVE } from './lib';

const SVC = 'payments-webhooks';
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
const pal = async (page: Page, q: string) => { await view(page).locator('[data-cb-pq]').fill(q); await view(page).locator(`[data-cb-pal^="off:${q}"]`).first().click(); await view(page).locator('[data-cb-pq]').fill(''); };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys start a temporary environment in the browser demo\'s tab');

  test('[UC-SERVICE-BUILD] edge: r16 U19 the temporary environment keeps its id in the address, speaks plainly and reopens after a reload', async ({ page }) => {
    test.setTimeout(240_000);
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`?n=${Math.random().toString(36).slice(2)}#/services/${SVC}?edit=1`); await settled(page); await ready(page);
    await expect(view(page).locator('[data-cb-preview]'), 'U19: one name for the action').toHaveText('Try in a temporary environment');
    await pal(page, 'cache');
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await expect.poll(() => new URL(page.url()).hash, { message: 'U19: its id is in the address', timeout: 20_000 }).toMatch(/[?&]preview=preview-[a-z0-9]+/);
    const id = /preview=(preview-[a-z0-9]+)/.exec(new URL(page.url()).hash)![1];
    // M8: the picker names it by its id first, so a narrow select never cuts the id off
    await expect(view(page).locator('[data-cb-envsel] option[data-cb-envsel-pv]')).toHaveText(`${id} (temporary)`, { timeout: 60_000 });
    await expect(view(page).locator('[data-cb-envwhy]'), 'the header says the drawing shows it').toContainText(`The drawing shows the temporary environment ${id}.`);
    // C12: no namespace, kubectl or tool name in the status; they wait under Details
    await expect(pv).not.toContainText('namespace');
    await expect(view(page).locator('[data-cb-pvcli]')).toBeHidden();
    await view(page).locator('[data-cb-pvdetails] > summary').click();
    await expect(view(page).locator('[data-cb-pvcli]')).toContainText(id);
    // the next step a person takes: reload, and the same temporary environment opens from the address
    await page.reload(); await settled(page); await ready(page);
    await expect(view(page).locator('[data-cb-envsel] option[data-cb-envsel-pv]')).toHaveText(`${id} (temporary)`, { timeout: 60_000 });
  });

  test('[UC-SERVICE-BUILD] edge: r16 U19 the search palette names the action as the builder\'s button does', async ({ page }) => {
    await page.goto(`?n=${Math.random().toString(36).slice(2)}#/services/${SVC}`); await settled(page);
    await page.locator('#top-search').click();
    await page.locator('#sq').fill('temporary');
    await expect(page.locator('#sres [role=option]').filter({ hasText: `Try in a temporary environment: ${SVC}` }).first()).toBeVisible({ timeout: 15_000 });
  });
});
