// Your own work stays and shows (cold test 1, root cause R2; use-cases.yaml UC-OWN-WORK): what you publish lands on the
// page at once with no banner to press, a new-service draft survives the page reading again and leaving the builder, a
// running preview reopens with its controls, the golden paths stay after a publish, and a reload of the browser demo keeps
// what you published in the tab. New data that arrives while you type in a field waits in the top bar and never covers
// the page.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE, publishes } from './lib';

const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/build/service/${SVC}?env=${ENV}`;
const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, name: string) => room(page).locator(`.iso-n[data-name="${name}"]`).last();
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
const bar = (page: Page) => page.locator('#upd-bar');
// the service's revisions, as the fleet lists them
const revs = (page: Page) => page.evaluate(async (svc) => {
  const r = await fetch(`/api/fleet/entities?kinds=revision&text=${svc}&limit=200`); const b = await r.json();
  return ((b.entities ?? []) as { label: string }[]).map((x) => x.label).filter((l) => l.startsWith(svc + ' ')).sort().join(',');
}, SVC);
// publish the builder's changes in one review
async function publish(page: Page) {
  await view(page).locator('[data-cf-review]').click();
  const d = page.locator('[data-cf-drawer]');
  await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
}
// the golden paths Start a new service counts
// (its count is the served fact, drawn once it answers: read it then, never the tab's name alone while it loads)
const goldenCount = async (page: Page) => { await go(page, '#/offerings?tab=start'); const tab = view(page).locator('.tabs a').nth(1); await expect(tab.locator('.c')).toHaveText(/\d/, { timeout: 20_000 }); return Number(((await tab.textContent()) ?? '').replace(/\D+/g, '')); };

test.describe('UC-OWN-WORK', () => {
  test.skip(LIVE, 'the journeys publish into the browser demo\'s tab');

  test('[UC-OWN-WORK] happy: your publish lands at once with no banner to press, and the golden paths stay', async ({ page }) => {
    await open(page, BUILD);
    const before = await goldenCount(page), had = await revs(page);
    expect(before, 'the demo has golden paths').toBeGreaterThan(0);
    await go(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'postgresql');
    await publish(page);
    await expect(bar(page), 'nothing waits behind a banner').toBeHidden();
    expect(await revs(page), 'the fleet the page reads holds the new revision at once').not.toBe(had);
    await go(page, `#/services/${SVC}`);
    await expect(bar(page)).toBeHidden();
    expect(await goldenCount(page), 'Start a new service keeps every golden path').toBe(before);
  });

  test('[UC-OWN-WORK] happy: a new-service draft survives the page reading again and leaving the builder; typing in it fires no shortcut', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="golden-path"]').first().click();
    const name = view(page).locator('[name="svc.name"]');
    // typed key by key: a single-key shortcut (a copies the Agent prompt) never fires from the field
    await name.fill(''); await name.pressSequentially('e2e-keep-a'); await name.press('Tab');
    await expect(view(page).locator('h1')).toHaveText('New service e2e-keep-a');
    await expect(page.locator('#toast')).not.toContainText('copied');
    // the page reads again (a live tick, a refresh after someone else's publish): the draft stays
    await page.evaluate(() => (window as unknown as { __liveTick: (c: boolean) => void }).__liveTick(true));
    await page.waitForTimeout(1500); await settled(page);
    await expect(view(page).locator('h1')).toHaveText('New service e2e-keep-a');
    await expect(named(page, 'e2e-keep-a')).toBeVisible();
    // leave and come back: Build a service offers to continue it, never reopens it by itself (U29)
    await go(page, '#/offerings');
    await go(page, `#/build/service?env=${ENV}`);
    await expect(view(page).locator('h1')).toHaveText('New service');
    await view(page).locator('[data-cb-resume="e2e-keep-a"]').click();
    await expect(view(page).locator('h1')).toHaveText('New service e2e-keep-a');
    // removing it ends it
    await named(page, 'e2e-keep-a').click();
    await view(page).locator('[data-cb-remove]').click();
    await go(page, '#/offerings');
    await go(page, `#/build/service?env=${ENV}`);
    await expect(view(page).locator('h1')).toHaveText('New service');
    await expect(view(page).locator('[data-cb-resume="e2e-keep-a"]')).toHaveCount(0);
  });

  test('[UC-OWN-WORK] happy: a running preview reopens with its status and controls after leaving the builder', async ({ page }) => {
    await open(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'postgresql');
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    const envName = (await pv.locator('b').textContent())!.replace(/^Temporary environment /, '');
    await go(page, `#/services/${SVC}`);
    await go(page, BUILD);
    await expect(view(page).locator('[data-cb-pv] b'), 'the same preview').toHaveText(`Temporary environment ${envName}`, { timeout: 20_000 });
    await expect(view(page).locator('[data-cb-extend]')).toBeVisible();
    // publish works again: its plans were kept, offered inside the one review
    await view(page).locator('[data-cf-review]').click();
    // the same change in both reads as one, the preview's run published (cold test 6, M11); a different one offers the choice
    await expect(page.locator('[data-cf-drawer] [data-cf-from], [data-cf-drawer] [data-cf-same]').first(), 'Publish works again: its plans were kept').toContainText(/What the temporary environment .+ runs|keeps running until you discard it/);
    await page.locator('[data-cf-drawer] [data-cf-keep]').click();
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded: nothing runs there now', { timeout: 20_000 });
    await go(page, `#/services/${SVC}`);
    await go(page, BUILD);
    await expect(view(page).locator('[data-cb-pv]'), 'a discarded preview does not come back').toHaveCount(0);
  });

  test('[UC-OWN-WORK] happy: a reload of the browser demo keeps what you published in the tab', async ({ page }) => {
    await open(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    const before = await revs(page);
    await pal(page, 'postgresql');
    await publish(page);
    await expect.poll(() => revs(page), { timeout: 20_000 }).not.toBe(before);
    const after = await revs(page);
    await page.reload(); await settled(page);
    await expect.poll(() => revs(page), { timeout: 30_000, message: 'the published revision is still there' }).toBe(after);
  });

  test('[UC-OWN-WORK] edge: new data that arrives while you type waits in the top bar, never over the page, and lands when you leave the field', async ({ page }) => {
    await open(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    // a field inside a live region (the drawing): what a re-read could change under the reader
    await page.evaluate(() => { const i = document.createElement('input'); i.id = 'e2e-field'; i.setAttribute('aria-label', 'e2e field'); document.querySelector('.cb-room')!.append(i); i.focus(); });
    await page.evaluate(() => window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { host: true } })));
    await expect(bar(page)).toBeVisible();
    await expect(bar(page)).toHaveText(/New data available\s*Refresh/);
    const b = (await bar(page).boundingBox())!, top = (await page.locator('header.topbar').boundingBox())!;
    expect(b.y >= top.y && b.y + b.height <= top.y + top.height, 'it sits in the top bar').toBe(true);
    await page.locator('#e2e-field').blur();
    await expect(bar(page), 'it lands once the reader leaves the field').toBeHidden();
    await page.evaluate(() => document.getElementById('e2e-field')?.remove());
  });
});
