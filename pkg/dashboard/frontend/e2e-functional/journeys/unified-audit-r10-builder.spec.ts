// Unified audit round 9 (fixed in round 10), lane builder: one regression journey per finding, walked to the next step a
// person takes. RC75 drafts and plans are plain data (R9-06), RC03 one pending read (R9-09), RC46 drafts keyed to their
// source and one pending count (R9-10), RC73 Review names what the platform map write changes (R8-07), RC25 builder doors
// (R9-13), RC67 the golden path's steps read what it collects (R9-25).
import { test, expect, open, view, publishes, offerFound } from './lib';

test.describe('unified audit round 9: builder drafts, pending and doors', () => {
  test('[UC-BUILD-WRITE] edge: R9-06 Advanced loads its blocks and its code, never an endless Loading', async ({ page }) => {
    await open(page, '#/build/advanced');
    await expect(view(page).locator('#cv-src')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-page-error]')).toHaveCount(0);
    expect(((page as unknown as { __errs?: string[] }).__errs ?? []).filter((e) => /structuredClone|could not be cloned/.test(e))).toEqual([]);
  });

  test('[UC-OFFER-AUTHOR] edge: R9-06 R8-07 an offering made available in three environments is ready to send and its Review names only those three offerings lists', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab=iface]').click();
    await view(page).getByRole('button', { name: /^postgresql 1\.1\.0/ }).click();
    await view(page).locator('[data-cff=name]').fill('pg-small');
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    await page.locator('select[data-cfadapter=default] option').nth(2).waitFor({ state: 'attached', timeout: 30_000 });
    await page.evaluate(() => { const e = document.querySelector<HTMLSelectElement>('select[data-cfadapter=default]')!; e.selectedIndex = 2; e.dispatchEvent(new Event('change', { bubbles: true })); });
    for (const env of ['test', 'staging', 'prod']) await view(page).getByRole('button', { name: env, exact: true }).click();
    await view(page).locator('[data-cff=owner]').fill('payments');
    await view(page).locator('[data-cff=owner]').press('Escape');
    await view(page).locator('[data-cfnext="3"]').click();
    const main = view(page);
    await expect(main).toContainText('Ready to publish', { timeout: 30_000 });
    await expect(main).not.toContainText(/structuredClone|could not be cloned/);
    for (const env of ['test', 'staging', 'prod']) await expect(main).toContainText(new RegExp(`Offerings in ${env}: [^|]*pg-small`));
    await expect(main).not.toContainText(/Add ladder|Delete environment|Upstreams of|Add environment/);
  });

  test('[UC-OFFER-ACCEPT] edge: R9-09 an offering sent for review is pending on its page, on Build and in the catalog, and is never offered again', async ({ page }) => {
    // R17-12 (RC101): offered through the offer wizard with it picked, the one flow
    const pub = await offerFound(page, 'rds-postgres', { owner: 'platform' });
    await expect(pub).toHaveText(/^Send to team platform for review/, { timeout: 30_000 });
    await publishes(page, pub);
    await expect(view(page)).toContainText('Proposed', { timeout: 30_000 });
    await open(page, '#/build/offer/rds-postgres');
    await expect(view(page).locator('[data-offer-waiting="rds-postgres"]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('.pend-drafts, [data-pd]').first(), 'filed once, as the one draft').toContainText('offering rds-postgres');
    await open(page, '#/build');
    await expect(view(page).locator('.pend-drafts')).toContainText('rds-postgres', { timeout: 30_000 });
    await open(page, '#/build/catalog');
    await expect(view(page).locator('[data-bk-waiting="rds-postgres"]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-bk-found="rds-postgres"]')).toHaveCount(0);
  });

  test('[UC-OFFER-AUTHOR] edge: R9-10 a pick of another source starts a new draft and offers the old one back', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab=iface]').click();
    await view(page).getByRole('button', { name: /^postgresql 1\.1\.0/ }).click();
    await view(page).locator('[data-cff=name]').fill('pg-medium');
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    await page.locator('select[data-cfadapter=default] option').nth(2).waitFor({ state: 'attached', timeout: 30_000 });
    await page.evaluate(() => { const e = document.querySelector<HTMLSelectElement>('select[data-cfadapter=default]')!; e.selectedIndex = 2; e.dispatchEvent(new Event('change', { bubbles: true })); });
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cftab=iface]').click();
    await view(page).getByRole('button', { name: /^cache 1\.1\.1/ }).click();
    await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible({ timeout: 10_000 });
    await expect(view(page).locator('[data-cff=name]')).toHaveValue('cache');
    await view(page).locator('[data-cff=name]').fill('cache-small');
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    await expect(view(page)).not.toContainText('cloudnativepg');
  });

  test('[UC-DECLARE] edge: R9-13 Describe it in a contract keeps naming the workload it describes, with its proposed owner', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await view(page).locator('[data-declare-door]').first().click({ timeout: 30_000 });
    await expect(view(page).locator('h1.cb-h1')).toHaveText('Describe legacy-billing in a contract', { timeout: 30_000 });
    await expect(view(page)).toContainText('owned by billing-ops as proposed');
  });

  test('[UC-SERVICE-BUILD] edge: R9-13 a door opened on a filtered Offerings page returns to that page', async ({ page }) => {
    await open(page, '#/offerings?cat=database');
    const req = view(page).locator('.offcards article .actions a', { hasText: 'Request' }).first();
    await expect(req).toHaveAttribute('href', /back=%23%2Fofferings%3Fcat%3Ddatabase/, { timeout: 30_000 });
    await req.click();
    const back = view(page).locator('.crumb a', { hasText: 'Offerings' }).first();
    await expect(back).toHaveAttribute('href', '#/offerings?cat=database', { timeout: 30_000 });
  });

  test('[UC-GP-CREATE] edge: R9-25 the golden path flow names its steps by what each asks and its Found tab by where it looked', async ({ page }) => {
    await open(page, '#/build/new?goal=golden-path&step=1');
    await expect(view(page).locator('.cf-steps')).toContainText('Who owns it', { timeout: 30_000 });
    await expect(view(page).locator('.cf-steps')).not.toContainText('Where and who');
    await expect(view(page).locator('[data-cftab=found]')).not.toContainText('clusters');
  });
});
