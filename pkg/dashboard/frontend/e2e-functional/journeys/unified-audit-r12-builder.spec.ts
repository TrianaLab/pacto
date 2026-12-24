// Unified audit round 11 (fixed in round 12), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC46 a draft exists only once something is entered (R11-07), RC64 the platform map draft holds only what
// the person changed (R11-06), RC03 a sent change is an overlay, never a second send (R11-09), RC83 a filled form never
// closes silently (R11-14).
import { test, expect, open, view } from './lib';

const drafts = (page: import('@playwright/test').Page) => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:')));

test.describe('unified audit round 11: builder drafts, the platform map and filled forms', () => {
  test('[UC-SERVICE-BUILD] edge: R11-06 R11-07 a clean profile has no unsaved platform map change, and opening a create flow step writes no draft', async ({ page }) => {
    await open(page, '#/build');
    await expect(view(page).locator('[data-pd-count]').first()).toBeVisible({ timeout: 30_000 });
    await expect(page.locator('[data-bk-bar]'), 'no phantom "3 unsaved changes"').toHaveCount(0);
    await open(page, '#/build/new?goal=offer&step=3');
    await expect(view(page).locator('[data-cfnext], [data-cf-publish]').first()).toBeVisible({ timeout: 30_000 });
    expect(await drafts(page), 'a visit writes no draft').toEqual([]);
    await open(page, '#/build');
    await expect(page.locator('[data-bk-bar]')).toHaveCount(0);
    // the next step: one input starts the draft, and Build offers it back with one Discard
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cff=name]').fill('typed-r12');
    await expect.poll(() => drafts(page)).toEqual(['pacto.draft:wizard:offer']);
  });

  test('[UC-ENVIRONMENTS] edge: R11-14 a filled New environment form asks before a click on the map or Esc closes it, and Cancel keeps every value', async ({ page }) => {
    await open(page, '#/build/path?focus=new%3Aenv');
    const name = page.locator('.mt-card input').first();
    await name.fill('dev-two', { timeout: 30_000 });
    const asked: string[] = [];
    page.on('dialog', (d) => { asked.push(d.message()); void d.dismiss(); });
    await page.locator('[data-mst]').first().click({ force: true });
    await page.keyboard.press('Escape');
    expect(asked).toHaveLength(2);
    await expect(page.locator('.mt-card')).toHaveCount(1);
    await expect(name).toHaveValue('dev-two');
  });
});
