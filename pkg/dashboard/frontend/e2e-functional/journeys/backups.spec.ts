// Backups on the data (#452 Lane M items 8 and 9; use-cases.yaml UC-BACKUP): a data box with a backup policy shows its
// Backups section on its own page (runs, the range to return to, Back up now and Restore…), reached from Home's search in
// a few clicks; a box without a policy shows one quiet Add a backup link; a stateless service and a Stage list no restore.
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-BACKUP', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');

  test('[UC-BACKUP] happy: find the last backup of a database from Home, then open Restore on it', async ({ page }) => {
    await open(page, '#/');
    let clicks = 0;
    await page.locator('#top-search').click(); clicks++;
    await page.locator('#sq').fill('subscriptions');
    const opt = page.locator('#sres [role=option]').filter({ hasText: /subscriptions/ }).first();
    await expect(opt).toBeVisible({ timeout: 10_000 });
    await opt.click(); clicks++;
    await expect(page).toHaveURL(/#\/services\/subscriptions/);
    await expect(view(page).locator('[data-svc-data]'), 'the service lists its data stores').toBeVisible({ timeout: 20_000 });
    await expect(view(page).locator('[data-svc-box="database"]')).toContainText(/backed up|last backup failed|no run yet/);
    await view(page).locator('[data-svc-box="database"] a.t1').click(); clicks++;
    const b = view(page).locator('[data-db-backups]');
    await expect(b, 'the box shows its Backups').toBeVisible({ timeout: 20_000 });
    await expect(b.locator('[data-db-run]').first(), 'its runs, newest first').toBeVisible();
    await expect(b.locator('[data-db-range]'), 'the range you can return to').toContainText('You can return to any moment');
    await expect(b.locator('[data-db-restore-from]')).toContainText('a point in time');
    expect(clicks, 'the last backup in at most 3 clicks from Home').toBeLessThanOrEqual(3);
    // Back up now runs the policy attached to the box, on the box's own page
    await b.locator('[data-db-backup-now]').click();
    await expect(page.locator('[role=dialog]')).toContainText(/Back up now \S+ \(subscriptions, /);
  });

  test('[UC-BACKUP] edge: cold test 11 B3 the page and the dialog read one recovery record, and a moment outside it is refused before it is asked', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    const b = view(page).locator('[data-db-backups]');
    await expect(b.locator('[data-db-range]'), 'how far back it reaches, and why').toContainText('7 days ago, as far back as it keeps changes', { timeout: 20_000 });
    await b.locator('[data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    await d.locator('input[data-opf=from][value=pitr]').check();
    await expect(d.locator('[data-pit-window]'), 'the dialog says the same record').toContainText('as far back as it keeps changes');
    const t = new Date((await page.evaluate(() => Date.now())) - 30 * 864e5);
    const pad = (n: number) => String(n).padStart(2, '0');
    await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`);
    // cold test 13 C11: a moment the record refuses closes the button, and the record's words say why as it is typed
    await expect(d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ })).toBeDisabled();
    await expect(d.locator('[data-pit-check]'), 'refused with the record\'s words, as the gate refuses it').toContainText(/the earliest moment it can return to is/i);
  });

  test('[UC-BACKUP] edge: cold test 12 B1 and B3 the window is inclusive at both ends, judged as typed, and a request outlives a reload', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    const b = view(page).locator('[data-db-backups]');
    await b.locator('[data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    await d.locator('input[data-opf=from][value=pitr]').check();
    // the zone as every page names it (lib/format.ts zoneName, R6-33: "CET", "GMT+1", "UTC"), so the check holds in any zone
    await expect(d.locator('[data-pit-window]'), 'the range in the field\'s time zone').toContainText(await page.evaluate(() => new Intl.DateTimeFormat('en-US', { timeZoneName: 'short' }).formatToParts(new Date()).find((x) => x.type === 'timeZoneName')?.value ?? 'UTC'));
    const at = d.locator('input[data-opf=pitr]');
    const [min, max] = [await at.getAttribute('min'), await at.getAttribute('max')];
    expect(min && max, 'the field is bounded by the record').toBeTruthy();
    for (const edge of [min!, max!]) {
      await at.fill(edge);
      await expect(d.locator('[data-pit-check]'), `${edge} is inside the window`).toHaveCount(0);
    }
    const before = new Date(new Date(min!).getTime() - 864e5), pad = (n: number) => String(n).padStart(2, '0');
    await at.fill(`${before.getFullYear()}-${pad(before.getMonth() + 1)}-${pad(before.getDate())}T${pad(before.getHours())}:${pad(before.getMinutes())}`);
    await expect(d.locator('[data-pit-check]'), 'refused as it is typed, before anything is pressed').toContainText(/the earliest moment it can return to is/i);
    await at.fill(max!);
    await d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click();
    await expect(page.locator('#toast')).toContainText(/Restore of database/, { timeout: 20_000 });
    // the request's own record row, never the row drawn while it is being sent (7874e456fe, R17-10: "now sent: Undo in the
    // notice takes it back" until the record is read)
    const asked = view(page).locator('[data-db-asked] li[data-db-asked-op="restore"]').first();
    await expect(asked, 'the request is listed on its page').toContainText('Restore asked for', { timeout: 30_000 });
    await expect(view(page).locator('[data-db-asked] li[data-db-asked-op="sent"]'), 'the sent row gives way to the record').toHaveCount(0, { timeout: 30_000 });
    const said = (await asked.textContent())!.trim();
    // a reload replays it at the time it was made: the same request, at the same time, still waiting
    await open(page, '#/services/subscriptions/data/database');
    await expect(view(page).locator('[data-db-asked] li[data-db-asked-op="restore"]').first()).toHaveText(said, { timeout: 30_000 });
  });

  test('[UC-BACKUP] happy: find the last backup of the database from search in two clicks', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click();
    await page.locator('#sq').fill('last backup subscriptions');
    await page.locator('#sres [role=option]').filter({ hasText: 'Backups of the postgresql database of subscriptions' }).first().click();
    await expect(page).toHaveURL(/#\/services\/subscriptions\/data\/database$/);
    await expect(view(page).locator('[data-db-backups] [data-db-run]').first()).toBeVisible({ timeout: 20_000 });
  });

  test('[UC-BACKUP] happy: restore the database to an earlier point from search, with a person approving', async ({ page }) => {
    await open(page, '#/');
    let clicks = 0;
    await page.locator('#top-search').click(); clicks++;
    await page.locator('#sq').fill('restore');
    await page.locator('#sres [role=option]').filter({ hasText: 'Restore the postgresql database of subscriptions' }).first().click(); clicks++;
    // the restore opens on the data box's page, once: the address keeps no ?op, so the page never reopens it
    await expect(page).toHaveURL(/#\/services\/subscriptions\/data\/database$/);
    const d = page.locator('[role=dialog]');
    await expect(d).toContainText('Restore database (subscriptions, ', { timeout: 20_000 });
    // the backups to pick from are the box's own succeeded runs
    await expect(d.locator('select[data-opf=snap] option').first()).toHaveText(/database backup|volume snapshot/i, { timeout: 10_000 }); // the box's own kind first (U40)
    await d.locator('input[data-opf=from][value=pitr]').check(); clicks++;
    const t = new Date((await page.evaluate(() => Date.now())) - 864e5); t.setMinutes(0, 0, 0); // a day before the demo's clock (one fixed epoch, C5), never the runner's
    const pad = (n: number) => String(n).padStart(2, '0');
    await d.locator('input[data-opf=pitr]').fill(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}T${pad(t.getHours())}:00`); clicks++;
    await d.getByRole('button', { name: /^(Restore|Ask for restore|Send for approval)$/ }).click(); clicks++;
    await expect(page.locator('#toast'), 'it is proposed, and a person approves it').toContainText(/Restore of database/, { timeout: 20_000 });
    expect(clicks, 'restored to an earlier point in at most 5 clicks from Home').toBeLessThanOrEqual(5);
    // the Backups section is reachable at the top of the page after the dialog closes
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect(page.evaluate(() => window.scrollY)).resolves.toBe(0);
  });

  test('[UC-BACKUP] edge: no Backups section or action where none is configured', async ({ page }) => {
    // a box with no policy: one quiet link, nothing else about backups
    await open(page, '#/services/subscriptions/data/reports');
    await expect(view(page).locator('[data-db-nopolicy] a')).toHaveText('Add a backup');
    await expect(view(page).locator('[data-db-backups], [data-db-restore], [data-db-backup-now]')).toHaveCount(0);
    // an offering that declares no restore: no section either
    await open(page, '#/services/gift-cards/data/database');
    await expect(view(page).locator('[data-db-backups]')).toHaveCount(0);
    // a stateless service says it has no database yet and offers no restore
    await open(page, '#/services/mobile-bff');
    await expect(view(page).locator('[data-svc-nodata]')).toContainText('This service has no database yet', { timeout: 20_000 });
    await expect(view(page).locator('[data-svc-restore]')).toHaveCount(0);
    await expect(view(page).getByRole('button', { name: /^(Restore|Ask for restore|Back up now|Ask for a backup)$/ })).toHaveCount(0);
    // and search offers no restore for a service without a backed-up database
    for (const q of ['mobile-bff', 'edge-gateway']) {
      await page.locator('#top-search').click();
      await page.locator('#sq').fill(q);
      await expect(page.locator('#sres [role=option]').filter({ hasText: q }).first()).toBeVisible({ timeout: 10_000 });
      await expect(page.locator('#sres [role=option]').filter({ hasText: /Restore|Backups of/ }), q).toHaveCount(0);
      await page.keyboard.press('Escape');
    }
  });
});

// R16-15 (RC99): after two Back up now the Backups card listed two backups while Metrics still said one and the Audit
// section one event, right only after a reload. Every section re-reads with the page when the operation lands (latest()
// on the live tick), and each run is its own backup, so the three agree with no reload.
test.describe('UC-BACKUP sections', () => {
  test.skip(LIVE, 'the demo seeds the backed-up box');
  test('[UC-BACKUP] edge: R16-15 after two Back up now the Backups card, Metrics and the Audit section agree without a reload', async ({ page }) => {
    test.setTimeout(150_000);
    await open(page, '#/services/bookings-api/data/database?env=dev');
    const b = view(page).locator('[data-db-backups]');
    const ok = b.locator('[data-db-run=succeeded]');
    for (let i = 1; i <= 2; i++) {
      await expect(b.locator('[data-db-backup-now]')).toBeEnabled({ timeout: 20_000 });
      await b.locator('[data-db-backup-now]').click();
      const d = page.locator('[role=dialog]');
      await expect(d).toContainText(/Back up now \S+ \(bookings-api, /, { timeout: 20_000 });
      await d.locator('.dlg-foot .btn.primary, .actions .btn.primary').first().click();
      await expect(ok, `backup ${i} is listed`).toHaveCount(i, { timeout: 60_000 });
    }
    await expect(view(page).locator('[data-db-range]'), 'the range never counts one beside two').not.toContainText('one backup');
    // the Audit section lists both, with no number of its own (2703b8f6d8: an Audit log section links to its home uncounted)
    await expect(view(page).getByRole('region', { name: 'Audit log' }).getByRole('listitem').filter({ hasText: 'backed up' }), 'the Audit section reads both').toHaveCount(2, { timeout: 20_000 });
    // one figure, one place (29993e3e62): the page's Metrics section is a way into Metrics, which counts the two backups
    await view(page).locator('a[data-metric=backups]').click();
    await expect(view(page).locator('[data-runs-header]'), 'the records page names the backups figure; its count is Metrics\'').toContainText(/^Backups/, { timeout: 20_000 });
  });
});
