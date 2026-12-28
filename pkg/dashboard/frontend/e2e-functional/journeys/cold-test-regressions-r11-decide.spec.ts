// Cold test round 11 (docs/superpowers/plans/2026-12-19-builder-cold-test-11.md), the decisions, people and counts lane:
// each test reproduces what a tester hit and passes now. Pinned without a browser as well: B1 src/app/PaletteEnter.test.ts
// and palette.test.ts; B4 src/app/views/entity/OpsGroup.test.ts and data/approvalRule.test.ts; B5 views/offerings/Impl.test.ts,
// data/blockFlow.test.ts and dry.test.ts; C1 views/delivery/delivery.test.ts; C21 kit/DelMenu.test.ts.
import type { Page } from '@playwright/test';
import { test, expect, view, open, LIVE, publishes } from './lib';

// Switch person in the same tab: the demo keeps its state in the tab, so a reload would start over
async function switchTo(page: Page, id: string) {
  await page.locator('#user-btn').click();
  await page.locator(`[data-person="${id}"]`).click();
  await expect(page.locator(`[data-person="${id}"][aria-current="true"]`)).toHaveCount(1, { timeout: 15_000 }).catch(() => {});
}

test.describe('cold test round 11, decisions, people and counts', () => {
  test.skip(LIVE, 'the demo seeds the personas, the decisions and the restorable database these journeys use');

  test('[UC-SEARCH] edge: r11 B1 a fast Enter in the palette opens the service, never an Approve dialog', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    // typed at once and Enter within 300 ms, while the palette may still be loading and ranking
    await page.keyboard.type('payments-webhooks', { delay: 5 });
    await page.keyboard.press('Enter');
    await expect.poll(() => page.evaluate(() => location.hash.split('?')[0]), { timeout: 20_000 }).toBe('#/services/payments-webhooks');
    await expect(page.locator('[role=dialog]').filter({ hasText: /^Approve/ })).toHaveCount(0);
  });

  test('[UC-SEARCH] edge: r11 B1 what is typed right after opening the palette is kept', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    await page.keyboard.type('orders');
    await expect(page.locator('#sq')).toHaveValue('orders');
    // results that sign or approve are never highlighted by default
    await expect(page.locator('#sres [aria-selected=true][data-h^="act:"]')).toHaveCount(0);
  });

  test('[UC-BACKUP] edge: r11 B4 the restore names who must approve before sending, that person can approve it and Ask them copies the link', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database?op=restore');
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    // the approval rule is evaluated before anything is sent, and the approver is someone Switch person reaches
    const must = d.locator('[data-must-approve]');
    await expect(must).toContainText('Before it runs, someone in team billing other than you approves', { timeout: 20_000 });
    await expect(must).toContainText('Who can approve: Lena.');
    // cold test 13 C11: a restore someone else approves says it asks; who approves is said above it
    await d.getByRole('button', { name: 'Ask for restore', exact: true }).click();
    // the toast links the written record
    await expect(page.locator('#toast')).toContainText(/waits until someone in team billing other than you approves/, { timeout: 25_000 });
    const href = await page.locator('#toast a').first().getAttribute('href');
    expect(href).toMatch(/^#\/delivery\/decisions\//);
    // Ask them on the record: in-product feedback, never a silent mail client
    await page.evaluate((h) => { location.hash = h!; }, href);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => {});
    // cold test 16 C8: before any click it says the request already waits on Lena's Home, and Ask names her
    await expect(view(page).locator('[data-ask-waits]')).toContainText("It already waits on Lena's Home, under To decide.");
    await expect(view(page).locator('[data-ask-them]')).toHaveText('Copy the link for Lena');
    await view(page).locator('[data-ask-them]').click();
    await expect(page.locator('#copy-live')).toContainText('Link copied. The request waits in To decide for Lena', { timeout: 10_000 });
    // Lena, switched to in the same tab, finds it waiting for her and approves it
    await switchTo(page, 'lena');
    await page.evaluate((h) => { location.hash = h!; }, href);
    await expect(view(page).locator('[data-act^="approve:"]').first()).toBeEnabled({ timeout: 25_000 });
  });

  test('[UC-OFFER-AUTHOR] edge: r11 B5 Alice proposes an adapter change, the reason in visible text, and the platform team finds it to approve', async ({ page }) => {
    await open(page, '#/build/offer/postgresql?tab=built');
    const edit = view(page).locator('[data-bind-edit="prod"]');
    await expect(edit).toHaveText(/^Change the override for prod/, { timeout: 30_000 });
    await expect(edit).toHaveAttribute('data-propose', '1');
    await expect(edit).toBeEnabled();
    await expect(view(page).locator('[data-propose-why]').first()).toContainText('Only team platform changes how this offering is built');
    await edit.click();
    const dlg = page.locator('[role=dialog]');
    const cnpg = await dlg.locator('[data-bind-pick="prod"] option').filter({ hasText: /cloudnativepg/ }).first().getAttribute('value', { timeout: 20_000 });
    await dlg.locator('[data-bind-pick="prod"]').selectOption(cnpg!, { force: true });
    await dlg.locator('[data-cf-review]').click();
    const send = dlg.locator('[data-cf-publish]');
    await expect(send).toHaveText(/^Send to team platform for review/, { timeout: 30_000 });
    await publishes(page, send);
    await expect(dlg.locator('[data-cf-result]')).toContainText("Proposed. It waits in team platform's Review.", { timeout: 20_000 });
    // the platform persona finds the proposal in its Review and approves it
    await page.keyboard.press('Escape');
    await switchTo(page, 'pat');
    await page.evaluate(() => { location.hash = '#/?show=all'; });
    for (const more of await view(page).locator('#me-queue .mq-more button[aria-expanded="false"]').filter({ visible: true }).all()) await more.click();
    const item = view(page).locator('#me-queue [data-mqdraft]').filter({ hasText: /postgresql/ }).first();
    await expect(item, 'the platform team\'s Review holds the proposal').toBeVisible({ timeout: 25_000 });
    await expect(item.locator('[data-act^="draft-publish:"]')).toBeEnabled();
  });
});
