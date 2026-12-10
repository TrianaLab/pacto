import { test, expect, type Page } from '@playwright/test';
import { appReady, loaded } from './page';
import { overlapCheck } from './iso-overlap';

// The isometric states (#600 M15e) on the WASM demo, at 1440 and 390: each draws its stage in place of the 2D figure,
// nothing in it overlaps or is clipped (iso-overlap.ts), the Models list scrolls by wheel and keys without moving the scene, and Home's Details fades the
// neighbourhood in over the map and back out. Overviews, owner, impact, compare and history charts stay 2D.

const WIDTHS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
// the focused entity pages whose focus figure is drawn in isometric, at their demo names (e2e-functional/route-map.yaml)
const PAGES = [
  '#/services/payments-reconciler', '#/services/payments-service', '#/services/api-gateway', '#/services/orders-service', '#/services/payments-reconciler/contract', '#/services/payments-reconciler/v/2.0.0', '#/stages/payments/prod',
  '#/offerings/postgresql', '#/golden-paths/http-service', '#/domains/payments', '#/clusters/eu-prod', '#/externals/stripe',
  '#/vulnerabilities/CVE-2026-48213', '#/sources/k8s-production-mesh', '#/people/james.wilson',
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

for (const vp of WIDTHS) {
  test.describe(`at ${vp.width}`, () => {
    test.use({ viewport: vp });

    test('every isometric page draws its stage over a hidden 2D figure with nothing overlapping or clipped', async ({ page }) => {
      test.setTimeout(180_000);
      await appReady(page, '/index.html?live=0#/');
      const problems: string[] = [];
      const pages = [...PAGES];
      // Build's one-ladder drill, at the first ladder the demo's platform map names
      await open(page, '#/build');
      const lid = await page.locator('.view.on .mt-lb[data-mhl]').first().getAttribute('data-mhl');
      expect(lid, 'the demo platform map has a ladder').toBeTruthy();
      pages.push(`#/build?focus=ladder:${lid}`);
      for (const h of pages) {
        await open(page, h);
        const st = await drawn(page, h);
        if (!h.startsWith('#/build')) await expect(st.locator('xpath=following-sibling::div[contains(@class,"fbody")]'), `${h}: the 2D figure stays in the page, hidden`).toBeHidden();
        else await expect(page.locator('.view.on .mt-map')).toBeHidden();
        const r = await overlapCheck(page);
        expect(r.count, `${h}: labels to check`).toBeGreaterThan(0);
        problems.push(...r.problems.map((p) => `${h}: ${p}`));
      }
      expect(problems, problems.join('\n')).toEqual([]);
      for (const h of FLAT) { await open(page, h); await expect(page.locator(STAGE), `${h} stays 2D`).toHaveCount(0); }
    });

    test('the Models list scrolls by wheel and keys and never moves the scene', async ({ page }) => {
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

    test('Details on Home draws the selected service in isometric and zooming out returns to the map', async ({ page }) => {
      test.setTimeout(120_000);
      // at Details, the context bar's service is selected on the map (the copy's syncMap) and drawn in isometric; on a
      // phone the selection panel covers the level buttons, so Details comes first
      await appReady(page, '/index.html?live=0#/');
      const wrap = page.locator('#mapwrap');
      await wrap.scrollIntoViewIfNeeded();
      await wrap.locator('#ladder [data-l="3"]').click();
      await expect(wrap.locator('#ladder [aria-current="step"]')).toHaveAttribute('data-l', '3');
      await page.evaluate(() => { location.hash = '#/?ctx=svc:payments-reconciler'; });
      await expect(wrap.locator('#panel')).toContainText('payments-reconciler');
      const st = wrap.locator(':scope > .iso-stage.iso-auto');
      await expect(st).toHaveClass(/\bin\b/);
      await expect(wrap).toHaveClass(/\biso-on\b/);
      await expect(st.locator('.iso-lv [aria-current="step"]')).toHaveText('Details');
      const r = await overlapCheck(page);
      expect(r.problems, r.problems.join('\n')).toEqual([]);
      await st.locator('[data-iso-up]').click();
      await expect(wrap.locator(':scope > .iso-stage')).toHaveCount(0);
      await expect(wrap.locator('#ladder [aria-current="step"]')).toHaveAttribute('data-l', '2');
    });
  });
}
