// Cold test round 6 (docs/superpowers/plans/2026-12-17-builder-cold-test-6.md): each test reproduces what a tester hit
// and passes now. The [UC-…] titles also carry the literals known-defects.yaml cites for the crawler and asym entries.
// r6 B1, B3, B4: the journeys below. Pinned in Go, as they need no browser:
// r6 B2: examples/demo TestDemoPublishedRevisionNamesItsOfferings (a published revision names its offerings to Restore)
//        and TestDemoTabNeverFoldsAPublishedVersionTwice (B3's version guard)
// r6 B4: pkg/fleet TestPreviewStateOutlivesTheNextPublish (a preview keeps its refs after the next publish)
// r6 B5: internal/cli TestMCPFleetSourceServesTheFleet; internal/mcp TestUnservedToolsNamedOnceWithOneRestartLine
import { type Page } from '@playwright/test';
import { test, expect, view, open, settled, publishes, LIVE, acceptGates } from './lib';

const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const pal = async (page: Page, q: string) => { await view(page).locator('[data-cb-pq]').fill(q); await view(page).locator(`[data-cb-pal^="off:${q}"]`).first().click(); await view(page).locator('[data-cb-pq]').fill(''); };
const ready = (page: Page, s: string) => expect(view(page).locator(`.cb-room .iso-n[data-name^="${s}"]`).last()).toBeVisible({ timeout: 30_000 });
// open the review, publish what it planned and answer the version it published
async function publish(page: Page, svc: string): Promise<string> {
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict]')).toBeVisible({ timeout: 30_000 });
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  return (await view(page).locator('[data-cf-result]').innerText()).match(new RegExp(`${svc} (\\d+\\.\\d+\\.\\d+)`))![1];
}


test.describe('cold test round 6', () => {
  test.skip(LIVE, 'the demo fixtures (pay-agent in prod-eu, payments in prod) are the browser demo\'s');

  test('[UC-APPROVE] edge: the confirm step says what Pacto asks, writes its gates for this change and reads the score against the minimum', async ({ page }) => {
    // a decision is made on its own page (flow audit C2): the rail only links there
    await open(page, '#/delivery/decisions/pay-agent-promote-21');
    const btn = view(page).locator('.ph [data-act^="approve:"]');
    await expect(btn).toBeVisible({ timeout: 30_000 });
    await btn.click();
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg).toContainText('Pacto asks');
    // r6 C1: a gate line counts no Stages of the fleet; the readiness score reads against this Stage's minimum
    await expect(dlg).not.toContainText(/on \d+ of \d+ Stages|whose contract declares no readiness/);
    await expect(dlg).toContainText(/readiness \d+ meets min score \d+/);
    await expect(dlg).not.toContainText(/Readiness minimum \d+ of/);
  });

  test('[UC-HOME] edge: an environment row opens it on the Delivery map: its panel, gates and placements', async ({ page }) => {
    await open(page, '#/?group=env');
    const a = view(page).locator('[data-env-link="prod"]');
    await expect(a).toHaveAttribute('title', 'Open prod on the Delivery map: its panel, gates and placements');
  });

  test('[UC-PROMOTE] edge: on a Stage page each rung has one link, to its Stage, and the gates list their results', async ({ page }) => {
    await open(page, '#/stages/payments/prod');
    const rungs = view(page).locator('.svc-lad [data-rung]');
    await expect(rungs.first()).toBeVisible({ timeout: 30_000 });
    for (const r of await rungs.all()) {
      await expect(r.locator('button'), 'no second control on a rung').toHaveCount(0);
      expect(await r.locator('a').count()).toBeLessThanOrEqual(1);
    }
    await expect(view(page).locator('.svc-lad [data-rung="prod"]')).toHaveAttribute('aria-current', 'location');
    await expect(view(page).getByRole('link', { name: "Edit the platform's gates in Path to production" })).toBeVisible();
  });

  test('r6 B3: a version delivered to test and its audit events stay after the next publish and a reload, and no version is published twice', async ({ page }) => {
    test.setTimeout(300_000);
    const SVC = 'payments-webhooks';
    await open(page, `#/services/${SVC}?edit=1&env=test`); await ready(page, SVC);
    await pal(page, 'cache');
    const v1 = await publish(page, SVC);
    // approve it into test and wait for it to run there
    await expect.poll(async () => { await go(page, '#/delivery'); return view(page).locator('#todo-rail .mq-main').first().innerText(); }, { timeout: 60_000 }).toContain(`${SVC} ${v1} to test`);
    await view(page).locator('#todo-rail .mq-main').first().click();
    await view(page).locator('.ph [data-act^="approve:"]').click();
    await acceptGates(page.locator('#dlg-root'));
    await page.locator('#dlg-root [data-confirm]').click();
    await expect(view(page).locator('figure.fig2')).toContainText(/Test is done/, { timeout: 90_000 });
    // the next publish
    await go(page, `#/services/${SVC}?edit=1&env=test`); await ready(page, SVC);
    await pal(page, 'postgresql');
    const v2 = await publish(page, SVC);
    expect(v2, 'the next publish never reuses a version').not.toBe(v1);
    await page.reload(); await settled(page);
    await go(page, `#/stages/${SVC}/test`);
    await expect(view(page), 'test still runs the delivered version').toContainText(`Running ${v1}`, { timeout: 30_000 });
    const audit = await page.evaluate(async () => { const r = await fetch('/api/audit?limit=200'); return r.ok ? await r.text() : ''; });
    const pubs = (JSON.parse(audit).events as { repository: string; action: string; tags?: string[] }[]).filter((e) => e.repository === SVC && e.action === 'published').flatMap((e) => e.tags ?? []);
    expect(pubs, 'the Audit log keeps both publishes').toEqual(expect.arrayContaining([v1, v2]));
    expect(new Set(pubs).size, 'each version published once').toBe(pubs.length);
  });

  test('r6 B1 + C4: a draft restored after a reload checks, publishes and undoes like a fresh edit, and Discard draft takes it back in one step', async ({ page }) => {
    test.setTimeout(240_000);
    const SVC = 'payments-webhooks';
    const bar = view(page).locator('[data-cb-bar]');
    await open(page, `#/services/${SVC}?edit=1&env=test`); await ready(page, SVC);
    // the testers' draft: a database with a backup on it (a restored draft planned before the catalog dropped its claims,
    // and a storage location shown in the form but never kept left it at ParameterRequired)
    // U52: postgresql is the one block it goes on, so the backup attaches to it without a question
    await pal(page, 'postgresql'); await pal(page, 'backup'); await expect(view(page).locator('[data-cb-picker]')).toHaveCount(0);
    await expect(bar).not.toHaveAttribute('data-cb-bar', '0');
    const n = await bar.getAttribute('data-cb-bar');
    await page.reload(); await settled(page); await ready(page, SVC);
    await expect(bar, 'the draft came back').toHaveAttribute('data-cb-bar', n!, { timeout: 20_000 });
    // an in-progress check says Checking, never Problem; the restored draft reaches a verdict and can be published
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-tri="Problem"]').filter({ hasText: 'is reading what' })).toHaveCount(0);
    await expect(d.locator('[data-cf-verdict]'), 'the restored draft is checked').toBeVisible({ timeout: 30_000 });
    await expect(d.locator('[data-cf-publish]')).toBeEnabled();
    await d.getByRole('button', { name: 'Keep editing' }).click();
    // C4: Undo still works after the reload: the backup, then the database, each with its connection
    await expect(view(page).locator('.cb-room .iso-n[data-name$="-backup"]'), 'the restored draft draws the backup').toHaveCount(1);
    await view(page).getByRole('button', { name: 'Undo' }).click();
    // the backup rides on the database's change (one item), so the first Undo takes the backup off the drawing
    await expect(view(page).locator('.cb-room .iso-n[data-name$="-backup"]'), 'the backup is undone first').toHaveCount(0);
    await expect(view(page).locator('.cb-room .iso-n[data-name="postgresql"]').last(), 'the database stays').toBeVisible();
    await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar).toHaveAttribute('data-cb-bar', '0');
    await view(page).getByRole('button', { name: 'Undo' }).click().catch(() => undefined);
    await pal(page, 'postgresql');
    await expect(bar).not.toHaveAttribute('data-cb-bar', '0');
    // Discard draft takes every unpublished change out in one step, and Undo brings them back
    await view(page).locator('[data-cb-discard-draft]').click();
    await expect(bar).toHaveAttribute('data-cb-bar', '0');
    await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar).not.toHaveAttribute('data-cb-bar', '0');
  });

  test('r6 B4: a temporary environment is discarded after the draft that started it was published, from the builder and from Delivery', async ({ page }) => {
    test.setTimeout(240_000);
    const SVC = 'payments-webhooks';
    await open(page, `#/services/${SVC}?edit=1&env=test`); await ready(page, SVC);
    await pal(page, 'cache');
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 30_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await view(page).locator('[data-cb-mode="draft"]').click().catch(() => undefined);
    // the draft moves on past what the preview runs, and is published as planned now
    await pal(page, 'postgresql');
    await publish(page, SVC);
    // publishing never touches the preview: it keeps running with its end, and Discard ends it by its id alone
    await expect(view(page).locator('[data-cb-pv]')).toBeVisible();
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg], [role=status]').filter({ hasText: /discarded: nothing runs there now/ }).first()).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText('validation failed')).toHaveCount(0);
    // a second preview is discarded from Delivery's Temporary environments, by its id alone
    await pal(page, 'bucket');
    await view(page).locator('[data-cb-preview]').click();
    await expect(view(page).locator('[data-cb-pv]')).toBeVisible({ timeout: 30_000 });
    const id = (await view(page).locator('[data-cb-pv]').innerText()).match(/preview-[0-9a-f]+/)![0];
    await go(page, '#/delivery');
    await view(page).getByText(/^Temporary$/).first().click();
    // the list shows the environment once the platform has created it, a promoter step after Try answered
    const discard = page.locator(`[role=dialog] [data-tmp-discard="${id}"]`);
    await expect(discard, 'the new temporary environment is listed').toBeVisible({ timeout: 30_000 });
    await discard.click();
    // R8-08 (RC50): Discard passes the one confirm, then the shared Undo window
    await page.locator(`[data-confirm="discard:${id}"]`).click();
    await expect(page.locator('#toast')).toContainText(`${id} discarded: nothing runs there now`, { timeout: 30_000 });
  });
});
