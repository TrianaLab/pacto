import { test, expect } from '@playwright/test';
import { openPort, view, api, noErrors } from './vulnPort';

// Data sources' evidence health (515-S15 P10, #600 M10c): how many revisions carry a signed SBOM and scan, and how
// many read Unknown and why, as the engine counts them.
test.describe.configure({ timeout: 120_000 });

test('Data sources counts the revisions with signed evidence and the Unknown ones by reason', async ({ page }) => {
  const errs = await openPort(page, '#/sources');
  const s = view(page).locator('#src-evidence');
  await expect(s).toContainText('SBOMs and scans');
  const a = await api(page, '/api/fleet/affected?query=CVE-0000-0000&pageSize=1');
  const n = a.summary.affected + a.summary.notAffected + a.summary.underInvestigation + a.summary.notFound + a.summary.unknown;
  await expect(s).toContainText(`${(n - a.summary.unknown).toLocaleString('en-US')} of ${n.toLocaleString('en-US')}`);
  await expect(s).toContainText(`${a.summary.unknownByReason.noSbom} noSbom`);
  noErrors(errs);
});
