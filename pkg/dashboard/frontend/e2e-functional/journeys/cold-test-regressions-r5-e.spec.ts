// Cold test round 5, lane F: the regressions of the shared action rules. Each test reproduces a finding as a person met
// it, so it fails on the build the testers used (bace7c09d) and passes once the shared rule holds.
import { type Page, type Locator } from '@playwright/test';
import { test, expect, open, view, settled, LIVE, publishes, inMore, signInAgain } from './lib';

// disabled with its reason: the control is disabled and names, through aria-describedby, a visible sentence beside it
const disabledWithWhy = async (page: Page, ctl: Locator, why: RegExp) => {
  await expect(ctl).toBeDisabled();
  const id = await ctl.getAttribute('aria-describedby');
  expect(id, 'the disabled control points at its reason').toBeTruthy();
  const reason = page.locator(`[id="${id}"]`);
  await expect(reason).toBeVisible();
  await expect(reason).toHaveText(why);
};

// a service created from scratch and published, which nobody uses: its only version's retire is Remove service
const go = async (page: Page, hash: string) => { await page.evaluate((h) => { location.hash = h; }, hash); await settled(page); };
async function publishedService(page: Page, name: string) {
  await open(page, '#/build/service?env=test');
  await view(page).locator('[data-cb-start="scratch"]').click();
  await view(page).locator('[data-cb-name-input]').fill(name); await view(page).locator('[data-cb-name-input]').press('Tab');
  await view(page).locator('[data-cb-owner]').fill('payments'); await view(page).locator('[data-cb-owner]').press('Tab');
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  await go(page, `#/services/${name}`);
  await expect(view(page).locator('h1')).toHaveText(name);
}

test.describe('cold test round 5, lane F', () => {
  test.skip(LIVE, 'these journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('r4 C18: with nothing changed, Undo, Try in a temporary environment and Review and publish are disabled and say why once', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    // one reason for the three, said once beside Review and publish
    await disabledWithWhy(page, view(page).locator('[data-cb-undo]'), /add or change something/i);
    await disabledWithWhy(page, view(page).locator('[data-cb-preview]'), /add or change something/i);
    await disabledWithWhy(page, view(page).locator('[data-cf-review]'), /add or change something/i);
  });

  test('r4 B6: on a database not delivered yet, Back up now and Restore are disabled and say why beside them', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('postgresql');
    await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await view(page).locator('[data-cb-pq]').fill('');
    await view(page).locator('.cb-room .iso-n[data-name^="postgresql"]').last().click();
    const add = view(page).locator('[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await open(page, '#/services/payments-webhooks');
    await view(page).locator('[data-svc-box="postgresql"] a.t1').click({ timeout: 20_000 });
    const b = view(page).locator('[data-db-backups]');
    await expect(b).toBeVisible({ timeout: 20_000 });
    await disabledWithWhy(page, b.locator('[data-db-backup-now]'), /waits? until payments-webhooks \S+ runs in \w+/);
    await disabledWithWhy(page, b.locator('[data-db-restore]'), /waits? until payments-webhooks \S+ runs in \w+/);
  });

  test('r5 C13: Remove service words every code plainly, asks to confirm and then lands on Home', async ({ page }) => {
    const NAME = 'e2e-r5-remove-svc';
    await publishedService(page, NAME);
    await inMore(page, '[data-del^="retire"]');
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg.locator('h2')).toContainText('Remove service');
    await expect(dlg, 'nobody uses it').toContainText('Nothing uses it.', { timeout: 15_000 });
    // r4 M14: the step shown is the step highlighted: the plan is done and its impact is on screen
    await expect(dlg.locator('.del-steps [aria-current=step]')).toHaveText('Impact');
    await expect(dlg.locator('p, .callout').filter({ hasText: /NeedsPerson/ }), 'no raw code: each is worded from the catalog').toHaveCount(0);
    await dlg.locator('[data-act-del]').click();
    // a real Confirm step: nothing is removed until the person confirms
    await expect(dlg.locator('.del-steps [aria-current=step]')).toHaveText('Confirm');
    await expect(dlg.locator('[data-del-confirm]')).toBeVisible();
    await publishes(page, dlg.locator('[data-del-confirm]'));
    // afterwards it lands on Home and closes, never staying open over "Service not found"
    await expect.poll(() => page.evaluate(() => location.hash.split('?')[0]), { timeout: 20_000 }).toBe('#/');
    await expect(page.locator('#dlg-root .dlg')).toHaveCount(0);
    await expect(page.locator('#toast')).toContainText(`Removed ${NAME}`);
  });

  test('r4 C14: a removed service offers no actions in search, even from its old page', async ({ page }) => {
    const NAME = 'e2e-r4-ghost-svc';
    await publishedService(page, NAME);
    await inMore(page, '[data-del^="retire"]');
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg, 'nobody uses it').toContainText('Nothing uses it.', { timeout: 15_000 });
    await dlg.locator('[data-act-del]').click();
    const confirm = dlg.locator('[data-del-confirm]');
    if (await confirm.isVisible().catch(() => false)) await confirm.click();
    await signInAgain(page);
    await expect(page.getByText(`Removed ${NAME}`).first()).toBeVisible({ timeout: 20_000 });
    await page.keyboard.press('Escape');
    await go(page, `#/services/${NAME}`);
    await expect(view(page)).toContainText(`No service named ${NAME}`);
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially(NAME.slice(0, 10), { delay: 20 });
    await page.waitForTimeout(1000);
    await expect(page.locator('#sres [role=option]').filter({ hasText: NAME }), 'no Change, Deliver or Add a database for a service that is gone').toHaveCount(0);
  });
});
