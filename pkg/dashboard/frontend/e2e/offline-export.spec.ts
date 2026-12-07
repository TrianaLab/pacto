import { test, expect } from '@playwright/test';
import { DOC_ORIGIN } from './ports';

// The offline `pacto doc` export opens on the dashboard (#600 M11): its index.html is the dashboard's page with the
// snapshot inline (window.__PACTO_STATIC__), and the router serves the mockup's service and contract pages from the
// legacy fixtures (src/app/data/api/offline.ts).
test('the doc export draws the service and contract pages from its static fixtures', async ({ page }) => {
  await page.goto(`${DOC_ORIGIN}/index.html`);
  const name = await page.evaluate(() => (globalThis as { __PACTO_STATIC__?: { service?: string } }).__PACTO_STATIC__?.service || '');
  expect(name, 'the offline export did not name its service').not.toBe('');
  await expect(page).toHaveURL(new RegExp(`#/services/${encodeURIComponent(name)}$`), { timeout: 60_000 });
  await expect(page.locator('#app h1')).toContainText(name, { timeout: 30_000 });
  await expect(page.locator('#app [role=alert]')).toHaveCount(0);

  await page.goto(`${DOC_ORIGIN}/index.html#/services/${encodeURIComponent(name)}/contract`);
  await expect(page.locator('#app h1')).toContainText(name, { timeout: 30_000 });
  await expect(page.locator('#app [role=alert]')).toHaveCount(0);
  // every other address lands on the export's service
  await page.goto(`${DOC_ORIGIN}/index.html#/delivery`);
  await expect(page).toHaveURL(new RegExp(`#/services/${encodeURIComponent(name)}$`));
});
