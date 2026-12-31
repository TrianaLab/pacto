// Cold test round 9 (docs/superpowers/plans/2026-12-18-builder-cold-test-9.md), gates, delivery and undo: each test
// reproduces what a tester hit and passes now. Pinned without a browser as well:
// B1: src/app/data/verdict.test.ts (one gate record, budgetRecord, gatesSaid) and src/app/kit/Checklist.test.ts
// r13 B1: src/app/kit/acting.test.ts (the one undo window), pkg/dashboard/hold_test.go (the server holds it) and
// src/app/frame.test.ts (leaving asks nothing)
// B2: src/app/data/previews.test.ts (previewStatus)
import { test, expect, view, open, settled, LIVE } from './lib';

test.describe('cold test round 9: gates, delivery and undo', () => {
  test.skip(LIVE, 'the demo keeps a write in this browser as it is sent; a live dashboard writes it to the cluster');

  // cold test 13 B1: the one undo window is held on the server, so the request is sent the moment it is asked; a real tab
  // close (page.close, not context.close) or a navigation away inside the window loses nothing, and the tab asks nothing
  for (const leave of ['closes the tab', 'navigates away'] as const) {
    test(`[UC-BACKUP] edge: r13 B1 a restore asked for and left within its Undo window when the person ${leave} is there afterwards`, async ({ page, context }) => {
      test.setTimeout(240_000);
      await open(page, '#/services/subscriptions/data/database');
      await view(page).locator('[data-db-backups] [data-db-restore]').click();
      const d = page.locator('[role=dialog]');
      await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
      await d.locator('input[data-opf=from][value=pitr]').check();
      const t = new Date((await page.evaluate(() => Date.now())) - 864e5); t.setMinutes(0, 0, 0); // the demo runs on its own fixed clock
      const pad = (n: number) => String(n).padStart(2, '0');
      await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`);
      await d.getByRole('button', { name: /^(Restore|Send for approval|Ask for restore)$/ }).click();
      await expect(page.locator('#toast'), 'the Undo window is open and says leaving is safe').toContainText('in 10 s, even if you leave', { timeout: 20_000 });
      const asked = await page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; });
      expect(asked, 'nothing is left to send: the tab asks nothing').toBe(false);
      let next = page;
      if (leave === 'closes the tab') { await page.close(); next = await context.newPage(); }
      else await page.goto('about:blank');
      await next.waitForTimeout(11_000); // past the window, with no page of the dashboard open
      await open(next, '#/services/subscriptions/data/database');
      const rec = view(next).locator('[data-db-asked-op="restore"]').first();
      await expect(rec, 'the restore was asked for though the person left').toContainText(/Restore asked for by/, { timeout: 30_000 });
      await rec.locator('a:not([data-db-withdraw])').click();
      await expect(view(next).locator('h1'), 'its record is there').toHaveText('Restore subscriptions in production', { timeout: 30_000 });
    });
  }

  test('[UC-PROMOTE] edge: r9 B1 a decision says each gate from its one record: no other Stage\'s budget holds it, and the strip and the decision count the same gates', async ({ page }) => {
    test.setTimeout(180_000);
    const SVC = 'payments-webhooks';
    await open(page, `#/services/${SVC}`);
    const chip = view(page).locator('.svc-lad .lad-gate').last();
    await expect(chip).toBeVisible({ timeout: 20_000 });
    const n = (await chip.getAttribute('data-gates'))!.split(' ').length;
    // the strip says every gate's result from its record, never "6 checks pass" over a failing or accepted one
    // one figure, one place (0f2dfdef82, W1 batch 3): the chip reads "gates" and says the count and each result in its title
    await expect(chip).toContainText(/gates/);
    await expect(chip).toHaveAttribute('title', new RegExp(`^Gates before prod[^:]*: ${n} gates?(:| pass)`));
    const strip = (await chip.getAttribute('title')) ?? '';
    // cold test 15 (r14 M14): the header's Approve approves; the decision page opens from its address
    await open(page, (await view(page).locator('.ph [data-svc-decide]').getAttribute('data-href'))!);
    await expect(view(page).locator('h1')).toHaveText(/ to prod$/, { timeout: 20_000 });
    const list = view(page).locator('.checklist');
    await expect(list.locator('[data-check]').first()).toBeVisible({ timeout: 20_000 });
    // payments-webhooks' prod Stage sets no error budget gate: another service's low budget on the step never holds it
    // (the error budget is part of the one Progressive rollout gate since R12-22, 7210a23e3a: no budget row is drawn on its own)
    await expect(list.locator('[data-check="budget"][data-state="fail"], [data-check="waves"][data-state="fail"]')).toHaveCount(0);
    await expect(view(page)).not.toContainText('Waiting because a gate does not pass');
    // the decision and the strip say the same gates in the same words
    const said = (await list.locator('[data-gates-said]').textContent()) ?? '';
    expect(strip, 'the strip says what the decision says').toContain(said.replace(/^\d+ gates?:? ?/, '').split(',')[0]);
    // a gate that does not pass, wherever one is shown, says its value, its threshold and what makes it pass
    for (const row of await list.locator('[data-check][data-state="fail"]').all()) await expect(row.locator('[data-check-remedy]')).toBeVisible();
  });
});
