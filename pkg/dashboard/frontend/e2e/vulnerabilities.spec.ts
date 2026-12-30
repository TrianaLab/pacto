import { test, expect } from '@playwright/test';
import { openPort, view, api, noErrors, CVE, CVE2 } from './vulnPort';

// The advisory page (515-S15 P10, #600 M10c): who an advisory affects, where it runs, the actions and an honest
// not-found answer, all from the demo's signed SBOM, scan and VEX evidence.
test.describe.configure({ timeout: 120_000 });

test('an advisory names the affected, the not affected (VEX) and the Unknown revisions', async ({ page }) => {
  const errs = await openPort(page, `#/vulnerabilities/${CVE}`);
  const v = view(page);
  await expect(v.locator('h1')).toHaveText(CVE);
  await expect(v.locator('.sev-b')).toHaveText('critical');
  await expect(v).toContainText(/\d+ services? affected, \d+ in production; 1 not affected \(VEX\)/);
  const rows = v.locator('#v-rows').locator('..').locator('ul.rows');
  await expect(rows.locator('li', { hasText: 'payments-reconciler' })).toContainText('affected');
  await expect(rows.locator('li', { hasText: 'payments-ledger' })).toContainText('not affected (VEX)');
  await expect(v.locator('[data-arrives]')).toHaveCount(0);
  // payments-worker carries no SBOM: the engine answers it unknown (noSbom), never safe
  const a = await api(page, `/api/fleet/affected?query=${CVE}&status=unknown&pageSize=500`);
  expect(a.items.filter((x: any) => x.service === 'payments-worker').map((x: any) => x.reason)).toContain('noSbom');
  expect(a.summary.unknown).toBeGreaterThan(0);
  noErrors(errs);
});

test('the actions open their panels and the drawing drills to a revision', async ({ page }) => {
  const errs = await openPort(page, `#/vulnerabilities/${CVE}`);
  const v = view(page);
  for (const [name, title] of [['Plan the upgrade', 'Plan the jsonkit upgrade'], ['Download a VEX document', `Download a VEX document for ${CVE}`], ['Add an exception', `Add an exception for ${CVE}`]]) {
    await v.getByRole('link', { name, exact: true }).first().click();
    await expect(page.getByRole('dialog', { name: title })).toBeVisible();
    await page.getByRole('dialog', { name: title }).getByRole('link', { name: 'Close' }).first().click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
  }
  await v.getByRole('button', { name: /^Notify \d+ owners?$/ }).click();
  await expect(page.getByRole('dialog', { name: `Notify the owners about ${CVE}` })).toContainText('payments-reconciler');
  await openPort(page, `#/vulnerabilities/${CVE}?focus=svc:payments-reconciler`);
  await expect(page.getByRole('dialog')).toContainText('RunsIn');
  noErrors(errs);
});

test('the table view lists the revisions, and a second advisory reads its own package', async ({ page }) => {
  const errs = await openPort(page, `#/vulnerabilities/${CVE2}`);
  const v = view(page);
  await expect(v).toContainText('httpkit');
  await v.locator('details.tv summary').click();
  await expect(v.getByRole('region', { name: 'Affected revisions', exact: true })).toContainText('payments-batch');
  noErrors(errs);
});

test('an advisory no signed SBOM carries is said so', async ({ page }) => {
  const errs = await openPort(page, '#/vulnerabilities/CVE-0000-00000');
  // the title names the advisory, the empty state says it once (W1 batch 4: the page's prose never names itself)
  await expect(view(page).locator('h1')).toContainText('CVE-0000-00000');
  await expect(view(page).locator('.empty')).toContainText('No signed SBOM carries it');
  noErrors(errs);
});
