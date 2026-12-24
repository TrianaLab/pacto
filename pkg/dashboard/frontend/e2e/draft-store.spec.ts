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
  await expect(page.locator('[data-draft-local="canvas:cv-r806-new"]')).toContainText('refund-api');
  // the service page lists its builder draft, with Continue back into the builder
  await page.evaluate(() => { location.hash = '#/services/payments-webhooks'; });
  await loaded(page);
  const row = page.locator('[data-draft-local="canvas:cv-r806-pw"]');
  await expect(row).toContainText('Your changes to payments-webhooks, not sent yet');
  await expect(row.locator('[data-draft-continue]')).toHaveAttribute('href', '#/services/payments-webhooks?edit=1');
  // the scale fleet never reads this fleet's drafts
  await appReady(page, '/index.html?live=0&scale=1000#/services/payments-webhooks');
  await expect(page.locator('[data-draft-local]')).toHaveCount(0);
});
