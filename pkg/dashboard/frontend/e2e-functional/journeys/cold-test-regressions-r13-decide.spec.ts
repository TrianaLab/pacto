// Cold test round 13 (docs/superpowers/plans/2026-12-20-builder-cold-test-13.md), undo, the service page and decisions:
// each test reproduces what a tester hit and passes now. Pinned without a browser as well:
// B1: src/app/kit/acting.test.ts and pkg/dashboard/hold_test.go; the tab close and the navigation are in
// cold-test-regressions-r9-gates.spec.ts. B6: src/app/views/entity/DataStores.test.ts, src/app/data/api/offerings.test.ts
import { test, expect, view, open, type Page } from './lib';

// the sections of a service page as a person reads them: each list's heading and the rows it holds
async function sections(page: Page) {
  await expect(view(page).locator('[data-svc-uses-reading]')).toHaveCount(0, { timeout: 30_000 });
  await expect(view(page).locator('[data-svc-data]')).toBeVisible({ timeout: 30_000 });
  const data = await view(page).locator('[data-svc-box]').evaluateAll((l) => l.map((e) => e.getAttribute('data-svc-box')));
  const uses = await view(page).locator('#svc-infra li .t1').allTextContents();
  const heads = await view(page).locator('main .view.on h2.h4').allTextContents();
  return { data, uses, heads: heads.map((h) => h.replace(/\s+/g, ' ').trim()) };
}

test.describe('cold test round 13: undo, the service page and decisions', () => {
  test('[UC-BACKUP] edge: r13 B6 a delivered database is listed under Data on every load, never under Uses, with the same sections twice', async ({ page }) => {
    test.setTimeout(180_000);
    await open(page, '#/services/subscriptions');
    const first = await sections(page);
    expect(first.data, 'the database is data').toContain('database');
    expect(first.uses, 'and never a use').not.toContain('database');
    await open(page, '#/services/subscriptions');
    expect(await sections(page), 'the second load shows the same sections').toEqual(first);
  });
});
