import { test, expect } from '@playwright/test';
import { installScaleFixture } from './layoutGate';

// The Overview's First value card (511-S9) on an observe install (the scale fixture's
// window.__pactoAdoption answers the profile and the first risks): the fleet, the three
// risks with real items or unknown with why, the declared gates and the next step.

const T = 30_000;

test.beforeEach(async ({ page }) => {
  await page.addInitScript(installScaleFixture);
  await page.addInitScript(() => { (window as unknown as { __pactoAdoption?: unknown }).__pactoAdoption = true; });
  await page.goto('/#/fleet');
});

test('the card names the fleet, real risk items and an unknown, then the next step', async ({ page }) => {
  const card = page.getByTestId('first-value');
  await expect(card).toBeVisible({ timeout: T });
  await expect(card.getByTestId('first-value-fleet')).toContainText('inferred');
  const risks = card.getByTestId('first-value-risk');
  await expect(risks.nth(0)).toContainText('undeclared calls unknown (no trace source)');
  await expect(risks.nth(1)).toContainText('incompatible versions running');
  await expect(card.getByTestId('first-value-next')).toContainText('gate blocked', { timeout: T });
  await expect(card.getByTestId('first-value-next').getByRole('link', { name: 'Open what needs attention' })).toHaveAttribute('href', /#\/fleet/);
  await risks.nth(1).getByRole('link').first().click();
  await expect(page).toHaveURL(/#\/fleet\/services\//);
});

test('inferred items are muted and hide on demand', async ({ page }) => {
  const card = page.getByTestId('first-value');
  await expect(card.locator('.fv-inferred')).toHaveCount(1, { timeout: T });
  await card.getByTestId('first-value-hide-inferred').check();
  await expect(card.locator('.fv-inferred')).toHaveCount(0);
});
