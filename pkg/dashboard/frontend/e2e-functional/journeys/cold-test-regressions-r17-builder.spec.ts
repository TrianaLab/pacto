// Cold test round 17 and unified audit round 1 (U28), the builder lane: every block of the service builder steps down,
// by one gesture (How is this made?, or H on the block), in place to its offering, its interface, its adapter and its
// producer and scope, each level named in plain words with the trail back to the service, and the same editors Offerings
// > Build reaches.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/build/service/${SVC}?env=${ENV}`;
const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, n: string) => room(page).locator(`.iso-n:is([data-name="${n}"], [data-name="${n}-2"])`).last();
const ready = async (page: Page) => { await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 }); };
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
// the editors of each level, the ones Offerings > Build reaches on the offering's How it is built
const EDITOR: Record<number, string> = { 3: '[data-iface-fields] [data-iff="name"]', 4: '[data-lv-part="4"] [data-bind-edit]', 5: '[data-lv-part="5"] [data-accounts-edit]' };
const SCREEN: Record<number, RegExp> = { 3: /\/interface(\?|$)/, 4: /\/adapter(\?|$)/, 5: /\/producer(\?|$)/ };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys draw into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => { if (!sessionStorage.getItem('r17')) { Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:')).forEach((k) => localStorage.removeItem(k)); sessionStorage.setItem('r17', '1'); } }); });

  test('[UC-SERVICE-BUILD] happy: U28 from a block of the service builder, How is this made? reaches levels 2 to 5, each its own screen named in plain words, and the trail leads back', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const step = view(page).locator('[data-cb-stepdown="1"]');
    await expect(step).toContainText(`Here you set how ${SVC} uses postgresql.`);
    await expect(step).toContainText('One level down, the offering');
    await expect(step, 'no level number (round 17 C7)').not.toContainText(/Level \d/);
    await step.locator('[data-cb-stepdown-go]').click(); await settled(page);
    const want: [number, string][] = [[2, 'offering'], [3, 'interface'], [4, 'adapter'], [5, 'producer and scope']];
    for (const [n, word] of want) {
      await expect(view(page).locator(`.crumb [data-bk-level="${n}"]`)).toHaveText(`Here: the ${word}`, { timeout: 30_000 });
      await expect(view(page).locator('.crumb a', { hasText: SVC }), 'the trail leads back to the service').toBeVisible();
      const here = view(page).locator(`[data-cb-stepdown="${n}"]`);
      await expect(here).toContainText(`The ${word}:`);
      if (n > 2) {
        // W3 P3: each level below the offering is its own screen, its own address and one level root
        await expect(page).toHaveURL(SCREEN[n]);
        await expect(view(page).locator('[data-level]')).toHaveAttribute('data-level', String(n));
        await expect(view(page).locator(EDITOR[n]).first(), `level ${n} has its one editor in place`).toBeVisible();
      }
      if (n < 5) { await expect(here).toContainText(`One level down, the ${want[n - 1][1]}`); await here.locator('[data-cb-stepdown-go]').click(); await settled(page); }
      else await expect(here).toContainText('The deepest level.');
    }
    // R5-26: the trail is the path taken, the service's page then its Edit: Edit leads back into the builder
    await view(page).locator('.crumb a', { hasText: /^Edit$/ }).click(); await settled(page);
    await ready(page);
  });

  test('[UC-SERVICE-BUILD] edge: U28 the keyboard path, H on a focused block, opens the same level as How is this made?', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const href = await view(page).locator('[data-cb-stepdown-go]').getAttribute('href');
    await view(page).locator('[data-cb-pq]').focus(); // keyboard focus arrives on the block afresh
    await named(page, 'postgresql').focus();
    await expect(room(page).locator('.iso-tip')).toContainText('Press H for how it is made');
    // a letter typed into a field a moment ago is no shortcut (lib/live.svelte.ts TYPED_LATELY): the person has stopped typing
    await page.waitForTimeout(1600);
    await page.keyboard.press('h'); await settled(page);
    expect(await page.evaluate(() => location.hash)).toBe(href);
    await expect(view(page).locator('.crumb [data-bk-level="2"]')).toBeVisible({ timeout: 30_000 });
  });

  test('[UC-SERVICE-BUILD] edge: r17 C1 a certificate attached to the database shows, right away in its own panel, what changes for the app: what Pacto delivers and what you add', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    const pick = view(page).locator('[data-cb-choice="postgresql"]');
    if (await pick.count()) await pick.click();
    // the panel that opens right after attaching, and the certificate's own panel, both draw the one list
    const gets = view(page).locator('[data-cb-appgets="postgresql"]');
    const says = async () => {
      await expect(gets).toHaveAttribute('open', '');
      await expect(gets.locator('[data-cb-conn-pacto]')).toBeVisible({ timeout: 20_000 });
      await expect(gets.locator('[data-cb-conn-tls] [data-cb-tls-you]'), 'the manual step shows at attach, never only on reopening the connection').toBeVisible({ timeout: 20_000 });
      await expect(gets.locator('[data-cb-tls-vars]')).toContainText('Pacto does not edit your workload');
    };
    await says();
    await named(page, 'postgresql-certificate').click();
    await says();
  });

  test('[UC-SERVICE-BUILD] edge: r17 M2 a click on a block\'s name selects the block, never the connection drawn under it', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    for (const n of [SVC, 'postgresql']) {
      const b = await named(page, n).locator('g.pl rect').first().boundingBox();
      if (!b) throw new Error(`no name drawn on ${n}`);
      await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
      await expect(view(page).locator('[data-cb-paneltitle]')).toContainText(n);
      await view(page).locator('[data-cb-back]').click();
    }
  });

  test('[UC-SERVICE-BUILD] edge: r17 C14 a published service\'s lifecycle action has one home, its page\'s More, which the builder links to', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await named(page, SVC).click();
    // R17-12 (RC101, 1a399f8ff4): one home per action; the builder draws no second removal, it links to the page
    await expect(view(page).locator(`.cb-blkacts [data-del^="retire:${SVC}@"]`)).toHaveCount(0);
    const home = view(page).locator('.cb-blkacts [data-cb-remove-home]');
    await expect(home).toBeVisible({ timeout: 20_000 });
    await home.click();
    await expect(page).toHaveURL(new RegExp(`#/services/${SVC}$`));
    await view(page).locator('.ph-more > button').click();
    await expect(page.locator(`[data-del^="retire:${SVC}@"]`).filter({ visible: true }).first()).toHaveText(/^(Remove service|Retire version \S+)$/);
  });

  // U28 goal divergence: "change how the database is made" has two entries, the service builder's step down and Build >
  // The catalog; both land on the one Build page of the offering with the same editors, never a second editor
  test('[UC-SERVICE-BUILD] edge: U28 changing how the database is made from the service builder lands where Build > The catalog does, with the same editors', async ({ page }) => {
    // the editors drawn once the page settles: the offering's own level, its defaults and its Edit defaults
    const read = () => view(page).locator('[data-offer-defaults] [data-od-edit], [data-offer-defaults]').evaluateAll((l) => l.map((e) => [...e.attributes].filter((a) => /^data-(od-edit|offer-defaults)$/.test(a.name)).map((a) => `${a.name}=${a.value}`).join(' ')).sort());
    const editors = async () => { await expect(view(page).locator('[data-offer-defaults]')).toBeVisible({ timeout: 30_000 }); await settled(page); let was: string[] = [], now = await read(); for (let i = 0; i < 20 && JSON.stringify(was) !== JSON.stringify(now); i++) { await page.waitForTimeout(750); was = now; now = await read(); } return now; };
    const path = () => page.evaluate(() => location.hash.split('?')[0]);
    await open(page, '#/services/subscriptions?edit=1&focus=database');
    const go = view(page).locator('[data-cb-stepdown-go]');
    await expect(go).toBeVisible({ timeout: 30_000 });
    const off = await go.getAttribute('data-cb-stepdown-go');
    await go.click(); await settled(page);
    const fromBuilder = [await path(), await editors()];
    await open(page, '#/build/catalog?table=1');
    await view(page).locator(`[data-bk-off="${off}"] a`).click(); await settled(page);
    await view(page).locator('.tabs a', { hasText: 'How it is built' }).click(); await settled(page);
    expect([await path(), await editors()]).toEqual(fromBuilder);
    expect(fromBuilder[0]).toBe(`#/build/offer/${off}`);
  });
});
