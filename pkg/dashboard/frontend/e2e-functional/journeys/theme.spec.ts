// A theme switch repaints every drawing (maintainer 2026-12-20: the 2D maps kept the old theme until a reload). On each
// drawing route the person switches the theme with the real control, the user menu's Switch theme, never reloading, and
// every drawing then paints with the new theme's tokens and none of the old one's; switching back paints the first theme
// again. theme-paints.mjs holds the routes and the in-page measure; the detector job theme-repaint.mjs runs the same.
import type { Page } from '@playwright/test';
import { test, expect, open } from './lib';
import { ROUTES, paints as inPage } from '../theme-paints.mjs';

type Seen = { n: number; oldHits: number; newHits: number; colors: string[] };
const paints = (page: Page, sel: string, was: 'light' | 'dark'): Promise<Seen> => page.evaluate(inPage, { sel, was });

async function switchTheme(page: Page, to: 'light' | 'dark') {
  await page.locator('#user-btn').click();
  const item = page.locator('#theme');
  await expect(item).toHaveText(`Switch to ${to} theme`);
  await item.click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', to);
  await page.keyboard.press('Escape');
}

test.describe('a theme switch repaints every drawing', () => {
  for (const [hash, sel, what] of ROUTES) {
    test(`[UC-MAP] edge: switching the theme repaints ${what} without a reload, and switching back restores it`, async ({ page }) => {
      await page.addInitScript(() => { if (!sessionStorage.getItem('theme-set')) { localStorage.setItem('pacto-theme', 'light'); sessionStorage.setItem('theme-set', '1'); } });
      await open(page, hash);
      await expect.poll(async () => (await paints(page, sel, 'dark')).newHits, { message: `${what} draws in the light theme`, timeout: 20_000 }).toBeGreaterThan(0);
      // the drawing has settled: the same colours twice in a row (the builder scene adds its neighbours after the first frame)
      let first = await paints(page, sel, 'dark'), prev = '';
      await expect.poll(async () => { prev = JSON.stringify(first.colors); await page.waitForTimeout(700); first = await paints(page, sel, 'dark'); return JSON.stringify(first.colors) === prev; }, { timeout: 20_000 }).toBe(true);
      // a mark on the window: a reload would drop it
      await page.evaluate(() => { (window as unknown as { __noReload: number }).__noReload = 1; });
      for (const [to, from] of [['dark', 'light'], ['light', 'dark']] as const) {
        await switchTheme(page, to);
        // the new theme's tokens, and none of the old one's, in every drawing on the page
        await expect.poll(async () => { const s = await paints(page, sel, from); return { drawn: s.n > 0, stale: s.oldHits, fresh: s.newHits > 0 }; }, { message: `${what} repaints in the ${to} theme`, timeout: 10_000 }).toEqual({ drawn: true, stale: 0, fresh: true });
      }
      // back in the first theme: the very same colours as before the round trip
      await expect.poll(async () => (await paints(page, sel, 'dark')).colors.filter((c) => !c.startsWith('canvas:')), { timeout: 10_000 }).toEqual(first.colors.filter((c) => !c.startsWith('canvas:')));
      expect(await page.evaluate(() => (window as unknown as { __noReload?: number }).__noReload), 'the page never reloaded').toBe(1);
    });
  }

  test('[UC-MAP] edge: with no theme picked, the system turning dark repaints the 2D fleet map without a reload', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' });
    await page.addInitScript(() => localStorage.removeItem('pacto-theme'));
    const sel = '[data-tour="fleet-map"] canvas';
    await open(page, '#/');
    await expect.poll(async () => (await paints(page, sel, 'dark')).newHits, { timeout: 20_000 }).toBeGreaterThan(0);
    for (const [to, from] of [['dark', 'light'], ['light', 'dark']] as const) {
      await page.emulateMedia({ colorScheme: to });
      await expect(page.locator('html')).toHaveAttribute('data-theme', to);
      await expect.poll(async () => { const s = await paints(page, sel, from); return { stale: s.oldHits, fresh: s.newHits > 0 }; }, { message: `the map follows the system to ${to}`, timeout: 10_000 }).toEqual({ stale: 0, fresh: true });
    }
  });
});
