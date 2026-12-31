// Cold test round 13, the data and preview lane: the restore dialog names the database and starts at a moment it can
// return to (C11; round 15 C7: the last backup inside the window), the header and the Data section say each store's status with one formatter and the Data section never moves
// between loads (C5, B6), and a service's logs are read in its page (C16).
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-BACKUP', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-BACKUP] edge: r13 C11 the restore names the database, its service and environment, and a point in time starts at a moment inside its window, shown beside it', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database?op=restore');
    const d = page.locator('[role=dialog]');
    await expect(d.locator('h2'), 'the database first, then its service and environment').toHaveText(/^Restore database \(subscriptions, \w+\)$/, { timeout: 20_000 });
    await d.getByRole('radio', { name: /point in time/i }).check();
    const at = d.locator('input[data-opf=pitr]');
    await expect(at, 'never an empty moment').not.toHaveValue('');
    const [v, lo, hi] = [await at.inputValue(), await at.getAttribute('min'), await at.getAttribute('max')];
    expect(v >= (lo ?? '') && v <= (hi ?? ''), `${v} inside ${lo} to ${hi}`).toBe(true);
    await expect(d.locator('[data-pit-window]'), 'the window is said beside the field').toContainText(/You can return to any moment from .+ to now/);
    await expect(d.locator('.dlg-foot .btn.primary')).toBeEnabled();
  });
});

test.describe('UC-SERVICE', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box and its pods');

  test('[UC-SERVICE] edge: r13 C5 B6 the header and the Data section agree, and the Data section stays in place across loads', async ({ page }) => {
    const place = async () => {
      await expect(view(page).locator('[data-svc-box-status]').first()).toBeVisible({ timeout: 30_000 });
      return page.evaluate(() => [...document.querySelectorAll('#app section.sec h2')].map((h) => h.id).indexOf('s-data-h'));
    };
    await open(page, '#/services/subscriptions');
    const first = await place();
    const row = (await view(page).locator('[data-svc-box-status]').first().innerText()).replace(/^\S+\s/, '');
    await expect(view(page).locator('[data-svc-datasum]'), 'the header says the row the Data section says').toContainText(row);
    await page.reload();
    expect(await place(), 'the same place after a reload').toBe(first);
  });

  test('[UC-SERVICE] edge: r13 C16 a service shows its logs in the page, in the environment the person picks', async ({ page }) => {
    await open(page, '#/services/subscriptions');
    const env = view(page).locator('[data-svc-logs-env]').first();
    await expect(env).toBeVisible({ timeout: 30_000 });
    await env.click();
    await expect(view(page).locator('[data-logs-pod]').first(), 'its newest lines').toContainText('GET /healthz 200', { timeout: 20_000 });
  });
});
