import { test, expect } from '@playwright/test';
import { openPort, view, api, noErrors } from './vulnPort';

// Data sources' evidence health (515-S15 P10, #600 M10c): whether revisions carry a signed SBOM and scan, and why some
// read Unknown, each reason opening the Security lens that counts them.
test.describe.configure({ timeout: 120_000 });

test('Data sources says whether revisions carry signed evidence and links each Unknown reason to the Security lens', async ({ page }) => {
  const errs = await openPort(page, '#/build/path/sources');
  const s = view(page).locator('#src-evidence');
  await expect(s).toContainText('SBOMs and scans');
  // the overview's evidence tally, read once per snapshot: no per-advisory probe over every revision. How many revisions
  // lack evidence is the Security lens's figure (one figure, one place, W1 batch 3 0f2dfdef82): this panel says whether
  // in words, draws no count, and each reason opens the Security lens, its home
  const { evidence: e } = await api(page, '/api/fleet/overview');
  await expect(s).toContainText(e.unknown ? 'some' : 'every one');
  await expect(s.locator('.rows'), 'the panel counts nothing').not.toContainText(/\d/);
  if (e.unknownByReason?.noSbom) {
    await expect(s.locator('[data-srcunk="noSbom"]')).toHaveText('no SBOM');
    await expect(s.locator('[data-srcunk="noSbom"]')).toHaveAttribute('href', '#/?show=all&lens=security');
  }
  noErrors(errs);
});
