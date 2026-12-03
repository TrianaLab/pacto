import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// The change feed (#600 P15) against the built WASM demo: the window and the type are
// URL keys every control changes, each change opens its entity and the table waits
// behind its toggle. A fresh demo has seen no second snapshot, so its feed holds only the
// delivery story's changes; one publish of payments-service is added, as a later snapshot
// would record it.
const T = 20_000;

function addPublish(): void {
  type Serve = (m: string, p: string, b: string | null, h?: unknown) => Promise<{ status: number; body: string; contentType: string }>;
  const ev = { at: new Date().toISOString(), type: 'publish', source: 'snapshot', text: 'payments-service 2.0.1 published',
    entity: { kind: 'service', key: 'payments-service', label: 'payments-service', href: '/fleet/services/payments-service' } };
  const prev = Object.getOwnPropertyDescriptor(window, '__pactoServe');
  let real: Serve | null = null;
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() {
      const inner = (prev?.get ? prev.get.call(window) : real) as Serve | null;
      return inner ? async (m: string, p: string, b: string | null, h?: unknown) => {
        const res = await inner(m, p, b, h);
        const q = new URLSearchParams(p.split('?')[1] ?? '');
        if (!p.startsWith('/api/fleet/feed') || res.status !== 200 || (q.get('type') && q.get('type') !== 'publish')) return res;
        const doc = JSON.parse(res.body);
        // Newest first, as the server orders it: the demo's delivery events can be future-dated.
        doc.events = [ev, ...(doc.events ?? [])].sort((a: { at: string }, b: { at: string }) => Date.parse(b.at) - Date.parse(a.at));
        doc.total += 1;
        doc.counts = { ...doc.counts, publish: (doc.counts?.publish ?? 0) + 1 };
        return { ...res, body: JSON.stringify(doc) };
      } : undefined;
    },
    set(v: Serve) { if (prev?.set) prev.set.call(window, v); else real = v; },
  });
}

test.describe('the change feed', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(addPublish);
    await appReady(page, '/#/fleet/feed');
    await expect(page.getByTestId('feed-answer')).toContainText(/changes? in the last 24 hours/, { timeout: T });
  });

  test('the window and the type change the route, and the answer follows', async ({ page }) => {
    await page.getByTestId('feed-window').getByRole('link', { name: '7 days' }).click();
    await expect(page).toHaveURL(/#\/fleet\/feed\?window=7d/);
    await expect(page.getByTestId('feed-answer')).toContainText('in the last 7 days', { timeout: T });
    await page.getByTestId('feed-type').getByRole('link', { name: /^Published/ }).click();
    await expect(page).toHaveURL(/type=publish/);
    await expect(page.getByTestId('feed-window').getByRole('link', { name: '7 days' })).toHaveAttribute('aria-current', 'true');
  });

  test('a change opens its entity, and the table opens only on request', async ({ page }) => {
    await expect(page.locator('main table')).toHaveCount(0);
    await page.getByTestId('feed-table').getByRole('button').click();
    await expect(page.locator('main table')).toBeVisible();
    await page.getByTestId('feed-event').getByRole('link', { name: 'payments-service 2.0.1 published' }).click();
    await expect(page).toHaveURL(/#\/fleet\/services\/payments-service$/);
  });
});
