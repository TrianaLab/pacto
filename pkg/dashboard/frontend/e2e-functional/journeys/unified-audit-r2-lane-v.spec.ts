// Unified audit round 2, lane v (Delivery, Stage, entity, offerings, ops and Build views): one regression journey per
// finding, each over the shared rule that fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-2.md).
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-DAY2-OP', () => {
  test('[UC-DAY2-OP] edge: V13 a Stage address the service never reaches is not found, with no operations', async ({ page }) => {
    await open(page, '#/stages/payments-service/nowhere');
    await expect(view(page)).toContainText(/not found|No Stage|cannot find/i);
    await expect(view(page).locator('[data-op]')).toHaveCount(0);
  });
  test('[UC-DAY2-OP] edge: V19 the next-promotion line never says nothing while a gate has not run', async ({ page }) => {
    test.skip(LIVE, 'the demo’s ladder gates');
    await open(page, '#/stages/pay-agent/prod');
    const line = view(page).locator('[data-next]');
    await expect(line).toBeVisible();
    const gates = await view(page).locator('[data-check]').allTextContents();
    if (gates.some((g) => /not run yet/.test(g))) await expect(line).not.toContainText('nothing');
  });
});

test.describe('UC-DECLARE', () => {
  test.skip(LIVE, 'the found workloads are the browser demo’s');
  test('[UC-DECLARE] edge: V15 the declare door carries the proposed contract into the builder', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const door = view(page).locator('[data-declare-door]');
    await expect(door).toHaveAttribute('href', /adopt=[^&]+%2Flegacy-billing&name=legacy-billing/);
    await expect(door).toHaveAttribute('href', /declare=1/); // the builder reads the proposed contract once (declareSeed, RC09)
  });
});

test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] edge: V07 an offering lists its versions on its Overview, with no singular usage flag', async ({ page }) => {
    await open(page, '#/offerings/postgresql');
    const vers = view(page).locator('.chg-vers');
    await expect(vers).toBeVisible();
    await expect(vers).not.toContainText('in use by a service');
  });
});

test.describe('UC-OFFER-REQUEST', () => {
  test('[UC-OFFER-REQUEST] edge: V17 a service\'s Data row links its request\'s one page', async ({ page }) => {
    test.skip(LIVE, 'the demo’s data stores');
    await open(page, '#/services/subscriptions');
    const req = view(page).locator('[data-svc-box-request]').first();
    await expect(req).toHaveAttribute('href', /^#\/offerings\/requests\/subscriptions\./);
    await req.click();
    await expect(page).toHaveURL(/#\/offerings\/requests\//);
  });
});

test.describe('UC-ENVIRONMENTS', () => {
  test('[UC-ENVIRONMENTS] edge: V41 Path to production shows Code in its header', async ({ page }) => {
    await open(page, '#/build/path');
    await expect(view(page).locator('.ph-actions').getByRole('button', { name: /Code/ })).toBeVisible();
    await expect(view(page).locator('[data-bk-service]')).toHaveCount(0);
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: V11 a drill into an object lifts the default team scope and says so', async ({ page }) => {
    await open(page, '#/audit?obj=postgresql');
    await expect(view(page).locator('[data-aud-scope-lifted]')).toContainText('postgresql');
  });
});
