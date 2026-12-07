import { test, expect } from '@playwright/test';
import { openPort, view, noErrors } from './vulnPort';

// Settings' Vulnerabilities section (515-S15 P10, #600 M10c): read-only, each environment whose Stages declare
// gates.vulnerabilities with its threshold and scan age, and the default scan age.
test.describe.configure({ timeout: 120_000 });

test('Settings lists the vulnerability gates the Stages declare, and opens from the advisory link', async ({ page }) => {
  const errs = await openPort(page, '#/settings?open=security');
  // one Security group, as in the mockup: its two settings, then where the gates sit
  await expect(view(page).locator('summary', { hasText: /^Security/ })).toHaveCount(1);
  const s = view(page).locator('details[data-sg="security"]');
  await expect(s).toHaveAttribute('open', '');
  await expect(s.locator('#set-security')).toContainText('Where the gates sit');
  await expect(s).toContainText('critical or above refuses');
  await expect(s).toContainText('scans no older than 168 hours');
  noErrors(errs);
});
