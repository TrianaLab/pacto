import { test, expect, type Page } from '@playwright/test';

// The demo story's timing budget (#640, P10): from opening the demo to the first frame a
// visitor can act on, measured from marks the page sets itself and the engine's response.
//   pacto:open-ready    the story's opening is interactive (story.js, no engine needed)
//   pacto:engine-ready  the engine in the worker answers (boot.js)
//   pacto:frame1-ready  frame 1's control is on screen and its detector armed (story.js)
// Desktop Chromium downloads at 10 Mbit/s with a 40 ms round trip and no cache; WebKit
// (the iPhone) runs unthrottled. The spec runs in the scale leg, alone on one worker, so
// a wall-clock budget never shares a CPU (playwright.config.ts).
//
// Measured locally on 2026-11-30 (app.wasm 7.27 MB at gzip -6, a laptop at load 25-30):
//   desktop, 10 runs  download at 10 Mbit/s               p50 6.21 s, p95 6.70 s
//                     open-ready after DOMContentLoaded     p50   46 ms, p95   50 ms
//                     engine-ready after the wasm response  p50 1.06 s, p95 1.20 s
//                     frame 1 after the wasm response       p50 2.49 s, p95 2.90 s
//                     Start (pressed at once) to frame 1    p50 8.62 s, p95 9.03 s
//   iPhone, 13 runs   open-ready after DOMContentLoaded     p50   97 ms, p95  240 ms
//                     frame 1 after the wasm response       p50 2.21 s, p95 5.4 s
// One desktop run (3.6 s) and the iPhone's p95 came from runs beside other suites. Of the
// 1.4 s from engine-ready to frame 1 on desktop, about 1.1 s is the dashboard's lazy route
// chunks fetched over the throttled link once the story opens the route; unthrottled it
// is 0.3 s. The budgets are the plan's and are never loosened silently.
const OPEN_MS = 1_500;
const FRAME1_MS = { desktop: 3_000, webkit: 6_000 } as const;
// Start to frame 1: what is left of the download when Start is pressed, plus the boot
// budget of the platform (3 s on desktop, as the plan states; the iPhone's own 6 s).
const PAST_DOWNLOAD_MS = FRAME1_MS;

interface Marks { dcl: number; open: number; engine: number; frame1: number }

/** The page's marks on the epoch clock, so they compare with the request's timing. */
async function marks(page: Page): Promise<Marks> {
  await page.waitForFunction(() => performance.getEntriesByName('pacto:frame1-ready').length > 0, null, { timeout: 180_000 });
  return page.evaluate(() => {
    const at = (n: string) => performance.timeOrigin + performance.getEntriesByName(n)[0].startTime;
    const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming;
    return { dcl: performance.timeOrigin + nav.domContentLoadedEventEnd, open: at('pacto:open-ready'), engine: at('pacto:engine-ready'), frame1: at('pacto:frame1-ready') };
  });
}

/** The app.wasm download, start and end on the epoch clock, from the request's own timing. */
function wasmDownload(page: Page): () => { start: number; end: number } | null {
  let got: { start: number; end: number } | null = null;
  page.on('requestfinished', (r) => {
    if (!/\/app\.wasm(\?|$)/.test(r.url())) return;
    const t = r.timing();
    got = { start: t.startTime, end: t.startTime + t.responseEnd };
  });
  return () => got;
}

async function walkToFrame1(page: Page) {
  const wasm = wasmDownload(page);
  await page.goto('/');
  const start = page.getByTestId('story-start');
  await start.click({ timeout: 60_000 });
  const clicked = Date.now();
  const m = await marks(page);
  await expect.poll(wasm, { timeout: 30_000 }).not.toBeNull();
  return { m, clicked, wasm: wasm()! };
}

function report(name: string, m: Marks, clicked: number, wasm: { start: number; end: number }) {
  const r = {
    openAfterDcl: Math.round(m.open - m.dcl),
    download: Math.round(wasm.end - wasm.start),
    engineAfterWasm: Math.round(m.engine - wasm.end),
    frame1AfterWasm: Math.round(m.frame1 - wasm.end),
    startToFrame1: Math.round(m.frame1 - clicked),
  };
  console.log(`${name} story timing (ms): ${JSON.stringify(r)}`);
  return r;
}

test('desktop at 10 Mbit/s: the opening at once, frame 1 soon after the download', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'the WebKit run is below');
  test.setTimeout(240_000);
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  await cdp.send('Network.emulateNetworkConditions', { offline: false, latency: 40, downloadThroughput: (10e6 / 8), uploadThroughput: (5e6 / 8) });
  const { m, clicked, wasm } = await walkToFrame1(page);
  const r = report('desktop', m, clicked, wasm);
  expect(r.openAfterDcl, 'the opening is interactive after DOMContentLoaded').toBeLessThanOrEqual(OPEN_MS);
  expect(r.frame1AfterWasm, 'frame 1 is interactive after the engine lands').toBeLessThanOrEqual(FRAME1_MS.desktop);
  // Start is pressed at once, so the wait is the rest of the download plus the boot.
  expect(r.startToFrame1, 'Start to frame 1').toBeLessThanOrEqual(Math.max(0, wasm.end - clicked) + PAST_DOWNLOAD_MS.desktop);
});

test('iPhone WebKit: frame 1 soon after the download', async ({ page }, info) => {
  test.skip(info.project.name !== 'webkit', 'the desktop run is above');
  test.setTimeout(240_000);
  const { m, clicked, wasm } = await walkToFrame1(page);
  const r = report('webkit', m, clicked, wasm);
  expect(r.openAfterDcl, 'the opening is interactive after DOMContentLoaded').toBeLessThanOrEqual(OPEN_MS);
  expect(r.frame1AfterWasm, 'frame 1 is interactive after the engine lands').toBeLessThanOrEqual(FRAME1_MS.webkit);
  expect(r.startToFrame1, 'Start to frame 1').toBeLessThanOrEqual(Math.max(0, wasm.end - clicked) + PAST_DOWNLOAD_MS.webkit);
});
