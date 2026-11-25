import { test, expect } from '@playwright/test';

// The fleet map at real sizes (509-S12, AC12; #600): the demo serves a generated fleet of N
// services (?fleet=N, internal/fleetgen) and the full-screen map draws it: no refusal, the
// Groups level asks for no node page and the map paints. Every PR runs 400 and 3000 in the
// scale leg (make test-browser PW_LEG=scale, alone on one worker) and asserts the first paint
// after the demo is ready and the p95 frame time while zooming within their budgets;
// PACTO_LAYOUT_FULL=1 (make test-browser-layout-full: nightly and on the Version PR) adds
// 10000. Elsewhere the times are logged only. The engine's snapshot build in wasm is
// recorded, never asserted: it is the demo engine, not the product path.
test.describe.configure({ mode: 'serial' });

const FULL = !!process.env.PACTO_LAYOUT_FULL;
const SIZES = FULL ? [400, 3000, 10000] : [400, 3000];
// Wall-clock budgets hold only where the spec runs alone.
const ASSERT = FULL || process.env.PW_LEG === 'scale';
// First paint after ready and p95 frame while zooming, in ms.
const BUDGET: Record<number, { paint: number; frame: number }> = { 3000: { paint: 1500, frame: 20 }, 10000: { paint: 3000, frame: 33 } };

type Hooks = { bench: () => { frames: number[]; p95: number }; idle: () => Promise<void>; view: () => { k: number; level: number } };
type Served = { path: string; start: number; end: number };
type Window2 = Window & { __fleetMap?: Hooks; __pactoReady?: Promise<void>; __mapPaths?: string[]; __served?: Served[] };

for (const n of SIZES) {
  test(`the map draws a generated fleet of ${n} services`, async ({ page }) => {
    // The wasm engine builds the whole snapshot at boot: minutes at 10000 on a CI runner.
    test.setTimeout(n >= 10000 ? 900_000 : 300_000);
    // Every API path the app asks, read where boot.js routes it (Playwright's
    // interception never sees a wasm-served fetch).
    await page.addInitScript(() => {
      const w = window as unknown as Window2 & { __pactoServe?: unknown };
      type Serve = (...a: unknown[]) => unknown;
      let real: Serve | null = null;
      w.__mapPaths = [];
      w.__served = [];
      Object.defineProperty(window, '__pactoServe', {
        configurable: true,
        get() {
          if (!real) return undefined;
          return (...a: unknown[]) => {
            const path = String(a[1]);
            w.__mapPaths!.push(path);
            const s: Served = { path, start: performance.now(), end: 0 };
            w.__served!.push(s);
            return Promise.resolve(real!(...a)).finally(() => { s.end = performance.now(); });
          };
        },
        set(v: Serve) { real = v; },
      });
    });
    const t0 = Date.now();
    await page.goto(`/?fleet=${n}#/fleet/graph`);
    await page.evaluate(() => (window as unknown as Window2).__pactoReady);
    const ready = Date.now();
    await page.waitForFunction(() => ((window as unknown as Window2).__fleetMap?.bench().frames.length ?? 0) > 0, null, { timeout: 120_000 });
    const paint = Date.now() - ready;
    // Where the first paint went: the engine's answer to the map read (and the reads queued
    // before it in the same worker), the read and parse in the page, and the first draw.
    const where = await page.evaluate(() => {
      const w = window as unknown as Window2;
      const m = (name: string) => performance.getEntriesByName(name, 'measure')[0]?.duration ?? -1;
      const map = w.__served!.find((s) => s.path.startsWith('/api/fleet/map?') || s.path === '/api/fleet/map');
      const before = map ? w.__served!.filter((s) => s.start < map.start && s.end > map.start).map((s) => `${s.path.split('?')[0]} ${Math.round(s.end - s.start)} ms`) : [];
      return { serve: map ? Math.round(map.end - map.start) : -1, fetch: Math.round(m('fleetmap:fetch')), draw: Math.round(m('fleetmap:first-draw')), queued: before };
    });

    await expect(page.getByTestId('fleet-map').getByRole('alert'), 'the map never refuses a fleet').toHaveCount(0);
    await expect(page.getByTestId('fleet-map-summary')).toContainText(/\d/);
    await page.evaluate(() => (window as unknown as Window2).__fleetMap!.idle());
    const fit = await page.evaluate(() => (window as unknown as Window2).__fleetMap!.view());
    const nodePages = () => page.evaluate(() => (window as unknown as Window2).__mapPaths!.filter((p) => p.startsWith('/api/fleet/map/nodes')).length);
    if (n >= 3000) expect(fit.level, `${n} services fit at the Groups level`).toBe(0);
    if (fit.level === 0) expect(await nodePages(), 'the Groups level asks for no node page').toBe(0);

    // Zoom in about the centre, through Services and Names, the way a reader does.
    const box = (await page.getByTestId('fleet-map').locator('canvas[role="img"]').boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    for (let i = 0; i < 24; i++) {
      await page.mouse.wheel(0, -120);
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => r(null))));
    }
    await page.evaluate(() => (window as unknown as Window2).__fleetMap!.idle());
    const zoomed = await page.evaluate(() => (window as unknown as Window2).__fleetMap!.view());
    expect(zoomed.level, 'zooming in leaves the Groups level').toBeGreaterThan(0);
    expect(await nodePages(), 'past the Groups level the groups in view load their nodes').toBeGreaterThan(0);
    const frames = (await page.evaluate(() => (window as unknown as Window2).__fleetMap!.bench().frames)).slice(-24).sort((a, b) => a - b);
    const p95 = frames[Math.min(frames.length - 1, Math.floor(frames.length * 0.95))] ?? 0;

    const timing = `fleet=${n}: snapshot build and boot ${ready - t0} ms, first map paint ${paint} ms after ready (map serve ${where.serve} ms, read and parse ${where.fetch} ms, first draw ${where.draw} ms, in flight before it: ${where.queued.join(', ') || 'none'}), zoom p95 frame ${p95.toFixed(1)} ms`;
    console.log(timing);
    test.info().annotations.push({ type: 'timing', description: timing });
    const budget = BUDGET[n];
    if (ASSERT && budget) {
      expect(paint, `first map paint at ${n} services`).toBeLessThanOrEqual(budget.paint);
      expect(p95, `p95 frame while zooming at ${n} services`).toBeLessThanOrEqual(budget.frame);
    }
  });
}
