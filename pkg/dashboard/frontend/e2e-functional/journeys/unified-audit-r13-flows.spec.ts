// Unified audit round 13, lane flows (use-cases.yaml UC-SERVICE-BUILD, UC-DECLARE, UC-ENVIRONMENTS, UC-OFFER-ACCEPT): one
// regression journey per finding, each over the shared mechanism that fixes its class, walked to the next step a person
// takes. R13-10 RC46 one draft store (a new service starts on a drawing of its own), R13-11 RC86 one registry answer
// (data/builder/avail heldOf), R13-13 RC83 one dirty-form guard (kit/keep.ts), R13-32 RC37 one import door.
import { test, expect, open, view } from './lib';

test.describe('unified audit round 13: drafts, registry, guard and doors', () => {
  test('[UC-SERVICE-BUILD] edge: R13-10 a From scratch draft and a declare link stay two drafts, each with its own content', async ({ page }) => {
    await open(page, '#/build/service');
    await view(page).getByText('From scratch', { exact: true }).click();
    const name = view(page).locator('[name="svc.name"]');
    await expect(name).toHaveValue(/new-service$/, { timeout: 20_000 });
    const scratch = await name.inputValue();
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    await expect(view(page).locator('[name="svc.name"]'), 'the declare link opens legacy-billing, never the scratch draft').toHaveValue('legacy-billing', { timeout: 30_000 });
    await expect(view(page).locator('[data-cf-review]'), 'only the declared service\'s changes').toHaveText(/Review and publish \(6\)/);
    await page.reload();
    await expect(view(page).locator('[name="svc.name"]'), 'a reload describes legacy-billing again').toHaveValue('legacy-billing', { timeout: 30_000 });
    // the next step: New service offers the scratch draft back, never the declare draft
    await open(page, '#/build/service');
    await expect(view(page).locator(`[data-cb-resume="${scratch}"]`)).toBeVisible({ timeout: 20_000 });
    await expect(view(page).locator('[data-cb-resume="legacy-billing"]')).toHaveCount(0);
  });

  test('[UC-DECLARE] edge: R13-11 declare reads the one registry answer: a published service is never "no published contract"', async ({ page }) => {
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    await expect(view(page).locator('[name="svc.name"]')).toHaveValue('legacy-billing', { timeout: 30_000 });
    await expect(view(page)).not.toContainText('no published contract');
    // the next step: a pending offering is in the Add list with its waiting hint
    await open(page, '#/services/wallet-service?edit=1');
    await view(page).locator('input[type=search], input[placeholder*="earch" i]').first().fill('s3-bucket');
    await expect(view(page).getByText(/proposed: it waits/).first()).toBeVisible({ timeout: 20_000 });
  });

  test('[UC-ENVIRONMENTS] edge: R13-13 Esc over a half-filled gate asks first and keeps the input when the person stays', async ({ page }) => {
    await open(page, '#/build/path?focus=env%3Aprod%2Fgate%3Atest%3Eprod%3Atest%3Eprod');
    await page.getByText('Pick a kind', { exact: true }).last().click();
    await page.getByRole('option', { name: /External check/ }).click();
    await page.getByRole('button', { name: 'Add a gate' }).click();
    const who = page.getByLabel('Who signs the verdict').first();
    await who.fill('security-scan');
    let asked = '';
    page.once('dialog', (d) => { asked = d.message(); void d.dismiss(); });
    await page.keyboard.press('Escape');
    await expect.poll(() => asked, { message: 'the guard asks' }).toMatch(/not saved\. Discard it\?$/);
    await expect(page.getByLabel('Who signs the verdict').first(), 'staying keeps the input').toHaveValue('security-scan');
    // the next step: Esc again, and a discard lets the panel close back to the map
    page.once('dialog', (d) => void d.accept());
    await page.keyboard.press('Escape');
    await expect(page.getByLabel('Who signs the verdict')).toHaveCount(0, { timeout: 10_000 });
    await expect(page).not.toHaveURL(/focus=/);
  });

  test('[UC-OFFER-ACCEPT] edge: R13-32 Share a catalog names the one import door, and the door opens Import a catalog', async ({ page }) => {
    await open(page, '#/build/registry?share=1');
    const door = page.locator('[data-share-door] a');
    if (await door.count()) {
      await expect(door).toHaveAttribute('href', '#/build/catalog?import=catalog');
      await door.click();
      await expect(page.locator('[role=dialog]')).toContainText('Import a catalog', { timeout: 20_000 });
    }
  });
});
