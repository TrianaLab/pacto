// Combine blocks into one offering (composable blocks Phase 11; maintainer, 2026-12-17: composing blocks from the
// dashboard, discoverable without help; use-cases.yaml UC-SERVICE-BUILD). In the service builder a person Shift-selects the
// blocks a service uses, Combine into one offering opens Offer something to teams at From blocks you combined, and
// publishing makes one block teams start from: a new service with a copy of each block, offered as a golden path.
import { type Page } from '@playwright/test';
import { test, expect, open, view, LIVE, signInAgain, api } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, name: string) => room(page).locator(`.iso-n[data-name="${name}"]`).last();
const names = (page: Page) => room(page).locator('.iso-n[data-key]').evaluateAll((gs) => gs.map((g) => (g as SVGGElement).dataset.name ?? ''));
// an item of the Add list, added: the name of the block it drew
const pal = async (page: Page, offering: string): Promise<string> => {
  const before = await names(page);
  await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill('');
  let added = '';
  await expect.poll(async () => (added = (await names(page)).find((n) => n && !before.includes(n)) ?? ''), { message: `${offering} is drawn` }).not.toBe('');
  return added;
};
// payments-webhooks: team payments (the demo's Alice), running in test and using no offering yet
const SVC = 'payments-webhooks', ENV = 'test';

test.describe('UC-SERVICE-BUILD combine', () => {
  test.skip(LIVE, 'the combine journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => { localStorage.removeItem('pacto-canvas-draft'); sessionStorage.removeItem('pacto-combine'); }); });

  test('[UC-SERVICE-BUILD] happy: combine three blocks of a service into one offering and offer it to teams', async ({ page }) => {
    // offering a block to teams is the platform team's to publish (Combined: ChangeFlow owner PLATFORM): Pat combines
    await open(page, `#/build/service/${SVC}?env=${ENV}`, { as: 'pat' });
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    // the rail says how before anything is selected, so the gesture is found without help
    await expect(view(page).locator('[data-cb-combine-hint]')).toContainText('Shift-click blocks to combine them');
    const blocks: string[] = [];
    for (const o of ['postgresql', 'objectstore', 'cache']) blocks.push(await pal(page, o));
    // Shift-click two, then Shift+Enter on the third: the keyboard selects the same way
    await named(page, blocks[0]).click({ modifiers: ['Shift'] });
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Shift-click one more block');
    await named(page, blocks[1]).click({ modifiers: ['Shift'] });
    await named(page, blocks[2]).focus(); await page.keyboard.press('Shift+Enter');
    const box = view(page).locator('[data-cb-combine-box]');
    await expect(box, 'the action appears with what it does in one line').toContainText('Combine makes the blocks you selected one block teams can request');
    await box.locator('[data-cb-combine]').click();
    await expect(page).toHaveURL(/goal=offer.*tab=combined/);
    const from = view(page).locator(`[data-cmb-from="${SVC}"]`);
    await expect(from.locator('h2')).toHaveText('From blocks you combined');
    await expect(from.locator('[data-cmb-blocks]')).toContainText(blocks[0]);
    await expect(from.locator('[data-cmb-defaults]')).toContainText('the defaults teams start from');
    await expect(from.locator('[data-cmb-open]')).toContainText('what teams fill');
    await from.locator('[data-cmb="name"]').fill('payments-stack');
    // the platform team owns what it offers, so Pat publishes it here (owned by payments it would wait in their Review)
    await from.locator('[data-cmb="owner"]').fill('platform');
    await view(page).locator('[data-cf-review]').click();
    // the Review stands in place of the form (no drawer): one change, said by its plan (plan.says), the new service, its
    // blocks and the golden path it offers
    const d = view(page).locator('.cf-sents').locator('xpath=..');
    await expect(d).toContainText('Create payments-stack');
    await expect(d).toContainText('Offer payments-stack to teams');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 30_000 });
    await d.locator('[data-cf-publish]').click(); await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 60_000 });
    // teams find it: the new block is a golden path new services start from (a template in the fleet)
    await expect.poll(async () => (await api(page, 'GET', '/api/fleet/entities?name=payments-stack&limit=5')).body?.entities?.[0]?.template, { message: 'payments-stack is a golden path', timeout: 30_000 }).toBe(true);
  });

  // offering to teams is the platform's to publish (draftOwner): a person off team platform reads who publishes it and the
  // served Next step names that team's Review, never "once published, the change is done" beside a Publish they may not press
  test('[UC-SERVICE-BUILD] edge: a combined block offered to teams by a person off team platform names team platform as its next step', async ({ page }) => {
    await open(page, `#/build/service/${SVC}?env=${ENV}`);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    const blocks: string[] = [];
    for (const o of ['postgresql', 'cache']) blocks.push(await pal(page, o));
    await named(page, blocks[0]).click({ modifiers: ['Shift'] });
    await named(page, blocks[1]).click({ modifiers: ['Shift'] });
    await view(page).locator('[data-cb-combine-box] [data-cb-combine]').click();
    const from = view(page).locator(`[data-cmb-from="${SVC}"]`);
    await from.locator('[data-cmb="name"]').fill('alice-stack');
    await view(page).locator('[data-cf-review]').click();
    const d = view(page).locator('.cf-sents').locator('xpath=..');
    await expect(d.getByText('Team platform reviews it in their Review'), 'the served next step names who publishes it').toBeVisible({ timeout: 30_000 });
    await expect(d.getByText('Pacto names no step after this one')).toHaveCount(0);
    await expect(d.locator('[data-cf-publish]')).toBeDisabled();
  });

  test('[UC-SERVICE-BUILD] edge: combine opened with nothing selected says how to select and opens the builder; one block is not enough', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1&tab=combined');
    const empty = view(page).locator('[data-cmb-empty]');
    await expect(empty).toContainText('Shift-click two or more of the blocks it uses');
    await empty.locator('[data-cmb-open]').click();
    await expect(page).toHaveURL(/#\/build\/service\?combine=1/);
    await open(page, `#/build/service/${SVC}?env=${ENV}&combine=1`);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-msg]')).toContainText('then choose Combine into one offering');
    const db = await pal(page, 'postgresql');
    await named(page, db).click({ modifiers: ['Shift'] });
    await expect(view(page).locator('[data-cb-combine-box]'), 'one block combines nothing').toHaveCount(0);
    // the service itself is no block to combine, and Escape clears the selection
    await named(page, SVC).click({ modifiers: ['Shift'] });
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Combine takes the blocks a service uses');
    await page.keyboard.press('Escape');
    await expect(view(page).locator('[data-cb-msg]')).toContainText('The selection to combine is cleared');
  });

  // the combine hint makes the Add list taller: on a short window the header keeps its own height, so its line never
  // crowds the builder below it (too-close, header.cb-head 8px from div.cb-app at 1280)
  test('[UC-SERVICE-BUILD] edge: on a short window the combine hint never squeezes the builder\'s header', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 600 });
    await open(page, `#/build/service/${SVC}?env=${ENV}`);
    await expect(view(page).locator('[data-cb-combine-hint]')).toBeVisible({ timeout: 30_000 });
    const head = view(page).locator('.cb-head');
    expect(await head.evaluate((h) => h.scrollHeight - h.clientHeight), 'the header holds its content').toBeLessThanOrEqual(1);
    const gap = await view(page).locator('.cb-app').evaluate((a, hb) => a.getBoundingClientRect().top - hb, await head.evaluate((h) => h.getBoundingClientRect().bottom));
    expect(gap, 'the gap to the builder').toBeGreaterThanOrEqual(12);
  });
});
