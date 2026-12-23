// Cold test round 16 (docs/superpowers/plans/2026-12-21-builder-cold-test-16.md), change summary and decisions: each test
// reproduces what a tester hit and passes now. Pinned without a browser as well: C2 in src/app/data/api/effects.test.ts and
// src/app/kit/ActionConfirm.test.ts (the dialog's scroll shadow); C3 in src/app/views/delivery/delivery.test.ts.
import { test, expect, open, view, publishes, acceptGates, type Page } from './lib';

// the lines of the one change summary as a surface draws them
const sumOf = async (page: Page, sel: string) => (await page.locator(`${sel} [data-change-sum] .t1`).allTextContents()).map((t) => t.trim());

test.describe('cold test round 16: change summary and decisions', () => {
  test('[UC-APPROVE] edge: r16 C2 C3 a promotion says what the target runs against what ships, the same on the decision page, its confirm step and Home, and the page after Approve reads one delivery state', async ({ page }) => {
    test.setTimeout(300_000);
    await page.setViewportSize({ width: 1280, height: 800 });
    // publish payments-webhooks with a cache: test runs 1.8.0, prod runs 1.7.0 with 1.8.0 waiting
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal^="off:cache"]').first().click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    // Review says, before the publish, that prod gets 1.8.0's changes too once the new version reaches it
    await expect(d, 'Review reads the same carried-versions rule').toContainText(/Delivering \d+\.\d+\.\d+ to prod also ships 1\.8\.0: prod runs 1\.7\.0/);
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    const ver = (await view(page).locator('[data-cf-result]').innerText()).match(/payments-webhooks (\d+\.\d+\.\d+)/)![1];

    // approve into test: the summary reads what test runs (1.8.0) against the version, so it creates the cache and ships nothing else
    await expect.poll(async () => { await open(page, '#/delivery'); return view(page).locator('#todo-rail .mq-main').first().innerText(); }, { timeout: 60_000 }).toContain(`payments-webhooks ${ver} to test`);
    await view(page).locator('#todo-rail .mq-main').first().click();
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to test`, { timeout: 20_000 });
    await expect.poll(() => sumOf(page, 'main .view.on [data-dec-sum]'), { timeout: 20_000 }).toEqual(['Creates cache in test']);
    await view(page).locator('.ph [data-act^="approve:"]').click();
    const dlg = page.locator('#dlg-root');
    await expect(dlg.locator('ul.rows').first(), 'the confirm step lists the same summary').toContainText('Creates cache in test');
    await acceptGates(dlg);
    await dlg.locator('[data-confirm]').click();

    // C3: while it moves the headline, the attribution and the main action read one delivery state
    const head = view(page).locator('.ph');
    await expect(head, 'while it verifies it reads that it moves and who approved it').toContainText(new RegExp(`Moving test to ${ver.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}, approved by `), { timeout: 60_000 });
    await expect(view(page).locator('[data-dec-line]'), 'never "now running" while it is still verifying').not.toContainText('Now running in test');
    await expect(view(page), 'the person who approved, never "put there by Pacto"').not.toContainText('put there by Pacto');
    await expect(view(page).locator('[data-dec-next]'), 'no action before one can be taken in prod').toHaveCount(0);
    await expect(view(page).locator('[data-stage-link]'), 'Stage is explained where it is offered').toContainText('a Stage is one service in one environment');
    await expect(view(page).locator('[data-gates-sub]'), 'the gates heading follows the state').not.toHaveText('the same list appears in the confirm step');
    // once prod waits, the next action appears and reads Open the next decision
    const next = view(page).locator('[data-dec-next]');
    await expect(next).toHaveText('Open the next decision', { timeout: 120_000 });
    await next.click();
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to prod`, { timeout: 20_000 });

    // C2: the prod summary diffs what prod runs (1.7.0) against the version: the cache, 1.8.0 that ships too and the 1.8.0
    // decision it supersedes; the decision page, its confirm step and Home all say exactly that
    const want = ['Creates cache in prod', 'Also ships 1.8.0: prod runs 1.7.0, so its changes come too', 'Approving it also closes the waiting 1.8.0 decision for prod'];
    await expect.poll(() => sumOf(page, 'main .view.on [data-dec-sum]'), { timeout: 30_000 }).toEqual(want);
    await view(page).locator('.ph [data-act^="approve:"]').click();
    await expect(dlg.locator('ul.rows').first(), 'the confirm step lists the same summary').toContainText(want[0], { timeout: 20_000 });
    const plan = (await dlg.locator('ul.rows').first().locator('.t1').allTextContents()).map((t) => t.trim());
    for (const w of want) expect(plan, 'the confirm step lists the same summary').toContain(w);
    await dlg.locator('[data-dclose]').last().click();
    await open(page, '#/');
    const item = page.locator('[data-att] .mq-main').filter({ hasText: `payments-webhooks ${ver} to prod` }).first();
    await expect(item.locator('[data-change-sum]'), 'Home says the same').toHaveText(`${want.join('. ')}.`, { timeout: 30_000 });
  });

  test('[UC-HOME] edge: r16 M13 Offerings and the catalog count offerings from one selector and say what each number counts', async ({ page }) => {
    await open(page, '#/offerings');
    const said = view(page).locator('[data-off-counts]');
    await expect(said).toContainText(/^You can add /, { timeout: 30_000 });
    const a = (await said.innerText()).trim();
    await open(page, '#/build/catalog');
    // the same counts from the one selector; the catalog names the page its Not available to you section is on (r17 M9)
    await expect(view(page).locator('[data-off-counts]'), 'the catalog says the same sentence').toHaveText(a.replace(/Not available to you\.$/, 'Not available to you on Offerings.'), { timeout: 30_000 });
    const all = a.match(/of the (\d+) offerings|all (\d+) offerings/)!;
    await expect(view(page).locator('#bk-of .more')).toHaveText(all[1] ?? all[2]);
  });
});
