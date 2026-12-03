import { test, expect, type Page, type TestInfo } from '@playwright/test';
import { loaded, touchProblems } from './layoutGate';
import { settle } from './ready';

// The WASM demo must load in WebKit (Safari, every iOS browser), not only in
// Chromium: runs on the webkit (iPhone 13) and webkit-tablet (iPad, portrait and
// landscape) projects only, see playwright.config.ts.
//
// A WebKit worker has a much smaller call stack than Chromium. In 4.6.0 a
// regexp with a {1,253} repeat, compiled during package init, overflowed it:
// the engine threw "Maximum call stack size exceeded" before main ran and the
// page sat at "Loading the Pacto engine" in Safari while every Chromium test
// stayed green. pkg/contract's TestPatternsStayShallow pins that cause; this
// pins the symptom, whatever the next deep call turns out to be, and then walks
// the ported dashboard's main pages by touch (#600 M11): Home, Home showing a team, a
// service, its contract and the palette (Delivery: its own test below).
const T = 45_000;

/** watch records every engine failure the page reports, unhandled rejections included. */
async function watch(page: Page): Promise<string[]> {
  const errors: string[] = [];
  await page.addInitScript(() => {
    window.addEventListener('unhandledrejection', (e) =>
      console.error(`unhandled rejection: ${(e.reason && e.reason.stack) || e.reason}`),
    );
  });
  page.on('console', (m) => {
    if (m.type() === 'error' || m.text().includes('RangeError')) errors.push(m.text());
  });
  page.on('pageerror', (e) => errors.push(String(e)));
  return errors;
}

const engineFailures = (errors: string[]) =>
  errors.filter((e) => /RangeError|engine failed|unhandled rejection/.test(e));

/** fits asserts the page at rest: no sideways scroll and every touch target at WCAG 2.5.8's 24px (the approved
 *  mockup's controls are 32px tall, under the 44px of the retiring Svelte spec). */
async function fits(page: Page, where: string) {
  await loaded(page);
  await settle(page);
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(over, `${where}: the page scrolls sideways by ${over}px`).toBeLessThanOrEqual(1);
  // touchProblems checks nothing on a fine pointer, so the device must report a finger.
  expect(await page.evaluate(() => matchMedia('(pointer: coarse)').matches), `${where}: a coarse pointer`).toBe(true);
  expect(await touchProblems(page, 24), `${where}: touch targets`).toEqual([]);
}

async function walk(page: Page, info: TestInfo) {
  const errors = await watch(page);
  const at = (s: string) => `${info.project.name} ${page.viewportSize()?.width}px ${s}`;
  const h1 = (text: string | RegExp) => expect(page.locator('.view.on h1').first()).toContainText(text, { timeout: T });

  await test.step('the engine boots and Home renders', async () => {
    await page.goto('/next.html#/');
    await h1('Home');
    await fits(page, at('Home'));
  });

  await test.step('Home showing a team', async () => {
    await page.goto(`/next.html#/?show=${encodeURIComponent('payments-team')}`);
    await h1('Home');
    await fits(page, at('Home showing a team'));
  });

  await test.step('a service page', async () => {
    await page.goto('/next.html#/services/payments-service');
    await h1('payments-service');
    await fits(page, at('service page'));
  });

  await test.step('a contract page with its version history', async () => {
    await page.goto('/next.html#/services/payments-service/contract');
    await h1('payments-service');
    await fits(page, at('contract page'));
  });

  await test.step('the palette opens by tap and opens what it finds', async () => {
    await page.goto('/next.html#/');
    await h1('Home');
    await page.locator('#top-search').tap();
    const dialog = page.getByRole('dialog', { name: 'Search and commands' });
    await expect(dialog).toBeVisible();
    expect(await touchProblems(page, 24), at('palette: touch targets')).toEqual([]);
    await dialog.getByRole('combobox').fill('payments-service');
    await dialog.locator('[role=option][data-h="#/services/payments-service"]').first().tap({ timeout: T });
    await expect(page).toHaveURL(/#\/services\/payments-service$/);
    await expect(dialog).toHaveCount(0);
  });

  expect(engineFailures(errors)).toEqual([]);
}

test('the demo engine boots and the main pages work by touch in WebKit', async ({ page }, info) => {
  test.setTimeout(300_000);
  await walk(page, info);
});

test('the main pages work by touch on a tablet in landscape', async ({ page }, info) => {
  test.skip(info.project.name !== 'webkit-tablet', 'the tablet turns; the phone stays portrait');
  test.setTimeout(300_000);
  const v = page.viewportSize()!;
  await page.setViewportSize({ width: v.height, height: v.width });
  await walk(page, info);
});

// Delivery by touch, with Live on: the browser demo's search-indexer moves every 1.5 s, and each move re-reads the
// page. A re-read that lands while one runs waits for it (RenderView), so WebKit's slower engine never stacks reads.
test('Delivery works by touch', async ({ page }, info) => {
  test.setTimeout(300_000);
  const errors = await watch(page);
  await page.goto('/next.html#/delivery');
  await expect(page.locator('.view.on h1').first()).toContainText('Delivery', { timeout: T });
  await fits(page, `${info.project.name} Delivery`);
  // the page still answers after the indexer has moved several times (it stopped about 8 s in before the fix)
  await page.waitForTimeout(12_000); // eight indexer moves, not a guess at an end
  expect(await page.evaluate(() => document.querySelector('.view.on h1')?.textContent ?? '')).toContain('Delivery');
  expect(engineFailures(errors)).toEqual([]);
});

// Safari on a Mac: the same engine at a desktop viewport with a mouse.
test('the demo engine boots at a desktop viewport in WebKit', async ({ browser }, info) => {
  test.skip(info.project.name !== 'webkit', 'one desktop run is enough');
  test.setTimeout(120_000);
  const ctx = await browser.newContext({ baseURL: info.project.use.baseURL, viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  const errors = await watch(page);
  await page.goto('/next.html#/');
  await expect(page.locator('.view.on h1').first()).toContainText('Home', { timeout: T });
  expect(engineFailures(errors)).toEqual([]);
  await ctx.close();
});
