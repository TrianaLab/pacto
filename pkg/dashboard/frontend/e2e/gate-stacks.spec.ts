import { test, expect, type Page } from '@playwright/test';
import { appReady, settle } from './ready';
import { detectorProblems, gateMode, installScaleFixture } from './layoutGate';

// gateStacksDoNotOverlap (#600 P36e, maintainer report 2026-11-29): on Delivery's metro map
// no two gate stacks or waiting counts intersect and each sits on its own line's segment
// (gateOnLine), at 390, 1024, 1280, 1440 and 1920, in the demo, at 3k and on parallel
// ladders that share a column and cross (the shape the maintainer saw collide before
// production). The layout matrix runs the same detector over every route at its widths.

const WIDTHS = [390, 1024, 1280, 1440, 1920];

/**
 * Parallel ladders: no ladder declared, so every chain is a line. Two dev environments
 * feed a column of three qa environments crosswise (dev-a into qa-b and qa-c, dev-b into
 * qa-a), so two lines cross on their way to prod, and every environment holds changes,
 * so a waiting count sits on the segment into each.
 */
function installParallelLadders(): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null, headers?: Record<string, string>) => Promise<ServeResult>;
  let real: Serve | null = null;
  const envs = [
    { environment: 'dev-a', upstream: [] as string[] },
    { environment: 'dev-b', upstream: [] as string[] },
    { environment: 'qa-a', upstream: ['dev-b'] },
    { environment: 'qa-b', upstream: ['dev-a'] },
    { environment: 'qa-c', upstream: ['dev-a'] },
    { environment: 'prod', upstream: ['qa-a', 'qa-b', 'qa-c'] },
    { environment: 'prod-eu', upstream: ['prod'] },
  ];
  const wrapped: Serve = async (method, path, body, headers) => {
    const res = await real!(method, path, body, headers);
    const route = path.split('?')[0];
    if (method !== 'GET' || res.status !== 200 || route !== '/api/delivery/inbox') return res;
    const doc = JSON.parse(res.body) as Record<string, unknown>;
    doc.ladder = { declared: [], confirmed: [], proposal: [] };
    doc.byEnvironment = envs.map((e, i) => ({ ...e, held: 3 + i * 7, frozen: 0, errored: 0 }));
    return { ...res, body: JSON.stringify(doc) };
  };
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() { return real ? wrapped : undefined; },
    set(v: Serve) { real = v; },
  });
}

const VARIANTS: [string, ((page: Page) => Promise<void>) | null][] = [
  ['demo', null],
  ['3k', (page) => page.addInitScript(installScaleFixture)],
  ['parallel ladders', (page) => page.addInitScript(installParallelLadders)],
];

for (const [variant, install] of VARIANTS) {
  for (const route of ['#/delivery', '#/delivery/inbox']) {
    test(`gate stacks never overlap and sit on their own line: ${variant} ${route}`, async ({ page }) => {
      test.setTimeout(120_000);
      if (install) await install(page);
      await appReady(page, `/${route}`);
      await gateMode(page);
      await expect(page.getByTestId('metro-map')).toBeVisible({ timeout: 30_000 });
      const found: string[] = [];
      let markers = 0;
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: width < 700 ? 844 : 900 });
        await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
        await settle(page);
        markers = Math.max(markers, await page.locator('[data-testid="metro-map"] [data-marker]').count());
        found.push(...(await detectorProblems(page)).filter((p) => /^(gateOnLine|gateStacksDoNotOverlap)/.test(p)).map((p) => `${width}: ${p}`));
      }
      if (variant === 'parallel ladders') expect(markers, 'the fixture puts waiting counts on the map').toBeGreaterThan(1);
      expect(found).toEqual([]);
    });
  }
}
