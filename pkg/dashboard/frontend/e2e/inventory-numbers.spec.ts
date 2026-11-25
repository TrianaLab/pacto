import { test, expect, type Page } from '@playwright/test';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { DOC_ORIGIN } from './ports';

/**
 * The before (and, in P37, after) numbers of the dashboard redesign (#600): walks every
 * route of views.yaml that has a demo URL at 1440x900, counts the sidebar items, the
 * route views and the top-level blocks of each page and the ones above the fold, and
 * writes them to test-results/inventory-numbers.json. The phase copies them into
 * views.yaml under numbers. Nothing is gated here: the spec asserts only that it ran.
 */

interface RouteEntry { id: string; kind: string; view?: string; url?: string; host?: string }

const VIEWS = load(readFileSync(join(process.cwd(), 'views.yaml'), 'utf8')) as { entries: RouteEntry[] };

// The pages the redesign reports above-the-fold numbers for, by route entry.
const REPORTED: Record<string, string> = {
  'route.fleet-overview': 'overview',
  'route.fleet-services': 'services',
  'route.entity.service': 'service',
  'route.entity.revision': 'revision',
  'route.fleet-owners': 'owners',
  'route.entity.owner': 'owner',
  'route.changes': 'changes',
  'route.delivery-inbox': 'delivery-inbox',
  'route.metrics': 'metrics',
};

let bootSeq = 0;

/** boot opens `hash` as a fresh document (a fragment-only goto keeps the old DOM). */
async function boot(page: Page, hash: string, origin = '') {
  await page.goto(`${origin}/index.html?boot=${++bootSeq}${hash}`);
  await page.waitForFunction(() => !document.body.textContent?.includes('Loading Pacto'), null, { timeout: 60_000 });
  await expect(page.locator('main h1')).toBeVisible({ timeout: 30_000 });
  // Lists and figures arrive after the heading; let the requests land.
  await page.waitForLoadState('networkidle');
}

/** keys are the demo's entity keys the route URLs name, discovered from the API. */
async function keys(page: Page): Promise<Record<string, string>> {
  await boot(page, '#/fleet');
  return page.evaluate(async () => {
    const first = async (kind: string) => {
      const r = await (await fetch(`/api/fleet/entities?kinds=${kind}&limit=1`)).json();
      return (r.entities || [])[0]?.key || '';
    };
    const out: Record<string, string> = { service: 'payments-service' };
    for (const k of ['revision', 'target', 'owner', 'source', 'domain', 'offering', 'external']) out[k] = await first(k);
    // Two revisions of the service, so Change analysis opens on an answer.
    const revs = await (await fetch('/api/fleet/entities?kinds=revision&service=payments-service&limit=2')).json();
    [out.newRevision, out.oldRevision] = (revs.entities || []).map((e: { key: string }) => e.key);
    return out;
  });
}

/**
 * blocks counts the blocks of main a reader scans (a section, fold or figure holding no
 * other one, so a wrapper around a whole page counts as what it holds) and the ones whose
 * top is in the viewport.
 */
async function count(page: Page): Promise<{ blocks: number; aboveFold: number }> {
  return page.evaluate(() => {
    const SEL = 'section, details, figure, [data-fig]';
    const main = document.querySelector('main');
    const all = Array.from(main?.querySelectorAll(SEL) ?? []).filter((el) => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0 && el.querySelector(SEL) === null;
    });
    return { blocks: all.length, aboveFold: all.filter((el) => el.getBoundingClientRect().top < window.innerHeight).length };
  });
}

/** blocks samples count until it holds still: some answers render after the requests land. */
async function blocks(page: Page): Promise<{ blocks: number; aboveFold: number }> {
  let last = await count(page);
  for (let held = 0, i = 0; held < 3 && i < 40; i++) {
    await page.waitForTimeout(500); // the sampling interval, not a guess at an end
    const now = await count(page);
    held = now.blocks === last.blocks ? held + 1 : 0;
    last = now;
  }
  return last;
}

test('records the inventory numbers of every route', async ({ page }) => {
  test.setTimeout(900_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  const k = await keys(page);
  // Delivery shows in the sidebar only once the capabilities probe confirms it.
  await expect(page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Delivery' })).toBeVisible();
  const navItems = await page.getByRole('navigation', { name: 'Primary' }).getByRole('link').count();

  // The offline export names the one service it was built from.
  await boot(page, '#/services', DOC_ORIGIN);
  k.exportService = await page.evaluate(() => (globalThis as { __PACTO_STATIC__?: { service?: string } }).__PACTO_STATIC__?.service || '');

  const routes: Record<string, { url: string; blocks?: number; aboveFold?: number; skipped?: string }> = {};
  for (const e of VIEWS.entries.filter((x) => x.kind === 'route' && x.url)) {
    const url = e.url!.replace(/\{(\w+)\}/g, (_, n: string) => encodeURIComponent(k[n] ?? ''));
    if ([...e.url!.matchAll(/\{(\w+)\}/g)].some((m) => !k[m[1]])) {
      routes[e.id] = { url, skipped: 'the demo has no entity for its key' };
      continue;
    }
    await boot(page, url, e.host === 'doc' ? DOC_ORIGIN : '');
    routes[e.id] = { url, ...(await blocks(page)) };
  }

  const pages: Record<string, { blocks?: number; aboveFold?: number }> = {};
  for (const [id, name] of Object.entries(REPORTED)) pages[name] = { blocks: routes[id]?.blocks, aboveFold: routes[id]?.aboveFold };
  const views = new Set(VIEWS.entries.filter((x) => x.kind === 'route' && x.view && !('added' in x)).map((x) => x.view)).size;
  const out = { measured: new Date().toISOString().slice(0, 10), viewport: '1440x900', navItems, views, pages, routes };
  mkdirSync('test-results', { recursive: true });
  writeFileSync(join('test-results', 'inventory-numbers.json'), JSON.stringify(out, null, 2));
  expect(Object.keys(routes).length).toBeGreaterThan(0);
});
