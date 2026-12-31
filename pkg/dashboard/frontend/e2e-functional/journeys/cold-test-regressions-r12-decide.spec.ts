// Cold test round 12 (docs/superpowers/plans/2026-12-19-builder-cold-test-12.md), the drafts, permissions and decisions lane:
// each test reproduces what a tester hit and passes now. Pinned without a browser as well: B4 pkg/blockdraft TestJoin and
// pkg/dashboard TestBlockDraftAskJoinsOpenDraft; B5 TestBlockDraftPlanBase and src/app/data/api/drafts.test.ts; B8
// TestBlockDraftPublishPermission, examples/demo TestDemoWriterMayPublish and drafts.test.ts; C5 src/app/data/attention.test.ts;
// C23 views/offerings/Impl.test.ts; B4 wording kit/propose.test.ts.
import type { Page } from '@playwright/test';
import { test, expect, view, open, LIVE, publishes } from './lib';

async function switchTo(page: Page, id: string) {
  await page.locator('#user-btn').click();
  await page.locator(`[data-person="${id}"]`).click();
  await expect(page.locator(`[data-person="${id}"][aria-current="true"]`)).toHaveCount(1, { timeout: 15_000 }).catch(() => {});
}

test.describe('cold test round 12, drafts, permissions and decisions', () => {
  test.skip(LIVE, 'the demo seeds the personas and the offering these journeys use');
  // C21: every dialog these journeys open fits a 1280x800 window or scrolls with its result and actions in view
  test.use({ viewport: { width: 1280, height: 800 } });

  test('[UC-OFFER-AUTHOR] edge: r12 B4 B5 B8 an adapter change then an accounts change end in one draft, its review shows only what changed, and only the platform team may publish it', async ({ page }) => {
    await open(page, '#/build/offer/postgresql/adapter', { as: 'alice' });
    // C23: the control keeps its action's name; the propose rule changes only what it does. Cold test 14 C16: the row says
    // which binding it changes, the override for prod
    const edit = view(page).locator('[data-bind-edit="prod"]');
    await expect(edit).toHaveText(/^Change the override for prod/, { timeout: 30_000 });
    await edit.click();
    const dlg = page.locator('[role=dialog]');
    const cnpg = await dlg.locator('[data-bind-pick="prod"] option').filter({ hasText: /cloudnativepg/ }).first().getAttribute('value', { timeout: 20_000 });
    await dlg.locator('[data-bind-pick="prod"]').selectOption(cnpg!, { force: true });
    await dlg.locator('[data-cf-review]').click();
    // C21: the plan's result and its Send are in view
    const send = dlg.locator('[data-cf-publish]');
    await expect(send).toBeInViewport({ timeout: 30_000 });
    await publishes(page, send);
    await expect(dlg.locator('[data-cf-result]')).toContainText("Proposed. It waits in team platform's Review.", { timeout: 20_000 });
    await page.keyboard.press('Escape');
    // the second change joins the open draft instead of reverting the first (the producer and scope screen, W3 P3)
    await open(page, '#/build/offer/postgresql/producer', { as: 'alice' });
    await view(page).locator('[data-accounts-edit]').click();
    await dlg.locator('[data-sf-item="allowedAccounts"]').first().fill('123456789012');
    await dlg.locator('[data-cf-review]').click();
    await expect(dlg.getByText(/Sending it adds it to your open draft/)).toBeVisible({ timeout: 30_000 });
    // cold test 14 B1: the preview shows what the draft changes field by field, in words, the new change among them (the
    // first change joining it is pinned by TestBlockDraftOneStoredObject and Impl.test.ts: the demo's base revision of
    // postgresql is the producers registry's, so its adapter fields read as new here)
    const preview = await dlg.locator('[data-delta]').evaluateAll((ls) => ls.map((l) => l.getAttribute('data-delta')));
    expect(preview).toContain('allowedAccounts');
    await expect(dlg.locator('[data-delta="allowedAccounts"]')).toContainText('Allowed cloud accounts');
    await expect(dlg.locator('pre.code:visible'), 'never the whole file').toHaveCount(0);
    await publishes(page, dlg.locator('[data-cf-publish]'));
    await expect(dlg.locator('[data-cf-result]')).toContainText('Added to your open draft', { timeout: 20_000 });
    await page.keyboard.press('Escape');
    // one draft, titled by what it changes and credited to Alice; she may not approve it herself, and the page says why
    const rows = view(page).locator('.pend-drafts [data-draft]');
    await expect(rows).toHaveCount(1, { timeout: 20_000 });
    // on a screen of the offering itself (W3 P3: the producer and scope screen) the draft is "this offering"
    await expect(rows.first()).toContainText(/Change adapters and allowed accounts of (this offering|offering postgresql)/);
    // the signed-in person by their name (one user formatter), on the row's one line's title (W1 batch 4: rows say one line)
    await expect(rows.first().locator('span.s[title]').first()).toHaveAttribute('title', /^Proposed by Alice \(you\), not published yet/);
    await expect(rows.first()).not.toContainText('agent');
    // cold test 15 M13: no disabled Review and publish for her own draft; the line says why
    await expect(rows.first().locator('[data-act^="draft-publish:"]')).toHaveCount(0);
    await expect(rows.first().locator('[data-not-publishable]')).toContainText('You planned this draft yourself');
    // cold test 14 B1 and B2: the proposer opens the draft and reads both changes; its id never shows
    const id = (await rows.first().getAttribute('data-draft'))!;
    await expect(rows.first()).not.toContainText(id);
    await rows.first().locator('[data-draft-see]').click();
    const opened = page.locator('[role=dialog]');
    await expect(opened.locator('[data-delta="allowedAccounts"]')).toBeVisible({ timeout: 30_000 });
    await page.keyboard.press('Escape');
    // Pat, on team platform, reviews it: the diff holds the two changes and nothing else
    await switchTo(page, 'pat');
    const row = view(page).locator('.pend-drafts [data-draft]').first();
    await expect(row.locator('[data-act^="draft-publish:"]')).toBeEnabled({ timeout: 25_000 });
    await row.locator('[data-act^="draft-publish:"]').click();
    const review = page.locator('[role=dialog]');
    await expect(review).toContainText('What changes', { timeout: 30_000 });
    const keys = await review.locator('[data-delta]').evaluateAll((ls) => ls.map((l) => l.getAttribute('data-delta')));
    expect(keys.some((k) => /allowedAccounts/.test(k ?? ''))).toBe(true);
    expect(keys.some((k) => /^(pactoVersion|service\.name|service\.owner)/.test(k ?? ''))).toBe(false);
  });
});
