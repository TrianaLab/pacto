// Unified audit round 4 fixes, lane shell: one regression journey per finding, each over the shared rule that fixes its
// class (R4-17 RC52, R4-21 RC15, R4-24 RC42, R4-26 RC24, R4-39 RC63), walking the next step a person takes after it.
import { test, expect, open, view } from './lib';

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] edge: R4-17 the Join link opens its page with no ignored-parameter notice', async ({ page }) => {
    await open(page, '#/build/path/clusters/add?cl=staging-west');
    await expect(view(page).locator('h1')).toBeVisible({ timeout: 15_000 });
    await page.waitForTimeout(1800);
    await expect(view(page).locator('[data-unknown-params]')).toHaveCount(0);
  });
});

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: R4-17 a digest the Audit log has not is said, and the notice leaves with the next address', async ({ page }) => {
    await open(page, '#/audit?focus=sha256:deadbeef');
    const note = view(page).locator('[data-refused-param="focus"]');
    await expect(note).toBeVisible({ timeout: 15_000 });
    await note.locator('a').click();
    await expect(page).not.toHaveURL(/focus=/);
    await expect(view(page).locator('[data-refused-param]')).toHaveCount(0);
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: R4-17 unfiltered run records show their default as a visible filter', async ({ page }) => {
    await open(page, '#/metrics/runs');
    // a select draws as the kit's combobox (its native select hidden under it): the visible control is the combobox
    await expect(view(page).locator('[data-runs-metric]').getByRole('combobox')).toBeVisible({ timeout: 15_000 });
  });
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] edge: R4-17 a Settings tab Settings has not is the one not-found with its way back', async ({ page }) => {
    await open(page, '#/settings/bogus');
    await expect(view(page).locator('h1')).toContainText('Settings tab not found', { timeout: 15_000 });
    await view(page).getByRole('link', { name: 'Back to Settings' }).click();
    await expect(page).toHaveURL(/#\/settings$/);
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] edge: R4-21 connect <kind> and a verb with no object each open their own step', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('connect argo');
    await expect(page.locator('#sres [role=option]').first()).toContainText('Connect Argo CD', { timeout: 15_000 });
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#\/build\/path\/sources\/connect\?kind=argocd&step=2/);
  });
  test('[UC-SEARCH] edge: R4-26 Search for it on a missing object searches for its name', async ({ page }) => {
    await open(page, '#/teams/nope-team');
    await view(page).getByRole('button', { name: 'Search for it' }).click();
    await expect(page.locator('#sq')).toHaveValue('nope-team');
  });
});

test.describe('UC-GLOSSARY', () => {
  test('[UC-GLOSSARY] edge: R4-24 Learn more ends the as-of line and points at a published page; R4-39 the terminal fold is not a second Ask an agent', async ({ page }) => {
    await open(page, '#/');
    // R5-36 moved it to end the purpose line where a page has one (Home's): it stays in view on Home's My work too, at
    // every width (round 6 hid it there with the purpose line)
    const learn = view(page).locator('.ph .asof .learn, .purpose .learn').first();
    await expect(learn).toBeVisible({ timeout: 15_000 });
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(learn, 'Learn more stays in view on a phone').toBeVisible();
    await page.setViewportSize({ width: 1440, height: 900 });
    expect(await learn.getAttribute('href')).not.toMatch(/how-pacto-works|offer-to-teams|access-and-security/);
    await expect(view(page).locator('details.cli > summary', { hasText: 'Ask an agent' })).toHaveCount(0);
  });
});
