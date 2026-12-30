// #706 4.1, B7: the Changes tab is the one answer to "what would this change break". It opens on running in production →
// the next candidate from the service's one version list, leads with the consumers that break (owner and cluster each),
// draws the diff behind What changed, and takes an unpublished contract too; every approval links to it on its pair.
import { type Page } from '@playwright/test';
import { test, expect, open, view } from './lib';

const SVC = 'payments-service';
// the page region the Changes tab draws in (an agent's page keeps its own view region beside it)
const main = (page: Page) => page.locator('main');

test.describe('UC-CHECK-CHANGE', () => {
  test('[UC-CHECK-CHANGE] happy: the Changes tab opens on running in prod → the next candidate and leads with the consumers that break, owner and cluster each', async ({ page }) => {
    // pay-agent runs 1.0.0 in prod and test, and 1.1.0 is published, not running yet
    await open(page, '#/services/pay-agent/changes');
    await expect(main(page).locator('[data-chg="to"]')).toBeAttached({ timeout: 20_000 }); // a long list draws its own dropdown over the native one
    await expect(main(page).locator('#chg-next-h')).toHaveText('What would my next change break?');
    await expect(main(page).locator('[data-chg="to"] option:checked'), 'To is the next candidate').toContainText('published, not running yet');
    await expect(main(page).locator('[data-chg="from"] option:checked'), 'From runs').toContainText('runs in');
    const lanes = main(page).locator('[data-live="chg"] .vlanes'), sankey = main(page).locator('[data-live="chg"] svg').first();
    await expect(lanes).toBeVisible();
    const [l, k] = await Promise.all([lanes.boundingBox(), sankey.boundingBox()]);
    if (l && k) expect(l.y, 'the consumers come before the drawing').toBeLessThan(k.y);
    for (const chip of await main(page).locator('.vlane.vl-err .chipl').all()) {
      await expect(chip.locator('[data-owner]'), 'a consumer that breaks names its owner').toHaveText(/^· .+/);
      await expect(chip.locator('.more').first(), 'and where it runs').toHaveText(/ \/$/);
    }
    const diff = main(page).locator('[data-chg-diff]');
    if (await diff.count()) await expect(diff, 'the diff waits behind What changed').not.toHaveAttribute('open', '');
  });

  test('[UC-CHECK-CHANGE] happy: paste an unpublished contract and see who it breaks', async ({ page }) => {
    await open(page, `#/services/${SVC}/changes`);
    const fold = view(page).locator('[data-chg-paste]');
    await fold.locator('summary').click();
    // a contract that drops every interface: whoever calls it breaks
    await fold.locator('[data-chg="contract"]').fill(`pactoVersion: "2.0"\nservice:\n  name: ${SVC}\n  version: 99.0.0\n`);
    await fold.getByRole('button', { name: 'See who it breaks' }).click();
    await expect(page).toHaveURL(/[?&]contract=1/);
    await expect(view(page).locator('.chg-prop'), 'named as pasted, never as a published version').toContainText('pasted, not published', { timeout: 30_000 });
    await expect(view(page).locator('[data-live="chg"] .gate'), 'answered as a published one would be').toBeVisible();
    await expect(view(page).locator('[data-live="chg"] .vlanes')).toBeVisible();
  });
});

test.describe('UC-APPROVE', () => {
  test('[UC-APPROVE] happy: every approval links to the Changes tab on its pair', async ({ page }) => {
    await open(page, '#/delivery/decisions/pay-agent-promote-22');
    await view(page).locator('.dec-det > summary').click();
    const who = view(page).locator('.dec-det > p a', { hasText: 'Who breaks' });
    await expect(who).toHaveAttribute('href', /^#\/services\/[^/]+\/changes(\?compare=[^&]+\.\.[^&]+)?$/, { timeout: 20_000 });
    await who.click();
    await expect(page).toHaveURL(/#\/services\/[^/]+\/changes/);
    await expect(main(page).locator('[data-chg="to"]'), 'the tab answers who the waiting version breaks').toBeAttached({ timeout: 30_000 });
  });
});
