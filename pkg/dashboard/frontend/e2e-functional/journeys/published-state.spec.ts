// What a publish leaves behind (cold test 2, B1 B2 B3 C3 C6): a database published from the builder reaches every section
// of the service page (Data, Uses, the header and Where it runs, which say it is published and not delivered yet), the
// Audit log and Changes; the next review starts from the version just published, shows a diff and draws the database once.
// A service created from a golden path is found by search the moment it is published, marked not delivered yet, and lands
// in its owner team's domain on Home.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, api, LIVE } from './lib';

const SVC = 'payments-webhooks';
const named = (page: Page, prefix: string) => view(page).locator(`.cb-room .iso-n[data-name^="${prefix}"]`);
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
// add an offering from the Add list, review and publish it; answers the version the review said it goes to
async function publishOffering(page: Page, offering: string) {
  await view(page).locator('[data-cb-pq]').fill(offering);
  await view(page).locator(`[data-cb-pal="off:${offering}"]`).click();
  await view(page).locator('[data-cb-pq]').fill('');
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-tri="OK"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
  const text = await d.locator('[data-cf-version]').innerText();
  await d.locator('[data-cf-publish]').click();
  await expect(view(page).locator('[data-cf-result]')).toContainText('Published', { timeout: 30_000 });
  const m = / ([\d.]+) follows ([\d.]+),/.exec(text); // M8: '<svc> <to> follows <from>, the newest published'
  return m ? [m[2], m[1]] : [];
}

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('[UC-SERVICE-BUILD] happy: a database published from the builder reaches Data, Uses, the header, the Audit log and Changes; the next review starts from it', async ({ page }) => {
    await open(page, `#/build/service/${SVC}?env=test`);
    await expect(named(page, SVC).last()).toBeVisible({ timeout: 30_000 });
    // C1: the picker lists the service's own environments and says what it scopes
    await expect(view(page).locator('[data-cb-envsel] option')).toHaveText(['test', 'prod']);
    // cold test 3 C2: the picker scopes what the drawing shows, and one sentence beside it says where a change lands
    await expect(view(page).locator('.cb-envp')).toContainText('Show what runs in');
    await expect(view(page).locator('[data-cb-envwhy]')).toHaveText('A change you publish reaches test and prod.');
    await expect(view(page).locator('.cb-head h1')).not.toContainText(' in ');
    const [from, to] = await publishOffering(page, 'postgresql');
    expect(from && to, 'the review names the version it goes from and to').toBeTruthy();

    await go(page, `#/services/${SVC}`);
    const v = view(page);
    await expect(v.locator('[data-svc-box="postgresql"]'), 'Data lists the database').toBeVisible({ timeout: 15_000 });
    await expect(v.locator('#svc-infra'), 'Uses lists it too').toContainText('postgresql');
    await expect(v.locator('.ph-verdict'), 'the header says the version is published, not delivered yet').toContainText(`${to} is published, not delivered yet`);
    await expect(v.locator('[data-svc-undelivered]'), 'Where it runs says it too').toContainText(`${to} is published, not delivered yet`);
    await expect(v.locator('[data-svc-undelivered]'), 'beside what runs where').toContainText('test runs');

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
    await expect(d.locator('[data-tri="OK"]')).toBeVisible({ timeout: 20_000 });
    await expect(d.locator('[data-cf-version]'), 'the base is the version just published').toContainText(` follows ${to},`);
    await d.locator('summary', { hasText: 'Show the change (YAML)' }).click();
    await expect(d.locator('[data-cf-yaml="diff"]'), 'a diff against the published file').toContainText('+ ');
    await d.locator('[data-cf-whole]').check();
    await expect(d.locator('[data-cf-yaml="file"]'), 'the whole file one click away').toContainText('pactoVersion');
  });

  test('[UC-SERVICE-BUILD] edge: a service created from a golden path is found by search as soon as it is published, marked not delivered yet, in its team\'s domain', async ({ page }) => {
    const name = 'payments-notifier-e2e';
    // Home's payments group, by the map Home draws
    const payments = async () => ((await api(page, 'GET', '/api/fleet/map?groupBy=domain')).body.groups as { key: string; services: number }[]).find((g) => g.key === 'payments')?.services ?? 0;
    await open(page, '#/');
    const before = await payments();
    await open(page, '#/golden-paths/http-service/create');
    await view(page).getByLabel(/^Name/).first().fill(name);
    const owner = view(page).getByLabel(/^Owner/).first();
    if (await owner.count()) await owner.fill('payments');
    await view(page).locator('[data-gpub]').click();
    const s = page.locator('#pacto-signin');
    if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(page).toHaveURL(new RegExp(`#/services/${name}`), { timeout: 15_000 });
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill(name);
    const hit = page.locator(`#search [role=option][data-h="#/services/${name}"]`);
    await expect(hit, 'search finds it').toBeVisible({ timeout: 10_000 });
    await expect(hit, 'marked not delivered yet').toContainText('not delivered yet');
    await expect.poll(payments, { message: 'Home counts it with team payments\' services' }).toBe(before + 1);
  });
});
