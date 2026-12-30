// Cold test round 5, lane F: the regressions of the shared action rules. Each test reproduces a finding as a person met
// it, so it fails on the build the testers used (bace7c09d) and passes once the shared rule holds.
import { type Page, type Locator } from '@playwright/test';
import { test, expect, open, view, settled, LIVE, publishes, pickOwner, inMore, signInAgain, acceptGates, blockAct } from './lib';

// disabled with its reason: the control is disabled and names, through aria-describedby, a visible sentence beside it
const disabledWithWhy = async (page: Page, ctl: Locator, why: RegExp) => {
  await expect(ctl).toBeDisabled();
  const id = await ctl.getAttribute('aria-describedby');
  expect(id, 'the disabled control points at its reason').toBeTruthy();
  const reason = page.locator(`[id="${id}"]`);
  await expect(reason).toBeVisible();
  await expect(reason).toHaveText(why);
};

// a service created from scratch and published, which nobody uses: its only version's retire is Remove service
const go = async (page: Page, hash: string) => { await page.evaluate((h) => { location.hash = h; }, hash); await settled(page); };
async function publishedService(page: Page, name: string) {
  await open(page, '#/build/service?env=test');
  await view(page).locator('[data-cb-start="scratch"]').click();
  await view(page).locator('[name="svc.name"]').fill(name); await view(page).locator('[name="svc.name"]').press('Tab');
  await pickOwner(view(page)); // U04: picked from the known teams
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  await go(page, `#/services/${name}`);
  await expect(view(page).locator('h1')).toHaveText(name);
}

async function undelivered(page: Page): Promise<Locator> {
  await open(page, '#/build/service/payments-webhooks?env=test');
  await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
  await view(page).locator('[data-cb-pq]').fill('postgresql');
  await view(page).locator('[data-cb-pal="off:postgresql"]').click();
  await view(page).locator('[data-cb-pq]').fill('');
  await view(page).locator('.cb-room .iso-n[data-name^="postgresql"]').last().click();
  const add = await blockAct(page, '[data-cb-addbackup]');
  test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
  await add.click();
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  await open(page, '#/services/payments-webhooks');
  await view(page).locator('[data-svc-box="postgresql"] a.t1').click({ timeout: 20_000 });
  const b = view(page).locator('[data-db-backups]');
  await expect(b).toBeVisible({ timeout: 20_000 });
  return b;
}

test.describe('cold test round 5, lane F', () => {
  test.skip(LIVE, 'these journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('r4 C18: with nothing changed, Undo, Try in a temporary environment and Review and publish are disabled and say why once', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    // one reason for the three, said once beside Review and publish
    await disabledWithWhy(page, view(page).locator('[data-cb-undo]'), /add or change something/i);
    await disabledWithWhy(page, view(page).locator('[data-cb-preview]'), /add or change something/i);
    await disabledWithWhy(page, view(page).locator('[data-cf-review]'), /add or change something/i);
  });

  test('r4 B6: on a database not delivered yet, Back up now and Restore are disabled and say why beside them', async ({ page }) => {
    const b = await undelivered(page);
    await disabledWithWhy(page, b.locator('[data-db-backup-now]'), /Deliver payments-webhooks \S+ to \w+ first: \w+ runs payments-webhooks \S+, which does not have \S+ yet\./);
    await disabledWithWhy(page, b.locator('[data-db-restore]'), /Deliver payments-webhooks \S+ to \w+ first: \w+ runs payments-webhooks \S+, which does not have \S+ yet\./);
  });

  test('r5 C13: Remove service words every code plainly, asks to confirm and then lands on Home', async ({ page }) => {
    const NAME = 'e2e-r5-remove-svc';
    await publishedService(page, NAME);
    await inMore(page, '[data-del^="retire"]');
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg.locator('h2')).toContainText('Remove service');
    await expect(dlg, 'nobody uses it').toContainText('Nothing uses it.', { timeout: 15_000 });
    // r4 M14: the step shown is the step highlighted: the check is done, the removal's review is the step that asks (cold test 10 C19)
    await expect(dlg.locator('.cf-steps [aria-current=step]')).toHaveText('Review and publish');
    await expect(dlg.locator('p, .callout').filter({ hasText: /NeedsPerson/ }), 'no raw code: each is worded from the catalog').toHaveCount(0);
    // a real Confirm step: nothing is removed until the person presses the review's Publish and signs in again
    await expect(dlg.locator('[data-cf-publish]')).toBeVisible();
    await publishes(page, dlg.locator('[data-cf-publish]'));
    // afterwards it ends on its result (cold test 11 C21), the consumer check still checked, and Continue lands on Home
    await expect(dlg.locator('.cf-steps [aria-current=step]')).toHaveText('Result', { timeout: 20_000 });
    await expect(dlg).toContainText(`Removed ${NAME}`);
    await expect(dlg, 'the consumer check never flips back to checking').toContainText('Nothing uses it.');
    await dlg.locator('[data-cf-next]').click();
    await expect.poll(() => page.evaluate(() => location.hash.split('?')[0]), { timeout: 20_000 }).toBe('#/');
    await expect(page.locator('#dlg-root .dlg')).toHaveCount(0);
  });

  test('r4 C14: a removed service offers no actions in search, even from its old page', async ({ page }) => {
    const NAME = 'e2e-r4-ghost-svc';
    await publishedService(page, NAME);
    await inMore(page, '[data-del^="retire"]');
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg, 'nobody uses it').toContainText('Nothing uses it.', { timeout: 15_000 });
    await dlg.locator('[data-cf-publish]:enabled').click({ timeout: 15_000 });
    await signInAgain(page);
    await expect(dlg.locator('[role=status]').filter({ hasText: `Removed ${NAME}` }), 'its Done step says it was removed').toBeVisible({ timeout: 20_000 });
    await page.keyboard.press('Escape');
    await go(page, `#/services/${NAME}`);
    await expect(view(page)).toContainText(`No service named ${NAME}`);
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially(NAME.slice(0, 10), { delay: 20 });
    await page.waitForTimeout(1000);
    await expect(page.locator('#sres [role=option]').filter({ hasText: NAME }), 'no Change, Deliver or Add a database for a service that is gone').toHaveCount(0);
  });
  // ── phase 2: counts, environment order and empty states (C6, C1, r4 M11) ──
  test('r5 C6: a gateway counts its callers the same in its list and its drawing, and its environments follow the platform order', async ({ page }) => {
    await open(page, '#/services/edge-gateway');
    const called = view(page).locator('h2', { hasText: 'Is called by' });
    await expect(called).toBeVisible({ timeout: 20_000 });
    const n = Number((await called.locator('.more').innerText()).trim());
    expect(n, 'routes through the gateway count as callers').toBeGreaterThan(0);
    await expect(view(page).locator('#live'), 'the drawing says the same number').toContainText(`${n} services call it`, { timeout: 20_000 });
    // the platform's ladders put dev and test first and prod last, whatever order the gateway's Stages were read in
    const envs = view(page).locator('.svc-lad [role=list] a').filter({ hasText: /^(dev|test|staging|prod)$/ });
    await expect(envs).toHaveText(['dev', 'test', 'staging', 'prod']);
    // one wording for a missing domain, in the header and in the drawing
    await expect(view(page).getByText(/no domain/i).first()).toBeVisible();
    await expect(view(page).getByText('domain unknown')).toHaveCount(0);
  });

  test('r5 C6: the Build card counts services and says what a ladder is; Dependencies fit uses the list\'s word', async ({ page }) => {
    await open(page, '#/build');
    // one figure, one place (2026-12-29): a door names what it opens; its page counts the services
    await expect(view(page).locator('[data-bk-count]')).toHaveCount(0);
    // a door says its one line from the task registry (pkg/tasks, W0c); the page it opens says what a ladder is
    await expect(view(page).locator('[data-bk-door="platform"]')).toContainText('Where services run and under which rules.');
    await view(page).locator('[data-bk-door="platform"]').click();
    await expect(view(page).locator('[data-bk-def]')).toContainText('is the order a change moves through them');
    await open(page, '#/services/payments-webhooks');
    const fit = view(page).locator('.strip4 .s4', { hasText: 'Dependencies fit' }).locator('.s4w');
    await expect(fit).toHaveText(/^(OK|Problem|Can't tell)$/, { timeout: 20_000 });
  });

  test('r5 C1: searching to restore a service with no database says why and offers Add data, never an unrelated command', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click();
    await page.locator('#sq').fill('restore payments-webhooks');
    const opt = page.locator('#sres [role=option]').filter({ hasText: 'Restore payments-webhooks' }).first();
    await expect(opt).toBeVisible({ timeout: 15_000 });
    await expect(page.locator('#sres')).not.toContainText('approve');
    await opt.click();
    await expect(page).toHaveURL(/#\/services\/payments-webhooks\?edit=1&find=database/);
  });

  test('r5 C1: a data page with nothing there says why in plain words and offers Add data', async ({ page }) => {
    // the one not-found page (W30) names what is missing, with search and a way back, and the step that creates it
    await open(page, '#/services/payments-webhooks/data/database');
    const e = view(page).locator('[data-notfound]');
    await expect(e).toContainText('No database named', { timeout: 20_000 });
    await expect(e).not.toContainText('configuration');
    await expect(view(page).locator('[data-notfound-add]').getByRole('link', { name: 'Add data' })).toHaveAttribute('href', '#/services/payments-webhooks?edit=1&find=database');
  });

  test('r4 M11: search never offers to change another team\'s service, and Escape only closes it', async ({ page }) => {
    await open(page, '#/services/edge-gateway');
    await expect(view(page).locator('h1')).toHaveText('edge-gateway', { timeout: 20_000 });
    await page.locator('#top-search').click();
    await page.locator('#sq').fill('edge-gateway');
    await expect(page.locator('#sres [role=option]').filter({ hasText: 'edge-gateway' }).first()).toBeVisible({ timeout: 15_000 });
    await page.waitForTimeout(800);
    await expect(page.locator('#sres [role=option]').filter({ hasText: /^(Change|Add a database to) edge-gateway|^Try in a temporary environment: edge-gateway/ }), 'bookings owns it').toHaveCount(0);
    await page.keyboard.press('Escape');
    await expect(page.locator('#sq')).toHaveCount(0);
    await expect(page, 'Escape opens no edit mode').not.toHaveURL(/edit=1/);
  });

  test('r4 C1: on a database not delivered yet, Deliver … first opens the decision for that version', async ({ page }) => {
    const b = await undelivered(page);
    const a = b.locator('[data-db-deliver]');
    const ver = (await a.textContent())!.match(/^Deliver (\S+) to/)![1];
    await expect(a, 'the decision of the version it names, never a Stage page that names an older one').toHaveAttribute('href', /^#\/delivery\/decisions\//, { timeout: 30_000 });
    await a.click();
    await expect(view(page).locator('h1')).toContainText(`payments-webhooks ${ver}`, { timeout: 20_000 });
  });

  test('r5 C10: the fresh sign-in on Publish is drawn inside the review drawer, says what it signs and is said before Publish', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(view(page).locator('.cb-room .iso-n[data-name^="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal^="off:cache"]').first().click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-cf-signs]'), 'said before Publish (r4 M5)').toHaveText(/asks you to sign in again/);
    await d.locator('[data-cf-publish]').click();
    const s = d.locator('#pacto-signin');
    await expect(s, 'inside the drawer that asked, never on top of it').toBeVisible();
    await expect(page.locator('#dlg-root #pacto-signin')).toHaveCount(0);
    await expect(s.locator('h2')).toHaveText('Sign in again to sign this revision');
    await expect(s.getByRole('button', { name: /^Sign in again/ }), 'the name the header shows').toHaveText(`Sign in again as ${(await page.locator('#user-btn span').textContent())!.trim()}`);
    await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // r4 M5: the publish is said once
    const said = (await view(page).locator('[data-cb-bar]').innerText()).match(/payments-webhooks \d+\.\d+\.\d+ (is )?published/g) ?? [];
    expect(said, 'Published is said once').toHaveLength(1);
  });

  test('r4 C1 + C2: the change just published leads To decide, its decision reads plainly, Approve updates it and it ends with its version', async ({ page }) => {
    test.setTimeout(180_000);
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
    // r4 C1: the change just published leads To decide; the older one waiting for the same service says a newer replaced it
    await expect.poll(async () => { await go(page, '#/delivery'); return view(page).locator('#todo-rail .mq-main').first().innerText(); }, { timeout: 60_000 }).toContain(`payments-webhooks ${ver} to test`);
    const more = view(page).locator('#todo-rail').getByRole('button', { name: /^Show all \d+$/ }).first();
    // the replaced one is a served decision like the others (todo.decide counts it): past the first three it sits under Show all
    if (await more.count()) await more.click();
    await expect(view(page).locator('#todo-rail .mq-i').filter({ hasText: 'payments-webhooks 1.8.0' }).locator('[data-newer]')).toHaveText(`Replaced by ${ver}, which ships its changes too: no separate approval needed`);
    await view(page).locator('#todo-rail .mq-main').first().click();
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to test`, { timeout: 20_000 });
    // r4 C2: a step still ahead is pending, never a green check, in plain words
    const fig = view(page).locator('figure.fig2').filter({ hasText: 'Where is it now?' });
    await expect(view(page).locator('.stn').filter({ hasText: 'prod' })).toHaveClass(/st-pending/);
    await expect(view(page).locator('.stn').filter({ hasText: 'prod' }).locator('.g')).not.toHaveText('✓');
    for (const jargon of ['pacto-operator-delivery', '(partial', 'read only part', 'then no consumer']) await expect(view(page)).not.toContainText(jargon);
    // r4 M6: the approve dialog's signing sentence stays in view beside the buttons at 1280x800
    await view(page).locator('.ph [data-act^="approve:"]').click();
    const foot = page.locator('#dlg-root .dlg-foot p:last-of-type');
    await expect(foot).toContainText('You have 10 seconds to undo');
    await expect(foot).toBeInViewport({ ratio: 1 });
    await acceptGates(page.locator('#dlg-root'));
    await page.locator('#dlg-root [data-confirm]').click();
    // r4 C2 and cold test 11 C1: the panel reads the Approve at once as on its way, never as done before the server stored it
    await expect(fig).not.toContainText('waits for your approval');
    await expect(fig).toContainText('your approval sends when the Undo window closes');
    // r4 M7 + C2: once done it keeps its version and hands over to prod, or says where it runs
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to test`);
    await expect(view(page).locator('figure.fig2')).toContainText(/Test is done; prod now needs (your|a person's) approval/, { timeout: 90_000 });
    await expect(view(page).locator('h1'), 'the address still names the test decision, never the prod one of the same name').toHaveText(`payments-webhooks ${ver} to test`);
    await expect(view(page).locator('.stn').filter({ hasText: 'test' }).locator('.g')).toHaveText('✓');
    await view(page).locator('[data-dec-next]').click();
    await expect(view(page).locator('h1')).toHaveText(`payments-webhooks ${ver} to prod`, { timeout: 20_000 });
  });

  test('r5 C12: a published service\'s interfaces are fields of its details panel, planned like any other change; its owner and domain have their one form on its page', async ({ page }) => {
    await open(page, '#/services/payments-webhooks?edit=1&env=test');
    const me = view(page).locator('.cb-room .iso-n[data-name="payments-webhooks"]').last();
    await expect(me).toBeVisible({ timeout: 30_000 });
    await me.click();
    const side = view(page).locator('.cb-side');
    await expect(side, 'no "no fields here"').not.toContainText('no fields here');
    await expect(side.locator('[data-schemaform]'), 'the shared form').toBeVisible();
    // R13-14 (RC64, 3d5e315e84) and R17-12 (RC101, 1a399f8ff4): owner, domain and summary of a published service are one form,
    // its page's Change owner; the panel draws none of them, says the owner and links there
    for (const f of ['svc.owner', 'svc.domain', 'svc.name']) await expect(side.locator(`[name="${f}"]`), `no ${f} field of its own`).toHaveCount(0);
    await expect(side.locator('[data-cb-owner]')).toContainText('Owned by team payments');
    await expect(side.locator('[data-cb-owner-home]')).toHaveAttribute('href', /#\/services\/payments-webhooks$/);
    const port = side.locator('[aria-label="Port"]').first();
    // #706 W3: a service's interfaces are optional, so they sit under More settings
    await side.locator('[data-sf-more] > summary').first().click();
    await expect(side.locator('[aria-label="Interface name"]').first()).toBeVisible();
    await port.fill('8081'); await port.press('Tab');
    await view(page).locator('[data-cb-back]').click();
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer] [data-cf-verdict="ok"], [data-cf-drawer] [data-cf-verdict="warn"]'), 'planned through the same review').toBeVisible({ timeout: 20_000 });
  });

  test('r5 C12: From scratch starts in its team\'s domain, its protocol reads in full, and Open <service> after publishing opens its page', async ({ page }) => {
    const name = `e2e-own-${Date.now().toString(36)}`;
    await open(page, '#/build/service?env=test');
    await view(page).locator('[data-cb-start="scratch"]').click();
    const side = view(page).locator('.cb-side');
    // Alice is on several teams, so no owner is picked for her (/api/me owner, 0a22349c59): the domain follows the team she picks
    await pickOwner(side);
    await expect(side.locator('[name="svc.domain"]'), 'the domain comes from the owning team').not.toHaveValue('');
    // the shared dropdown drawn for the select shows the protocol whole (it read "HT…")
    const proto = side.locator('select[aria-label="Protocol"] + .dd .dd-v').first();
    await expect(proto).toHaveText('HTTP');
    expect(await proto.evaluate((el) => el.scrollWidth - el.clientWidth), 'the protocol sizes to its text').toBeLessThanOrEqual(0);
    await side.locator('[name="svc.name"]').fill(name); await side.locator('[name="svc.name"]').press('Tab');
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cf-home]').click();
    await expect(page, 'its page, not the builder again').toHaveURL(new RegExp(`#/services/${name}$`));
  });

  test('r4 C15: Create a service and Build > A service open the same chooser, From scratch included', async ({ page }) => {
    await open(page, '#/?show=all');
    await view(page).locator('[data-createm]').click();
    await expect(page.getByRole('menuitem'), 'the Create menu is the three doors (cold test 8 minor 16, flow audit C2)').toHaveCount(3);
    await page.getByRole('menuitem', { name: /^A service/ }).click();
    await expect(page).toHaveURL(/#\/build\/service\?from=build$/);
    // R8-21: the plain door starts a new service before it offers to change one (75bf8db21f)
    await expect(view(page).locator('[data-cb-pickh]')).toHaveText('Start a new service');
    await expect(view(page).locator('[data-cb-start="scratch"]')).toBeVisible();
    await expect(view(page).locator('[data-cb-start="golden-path"]').first()).toBeVisible();
    await open(page, '#/build');
    await view(page).locator('[data-bk-door="service"]').click();
    await expect(page).toHaveURL(/#\/build\/service\?from=build$/);
    await expect(view(page).locator('[data-cb-start="scratch"]')).toBeVisible();
  });

  test('r4 C16: the service picker keeps a single partial match when focus leaves it', async ({ page }) => {
    await open(page, '#/build/service?env=test');
    const pick = view(page).locator('[data-cb-pick]');
    await pick.fill('chargebacks'); await pick.press('Tab');
    await expect(page).toHaveURL(/#\/services\/chargebacks-service\?edit=1/, { timeout: 15_000 });
    await expect(view(page).locator('h1')).toHaveText('Editing chargebacks-service');
  });

  test('r5 M13: the empty Build a service header says what to do first', async ({ page }) => {
    await open(page, '#/build/service?env=test');
    // cold test 16 C15: with nothing picked the start choices take the main area and say what to do first
    // R8-21: the New service door's first field starts a new service; changing one that runs comes after it
    await expect(view(page).locator('[data-cb-pickh]')).toHaveText('Start a new service');
    await expect(view(page).locator('.cb-app.cb-picking')).toContainText('Pick how it starts, or change a service that already runs, below.');
  });

  test('r5 M14: the editor has one title, one exit and one highlighted section from either door, and leaving with changes not published asks first', async ({ page }) => {
    await open(page, '#/build/service/payments-webhooks');
    await expect(page, 'Build opens the service page in Edit').toHaveURL(/#\/services\/payments-webhooks\?edit=1/);
    await expect(view(page).locator('h1')).toHaveText('Editing payments-webhooks');
    const env = await view(page).locator('[data-cb-envsel]').inputValue();
    await expect(view(page).locator('[data-cb-done]')).toHaveCount(1);
    await expect(page.locator('.side [data-route="home"]')).toHaveAttribute('aria-current', /.+/);
    await expect(page.locator('.side [data-route="build"]')).not.toHaveAttribute('aria-current', /.+/);
    await open(page, '#/services/payments-webhooks?edit=1');
    await expect(view(page).locator('h1')).toHaveText('Editing payments-webhooks');
    await expect(view(page).locator('[data-cb-envsel]'), 'the same environment from both doors').toHaveValue(env);
    await expect(view(page).locator('.cb-room .iso-n[data-name="payments-webhooks"]').last()).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('postgresql');
    await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await expect(view(page).locator('[data-cb-bar]')).not.toHaveAttribute('data-cb-bar', '0');
    await page.locator('.side a[href="#/delivery"]').click();
    await expect(page.locator('[data-leave-why]')).toContainText('not published');
    await page.locator('[data-leave-stay]').click();
    await expect(page).toHaveURL(/#\/services\/payments-webhooks\?edit=1/);
    await page.locator('.side a[href="#/delivery"]').click();
    await page.locator('[data-leave-go]').click();
    await expect(page).toHaveURL(/#\/delivery/);
  });

  // ── phase 5: service and data pages, restore and the remaining minors ──

  test('r4 C12: a data box says where it stands, what the app receives and what is attached, and its attachment never shows under Uses', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    const what = view(page).locator('.db-what');
    await expect(what).not.toContainText('claimed');
    await expect(what.locator('[data-db-status], [data-db-status-none]').first()).toContainText(/receives its connection details|whether it is ready/);
    await expect(what.locator('[data-db-attached]')).toHaveText('Attached to it: nightly (backup).');
    await open(page, '#/services/subscriptions');
    await expect(view(page).locator('[data-svc-box="database"]')).toContainText('with nightly', { timeout: 20_000 });
    await expect(view(page).locator('#svc-infra a[href="#/offerings/backup"]'), 'the backup sits on its database, never under Uses').toHaveCount(0);
  });

  test('r5 M5: the Restore dialog shows the backup list for A backup and the point in time only for A point in time', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    await view(page).locator('[data-db-restore]').click();
    const d = page.locator('[role=dialog]');
    await expect(d.locator('select[data-opf=snap] option').first()).not.toHaveText(/reading/, { timeout: 15_000 });
    await expect(d.locator('input[data-opf=pitr]'), 'A backup hides the point in time').toHaveCount(0);
    await d.locator('input[data-opf=from][value=pitr]').check();
    await expect(d.locator('input[data-opf=pitr]')).toBeVisible();
    await expect(d.locator('select[data-opf=snap]'), 'a point in time hides the backup list').toHaveCount(0);
  });

  test('r5 M4: each environment card has one link, the drawing\'s caption is plain words and Change is a button like More and Code', async ({ page }) => {
    await open(page, '#/services/payments-webhooks');
    const rungs = view(page).locator('.svc-lad [data-rung]');
    await expect(rungs.first()).toBeVisible({ timeout: 20_000 });
    for (const r of await rungs.all()) {
      const env = (await r.getAttribute('data-rung'))!;
      await expect(r.locator('a, button').filter({ hasText: new RegExp(`^(Environment )?${env}$`) }), `${env}: one link`).toHaveCount(1);
    }
    await expect(view(page).locator('.iso-note').first()).not.toContainText(/models? on|platforms?/, { timeout: 20_000 });
    for (const a of ['[data-svc-change]', '.ph-more > button', '[data-code]']) await expect(view(page).locator(`.ph-actions ${a}`).first()).toHaveJSProperty('tagName', 'BUTTON');
  });

  test('r5 M8: the Code view ends its first line once, names the service\'s owner and the blocks it uses, and says what the agent line is', async ({ page }) => {
    await open(page, '#/services/subscriptions?edit=1');
    await view(page).locator('.cb-room .iso-n[data-name="subscriptions"]').last().click({ timeout: 30_000 });
    await view(page).locator('.cb-blkacts [data-code]').click();
    const d = page.locator('[role=dialog]');
    await expect(d.locator('.codeview')).toContainText('owner:');
    await expect(d.locator('.codeview')).toContainText('uses:');
    await expect(d).not.toContainText('..');
    await expect(d).not.toContainText('Git');
    await expect(d.locator('.agentline')).toContainText('An AI agent connected to Pacto makes the same change with its tool');
  });

  test('r4 M1: Home\'s data sources tally says what the sources that did not answer leave out', async ({ page }) => {
    await open(page, '#/');
    const t = view(page).locator('[data-src-tally]');
    await expect(t).toBeVisible({ timeout: 20_000 });
    // one figure, one place (2026-12-29): the header links to Data sources, which names what they leave out and how many
    await expect(t).toHaveText('Some data sources did not answer');
    await expect(t).toHaveAttribute('href', '#/sources');
  });

  test('r4 M8: a request that is creating says what it waits for, sets no placeholder in code font and keeps its Revision row on a reload', async ({ page }) => {
    await open(page, '#/offerings/requests/subscriptions.postgresql');
    const ph = view(page).locator('.ph-verdict');
    await expect(ph).toBeVisible({ timeout: 20_000 });
    if (/^Creating/.test(await ph.innerText())) await expect(ph).not.toHaveText('Creating: Pacto shows Ready once the provider reports it.');
    for (const k of ['[data-rq-name]', '[data-rq-secret]']) {
      const el = view(page).locator(k).first();
      if (/^unknown/.test(await el.innerText())) await expect(el).not.toHaveClass(/\bmono\b/);
    }
    await expect(view(page).locator('.rq-facts'), 'the Revision row with no ?ref, as after a reload').toContainText(/version \S+ of subscriptions' contract/, { timeout: 20_000 });
  });

  test('r4 M9 and M18: the More menu opens at once with its items, and Is called by keeps one gap under its heading', async ({ page }) => {
    await open(page, '#/services/payments-webhooks');
    const t0 = Date.now();
    await view(page).locator('.ph-more > button').click();
    await expect(page.locator('.ovm-i:visible').first()).toBeVisible();
    expect(Date.now() - t0, 'More opens within a second').toBeLessThan(1000);
    await page.keyboard.press('Escape');
    const gap = await view(page).locator('#s-by-h').evaluate((h) => (h.nextElementSibling as HTMLElement).getBoundingClientRect().top - h.getBoundingClientRect().bottom);
    expect(gap, 'one gap between the heading and its first line').toBeLessThanOrEqual(20);
    await expect(view(page).locator('.svc-by a[href="#svc-map"]'), 'the callers and the drawing link never share a line').toHaveCount(0);
  });
});
