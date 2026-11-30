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
// the main pages by touch (#600 P36): Home showing a team, the Overview, a service,
// a contract with its history strip, the palette and the problem drill.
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

/** fits asserts the page at rest: no sideways scroll and every touch target at 44px. */
async function fits(page: Page, where: string) {
  await loaded(page);
  await settle(page);
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(over, `${where}: the page scrolls sideways by ${over}px`).toBeLessThanOrEqual(1);
  // touchProblems checks nothing on a fine pointer, so the device must report a finger.
  expect(await page.evaluate(() => matchMedia('(pointer: coarse)').matches), `${where}: a coarse pointer`).toBe(true);
  expect(await touchProblems(page), `${where}: touch targets`).toEqual([]);
}

async function walk(page: Page, info: TestInfo) {
  const errors = await watch(page);
  const at = (s: string) => `${info.project.name} ${page.viewportSize()?.width}px ${s}`;

  await test.step('the engine boots and the Overview renders', async () => {
    await page.goto('/#/fleet');
    await expect(page.getByTestId('overview-answer')).toBeVisible({ timeout: T });
    await fits(page, at('Overview'));
  });

  await test.step('Home showing a team', async () => {
    await page.goto(`/#/fleet?showing=${encodeURIComponent('team:payments-team')}`);
    await expect(page.getByTestId('mywork-answer')).toBeVisible({ timeout: T });
    await fits(page, at('Home showing a team'));
  });

  await test.step('a service page', async () => {
    await page.goto('/#/fleet/services/payments-service');
    await expect(page.locator('main h1')).toContainText('payments-service', { timeout: T });
    await fits(page, at('service page'));
  });

  await test.step('a contract page with its history strip', async () => {
    const key = await page.evaluate(
      async () =>
        (await (await fetch('/api/fleet/history?service=payments-service')).json()).anchors.latest.key as string,
    );
    await page.goto(`/#/fleet/revisions/${encodeURIComponent(key)}`);
    const h = page.getByTestId('contract-history');
    // The demo's revisions carry no read date, so the strip names them without bars.
    await expect(h.getByTestId('history-strip-draw')).toHaveAttribute('aria-label', /^\d[\d,]* revisions?\b/, {
      timeout: T,
    });
    await fits(page, at('contract page'));
  });

  await test.step('the palette opens by tap and opens what it finds', async () => {
    await page.getByTestId('navbar-search').first().tap();
    const dialog = page.getByRole('dialog', { name: 'Command palette' });
    await expect(dialog).toBeVisible();
    expect(await touchProblems(page), at('palette: touch targets')).toEqual([]);
    await dialog.getByRole('combobox').fill('payments-service');
    await dialog
      .getByRole('option', { name: /^payments-service service$/ })
      .first()
      .tap({ timeout: T });
    await expect(page).toHaveURL(/#\/fleet\/services\/payments-service/);
    await expect(dialog).toHaveCount(0);
  });

  await test.step('the problem drill opens and closes by tap', async () => {
    await page.goto('/#/fleet/attention?category=non-compliant');
    const glyph = page.getByTestId('fleet-map-rail').getByTestId('problem-glyph').first();
    await expect(glyph).toBeVisible({ timeout: T });
    await glyph.tap();
    const drill = page.getByTestId('drill');
    await expect(drill).toBeVisible({ timeout: T });
    await expect(drill.locator('.dstage')).toBeVisible({ timeout: T });
    expect(await touchProblems(page), at('drill: touch targets')).toEqual([]);
    await drill.getByTestId('drill-close').tap();
    await expect(drill).toBeHidden();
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

// Safari on a Mac: the same engine at a desktop viewport with a mouse.
test('the demo engine boots at a desktop viewport in WebKit', async ({ browser }, info) => {
  test.skip(info.project.name !== 'webkit', 'one desktop run is enough');
  test.setTimeout(120_000);
  const ctx = await browser.newContext({ baseURL: info.project.use.baseURL, viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  const errors = await watch(page);
  await page.goto('/#/fleet');
  await expect(page.getByTestId('overview-answer')).toBeVisible({ timeout: T });
  expect(engineFailures(errors)).toEqual([]);
  await ctx.close();
});
