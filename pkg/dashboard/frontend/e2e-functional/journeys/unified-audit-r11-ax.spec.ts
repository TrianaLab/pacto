// Unified audit round 10 findings fixed by lane ax in round 11: one regression journey per finding, each over the shared
// rule that fixes its class, walking the next step a person takes after it.
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-APPROVE', () => {
  test('[UC-APPROVE] edge: R10-03 a paused Stage offers no Approve; its decision says the pause and offers no decision', async ({ page }) => {
    test.skip(LIVE, 'the paused Stage (pay-agent in prod-us) is the browser demo\'s');
    await open(page, '#/stages/pay-agent/prod-us');
    const v = view(page);
    await expect(v.locator('[data-st-hold="paused"]'), 'the Stage says it is paused').toBeVisible({ timeout: 20_000 });
    await expect(v.locator('[data-st-decide]'), 'the header offers no Approve on a paused step').toHaveCount(0);
    // the next step: the decision it links to says the pause and offers no Approve either (delivery_step.go heldActions)
    const why = v.locator('[data-st-decision]');
    if (await why.count()) {
      await why.click();
      await settled(page);
      await expect(view(page), 'the decision says the step is paused').toContainText('Paused');
      await expect(view(page).locator('[data-act^="approve:"]'), 'the decision offers no Approve').toHaveCount(0);
    }
  });
});
