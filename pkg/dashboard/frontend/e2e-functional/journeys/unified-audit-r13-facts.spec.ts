// Unified audit round 13, lane facts: regression journeys over the shared rules that fix each class. R13-01: every
// permission is asked of the object (kit/acting.ts ObjRef, person.may @<ref>, pkg/facts ObjectOwner), so an owner page
// never reads "has not read which team owns it" and no refusal is unnamed. R13-03: a stepper ticks only served records.
// The class detectors are data/fact.swr.test.ts, kit/acting.controls.arch.test.ts (no op or confirm Act passes an owner),
// pkg/facts TestObjectOwnerEveryObject and examples/demo TestEveryObjectOwnerReadsOnce.
import { test, expect, settled, LIVE } from './lib';

const tick = (page: import('@playwright/test').Page) => page.evaluate(() => (window as unknown as { __liveTick: (c: boolean) => void }).__liveTick(true));
const NO_OWNER = /has not read which team owns it|cannot tell who may act on it,/;

test.describe('UC-OWNERS', () => {
  test.skip(LIVE, 'the demo fleet names the owners');

  test('[UC-OWNERS] edge: R13-01 an owned service is never refused for an unread owner, through every refresh', async ({ page }) => {
    await page.goto('?live=0#/services/fee-calculator');
    await settled(page);
    for (let i = 0; i < 4; i++) {
      await tick(page);
      await expect(page.locator('[data-act-why]', { hasText: NO_OWNER })).toHaveCount(0);
      await expect(page.locator('button[data-act]').and(page.locator(`[title*="has not read which team owns it"]`))).toHaveCount(0);
    }
    // the next step: Change owner's review says who publishes from the same answer as its Publish button
    await page.goto('?live=0#/services/fee-calculator?edit=owner');
    await settled(page);
    const who = page.locator('[data-cf-who]');
    if (await who.count()) {
      const publish = page.locator('[data-cf-publish]');
      if (/^You\./.test((await who.textContent()) ?? '')) await expect(publish).not.toHaveAttribute('aria-describedby', /.+/);
    }
  });

  test('[UC-OWNERS] edge: R13-01 the New service door names its object when Pacto cannot tell', async ({ page }) => {
    await page.goto('?live=0&fail=1#/');
    await settled(page);
    await expect(page.locator('[data-act-why]', { hasText: NO_OWNER })).toHaveCount(0);
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test.skip(LIVE, 'the demo fleet has no cluster named no-such');

  test('[UC-ADD-CLUSTER] edge: R13-03 an address alone ticks no join step', async ({ page }) => {
    await page.goto('?live=0#/build/path/clusters/add?cl=no-such');
    await settled(page);
    await expect(page.locator('.join-life li')).toHaveCount(4);
    await expect(page.locator('.join-life li', { hasText: '✓' })).toHaveCount(0);
    await expect(page.locator('.join-life li[aria-current=step]')).toHaveText('Requested');
  });
});
