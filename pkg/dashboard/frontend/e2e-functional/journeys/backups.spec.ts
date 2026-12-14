// Backups on the data (#452 Lane M items 8 and 9; use-cases.yaml UC-BACKUP): a data box with a backup policy shows its
// Backups section on its own page (runs, the range to return to, Back up now and Restore…), reached from Home's search in
// a few clicks; a box without a policy shows one quiet Add a backup link; a stateless service and a Stage list no restore.
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-BACKUP', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-BACKUP] happy: find the last backup of a database from Home, then open Restore on it', async ({ page }) => {
    await open(page, '#/');
    let clicks = 0;
    await page.locator('#top-search').click(); clicks++;
    await page.locator('#sq').fill('subscriptions');
    const opt = page.locator('#sres [role=option]').filter({ hasText: /subscriptions/ }).first();
    await expect(opt).toBeVisible({ timeout: 10_000 });
    await opt.click(); clicks++;
    await expect(page).toHaveURL(/#\/services\/subscriptions/);
    await expect(view(page).locator('[data-svc-data]'), 'the service lists its data stores').toBeVisible({ timeout: 20_000 });
    await expect(view(page).locator('[data-svc-box="database"]')).toContainText(/backed up|last backup failed|no run yet/);
    await view(page).locator('[data-svc-box="database"] a.t1').click(); clicks++;
    const b = view(page).locator('[data-db-backups]');
    await expect(b, 'the box shows its Backups').toBeVisible({ timeout: 20_000 });
    await expect(b.locator('[data-db-run]').first(), 'its runs, newest first').toBeVisible();
    await expect(b.locator('[data-db-range]'), 'the range you can return to').toContainText('You can return to any moment');
    await expect(b.locator('[data-db-restore-from]')).toContainText('a point in time');
    await expect(b.locator('[data-db-restore]')).toHaveAttribute('href', /op=restore&configuration=database/);
    await expect(b.locator('[data-db-backup-now]')).toHaveAttribute('href', /op=backup&configuration=nightly/);
    expect(clicks, 'the last backup in at most 3 clicks from Home').toBeLessThanOrEqual(3);
  });

  test('[UC-BACKUP] edge: no Backups section or action where none is configured', async ({ page }) => {
    // a box with no policy: one quiet link, nothing else about backups
    await open(page, '#/services/subscriptions/data/reports');
    await expect(view(page).locator('[data-db-nopolicy] a')).toHaveText('Add a backup');
    await expect(view(page).locator('[data-db-backups], [data-db-restore], [data-db-backup-now]')).toHaveCount(0);
    // an offering that declares no restore: no section either
    await open(page, '#/services/gift-cards/data/database');
    await expect(view(page).locator('[data-db-backups]')).toHaveCount(0);
    // a stateless service says it has no database yet and offers no restore
    await open(page, '#/services/mobile-bff');
    await expect(view(page).locator('[data-svc-nodata]')).toContainText('This service has no database yet', { timeout: 20_000 });
    await expect(view(page).locator('[data-svc-restore]')).toHaveCount(0);
    await expect(view(page).getByRole('button', { name: /^(Restore|Back up now)$/ })).toHaveCount(0);
  });
});
