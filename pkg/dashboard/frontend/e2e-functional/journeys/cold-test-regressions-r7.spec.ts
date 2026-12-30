// Cold test round 7 (docs/superpowers/plans/2026-12-17-builder-cold-test-7.md) and the maintainer's 2026-12-17 blocker:
// each test reproduces what was hit and passes now. Pinned without a browser as well:
// r7 B1: src/app/data/attention.test.ts (a restore waiting for a person joins To decide, never superseded by a promotion)
//        and src/app/views/entity/OpsGroup.test.ts (the toast links to the written record; no record, no success toast)
// r7 B2: src/app/kit/chunkLoad.test.ts (reload once silently, then "Pacto was updated", never the raw text)
// maintainer: src/app/views/arrives/canvas.test.ts (a platform spans where its boxes stand and is never removed while it holds one)
import { type Page } from '@playwright/test';
import { test, expect, view, open, settled, publishes, acceptGates, LIVE, blockAct } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n:is([data-name="${prefix}"], [data-name="${prefix}-2"], [data-name="${prefix}-3"])`).last();
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();

test.describe('cold test round 7', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box and the payments-webhooks scene');

  test('[UC-BACKUP] edge: r7 B1 a submitted restore is recorded, linked from its toast and waits in To decide and on the data page', async ({ page }) => {
    test.setTimeout(240_000);
    await open(page, '#/services/subscriptions/data/database');
    const b = view(page).locator('[data-db-backups]');
    await expect(b).toBeVisible({ timeout: 30_000 });
    await b.locator('[data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    await d.locator('input[data-opf=from][value=pitr]').check();
    const t = new Date((await page.evaluate(() => Date.now())) - 864e5); t.setMinutes(0, 0, 0); // a day before the demo's clock (one fixed epoch, C5), never the runner's
    const pad = (n: number) => String(n).padStart(2, '0');
    await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`);
    await d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click();
    await expect(page.locator('#toast')).toContainText('in 10 s, even if you leave', { timeout: 20_000 });
    await expect(page.locator('#toast'), 'never the refusal code').not.toContainText('DestructiveNeedsPerson');
    // after the undo window the record is written; the toast links to it
    const link = page.locator('#toast a[href^="#/delivery/decisions/"]');
    await expect(link, 'the toast links to the operation record').toBeVisible({ timeout: 30_000 });
    // who asked never decides it (OwnChange): someone else in the team asked does
    await expect(page.locator('#toast')).toContainText('waits until someone in team billing other than you approves');
    const href = await link.getAttribute('href');
    // the data page lists it at once, read from the same record, and links to it
    const asked = view(page).locator('[data-db-asked-op="restore"]').first();
    await expect(asked, 'the data page reads the record').toContainText(/Restore asked for by (you\b|Alice)/, { timeout: 30_000 });
    await expect(asked).toContainText('waits until someone in team billing other than you approves');
    await expect(asked.locator('a:not([data-db-withdraw])')).toHaveAttribute('href', href!);
    // the record opens (To decide lists it for the team asked: src/app/data/attention.test.ts)
    await asked.locator('a:not([data-db-withdraw])').click();
    await expect(page).toHaveURL(/#\/delivery\/decisions\/subscriptions\/subscriptions-restore-/);
    await expect(view(page).locator('h1')).toHaveText('Restore subscriptions in production', { timeout: 30_000 });
  });

  test('[UC-BACKUP] edge: r7 B1 as the tester did it: a restore of a database just published and delivered is read back on its data page, on the Stage of another namespace', async ({ page }) => {
    test.setTimeout(420_000);
    await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft'));
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(named(page, 'payments-webhooks')).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('postgresql');
    await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await view(page).locator('[data-cb-pq]').fill('');
    await named(page, 'postgresql').click();
    await (await blockAct(page, '[data-cb-addbackup]')).click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    const ver = /follows/.test(await d.locator('[data-cf-version]').innerText()) ? / ([\d.]+) follows/.exec(await d.locator('[data-cf-version]').innerText())![1] : '';
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // the box's Stage in prod asks a person: deliver the version to each environment that does not run it yet
    for (const env of ['test', 'prod']) {
      await go(page, '#/services/payments-webhooks');
      if (await expect(view(page).locator(`[data-rung="${env}"]`)).toContainText(`v${ver}`, { timeout: 20_000 }).then(() => true, () => false)) continue;
      await go(page, '#/delivery');
      const more = view(page).locator('#todo-rail').getByRole('button', { name: /^Show all \d+$/ }).first(); if (await more.count()) await more.click();
      // a rail row opens its decision page, where Approve lives (flow audit C2)
      await view(page).locator('#todo-rail .mq-i', { hasText: `payments-webhooks ${ver} to ${env}` }).locator('[data-mq-review]').click({ timeout: 60_000 });
      await view(page).locator('.ph [data-act^="approve:"]').click({ timeout: 30_000 });
      await acceptGates(dialog(page));
      await dialog(page).locator('.btn.primary').click();
      const s = page.locator('#pacto-signin');
      if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
      await go(page, '#/services/payments-webhooks');
      await expect(view(page).locator(`[data-rung="${env}"]`)).toContainText(`v${ver}`, { timeout: 90_000 });
    }
    await go(page, '#/services/payments-webhooks/data/postgresql?env=prod');
    const b = view(page).locator('[data-db-backups]');
    // cold test 17 M5: with nothing to restore from yet, Restore is shown disabled with its reason
    await expect(b.locator('[data-db-restore]')).toBeVisible({ timeout: 60_000 });
    // cold test 11 B3: a database created minutes ago keeps no write-ahead log and has no backup yet, so it returns to no
    // earlier moment: back it up first, and the finished backup becomes what the restore starts from (cold test 11 C10)
    await b.locator('[data-db-backup-now]').click();
    const bk = page.locator('[role=dialog]');
    await expect(bk).toContainText(/Back up now \S+ \(payments-webhooks, prod\)/, { timeout: 20_000 });
    await bk.getByRole('button', { name: /^(Back up now|Ask for a backup)$/ }).click();
    await expect(b.locator('[data-db-run="succeeded"]').first(), 'the finished backup is a run').toBeVisible({ timeout: 90_000 });
    await expect(b.locator('[data-db-restore]'), 'the finished backup is what Restore starts from').toBeEnabled({ timeout: 30_000 });
    await b.locator('[data-db-restore]').click();
    const dl = page.locator('[role=dialog]');
    await expect(dl).toContainText('Restore postgresql (payments-webhooks, prod)', { timeout: 20_000 });
    await expect(dl.locator('input[data-opf=from][value=pitr]'), 'no moment before the database existed').toBeDisabled();
    await expect(dl.locator('input[data-opf=from][value=snapshot]')).toBeChecked({ timeout: 20_000 });
    await dl.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click();
    const link = page.locator('#toast a[href^="#/delivery/decisions/prod/"]');
    await expect(link, 'the record is written on the Stage, in namespace prod').toBeVisible({ timeout: 30_000 });
    await expect(page.locator('#toast'), 'who asked never decides it').toContainText('waits until someone in team payments other than you approves');
    const href = await link.getAttribute('href');
    // the box runs in namespace payments; its data page still reads the record from the Stage's namespace
    const asked = view(page).locator('[data-db-asked-op="restore"]').first();
    await expect(asked, 'never "No run yet" with nothing else').toContainText(/Restore asked for by (you\b|Alice)/, { timeout: 30_000 });
    await expect(asked.locator('a:not([data-db-withdraw])')).toHaveAttribute('href', href!);
    await asked.locator('a:not([data-db-withdraw])').click();
    await expect(view(page).locator('h1')).toHaveText('Restore payments-webhooks in prod', { timeout: 30_000 });
  });

  test('[UC-SERVICE] edge: r7 B2 a chunk a redeploy replaced reloads once, then says Pacto was updated, never the raw text', async ({ page }) => {
    test.info().annotations.push({ type: 'allow-console', description: 'net::ERR_FAILED' }); // the chunk this test removes
    test.info().annotations.push({ type: 'allow-console', description: '404' }); // a redeploy answers 404 for the old chunk
    test.info().annotations.push({ type: 'allow-lint', description: 'not-on-dashboard' }); // the page says it could not load, on purpose
    await open(page, '#/');
    // every chunk of the service page is gone, as after a redeploy: the page reloads once, then says it was updated
    // V33: a redeploy answers 404 for the old chunk (an aborted request is a dropped connection, said as such)
    await page.route(/\/assets\/entity-[^/]+\.js$/, (r) => r.fulfill({ status: 404, body: 'gone' }));
    const loads: string[] = [];
    page.on('load', () => loads.push(page.url()));
    await page.evaluate(() => { location.hash = '#/services/payments-webhooks'; });
    await expect(view(page)).toContainText('Pacto was updated', { timeout: 60_000 });
    expect(loads.length, 'one silent reload first').toBe(1);
    await expect(page.locator('body')).not.toContainText(/dynamically imported module|Importing a module script failed/);
    await expect(view(page).getByRole('button', { name: 'Reload' })).toBeVisible();
  });

  test('[UC-SERVICE-BUILD] edge: maintainer blocker: dragging a box that sits on a platform never removes its platform', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(named(page, 'payments-webhooks')).toBeVisible({ timeout: 30_000 });
    const plats = room(page).locator('.iso-p');
    const n0 = await plats.count();
    expect(n0, 'the scene stands its sides on platforms').toBeGreaterThan(0);
    // a box that is not the service stands on a platform; drag it across open ground
    const box = room(page).locator('.iso-n:not([data-name^="payments-webhooks"])').first();
    const r = (await box.locator('use').boundingBox())!;
    await page.mouse.move(r.x + r.width / 2, r.y + r.height * 0.7); await page.mouse.down();
    for (const [dx, dy] of [[40, 60], [120, 140], [200, 220]]) {
      await page.mouse.move(r.x + r.width / 2 + dx, r.y + r.height * 0.7 + dy, { steps: 4 });
      await expect(plats, 'every platform stays drawn for the whole drag').toHaveCount(n0);
    }
    await page.mouse.up();
    await expect(plats, 'and after the drop').toHaveCount(n0);
  });
});
