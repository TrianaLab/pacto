import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// The command palette (#600 P12) against the built WASM demo: a labelled dialog that
// finds entities itself, keeps what you opened as a recent and starts the three things
// a person comes to do.
const T = 20_000;

test.describe('the command palette', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await appReady(page, '/#/');
  });

  test('finds a service as you type, opens it and lists it as a recent', async ({ page }) => {
    await page.keyboard.press('Control+k');
    const dialog = page.getByRole('dialog', { name: 'Command palette' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('combobox').fill('payments-service');
    const row = dialog.getByRole('option', { name: /^payments-service service$/ }).first();
    await expect(row).toBeVisible({ timeout: T });
    await expect(row.locator('mark')).toHaveText('payments-service');
    await row.click();
    await expect(page).toHaveURL(/#\/fleet\/services\/payments-service/);

    await page.keyboard.press('Control+k');
    await expect(dialog.locator('.cp-group-label', { hasText: 'Recent' })).toBeVisible();
    await expect(dialog.getByRole('option', { name: /^payments-service service$/ })).toBeVisible();
  });

  test('starts a change check, an offering and a building block', async ({ page }) => {
    await page.keyboard.press('Control+k');
    const dialog = page.getByRole('dialog', { name: 'Command palette' });
    for (const name of ['Check a change', 'Use an offering', 'Create a building block']) {
      await expect(dialog.getByRole('option', { name: new RegExp(`^${name}`) })).toBeVisible();
    }
    await dialog.getByRole('combobox').fill('building block');
    await dialog.getByRole('option', { name: /^Create a building block/ }).click();
    await expect(page).toHaveURL(/#\/build$/);
  });

  test('Escape closes it and gives focus back', async ({ page }) => {
    const search = page.getByTestId('navbar-search').first();
    await search.click();
    const dialog = page.getByRole('dialog', { name: 'Command palette' });
    await expect(dialog).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await expect(search).toBeFocused();
  });
});
