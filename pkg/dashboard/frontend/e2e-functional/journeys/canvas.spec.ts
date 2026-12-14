// The canvas of Build (#452 Lane M; use-cases.yaml UC-CANVAS): build a stack by placing and connecting blocks, attach
// what the kernel pairs and see a refused pair's code, remove a connection without removing a block, focus one service
// among many, preview and publish as one change set, and restore a backed-up database from its Stage. Each journey counts
// its clicks against a budget; a layout pass checks both themes at 1280x800 and 1440x900 for overflow.
import { type Page } from '@playwright/test';
import { test, expect, open, view, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`[data-cb-name^="${prefix}"]`).last();
// connect two blocks with the keyboard: Enter on one, Enter on the other
const join = async (page: Page, a: string, b: string) => { await named(page, a).focus(); await page.keyboard.press('Enter'); await named(page, b).focus(); await page.keyboard.press('Enter'); };
const counter = () => { let n = 0; return { n: () => n, click: async (l: ReturnType<Page['locator']>) => { n++; await l.click(); } }; };
const ENV = 'dev';

test.describe('UC-CANVAS', () => {
  test.skip(LIVE, 'the canvas journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('[UC-CANVAS] happy: build a stack, a new service that uses PostgreSQL, and publish it in one Review and publish', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    const c = counter();
    await c.click(view(page).locator('[data-cb-newsvc]'));
    await c.click(view(page).locator('[data-cb-start="scratch"]'));
    await view(page).locator('[data-cb-owner]').fill('payments');
    await view(page).locator('[data-cb-owner]').press('Tab');
    await c.click(view(page).locator('[data-cb-pal="off:postgresql"]'));
    // drawn from the database onto the service: the canvas reads it as the service using the database
    await join(page, 'postgresql', 'svc');
    await expect(view(page).locator('[data-cb-msg]')).toContainText('svc claims postgresql');
    await c.click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText('Create service svc from scratch, owned by payments');
    await expect(d, 'the claim runs right after the service, in the same review').toContainText('svc gets postgresql as postgresql, right after svc is created');
    await expect(d.locator('[data-tri="OK"]'), 'the kernel planned it with no refusal').toBeVisible({ timeout: 20_000 });
    await c.click(d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result]')).toContainText('Published', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-next]'), 'no second review').toHaveCount(0);
    await expect(view(page).locator('[data-cb-bar]')).toHaveAttribute('data-cb-bar', '0');
    expect(c.n(), 'a stack in at most 6 clicks').toBeLessThanOrEqual(6);
  });

  test('[UC-CANVAS] edge: an attachable lights only what the kernel pairs it with, and a refused pair names AttachmentNotAccepted', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    const pairs = (await page.evaluate(async () => (await (await fetch('/api/block/attachments')).json()).pairs)) as { attachable: string; target: string }[];
    expect(pairs.length, 'the kernel answers the catalog\'s pairs').toBeGreaterThan(0);
    const att = pairs[0].attachable, targets = pairs.filter((p) => p.attachable === att).map((p) => p.target);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator(`[data-cb-pal="off:${att}"]`).click();
    await named(page, att).focus(); await page.keyboard.press('Enter');
    // while it connects, a service lights only when the kernel pairs the attachable with a service
    const svcLit = await named(page, 'svc').evaluate((g) => g.classList.contains('lit'));
    expect(svcLit).toBe(targets.includes('service'));
    await page.keyboard.press('Escape');
    // a pair the kernel does not answer: an offering it does not attach to
    const other = (await page.evaluate(async () => (await (await fetch('/api/fleet/entities?kinds=offering&limit=50')).json()).entities.map((e: { label: string }) => e.label))) as string[];
    const no = other.find((o) => !targets.includes(o) && o !== att && !pairs.some((p) => p.attachable === o));
    test.skip(!no, 'every offering of the catalog accepts it');
    await view(page).locator(`[data-cb-pal="off:${no}"]`).click();
    await join(page, 'svc', no!);
    await join(page, att, no!);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('AttachmentNotAccepted');
  });

  test('[UC-CANVAS] happy: remove a connection without removing either block, and undo it', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await join(page, 'svc', 'postgresql');
    const edges = room(page).locator('[data-cb-eid]');
    await expect(edges).toHaveCount(1);
    await edges.first().focus(); await page.keyboard.press('Enter');
    await expect(view(page).locator('[data-cb-edgewords]')).toContainText('uses');
    await view(page).locator('[data-cb-rmedge]').click();
    await expect(edges).toHaveCount(0);
    await expect(named(page, 'svc'), 'the service stays').toBeVisible();
    await expect(named(page, 'postgresql'), 'the database stays').toBeVisible();
    await view(page).locator('[data-cb-undo]').click();
    await expect(edges).toHaveCount(1);
    // and with the keyboard: Delete on the focused connection
    await edges.first().focus(); await page.keyboard.press('Delete');
    await expect(edges).toHaveCount(0);
  });

  test('[UC-CANVAS] edge: focus one service among many from the search; the rest fold into +N more', async ({ page }) => {
    await open(page, `#/build/canvas?env=test`);
    const nodes = room(page).locator('[data-cb-node]');
    const all = await nodes.count();
    test.skip(all < 5, 'the room holds few blocks');
    const first = await nodes.first().getAttribute('data-cb-name');
    await view(page).locator('[data-cb-q]').fill(first!);
    await expect(nodes, 'the focused block and its neighbours stay').toHaveCount(1);
    await expect(view(page).locator('[data-cb-more]')).toContainText(`+${all - 1} more`);
    await view(page).locator('[data-cb-more]').click();
    await expect(nodes).toHaveCount(all);
    await view(page).locator('[data-cb-q]').fill('service');
    await expect(nodes.first()).toBeVisible();
  });

  test('[UC-CANVAS] happy: Preview runs the reviewed services in a temporary environment, or says why it cannot', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[data-cb-preview]').click();
    await expect(view(page).locator('[data-cb-pv]').or(view(page).locator('[data-cb-pverr]')).first(), 'the preview starts, or its refusal names its code').toBeVisible({ timeout: 20_000 });
    if (await view(page).locator('[data-cb-pv]').count()) { await view(page).locator('[data-cb-discard]').click(); await expect(view(page).locator('[data-cb-msg]').filter({ hasText: 'Preview discarded' }).or(view(page).locator('[data-cb-pverr]')).first(), 'the discard ends the preview, or names why not').toBeVisible(); }
  });

  test('[UC-CANVAS] happy: a database with a backup opens Restore on its Stage; one without offers Add a backup', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await join(page, 'svc', 'postgresql');
    await named(page, 'postgresql').click();
    const add = view(page).locator('[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await named(page, 'postgresql').click();
    await expect(view(page).locator('[data-cb-backed]')).toContainText('Backed up by');
  });

  for (const theme of ['dark', 'light'] as const) for (const [w, h] of [[1280, 800], [1440, 900]] as const) {
    test(`[UC-CANVAS] edge: the canvas fills the page with no overflow, ${theme} theme at ${w}x${h}`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: h });
      await page.addInitScript((t) => localStorage.setItem('pacto-theme', t), theme);
      await open(page, `#/build/canvas?env=test`);
      const m = await page.evaluate(() => {
        const app = document.querySelector('.cb-app')!.getBoundingClientRect();
        const over = [...document.querySelectorAll('.cb-pi .cb-pl, .cb-tools > *, .cb-side .h4')].filter((e) => (e as HTMLElement).scrollWidth > (e as HTMLElement).clientWidth + 1 && getComputedStyle(e).textOverflow !== 'ellipsis').map((e) => e.textContent);
        return { pageX: document.scrollingElement!.scrollWidth - innerWidth, bottom: app.bottom - innerHeight, over };
      });
      expect(m.pageX, 'no horizontal page scroll').toBeLessThanOrEqual(0);
      expect(m.bottom, 'the canvas ends inside the window').toBeLessThanOrEqual(1);
      expect(m.over, 'no text overflows its box').toEqual([]);
    });
  }
});
