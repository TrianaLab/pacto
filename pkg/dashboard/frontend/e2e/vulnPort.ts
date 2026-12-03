import { expect, type Page, type Locator } from '@playwright/test';

// Shared steps of the vulnerability specs (515-S15 P10, #600 M10c): open the ported dashboard (next.html) on a
// mockup-scheme hash with live polling off, wait until the page region has drawn, and fail on any page error. The
// demo's signed evidence (examples/demo/source_vulnerabilities.go) answers CVE-2026-48213 affected on
// payments-reconciler up to its production revision, not affected (VEX) on payments-ledger and unknown (noSbom)
// on payments-worker; CVE-2026-39120 affected on payments-batch.
export const CVE = 'CVE-2026-48213';
export const CVE2 = 'CVE-2026-39120';

export async function openPort(page: Page, hash: string): Promise<string[]> {
  const errs: string[] = [];
  page.on('pageerror', (e) => errs.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error' && /Go program has already exited|engine failed to load/i.test(m.text())) errs.push(m.text()); });
  await page.goto(`/next.html?live=0${hash}`);
  await page.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60_000, polling: 100 });
  return errs;
}
export const view = (page: Page): Locator => page.locator('main .view.on').first();
// api(page, path): a GET through the page, which the demo routes into its engine
export const api = (page: Page, path: string): Promise<any> => page.evaluate(async (p) => (await fetch('.' + p)).json(), path);
export const noErrors = (errs: string[]) => expect(errs, 'no page error and no engine exit').toEqual([]);
