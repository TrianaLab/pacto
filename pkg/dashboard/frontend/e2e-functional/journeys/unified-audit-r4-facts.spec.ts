// Unified audit round 3, lane facts (one resolved read model): one regression journey per finding, each over the shared
// rule that fixes its class, and the next step a person takes after it. The class detectors are unit and property tests
// (data/status, figures, metrics, stageOps, goals, kit/pageState, views/home/cause.registry) and the cross-route
// e2e-functional/r4-facts-figs.mjs.
import { test, expect, settled, LIVE } from './lib';

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the demo fleet names the people and figures');

  test('[UC-HOME] edge: W11 the Home badge stays on the reader\'s own work under Everything and a lens', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    const badge = page.locator('#nav-att[data-fig="todo.own"]');
    const mine = await badge.textContent();
    for (const at of ['#/?show=all', '#/?show=all&lens=security', '#/delivery?show=all', '#/metrics/runs?metric=promotions&window=90']) {
      await page.goto(`?live=0${at}`);
      await settled(page);
      await expect(badge, `badge on ${at}`).toHaveText(mine ?? '');
    }
  });

  test('[UC-HOME] edge: W12 the to-do sum states the sum of its parts, and a slice reads against Your work', async ({ page }) => {
    await page.goto('?live=0#/services/payments-batch');
    await settled(page);
    const sum = page.locator('#mq-sum');
    await expect(sum).toBeVisible();
    // the Fix part is said in its population's words (attention sumSaid): '1 thing you can fix'
    const m = (await sum.textContent())!.match(/To decide (\d+) \+ (\d+) things? you can fix \+ Review (\d+) = (\d+)/)!;
    expect(+m[1] + +m[2] + +m[3]).toBe(+m[4]);
    const own = await page.locator('#nav-att').textContent();
    if (+m[4] < +(own ?? 0)) await expect(sum).toContainText(`of your ${own}`);
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test.skip(LIVE, 'the demo fleet holds the readiness finding');

  test('[UC-EXPLAIN-CAUSE] edge: W13 a drill names its finding in words, never a glyph, and its next step opens a control that exists', async ({ page }) => {
    await page.goto('?live=0#/delivery');
    await settled(page);
    await page.goto('?live=0#/services/chargebacks-service?drill=checks%3Achargebacks-service%3Areadiness');
    await settled(page);
    const h = page.locator('.drill h2, .drill h1').first();
    await expect(h).not.toContainText('▲');
    await expect(h).not.toContainText('✕');
    const next = page.locator('.dcause [data-dc-next]').first();
    await expect(next).toBeVisible();
    await expect(page.locator('.dcause .dc-next')).not.toContainText('use Fix below');
    await expect(page.locator('.dcause .dc-next')).not.toContainText('run pacto ci');
    const href = await next.getAttribute('href');
    expect(href).not.toBe(await page.evaluate(() => location.hash.split('?')[0]));
    // the next step: it opens the editor or the page it names
    await next.click();
    await settled(page);
    await expect(page).not.toHaveURL(/[?&]drill=/);
  });
});

test.describe('UC-DAY2-OP', () => {
  test.skip(LIVE, 'the demo holds a paused and a frozen Stage');

  test('[UC-DAY2-OP] edge: W21 a paused Stage names what holds it and its release, and offers no Promote', async ({ page }) => {
    await page.goto('?live=0#/stages/pay-agent/prod-us');
    await settled(page);
    await expect(page.locator('[data-st-hold="paused"]')).toContainText('Paused');
    await expect(page.locator('[data-st-release]')).toContainText('Resume');
    await expect(page.locator('[data-op^="promote|"]')).toHaveCount(0);
  });

  test('[UC-DAY2-OP] edge: W21 an address cannot open an operation the Stage rules out, and Freeze asks its reason', async ({ page }) => {
    await page.goto('?live=0#/stages/payments-service/prod?op=resume');
    await settled(page);
    await expect(page.locator('[role=dialog] h2')).toHaveCount(0);
    await expect(page.locator('[data-op-miss]')).toContainText('does not apply');
    await page.locator('[data-op^="pause|"]').first().click();
    await expect(page.locator('[role=dialog] input[data-opf=reason]')).toBeVisible();
  });
});

test.describe('UC-DAY2-OP palette', () => {
  test.skip(LIVE, 'the demo holds payments-service\'s Stages');

  test('[UC-DAY2-OP] edge: W21 the palette\'s Restart opens on the Stage page, the one page that operates it', async ({ page }) => {
    await page.goto('?live=0#/');
    await settled(page);
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('restart payments-service');
    const opt = page.locator('#sres [role=option][data-h^="#/stages/payments-service/"]').first();
    await expect(opt).toBeVisible();
    await opt.click();
    await settled(page);
    await expect(page).toHaveURL(/#\/stages\/payments-service\/[^?]+/);
    await expect(page.locator('[role=dialog] h2')).toContainText('Restart');
  });
});

test.describe('UC-OFFER-REQUEST', () => {
  test.skip(LIVE, 'the demo person\'s services ask for offerings');

  test('[UC-OFFER-REQUEST] happy: W19 My requests is one page, linked from Offerings, each row opening its request', async ({ page }) => {
    await page.goto('?live=0#/offerings');
    await settled(page);
    await page.locator('[data-goal="my-requests"] a').click();
    await settled(page);
    await expect(page.locator('h1')).toHaveText('Your requests');
    const first = page.locator('[data-my-requests] a').first();
    await expect(first).toBeVisible();
    await first.click();
    await settled(page);
    await expect(page).toHaveURL(/#\/offerings\/requests\/[^?]+/);
  });

  test('[UC-OFFER-REQUEST] edge: W12 the offering counts sum to the declared total, what Pacto found counted apart', async ({ page }) => {
    await page.goto('?live=0#/offerings');
    await settled(page);
    const said = (await page.locator('[data-off-counts]').textContent()) ?? '';
    const m = said.match(/(\d+) of the (\d+)/);
    // the Not available to you fold counts the rest: the declared ones you cannot add and what Pacto found (offerings.notAvailable)
    if (m) await expect(page.locator('[data-fig="offerings.notAvailable"]')).toContainText(`${+m[2] - +m[1]} offering`);
  });
});
