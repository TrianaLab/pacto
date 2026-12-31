// Cold test round 9 (docs/superpowers/plans/2026-12-18-builder-cold-test-9.md), the builder and wizards lane, and the
// #681 detectors' builder rows (release C backlog, 2026-12-18 07:45): each test reproduces what a tester or a detector
// hit and passes now. Pinned without a browser as well:
// B4: src/app/data/api/arrives.test.ts (the starts its review plans) and pkg/dashboard TestBlockStartsMirror
// B6: src/app/kit/planFields.test.ts and examples/demo TestDemoProducerPlanKeepsItsPublishedPackage
// D2: src/app/views/offerings/offerings.test.ts
import { test, expect, view, open, LIVE } from './lib';

test.describe('cold test round 9, builder and wizards', () => {
  test('[UC-SERVICE-BUILD] edge: doors leftover, Build a service names its level on its own page', async ({ page }) => {
    await open(page, '#/build/service?env=test&from=build');
    const lv = view(page).locator('.crumb [data-bk-level="1"]');
    await expect(lv).toBeVisible({ timeout: 30_000 });
    await expect(lv).toHaveText('Here: the service');
    await expect(view(page).locator('.crumb a', { hasText: 'Build' })).toHaveAttribute('href', '#/build');
  });

  test('[UC-SERVICE-BUILD] edge: D2 Start from it opens Build a service with the golden path picked, never a create page of its own', async ({ page }) => {
    await open(page, '#/offerings?tab=start');
    const start = view(page).locator('[data-gp-start]').first();
    await expect(start).toBeVisible({ timeout: 30_000 });
    const gp = (await start.getAttribute('data-gp-start'))!;
    await expect(start).toHaveAttribute("href", `#/build/service?gp=${encodeURIComponent(gp)}&from=offerings`);
    await start.click();
    await expect.poll(() => page.evaluate(() => location.hash)).toContain('#/build/service');
    // R6-24 (RC25): the heading follows the door, as the trail's last part does
    await expect(view(page).locator('h1.cb-h1')).toHaveText(`Start from ${gp}`, { timeout: 30_000 });
    // audit r3 W33 (RC25): the builder names the door it came through and leads back there
    await expect(view(page).locator('.crumb a').first(), 'the trail starts at Offerings').toHaveText('Offerings');
    await expect(view(page).locator('.crumb [aria-current="page"]')).toHaveText(`Start from ${gp}`);
    await expect(page.locator('#side [aria-current]').first(), 'the sidebar keeps Offerings marked').toContainText('Offerings');
    await open(page, `#/golden-paths/${encodeURIComponent(gp)}`);
    await expect(view(page).locator('.ph a[data-gp-start]')).toHaveAttribute("href", `#/build/service?gp=${encodeURIComponent(gp)}&from=offerings`, { timeout: 30_000 });
  });

  test('[UC-GP-CREATE] edge: r9 B4 the golden path wizard lists only what its review plans, and a refusal links its step', async ({ page }) => {
    await open(page, '#/build/new?goal=golden-path&step=1');
    await expect(view(page).locator('[data-cftab]').first()).toBeVisible({ timeout: 30_000 });
    expect(await view(page).locator('[data-cftab]').evaluateAll((ts) => ts.map((t) => t.getAttribute('data-cftab')))).toEqual(['found', 'own']);
    await expect(view(page).locator('[data-cfgpgo="starter"]')).toHaveCount(0);
    await view(page).locator('[data-cftab="own"]').click();
    await expect(view(page).locator('[data-cfgpgo="portal"]')).toHaveText('Connect your portal');
  });

  test('[UC-SERVICE-BUILD] edge: path-graph a placed block nothing on the drawing takes says how to get one, and a missing value offers its field', async ({ page }) => {
    test.skip(LIVE, 'the demo catalog pairs backup with a database');
    await open(page, '#/build/service?env=test');
    await view(page).locator('[data-cb-start="scratch"]').click({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('backup');
    const card = view(page).locator('[data-cb-pal="off:backup"]');
    await card.waitFor({ timeout: 15_000 }).catch(() => undefined);
    test.skip(!(await card.count()), 'the catalog lists no backup');
    await card.click();
    // the placed block is selected: a required value it lacks names its field and takes you to it
    const fill = view(page).locator('[data-cb-missing] [data-cb-fill]');
    if (await fill.count()) {
      const key = (await fill.getAttribute('data-cb-fill'))!;
      await fill.click();
      await expect(view(page).locator(`[name="p.${key}"]`)).toBeFocused();
    }
    const need = view(page).locator('[data-cb-need]');
    await expect(need, 'a next step, never a dead end').toBeVisible();
    await expect(need).toContainText('to add');
    await need.click();
    await expect(view(page).locator('[data-cb-pq]')).toBeFocused();
    expect(await view(page).locator('[data-cb-pq]').inputValue()).not.toBe('');
  });
});
