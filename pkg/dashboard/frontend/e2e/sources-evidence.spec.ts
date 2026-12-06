import { test, expect } from '@playwright/test';
import { openPort, view, api, noErrors } from './vulnPort';

// Data sources' evidence health (515-S15 P10, #600 M10c): how many revisions carry a signed SBOM and scan, and how
// many read Unknown and why, as the engine counts them.
test.describe.configure({ timeout: 120_000 });

test('Data sources counts the revisions with signed evidence and the Unknown ones by reason', async ({ page }) => {
  const errs = await openPort(page, '#/sources');
  const s = view(page).locator('#src-evidence');
  await expect(s).toContainText('SBOMs and scans');
  // the overview's evidence tally, read once per snapshot: no per-advisory probe over every revision
  const { evidence: e } = await api(page, '/api/fleet/overview');
  await expect(s).toContainText(`${e.scanned.toLocaleString('en-US')} of ${e.revisions.toLocaleString('en-US')}`);
  await expect(s).toContainText(`${e.unknownByReason.noSbom} noSbom`);
  noErrors(errs);
});
