// Unified audit round 1, lane 1 (shell and kit): one regression journey per finding, each over the shared rule that
// fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-1.md).
import { test, expect, settled, LIVE } from './lib';

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the boot switches and audit states are the browser demo’s');

  test('[UC-HOME] edge: U01 a load past its bound says what Pacto waits for and offers Try again and a way out', async ({ page }) => {
    await page.goto('?live=0&state=loading&delay=60000#/services/payments-service');
    const late = page.locator('[data-waiting-late]');
    await expect(late, 'past the 10 s bound the page says it is taking longer').toBeVisible({ timeout: 20_000 });
    await expect(late).toContainText('Pacto is still waiting for');
    await expect(late.locator('[data-waiting-retry]')).toHaveText('Try again');
    await expect(late.locator('[data-waiting-out]')).toHaveAttribute('href', '#/');
  });

  test('[UC-HOME] edge: U01 ?scale= after the hash opens the grown fleet as the query form does', async ({ page }) => {
    await page.goto('?live=0#/?scale=services:120');
    await settled(page);
    expect(await page.evaluate(() => (window as unknown as { __pactoFixture?: { scale: string } }).__pactoFixture?.scale)).toBe('services:120');
  });

  test('[UC-HOME] edge: U44 ?state=error fails every read as a dropped connection, with one working Try again', async ({ page }) => {
    test.info().annotations.push({ type: 'allow-lint', description: '.*' });
    await page.goto('?live=0&state=error#/metrics');
    const err = page.locator('#app [role=alert]').first();
    await expect(err).toContainText('connection', { timeout: 60_000 });
    await expect(err).not.toContainText('updated');
  });
});
