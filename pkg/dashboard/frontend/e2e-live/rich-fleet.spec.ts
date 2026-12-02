import { test, expect, type Page } from '@playwright/test';

// One demo fleet, three runtimes (#600 M11b): the WebAssembly demo, the
// Compose demo and the Kubernetes demo each open on a fleet as full as the
// approved mockup. This check reads the key counts through the API the page
// itself calls, from inside the page (the WebAssembly demo answers there),
// and opens Home to see the counts drawn.
//
//   PW_RICH           set to run this check: the suite's other callers run
//                     every spec here against fixtures that hold no organization
//   PW_BASE_URL       the runtime's documented URL
//   PW_RICH_PAGE      the dashboard page under it (default next.html)
//   PW_RICH_LOGIN     a Dex user to sign in as first (the Kubernetes demo)
//   PW_RICH_SKIP      counts the runtime cannot produce, comma-separated, each
//                     reported on the test rather than quietly absent
//
// Run: PW_RICH=1 PW_BASE_URL=http://127.0.0.1:4601/ npx playwright test --config playwright.live.config.ts e2e-live/rich-fleet.spec.ts

const PAGE = process.env.PW_RICH_PAGE ?? 'next.html';
const LOGIN = process.env.PW_RICH_LOGIN ?? '';
const SKIP = new Set((process.env.PW_RICH_SKIP ?? '').split(',').map((s) => s.trim()).filter(Boolean));
const T = 60_000;

// count is one figure the amendment names, read from the page's own API.
interface Count { name: string; path: string; min: number; read: (body: any) => number }

const COUNTS: Count[] = [
  { name: 'services', path: '/api/fleet/entities?kinds=service&limit=1', min: 50, read: (b) => b.total },
  { name: 'domains', path: '/api/fleet/entities?kinds=domain&limit=1', min: 15, read: (b) => b.total },
  { name: 'moving', path: '/api/delivery/inflight', min: 1, read: (b) => b.moving },
  { name: 'decisions', path: '/api/delivery/inflight', min: 1, read: (b) => (b.decisions ?? []).length },
  // more than one page of 31 rows
  { name: 'feed', path: '/api/fleet/feed', min: 32, read: (b) => b.total },
  { name: 'audit', path: '/api/audit', min: 1, read: (b) => (b.events ?? []).length },
];

async function dexLogin(page: Page, user: string): Promise<void> {
  await page.goto('./');
  await page.getByRole('link', { name: 'Sign in with OIDC', exact: true }).first().click({ timeout: T });
  await page.locator('input[name="login"]').fill(`${user}@example.com`, { timeout: T });
  await page.locator('input[name="password"]').fill('password');
  await page.locator('button[type="submit"]').click();
  await expect(page.getByTestId('identity')).toContainText('Signed in as', { timeout: T });
}

async function openHome(page: Page): Promise<void> {
  await page.goto(`${PAGE}?live=0#/`);
  await expect(page.locator('.asof-t').first()).toBeVisible({ timeout: 120_000 });
}

async function read(page: Page, path: string): Promise<{ status: number; body: any }> {
  return page.evaluate(async (u) => {
    const r = await fetch(u, { headers: { Accept: 'application/json' } });
    return { status: r.status, body: r.ok ? await r.json() : await r.text() };
  }, path);
}

test.skip(!process.env.PW_RICH, 'set PW_RICH to check a runtime\'s demo fleet');

test('the demo fleet is as full as the mockup: services, domains, moving changes, decisions, feed pages and audit events', async ({ page }) => {
  test.setTimeout(240_000);
  if (LOGIN) await dexLogin(page, LOGIN);
  await openHome(page);
  const got: string[] = [];
  for (const c of COUNTS) {
    if (SKIP.has(c.name)) {
      test.info().annotations.push({ type: 'skipped count', description: `${c.name}: this runtime does not produce it (PW_RICH_SKIP)` });
      continue;
    }
    // A snapshot still filling reads low: ask again until the figure holds.
    await expect.poll(async () => {
      const r = await read(page, c.path);
      expect(r.status, `${c.path} answered ${r.status}: ${String(r.body).slice(0, 200)}`).toBe(200);
      return c.read(r.body) ?? 0;
    }, { message: `${c.name} (${c.path}) is below ${c.min}`, timeout: T }).toBeGreaterThanOrEqual(c.min);
    got.push(c.name);
  }
  test.info().annotations.push({ type: 'counts checked', description: got.join(', ') });

  // Home draws them: changes moving, and never an empty fix list for a
  // fleet with work.
  await openHome(page);
  const main = page.locator('main');
  await expect(main.locator('h1').first()).toBeVisible({ timeout: T });
  if (!SKIP.has('moving')) await expect(page.locator('.home-now .lm-sum').first()).toContainText(/\b[1-9]\d* moving\b/, { timeout: T });
  if (!SKIP.has('fix')) await expect(main).not.toContainText('Nothing to fix.');
});
