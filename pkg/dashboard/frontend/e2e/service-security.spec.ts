import { test, expect } from '@playwright/test';
import { openPort, view, noErrors } from './vulnPort';

// The service page's Security section (515-S15 P10, #600 M10c): open vulnerabilities by severity from the signed
// evidence, and Unknown named with its reason when no SBOM is attached.
test.describe.configure({ timeout: 120_000 });

test('payments-reconciler counts one open critical vulnerability', async ({ page }) => {
  const errs = await openPort(page, '#/services/payments-reconciler');
  const s = view(page).locator('#s-sec');
  await expect(s).toContainText('1 critical');
  await expect(s).toContainText('SBOM SPDX');
  noErrors(errs);
});

test('payments-ledger reads not affected (VEX), with no open vulnerability', async ({ page }) => {
  const errs = await openPort(page, '#/services/payments-ledger');
  const s = view(page).locator('#s-sec');
  await expect(s).toContainText('no open vulnerabilities');
  // Security sits under the service page's More details (#600 M16 phase 7)
  await view(page).locator('#s-more > summary').click();
  await s.locator('summary').first().click();
  await expect(s).toContainText('not affected (VEX)');
  noErrors(errs);
});

test('payments-worker has no SBOM, so its security is Unknown, never safe', async ({ page }) => {
  const errs = await openPort(page, '#/services/payments-worker');
  await expect(view(page).locator('#s-sec')).toContainText('Unknown: no SBOM');
  noErrors(errs);
});
