import { test, expect, type Page } from '@playwright/test';
import { appReady } from './page';

// The demo's two guided tours (examples/demo/tour.js runs them, tours.js holds them) walked end to end on the built
// WASM demo at a laptop and a phone width: every step lights a visible element, the bubble stays inside the window,
// Back, Continue and Escape work, the one action each tour asks for moves it on, and nothing logs an error.

type Step = { title: string; target?: string | string[]; gate?: unknown; hold?: boolean };
type Tours = { fleet: Step[]; delivery: Step[] };

function watchErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(`pageerror: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(`console: ${m.text()}`); });
  return errors;
}

// The element the tour lights on its current step: the last selector of the step's target that resolves, as tour.js
// picks it, and whether it is drawn, inside the window, with the spotlight over it and the bubble inside the window.
async function current(page: Page, tour: keyof Tours, i: number) {
  return page.evaluate(([tour, i]) => {
    const s = (window as unknown as { __pactoTours: Tours }).__pactoTours[tour as keyof Tours][i as number];
    const vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
    const list = s.target ? (typeof s.target === 'string' ? [s.target] : s.target) : [];
    let el: Element | null = null;
    for (const sel of list) el = document.querySelector(sel) ?? el;
    const r = el?.getBoundingClientRect();
    const b = document.getElementById('pacto-tour-bubble')!.getBoundingClientRect();
    const spot = document.getElementById('pacto-tour-spot') as HTMLElement;
    return {
      title: s.title,
      wants: list.length > 0,
      shown: !!el && !!r && r.width > 0 && r.height > 0 && el.checkVisibility() && r.bottom > 0 && r.top < vh && r.right > 0 && r.left < vw,
      spot: !spot.hidden && spot.getBoundingClientRect().width > 0,
      bubbleIn: b.left >= 0 && b.top >= 0 && b.right <= vw + 0.5 && b.bottom <= vh + 0.5,
    };
  }, [tour, i] as const);
}

// The one action each tour waits for, done the way a reader does it.
async function act(page: Page, tour: keyof Tours) {
  if (tour === 'fleet') {
    const box = page.locator('[data-tour="change-pick"] input');
    await box.fill('payments-service');
    await box.press('Enter');
  } else {
    await page.locator('[data-tour="needs-you"] [data-tour="decision-link"]').first().click();
  }
}

async function walk(page: Page, tour: keyof Tours, start: string) {
  const steps = await page.evaluate((t) => (window as unknown as { __pactoTours: Tours }).__pactoTours[t].map((s) => ({ title: s.title, gated: !!s.gate })), tour);
  await page.getByRole('button', { name: start }).click();
  const bubble = page.getByTestId('demo-tour-bubble');
  await expect(bubble).toBeVisible();
  for (let i = 0; i < steps.length; i++) {
    await expect(page.getByTestId('demo-tour-step')).toHaveText(`${i + 1} / ${steps.length}`);
    await expect(page.getByTestId('demo-tour-title')).toHaveText(steps[i].title);
    if (steps[i].gated) {
      await expect(page.getByTestId('demo-tour-next')).toBeHidden();
      await act(page, tour);
    }
    await expect.poll(() => current(page, tour, i), { timeout: 30_000, message: `${tour} step ${i + 1}: ${steps[i].title}` })
      .toMatchObject({ bubbleIn: true });
    const c = await current(page, tour, i);
    if (c.wants) {
      await expect.poll(async () => { const x = await current(page, tour, i); return x.shown && x.spot; }, { timeout: 30_000, message: `${tour} step ${i + 1} lights nothing visible: ${steps[i].title}` }).toBe(true);
    }
    if (i === 1) {
      // Back returns to the first step and Continue comes back here.
      await page.getByTestId('demo-tour-back').click();
      await expect(page.getByTestId('demo-tour-step')).toHaveText(`1 / ${steps.length}`);
      await page.getByTestId('demo-tour-next').click();
      await expect(page.getByTestId('demo-tour-step')).toHaveText(`2 / ${steps.length}`);
    }
    if (i < steps.length - 1) await page.getByTestId('demo-tour-next').click();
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
      test.setTimeout(240_000);
      const errors = watchErrors(page);
      await appReady(page, '/?live=0#/');
      await walk(page, 'fleet', 'Take the guided tour');
      expect(errors).toEqual([]);
    });

    test('the delivery story walks the redesigned dashboard', async ({ page }) => {
      test.setTimeout(240_000);
      const errors = watchErrors(page);
      await appReady(page, '/?live=0#/');
      await walk(page, 'delivery', 'Play the delivery story');
      expect(errors).toEqual([]);
    });
  });
}

test('the tour buttons sit inside Start here on a first visit and in their own strip once it is dismissed', async ({ page }) => {
  await page.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { localStorage.removeItem('pacto-hint-scope'); sessionStorage.setItem('seeded', '1'); } });
  await appReady(page, '/?live=0#/');
  // Opt-in: the first paint starts no tour.
  await expect(page.getByTestId('demo-tour-overlay')).toHaveCount(0);
  await expect(page.locator('#hint [data-testid="demo-tour-start"]')).toBeVisible();
  await page.locator('#hint-x').click();
  await expect(page.locator('#hint')).toBeHidden();
  await expect(page.locator('#pacto-demo-band [data-testid="demo-tour-start"]')).toBeVisible();
  await expect(page.locator('#pacto-demo-band')).toContainText('made-up fleet');
  await page.locator('#pacto-demo-band').getByRole('button', { name: 'Hide' }).click();
  await expect(page.locator('#pacto-demo-band')).toHaveCount(0);
  await page.reload();
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await expect(page.locator('h1').first()).toBeVisible();
  await expect(page.locator('#pacto-demo-band')).toHaveCount(0);
});
