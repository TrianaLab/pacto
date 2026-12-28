import { test, expect, type Page } from '@playwright/test';
import { appReady, loaded } from './page';

// R8-06 (RC46) regression journey on the WASM demo: the one draft store. An unfinished new service is offered back when a
// golden path's Start from it opens the builder (never replaced silently); a builder draft of a published service is
// listed on that service's page after leaving the builder; and another fleet (the scale demo) never shows it.
const rec = (name: string, value: Record<string, unknown>, rev = '') => JSON.stringify({ kind: 'canvas', name, target: { kind: 'service', name: value.scope }, rev, base: null, value, asked: null, at: Date.now(), fleet: '' });
async function seed(page: Page) {
  await page.evaluate(([a, b]) => {
    localStorage.setItem('pacto.draft:canvas:cv-r806-new', a);
    localStorage.setItem('pacto.draft:canvas:cv-r806-pw', b);
  }, [
    rec('cv-r806-new', { id: 'cv-r806-new', env: 'test', scope: 'refund-api', nodes: [{ id: 'n1', kind: 'service', name: 'refund-api', start: { k: 'scratch' } }], edges: [] }),
    rec('cv-r806-pw', { id: 'cv-r806-pw', env: 'test', scope: 'payments-webhooks', nodes: [{ id: 'stage:payments-webhooks', kind: 'service', name: 'payments-webhooks', pub: true }, { id: 'n2', kind: 'offering', name: 'redis', offering: 'redis' }], edges: [{ id: 'e1', kind: 'claim', from: 'stage:payments-webhooks', to: 'n2' }] }, 'payments-webhooks@1.8.0'),
  ]);
}

test('a draft is offered back, shown on its object and never replayed onto another fleet (R8-06)', async ({ page }) => {
  test.setTimeout(120_000);
  await appReady(page, '/index.html?live=0#/');
  await seed(page);
  // Start from it, with an unfinished new service in this browser: it is offered back, and nothing starts on its own
  await page.evaluate(() => { location.hash = '#/build/service?gp=http-service'; });
  await loaded(page);
  await expect(page.locator('[data-cb-offerback="http-service"]')).toBeVisible();
  await expect(page.locator('[data-cb-resume="refund-api"]')).toBeVisible();
  // Build lists the new service's draft too
  await page.evaluate(() => { location.hash = '#/build'; });
  await loaded(page);
  await expect(page.locator('[data-draft-local*=\'"cv-r806-new"\']')).toContainText('refund-api');
  // the service page lists its builder draft, with Continue back into the builder
  await page.evaluate(() => { location.hash = '#/services/payments-webhooks'; });
  await loaded(page);
  const row = page.locator('[data-draft-local*=\'"cv-r806-pw"\']');
  await expect(row).toContainText('Your changes to payments-webhooks, not sent yet');
  await expect(row.locator('[data-draft-continue]')).toHaveAttribute('href', '#/services/payments-webhooks?edit=1');
  // the scale fleet never reads this fleet's drafts
  await appReady(page, '/index.html?live=0&scale=1000#/services/payments-webhooks');
  await expect(page.locator('[data-draft-local]')).toHaveCount(0);
});

// R16-07 (RC46) regression journey: a platform map change sent for review leaves this browser's unsent drafts. The service
// builder never rebuilds it as a diff of the published map against the sent change (its inverse, offered for publish with
// "found no problem"), and Build never lists it as not sent beside its own proposal.
test('a sent platform map change is never offered back, inverted, by a service builder (R16-07)', async ({ page }) => {
  test.setTimeout(180_000);
  await appReady(page, '/index.html?live=0#/build/path');
  await page.getByRole('button', { name: /^main 27 services/ }).click();
  await page.locator('a[data-ld-ins]', { hasText: 'Add an environment between test and prod on main' }).click(); // the ladder card's +, not the map's
  await page.locator('input[data-envc-name]').fill('staging');
  await page.locator('button:visible', { hasText: /Use it here/ }).first().click();
  await page.locator('button:visible', { hasText: /^Add to draft$/ }).click();
  await page.locator('button:visible', { hasText: /Review and publish/ }).last().click();
  const send = page.locator('button:visible', { hasText: /^Send to team platform/ });
  await send.click();
  const signIn = page.locator('button:visible', { hasText: /Sign in (again )?as/ });
  // the send either lands or first asks the person to sign in again, then is sent
  await expect.poll(async () => (await signIn.count()) > 0 || (await send.count()) === 0).toBe(true);
  if (await signIn.count()) { await signIn.first().click(); await page.waitForTimeout(1_000); if (await send.count()) await send.click(); }
  await expect(send).toHaveCount(0);
  // the service builder: nothing of the map is offered, and no Review and publish counts it
  await page.evaluate(() => { location.hash = '#/services/payments-webhooks?edit=1'; });
  await loaded(page);
  await page.waitForTimeout(3_000); // the builder reads the platform map after its first draw
  await expect(page.locator('body')).not.toContainText('Ladder main: test → prod');
  await expect(page.locator('button:visible', { hasText: /Review and publish \(\d+\)/ })).toHaveCount(0);
  // Build: the sent map is no unsent draft
  await page.evaluate(() => { location.hash = '#/build'; });
  await loaded(page);
  await expect(page.locator('[data-draft-local]', { hasText: 'platform map' })).toHaveCount(0);
});

// R16-07 (RC46): Offerings > Request, a service picked by its name: the cache the door adds is kept as the draft the leave
// dialog says it is, and the service's builder opens it again after leaving
test('a door\'s change picked by a person is kept as the draft the leave dialog promises (R16-07)', async ({ page }) => {
  test.setTimeout(120_000);
  await appReady(page, '/index.html?live=0#/build/service?add=cache&from=offerings');
  await page.getByPlaceholder('Type its name').click();
  await page.keyboard.type('payments-worker');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/services\/payments-worker\?edit=1/);
  await expect(page.locator('main')).toContainText('payments-worker uses cache');
  await page.getByRole('navigation', { name: 'Dashboard' }).getByRole('link', { name: 'Home' }).click();
  await expect(page.getByText('they stay as a draft in this browser')).toBeVisible();
  await page.getByRole('button', { name: 'Leave' }).click();
  await loaded(page);
  // kept in this browser's one draft store, so a new load of the page (nothing held in memory) opens it again
  expect(await page.evaluate(() => Object.keys(localStorage).some((k) => k.startsWith('pacto.draft:') && k.includes('payments-worker'))), 'the draft is stored').toBe(true);
  await appReady(page, '/index.html?live=0#/services/payments-worker?edit=1');
  await expect(page.locator('main')).toContainText('payments-worker uses cache');
});
