// What a publish leaves behind (cold test 2, B1 B2 B3 C3 C6; cold test 3, B1 B2 M7 M13): a database published from the
// builder reaches every section of the service page (Data, Uses and Where it runs, as the promoter carries the version up
// the Stages), the Audit log and Changes, and this browser keeps it across a reload; a Stage where a person approves every
// change holds it there for that person's decision; the next review starts from the version just published, shows a diff and draws the database once.
// A service created from a golden path is found by search the moment it is published, marked not delivered yet, and lands
// in its owner team's domain on Home.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, api, LIVE, publishes, pickOwner, acceptGates } from './lib';

const SVC = 'payments-webhooks';
const named = (page: Page, prefix: string) => view(page).locator(`.cb-room .iso-n[data-name^="${prefix}"]`);
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
// add an offering from the Add list, review and publish it; answers the version the review said it goes to
async function publishOffering(page: Page, offering: string) {
  await view(page).locator('[data-cb-pq]').fill(offering);
  await view(page).locator(`[data-cb-pal="off:${offering}"]`).click();
  await view(page).locator('[data-cb-pq]').fill('');
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
  const text = await d.locator('[data-cf-version]').innerText();
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
  const m = / ([\d.]+) follows ([\d.]+),/.exec(text); // M8: '<svc> <to> follows <from>, the newest published'
  return m ? [m[2], m[1]] : [];
}

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && /"kind":"canvas"/.test(localStorage.getItem(k) ?? '')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] happy: a database published from the builder reaches Data, Uses, the header, the Audit log and Changes; the next review starts from it', async ({ page }) => {
    await open(page, `#/build/service/${SVC}?env=test`);
    await expect(named(page, SVC).last()).toBeVisible({ timeout: 30_000 });
    // C1: the picker lists the service's own environments and says what it scopes
    await expect(view(page).locator('[data-cb-envsel] option')).toHaveText(['test', 'prod']);
    // cold test 3 C2: the picker scopes what the drawing shows, and one sentence beside it says where a change lands
    await expect(view(page).locator('.cb-envp')).toContainText('Showing what runs in');
    await expect(view(page).locator('[data-cb-envwhy]')).toHaveText('A change you publish reaches test first, then prod, each once its gates pass.');
    await expect(view(page).locator('.cb-head h1')).not.toHaveText(/ in /);
    const [from, to] = await publishOffering(page, 'postgresql');
    expect(from && to, 'the review names the version it goes from and to').toBeTruthy();

    await go(page, `#/services/${SVC}`);
    const v = view(page);
    // published, not delivered: the claim no configuration names yet is listed as requested (d7bfd3bf90, d70cf9fb65)
    await expect(v.locator('[data-svc-claimed="postgresql"]'), 'Data lists the database').toBeVisible({ timeout: 15_000 });
    await expect(v.locator('#svc-infra'), 'Uses lists it too').toContainText('postgresql');
    // a person approves every change of payments-webhooks, so the version waits, and the page says so (cold test 3 B2)
    await expect(v.locator('.ph-verdict'), 'the header says the version is published, not delivered yet').toContainText(`${to} is published, not delivered yet`);
    // said once (cold test 11 m1): Where it runs adds no second copy
    await expect(v.getByText(`${to} is published, not delivered yet`), 'the page says it once').toHaveCount(1);
    await expect(v.locator('[data-st-decide], .ph .btn.primary').first(), 'and offers the decision that delivers it').toHaveText(/^Approve .+ into \S+$/);
    // cold test 15 (r14 M14): the header's Approve is a button that approves, never a link styled as one
    const hd = v.locator('.ph [data-svc-decide]');
    if (await hd.count()) await expect(hd).toHaveAttribute('data-act', /^(approve|accept):/);

    await go(page, `#/audit?q=${SVC}`);
    await expect(view(page), 'the Audit log holds the publish').toContainText(to, { timeout: 15_000 });
    await go(page, `#/services/${SVC}/changes`);
    await expect(view(page).locator('[data-live="landed"]'), 'Changes lists what just landed').toContainText(`${SVC} ${to}`, { timeout: 15_000 });

    // C3 and C6: the next change starts from the version just published, shows a diff, and the database is drawn once
    await go(page, `#/build/service/${SVC}?env=test`);
    await expect(named(page, 'postgresql'), 'one postgresql block').toHaveCount(1, { timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal="off:cache"]').click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-cf-version]'), 'the base is the version just published').toContainText(` follows ${to},`);
    await d.locator('summary', { hasText: 'Show the change (YAML)' }).click();
    await expect(d.locator('[data-cf-yaml="diff"]'), 'a diff against the published file').toContainText('+ ');
    await d.locator('[data-cf-whole]').check();
    await expect(d.locator('[data-cf-yaml="file"]'), 'the whole file one click away').toContainText('pactoVersion');
  });

  test('[UC-SERVICE-BUILD] happy: a published version moves through test then prod on its own, and every view of this browser keeps it after a reload (cold test 3 B1 B2 M7)', async ({ page }) => {
    const SVC = 'payments-router'; // test and prod both take everything on their own
    await open(page, `#/build/service/${SVC}?env=test`);
    await expect(named(page, SVC).last()).toBeVisible({ timeout: 30_000 });
    const [, to] = await publishOffering(page, 'cache');
    // M7: a plain success sentence; B1: the demo says where it keeps the change
    await expect(view(page).locator('[data-cf-result] .callout')).toContainText(`${SVC} ${to} is published.`);
    await expect(view(page).locator('[data-cf-kept]')).toHaveText('This demo keeps your changes in this browser.');
    await go(page, '#/delivery');
    // Moving now under the ladder map, or the map itself once it draws the change on its step
    await expect(view(page).locator('#dl-moving, #lm-host').filter({ hasText: `${SVC} ${to}` }).first(), 'Delivery shows it on its way').toBeVisible({ timeout: 20_000 });
    await go(page, `#/services/${SVC}`);
    for (const env of ['test', 'prod']) await expect(view(page).locator(`[data-rung="${env}"]`), `${env} runs it`).toContainText(`v${to}`, { timeout: 45_000 });
    // V07: the one versions list sits on the service's Overview
    await expect(view(page).locator('[data-ver="running"]'), 'the versions list reads it as what runs').toContainText(to);

    // B1: a reload starts a new engine; the browser replays the publish into it
    await page.reload();
    await settled(page);
    await expect(view(page).locator('[data-ver="running"], [data-ver="next"]').first(), 'the versions list after the reload').toContainText(to, { timeout: 30_000 });
    await expect(view(page).locator('[data-svc-box="cache"], #svc-infra').first(), 'the cache after the reload').toContainText('cache', { timeout: 30_000 });
    for (const env of ['test', 'prod']) await expect(view(page).locator(`[data-rung="${env}"]`), `${env} runs it after the reload`).toContainText(`v${to}`, { timeout: 45_000 });
    await go(page, `#/audit?q=${SVC}`);
    await expect(view(page), 'the Audit log holds the publish after the reload').toContainText(to, { timeout: 15_000 });
    await go(page, '#/delivery/published');
    await expect(view(page).locator('[aria-label="versions"]'), 'Published lists it').toContainText(`${SVC} ${to}`);
    await expect(view(page).locator('[aria-label="versions"]'), 'Published under your team lists none of Pacto\'s own').not.toContainText('pacto-operator');
  });

  test('[UC-SERVICE-BUILD] edge: where a person approves every change, the published version waits there with the reason, one decision away on the Stage page and Delivery (cold test 3 B2 M13)', async ({ page }) => {
    const S = 'payments-batch'; // its prod Stage asks a person for every change
    await open(page, `#/build/service/${S}?env=test`);
    await expect(named(page, S).last()).toBeVisible({ timeout: 30_000 });
    const [, to] = await publishOffering(page, 'cache');
    await go(page, `#/stages/${S}/prod`);
    await expect(view(page).locator('[data-st-waits]'), 'the Stage says it waits for a person').toContainText(`${to} waits here for a person`, { timeout: 45_000 });
    await expect(view(page).locator('.ops [data-op^="rollback|"].primary, [data-op-open="rollback"]'), 'Roll back is never the primary button, and lives once').toHaveCount(0);
    await view(page).locator('[data-st-decide]').click();
    // cold test 17 B1: a gate whose own value blocks is said first; the approval row still names who it waits for
    await expect(view(page), 'the decision says why it waits').toContainText('waits for a person from team payments', { timeout: 15_000 });
    await go(page, '#/delivery');
    const row = view(page).locator('#todo-rail .mq-i', { hasText: `${S} ${to} to prod` });
    await expect(row, 'To decide lists it').toBeVisible({ timeout: 15_000 });
    await row.locator('[data-mq-review]').click(); // the decision is made on its page (flow audit C2)
    await view(page).locator('.ph [data-act^="approve:"]').click();
    await acceptGates(dialog(page));
    await dialog(page).locator('.btn.primary').click();
    const s = page.locator('#pacto-signin');
    if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
    await go(page, `#/services/${S}`);
    await expect(view(page).locator('[data-rung="prod"]'), 'one approval delivers it').toContainText(`v${to}`, { timeout: 60_000 });
    // the approval survives a reload: the replay finds the promote the replayed publish held, and delivers it again
    await page.reload();
    await settled(page);
    await expect(view(page).locator('[data-rung="prod"]'), 'prod runs it after the reload').toContainText(`v${to}`, { timeout: 60_000 });
    await go(page, '#/delivery');
    await expect(view(page).locator('#todo-rail .mq-i', { hasText: `${S} ${to} to prod` }), 'nothing waits for a decision already made').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: a service created from a golden path is found by search as soon as it is published, marked not delivered yet, in its team\'s domain', async ({ page }) => {
    const name = 'payments-notifier-e2e';
    // Home's payments group, by the map Home draws
    const payments = async () => ((await api(page, 'GET', '/api/fleet/map?groupBy=domain')).body.groups as { key: string; services: number }[]).find((g) => g.key === 'payments')?.services ?? 0;
    await open(page, '#/');
    const before = await payments();
    // Start from it is Build a service with the golden path picked (D2)
    await open(page, '#/build/service?gp=http-service');
    const side = view(page).locator('.cb-side');
    await expect(side.locator('[name="svc.name"]')).toBeVisible({ timeout: 30_000 });
    await side.locator('[name="svc.name"]').fill(name); await side.locator('[name="svc.name"]').press('Tab');
    await pickOwner(side);
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill(name);
    const hit = page.locator(`#search [role=option][data-h="#/services/${name}"]`);
    await expect(hit, 'search finds it').toBeVisible({ timeout: 10_000 });
    await expect(hit, 'marked as no target reporting it yet (cold test 14 C10)').toContainText('no target reports where it runs yet');
    await expect.poll(payments, { message: 'Home counts it with team payments\' services' }).toBe(before + 1);
  });
});
