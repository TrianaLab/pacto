// R17-12 (RC101): accepting a found offering is ONE flow, the offer wizard: the found offering picked, the same four steps as
// building one (What, Choices, Where and who with its environments, Review and publish), and the one Review and publish.
// The separate three-step drawer is gone; its old address (?accept=1) and The catalog's Offer it land on the wizard.
import { test, expect, open, view, settled, publishes, LIVE } from './lib';

test.describe('UC-OFFER-ACCEPT', () => {
  test.skip(LIVE, 'the journey publishes into the browser demo');
  test('[UC-OFFER-ACCEPT] happy: a found offering is offered through the four steps of the offer wizard, its environments included', async ({ page }) => {
    await open(page, '#/build/offer/s3-bucket?accept=1', { as: 'pat' }); // team platform offers it (flow audit C1)
    await expect(page, 'the old address lands on the wizard, the found offering picked').toHaveURL(/#\/build\/new\?goal=offer&step=1&use=found%3As3-bucket/, { timeout: 15_000 });
    await expect(page.getByRole('dialog'), 'no drawer of its own').toHaveCount(0);
    await expect(view(page).locator('.cf-card.on [data-cfpick="found|s3-bucket"]'), 'picked in the wizard').toBeVisible({ timeout: 15_000 });
    await expect(view(page).locator('#cf-live, [aria-live]').first()).toContainText('Step 1 of 4');
    for (const step of [1, 2]) { await view(page).locator(`[data-cfnext="${step}"]`).click(); await settled(page); }
    await expect(page, 'Where and who').toHaveURL(/step=3/);
    await expect(view(page).locator('#cf-av-h'), 'the environments step the drawer lacked').toHaveText('Environments');
    await view(page).locator('[data-cfnext="3"]').click(); await settled(page);
    await expect(page, 'Review and publish').toHaveURL(/step=4/);
    const pub = view(page).locator('[data-cf-publish]');
    await view(page).locator('[data-cf-review]').filter({ visible: true }).first().click().catch(() => {});
    await expect(pub, 'the one Review and publish').toBeVisible({ timeout: 15_000 });
    await publishes(page, pub);
    await expect(view(page).locator('.cf-result[role=status][data-cf-result="Published"]'), 'it ends published, read back').toBeVisible({ timeout: 15_000 });
  });

  test('[UC-OFFER-ACCEPT] edge: The catalog offers a found XRD through the wizard, which lists it once and picks it', async ({ page }) => {
    await open(page, '#/build/catalog?open=bring-in');
    const offer = view(page).locator('[data-bk-accept="sqs-queue"]');
    await expect(offer).toHaveAttribute('href', '#/build/new?goal=offer&step=1&use=found%3Asqs-queue');
    await offer.click(); await settled(page);
    await expect(view(page).locator('[data-cfpick="found|sqs-queue"]'), 'listed once').toHaveCount(1);
    await expect(view(page).locator('.cf-card.on [data-cfpick="found|sqs-queue"]'), 'and picked').toBeVisible({ timeout: 15_000 });
  });

  test('[UC-OFFER-ACCEPT] edge: #706 a rename of the found offering is refused inline as its plan refuses it, and Keep editing returns to Where and who', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1&use=found%3As3-bucket', { as: 'pat' });
    await expect(view(page).locator('.cf-card.on [data-cfpick="found|s3-bucket"]')).toBeVisible({ timeout: 15_000 });
    const name = view(page).locator('[data-cff="name"]');
    await name.fill('my-bucket'); await name.press('Tab');
    await expect(view(page).locator('#cf-e-name'), 'refused inline with the plan\'s words').toContainText('offers s3-bucket, not my-bucket', { timeout: 15_000 });
    await name.fill('s3-bucket'); await name.press('Tab');
    await expect(view(page).locator('#cf-e-name')).not.toContainText('offers s3-bucket', { timeout: 15_000 });
    for (const step of [1, 2, 3]) { await view(page).locator(`[data-cfnext="${step}"]`).click(); await settled(page); }
    await expect(page, 'Review and publish').toHaveURL(/step=4/);
    await expect(view(page).locator('[data-cf-publish]')).toBeVisible({ timeout: 15_000 });
    await view(page).locator('[data-cf-keep]').click(); await settled(page);
    await expect(page, 'Keep editing returns to Where and who, never an empty review').toHaveURL(/step=3/);
    await expect(view(page).locator('[data-cf-empty]')).toHaveCount(0);
  });

  test('[UC-OFFER-ACCEPT] edge: #706 after Sign in again the publish ends on one result, and Publish is off while it runs', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1&use=found%3As3-bucket', { as: 'pat' });
    await expect(view(page).locator('.cf-card.on [data-cfpick="found|s3-bucket"]')).toBeVisible({ timeout: 15_000 });
    for (const step of [1, 2, 3]) { await view(page).locator(`[data-cfnext="${step}"]`).click(); await settled(page); }
    const pub = view(page).locator('[data-cf-publish]');
    await expect(pub).toBeVisible({ timeout: 15_000 });
    await pub.click();
    await expect(page.locator('#pacto-signin')).toBeVisible({ timeout: 15_000 });
    await expect(pub, 'no second Publish while the sign-in runs').toBeDisabled();
    await page.locator('#pacto-signin').getByRole('button', { name: /^Sign in again/ }).click();
    await expect(view(page).locator('.cf-result[role=status]'), 'one result').toHaveCount(1, { timeout: 15_000 });
    await expect(view(page).locator('[data-cf-publish]'), 'the result replaces Publish').toHaveCount(0);
  });
});
