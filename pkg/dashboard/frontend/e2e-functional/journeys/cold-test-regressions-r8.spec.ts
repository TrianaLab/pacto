// Cold test round 8 (docs/superpowers/plans/2026-12-17-builder-cold-test-8.md) and round 4's unverified blocker: each
// test reproduces what a tester hit and passes now. Pinned without a browser as well:
// r4 unverified, r8 C3: src/app/views/arrives/canvas.test.ts (each person's draft is kept apart)
// r8 B2 (an agent refusal with three next steps) is an MCP answer: the agent lane pins it in internal/mcp.
import { type Page } from '@playwright/test';
import { test, expect, view, open, LIVE } from './lib';

const SVC = 'payments-webhooks';
const BUILD = `#/build/service/${SVC}?env=test`;
const named = (page: Page, p: string) => view(page).locator(`.cb-room .iso-n[data-name^="${p}"]`).last();
const changes = (page: Page) => view(page).locator('h2', { hasText: 'Your changes' });

test.describe('cold test round 8', () => {
  test.skip(LIVE, 'the demo signs in its people by ?as=, one browser for all of them');

  test('[UC-SERVICE-BUILD] edge: r4 unverified blocker, r8 C3: another person signed in to this browser finds nothing in Your changes they did not add', async ({ page }) => {
    await page.addInitScript(() => { if (!sessionStorage.getItem('r8c3')) { localStorage.removeItem('pacto-canvas-draft'); sessionStorage.setItem('r8c3', '1'); } });
    await open(page, BUILD);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal="off:cache"]').click();
    await expect(changes(page)).toContainText('2 changes');
    // the testers shared one browser: the next one, signed in as someone else, opened the same service's editor
    for (const as of ['pat', 'carol']) {
      await open(page, BUILD, { as });
      await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
      await expect(changes(page), `${as} finds no change he or she did not make`).toContainText('0 changes');
      await expect(named(page, 'cache'), 'and no block either').toHaveCount(0);
    }
    // the person who made the draft finds it again
    await open(page, BUILD);
    await expect(named(page, 'cache')).toBeVisible({ timeout: 30_000 });
    await expect(changes(page)).toContainText('2 changes');
  });

  test('[UC-SERVICE] edge: r8 B1 scrolling a service page past its embedded map never sends you to Home', async ({ page }) => {
    await open(page, '#/services/edge-gateway');
    const at = page.url();
    await page.mouse.move(720, 450);
    // a tick at a time, as the tester did, until the page cannot scroll further: the map passes under the pointer
    for (let i = 0; i < 25; i++) { await page.mouse.wheel(0, 240); await page.waitForTimeout(80); }
    for (let i = 0; i < 25; i++) { await page.mouse.wheel(0, -240); await page.waitForTimeout(80); }
    await page.waitForTimeout(500);
    expect(page.url(), 'the wheel never changes the page').toBe(at);
    await expect(view(page).locator('h1')).toHaveText('edge-gateway');
  });
});
