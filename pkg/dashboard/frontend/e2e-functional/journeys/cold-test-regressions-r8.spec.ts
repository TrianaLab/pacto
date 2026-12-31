// Cold test round 8 (docs/superpowers/plans/2026-12-17-builder-cold-test-8.md): each test reproduces what was hit and
// passes now. Pinned without a browser as well:
// r8 B1: src/app/iso/iso.test.ts and src/app/map/FleetMap.svelte.test.ts (the wheel is the page's until the person is in
//        the map; zooming out never climbs) and e2e/iso3d.spec.ts (a service page never leaves on the wheel)
// r8 B2: internal/mcp/block_test.go TestRefusalNamesOnlyServedTools and TestCatalogToolsAreServed,
//        internal/app/block_service_edit_test.go (an edit of a name no registry holds checks the registry and the name)
// r8 C2: src/app/kit/ActionConfirm.test.ts and src/app/data/verdict.test.ts (the accept line and where it sits)
import { type Page } from '@playwright/test';
import { test, expect, view, open, settled, LIVE } from './lib';

const SVC = 'payments-webhooks';
const room = (page: Page) => view(page).locator('.cb-room');
const go = async (page: Page, hash: string) => { await page.goto(`?n=${Math.random().toString(36).slice(2)}${hash}`); await settled(page); };
const ready = (page: Page) => expect(room(page).locator(`.iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
// every block stands on a platform and every block and platform shows inside the drawing
const laidOut = (page: Page) => room(page).locator('svg.iso-svg').evaluate((svg, svc) => {
  const v = svg.getBoundingClientRect(), r = (e: Element) => e.getBoundingClientRect();
  const plats = [...svg.querySelectorAll('.iso-p')].map(r);
  const off = [...svg.querySelectorAll('.iso-n[data-name]')].filter((n) => !n.getAttribute('data-name')!.startsWith(svc)).filter((n) => { const b = r(n.querySelector('use')!), cx = b.x + b.width / 2, cy = b.y + b.height * 0.8; return !plats.some((p) => cx >= p.left && cx <= p.right && cy >= p.top && cy <= p.bottom); }).map((n) => n.getAttribute('data-name'));
  const out = [...svg.querySelectorAll('.iso-n[data-name] use, .iso-p')].filter((e) => { const b = r(e); return b.left < v.left - 1 || b.right > v.right + 1 || b.top < v.top - 1 || b.bottom > v.bottom + 1; }).length;
  return { off, out };
}, SVC);

const scrolls = (page: Page, sel: string) => view(page).locator(sel).first().evaluate((e) => getComputedStyle(e).overflowY !== 'visible' && e.scrollHeight > e.clientHeight + 1);

test.describe('cold test round 8', () => {
  test.skip(LIVE, 'the demo seeds the decisions and the payments-webhooks scene');

  test('[UC-PROMOTE] edge: r8 Delivery\'s To decide grows with the page, never an inner scroll box', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/delivery');
    await expect(view(page).locator('#todo-rail .mq-i').first()).toBeVisible({ timeout: 30_000 });
    expect(await scrolls(page, '#todo-rail'), 'To decide scrolls inside itself').toBe(false);
  });

  test('[UC-SERVICE-BUILD] edge: r8 C18 after Undo connect the block stands on its platform and the drawing shows everything', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await go(page, `#/services/${SVC}?edit=1`); await ready(page);
    // cache: an offering team payments may add (redis is infra-data's to grant, not in Alice's Add list; 6057bab4cb)
    await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    // r8 C3: the draft names who started it and when
    await expect(view(page).locator('[data-cb-author]')).toHaveText(/^Started by .+ at \d{4}-\d\d-\d\d \d\d:\d\d, kept in this browser\.$/);
    // R12-25 (RC63): one undo control, and the toast carries no second one; Undo keeps one label (1a399f8ff4), its tooltip
    // says it undoes the connection while that is the last step
    await expect(page.locator('#toast [data-toast-act]'), 'no second undo in the toast').toHaveCount(0);
    await view(page).locator('[data-cb-undo][title="Undo the connection you just made"]').click();
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`)).toHaveCount(0);
    await expect.poll(async () => (await laidOut(page)).out, { message: 'nothing is cut off after the undo' }).toBe(0);
    expect((await laidOut(page)).off, 'every block stands on a platform').toEqual([]);
    // r8 M18: a new edit replaces the status line
    await view(page).locator('[data-cb-undo]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Undone.');
    await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    await expect(view(page).locator('[data-cb-msg]'), 'the old status is gone').not.toContainText('Undone.');
    // r8 M19: no word about a temporary environment's address before Try is chosen
    await expect(view(page).locator('[data-cb-noaddr]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r8 C9 the builder opens on an environment the service runs in, and offers only those', async ({ page }) => {
    await go(page, `#/services/${SVC}?edit=1&env=dev`); await ready(page);
    const sel = view(page).locator('[data-cb-envsel]');
    const opts = await sel.locator('option').allTextContents();
    expect(opts.length, 'it runs somewhere').toBeGreaterThan(0);
    expect(opts, 'no environment it does not run in').not.toContain('dev');
    await expect(sel).toHaveValue(opts[0]);
    // r8 C21: the interface rows name their columns
    await room(page).locator(`.iso-n[data-name="${SVC}"]`).last().locator('use').click();
    await expect(view(page).locator('[data-cb-ports-h] span')).toHaveText(['Name', 'Port', 'Protocol']);
  });

  test('[UC-SERVICE-BUILD] edge: r8 C12 C5 an opened section of the details panel scrolls into view, and each variable reads as the app reads it', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await go(page, `#/services/${SVC}?edit=1`); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('postgresql'); await view(page).locator('[data-cb-pal="off:postgresql"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    // r8 M20: the kind line says the kind only where it differs from the name
    const kl = room(page).locator('.iso-n[data-name="postgresql"] .pl text.k').last();
    if (await kl.count()) expect(await kl.textContent()).not.toMatch(/^postgresql\b/);
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    await expect(view(page).locator('[data-cb-conn-vars] li').first()).toContainText(/^\S+=.+from the Secret key \S+$/, { timeout: 20_000 });
    await view(page).locator('[data-cb-rename] > summary').click();
    const inView = () => view(page).locator('[data-cb-rename]').evaluate((d) => { const a = d.closest('.cb-side')!.getBoundingClientRect(), b = d.getBoundingClientRect(); return b.top >= a.top - 1 && Math.min(b.bottom, b.top + 120) <= Math.min(a.bottom, innerHeight) + 1; });
    await expect.poll(inView, { message: 'the opened section shows' }).toBe(true);
  });
});
