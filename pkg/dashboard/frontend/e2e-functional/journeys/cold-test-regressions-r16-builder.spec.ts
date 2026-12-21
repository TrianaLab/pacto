// Cold test round 16 and unified audit round 1, the builder lane: a certificate's workload snippet has one tab per
// environment with its literal Secret (B1) and is an open to-do on Review (C1), every box steps down one level with a
// breadcrumb back (U28), Build leads with New service (C15), Build a service asks Which service? before resuming a draft
// (U29) and ?adopt= seeds a found workload with its proposed owner and calls (U10).
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/build/service/${SVC}?env=${ENV}`;
const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, n: string) => room(page).locator(`.iso-n:is([data-name="${n}"], [data-name="${n}-2"])`).last();
const ready = async (page: Page) => { await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 }); };
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys draw into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => { if (!sessionStorage.getItem('r16')) { localStorage.removeItem('pacto-canvas-draft'); sessionStorage.setItem('r16', '1'); } }); });

  test('[UC-SERVICE-BUILD] edge: r16 B1 C1 a certificate\'s workload snippet has a tab per environment with its literal Secret, and Review lists it as an open to-do', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    const pick = view(page).locator('[data-cb-choice="postgresql"]');
    if (await pick.count()) await pick.click();
    // the connection's panel: What the app receives
    await view(page).locator('[data-cb-back]').click();
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    const tls = view(page).locator('[data-cb-conn-tls]').first();
    await expect(tls).toBeVisible({ timeout: 20_000 });
    const tabs = tls.locator('[data-cb-tls-env]');
    await expect(tabs.first()).toBeVisible({ timeout: 20_000 });
    for (const t of await tabs.all()) {
      await t.click();
      const env = await t.getAttribute('data-cb-tls-env');
      const snip = (await tls.locator('[data-cb-tls-snippet]').innerText());
      expect(snip, `${env}: the literal Secret, never $(ENVIRONMENT)`).not.toContain('$(');
      expect(snip).toMatch(new RegExp(`secretName: \\S+-${env}-\\S*tls`));
    }
    // Review: the workload change is an open to-do naming both TLS variables, never "found no problem"
    await view(page).locator('[data-cf-review]').click();
    await expect(page.getByText(/Pacto does not edit your workload: until the workload of payments-webhooks mounts .* reads POSTGRESQL_SSLROOTCERT and POSTGRESQL_TLS_URI/), 'an open to-do, never found no problem').toBeVisible({ timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: U28 a box steps down to how it is made, and the page one level down leads back to the builder', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const step = view(page).locator('[data-cb-stepdown="1"]');
    await expect(step).toContainText('Level 1: service.');
    await expect(step).toContainText('One level down, the offering');
    await step.locator('[data-cb-stepdown-go]').click();
    await settled(page);
    await expect(view(page).locator('.crumb [data-bk-level="2"]')).toBeVisible({ timeout: 30_000 });
    // levels 3 to 5 are named where they are changed
    await expect(view(page).locator('[data-accounts]')).toContainText('Level 5, producer and scope', { timeout: 30_000 });
    const back = view(page).locator('.crumb a', { hasText: SVC });
    await expect(back).toBeVisible();
    await back.click(); await settled(page);
    await ready(page);
  });

  test('[UC-SERVICE-BUILD] edge: r16 C15 Build leads with New service and an empty builder shows the starts in the main area', async ({ page }) => {
    await open(page, '#/build');
    await expect(view(page).locator('[data-bk-new="service"]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-bk-howorg] [data-bk-levels-intro]')).toBeHidden();
    await view(page).locator('[data-bk-new="service"]').click(); await settled(page);
    await expect(view(page).locator('.cb-app.cb-picking .cb-side')).toContainText('Which service?', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-envsel]'), 'no environment to show before a service is picked').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: U29 Build a service asks which service and offers the unfinished new one to continue', async ({ page }) => {
    await open(page, '#/build/service');
    await view(page).locator('[data-cb-start="scratch"]').click();
    await expect(view(page).locator('[data-cb-paneltitle]')).toBeVisible({ timeout: 20_000 });
    const name = (await view(page).locator('[data-cb-paneltitle]').innerText()).split(/\s/)[0];
    await page.evaluate(() => { location.hash = '#/'; }); await settled(page);
    await page.evaluate(() => { location.hash = '#/build/service'; }); await settled(page);
    await expect(view(page).locator('.cb-side')).toContainText('Which service?', { timeout: 20_000 });
    await view(page).locator(`[data-cb-resume="${name}"]`).click();
    await expect(named(page, name)).toBeVisible({ timeout: 20_000 });
  });

  test('[UC-SERVICE-BUILD] edge: U10 ?adopt= describes a found workload with its proposed owner and the services it calls', async ({ page }) => {
    await open(page, `#/build/service?adopt=${encodeURIComponent('billing/deployment/legacy-billing')}&owner=payments&uses=${SVC}`);
    await expect(named(page, 'legacy-billing')).toBeVisible({ timeout: 30_000 });
    await expect(named(page, SVC)).toBeVisible();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`calling ${SVC} as Pacto saw it`);
    await expect(view(page).locator('[name="svc.owner"]')).toHaveValue('payments');
  });

  test('[UC-SERVICE-BUILD] edge: r16 M3 the drawing\'s caption is never cut off, and a hover card closes once the pointer leaves the drawing', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    const note = room(page).locator('.iso-note');
    if (await note.isVisible()) expect(await note.evaluate((e) => e.scrollWidth <= e.clientWidth + 1), 'the caption wraps, never ends in …').toBe(true);
    await named(page, SVC).hover();
    await expect(room(page).locator('.iso-tip')).toBeVisible();
    await view(page).locator('.cb-side').hover();
    await expect(room(page).locator('.iso-tip')).toBeHidden();
  });
});
