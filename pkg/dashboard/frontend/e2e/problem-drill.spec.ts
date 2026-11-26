import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// The problem drill (#600 P13, D4) against the built WASM demo: every problem glyph in
// Needs attention opens one canvas that zooms in to the problem's origin and out to its
// impact, by mouse and by keyboard. One case per story the demo fleet carries.
const T = 20_000;

// category of the attention deep link, the origin level the drill ends on.
const STORIES: [string, string, string][] = [
  ['runtime conformance finding', 'non-compliant', 'finding'],
  ['readiness', 'readiness', 'evidence'],
  ['completeness gap', 'knowledge', 'section'],
  ['declared ≠ observed', 'undeclared', 'contract'],
  ['cluster', 'cluster', 'source'],
  ['external system', 'unowned', 'external'],
];

const drill = (page: Page) => page.getByTestId('drill');
const level = (page: Page) => drill(page).locator('.dstage');

async function openRail(page: Page, category: string) {
  await appReady(page, `/#/fleet/attention?category=${category}`);
  const glyph = page.getByTestId('fleet-map-rail').getByTestId('problem-glyph').first();
  await expect(glyph).toBeVisible({ timeout: T });
  return glyph;
}

test.describe('the problem drill', () => {
  test.beforeEach(async ({ page }) => { await page.setViewportSize({ width: 1440, height: 900 }); });

  for (const [name, category, origin] of STORIES) {
    test(`${name}: in to its origin and out to its impact`, async ({ page }) => {
      const glyph = await openRail(page, category);
      await expect(glyph).toHaveAttribute('aria-label', /^[✕▲?] .+: explain cause$/);
      await glyph.click();
      await expect(drill(page)).toBeVisible({ timeout: T });
      await expect(level(page)).toBeVisible({ timeout: T });
      await expect(drill(page).getByRole('navigation', { name: 'Drill path' })).toContainText('Fleet');
      // In: plus until the origin.
      for (let i = 0; i < 6 && await drill(page).getByTestId('drill-in').count(); i++) {
        const before = await level(page).getAttribute('data-level');
        await drill(page).getByTestId('drill-in').click();
        await expect(level(page)).not.toHaveAttribute('data-level', before!);
      }
      await expect(level(page)).toHaveAttribute('data-level', origin);
      // Out: the impact, with the fix or whom to contact.
      await drill(page).getByTestId('drill-impact').click();
      await expect(level(page)).toHaveAttribute('data-level', 'impact');
      await expect(drill(page).getByTestId('drill-action')).not.toBeEmpty();
      await drill(page).getByTestId('drill-close').click();
      await expect(drill(page)).toBeHidden();
    });
  }

  test('opens from the keyboard, zooms with plus, steps back with Escape and gives focus back', async ({ page }) => {
    const glyph = await openRail(page, 'readiness');
    await glyph.focus();
    await page.keyboard.press('Enter');
    await expect(level(page)).toBeVisible({ timeout: T });
    const start = await level(page).getAttribute('data-level');
    await expect(level(page).locator('.fig-q')).toBeFocused();
    await page.keyboard.press('+');
    await expect(level(page)).toHaveAttribute('data-level', 'check');
    await page.keyboard.press('Escape');
    await expect(level(page)).toHaveAttribute('data-level', start!);
    // Step by step back out to the fleet, then one more Escape closes it.
    while (await level(page).getAttribute('data-level') !== 'fleet') {
      const at = await level(page).getAttribute('data-level');
      await page.keyboard.press('Escape');
      await expect(level(page)).not.toHaveAttribute('data-level', at!);
    }
    await page.keyboard.press('Escape');
    await expect(drill(page)).toBeHidden();
    await expect(glyph).toBeFocused();
  });
});
