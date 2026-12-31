// Combine blocks into one offering (#706 W3 P4, decision D3; spec 5.3, the platform engineer's step 3; use-cases.yaml
// UC-SERVICE-BUILD). On a service the builder's Combine mode stands in the address, so its banner survives a reload;
// Select blocks ticks blocks with checkboxes, Combine N blocks opens the result, and publishing makes one composed
// offering whose parts are the blocks, planned as `pacto block plan offering/<name> --set parts=[...]` plans it.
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

  // the platform engineer (spec 5.3): pat, team platform, publishes the offering it makes
  test('[UC-SERVICE-BUILD] happy: combine three blocks of a service into one composed offering and publish it', async ({ page }) => {
    await open(page, `#/build/service/${SVC}?env=${ENV}`, { as: 'pat' });
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    // Combine is a mode the address holds: its banner shows and survives a reload
    await view(page).locator('[data-cb-combine-mode]').click();
    await expect(page).toHaveURL(/combine=1/);
    const bar = view(page).locator('[data-cb-combine-box]');
    await expect(bar.locator('[data-cb-combine-banner]')).toHaveText('Combine: select the blocks to make one offering');
    await page.reload();
    await expect(view(page).locator('[data-cb-combine-banner]'), 'the mode survives a reload').toBeVisible({ timeout: 30_000 });
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    const blocks: string[] = [];
    for (const o of ['postgresql', 'objectstore', 'cache']) blocks.push(await pal(page, o));
    // Select blocks: a checkbox per block, the keyboard path beside a plain click on a box
    await view(page).locator('[data-cb-select]').click();
    await view(page).locator(`[data-cb-pick="${blocks[0]}"]`).check();
    await view(page).locator(`[data-cb-pick="${blocks[1]}"]`).check();
    await named(page, blocks[2]).click();
    await expect(view(page).locator(`[data-cb-pick="${blocks[2]}"]`), 'a plain click ticks the block too').toBeChecked();
    const go = view(page).locator('[data-cb-combine]');
    await expect(go).toHaveText('Combine 3 blocks');
    await go.click();
    await expect(page).toHaveURL(/tab=combined/);
    const from = view(page).locator(`[data-cmb-from="${SVC}"]`);
    await expect(from.locator('[data-cmb-part]')).toHaveCount(3);
    // a taken name is refused inline: postgresql is an offering already
    const nm = from.locator('[data-cmb="name"]');
    await nm.fill('postgresql');
    await expect(from.locator('[data-cmb-bad]')).toContainText('postgresql', { timeout: 15_000 });
    await nm.fill('payments-stack');
    await expect(from.locator('[data-cmb-bad]')).toBeHidden({ timeout: 15_000 });
    await expect(from.locator('[data-cmb-head]')).toHaveText('payments-stack');
    await view(page).locator('[data-cf-review]').click();
    // Review is the plan of one offering change with parts: its contract shows the parts and the version it writes
    const d = view(page).locator('.cf-sents').locator('xpath=..');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cf-yaml]').first()).toContainText('parts:');
    await d.locator('[data-cf-publish]').click(); await signInAgain(page);
    const done = view(page).locator('[data-cf-result="Published"]');
    await expect(done).toBeVisible({ timeout: 60_000 });
    await expect(done).toContainText('Published payments-stack 1.0.0');
    // teams find it in the catalog: an offering they may request
    await expect.poll(async () => (await api(page, 'GET', '/api/fleet/entities?kinds=offering&name=payments-stack&limit=5')).body?.entities?.[0]?.label, { message: 'payments-stack is an offering', timeout: 30_000 }).toBe('payments-stack');
  });

  test('[UC-SERVICE-BUILD] edge: the result opened with nothing selected says how and opens the builder in Combine; one block is not enough; Cancel leaves the mode', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1&tab=combined');
    const empty = view(page).locator('[data-cmb-empty]');
    await expect(empty).toContainText('Select blocks');
    await empty.locator('[data-cmb-open]').click();
    await expect(page).toHaveURL(/#\/build\/service\?combine=1/);
    await open(page, `#/build/service/${SVC}?env=${ENV}&combine=1`);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-combine-banner]'), 'the banner survives arrival').toBeVisible();
    const db = await pal(page, 'postgresql');
    await view(page).locator('[data-cb-select]').click();
    await view(page).locator(`[data-cb-pick="${db}"]`).check();
    await expect(view(page).locator('[data-cb-combine]'), 'one block combines nothing').toBeDisabled();
    // the service itself is no block to combine: it has no checkbox and a click on it ticks nothing
    await expect(view(page).locator(`[data-cb-pick="${SVC}"]`)).toHaveCount(0);
    await view(page).locator('[data-cb-combine-cancel]').click();
    await expect(view(page).locator('[data-cb-combine-box]')).toHaveCount(0);
    await expect(page).not.toHaveURL(/combine=1/);
  });
});
