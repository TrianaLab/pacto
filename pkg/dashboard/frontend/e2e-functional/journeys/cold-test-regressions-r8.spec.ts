// Cold test round 8 (docs/superpowers/plans/2026-12-17-builder-cold-test-8.md): each test reproduces what was hit and
// passes now. Pinned without a browser as well:
// r8 B1: src/app/iso/iso.test.ts and src/app/map/FleetMap.svelte.test.ts (the wheel is the page's until the person is in
//        the map; zooming out never climbs) and e2e/iso3d.spec.ts (a service page never leaves on the wheel)
// r8 B2: internal/mcp/block_test.go TestRefusalNamesOnlyServedTools and TestCatalogToolsAreServed,
//        internal/app/block_service_edit_test.go (an edit of a name no registry holds checks the registry and the name)
// r8 C2: src/app/kit/ActionConfirm.test.ts and src/app/data/verdict.test.ts (the accept line and where it sits)
import { type Page } from '@playwright/test';
import { test, expect, view, open, LIVE } from './lib';

const scrolls = (page: Page, sel: string) => view(page).locator(sel).first().evaluate((e) => getComputedStyle(e).overflowY !== 'visible' && e.scrollHeight > e.clientHeight + 1);

test.describe('cold test round 8', () => {
  test.skip(LIVE, 'the demo seeds the decisions and the payments-webhooks scene');

  test('[UC-PROMOTE] edge: r8 Delivery\'s To decide grows with the page, never an inner scroll box', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, '#/delivery');
    await expect(view(page).locator('#todo-rail .mq-i').first()).toBeVisible({ timeout: 30_000 });
    expect(await scrolls(page, '#todo-rail'), 'To decide scrolls inside itself').toBe(false);
  });
});
