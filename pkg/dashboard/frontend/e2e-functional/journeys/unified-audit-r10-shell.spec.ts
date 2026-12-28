// Unified audit round 9 fixes, lane shell (fix round r10): one regression journey per finding, each over the shared rule
// that fixes its class (RC32 the one page state, RC60 the one read state, RC52 the one parser per route, RC15 the one
// palette index, RC74 the one session record, RC22 the one humanizer, R9-39 the one possessive).
import { test, expect, open, view } from './lib';

test('[UC-SECURITY-LENS] edge: R9-11 back to your team under Everything leaves only the scope, and the lens stays', async ({ page }) => {
  await open(page, '#/?show=all&lens=security');
  const exit = page.locator('[data-scope-exit]');
  await expect(exit).toBeVisible({ timeout: 15_000 });
  await exit.click();
  await expect(page).not.toHaveURL(/show=all/);
  await expect(page).toHaveURL(/lens=security/);
  await expect(page.locator('#modebar[data-lens="security"]')).toContainText(/in .*\(your team\)/);
});

test('[UC-HOME] edge: R9-11 back to your team is offered under the No owner lens and lands on your team', async ({ page }) => {
  await open(page, '#/?show=all&lens=unowned');
  const exit = page.locator('[data-scope-exit]');
  await expect(exit).toBeVisible({ timeout: 15_000 });
  await exit.click();
  await expect(page).not.toHaveURL(/show=all|lens=unowned/);
});

test('[UC-CONTRACT] edge: R9-34 a ?dep= that names no dependency is said, never ignored', async ({ page }) => {
  await open(page, '#/services/sms-gateway/contract?dep=payments-ledger');
  const n = view(page).locator('[data-refused-param="dep"]');
  await expect(n).toBeVisible({ timeout: 10_000 });
  await expect(n).toContainText('dependency');
});

test('[UC-SEARCH] edge: R9-20 a command its name says leads, and a missing address searches for what it names', async ({ page }) => {
  await open(page, '#/');
  await page.keyboard.press('Control+k');
  await page.locator('#sq').fill('new env');
  await expect(page.locator('#sres [role=option]').first()).toContainText('New environment', { timeout: 10_000 });
  await page.keyboard.press('Escape');
  await open(page, '#/nowhere/payments-ledger');
  await view(page).locator('[data-empty-act]').click();
  await expect(page.locator('#sq')).toHaveValue('payments-ledger');
});

test('[UC-HOME] edge: R9-37 the User menu checks the person the tab acts as', async ({ page }) => {
  await open(page, '#/');
  await page.locator('#user-btn').click();
  await expect(page.locator('#user-menu [data-person][aria-current="true"] .um-check')).toHaveText('✓');
});
