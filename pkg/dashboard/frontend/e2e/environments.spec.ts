import { test, expect } from '@playwright/test';
import { appReady, settle } from './ready';

// The environment page (515-S13): reached from the cluster a preview produced and from
// the contract's Environment drawer, never from a nav item; the figure opens its
// declaration, the composite opens the report the status rests on (drill in) and the
// attention row opens the services placed there (drill out), by pointer and keyboard.

const T = 30_000;
const ENV = '#/fleet/environments/pr-482';

test.describe('environment page', () => {
  test.use({ viewport: { width: 1280, height: 900 } });

  test('the produced cluster and the drawer mark open the environment', async ({ page }) => {
    await appReady(page, '/#/fleet/sources');
    const mark = page.getByTestId('cluster-produced-for');
    await expect(mark).toHaveText('produced for environment pr-482', { timeout: T });
    await mark.click();
    await expect(page).toHaveURL(new RegExp(`${ENV}$`));
    await expect(page.getByTestId('environment-status')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('environment-requested-by')).toBeVisible();

    // The declaration in the figure opens the declaring revision, whose Environment
    // drawer marks pr-482 as produced by an offering and links back.
    await page.getByTestId('environment-figure').locator('.rl-st a').first().click();
    await page.locator('summary:has(h2:text-is("Environments"))').click({ timeout: T });
    const back = page.getByTestId('environment-from-offering');
    await expect(back).toBeVisible({ timeout: T });
    await back.click();
    await expect(page).toHaveURL(new RegExp(`${ENV}$`));
    await expect(page.getByTestId('environment-status')).toBeVisible({ timeout: T });
  });

  test('drills in to the report and out to the services, by keyboard too', async ({ page }) => {
    await appReady(page, `/${ENV}`);
    await expect(page.getByTestId('environment-status')).toBeVisible({ timeout: T });
    await settle(page);
    const composite = page.getByTestId('environment-figure').getByRole('button', { name: 'Composite' });
    await composite.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('environment-drill')).toHaveAttribute('data-drill', 'in');
    await expect(page.getByTestId('environment-drill')).toContainText('Ready');
    const out = page.getByTestId('environment-attention-row').first().getByRole('button', { name: /placed here/ });
    await out.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('environment-drill')).toHaveAttribute('data-drill', 'out');
    await expect(page.getByTestId('environment-drill')).toContainText('checkout-web');
    // A service card's primary click opens the service.
    await page.getByTestId('environment-service').first().locator('a').first().click();
    await expect(page).toHaveURL(/#\/fleet\/services\//);
  });

  test('keeps the table view collapsed and adds no nav item', async ({ page }) => {
    await appReady(page, `/${ENV}`);
    await expect(page.getByTestId('environment-status')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('environment-table')).not.toHaveAttribute('open', '');
    await expect(page.locator('nav a[href*="/fleet/environments"]')).toHaveCount(0);
  });
});
