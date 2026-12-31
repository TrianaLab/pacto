// Unified audit round 3, lane build (use-cases.yaml UC-SERVICE-BUILD, UC-DECLARE, UC-INTERFACES, UC-CHECK-CHANGE): one
// regression journey per finding, each over the shared rule that fixes its class and walked to the next step a person
// takes. RC25 the builder door registry (W33), RC09 one declare expansion (W17), RC08 the golden path's contract (W18),
// RC26 one level record and the interface level's own view (W22), RC56 one compare view (W37), RC40 one mark list and one
// Why? per subject (W32), RC39 a long list is paged (W31).
import { test, expect, open, view } from './lib';

test.describe('unified audit round 3: builder, levels and drawings', () => {
  test('[UC-SERVICE-BUILD] edge: W33 a door from Offerings keeps its origin: the trail, the sidebar and Done lead back', async ({ page }) => {
    await open(page, '#/offerings?tab=start');
    await view(page).locator('[data-gp-start]').first().click();
    await expect(page).toHaveURL(/#\/build\/service\?gp=[^&]+&from=offerings/);
    await expect(view(page).locator('.crumb a').first(), 'the trail starts at the origin').toHaveText('Offerings');
    await expect(page.locator('[data-route="offerings"]'), 'the sidebar marks Offerings, never New service').toHaveAttribute('aria-current', /page|true/);
    await expect(page.locator('[data-nav-new="service"]')).not.toHaveAttribute('aria-current', /.+/);
    await expect(view(page).locator('[data-bk-level]')).toHaveText('Here: the service');
  });

  test('[UC-DECLARE] edge: W17 Describe it in a contract opens one declare flow seeded with the proposed owner, its data store as an offering and where it runs', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await view(page).getByRole('link', { name: 'Describe it in a contract' }).first().click();
    await expect(page).toHaveURL(/#\/build\/service\?/);
    await expect(view(page).locator('.crumb a[href*="#/services/legacy-billing"]'), 'the trail returns to the service').toHaveText('legacy-billing');
    await expect(view(page).locator('.crumb [aria-current]')).toHaveText('Describe legacy-billing in a contract');
    const said = view(page).locator('.cb-room').getByText(/^Describing shop\/Deployment\/legacy-billing/);
    await expect(said).toBeVisible({ timeout: 30_000 });
    // the bottom line, the Owner field and Review read one owner
    const owner = (await said.textContent())!.match(/owned by ([\w-]+)/)?.[1] ?? '';
    expect(owner, 'the proposed owner').toBe('billing-ops');
    await expect(view(page).locator('.cb-side select[name="svc.owner"], .cb-side [name="svc.owner"]').first()).toHaveValue(owner);
    const line = (await said.textContent())!;
    expect(line, 'postgresql is a data store it uses').toContain('using postgresql');
    expect(line.match(/calling (.*?), using/)?.[1] ?? '', 'never a service it calls').not.toContain('postgresql');
    await view(page).locator('[data-cf-review]').first().click();
    const dlg = page.locator('[role=dialog]').last();
    await expect(dlg).toContainText(`owned by ${owner}`);
    await expect(dlg).not.toContainText('restarts when you publish');
    await expect(dlg).not.toContainText('runs nowhere');
  });

  test('[UC-INTERFACES] edge: W22 the interface level is a view of its own where a field is added, named on the trail', async ({ page }) => {
    await open(page, '#/build/offer/postgresql?tab=built');
    await view(page).locator('[data-cb-stepdown-go]').first().click();
    await expect(page).toHaveURL(/#\/build\/offer\/postgresql\/interface/);
    await expect(view(page).locator('[data-bk-level]')).toHaveText('Here: the interface');
    await expect(view(page).locator('[data-level="3"] [data-iface-fields]'), 'Add a field, on its own screen').toBeVisible();
    await expect(view(page).locator('[data-impl-adapters]'), 'the adapters are the next level').toHaveCount(0);
    await view(page).locator('[data-iff="name"]').fill('retentionDays');
    await view(page).locator('[data-iff="default"]').fill('7');
    await expect(view(page).locator('[data-iface-fields] [data-cf-review]')).toHaveText('Review and publish');
    // the golden-path wizard names a golden path, never the offering
    await open(page, '#/build/new?goal=golden-path&step=1');
    await expect(view(page).locator('[data-bk-level]')).toHaveText('Here: the golden path');
  });

  test('[UC-CHECK-CHANGE] edge: W37 a change\'s diff is read in one compare view, linked from Changes', async ({ page }) => {
    await open(page, '#/services/payments-reconciler/changes');
    await expect(view(page).getByRole('link', { name: 'Contract diff' })).toHaveCount(0);
    const link = view(page).locator('[data-compare-link] a');
    await expect(link).toBeVisible({ timeout: 20_000 });
    await link.click();
    await expect(page).toHaveURL(/\/contract\?compare=/);
    await expect(view(page).getByRole('heading', { name: /What changed from/ })).toBeVisible({ timeout: 20_000 });
  });

  test('[UC-SERVICE] edge: W32 an external system offers one Why? and its figure a How to read it', async ({ page }) => {
    await open(page, '#/externals/stripe');
    await expect(view(page).locator('summary', { hasText: 'How to read it' }).first()).toBeVisible({ timeout: 20_000 });
    expect(await view(page).getByText('Why?', { exact: true }).count(), 'one Why? on the page').toBeLessThanOrEqual(1);
    await open(page, '#/delivery');
    await expect(view(page).locator('.legend').first()).toContainText('goes on without waiting for a person');
    await expect(view(page).locator('.legend').first()).not.toContainText(/\bhas it\b/);
  });

  test('[UC-OFFER-REQUEST] edge: W31 a long fold of offerings is paged', async ({ page }) => {
    await open(page, '#/offerings?tab=add&scale=1');
    const fold = view(page).locator('[data-not-available] > summary');
    if (await fold.count()) { await fold.click(); expect(await view(page).locator('[data-not-available] li').count()).toBeLessThanOrEqual(25); }
  });
});
