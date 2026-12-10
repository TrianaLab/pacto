import { test, expect, type Page } from '@playwright/test';
import { appReady } from './page';

// The demo's two guided tours (examples/demo/tour.js runs them, tours.js holds them) walked end to end on the built
// WASM demo at a laptop and a phone width: every step lights a visible element, the bubble stays inside the window,
// Back, Continue and Escape work, each action a step names is done the way a reader does it and moves the tour on
// (the delivery story's propose, switch person, approve, accept and roll back among them), and nothing logs an error.

type Step = { title: string; target?: string | string[]; gate?: unknown; hold?: boolean; observe?: boolean };
type Tours = { fleet: Step[]; delivery: Step[] };

function watchErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(`pageerror: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(`console: ${m.text()}`); });
  return errors;
}

// What a reader types where a step asks for it, by the field the step lights: then Enter, or the suggestion to pick.
const TYPED: [RegExp, string, boolean, string?][] = [
  [/svc-list"\] input/, 'payments', true],
  [/change-pick"\] input/, 'payments-service', true],
  [/map-find"\] input/, 'orders', true, 'orders-service'],
  [/promote-behalf/, 'dana@example.com', false],
];
// What a reader picks in a dropdown the step lights (the dashboard draws its own listbox over the native select).
const CHOSEN: [RegExp, string][] = [[/aria-label="From"/, '1.0.0'], [/aria-label="Mode"/, 'If it becomes unavailable']];

// The element the tour lights on its current step, picked as tour.js picks it (the last selector of the target that
// resolves to a drawn element), and whether it is drawn inside the window with the spotlight over it and the bubble
// inside the window.
async function current(page: Page, tour: keyof Tours, i: number) {
  return page.evaluate(([tour, i]) => {
    const s = (window as unknown as { __pactoTours: Tours }).__pactoTours[tour as keyof Tours][i as number];
    const vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
    const list = s.target ? (typeof s.target === 'string' ? [s.target] : s.target) : [];
    const drawn = (e: Element) => { const r = e.getBoundingClientRect(); return e.getClientRects().length > 0 && r.right > 0 && r.left < vw && getComputedStyle(e).visibility !== 'hidden'; };
    let el: Element | null = null, sel = '';
    for (const x of list) { const m = [...document.querySelectorAll(x)].find(drawn); if (m) { el = m; sel = x; } }
    const r = el?.getBoundingClientRect();
    const b = document.getElementById('pacto-tour-bubble')!.getBoundingClientRect();
    const spot = document.getElementById('pacto-tour-spot') as HTMLElement;
    return {
      title: s.title, sel,
      wants: list.length > 0,
      shown: !!el && !!r && r.width > 0 && r.height > 0 && el.checkVisibility() && r.bottom > 0 && r.top < vh && r.right > 0 && r.left < vw,
      spot: !spot.hidden && spot.getBoundingClientRect().width > 0,
      bubbleIn: b.left >= 0 && b.top >= 0 && b.right <= vw + 0.5 && b.bottom <= vh + 0.5,
    };
  }, [tour, i] as const);
}

// The one action a gated step names, on the control it lights: type, choose or press. A step that lights the menu
// button on a phone lights the control inside it once the menu is open, so the action runs again on what is lit then.
async function act(page: Page, tour: keyof Tours, i: number, n: number) {
  const step = page.getByTestId('demo-tour-step');
  let last = '';
  for (let round = 0; round < 4; round++) {
    const c = await current(page, tour, i);
    if (!c.sel || c.sel === last) break;
    last = c.sel;
    const el = page.locator(c.sel).filter({ visible: true }).first();
    const typed = TYPED.find(([re]) => re.test(c.sel)), chosen = CHOSEN.find(([re]) => re.test(c.sel));
    if (typed) {
      await el.fill(typed[1]);
      if (typed[2]) {
        // a search that suggests as you type is answered before Enter picks
        await page.waitForTimeout(800);
        if (typed[3]) await page.locator(`#${await el.getAttribute('aria-controls')} [role="option"]`).filter({ hasText: typed[3] }).first().click();
        else await el.press('Enter');
      }
    } else if (chosen) {
      await el.click();
      await page.locator(`#${await el.getAttribute('aria-controls')} [role="option"]`).filter({ hasText: chosen[1] }).first().click();
    }
    else await el.click();
    // moved on, or held on its answer: done
    const moved = await expect.poll(async () => (await step.textContent()) !== `${i + 1} / ${n}` || (await page.getByTestId('demo-tour-next').isVisible()), { timeout: 4_000 }).toBe(true).then(() => true, () => false);
    if (moved) return;
  }
}

async function walk(page: Page, tour: keyof Tours, start: string) {
  const steps = await page.evaluate((t) => (window as unknown as { __pactoTours: Tours }).__pactoTours[t].map((s) => ({ title: s.title, gated: !!s.gate, hold: !!s.hold, observe: !!s.observe })), tour);
  await page.getByRole('button', { name: start }).click();
  const bubble = page.getByTestId('demo-tour-bubble');
  await expect(bubble).toBeVisible();
  const n = steps.length;
  for (let i = 0; i < n; i++) {
    await expect(page.getByTestId('demo-tour-step')).toHaveText(`${i + 1} / ${n}`, { timeout: 60_000 });
    await expect(page.getByTestId('demo-tour-title')).toHaveText(steps[i].title);
    if (steps[i].gated && !steps[i].observe) {
      await expect(page.getByTestId('demo-tour-next')).toBeHidden();
      // the control the step names is drawn before the reader acts on it
      await expect.poll(async () => (await current(page, tour, i)).shown, { timeout: 30_000, message: `${tour} step ${i + 1} draws no control: ${steps[i].title}` }).toBe(true);
      await act(page, tour, i, n);
    }
    // a gated step moves itself; a held one shows Continue on its answer. The delivery story's waits include the
    // ten seconds a decision can be undone in and the checks after a release.
    if (steps[i].gated && !steps[i].hold) {
      await expect(page.getByTestId('demo-tour-step')).not.toHaveText(`${i + 1} / ${n}`, { timeout: 60_000 });
      continue;
    }
    await expect(page.getByTestId('demo-tour-next')).toBeVisible({ timeout: 60_000 });
    await expect.poll(() => current(page, tour, i), { timeout: 30_000, message: `${tour} step ${i + 1}: ${steps[i].title}` }).toMatchObject({ bubbleIn: true });
    if ((await current(page, tour, i)).wants) {
      await expect.poll(async () => { const x = await current(page, tour, i); return x.shown && x.spot; }, { timeout: 30_000, message: `${tour} step ${i + 1} lights nothing visible: ${steps[i].title}` }).toBe(true);
    }
    if (i === 1) {
      // Back returns to the first step and Continue comes back here.
      await page.getByTestId('demo-tour-back').click();
      await expect(page.getByTestId('demo-tour-step')).toHaveText(`1 / ${n}`);
      await page.getByTestId('demo-tour-next').click();
      await expect(page.getByTestId('demo-tour-step')).toHaveText(`2 / ${n}`);
    }
    if (i < n - 1) await page.getByTestId('demo-tour-next').click();
  }
  await expect(page.getByTestId('demo-tour-next')).toHaveText('Done');
  // Escape leaves the tour where the reader got to, and hands focus back to the button that started it.
  await bubble.focus();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('demo-tour-overlay')).toHaveCount(0);
  await expect(page.getByRole('button', { name: start })).toBeFocused();
}

for (const vp of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test.describe(`at ${vp.width}`, () => {
    test.use({ viewport: vp });

    test('the guided tour walks the redesigned dashboard', async ({ page }) => {
      test.setTimeout(600_000);
      const errors = watchErrors(page);
      await appReady(page, '/?live=0#/');
      await walk(page, 'fleet', 'Take the guided tour');
      expect(errors).toEqual([]);
    });

    test('the delivery story walks the redesigned dashboard', async ({ page }) => {
      test.setTimeout(600_000);
      const errors = watchErrors(page);
      await appReady(page, '/?live=0#/');
      await walk(page, 'delivery', 'Play the delivery story');
      // the story ends with payments back on 2.3.0, held there by a person's roll back
      const row = await page.evaluate(() => (window as unknown as { __pactoServe: (m: string, p: string, b: null, h: object) => Promise<{ body: string }> }).__pactoServe('GET', '/api/delivery/environments', null, {})
        .then((r) => (JSON.parse(r.body).environments as { environment: string; service: string; version: string; autoHold?: boolean }[]).find((e) => e.environment === 'prod' && e.service === 'payments')));
      expect(row).toMatchObject({ version: '2.3.0', autoHold: true });
      expect(errors).toEqual([]);
    });
  });
}

test('a delivery story started after the world moved replays it from load', async ({ page }) => {
  await appReady(page, '/?live=0#/');
  // a decision on one of the story's Stages moves its world: alice holds pay-agent 1.0.0 out of prod-eu
  await page.evaluate(() => (window as unknown as { __pactoSetPersona: (n: string, f: boolean) => Promise<string> }).__pactoSetPersona('alice', false));
  const before = await page.evaluate(() => (window as unknown as { __pactoTours: { world: () => Promise<string> } }).__pactoTours.world());
  await page.evaluate(() => (window as unknown as { __pactoServe: (m: string, p: string, b: string, h: object) => Promise<unknown> }).__pactoServe('POST', '/api/delivery/operations/prod-eu/pay-agent-promote-21/decision', JSON.stringify({ decision: 'reject' }), {}));
  expect(await page.evaluate(() => (window as unknown as { __pactoTours: { world: () => Promise<string> } }).__pactoTours.world())).not.toBe(before);
  await page.getByRole('button', { name: 'Play the delivery story' }).click();
  // the page reloads, the engine starts from the story's beginning and the story starts on its own
  await expect(page.getByTestId('demo-tour-step')).toHaveText(/^1 \/ \d+$/, { timeout: 120_000 });
  // the decision taken before the reload is gone: pay-agent 1.0.0 waits for prod-eu again
  const phase = await page.evaluate(() => (window as unknown as { __pactoServe: (m: string, p: string, b: null, h: object) => Promise<{ body: string }> }).__pactoServe('GET', '/api/delivery/operations/prod-eu/pay-agent-promote-21', null, {}).then((r) => JSON.parse(r.body).operation.status.phase));
  expect(phase).toBe('Held');
  expect(await page.evaluate(() => (window as unknown as { __pactoAs: string }).__pactoAs)).toBe('pay-agent');
});

test('the tour buttons sit inside Start here on a first visit and in their own strip once it is dismissed', async ({ page }) => {
  await page.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { localStorage.removeItem('pacto-hint-scope'); sessionStorage.setItem('seeded', '1'); } });
  await page.goto('/?live=0#/');
  // The shell gives the controls their slot from the first paint, so the engine landing moves nothing on the page.
  await expect(page.locator('#hint [data-demo-slot="hint"] [data-testid="demo-tour-start"]')).toBeAttached();
  const top = () => page.evaluate(() => Math.round(document.querySelector('#hint')!.getBoundingClientRect().bottom));
  const early = await top();
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await expect(page.locator('#hint [data-testid="demo-tour-start"]')).toBeVisible();
  expect(await top()).toBe(early);
  // Opt-in: the first paint starts no tour.
  await expect(page.getByTestId('demo-tour-overlay')).toHaveCount(0);
  await page.locator('#hint-x').click();
  await expect(page.locator('#hint')).toBeHidden();
  await expect(page.locator('#pacto-demo-band [data-testid="demo-tour-start"]')).toBeVisible();
  await expect(page.locator('#pacto-demo-band')).toContainText('made-up fleet');
  await page.locator('#pacto-demo-band').getByRole('button', { name: 'Hide' }).click();
  await expect(page.locator('#pacto-demo-band')).toBeHidden();
  await page.reload();
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await expect(page.locator('h1').first()).toBeVisible();
  await expect(page.locator('#pacto-demo-band')).toBeHidden();
});

test('Switch person lists the people of the demo and acts as the one picked', async ({ page }) => {
  await appReady(page, '/?live=0#/');
  await page.locator('[data-tour="switch-person"]').click();
  await expect(page.getByTestId('demo-signin')).toBeVisible();
  await page.getByTestId('demo-persona-carol').click();
  await expect.poll(() => page.evaluate(() => (window as unknown as { __pactoAs: string }).__pactoAs)).toBe('carol');
  await expect(page.locator('.topbar .who')).toContainText('carol');
});
