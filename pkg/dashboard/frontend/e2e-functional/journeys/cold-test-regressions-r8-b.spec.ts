// Cold test round 8 (docs/superpowers/plans/2026-12-17-builder-cold-test-8.md) and round 4's unverified blocker: each
// test reproduces what a tester hit and passes now. Pinned without a browser as well:
// r4 unverified, r8 C3: src/app/views/arrives/canvas.test.ts (each person's draft is kept apart)
// demo people: examples/demo TestDemoPeopleDecideWhatSomeoneElseAsked, TestDemoReplayedRestoreKeepsItsName and
//        TestStoryWorldRecordsRestoresAndBackups; pkg/dashboard TestInbox (asked); delivery.test.ts askedOf
// r8 B2 (an agent refusal with three next steps) is an MCP answer: the agent lane pins it in internal/mcp.
import { type Page } from '@playwright/test';
import { test, expect, view, open, settled, acceptGates, LIVE } from './lib';

const SVC = 'payments-webhooks';
const BUILD = `#/build/service/${SVC}?env=test`;
const named = (page: Page, p: string) => view(page).locator(`.cb-room .iso-n:is([data-name="${p}"], [data-name="${p}-2"], [data-name="${p}-3"])`).last();
// the rows under Your changes: the heading carries no count since every figure is served (509eff5d59), so the rows are counted
const changes = (page: Page) => view(page).locator('[data-cb-changes] > li');

test.describe('cold test round 8', () => {
  test.skip(LIVE, 'the demo signs in its people by ?as=, one browser for all of them');

  test('[UC-SERVICE-BUILD] edge: r4 unverified blocker, r8 C3: another person signed in to this browser finds nothing in Your changes they did not add', async ({ page }) => {
    await page.addInitScript(() => { if (!sessionStorage.getItem('r8c3')) { Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && /"kind":"canvas"/.test(localStorage.getItem(k) ?? '')).forEach((k) => localStorage.removeItem(k)); sessionStorage.setItem('r8c3', '1'); } });
    await open(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal="off:cache"]').click();
    await expect(changes(page), 'one cache is one change (cold test 11 C17)').toHaveCount(1);
    // the testers shared one browser: the next one, signed in as someone else, opened the same service's editor
    for (const as of ['pat', 'carol']) {
      await open(page, BUILD, { as });
      await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
      await expect(changes(page), `${as} finds no change he or she did not make`).toHaveCount(0);
      await expect(named(page, 'cache'), 'and no block either').toHaveCount(0);
    }
    // the person who made the draft finds it again
    await open(page, BUILD);
    await expect(named(page, 'cache')).toBeVisible({ timeout: 30_000 });
    await expect(changes(page), 'one cache is one change (cold test 11 C17)').toHaveCount(1);
  });

  test('[UC-SERVICE] edge: r8 B1 scrolling a service page past its embedded map never sends you to Home', async ({ page }) => {
    await open(page, '#/services/edge-gateway');
    const at = page.url();
    await page.mouse.move(720, 450);
    // a tick at a time, as the tester did, until the page cannot scroll further: the map passes under the pointer
    for (let i = 0; i < 25; i++) { await page.mouse.wheel(0, 240); await page.waitForTimeout(80); }
    for (let i = 0; i < 25; i++) { await page.mouse.wheel(0, -240); await page.waitForTimeout(80); }
    await page.waitForTimeout(500);
    expect(page.url(), 'the wheel never changes the page').toBe(at);
    await expect(view(page).locator('h1')).toHaveText('edge-gateway');
  });

  test('[UC-BACKUP] edge: r7 B1 after a reload: alice asks for a restore and waits for it on Delivery, lena of team billing approves it, and the Audit log records both', async ({ page }) => {
    test.setTimeout(300_000);
    await open(page, '#/services/subscriptions/data/database');
    await view(page).locator('[data-db-backups] [data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    await d.locator('input[data-opf=from][value=pitr]').check();
    const t = new Date((await page.evaluate(() => Date.now())) - 864e5); t.setMinutes(0, 0, 0); // the demo runs on its own fixed clock
    const pad = (n: number) => String(n).padStart(2, '0');
    await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`);
    await d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click();
    const link = page.locator('#toast a[href^="#/delivery/decisions/"]');
    await expect(link).toBeVisible({ timeout: 30_000 });
    const href = (await link.getAttribute('href'))!;
    // who asked sees it waiting, and for whom
    await page.evaluate(() => { location.hash = '#/delivery'; }); await settled(page);
    const row = view(page).locator(`#dl-waiting [data-asked$="${href.split('/').pop()}"]`);
    await expect(row).toContainText('Restore of subscriptions in', { timeout: 20_000 });
    await expect(row).toContainText('Waits for someone else in team billing to approve it');
    await expect(row.locator('a')).toHaveAttribute('href', href);
    // another person, in this browser after a reload: the same record, at the same address, with Approve
    await open(page, href, { as: 'lena' });
    await expect(view(page).locator('h1')).toHaveText('Restore subscriptions in production', { timeout: 30_000 });
    await view(page).locator('[data-act^="approve:"]').first().click();
    const dl = page.locator('[role=dialog]:visible, dialog[open]').last();
    await acceptGates(dl);
    await dl.locator('.btn.primary').click();
    const s = page.locator('#pacto-signin');
    if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(view(page).locator('[data-act^="approve:"]'), 'decided').toHaveCount(0, { timeout: 30_000 });
    await page.evaluate(() => { location.hash = '#/audit?q=subscriptions'; }); await settled(page);
    const log = view(page).locator('.aud-e');
    await expect(log.filter({ hasText: 'approved a restore of subscriptions' }).first(), 'the approval').toContainText(/lena/i, { timeout: 30_000 });
    await expect(log.filter({ hasText: 'asked for a restore of subscriptions' }).first(), 'and the request').toBeVisible();
  });
});
