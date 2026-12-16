// Cold test round 5, lane A (the draft and the temporary environment): each test reproduces a blocker the testers hit,
// with live polling on as a person has it (open() turns it off, which hid both).
import { type Page } from '@playwright/test';
import { test, expect, view, settled, LIVE } from './lib';

const SVC = 'payments-webhooks';
const EDIT = `#/services/${SVC}?edit=1`;
// the door a person takes: the service page's Edit, no environment in the address, the page polling live
const go = async (page: Page, hash: string) => { await page.goto(`?n=${Math.random().toString(36).slice(2)}${hash}`); await settled(page); };
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
const bar = (page: Page) => view(page).locator('[data-cb-bar]');
const addCache = async (page: Page) => { await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill(''); };
// whether leaving the page now asks first (a beforeunload listener cancels the event)
const warns = (page: Page) => page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; });
// Try in a temporary environment, until it is ready
async function tryIt(page: Page) {
  await view(page).locator('[data-cb-preview]').click();
  const pv = view(page).locator('[data-cb-pv]');
  await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
  test.skip(!(await pv.count()), 'the host refused the preview');
  await expect(pv).toHaveAttribute('data-cb-pv', 'ready', { timeout: 60_000 });
}

test.describe('cold test round 5, lane A', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');

  test('r5 B1: reloading keeps the unpublished draft', async ({ page, context }) => {
    await go(page, EDIT); await ready(page);
    expect.soft(await warns(page), 'nothing to lose: leaving asks nothing').toBe(false);
    await addCache(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1');
    expect.soft(await warns(page), 'an unpublished change: leaving asks first').toBe(true);
    await page.reload(); await settled(page); await ready(page);
    await expect(bar(page), 'the draft came back after a reload').toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    // the testers' reload: the same address in a new tab (or the browser opened again), the publishes kept, the draft too
    await page.close();
    const again = await context.newPage();
    await go(again, EDIT); await ready(again);
    await expect(bar(again), 'the draft came back in a new tab').toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    await expect(view(again).locator(`[data-cb-conn="${SVC} uses cache"]`)).toHaveCount(1);
    // the environments read after the draft opened never swap it for another
    await again.waitForTimeout(6_000);
    await expect(bar(again)).toHaveAttribute('data-cb-bar', '1');
  });

  test('r4: starting a temporary environment adds nothing to Your changes', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1');
    await tryIt(page);
    // live ticks fold the preview's revision into the fleet: the draft is what the person made, no more and no less
    await page.waitForTimeout(6_000);
    await expect(bar(page), 'the draft still holds the one change').toHaveAttribute('data-cb-bar', '1');
    await expect(view(page).locator('[data-cf-review]'), 'and it can be published').toBeEnabled();
    // taken back out of the draft, the cache the preview runs never comes back into the drawing on its own
    await view(page).locator('[data-cb-mode="draft"]').click();
    for (let i = 0; i < 3 && (await bar(page).getAttribute('data-cb-bar')) !== '0'; i++) await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    expect(await warns(page), 'nothing left to publish: leaving asks nothing').toBe(false);
    await page.waitForTimeout(6_000);
    await expect(view(page).locator('.cb-room .iso-n[data-name="cache"]'), 'no block nobody added').toHaveCount(0);
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`), 'no connection nobody made').toHaveCount(0);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
  });

  test('r5 B2: a change only tried in a temporary environment is not the service\'s current state', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await tryIt(page);
    await view(page).locator('[data-cb-discard]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded', { timeout: 20_000 });
    await page.waitForTimeout(6_000);
    await expect(bar(page), 'the draft keeps the cache after the discard').toHaveAttribute('data-cb-bar', '1');
    await expect(view(page).locator('[data-cf-review]'), 'Review and publish stays enabled').toBeEnabled();
    // the service page: Uses lists what is published, never what was tried
    await page.evaluate((h) => { location.hash = h; }, `#/services/${SVC}`); await settled(page);
    await expect(view(page).locator('#svc-infra')).toBeVisible({ timeout: 20_000 });
    await page.waitForTimeout(4_000);
    await expect(view(page).locator('#svc-infra .rows a', { hasText: /^cache$/ }), 'Uses names no cache').toHaveCount(0);
    // edit mode offers the cache as a change again, and it publishes
    await page.evaluate((h) => { location.hash = h; }, EDIT); await settled(page); await ready(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    await expect(view(page).locator('[data-cf-review]')).toBeEnabled();
  });
});
