// The surface adapts (maintainer, 2026-12-20): a box dragged inside its surface never leaves it, the surface grows and
// shrinks around its boxes, and a drop on another surface asks first, then records the move as a draft change. Pinned
// without a browser in src/app/views/arrives/canvas.test.ts ("the surface adapts to its boxes").
import { type Page, type Locator } from '@playwright/test';
import { test, expect, view, open, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
type R = { x: number; y: number; width: number; height: number };
// the screen box of a platform's top face, and a box's foot (where it stands on the ground)
const plat = (page: Page, label: string) => room(page).locator('.iso-p', { has: page.locator(`title:text-is("${label}")`) });
const rectOf = async (l: Locator): Promise<R> => (await l.boundingBox())!;
const foot = async (box: Locator) => { const r = (await box.locator('use').boundingBox())!; return { x: r.x + r.width / 2, y: r.y + r.height * 0.8 }; };
const inside = (r: R, p: { x: number; y: number }) => p.x >= r.x && p.x <= r.x + r.width && p.y >= r.y && p.y <= r.y + r.height;
// a point well inside a platform's top face with no box over it, so a drop there lands on the platform and never on a block
const openSpot = (page: Page, label: string) => plat(page, label).evaluate((g) => {
  const top = g.querySelector<SVGPolygonElement>('polygon[class^="qt"]')!, m = top.getScreenCTM()!;
  const P = [...top.points].map((p) => [m.a * p.x + m.c * p.y + m.e, m.b * p.x + m.d * p.y + m.f]);
  const at = (u: number, v: number) => [0, 1].map((k) => (1 - u) * (1 - v) * P[0][k] + u * (1 - v) * P[1][k] + u * v * P[2][k] + (1 - u) * v * P[3][k]);
  for (const u of [0.5, 0.4, 0.6, 0.3, 0.7]) for (const v of [0.5, 0.4, 0.6, 0.3, 0.7]) {
    const [x, y] = at(u, v), hit = document.elementsFromPoint(x, y);
    if (!hit.some((e) => e.closest('.iso-n')) && hit.find((e) => e.closest('.iso-p'))?.closest('.iso-p') === g) return { x, y };
  }
  return null;
});
// the draft's changes, as Your changes lists them (the bar's data-cb-bar is only whether there are any: no figure counted here)
const changes = (page: Page) => view(page).locator('[data-cb-changes] li').allInnerTexts().then((x) => x.join('\n'));

test.describe('the surface adapts to its boxes', () => {
  test.skip(LIVE, 'the demo seeds the payments-webhooks scene');

  test('[UC-SERVICE-BUILD] edge: a box dragged to its surface edge keeps it inside; a drop on another surface asks, Cancel changes nothing, Move records a draft change', async ({ page }) => {
    await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft'));
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(room(page).locator('.iso-n[data-name="payments-webhooks"]')).toBeVisible({ timeout: 30_000 });
    // two blocks the service uses stand on What it uses (two the demo offers in test: redis's provider is from a source that
    // checks no signatures, so its acceptance is unknown and it is offered to nobody)
    for (const o of ['postgresql', 'cache']) {
      await view(page).locator('[data-cb-pq]').fill(o);
      await view(page).locator(`[data-cb-pal="off:${o}"]`).click();
    }
    await view(page).locator('[data-cb-pq]').fill('');
    const uses = plat(page, 'What it uses'), db = room(page).locator('.iso-n[data-name="postgresql"]');
    await expect(db).toBeVisible();
    await expect.poll(async () => inside(await rectOf(uses), await foot(db)), 'postgresql stands on What it uses').toBe(true);
    const ur = await rectOf(uses), n0 = await changes(page);

    // past the outer edge (straight down, away from the service): the surface grows live and holds the box
    const f = await foot(db);
    await page.mouse.move(f.x, f.y - 6); await page.mouse.down();
    await page.mouse.move(f.x, ur.y + ur.height + 80, { steps: 10 });
    expect((await foot(db)).y, 'the box moves with the pointer').toBeGreaterThan(ur.y + ur.height);
    const live = await rectOf(uses);
    expect(live.height, 'it grew while the box is held').toBeGreaterThan(ur.height);
    expect(inside(live, await foot(db)), 'the box stays inside while it is held').toBe(true);
    await page.mouse.up();
    expect(inside(await rectOf(uses), await foot(db)), 'and after the drop').toBe(true);
    await expect(view(page).locator('[data-cb-move]'), 'a drop on its own surface asks nothing').toHaveCount(0);
    await expect.poll(() => changes(page), 'moving it on its surface is no change').toBe(n0);

    // the caller dragged onto What it calls
    const from = plat(page, 'What calls it'), to = 'What it calls', name = 'payments-router', me = room(page).locator(`.iso-n[data-name="${name}"]`);
    expect(inside(await rectOf(from), await foot(me)), `${name} stands on What calls it`).toBe(true);

    // dropped on another surface: a confirm says what changes; Cancel leaves everything as it was
    const drop = async () => {
      const s = (await openSpot(page, to))!; expect(s, `an open spot on ${to}`).not.toBeNull();
      const g = await foot(me);
      await page.mouse.move(g.x, g.y - 6); await page.mouse.down();
      await page.mouse.move(s.x, s.y, { steps: 12 });
      await expect(plat(page, to), 'the surface it would land on lights').toHaveClass(/\bdrop\b/);
      await page.mouse.up();
    };
    await drop();
    const ask = view(page).locator(`[data-cb-move="${to}"]`);
    await expect(ask).toContainText(`Move ${name} to ${to}?`);
    await expect(ask).toContainText(`payments-webhooks calls ${name}`);
    expect(inside(await rectOf(from), await foot(me)), 'it waits on its own surface').toBe(true);
    await ask.locator('[data-cb-movecancel]').click();
    await expect(ask).toHaveCount(0);
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`Not moved: ${name} stays on What calls it.`);
    await expect.poll(() => changes(page), 'Cancel changes nothing').toBe(n0);
    expect(inside(await rectOf(from), await foot(me))).toBe(true);

    // Move: the box joins the other surface as a draft change
    await drop();
    await ask.locator('[data-cb-moveok]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`Moved ${name} from What calls it to ${to}.`);
    await expect.poll(() => changes(page), 'the move is a draft change').not.toBe(n0);
    await expect.poll(async () => inside(await rectOf(plat(page, to)), await foot(me)), 'it stands on the surface it joined').toBe(true);
  });

  test('[UC-SERVICE-BUILD] edge: Move to… from the keyboard takes the same confirm, and Escape changes nothing', async ({ page }) => {
    await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft'));
    await open(page, '#/build/service/payments-webhooks?env=test');
    await expect(room(page).locator('.iso-n[data-name="payments-webhooks"]')).toBeVisible({ timeout: 30_000 });
    const n0 = await changes(page);
    const box = room(page).locator('.iso-n:not([data-name="payments-webhooks"])').first();
    await box.locator('use').click(); // selected: its panel opens with Move to…
    const mv = view(page).locator('[data-cb-moveto]');
    await mv.focus(); await page.keyboard.press('Enter');
    const pick = view(page).locator('[data-cb-move="pick"]');
    await expect(pick.locator('[data-cb-moveopt]').first()).toBeFocused();
    await page.keyboard.press('Enter');
    const ask = view(page).locator('[data-cb-move]:not([data-cb-move="pick"])');
    await expect(ask).toContainText(/^Move .+ to .+\?/);
    await expect(ask.locator('[data-cb-moveok]')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(ask).toHaveCount(0);
    await expect.poll(() => changes(page), 'Escape changes nothing').toBe(n0);
  });
});
