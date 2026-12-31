// Unified audit round 3, lane shell: one regression journey per finding this lane fixed, each over the shared rule that
// fixes its class (W01 W03 W05 W11 W12 W13 W20 W21 W28 W29 W30 W38 W39, RC39 RC40).
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the identity switch and the demo people are the browser demo’s');

  test('[UC-HOME] edge: W05 a page key named as never changes who the tab acts as', async ({ page }) => {
    await page.goto('?live=0#/build/path/sources/connect?as=static');
    await settled(page);
    expect(await page.evaluate(() => (window as unknown as { __pactoAs?: string }).__pactoAs), 'a name that is no person is no identity').toBe('alice');
    await expect(page.locator('#user-btn')).not.toContainText('pay-agent');
  });

  test('[UC-HOME] edge: W05 a parameter another page reads is still reported as ignored here', async ({ page }) => {
    await open(page, '#/services/payments-service?dep=nope');
    await expect(view(page).locator('[data-unknown-params]'), 'the page says it ignored dep (R8-26: in words, the key kept on the element)').toHaveAttribute('data-unknown-params', 'dep', { timeout: 10_000 });
  });

  test('[UC-HOME] edge: W11 the Home badge counts my own to-dos whatever the page shows', async ({ page }) => {
    await open(page, '#/');
    const badge = page.locator('#nav-att');
    await expect(badge).toBeVisible({ timeout: 30_000 });
    const mine = await badge.textContent();
    await open(page, '#/?show=all');
    await expect(view(page).locator('#mq-sum')).toBeVisible({ timeout: 30_000 });
    await page.waitForTimeout(2_000);
    expect(await badge.textContent(), 'Everything widens the list, never the badge').toBe(mine);
  });

  test('[UC-HOME] edge: W12 a view-only person never reads a false sum', async ({ page }) => {
    await open(page, '#/', { as: 'val' });
    const sum = view(page).locator('#mq-sum');
    await expect(sum).toBeVisible({ timeout: 30_000 });
    const t = (await sum.textContent()) ?? '';
    const m = t.match(/^To decide (\d+) \+ (\d+) things? you can fix \+ Review (\d+) = (\d+)/);
    if (m) expect(+m[1] + +m[2] + +m[3], t).toBe(+m[4]);
    else expect(t).toContain('view-only');
  });

  test('[UC-HOME] edge: W29 W30 an old address says where it went', async ({ page }) => {
    await page.goto('?live=0#/delivery/autonomy');
    await settled(page);
    await expect(page.locator('[data-moved-from]')).toContainText('old one');
    // R8-09 (RC52): what each agent may do is changed in Settings > Agents
    await expect(page).toHaveURL(/#\/build\/path\/agents/);
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] edge: W20 a hyphen, a kind word and a verb all find their result', async ({ page }) => {
    await open(page, '#/');
    for (const [q, want] of [['break-glass', /settings|Emergency access/i], ['payments team', /payments/], ['restart payments', /Restart payments|payments/]] as const) {
      await page.keyboard.press('Control+k');
      const box = page.locator('#sq');
      await expect(box).toBeVisible();
      await box.fill(q);
      await expect(page.locator('#sres [role=option]').first(), q).toContainText(want, { timeout: 15_000 });
      await page.keyboard.press('Escape');
    }
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test('[UC-EXPLAIN-CAUSE] edge: W13 a drill never points at a Fix the dialog does not draw', async ({ page }) => {
    await open(page, '#/services/payments-service');
    const tile = view(page).locator('.strip4 .s4[data-drill]').first();
    test.skip(!(await tile.count()), 'no dimension with a cause in this demo build');
    await tile.click();
    const drill = page.locator('.dcause').first();
    await expect(drill).toBeVisible({ timeout: 20_000 });
    const text = (await drill.textContent()) ?? '';
    if (/Fix below/.test(text)) await expect(drill.locator('[data-fix], [data-dc-fix], [data-act^="accept:"]')).not.toHaveCount(0);
    expect(text).not.toMatch(/\bpacto (ci|cluster)\b/);
  });
});

test.describe('UC-EXTERNAL', () => {
  test.skip(LIVE, 'Take ownership signs with the browser demo’s simulated sign-in');
  test('[UC-EXTERNAL] edge: W01 a claimed external system reads claimed on Home too', async ({ page }) => {
    await open(page, '#/?fold=externals');
    const ext = view(page).locator('#ov-ext');
    await expect(ext).toBeVisible({ timeout: 30_000 });
    // every disc that names an owner in its title draws no Unclaimed mark
    for (const d of await ext.locator('.cdot').all()) {
      const t = (await d.getAttribute('title')) ?? '';
      if (/owned by \S/.test(t)) await expect(d.locator('.cu')).toHaveCount(0);
    }
  });
});
