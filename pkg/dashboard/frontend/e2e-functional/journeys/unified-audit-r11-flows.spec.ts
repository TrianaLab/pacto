// Unified audit round 11 fixed in round 12, lane flows: one regression journey per finding, each walking the next step a
// person takes after the fix. The class rules behind them are unit-tested: kit/validation.detector.test.ts (RC05, a field
// message never outlives its input), data/changeFlow.steps.test.ts (RC50, one stepper for every registered operation),
// views/ops/AudStrip.groups.test.ts (RC33, every operation in its own group), data/auditKeys.test.ts (RC33, the
// object-only link), views/delivery/envModes.test.ts (RC69, every door x option and the loop refusal), pkg/fleet
// TestVendorCallersJoinExternal (RC84), data/status deliverySaid in data/attention.test.ts and the request steps in
// data/flows/request.test.ts (RC06).
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-EXTERNAL', () => {
  test.skip(LIVE, 'the demo fleet');
  test('[UC-EXTERNAL] edge: R11-17 Stripe is one entity: its page links its vendor contract stripe-api, and payments-service is among its callers', async ({ page }) => {
    await open(page, '#/externals/stripe');
    const link = view(page).locator('[data-ext-vendor-link] a');
    await expect(link).toHaveAttribute('href', /stripe-api/);
    await expect(view(page)).toContainText('payments-service');
    // the next step: the vendor contract opens, and it is the contract the external names
    await link.click();
    await expect(page.locator('h1')).toContainText('stripe-api');
  });
});

test.describe('UC-DAY2-OP', () => {
  test.skip(LIVE, 'the demo Stages');
  test('[UC-DAY2-OP] edge: R11-30 and R11-26 Freeze draws the one stepper, and its reason message clears as a valid reason is typed', async ({ page }) => {
    let freeze = view(page).locator('[data-op^="pause|"]');
    for (const hash of ['#/stages/payments-service/prod', '#/stages/settlement-reports/prod']) {
      await open(page, hash);
      await expect(view(page).locator('[data-op^="pause|"], [data-op^="resume|"]')).toHaveCount(1);
      freeze = view(page).locator('[data-op^="pause|"]');
      if (await freeze.count()) break;
    }
    test.skip(!(await freeze.count()), 'both Stages are frozen in this demo');
    await freeze.click();
    const dlg = page.locator('[role=dialog]');
    await expect(dlg.locator('.cf-steps li')).toHaveText(['Edit', 'Review and publish', 'Result']);
    await dlg.locator('.dlg-foot .btn.primary').click();
    await expect(dlg).toContainText('Say why it is frozen');
    const reason = dlg.locator('input[data-opf=reason]');
    await reason.fill('the incident in payments, until the fix ships');
    await expect(dlg).not.toContainText('Say why it is frozen');
    await expect(reason).not.toHaveAttribute('aria-invalid', 'true');
  });
});

test.describe('UC-AUDIT', () => {
  test.skip(LIVE, 'the demo data box');
  test('[UC-AUDIT] edge: R11-08 a data box opens the Audit log on itself only, never an environment nobody chose', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    const link = view(page).locator('.aud-mini a', { hasText: 'Open in Audit log' }).first();
    const href = (await link.getAttribute('href')) ?? '';
    expect(new URLSearchParams(href.split('?')[1] ?? '').has('env'), 'no unchosen environment').toBe(false);
    // the next step: the log opens on the object and lists what it holds about it, never "0 events" from a stray filter
    await link.click();
    await expect(page).toHaveURL(/#\/audit\?/);
    await expect(view(page).locator('[data-aud-empty]')).toHaveCount(0);
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  test.skip(LIVE, 'the demo found offering');
  test('[UC-OFFER-ACCEPT] edge: R11-29 a found offering\'s consumer page links to Offer it in Build, which opens the offer', async ({ page }) => {
    await open(page, '#/offerings/s3-bucket', { as: 'pat' });
    const offer = view(page).locator('[data-edit-build="s3-bucket"]');
    await expect(offer).toHaveText('Offer it in Build');
    await offer.click();
    await expect(page).toHaveURL(/#\/build\/offer\/s3-bucket\?accept=1/);
  });
});
