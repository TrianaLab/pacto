// Unified audit round 8 fixes, lane shell (fix round r9): one regression journey per finding, each over the shared rule
// that fixes its class (RC52 the one href builder, RC15 the one palette index, RC21 the one cause renderer, RC74 the one
// session record, RC22 the one humanizer).
import { test, expect, open, view, settled } from './lib';

test('[UC-SETTINGS] edge: R8-09 the old autonomy tab lands where what each agent may do is changed', async ({ page }) => {
  await page.goto('?live=0#/delivery/autonomy');
  await settled(page);
  await expect(page).toHaveURL(/#\/build\/path\/agents/);
  await expect(view(page)).toContainText('what each agent may do');
});

test('[UC-DECLARE] edge: R8-09 declare=1 opens the declare door even beside an open drafts fold', async ({ page }) => {
  await page.goto('?live=0#/services/legacy-billing?declare=1&drafts=1');
  await settled(page);
  await expect(page).toHaveURL(/#\/build\/service\?[^#]*declare=1/);
  await expect(view(page).locator('[data-unknown-params]')).toHaveCount(0);
});

test('[UC-SEARCH] edge: R8-10 a day-2 verb with a service offers that operation on its Stage', async ({ page }) => {
  await page.goto('?live=0#/');
  await settled(page);
  await page.keyboard.press('Control+k');
  await page.locator('#sq').fill('restart payments-service');
  await expect(page.locator('#sres [role=option][data-h*="?op=restart"]').first()).toContainText(/^Restart payments-service in /, { timeout: 15_000 });
});

test('[UC-SEARCH] edge: R8-10 every Stage operation of the registry is a command under its own verb', async ({ page }) => {
  await page.goto('?live=0#/');
  await settled(page);
  await page.keyboard.press('Control+k');
  for (const [typed, label] of [['roll back', 'Roll back a Stage'], ['rotate secret', 'Rotate a secret of a Stage'], ['promote', 'Promote a Stage']]) {
    await page.locator('#sq').fill(typed);
    await expect(page.locator('#sres [role=option]', { hasText: label }).first()).toBeVisible({ timeout: 10_000 });
  }
});

test('[UC-HOME] edge: R8-26 an ignored link setting is said in words, its key kept off the sentence', async ({ page }) => {
  await open(page, '#/services/payments-service?nosuchparam=1');
  const n = view(page).locator('[data-unknown-params]');
  await expect(n).toHaveAttribute('data-unknown-params', 'nosuchparam', { timeout: 10_000 });
  await expect(n).toContainText('does not use');
  await expect(n).not.toContainText('nosuchparam');
});

test('[UC-HOME] edge: R8-34 the user button names the person at every width', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('?live=0#/');
  await settled(page);
  await expect(page.locator('#user-btn')).toHaveAttribute('aria-label', /^Your menu: signed in as /);
});
