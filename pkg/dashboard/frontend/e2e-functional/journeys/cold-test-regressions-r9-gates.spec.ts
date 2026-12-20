// Cold test round 9 (docs/superpowers/plans/2026-12-18-builder-cold-test-9.md), gates, delivery and undo: each test
// reproduces what a tester hit and passes now. Pinned without a browser as well:
// B1: src/app/data/verdict.test.ts (one gate record, budgetRecord, gatesSaid) and src/app/kit/Checklist.test.ts
// B5: src/app/kit/acting.test.ts (the commit store) and src/app/frame.test.ts (leaving the tab commits and asks)
// B2: src/app/data/previews.test.ts (previewStatus)
import { test, expect, view, open, settled, LIVE } from './lib';

test.describe('cold test round 9: gates, delivery and undo', () => {
  test.skip(LIVE, 'the demo keeps a write in this browser as it is sent; a live dashboard writes it to the cluster');

  test('[UC-BACKUP] edge: r9 B5 a restore submitted and left within its Undo window is never dropped: the tab asks, commits it, and the record is there after a reload', async ({ page }) => {
    test.setTimeout(240_000);
    await open(page, '#/services/subscriptions/data/database');
    await view(page).locator('[data-db-backups] [data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    await d.locator('input[data-opf=from][value=pitr]').check();
    const t = new Date((await page.evaluate(() => Date.now())) - 864e5); t.setMinutes(0, 0, 0); // the demo runs on its own fixed clock
    const pad = (n: number) => String(n).padStart(2, '0');
    await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`);
    await d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click();
    await expect(page.locator('#toast'), 'the Undo window is open').toContainText('Sends in 10 s, or as soon as you leave', { timeout: 20_000 });
    // the tester left the page at once: leaving the tab now commits the restore, and the browser asks first
    const asked = await page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; });
    expect(asked, 'the tab asks before it goes').toBe(true);
    // the restore went out at once, not 10 s later: its record is linked from the toast
    const link = page.locator('#toast a[href^="#/delivery/decisions/"]');
    await expect(link).toBeVisible({ timeout: 8_000 });
    const href = (await link.getAttribute('href'))!;
    await page.reload(); await settled(page);
    await page.evaluate((h) => { location.hash = h; }, href); await settled(page);
    await expect(view(page).locator('h1'), 'the record is there after the reload').toHaveText('Restore subscriptions in production', { timeout: 30_000 });
  });

  test('[UC-PROMOTE] edge: r9 B1 a decision says each gate from its one record: no other Stage\'s budget holds it, and the strip and the decision count the same gates', async ({ page }) => {
    test.setTimeout(180_000);
    const SVC = 'payments-webhooks';
    await open(page, `#/services/${SVC}`);
    const chip = view(page).locator('.svc-lad .lad-gate').last();
    await expect(chip).toBeVisible({ timeout: 20_000 });
    const n = (await chip.getAttribute('data-gates'))!.split(' ').length;
    // the strip says every gate's result from its record, never "6 checks pass" over a failing or accepted one
    await expect(chip).toContainText(new RegExp(`^.*${n} checks?(:| pass)`));
    const strip = (await chip.textContent()) ?? '';
    await view(page).locator('.ph a.btn.primary', { hasText: /^Approve .+ into / }).click();
    await expect(view(page).locator('h1')).toHaveText(/ to prod$/, { timeout: 20_000 });
    const list = view(page).locator('.checklist');
    await expect(list.locator('[data-check]').first()).toBeVisible({ timeout: 20_000 });
    // payments-webhooks' prod Stage sets no error budget gate: another service's low budget on the step never holds it
    await expect(list.locator('[data-check="budget"]')).not.toHaveAttribute('data-state', 'fail');
    await expect(view(page)).not.toContainText('Waiting because a gate does not pass');
    // the decision and the strip say the same gates in the same words
    const said = (await list.locator('[data-gates-said]').textContent()) ?? '';
    expect(strip, 'the strip says what the decision says').toContain(said.replace(/^\d+ checks?:? ?/, '').split(',')[0]);
    // a gate that does not pass, wherever one is shown, says its value, its threshold and what makes it pass
    for (const row of await list.locator('[data-check][data-state="fail"]').all()) await expect(row.locator('[data-check-remedy]')).toBeVisible();
  });
});
