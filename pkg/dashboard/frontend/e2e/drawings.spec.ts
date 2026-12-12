import { test, expect } from '@playwright/test';
import { appReady, loaded } from './page';

// Every drawing the redesign kept (#600 M16, maintainer 2026-12-11: no 3D model, fleet map or dynamic ladder is given up)
// still renders on its page: the 2D fleet map on Home, a team and a domain; the isometric model on a service and an
// offering; the Delivery ladders; a service's own ladder; the Build platform map that Path to production draws; the Explain
// cause diagram; the layered graph of every ladder; and the Metrics line chart. A page that flattens one of them into a list fails here.
const DRAWINGS: [string, string, string][] = [
  ['#/', '[data-tour="fleet-map"]', 'the 2D fleet map on Home'],
  ['#/teams/payments', '[data-tour="fleet-map"]', "the 2D fleet map on a team's page"],
  ['#/domains/payments', '.iso-stage, [data-tour="fleet-map"]', "the drawing on a domain's page"],
  ['#/services/payments-service', '.iso-stage svg.iso-svg .iso-n', "the isometric model on a service's page"],
  ['#/services/payments-service', '.svc-lad', "the ladder on a service's page"],
  ['#/offerings/postgresql', '.iso-stage svg.iso-svg .iso-n', "the isometric model on an offering's page"],
  ['#/delivery', '#lm-h', 'the dynamic ladders on Delivery'],
  ['#/build/path', '.metro', 'the platform map on Path to production'],
  ['#/build/path', '[data-bk-lg] .lg-flow', 'every ladder as one layered graph on Path to production'],
  ['#/?drill=checks%3Aorders-service%3Aruntime', '.drill svg', 'the Explain cause diagram'],
  ['#/metrics', 'svg.lc', 'the line chart on Metrics'],
];

test('every kept drawing renders on its page', async ({ page }) => {
  test.setTimeout(180_000);
  await appReady(page);
  const missing: string[] = [];
  for (const [hash, sel, what] of DRAWINGS) {
    await page.evaluate((h) => { location.hash = h; }, hash);
    await loaded(page);
    // a drawing kept under a fold draws once the reader opens it
    if (sel.startsWith('[data-bk-lg]')) await page.locator('main .view.on [data-bk-lg]').evaluate((d) => { (d as HTMLDetailsElement).open = true; }).catch(() => {});
    try { await expect(page.locator(sel.startsWith('.drill') ? sel : sel.split(', ').map((x) => `main .view.on ${x}`).join(', ')).first()).toBeAttached({ timeout: 15_000 }); } catch { missing.push(`${hash}: ${what} (${sel})`); }
  }
  expect(missing, missing.join('\n')).toEqual([]);
});
