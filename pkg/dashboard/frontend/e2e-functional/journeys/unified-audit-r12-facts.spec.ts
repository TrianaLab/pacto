// Unified audit round 12, lane facts: one regression journey per finding, each over the shared rule that fixes its class
// (the stale-while-revalidate facts client, person.may as the one permission, one served fact per count, one step record,
// the page's one Showing state), and the next step a person takes after it. The class detectors are the unit and
// property tests data/fact.swr.test.ts, kit/acting.guard.property.test.ts, kit/TodoRail.calm.test.ts,
// views/delivery/showing.arch.test.ts and the Go tests in pkg/facts and examples/demo.
import { test, expect, settled, LIVE } from './lib';

const tick = (page: import('@playwright/test').Page) => page.evaluate(() => (window as unknown as { __liveTick: (c: boolean) => void }).__liveTick(true));

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the demo fleet names the people and figures');

  test('[UC-HOME] edge: R12-01 Alice and her To decide stay resolved through every refresh: never view-only, never Decide 0', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    const lead = page.locator('#home-lead');
    await expect(lead).not.toContainText('view-only');
    const decide = page.locator('[data-decide-n]');
    // its first served answer (loading draws no figure value)
    await expect(decide).toHaveAttribute('data-fig-value', /^[1-9]\d*$/);
    const first = await decide.getAttribute('data-fig-value');
    for (let i = 0; i < 6; i++) {
      await tick(page);
      // synchronously after the refresh, before any answer lands: the last value stays drawn
      await expect(lead).not.toContainText('view-only');
      await expect(lead).not.toContainText('Nothing to do');
      await expect(decide).toHaveAttribute('data-fig-value', first!);
      await expect(page.locator('[data-act-why]', { hasText: 'has not read which team owns it' })).toHaveCount(0);
    }
    // the next step: a Review row opens its decision, where Approve is decided at render (no click-time refusal)
    await page.locator('[data-mq-review]').first().click();
    await settled(page);
    await tick(page);
    await expect(page.locator('[data-act-why]', { hasText: /view-only|has not read which team owns it/ })).toHaveCount(0);
  });

  test('[UC-HOME] edge: R12-02 an empty To do part says Nothing only from a served zero, never while it reads', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    for (const verb of ['decide', 'fix', 'review']) {
      const calm = page.locator(`[data-todo-calm="${verb}"]`);
      if (await calm.count()) await expect(page.locator(`#mq-${verb} [data-fig-value]`).first()).toHaveAttribute('data-fig-value', '0');
    }
    await tick(page);
    await expect(page.locator('[data-todo-reading]')).toHaveCount(0);
  });
});

test.describe('UC-PROMOTE', () => {
  test.skip(LIVE, 'the demo fleet holds teams that share prod');

  test('[UC-PROMOTE] edge: R12-29 the prod panel lists only the Showing team\'s services', async ({ page }) => {
    // the panel's Services here heading reads its served fact first ('…' while it is read)
    const count = async (show: string) => {
      await page.goto(`?live=0#/delivery?focus=env:prod&show=${show}`);
      await settled(page);
      const h = page.locator('[data-fact="environment.services"]').first();
      await expect(h).toBeVisible();
      await expect(h).not.toHaveText('…');
      return page.locator('[data-env-stage]').count();
    };
    const all = await count('all');
    const mine = await count('payments');
    expect(mine).toBeGreaterThan(0);
    expect(mine).toBeLessThan(all);
    for (const s of await page.locator('[data-env-stage]').all()) await expect(s.locator('a.t1')).not.toHaveText(/^(orders-service|bookings-api)$/);
  });
});
