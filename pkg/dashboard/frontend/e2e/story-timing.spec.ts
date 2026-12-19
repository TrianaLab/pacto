import { test, expect, type Browser, type Page } from '@playwright/test';
import { machineFactor, walkDemo } from './page';

// The demo story's timing budget (#640, P10): from opening the demo to the first frame a
// visitor can act on, measured from marks the page sets itself and the engine's response.
//   pacto:open-ready    the story's opening is interactive (story.js, no engine needed)
//   pacto:engine-ready  the engine in the worker answers (boot.js)
//   pacto:frame1-ready  frame 1's control is on screen and its detector armed (story.js)
// Desktop Chromium downloads at 10 Mbit/s with a 40 ms round trip and no cache; WebKit
// (the iPhone) runs unthrottled. The spec runs in the scale leg, alone on one worker, so
// a wall-clock budget never shares a CPU (playwright.config.ts).
//
// Measured locally on 2026-12-10 over the redesigned dashboard (app.wasm 8.9 MB at gzip -6), one run each:
//   desktop at 10 Mbit/s  download 8.28 s; open-ready 391 ms after DOMContentLoaded; engine-ready 1.85 s and
//                         frame 1 2.22 s after the wasm response; Start (pressed at once) to frame 1 9.08 s
//   iPhone                open-ready 38 ms after DOMContentLoaded; frame 1 2.33 s after the wasm response
// Measured on 2026-11-30 before the redesign: desktop frame 1 p50 2.49 s and p95 2.90 s after the wasm response, the
// iPhone's p50 2.21 s and p95 5.4 s. The budgets are never loosened silently.
// Measured locally on 2026-12-16 with the engine's worker throttled too: download 8.55 s; frame 1 2.50 s after the wasm
// response (416 ms after engine-ready).
const OPEN_MS = 1_500;
const FRAME1_MS = { desktop: 3_000, webkit: 6_000 } as const;
// Start to frame 1: what is left of the download when Start is pressed, plus the boot
// budget of the platform (3 s on desktop, as the plan states; the iPhone's own 6 s).
const PAST_DOWNLOAD_MS = FRAME1_MS;

// The budgets are the reference machine's: machineFactor (page.ts) widens the boot budgets by how many times slower
// than the reference machine this one runs, and the download is the throttled network's, never scaled.
// Each figure is the median of RUNS cold walks: one walk is one sample of a shared CI runner, where a single boot once
// took twice its usual time (engine-ready 4.39 s after the wasm against 2.40 s in the runs either side, CI 2026-12-18)
// and failed a budget every other walk holds.
const RUNS = 3;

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
function wasmDownload(page: Page): () => { start: number; end: number; bytes: number } | null {
  let got: { start: number; end: number; bytes: number } | null = null;
  page.on('requestfinished', async (r) => {
    if (!/\/app\.wasm(\?|$)/.test(r.url())) return;
    const t = r.timing();
    const { responseBodySize } = await r.sizes();
    got = { start: t.startTime, end: t.startTime + t.responseEnd, bytes: responseBodySize };
  });
  return () => got;
}

async function walkToFrame1(page: Page) {
  const wasm = wasmDownload(page);
  await page.goto('/?story');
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

/** The 10 Mbit/s network with a 40 ms round trip and no cache, on the page and on the engine's worker. A dedicated
 * worker is its own target in current Chromium and the page's emulation never reaches its fetch of app.wasm: unthrottled,
 * the wasm landed at ~40 Mbit/s, ahead of its streaming compile, and the rest of the compile counted as boot (5.6 s
 * against 5.5 s on CI, 2026-12-16). The worker is held at its start until it carries the same conditions; only the
 * rule form of the emulation is supported on a worker target. */
async function throttle(page: Page) {
  const net = { offline: false, latency: 40, downloadThroughput: 10e6 / 8, uploadThroughput: 5e6 / 8 };
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  await cdp.send('Network.emulateNetworkConditions', net);
  // ponytail: the non-flat session protocol, since a Playwright CDPSession cannot address a child session by id
  let id = 0;
  cdp.on('Target.attachedToTarget', ({ sessionId, targetInfo }) => {
    const send = (method: string, params: object) => void cdp.send('Target.sendMessageToTarget', { sessionId, message: JSON.stringify({ id: ++id, method, params }) }).catch(() => {});
    if (targetInfo.type === 'worker') {
      send('Network.enable', {});
      send('Network.setCacheDisabled', { cacheDisabled: true });
      send('Network.emulateNetworkConditionsByRule', { offline: false, matchedNetworkConditions: [{ urlPattern: '', ...net }] });
    }
    send('Runtime.runIfWaitingForDebugger', {});
  });
  await cdp.send('Target.setAutoAttach', { autoAttach: true, waitForDebuggerOnStart: true, flatten: false });
}

/** The middle of xs. */
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)];

/** RUNS cold walks to frame 1, each in a new context (an empty cache; the test runner gives it the project's options),
 * and the median of each figure. pastDownload is Start to frame 1 less what was left of the download when Start was
 * pressed. The machine factor is measured on the last walk's page, where the reference measured it. */
async function medianWalk(browser: Browser, engine: 'desktop' | 'webkit', throttled: boolean) {
  const runs: (ReturnType<typeof report> & { pastDownload: number; bytes: number })[] = [];
  let k = 1;
  for (let i = 0; i < RUNS; i++) {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    if (throttled) await throttle(page);
    const { m, clicked, wasm } = await walkToFrame1(page);
    const r = report(`${engine} run ${i + 1}`, m, clicked, wasm);
    runs.push({ ...r, pastDownload: r.startToFrame1 - Math.max(0, Math.round(wasm.end - clicked)), bytes: wasm.bytes });
    if (i === RUNS - 1) k = await machineFactor(page, engine);
    await ctx.close();
  }
  const mid = (f: (r: (typeof runs)[number]) => number) => median(runs.map(f));
  const r = { openAfterDcl: mid((r) => r.openAfterDcl), frame1AfterWasm: mid((r) => r.frame1AfterWasm), pastDownload: mid((r) => r.pastDownload) };
  console.log(`${engine} story timing, median of ${RUNS} (ms): ${JSON.stringify(r)}`);
  return { runs, r, k };
}

test('desktop at 10 Mbit/s: the opening at once, frame 1 soon after the download', async ({ browser }, info) => {
  test.skip(info.project.name !== 'desktop', 'the WebKit run is below');
  test.setTimeout(RUNS * 240_000);
  const { runs, r, k } = await medianWalk(browser, 'desktop', true);
  for (const run of runs) {
    expect(run.download, 'app.wasm came over the 10 Mbit/s network, so its compile overlaps the download as on the reference').toBeGreaterThanOrEqual(0.9 * run.bytes * 8 / 10e3);
  }
  expect(r.openAfterDcl, 'the opening is interactive after DOMContentLoaded').toBeLessThanOrEqual(OPEN_MS * k);
  expect(r.frame1AfterWasm, 'frame 1 is interactive after the engine lands').toBeLessThanOrEqual(FRAME1_MS.desktop * k);
  // Start is pressed at once, so the wait is the rest of the download plus the boot.
  expect(r.pastDownload, 'Start to frame 1, past the rest of the download').toBeLessThanOrEqual(PAST_DOWNLOAD_MS.desktop * k);
});

test('iPhone WebKit: frame 1 soon after the download', async ({ browser }, info) => {
  test.skip(info.project.name !== 'webkit', 'the desktop run is above');
  test.setTimeout(RUNS * 240_000);
  const { r, k } = await medianWalk(browser, 'webkit', false);
  expect(r.openAfterDcl, 'the opening is interactive after DOMContentLoaded').toBeLessThanOrEqual(OPEN_MS * k);
  expect(r.frame1AfterWasm, 'frame 1 is interactive after the engine lands').toBeLessThanOrEqual(FRAME1_MS.webkit * k);
  expect(r.pastDownload, 'Start to frame 1, past the rest of the download').toBeLessThanOrEqual(PAST_DOWNLOAD_MS.webkit * k);
});

// The story's motion guides the reader (#600 M15t), on a desktop and a laptop window in both themes. On each frame and
// again once its action is detected: the story scrolls first and only then shows the spotlight (it never shows while
// the page scrolls under it); what it points at is in the window; the coach line stands beside it and never covers it;
// the outline reads against the dimmed page (an accent line on a ring of the page's background, 3:1 at least); and
// nothing moves faster than 400 ms. Set STORY_SHOTS to a folder to keep a screenshot of every step.
const SHOTS = process.env.STORY_SHOTS;
const STEPS = ['fix', 'publish', 'prod', 'approve', 'audit'];

/** The spotlight's rules on the frame shown now; an empty list passes. */
async function guided(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = [];
    const spot = document.querySelector<HTMLElement>('[data-testid="story-spotlight"]');
    const coach = document.querySelector<HTMLElement>('[data-testid="story-coach"]');
    if (!spot || !coach) return ['no spotlight or no coach line'];
    const PAD = 6;
    const s = spot.getBoundingClientRect(), el = { top: s.top + PAD, bottom: s.bottom - PAD, left: s.left + PAD, right: s.right - PAD };
    if (el.top < 0 || el.bottom > innerHeight + 1 || el.left < 0 || el.right > innerWidth + 1) out.push(`the target (${Math.round(el.top)} to ${Math.round(el.bottom)}px) is not in the ${innerHeight}px window`);
    const c = coach.getBoundingClientRect();
    if (c.left < s.right && c.right > s.left && c.top < s.bottom && c.bottom > s.top) out.push(`the coach line (${Math.round(c.top)} to ${Math.round(c.bottom)}px) covers the target (${Math.round(s.top)} to ${Math.round(s.bottom)}px)`);
    const host = coach.closest<HTMLElement>('.sx-coach-host');
    // a target inside a dialog: the coach stands beside the whole dialog, never over its fields and buttons
    const dlg = document.querySelector('[data-story-target]')?.closest('#dlg-root .dlg')?.getBoundingClientRect();
    const near = dlg ?? s;
    if (dlg && c.left < dlg.right && c.right > dlg.left && c.top < dlg.bottom && c.bottom > dlg.top && host?.dataset.float === 'next') out.push('the coach line covers the dialog the target is in');
    if (host?.dataset.float === 'next' && Math.min(Math.abs(c.top - near.bottom), Math.abs(near.top - c.bottom), Math.abs(c.left - near.right), Math.abs(near.left - c.right)) > 40) out.push('the coach line stands away from the target');
    const cs = getComputedStyle(spot);
    const rgb = (v: string) => (v.match(/[\d.]+/g) ?? []).slice(0, 3).map(Number);
    const lum = (v: string) => { const [r, g, b] = rgb(v).map((x) => { const k = x / 255; return k <= 0.03928 ? k / 12.92 : ((k + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
    const [a, b] = [lum(cs.borderTopColor), lum(cs.outlineColor)].sort((x, y) => y - x);
    const ratio = (a + 0.05) / (b + 0.05);
    if (!(ratio >= 3)) out.push(`the outline's contrast against its ring is ${ratio.toFixed(2)}:1`);
    const slow = (v: string) => v.split(',').map((d) => parseFloat(d) * (d.includes('ms') ? 1 : 1000)).every((ms) => ms === 0 || ms >= 400);
    if (!slow(cs.transitionDuration) || !slow(cs.animationDuration)) out.push(`motion under 400 ms: ${cs.transitionDuration} / ${cs.animationDuration}`);
    return out;
  });
}

/** Waits until the story is at rest: the spotlight shows, and neither it nor the window has moved for three samples. */
async function atRest(page: Page) {
  let last = '';
  for (let still = 0, i = 0; still < 3 && i < 80; i++) {
    await page.waitForTimeout(250); // the sampling interval, not a guess at an end
    const now = await page.evaluate(() => { const s = document.querySelector('[data-testid="story-spotlight"]')?.getBoundingClientRect(); return s ? `${scrollY}:${s.top}:${s.left}:${s.width}:${s.height}` : ''; });
    still = now && now === last ? still + 1 : 0;
    last = now;
  }
}

for (const [w, h] of [[1440, 900], [1280, 800]] as const) for (const theme of ['dark', 'light'] as const) {
  test(`the story guides the reader at ${w}x${h} (${theme})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the desktop and laptop windows');
    test.setTimeout(300_000);
    await page.setViewportSize({ width: w, height: h });
    if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
    // every animation frame: whether the story is scrolling the window (from its scrollBy until the window stays put for
    // three frames) and whether the spotlight shows
    await page.addInitScript(() => {
      const log: { m: boolean; s: boolean; f: string | null }[] = [];
      const w = window as unknown as { __motion: typeof log };
      w.__motion = log;
      let moving = false, y = -1, same = 0;
      const by = window.scrollBy.bind(window) as (...a: unknown[]) => void;
      window.scrollBy = ((...a: unknown[]) => { moving = true; same = 0; by(...a); }) as typeof window.scrollBy;
      const tick = () => {
        same = scrollY === y ? same + 1 : 0; y = scrollY;
        if (same >= 3) moving = false;
        log.push({ m: moving, s: !!document.querySelector('[data-testid="story-spotlight"]'), f: new URLSearchParams(location.search).get('frame') });
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    });
    await page.goto('/?story');
    await page.getByTestId('story-start').click({ timeout: 60_000 });
    const coach = page.getByTestId('story-coach');
    const spot = page.getByTestId('story-spotlight');
    const frame = () => new URL(page.url()).searchParams.get('frame');
    for (const id of STEPS) {
      await expect.poll(frame, { timeout: 60_000 }).toBe(id);
      for (const step of ['target', 'result'] as const) {
        await atRest(page);
        await expect(spot).toBeVisible();
        expect(await guided(page), `${id}, ${step}`).toEqual([]);
        if (SHOTS) await page.screenshot({ path: `${SHOTS}/${w}x${h}-${theme}-${STEPS.indexOf(id) + 1}-${id}-${step}.png` });
        if (step === 'target') await coach.getByRole('button', { name: 'Skip' }).click({ timeout: 30_000 });
        await expect(coach.getByRole('button', { name: 'Next' })).toBeVisible({ timeout: 30_000 });
      }
      await coach.getByRole('button', { name: 'Next' }).click();
    }
    // the spotlight never showed while the story scrolled the window
    const log = await page.evaluate(() => (window as unknown as { __motion: { m: boolean; s: boolean; f: string | null }[] }).__motion);
    expect([...new Set(log.filter((x) => x.m && x.s).map((x) => `${x.f}: the spotlight showed while the story scrolled`))]).toEqual([]);
  });
}

test('with reduced motion the spotlight is a still highlight', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'desktop only');
  test.setTimeout(120_000);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto('/?frame=fix');
  const spot = page.getByTestId('story-spotlight');
  await expect(spot).toBeVisible({ timeout: 60_000 });
  const cs = await spot.evaluate((e) => { const s = getComputedStyle(e); return { t: s.transitionDuration, a: s.animationName }; });
  expect(Math.max(...cs.t.split(',').map((d) => parseFloat(d)))).toBeLessThan(0.01);
  expect(cs.a).toBe('none');
});

// Every step of every demo (#600 M16 phase 12b), walked by the reader's own clicks on a laptop and a desktop window:
// what the story points at shows, unclipped and on top, the spotlight outlines it to within 2px and the coach line never
// covers it (spotProblems). A target below the fold of a dialog's own scroll box (the Fix's Publish, the story's
// chapter 2 before 2026-12-12) fails here.
const DEMOS = ['fix', 'delivery', 'offer', 'request', 'environment', 'preview'] as const;
for (const [w, h] of [[1280, 800], [1440, 900]] as const) for (const id of DEMOS) {
  test(`every step of the ${id} demo shows what it points at, at ${w}x${h}`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the desktop and laptop windows');
    test.setTimeout(420_000);
    await page.setViewportSize({ width: w, height: h });
    const problems: string[] = [];
    await walkDemo(page, id, problems, SHOTS);
    expect(problems).toEqual([]);
  });
}
