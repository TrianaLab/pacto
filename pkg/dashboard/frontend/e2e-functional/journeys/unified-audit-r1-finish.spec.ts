// Unified audit round 1, the items lanes 1 and 3 left: one regression journey per finding, each over the shared rule
// that fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-1.md).
import fs from 'fs';
import { test, expect, open, view } from './lib';

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: U39 the CSV export writes every time on the reader clock with its offset', async ({ page }) => {
    await open(page, '#/audit');
    await view(page).locator('.aud-x > button').click();
    await expect(page.locator('.aud-xm').first()).toContainText('Times are on your clock');
    const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 10_000 }), page.getByRole('link', { name: 'CSV' }).first().click()]);
    const text = fs.readFileSync((await dl.path())!, 'utf8');
    const times = text.split('\n').slice(1).filter(Boolean).map((l) => l.split(',')[0]);
    expect(times.length, 'the export holds events').toBeGreaterThan(0);
    for (const t of times.filter((x) => !x.startsWith('0001-'))) expect(t, 'an offset, never UTC Z').toMatch(/[+-]\d\d:\d\d$/);
  });
});
