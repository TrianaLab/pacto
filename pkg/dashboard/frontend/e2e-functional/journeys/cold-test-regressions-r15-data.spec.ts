// Cold test round 15, the data and preview lane: a data block stands the same on its page, the Data section and the
// builder (C2), a database that keeps no backup is on its service's Fix list from the rule its page reads (round 14 C5),
// a published database's backup bucket is reached by its deep link and offers Add a bucket (C6), a point-in-time restore
// starts at the last backup (C7) and the builder's title keeps one line beside a temporary environment (M10).
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-SERVICE', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-SERVICE] edge: r15 C2 a data block says the same on its page and on its service\'s Data section', async ({ page }) => {
    await open(page, '#/services/subscriptions');
    const row = view(page).locator('[data-svc-box="database"] [data-svc-box-status]');
    await expect(row).not.toHaveText('', { timeout: 30_000 });
    const said = (await row.innerText()).toLowerCase();
    await open(page, '#/services/subscriptions/data/database');
    const rows = view(page).locator('[data-db-env-status]');
    await expect(rows.first()).toBeVisible({ timeout: 30_000 });
    for (const r of await rows.all()) {
      const env = await r.getAttribute('data-db-env-status'), phase = await r.getAttribute('data-db-run-phase');
      const word = (await r.locator('.r').innerText()).replace(/^\S+\s/, '').toLowerCase();
      // the Data section names the same state for the same environment (not in prod yet, Ready, no report yet)
      expect(said, `${env}: ${phase}`).toContain(phase === 'arrives' ? `not in ${env}` : word);
      await expect(r, 'never Can\'t tell on one surface beside Ready on another').not.toContainText("Can't tell");
    }
  });

  test('[UC-SERVICE] edge: r15 a database that keeps no backup is on its service\'s Fix list, with the Data section\'s warning', async ({ page }) => {
    await open(page, '#/services/subscriptions');
    await expect(view(page).locator('[data-svc-box="reports"] [data-svc-box-nobackup]')).toContainText('reports keeps no backup', { timeout: 30_000 });
    await expect(view(page).getByText(/reports keeps no backup/).first()).toBeVisible();
    const fix = await page.evaluate(async () => (await (await fetch('/api/fleet/attention?category=provisioning&limit=200')).json()) as { items?: { code: string; label: string }[] });
    expect(fix.items?.some((i) => i.code === 'NoBackup' && /subscriptions: reports keeps no backup/.test(i.label)), 'the server raises it from the same rule').toBe(true);
  });
});

test.describe('UC-BACKUP', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-BACKUP] edge: r15 C7 a point in time starts inside its window, at the last backup when one is in it', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database?op=restore');
    const d = page.locator('[role=dialog]');
    await expect(d.locator('h2')).toBeVisible({ timeout: 20_000 });
    const pit = d.getByRole('radio', { name: /point in time/i });
    test.skip(await pit.isDisabled(), 'this box cannot return to a moment in the demo');
    await pit.check();
    const at = d.locator('input[data-opf=pitr]');
    await expect(at).not.toHaveValue('');
    const [v, hi] = [await at.inputValue(), await at.getAttribute('max')];
    const said = await d.locator('[data-pit-window]').innerText();
    if (said.includes('It starts at the last backup')) expect(v, 'the last backup, never now').not.toBe(hi);
    await expect(d.locator('[data-pit-window]')).toContainText(/You can return to any moment from .+ to now/);
  });
});

const SVC = 'payments-webhooks';
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
const pal = async (page: Page, q: string) => { await view(page).locator('[data-cb-pq]').fill(q); await view(page).locator(`[data-cb-pal^="off:${q}"]`).first().click(); await view(page).locator('[data-cb-pq]').fill(''); };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');

  test('[UC-SERVICE-BUILD] edge: r15 C6 a published database\'s bucket field is reached by its deep link and offers Add a bucket', async ({ page }) => {
    test.setTimeout(240_000);
    await page.goto(`?n=${Math.random().toString(36).slice(2)}#/services/${SVC}?edit=1&env=test`); await settled(page); await ready(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cf-review]').click();
    const dr = page.locator('[data-cf-drawer]');
    await expect(dr.locator('[data-cf-verdict]')).toBeVisible({ timeout: 30_000 });
    await dr.locator('[data-cf-publish]').click();
    await page.locator('#pacto-signin').getByRole('button', { name: /^Sign in again/ }).click({ timeout: 15_000 });
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await page.goto(`#/services/${SVC}?edit=1&env=test&focus=postgresql&field=backupBucket`); await ready(page);
    const sel = page.locator('.cb-side select[name="p.backupBucket"]');
    await expect(sel.locator('option[data-sf-adddep="bucket"]'), 'a published database offers Add a bucket too').toHaveCount(1, { timeout: 20_000 });
    await expect(page.locator('.cb-side [aria-label="Backup bucket"][role=combobox]'), 'the deep link focuses the field').toBeFocused({ timeout: 10_000 });
    await expect(page.locator('.cb-side [data-sf-help="backupBucket"]'), 'a list of blocks says no typing rule').not.toContainText('characters');
  });

  test('[UC-SERVICE-BUILD] edge: r15 M10 the title keeps one line beside a temporary environment in the picker', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`?n=${Math.random().toString(36).slice(2)}#/services/${SVC}?edit=1`); await settled(page); await ready(page);
    await pal(page, 'cache');
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await expect(view(page).locator('[data-cb-envsel] option[data-cb-envsel-pv]')).toHaveCount(1, { timeout: 60_000 });
    const h = view(page).locator('.cb-h1');
    const lh = await h.evaluate((e) => parseFloat(getComputedStyle(e).lineHeight) || 30);
    expect((await h.boundingBox())!.height, 'one line').toBeLessThan(lh * 1.5);
    await expect(pv.locator('.cb-pvst'), 'M9: the row\'s status reads in the card').toBeInViewport();
  });
});
