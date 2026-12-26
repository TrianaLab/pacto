import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

// The UI goldens (redesign spec 6.5): every state of states.json in light and dark at 1440, compared with the golden in
// __goldens__ with no pixel of slack. A missing golden fails as a moved pixel does; only CI writes one.
const { states } = JSON.parse(readFileSync(new URL('./states.json', import.meta.url), 'utf8')) as { states: string[] };
// a state drawn on a fixed layer is judged on the whole page; the rest on the harness root
const PAGE = new Set(['drawer', 'toast']);

for (const theme of ['light', 'dark'])
  for (const state of states)
    test(`${state} in ${theme}`, async ({ page }) => {
      await page.goto(`index.html?state=${state}&theme=${theme}`);
      await expect(page.locator(`#g[data-golden="${state}"]`)).toBeAttached();
      await page.evaluate(() => document.fonts.ready);
      if (state === 'buttons') {
        // the focus ring is the keyboard's (:focus-visible): Tab from Pressed skips the disabled button
        await page.locator('[aria-pressed="true"]').focus();
        await page.keyboard.press('Tab');
        await expect(page.locator('[data-focus]')).toBeFocused();
      }
      const name = `${state}-${theme}.png`;
      if (PAGE.has(state)) await expect(page).toHaveScreenshot(name);
      else await expect(page.locator('#g')).toHaveScreenshot(name);
    });
