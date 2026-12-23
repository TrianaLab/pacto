// Cold test round 14, the data and preview lane: one status-to-icon map with a missing backup as a warning (C5), the
// backup glossary (C6), Back up now updating live (C7), the restore dialog in plain words with its approver (C8), the
// temporary environment panel (C12) and the data row's status beside its name (M9).
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-SERVICE', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-SERVICE] edge: r14 C5 M9 a store with no backup warns with its fix, and its status reads beside its name', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/services/subscriptions');
    const row = view(page).locator('[data-svc-box="reports"]');
    await expect(row.locator('[data-svc-box-status]')).toContainText('no backup in production', { timeout: 30_000 });
    await expect(row.locator('[data-svc-box-status] .g'), 'a missing backup warns, never the hollow pending circle').toHaveText('▲');
    await expect(row.locator('[data-svc-box-nobackup]')).toContainText('reports keeps no backup in production');
    // the header draws the glyph of the worst store, from the same map
    const worst = await view(page).locator('[data-svc-datasum]').getAttribute('data-svc-datasum');
    await expect(view(page).locator('[data-svc-datasum] .g')).toHaveText(({ ok: '✓', warn: '▲', err: '✕', wait: '○' } as Record<string, string>)[worst ?? ''] ?? '?');
    const name = await row.locator('a.t1').boundingBox(), st = await row.locator('[data-svc-box-status]').boundingBox();
    expect(st!.x - (name!.x + name!.width), 'the status follows its name, never at the far edge').toBeLessThan(60);
  });
});

test.describe('UC-BACKUP', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-BACKUP] edge: r14 C8 C6 the restore dialog says each check plainly, names who approves and folds the rare option', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database?op=restore');
    const d = page.locator('[role=dialog]');
    await expect(d.locator('[data-op-approver]'), 'the approver line resolves').toContainText(/approves/, { timeout: 20_000 });
    await expect(d.locator('[data-op-approver]')).not.toContainText(/reading|checking/);
    // the dialog plans the restore as it opens, so its checks show before anything is sent
    await expect(d.locator('[data-op-check]').first()).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-op-checks]')).toContainText('It replaces data, so a person approves it before it runs.');
    await expect(d, 'never a check code').not.toContainText('pacto.destructive');
    await expect(d).not.toContainText('0 consumers');
    await expect(d.locator('[data-op-tns]'), 'the rare option starts folded').not.toHaveAttribute('open', '');
  });

  test('[UC-BACKUP] edge: r14 C7 Back up now shows it was sent and the page follows it without a reload', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database?env=production');
    const b = view(page).locator('[data-db-backups]');
    await expect(b.locator('[data-db-backup-now]')).toBeEnabled({ timeout: 20_000 });
    const before = await b.locator('[data-db-run]').count();
    await b.locator('[data-db-backup-now]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText(/Back up now \S+ \(subscriptions, /, { timeout: 20_000 });
    await d.locator('.dlg-foot .btn.primary, .actions .btn.primary').first().click();
    await expect(page.locator('#toast'), 'the toast names what was asked, never "Back up now of"').toContainText(/Backup of \S+ in production/, { timeout: 20_000 });
    await expect(page.locator('#toast')).toContainText(/: in \d+ s, even if you leave/);
    await expect(page.locator('#toast')).not.toContainText('Back up now of');
    // once the window ends the page shows the request on its way or the new run, with no reload
    await expect.poll(async () => (await b.locator('[data-db-run=sent], [data-db-run=pending]').count()) + (await b.locator('[data-db-run]').count()) - before, { timeout: 40_000 }).toBeGreaterThan(0);
  });
});

const SVC = 'payments-webhooks';
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');

  test('[UC-SERVICE-BUILD] edge: r14 C12 the temporary environment panel fits, opens its status in view and is one entry of the picker', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`?n=${Math.random().toString(36).slice(2)}#/services/${SVC}?edit=1`); await settled(page); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await expect(pv).toHaveAttribute('data-cb-pv', 'ready', { timeout: 60_000 });
    await expect(view(page).locator('[data-cb-envsel] option[data-cb-envsel-pv]'), 'the picker names the temporary environment').toHaveCount(1);
    expect(await view(page).locator('[data-cb-envsel]').inputValue(), 'and shows it while the canvas does').toMatch(/^pv:/);
    await expect(pv.locator('[data-cb-discard], [data-cb-pvdone] button'), 'one Discard in the panel').toHaveCount(1);
    await pv.locator('[data-cb-openstatus]').click();
    await expect(pv.locator('[data-cb-pvstatus]'), 'status and logs open in view').toBeInViewport({ timeout: 10_000 });
    await pv.locator('[data-cb-extend]').click();
    const said = pv.locator('[data-cb-pvsaid]');
    await expect(said).toContainText('Extended', { timeout: 20_000 });
    expect((await said.boundingBox())!.height, 'the confirmation is one line, with no gap after it').toBeLessThan(60);
  });
});
