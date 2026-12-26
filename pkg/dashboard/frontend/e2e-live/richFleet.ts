import { test, expect, type Page } from '@playwright/test';

// The rich demo fleet's key counts (#600 M11b), shared by the browser check of
// each runtime: e2e-live/rich-fleet.spec.ts (Compose and Kubernetes) and
// e2e/rich-fleet.spec.ts (the WebAssembly demo).

const T = 60_000;

// count is one figure the amendment names, read from the page's own API.
interface Count { name: string; path: string; min: number; read: (body: any) => number }

const COUNTS: Count[] = [
  { name: 'services', path: '/api/fleet/entities?kinds=service&limit=1', min: 50, read: (b) => b.total },
  { name: 'domains', path: '/api/fleet/entities?kinds=domain&limit=1', min: 15, read: (b) => b.total },
  // the changes moving now are the served fact delivery.moving (pkg/facts), the one figure Home and Delivery draw
  { name: 'moving', path: '/api/facts?keys=delivery.moving&rows=0', min: 1, read: (b) => b.facts?.[0]?.total },
  { name: 'decisions', path: '/api/delivery/inflight', min: 1, read: (b) => (b.decisions ?? []).length },
  // more than one page of 31 rows
  { name: 'feed', path: '/api/fleet/feed', min: 32, read: (b) => b.total },
  { name: 'audit', path: '/api/audit', min: 1, read: (b) => (b.events ?? []).length },
];

export async function dexLogin(page: Page, user: string): Promise<void> {
  await page.goto('./');
  await page.getByRole('link', { name: 'Sign in with OIDC', exact: true }).first().click({ timeout: T });
  await page.locator('input[name="login"]').fill(`${user}@example.com`, { timeout: T });
  await page.locator('input[name="password"]').fill('password');
  await page.locator('button[type="submit"]').click();
  // the frame's person chip names who the dashboard reads as once the session holds
  await expect(page.locator('.who').first()).toHaveAttribute('title', /^Signed in as /, { timeout: T });
}

async function openHome(page: Page, at: string): Promise<void> {
  await page.goto(`${at}?live=0#/`);
  await expect(page.locator('.asof-t').first()).toBeVisible({ timeout: 120_000 });
}

async function read(page: Page, path: string): Promise<{ status: number; body: any }> {
  return page.evaluate(async (u) => {
    const r = await fetch(u, { headers: { Accept: 'application/json' } });
    return { status: r.status, body: r.ok ? await r.json() : await r.text() };
  }, path);
}

export const RICH_TITLE = 'the demo fleet is as full as a real organization: services, domains, moving changes, decisions, feed pages and audit events';

// checkRichFleet asserts every count not in skip, then that Home draws them.
// at is the dashboard page, login a Dex user to sign in as first.
export async function checkRichFleet(page: Page, { at = 'index.html', login = '', skip = new Set<string>() }: { at?: string; login?: string; skip?: Set<string> } = {}): Promise<void> {
  if (login) await dexLogin(page, login);
  await openHome(page, at);
  const got: string[] = [];
  for (const c of COUNTS) {
    if (skip.has(c.name)) {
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

  // Home draws them: what there is to do (the moving changes are Delivery's),
  // and never an empty fix list for a fleet with work.
  await openHome(page, at);
  const main = page.locator('main');
  await expect(main.locator('h1').first()).toBeVisible({ timeout: T });
  await expect(page.locator('#home-lead')).toContainText(/to do for /, { timeout: T });
  if (!skip.has('fix')) await expect(main).not.toContainText('Nothing to fix.');
}
