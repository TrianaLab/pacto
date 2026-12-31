// Unified audit round 2, lane s (shell, kit and shared data): one regression journey per finding, each over the shared
// rule that fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-2.md), plus the builder cold test 18
// items this lane owns. Each walks the next step a person takes after the fix too.
import { test, expect, settled, LIVE } from './lib';

test.describe('UC-AUDIT', () => {
  test.skip(LIVE, 'saved views live in the browser');

  test('[UC-AUDIT] edge: V18 Save refuses an unfiltered view, the name field is labelled, and a removal offers Undo', async ({ page }) => {
    await page.goto('?live=0#/audit');
    await settled(page);
    // R15-forms survivor 3 (575c50a770): an unfiltered log offers no Save at all, it says a view needs a filter, so no rule
    // of the form ever refuses it
    await expect(page.locator('[data-aud-nofilter]'), 'the unfiltered log says what a view needs').toContainText('Filter the log to save a view of it');
    await expect(page.locator('[data-aud-save]')).toHaveCount(0);
    await expect(page.locator('[data-savedrm]')).toHaveCount(0);
    // the next step: filter, save, remove, then Undo brings it back
    await page.goto('?live=0#/audit?act=promoted');
    await settled(page);
    await expect(page.getByLabel('View name'), 'the name field is labelled').toBeVisible();
    await page.getByLabel('View name').fill('promotions');
    await page.locator('[data-aud-save]').click();
    await page.locator('[data-savedrm="promotions"]').click();
    await expect(page.locator('[data-savedrm="promotions"]')).toHaveCount(0);
    await page.locator('#toast [data-toast-act]').click();
    await expect(page.locator('[data-savedrm="promotions"]')).toHaveCount(1);
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] edge: V25 the settings search finds break glass by its words, and a no-match searches everything', async ({ page }) => {
    await page.goto('?live=0#/settings?q=break%20glass');
    await settled(page);
    await expect(page.locator('#set-qn')).not.toContainText('0 settings');
    await page.locator('#set-q').fill('backup and restore');
    const none = page.locator('[data-nomatch]');
    await expect(none).toContainText('No setting matches');
    await none.locator('[data-nomatch-everywhere]').click();
    await expect(page.locator('#sq')).toHaveValue('backup and restore');
  });

  test('[UC-SEARCH] happy: V25 the palette answers unowned and add a cache with a command', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('unowned');
    await expect(page.locator('#sres [role=option]').first()).toContainText('Services with no owner');
    await page.locator('#sq').fill('add a cache');
    await expect(page.locator('#sres [role=option]').first()).toContainText('Add a cache to a service');
  });
});

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the demo fleet names the teams');

  test('[UC-HOME] edge: V09 an unknown team scope shows the shared empty state with Show your team, and no to-dos', async ({ page }) => {
    await page.goto('?live=0#/?show=nosuchteam');
    await settled(page);
    const empty = page.locator('[data-scope-empty]');
    await expect(empty).toBeVisible({ timeout: 30_000 });
    await expect(page.locator('#home-n')).toHaveCount(0);
    await empty.locator('[data-empty-act]').click();
    await expect(page).not.toHaveURL(/nosuchteam/);
    await expect(page.locator('#home-lead')).toBeVisible();
  });

  test('[UC-HOME] edge: R18-34 New service stays marked in the sidebar on the page it opens', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    await page.locator('[data-nav-new="service"]').click();
    await expect(page.locator('[data-nav-new="service"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('a[data-route="build"]')).not.toHaveAttribute('aria-current', /.+/);
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test.skip(LIVE, 'the demo fleet has the findings');

  test('[UC-EXPLAIN-CAUSE] edge: V16 the drill names who fixes in words and its next step never links back to its page', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    await page.locator('#me-queue .mq-i', { hasText: 'chargebacks-service' }).first().locator('[data-why]').click();
    const cause = page.locator('.drill .dcause').first();
    await expect(cause).toBeVisible({ timeout: 30_000 });
    await expect(cause.locator('.dc-owner')).not.toContainText('owners claim it team');
    const next = cause.locator('[data-dc-next]');
    if (await next.count()) expect(await next.getAttribute('href')).not.toBe(await page.evaluate(() => location.hash));
    await expect(page.locator('.dcrumb').first()).not.toContainText(/^fleet/);
  });
});

test.describe('UC-LEGACY-READS', () => {
  test.skip(LIVE, 'the demo serves the Stages');

  test('[UC-LEGACY-READS] edge: V34 Delivery\'s old Stages tab lands on the platform path', async ({ page }) => {
    await page.goto('?live=0#/delivery/stages');
    await expect(page).toHaveURL(/#\/build\/path/);
  });
});
