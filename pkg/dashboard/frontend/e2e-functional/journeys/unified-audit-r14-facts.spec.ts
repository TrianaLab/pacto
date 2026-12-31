// Unified audit round 14, lane facts: regression journeys over the shared rules that fix each class. R14-01: an unknown
// or loading permission reads as loading, never as a refusal or view-only (kit/acting.ts mayOf), the empty fleet keeps
// answering who may act, and a door's add= intent waits for the answer. R14-03: a view-only person has nothing to decide
// or review (pkg/facts todo.decide, todo.review). R14-09: one fixture switch (?fixture=P4, ?long=1, ?scale=services:0).
// R14-11: the offer wizard's lists key each pick once (cfPickKey). The class detectors are
// kit/acting.unknown.property.test.ts, data/api/cfpick.keyed.property.test.ts, data/live.announce.property.test.ts,
// pkg/facts TestTodoViewOnlyDecidesNothing, examples/demo TestLongFixtureStretchesNames, TestCatalogListsHaveUniqueIDs,
// TestEveryOfferingOwnerHasAPersona and TestSourcesDownIsFleetLessConnected.
import { test, expect, settled, LIVE } from './lib';

const REFUSED = /cannot tell who may act|nothing is offered until it can/;

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the demo plays the empty fleet and its personas');

  test('[UC-HOME] edge: R14-01 an empty fleet never reads Alice as view-only', async ({ page }) => {
    await page.goto('?live=0&empty=1#/');
    await settled(page);
    // an empty organization draws its empty state in place of the lead (attention orgEmpty): the whole page is judged
    await expect(page.locator('#app')).toContainText('Nothing in Pacto yet');
    await expect(page.locator('#app')).not.toContainText('view-only');
    await expect(page.locator('[data-act-why]', { hasText: REFUSED })).toHaveCount(0);
  });

  test('[UC-HOME] edge: R14-03 a view-only person has nothing waiting for them to decide or review', async ({ page }) => {
    await page.goto('?live=0&as=val#/');
    await settled(page);
    await expect(page.locator('#home-lead')).toContainText('view-only');
    await expect(page.locator('section[aria-labelledby="mq-decide"] li.mq-i, section[aria-labelledby="mq-review"] li.mq-i')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^(Approve|Review|Withdraw)\b/ })).toHaveCount(0);
  });
});

test.describe('UC-OFFER-REQUEST', () => {
  test.skip(LIVE, 'the demo fleet offers cache');

  test('[UC-OFFER-REQUEST] edge: R14-01 a Request from Offerings adds the offering once who may act has loaded', async ({ page }) => {
    await page.goto('?live=0#/services/payments-worker?edit=1&add=cache&from=offerings');
    await settled(page);
    await expect(page.getByText(/still reading who may act on payments-worker/)).toHaveCount(0, { timeout: 15_000 });
    await expect(page.getByText(/No changes yet/)).toHaveCount(0);
  });

  test('[UC-OFFER-REQUEST] edge: R14-09 the long-names fixture opens under ?fixture=P4 with 63-character offering names', async ({ page }) => {
    // the fixture's first offering: 63 characters, the schema's longest name (source_scale.go scaleName)
    const name = 'offering-with-a-long-name-with-a-long-name-with-a-long-nam-0001';
    await page.goto(`?live=0&fixture=P4#/offerings/${name}`);
    await settled(page);
    await expect(page.locator('h1')).toContainText(name, { timeout: 30_000 });
  });
});

test.describe('UC-OFFER-AUTHOR', () => {
  test.skip(LIVE, 'the demo fleet holds several found XRDs');

  test('[UC-OFFER-AUTHOR] edge: R14-11 the offer wizard opens on every step with no duplicate-key crash', async ({ page }) => {
    for (const step of [1, 2, 3, 4]) {
      await page.goto(`?live=0#/build/new?goal=offer&step=${step}`);
      await settled(page);
      await expect(page.getByText(/This page could not load|each_key_duplicate/)).toHaveCount(0);
    }
  });
});
