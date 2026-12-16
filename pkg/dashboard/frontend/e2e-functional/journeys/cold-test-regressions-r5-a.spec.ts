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

  test('r5 B3: a temporary environment keeps its ID and end time across reloads and its link reopens it on its service', async ({ page, context }) => {
    test.setTimeout(240_000);
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await tryIt(page);
    // the status line names the environment and its end, written as every page writes a time: 24 hours, no AM or PM
    const said = async (p: Page) => {
      const st = view(p).locator('[data-cb-pv] .cb-pvst');
      await expect(st).toContainText(/preview-[a-z0-9]+/, { timeout: 30_000 });
      const t = (await st.textContent()) ?? '';
      return { env: t.match(/preview-[a-z0-9]+/)?.[0] ?? '', end: t.match(/ends ([^)]*)\)/)?.[1] ?? '' };
    };
    const first = await said(page);
    expect(first.end, 'the end in 24 hours').toMatch(/^\d{4}-\d\d-\d\d \d\d:\d\d$/);
    for (let i = 0; i < 2; i++) {
      await page.reload(); await settled(page); await ready(page);
      expect(await said(page), `reload ${i + 1}: the same environment and the same end`).toEqual(first);
    }
    // Delivery lists it with the same end, and its link names the service
    await page.evaluate(() => { location.hash = '#/delivery?focus=env:temporary'; }); await settled(page);
    const row = page.locator(`[data-tmp="${first.env}"]`);
    await expect(row).toHaveCount(1, { timeout: 30_000 });
    await expect(row, 'Delivery says the same end').toContainText(`expires ${first.end}`);
    const href = (await row.locator('[data-tmp-canvas]').getAttribute('href')) ?? '';
    expect(href).toContain(`/build/service/${SVC}?`);
    // the link in a new page reopens the same preview on its service
    const again = await context.newPage();
    await go(again, href);
    await expect(view(again).locator('h1').first()).toContainText(SVC, { timeout: 30_000 });
    expect(await said(again), 'the link reopens the same preview').toEqual(first);
    await expect(view(again).locator('[data-cb-pverr]'), 'never "ended or was discarded"').toHaveCount(0);
  });

  test('r5 C11, M6, r4 M19: the temporary environment says what it runs, how to read it and when the draft moved on', async ({ page }) => {
    test.setTimeout(180_000);
    await go(page, `${EDIT}&try=1`); await ready(page);
    const msg = view(page).locator('[data-cb-msg]');
    await expect(msg, 'the Try door says what to do first').toContainText('Add or change something');
    await addCache(page);
    // no route: said before it starts that it will have no address
    await expect(view(page).locator('[data-cb-noaddr]')).toContainText('no address');
    await expect(msg, 'the hint moved on with the change').not.toContainText('Add or change something');
    await tryIt(page);
    await expect(msg, 'ready, and the old hint is gone').toContainText('is ready');
    await expect(view(page).locator('[data-cb-pvruns]'), 'what it runs').toContainText('cache');
    await expect(view(page).locator('[data-cb-pv] .cli code').first()).toContainText(/pacto fleet entity environment preview-[a-z0-9]+/);
    await expect(view(page).locator('[data-cb-pvstale]'), 'it runs the draft').toHaveCount(0);
    // Undo takes the change out of the draft: the preview says it no longer runs what the drawing shows
    await view(page).locator('[data-cb-mode="draft"]').click();
    for (let i = 0; i < 3 && (await bar(page).getAttribute('data-cb-bar')) !== '0'; i++) await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    await expect(view(page).locator('[data-cb-pvstale]')).toContainText('none of these changes');
    // the change again plus another: Try again runs the draft as it is now and says so
    await addCache(page);
    await view(page).locator('[data-cb-pq]').fill('postgresql'); await view(page).locator('[data-cb-pal="off:postgresql"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    await expect(view(page).locator('[data-cb-pvupdate]')).toBeVisible({ timeout: 20_000 });
    await view(page).locator('[data-cb-pvupdate]').click();
    await expect(view(page).locator('[data-cb-pvsaid]')).toContainText('Updated: it now runs', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-pvruns]')).toContainText('postgresql');
    await expect(view(page).locator('[data-cb-pvstale]')).toHaveCount(0);
  });
});
