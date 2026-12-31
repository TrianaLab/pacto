import { test, expect, type Page } from '@playwright/test';
import { appReady, loaded } from './page';
import { overlapCheck } from './iso-overlap';

// The isometric states (#600 M15e) on the WASM demo, at 1440 and 390: each draws its stage in place of the 2D figure,
// nothing in it overlaps or is clipped (iso-overlap.ts), the Legend scrolls by wheel and keys without moving the scene, and Home
// draws the whole fleet in 2D, a focused service in 3D (#600 M15t). Overviews, owner, impact, compare and history charts stay 2D.

const WIDTHS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
// R8-28 (RC39): the overlap and label-size check runs at every width the audit reads (390, 1280, 1440), light and dark
const LAYOUTS = [...WIDTHS, { width: 1280, height: 800 }].flatMap((v) => (['light', 'dark'] as const).map((theme) => ({ ...v, theme })));
// the focused entity pages whose focus figure is drawn in isometric, at their demo names (e2e-functional/route-map.yaml)
const PAGES = [
  '#/services/payments-reconciler', '#/services/payments-service', '#/services/api-gateway', '#/services/orders-service', '#/services/payments-reconciler/contract', '#/services/payments-reconciler/v/2.0.0', '#/stages/payments/prod',
  '#/offerings/postgresql', '#/golden-paths/http-service', '#/domains/payments', '#/clusters/eu-prod', '#/externals/stripe',
  '#/vulnerabilities/CVE-2026-48213', '#/build/path/sources/k8s-production-mesh', '#/people/james.wilson',
];
// a target or repository address has more than one segment: the copy keeps those pages 2D
const FLAT = ['#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/orders-service', '#/repositories/github.com/trianalab/orders-service', '#/owners/payments', '#/services/payments-reconciler/changes'];
const STAGE = '.view.on .iso-stage';

async function open(page: Page, hash: string) {
  await page.evaluate((h) => { location.hash = h; }, hash);
  await loaded(page);
}
async function drawn(page: Page, where: string) {
  const st = page.locator(STAGE).first();
  await expect(st, `${where} draws an isometric stage`).toBeVisible();
  await expect(st.locator('svg.iso-svg .iso-n').first()).toBeAttached();
  // the scene settles: the SVG is placed below the controls on the next frames
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(r)))));
  return st;
}

for (const vp of LAYOUTS) {
  test.describe(`at ${vp.width} ${vp.theme}`, () => {
    test.use({ viewport: { width: vp.width, height: vp.height } });
    test('every isometric page draws its stage over a hidden 2D figure with nothing overlapping, clipped or too small to read', async ({ page }) => {
      test.setTimeout(180_000);
      await appReady(page, `/index.html?live=0&theme=${vp.theme}#/`);
      const problems: string[] = [];
      const pages = [...PAGES];
      // Build's one-ladder drill, at the first ladder the demo's platform map names
      await open(page, '#/build/path');
      const lid = await page.locator('.view.on .mt-lb[data-mhl]').first().getAttribute('data-mhl');
      expect(lid, 'the demo platform map has a ladder').toBeTruthy();
      pages.push(`#/build/path?focus=ladder:${encodeURIComponent(lid!)}`);
      for (const h of pages) {
        await open(page, h);
        const st = await drawn(page, h);
        if (!h.startsWith('#/build')) await expect(st.locator('xpath=following-sibling::div[contains(@class,"fbody")]'), `${h}: the 2D figure stays in the page, hidden`).toBeHidden();
        else await expect(page.locator('.view.on .mt-map')).toBeHidden();
        // the scene comes to rest: a label scale that reframes the drawing must not swap two framings every frame (the golden
        // path at 390 did, so no control on it was ever stable enough to click)
        const swaps = await page.evaluate(async () => { let c = 0; const mo = new MutationObserver((ms) => { c += ms.length; }); document.querySelectorAll('.view.on svg.iso-svg').forEach((s) => mo.observe(s, { attributes: true, attributeFilter: ['viewBox', 'class'] })); await new Promise((f) => setTimeout(f, 1000)); mo.disconnect(); return c; });
        // a framing still settling changes a few times; a loop swaps every frame (about 60 a second)
        if (swaps > 8) problems.push(`${h}: the scene keeps reframing (${swaps} viewBox or level changes in 1 s)`);
        const r = await overlapCheck(page);
        expect(r.count, `${h}: labels to check`).toBeGreaterThan(0);
        problems.push(...r.problems.map((p) => `${h}: ${p}`));
      }
      expect(problems, problems.join('\n')).toEqual([]);
      for (const h of FLAT) { await open(page, h); await expect(page.locator(STAGE), `${h} stays 2D`).toHaveCount(0); }
    });
  });
}

for (const vp of WIDTHS) {
  test.describe(`at ${vp.width}`, () => {
    test.use({ viewport: vp });

    test('the Legend scrolls by wheel and keys and never moves the scene', async ({ page }) => {
      // R5-23 (RC40): the legend lists only what the drawing draws, so a short window is what makes it scroll
      await page.setViewportSize({ width: 1280, height: 560 });
      await appReady(page, '/index.html?live=0#/services/payments-reconciler');
      const st = await drawn(page, 'the service page');
      const vpT = () => st.locator('svg.iso-svg > .vp').getAttribute('transform');
      await st.locator('[data-iso-leg]').click();
      const leg = st.locator('.iso-leg');
      await expect(leg).toBeFocused();
      const before = await vpT();
      const box = (await leg.boundingBox())!;
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      await page.mouse.wheel(0, 400);
      await expect.poll(() => leg.evaluate((e) => e.scrollTop), { message: 'the wheel scrolls the list' }).toBeGreaterThan(0);
      const top = await leg.evaluate((e) => e.scrollTop);
      await page.keyboard.press('PageDown');
      await expect.poll(() => leg.evaluate((e) => e.scrollTop), { message: 'keys scroll the list' }).toBeGreaterThan(top);
      expect(await vpT(), 'the scene behind the list does not move').toBe(before);
      await page.keyboard.press('Escape');
      await expect(leg).toHaveCount(0);
      await expect(st.locator('[data-iso-leg]')).toBeFocused();
    });

    test('cold test 8 B1: the wheel over a service page drawing scrolls the page and never leaves it', async ({ page }) => {
      await appReady(page, '/index.html?live=0#/services/payments-reconciler');
      const st = await drawn(page, 'the service page');
      const box = (await st.boundingBox())!;
      await page.mouse.move(box.x + box.width / 2, box.y + Math.min(box.height / 2, 200));
      const vpT = () => st.locator('svg.iso-svg > .vp').getAttribute('transform');
      const before = await vpT();
      for (let i = 0; i < 6; i++) { await page.mouse.wheel(0, 120); await page.waitForTimeout(60); }
      for (let i = 0; i < 6; i++) { await page.mouse.wheel(0, -120); await page.waitForTimeout(60); }
      expect(page.url(), 'the page stays').toContain('#/services/payments-reconciler');
      expect(await vpT(), 'the drawing did not zoom').toBe(before);
    });

    test('Home draws the fleet in 2D, the context bar\'s service opens its 3D and Whole fleet returns', async ({ page }) => {
      test.setTimeout(120_000);
      await appReady(page, '/index.html?live=0#/');
      const wrap = page.locator('#mapwrap'), st = wrap.locator('.graph > .iso-stage');
      await expect(page.locator('canvas#cv'), 'the whole fleet in 2D').toBeVisible();
      await expect(st, 'no 3D of the whole fleet').toHaveCount(0);
      await page.evaluate(() => { location.hash = '#/?ctx=svc:payments-reconciler'; });
      await expect(wrap).toHaveAttribute('data-focus', 'payments-reconciler');
      await expect(st.locator('.iso-crumb')).toHaveText(/ › payments-reconciler$/);
      const r = await overlapCheck(page);
      expect(r.problems, r.problems.join('\n')).toEqual([]);
      await st.locator('[data-iso-up]').click();
      await expect(wrap).toHaveAttribute('data-focus', '');
      await expect(page.locator('canvas#cv'), 'the 2D map is back').toBeVisible();
    });
  });
}
