// Cold test round 5, lane D (review, readiness and next step): each journey reproduces a finding the round reported, so
// it fails on the build before the fix. One readiness verdict from the worst finding, required fields and versions as
// findings, next steps apart from problems, sentences from the diff, why a gateway's team does not sign, and the service
// page's Uses with the strip's severity.
import { type Page } from '@playwright/test';
import { test, expect, open, view, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n[data-name^="${prefix}"]`).last();
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
// payments-webhooks: team payments (Alice), runs in test and prod; fee-calculator: team payments, depends on postgresql ^16.0.0
const SVC = 'payments-webhooks', FEE = 'fee-calculator';
const build = (svc: string) => `#/build/service/${svc}?env=test`;
const review = async (page: Page) => { await view(page).locator('[data-cf-review]').click(); const d = page.locator('[data-cf-drawer]'); await expect(d.locator('[data-cf-verdict]')).toBeVisible({ timeout: 20_000 }); return d; };
// fee-calculator's postgresql, with one setting changed
const editPg = async (page: Page) => {
  await open(page, build(FEE)); await expect(named(page, 'postgresql')).toBeVisible({ timeout: 30_000 });
  await named(page, 'postgresql').click();
  await view(page).locator('.cb-side select[name="p.class"]').selectOption('medium', { force: true });
};

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys plan in the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('[UC-SERVICE-BUILD] edge: r5 C19 r4 B2: a version the service does not accept is a warning in the review, never under a green tick', async ({ page }) => {
    await editPg(page);
    await view(page).locator('.cb-side select[name="p.version"]').selectOption('17', { force: true });
    let d = await review(page);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]')).toContainText(`which ${FEE} does not accept: it accepts postgresql ^16.0.0`);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]')).toContainText('pick 16');
    await expect(d.locator('[data-cf-verdict]'), 'the worst finding sets the verdict').toHaveAttribute('data-cf-verdict', 'warn');
    await expect(d.locator('[data-tri="OK"]'), 'no green tick beside a warning').toHaveCount(0);
    await d.locator('[data-cf-keep]').click();
    await view(page).locator('.cb-side select[name="p.version"]').selectOption('16', { force: true });
    d = await review(page);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]'), 'inside the range: no finding').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r5 C9 r4 C19: an edit of a published block reads as the change of each field, from the published value to the new one', async ({ page }) => {
    await editPg(page);
    const d = await review(page);
    // fee-calculator only depends on postgresql: the published file sets none of its values, so each value the form
    // writes reads from not set, as the YAML diff shows it
    await expect(d.locator('.cf-sents')).toContainText(/Changes (class of postgresql|postgresql: .*class) from not set to medium/);
    await expect(d, 'never the old wording').not.toContainText('again with its new values');
  });

  test('[UC-SERVICE-BUILD] edge: r5 C2: what only happens after publishing is the next step, never a warning with a fix', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = view(page).locator('[data-cb-addbackup]');
    if (await add.count()) await add.click();
    const d = await review(page);
    const next = d.locator('[data-cf-nextstep="PROVISIONING_NONCONFORMANT"]');
    await expect(next).toContainText(/After publishing, deliver \d+\.\d+\.\d+ to test and prod; then payments-webhooks uses postgresql/, { timeout: 20_000 });
    if (await add.count()) await expect(next).toContainText('backups start and restore becomes available');
    await expect(d.locator('[data-cf-check="PROVISIONING_NONCONFORMANT"]'), 'not a finding').toHaveCount(0);
    await expect(d, 'no fix before anything is published').not.toContainText('Fix: Deliver');
  });

  test('[UC-SERVICE-BUILD] edge: r5 C4 r4 C11: a route through another team\'s gateway says why that team does not sign', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('edge-gateway');
    await view(page).locator('[data-cb-palsvc="edge-gateway"]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 15_000 });
    const d = await review(page);
    await expect(d.locator('[data-cf-who]')).toContainText(/edge-gateway belongs to team .+, who do not need to sign: routes are owned by the service that calls the gateway\./);
  });

  test('[UC-SERVICE-BUILD] edge: r4 B3: a route with its required fields empty cannot be published and says which', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'http-route');
    await expect(view(page).locator('[data-cf-review]'), 'Review and publish is closed while a required field is empty').toBeDisabled();
    await expect(view(page).locator('[data-cf-blocked]')).toContainText(/needs its .*host/);
  });

  test('[UC-SERVICE-BUILD] edge: r5 C6: a dependency on Uses reads with the severity the Dependencies fit tile reads', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    const tile = view(page).locator('.strip4 .s4').nth(2);
    await expect(tile).toContainText('Dependencies fit', { timeout: 20_000 });
    const tone = /s4-(ok|warn|err|unknown)/.exec((await tile.getAttribute('class')) ?? '')?.[1];
    test.skip(tone !== 'warn' && tone !== 'err', 'no dependency finding in this demo build');
    const row = view(page).locator('#svc-infra li', { has: page.locator('a', { hasText: /^payments-worker$/ }) });
    await expect(row.locator('.stw')).toContainText(tone === 'warn' ? 'Warning' : 'Problem');
    await expect(row.locator('.stw')).not.toContainText(tone === 'warn' ? 'Problem' : 'Warning');
  });
});
