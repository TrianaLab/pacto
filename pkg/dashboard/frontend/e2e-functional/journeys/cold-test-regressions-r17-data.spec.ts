// Cold test round 17 (docs/superpowers/plans/2026-12-22-builder-cold-test-17.md), outside prerequisites, verification and
// data: each test walks what a tester hit and the step after it. Pinned without a browser as well: B2 in
// src/app/data/prereq.test.ts (Review cannot say no problem while a route, certificate or DNS finding is open).
import { test, expect, open, view, publishes, LIVE, type Page } from './lib';

const SVC = 'payments-webhooks';
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });

test.describe('cold test round 17: outside prerequisites, verification and data', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && /"kind":"canvas"/.test(localStorage.getItem(k) ?? '')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] edge: r17 B2 a route through a gateway that does not run and has no certificate for the address is a finding on Review, the approve dialog, the service page and its Uses row', async ({ page }) => {
    test.setTimeout(300_000);
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `#/build/service/${SVC}?env=test&through=edge-gateway`); await ready(page);
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="warn"]'), 'never "found no problem" with a finding open').toBeVisible({ timeout: 30_000 });
    await expect(d).not.toContainText('found no problem');
    // the certificate finding names each environment's own address, and the gateway finding names its team
    await expect(d).toContainText('TLS fails for payments-webhooks.prod.apps.example.io in prod');
    await expect(d).toContainText('TLS fails for payments-webhooks.test.apps.example.io in test');
    await expect(d).toContainText('no target reports it running there yet');
    await expect(d.locator('[data-cf-act="GatewayNotRunning"]'), 'M3: the finding\'s action is a button in Review too').toHaveText('Ask team bookings');
    // the next step: publish, then the service page reads the same findings
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await open(page, `#/services/${SVC}`);
    const needs = view(page).locator('[data-prereqs]');
    await expect(needs.locator('[data-code="GatewayCertMissing"]'), 'one finding per environment address').toHaveCount(2, { timeout: 30_000 });
    await expect(needs.locator('[data-code="GatewayNotRunning"]')).toHaveCount(1);
    await expect(needs.locator('[data-prereq-team$="bookings"]').first()).toHaveText('team bookings');
    // the Uses row says one combined status, never a green check over the findings
    const row = view(page).locator('li', { has: page.locator('a[href="#/services/edge-gateway"]') }).filter({ hasText: 'route configured' }).first();
    await expect(row).toContainText(/route configured, .*edge-gateway not running in test and prod yet, address does not answer/);
    // and the public address is not a live link while its gateway does not answer
    await expect(view(page).locator('[data-svc-addr] a[href^="https://payments-webhooks."]')).toHaveCount(0);
    await expect(view(page).locator('[data-svc-addr-env="prod"]')).toContainText('does not answer yet: no certificate of edge-gateway covers payments-webhooks.prod.apps.example.io');
    // the step after: the approve dialog into test lists the same findings, for test's own address
    await expect.poll(async () => { await open(page, '#/delivery'); return view(page).locator('#todo-rail .mq-main').allInnerTexts(); }, { timeout: 60_000 }).toContainEqual(expect.stringMatching(new RegExp(`${SVC} \\S+ to test`)));
    await view(page).locator('#todo-rail .mq-main', { hasText: new RegExp(`${SVC} \\S+ to test`) }).first().click();
    await view(page).locator('.ph [data-act^="approve:"]').click();
    const dlg = page.locator('#dlg-root');
    await expect(dlg.locator('[data-code="GatewayCertMissing"]'), 'the confirm dialog reads the same finding list').toContainText('payments-webhooks.test.apps.example.io', { timeout: 30_000 });
    await expect(dlg.locator('[data-code="GatewayNotRunning"]')).toBeVisible();
  });

  test('[UC-SERVICE-BUILD] edge: r17 C1 right after a certificate goes on the database, the panel says what changes for the app, and the to-do stays open on the service page', async ({ page }) => {
    test.setTimeout(300_000);
    await open(page, `#/build/service/${SVC}?env=test`); await ready(page);
    const pal = async (q: string) => { await view(page).locator('[data-cb-pq]').fill(q); await view(page).locator(`[data-cb-pal^="off:${q}"]`).first().click(); await view(page).locator('[data-cb-pq]').fill(''); };
    await pal('postgresql');
    await view(page).locator('.cb-room .iso-n[data-name="postgresql"]').last().click();
    await pal('certificate');
    const pick = view(page).locator('[data-cb-choice="postgresql"]');
    if (await pick.count()) await pick.click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(/attached to postgresql/, { timeout: 15_000 });
    // the panel that opens after attaching names the workload change, without reopening the connection
    const app = view(page).locator('[data-cb-appchanges]');
    await expect(app).toContainText('What changes for your app', { timeout: 20_000 });
    await expect(app).toContainText('Pacto delivers the certificate');
    await expect(app.locator('[data-code="WorkloadNeedsTls"]')).toContainText('POSTGRESQL_SSLROOTCERT');
    await expect(app.locator('[data-code="WorkloadNeedsTls"]')).toHaveAttribute('data-prereq-state', 'open');
    await expect(app.locator('[data-prereq-request="WorkloadNeedsTls"]'), 'the to-do is an action').toHaveText('Copy the workload change');
    // the step after: Review lists the same to-do
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer]')).toContainText('Pacto does not edit your workload', { timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: r17 M6 with a temporary environment running, the editor header keeps the picker whole and Code on one line at 1280', async ({ page }) => {
    test.setTimeout(240_000);
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, `#/services/${SVC}?edit=1`); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal^="off:cache"]').first().click();
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 30_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await expect(view(page).locator('[data-cb-envsel] option[data-cb-envsel-pv]')).toHaveCount(1, { timeout: 60_000 });
    // the picker (drawn as the shared dropdown) shows its chosen text whole: nothing in it is cut off
    const picker = view(page).locator('.cb-head .cb-envp');
    await expect(picker).toContainText('(temporary)', { timeout: 20_000 });
    expect(await picker.evaluate((p) => [...p.querySelectorAll('*')].filter((e) => getComputedStyle(e).display !== 'none' && e.scrollWidth > e.clientWidth + 1 && e.clientWidth > 0 && e.tagName !== 'SELECT').map((e) => e.className)), 'the picker names the whole id').toEqual([]);
    const [code, done] = await Promise.all([view(page).locator('.cb-head .code-btn').boundingBox(), view(page).locator('[data-cb-done]').boundingBox()]);
    expect(Math.abs(code!.height - done!.height), 'Code stays on one line').toBeLessThan(4);
    expect(Math.abs(code!.y - done!.y)).toBeLessThan(4);
  });
});
