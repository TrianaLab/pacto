import { test, expect, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { appReady } from './ready';

/**
 * The dashboard side of the mockup parity gate (#600 P37-0). e2e/parity-map.yaml (the
 * mirror of the map parity-mock.mjs proves against the approved mockup) names, per route,
 * the landmarks the page draws as [data-landmark] ids in main: exactly that set, in that
 * order, each as many times as the map says, above the fold at 1440x900 or not, the
 * side-by-side relations and the action buttons. A route that differs fails unless a
 * dated waiver of e2e/parity-waivers.yaml lists it; a listed route that matches fails
 * too, so the waiver list only shrinks. The sidebar is checked once.
 */

interface Landmark { id: string; aboveFold: boolean; count?: number }
interface MapRoute { id: string; dashboard: string; landmarks: Landmark[]; relations?: string[]; actions?: string[] }
interface Waiver { id: string; owner: string; expires: string; routes: string[] }

const read = (f: string) => load(readFileSync(join(process.cwd(), 'e2e', f), 'utf8'));
const MAP = read('parity-map.yaml') as { viewport: { width: number; height: number }; sidebar: string[]; routes: MapRoute[] };
const WAIVERS = (read('parity-waivers.yaml') as { waivers: Waiver[] }).waivers;
const today = new Date().toISOString().slice(0, 10);
const T = 30_000;

/** Every difference between the page and its map entry, in words; empty = parity. */
async function differences(page: Page, r: MapRoute): Promise<string[]> {
  const main = page.locator('main');
  const marks = await main.evaluate((m) => [...m.querySelectorAll<HTMLElement>('[data-landmark]')]
    .filter((e) => { const b = e.getBoundingClientRect(); return b.width > 0 && b.height > 0 && getComputedStyle(e).visibility !== 'hidden'; })
    .map((e) => { const b = e.getBoundingClientRect(); return { id: e.dataset.landmark!, top: b.top + scrollY, left: b.left }; }));
  const out: string[] = [];
  const seen = [...new Set(marks.map((m) => m.id))];
  const want = r.landmarks.map((l) => l.id);
  if (seen.join('|') !== want.join('|')) out.push(`landmarks ${seen.join(', ') || 'none'}; the map wants ${want.join(', ')}`);
  const H = page.viewportSize()!.height;
  for (const l of r.landmarks) {
    const hits = marks.filter((m) => m.id === l.id);
    if (!hits.length) continue;
    if (hits.length !== (l.count ?? 1)) out.push(`${l.id}: ${hits.length} on the page, the map wants ${l.count ?? 1}`);
    if ((hits[0].top < H) !== l.aboveFold) out.push(`${l.id}: ${l.aboveFold ? 'below' : 'above'} the fold (top ${Math.round(hits[0].top)})`);
  }
  for (const rel of r.relations ?? []) {
    const [a, , z] = rel.split(' ');
    const A = marks.find((m) => m.id === a), Z = marks.find((m) => m.id === z);
    if (!A || !Z || Math.abs(A.top - Z.top) >= 30 || Z.left - A.left <= 150) out.push(`relation "${rel}" does not hold`);
  }
  for (const a of r.actions ?? []) {
    const name = a.endsWith('…') ? new RegExp(`^${a.slice(0, -1).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`) : a;
    if (!(await main.getByRole('button', { name, exact: typeof name === 'string' }).filter({ visible: true }).count())) out.push(`no "${a}" button`);
  }
  return out;
}

test.describe('mockup parity', () => {
  test.use({ viewport: MAP.viewport });

  test('the sidebar lists the mockup links in order, Settings last', async ({ page }) => {
    await appReady(page, '/#/fleet');
    const links = page.getByRole('navigation', { name: 'Primary' }).first().getByRole('link');
    await expect(links).toHaveCount(MAP.sidebar.length, { timeout: T });
    // A badge adds ", <count>" to an accessible name; the label is what comes before it.
    const names = (await links.evaluateAll((as) => as.map((a) => a.getAttribute('aria-label') || a.textContent || '')))
      .map((n) => n.replace(/\s+/g, ' ').trim().split(' , ')[0].replace(/\s*\d[\d.,K]*\+?$/, ''));
    expect(names).toEqual(MAP.sidebar);
  });

  for (const r of MAP.routes) {
    test(`${r.id} matches the mockup`, async ({ page }) => {
      await appReady(page, `/${r.dashboard}`);
      await expect(page.locator('main h1').first()).toBeVisible({ timeout: T });
      // A page that streams its blocks in: read it once the landmarks stop changing.
      let prev = '';
      await expect.poll(async () => {
        const now = (await page.locator('main [data-landmark]').evaluateAll((es) => es.map((e) => (e as HTMLElement).dataset.landmark))).join('|');
        const same = now === prev; prev = now; return same;
      }, { timeout: T, intervals: [500] }).toBe(true);
      const diff = await differences(page, r);
      const waived = WAIVERS.filter((w) => w.routes.includes(r.id) && w.expires >= today);
      if (waived.length) {
        expect(diff, `${r.id} matches the mockup now: delete it from waiver ${waived.map((w) => w.id).join(', ')}`).not.toEqual([]);
        test.info().annotations.push({ type: 'waived', description: `${waived.map((w) => `${w.id} (${w.owner}, until ${w.expires})`).join('; ')}: ${diff.join('; ')}` });
      } else {
        expect(diff, `${r.id} differs from the mockup and no unexpired waiver lists it`).toEqual([]);
      }
    });
  }
});
