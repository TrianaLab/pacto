import { test, open, view, settled, type Page } from './lib';
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
test('[UC-BACKUP] edge: probe backups', async ({ page }) => {
  test.setTimeout(240_000);
  await open(page, '#/services/subscriptions/data/database');
  const txt = async (l: string) => console.log('=== ' + l + '\n' + (await view(page).locator('[data-metrics], .met-mini').first().innerText().catch(() => 'none')) + '\n--- backups sec: ' + (await view(page).locator('[data-db-status]').first().innerText().catch(() => 'none')));
  await txt('before');
  console.log('why', await view(page).locator('#db-why').innerText().catch(() => ''));
  for (let i = 0; i < 2; i++) {
    await view(page).locator('[data-db-backup-now]').first().click();
    await page.waitForTimeout(1000);
    const d = dialog(page);
    if (await d.count()) { await d.locator('.btn.primary').first().click().catch(() => {}); }
    await page.waitForTimeout(15000);
  }
  await page.reload(); await settled(page); await page.waitForTimeout(5000);
  await txt('after');
  await page.screenshot({ path: '/tmp/r15v/bk.png', fullPage: true });
});
