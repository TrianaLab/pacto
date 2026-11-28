import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// Portal deep links (#600 P32) against the built WASM demo, started as a dashboard with
// --portal-name Catalog and --portal-entity-url https://catalog.example/{kind}/{name}:
// the capabilities answer carries the portal as the server would serve it.
const T = 20_000;

function withPortal(): void {
  type Serve = (m: string, p: string, b: string | null, h?: unknown) => Promise<{ status: number; body: string; contentType: string }>;
  const prev = Object.getOwnPropertyDescriptor(window, '__pactoServe');
  let real: Serve | null = null;
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() {
      const inner = (prev?.get ? prev.get.call(window) : real) as Serve | null;
      return inner ? async (m: string, p: string, b: string | null, h?: unknown) => {
        const res = await inner(m, p, b, h);
        if (p.split('?')[0] !== '/api/capabilities' || res.status !== 200) return res;
        return { ...res, body: JSON.stringify({ ...JSON.parse(res.body), portal: { name: 'Catalog', entityURL: 'https://catalog.example/{kind}/{name}' } }) };
      } : undefined;
    },
    set(v: Serve) { if (prev?.set) prev.set.call(window, v); else real = v; },
  });
}

test.describe('portal deep links', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(withPortal);
  });

  test('the Overview leads with impact and its catalog context is a link that changes the route', async ({ page }) => {
    await appReady(page, '/#/fleet?showing=all');
    const pillars = page.locator('.ov-pillars > article');
    await expect(pillars.first()).toHaveAttribute('data-testid', 'pillar-impact', { timeout: T });
    await expect(page.getByTestId('pillar-context')).toHaveCount(0);
    const ctx = page.getByTestId('pillar-context-portal');
    await expect(ctx).toContainText('live in Catalog');
    await ctx.getByRole('link', { name: 'See them' }).click();
    await expect(page).toHaveURL(/declaration=declared/);
  });

  test('an entity page opens the entity in the portal', async ({ page, context }) => {
    await context.route('https://catalog.example/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<title>Catalog</title>' }));
    await appReady(page, '/#/fleet/services/payments-service');
    const link = page.getByTestId('portal-link');
    await expect(link).toHaveText('Open in Catalog', { timeout: T });
    await expect(link).toHaveAttribute('href', 'https://catalog.example/service/payments-service');
    const [popup] = await Promise.all([page.waitForEvent('popup'), link.click()]);
    await expect(popup).toHaveURL('https://catalog.example/service/payments-service');
  });
});
