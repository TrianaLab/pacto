// Cold test round 17 (docs/superpowers/plans/2026-12-22-builder-cold-test-17.md), gates and decisions: each test reproduces
// what a tester hit and passes now. Pinned without a browser as well: B1 in src/app/data/verdict.test.ts (the evaluation
// record and its property test) and src/app/data/gateRecord.test.ts (every surface agrees); C9 in verdict.test.ts and
// pkg/dashboard delivery_ladders_test.go; M10 in src/app/views/arrives/canvas.test.ts.
import { test, expect, open, view, publishes, acceptGates, type Page } from './lib';

// the gate rows a surface draws, by gate, with their state and words
const gatesOf = async (page: Page, sel: string) => page.locator(`${sel} [data-check]`).evaluateAll((ls) => ls.map((l) => [l.getAttribute('data-check'), l.getAttribute('data-state'), (l.querySelector('.t1')?.textContent ?? '').trim()]));

test.describe('cold test round 17: gates and decisions', () => {
  test('[UC-APPROVE] edge: r17 B1 the vulnerability gate reads one record before and after approval, and never OK over an open critical', async ({ page }) => {
    test.setTimeout(300_000);
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal^="off:cache"]').first().click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    const ver = (await view(page).locator('[data-cf-result]').innerText()).match(/payments-webhooks (\d+\.\d+\.\d+)/)![1];
    await expect.poll(async () => { await open(page, '#/delivery'); return view(page).locator('#todo-rail .mq-main').first().innerText(); }, { timeout: 60_000 }).toContain(`payments-webhooks ${ver} to test`);
    await view(page).locator('#todo-rail .mq-main').first().click();
    await view(page).locator('.ph [data-act^="approve:"]').click();
    const dlg = page.locator('#dlg-root');
    await acceptGates(dlg);
    await dlg.locator('[data-confirm]').click();
    const next = view(page).locator('[data-dec-next]');
    await expect(next).toHaveText('Open the next decision', { timeout: 120_000 });
    await next.click();
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to prod`, { timeout: 20_000 });

    const vulnOf = async (sel: string) => (await gatesOf(page, sel)).find(([g]) => g === 'vuln');
    await expect.poll(() => vulnOf('main .view.on'), { timeout: 30_000 }).toBeTruthy();
    const before = (await vulnOf('main .view.on'))!;
    // the prod Stage of payments-webhooks runs no vulnerability check: it says so, never a pass with a critical beside it
    expect(before[1], 'a gate this Stage does not run is never a pass').toBe('none');
    for (const [, st, t] of await gatesOf(page, 'main .view.on')) if (st === 'pass') expect(t, 'no gate reads OK over an open critical').not.toMatch(/critical open/);
    await view(page).locator('.ph [data-act^="approve:"]').click();
    await expect.poll(() => vulnOf('#dlg-root'), { timeout: 20_000 }).toEqual(before);
    await acceptGates(dlg);
    await dlg.locator('[data-confirm]').click();
    await expect(view(page).locator('.ph')).toContainText('approved by ', { timeout: 60_000 });
    await expect.poll(() => vulnOf('main .view.on'), { timeout: 30_000, message: 'after approval the gate reads the same record, never new wording' }).toEqual(before);
    await expect(view(page), 'the API summary stays behind Code').not.toContainText('delivery.pacto.trianalab.io/promote on Stage');
  });

  test('[UC-SERVICE-BUILD] edge: r16 M10 and r17 M4 a new service publishes under its name and version, and Review says publishing does not deliver once', async ({ page }) => {
    await open(page, '#/build/service?env=test');
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[name="svc.name"]').fill('e2e-r17-new'); await view(page).locator('[name="svc.name"]').press('Tab');
    await view(page).locator('[name="svc.owner"]').selectOption('payments', { force: true });
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-cf-publish]')).toHaveText('Publish e2e-r17-new 0.1.0');
    expect(((await d.innerText()).match(/Publishing does not deliver/g) ?? []).length, 'said once').toBe(1);
  });
});
