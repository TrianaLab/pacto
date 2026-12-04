import { test, expect } from '@playwright/test';
import { openPort, view, noErrors } from './vulnPort';

// Settings' Vulnerabilities section (515-S15 P10, #600 M10c): read-only, each environment whose Stages declare
// gates.vulnerabilities with its threshold and scan age, and the default scan age.
test.describe.configure({ timeout: 120_000 });

test('Settings lists the vulnerability gates the Stages declare, and opens from the advisory link', async ({ page }) => {
  const errs = await openPort(page, '#/settings?open=security');
  const s = view(page).locator('#set-security');
  await expect(s).toHaveAttribute('open', '');
  await expect(s).toContainText('critical or above refuses');
  await expect(s).toContainText('scans no older than 168h');
  await expect(s.locator('summary')).toContainText('Security');
  await expect(s).toContainText('default scan age 168h');
  noErrors(errs);
});
