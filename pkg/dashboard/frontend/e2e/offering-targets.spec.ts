import { test, expect } from '@playwright/test';
import { appReady, settle } from './ready';

// An environment offering's Targets block (515-S13): collapsed on arrival; each target a
// card with its state in words, the ProviderConfig it maps to, and the code and next
// step in a tip that opens by keyboard focus.

const T = 30_000;

test.describe('offering targets', () => {
  test.use({ viewport: { width: 1280, height: 900 } });

  test('environment-cloud shows prod-eu unavailable with its code and next step', async ({ page }) => {
    await appReady(page, '/#/fleet/offerings/environment-cloud');
    const block = page.getByTestId('offering-targets');
    await expect(block).toBeVisible({ timeout: T });
    await expect(page.getByTestId('offering-target')).toHaveCount(0);
    await block.locator('summary').click();
    const prod = page.locator('[data-testid="offering-target"][data-state="unavailable"]');
    await expect(prod).toContainText('prod-eu');
    await expect(prod).toContainText('unavailable');
    await expect(page.locator('[data-testid="offering-target"][data-state="available"]')).toContainText('dev-eu');
    await settle(page);
    await prod.getByRole('button').focus();
    await expect(prod).toContainText('ProviderConfigMissing');
    await expect(prod).toContainText('ask a platform admin');
  });
});
