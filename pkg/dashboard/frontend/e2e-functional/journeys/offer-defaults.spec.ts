// W3 P3 (#706 4.2, D2): the platform engineer's persona (5.3). Offer to teams from an interface: Choices sets the
// offering's default and limit for each field, once and in each environment, and a value that widens the interface is
// refused at its field by the plan; Where and who picks the environments; the offering and its availability publish as one
// set. Its page shows the defaults at its own level, and Works in the environments picked. A team's claim past the limit
// is refused with the limit as closest (internal/app TestBindingWritesTheOfferingOverlay).
import { test, expect, open, view, settled, signInAgain, offerFromInterface, LIVE } from './lib';

const NAME = 'pg-teams';

test.describe('UC-OFFER-AUTHOR', () => {
  test.skip(LIVE, 'the demo tab publishes into its own registry');

  test('[UC-OFFER-AUTHOR] happy: D2 Offer to teams sets defaults and limits per environment, refuses a wider default at its field and publishes with every environment', async ({ page }) => {
    const picked = await offerFromInterface(page, NAME, async () => {
      // Choices: the interface's fields, one line each, with the offering's default, limit and whether teams see it
      const storage = view(page).locator('[data-ovc-field="storageGi"]');
      await expect(storage).toBeVisible({ timeout: 20_000 });
      // a default past the interface's own limit (500 GiB) would widen it: the plan refuses it at the field, in its words
      const def = storage.locator('[data-ovc-default="storageGi"]'), lim = storage.locator('[data-ovc-limit="storageGi"]');
      await def.fill('600'); await def.press('Tab');
      await expect(storage.locator('[data-ovc-refused="OverlayWidens"]'), 'the plan refuses a default that widens the interface').toBeVisible({ timeout: 20_000 });
      await expect(def).toHaveAttribute('aria-invalid', 'true');
      await expect(view(page).locator('[data-cfnext]'), 'Continue waits on the refusal').toBeDisabled();
      await def.fill('20'); await def.press('Tab');
      await lim.fill('100'); await lim.press('Tab');
      await expect(storage.locator('[data-ovc-refused]')).toHaveCount(0, { timeout: 20_000 });
      // each environment narrows further: 14 days of backups in prod
      await view(page).locator('[data-ovc-each]').check();
      const prod = view(page).locator('[data-ovc-env-default="prod:backupRetentionDays"]');
      if (await prod.count()) { await prod.fill('14'); await prod.press('Tab'); }
    });
    expect(picked.length, 'the path to production lists environments').toBeGreaterThan(0);
    // Review: environments were picked, so no OfferingAvailableNowhere warning
    await expect(view(page).locator('[data-cf-verdict]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cf-check="OfferingAvailableNowhere"]')).toHaveCount(0);
    await view(page).locator('[data-cf-publish]').click();
    await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // the offering's own level reads the defaults; Works in lists the environments picked
    await open(page, `#/build/offer/${NAME}?tab=built`, { as: 'pat' });
    await expect(view(page).locator('[data-od-line="storageGi"]').first()).toContainText('default 20, at most 100', { timeout: 30_000 });
    for (const e of picked) await expect(view(page).locator('#off-avail, [data-works-in]').first()).toContainText(e);
    // a team's claim past the limit is refused with the limit as closest: internal/app TestBindingWritesTheOfferingOverlay
    // holds it on the plan engine (the demo tab's block check reads every offering's parameters open, so it says nothing here)
  });

  test('[UC-OFFER-AUTHOR] edge: D2 Where and who with no environment warns before you publish that no team can claim it yet', async ({ page }) => {
    await offerFromInterface(page, `${NAME}-nowhere`, undefined, { envs: false });
    await settled(page);
    await expect(view(page).locator('[data-cf-check="OfferingAvailableNowhere"]'), 'Before you publish warns, never a silent Works in: unknown').toBeVisible({ timeout: 30_000 });
  });
});
