import { test, expect } from '@playwright/test';
import { appReady } from './ready';
import { installServeInterceptor } from './graphServe';
import { revisionGraphUrl } from './graphFocus';
import { installMyWorkFixture } from './myWorkFixture';
import { loaded } from './layoutGate';

// Keyboard-only acceptance against the built WASM demo: global
// shortcuts behave (open/close overlays, never hijack typing), and the Operational Graph
// is fully operable by keyboard through the accessible relationships navigator (select a
// node/edge, open inspection, Escape closes and restores focus, full-detail link works).

test.describe('keyboard operability', () => {
  test('"/" opens the command palette outside an input (A4); Escape closes it', async ({ page }) => {
    await appReady(page);
    await page.keyboard.press('/');
    await expect(page.locator('.cp-panel')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('.cp-panel')).toHaveCount(0);
  });

  test('"/" typed inside an input stays literal text (no shortcut hijack)', async ({ page }) => {
    await appReady(page);
    await page.keyboard.press('/'); // open the palette so there is a focused input
    const input = page.locator('.cp-panel input');
    await expect(input).toBeFocused();
    await input.press('/');
    await expect(input).toHaveValue('/'); // the slash is text, not a re-trigger
    await page.keyboard.press('Escape');
  });

  test('Cmd/Ctrl-K opens the command palette; Escape closes it', async ({ page }) => {
    await appReady(page);
    await page.keyboard.press('ControlOrMeta+k');
    await expect(page.locator('.cp-panel')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('.cp-panel')).toHaveCount(0);
  });

  // A service focus is the fleet map (fleet-map.spec.ts covers its keyboard); a revision keeps the neighbourhood.
  test('the graph is discoverable and inspectable keyboard-only (node + edge + Escape restores focus)', async ({ page }) => {
    await page.goto(await revisionGraphUrl(page, 'payments-service'));
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    // The accessible relationships navigator is the keyboard model for the canvas. Open
    // it by keyboard (focus the disclosure summary and press Enter) as a keyboard user
    // would, then operate its node/edge controls.
    const summary = page.getByTestId('graph-textalt').locator('summary');
    await summary.focus();
    await page.keyboard.press('Enter');
    const nodeBtn = page.getByTestId('graph-node-item').first();
    await nodeBtn.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('graph-drawer')).toBeVisible();
    // A full-detail link is reachable by keyboard.
    await expect(page.getByTestId('graph-drawer').getByRole('link', { name: /full detail/i })).toBeVisible();
    // Escape closes the drawer and returns focus to the node control that opened it.
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('graph-drawer')).toHaveCount(0);
    await expect(nodeBtn).toBeFocused();
    // An edge is likewise selectable and opens the relationship inspection.
    const edgeBtn = page.getByTestId('graph-edge').first();
    await edgeBtn.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('graph-drawer')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('graph-drawer')).toHaveCount(0);
    await expect(edgeBtn).toBeFocused();
  });

  test('a folded team group opens from the keyboard and says what it holds', async ({ page }) => {
    await page.addInitScript(installServeInterceptor);
    await page.goto(await revisionGraphUrl(page, 'payments-service'));
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await page.evaluate(() => { (window as unknown as { __pactoMutate?: string }).__pactoMutate = 'many'; });
    await page.getByRole('button', { name: 'Refresh' }).click();
    const groups = page.getByTestId('graph-open-group');
    await expect(groups).toHaveCount(4, { timeout: 15_000 });
    // The group buttons sit under the one notice line; open it from the keyboard.
    await page.getByTestId('graph-notice').locator('summary').focus();
    await page.keyboard.press('Enter');
    const first = groups.first();
    await expect(first).toHaveAccessibleName(/^Open team-\d: 15 entities that use it$/);
    await first.focus();
    await page.keyboard.press('Enter');
    await expect(groups).toHaveCount(3);
  });

  test('graph knowledge and direction controls are keyboard operable', async ({ page }) => {
    await page.goto(await revisionGraphUrl(page, 'payments-service'));
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    const observed = page.getByTestId('view-observed');
    await observed.focus();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/views=/, { timeout: 20_000 });
    const deps = page.getByTestId('dir-dependencies');
    await deps.focus();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/direction=dependencies/, { timeout: 20_000 });
  });

  test('the target one-hop projection does not expose inert depth/expand controls', async ({ page }) => {
    // A target focus in its own perspective is the one-hop target view.
    await page.goto(`/#/fleet/graph/target/${encodeURIComponent('prod/Deployment/payments-service')}?perspective=target`);
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    // The one-hop target projection exposes no depth or expand control at all.
    await expect(page.getByTestId('graph-depth')).toHaveCount(0);
    await expect(page.getByTestId('graph-expand')).toHaveCount(0);
    // Even a hand-crafted depth=6 URL cannot pretend a deeper target hop was evaluated:
    // the controls stay absent and an effective-depth note explains only one hop ran.
    const cur = page.url();
    await page.goto(cur.includes('?') ? `${cur}&depth=6` : `${cur}?depth=6`);
    await expect(page.getByTestId('neighborhood-canvas')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId('graph-depth')).toHaveCount(0);
    await expect(page.getByTestId('graph-notice')).toContainText('One hop deep');
    await page.getByTestId('graph-notice').locator('summary').click();
    await expect(page.getByTestId('graph-effective-depth')).toBeVisible();
  });
});

// #600 P35: every figure mark is reachable and operable from the keyboard, j and k move
// through a problem list, and a live update never drops focus to the page body.
test.describe('keyboard parity on the redesigned pages', () => {
  // The figure pages: a mark is a link or a button inside a figure, never a mouse-only shape.
  // The fleet map is a canvas with its own keyboard model (fleet-map.spec.ts); Delivery's metro map draws its marks as links.
  for (const [name, hash] of [['service page', '#/fleet/services/payments-service'], ['Delivery', '#/delivery/inbox'], ['Offerings', '#/fleet/offerings']] as const) {
    test(`every mark of the ${name} figures is in the tab order and opens with Enter`, async ({ page }) => {
      await appReady(page);
      await page.goto(`/${hash}`);
      await loaded(page);
      const marks = page.locator('main :is([data-fig], [data-testid="metro-map"]) :is(a[href], button):visible');
      await expect(marks.first()).toBeVisible({ timeout: 20_000 });
      const unreachable = await marks.evaluateAll((L) => L.filter((x) => (x as HTMLElement).tabIndex < 0 || x.closest('[aria-hidden="true"], [inert]'))
        .map((x) => (x.getAttribute('aria-label') || x.textContent || '').trim().slice(0, 40)));
      expect(unreachable, `${name}: figure marks out of the tab order`).toEqual([]);
      // Operable: the first link mark answers Enter like a click.
      const link = page.locator('main :is([data-fig], [data-testid="metro-map"]) a[href^="#/"]:visible').first();
      if (await link.count()) {
        const href = (await link.getAttribute('href'))!;
        await link.focus();
        await page.keyboard.press('Enter');
        await expect.poll(() => page.evaluate(() => location.hash), { timeout: 10_000 }).toBe(href);
      }
    });
  }

  test('a figure button answers Space as well as Enter', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet/services/payments-service');
    await loaded(page);
    const btn = page.locator('main [data-fig] button[aria-expanded], main [data-fig] button[aria-pressed]').first();
    if (!(await btn.count())) test.skip(true, 'no toggle in the service figures');
    const attr = (await btn.getAttribute('aria-expanded')) !== null ? 'aria-expanded' : 'aria-pressed';
    const before = await btn.getAttribute(attr);
    await btn.focus();
    await page.keyboard.press('Space');
    await expect(btn).not.toHaveAttribute(attr, before!);
    await page.keyboard.press('Enter');
    await expect(btn).toHaveAttribute(attr, before!);
  });

  test('j and k move through the problem list on Home showing a team', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(() => { Object.assign(window, { __mwTeam: 'payments-team', __mwHeld: true, __mwComplete: false }); });
    await page.addInitScript(installMyWorkFixture);
    await appReady(page, `/#/fleet?showing=${encodeURIComponent('team:payments-team')}`);
    const items = page.getByTestId('mywork-queue').locator('.mq-main');
    await expect(items.nth(1)).toBeVisible({ timeout: 30_000 });
    await page.locator('body').click({ position: { x: 1, y: 1 } });
    await page.keyboard.press('j');
    await expect(items.nth(0)).toBeFocused();
    await page.keyboard.press('j');
    await expect(items.nth(1)).toBeFocused();
    await page.keyboard.press('k');
    await expect(items.nth(0)).toBeFocused();
    await expect(page.getByTestId('mywork-pos')).toContainText(/^1 of /);
  });

  test('a live update keeps focus where it was, never on the page body', async ({ page }) => {
    await appReady(page);
    await page.goto('/#/fleet/services/payments-service');
    await loaded(page);
    const link = page.locator('main a[href^="#/"]:visible').first();
    await link.focus();
    await page.evaluate(() => { (document.activeElement as HTMLElement).dataset.kbHeld = '1'; window.dispatchEvent(new Event('pacto:refresh')); });
    await page.waitForTimeout(1_500);
    expect(await page.evaluate(() => document.activeElement === document.body)).toBe(false);
    await expect(page.locator('[data-kb-held="1"]')).toBeFocused();
  });
});
