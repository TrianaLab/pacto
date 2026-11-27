import { test, expect, type Page } from '@playwright/test';
import { installScaleFixture } from './layoutGate';

/**
 * Domains (#600 P25) in the WASM demo: the Domains list folded into Home grouped by
 * domain, where every domain is ranked and the links between domains carry their
 * problems; the domain page draws which domains it serves and relies on. Every primary
 * action changes the route.
 */
const T = 30_000;

/** overlaps lists the pairs of boxes among the elements sel matches that overlap. */
async function overlaps(page: Page, sel: string): Promise<string[]> {
  return page.evaluate((s) => {
    const els = [...document.querySelectorAll(s)].filter((e) => (e as HTMLElement).offsetParent);
    const rs = els.map((e) => e.getBoundingClientRect());
    const out: string[] = [];
    for (let i = 0; i < rs.length; i++) for (let j = i + 1; j < rs.length; j++) {
      const a = rs[i], b = rs[j];
      if (a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1) out.push(`${els[i].textContent} / ${els[j].textContent}`);
    }
    return out;
  }, sel);
}

test.describe('WASM demo — domains on Home and the domain page', () => {
  test('the old Domains list lands on Home grouped by domain, and a ranked domain opens its page', async ({ page }) => {
    await page.goto('/#/fleet/domains');
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain$/, { timeout: T });
    const list = page.getByTestId('fleet-map-list');
    await expect(list.getByRole('heading', { name: 'Domains by attention' })).toBeVisible({ timeout: T });
    const first = list.locator(':scope > ol > li a').first();
    const href = (await first.getAttribute('href')) ?? '';
    expect(href).toMatch(/^#\/fleet\/domains\//);
    await first.click();
    await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`), { timeout: T });
    await expect(page.getByTestId('domain-relations')).toBeVisible({ timeout: T });
  });

  test('the domain page: its figure, its links and See each service change the route', async ({ page }) => {
    await page.goto('/#/fleet/domains/commerce');
    const fig = page.getByTestId('domain-relations');
    await expect(fig).toContainText('Which domains does commerce serve and rely on?', { timeout: T });
    const link = fig.locator('a.ff-l').first();
    if (await link.count()) {
      const href = (await link.getAttribute('href')) ?? '';
      await link.click();
      await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`), { timeout: T });
      await page.goBack();
    }
    await page.getByTestId('domain-services-link').click();
    await expect(page).toHaveURL(/#\/fleet\?groupBy=domain&showing=all&fold=services&businessDomain=commerce$/, { timeout: T });
    await expect(page.getByTestId('service-list-fold')).toHaveAttribute('open', '', { timeout: T });
  });

  test('at 59 domains the links under the map never overlap and every link label has a title', async ({ page }) => {
    await page.addInitScript(installScaleFixture);
    await page.addInitScript(() => { (window as unknown as { __domains59?: boolean }).__domains59 = true; });
    await page.goto('/#/fleet?groupBy=domain');
    const links = page.getByTestId('domain-links');
    await expect(links).toBeVisible({ timeout: T });
    const more = page.getByTestId('fleet-map-list-more');
    await expect(more.locator('summary')).toHaveText(/^\d+ more domains$/);
    const ranked = (await page.getByTestId('fleet-map-list').locator(':scope > ol > li').count()) + Number((await more.locator('summary').innerText()).split(' ')[0]);
    expect(ranked).toBeGreaterThanOrEqual(59);
    await expect(links.locator('.dl-chip')).not.toHaveCount(0);
    for (const sel of ['[data-testid="domain-links"] .dl-chip', '[data-testid="domain-links"] .dl-bars li']) expect(await overlaps(page, sel)).toEqual([]);
    const untitled = await links.locator('.dl-chip, .dl-name').evaluateAll((es) => es.filter((e) => !e.getAttribute('title')).length);
    expect(untitled).toBe(0);
    // A chip opens the calling domain's page.
    const chip = links.locator('a.dl-chip').first();
    const href = (await chip.getAttribute('href')) ?? '';
    await chip.click();
    await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`), { timeout: T });
  });
});
