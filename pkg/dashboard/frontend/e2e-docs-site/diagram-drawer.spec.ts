import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { audit } from './audit';

// Diagram-first pages (docs/javascripts/pacto-diagram.js): every box and arrow
// with details opens a drawer, by pointer and by keyboard, and nothing the
// drawer holds is lost to a reader without JavaScript. Diagrams are drawn at
// build time, so they paint with the text and no page loads a diagram runtime.

/** Pages of the built site, from its own sitemap. */
let sitemap: Promise<string[]> | undefined;
function sitePages(request: APIRequestContext) {
  sitemap ??= (async () => {
    const xml = await (await request.get('sitemap.xml')).text();
    return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map(m => new URL(m[1]).pathname);
  })();
  return sitemap;
}

async function pagesWith(request: APIRequestContext, marker: string) {
  const found: string[] = [];
  for (const path of await sitePages(request)) {
    if ((await (await request.get(path)).text()).includes(marker)) found.push(path);
  }
  return found;
}

const interactivePages = (request: APIRequestContext) => pagesWith(request, '<div class="pd-details">');
const diagramPages = (request: APIRequestContext) => pagesWith(request, '<figure class="pd-card">');

/** Every box and arrow the reader can open, in tab order. */
const openable = (page: Page) => page.locator('.pd-card svg.pd-svg:visible .pd-item');

async function cardBoxes(page: Page) {
  return page.locator('.pd-card').evaluateAll(cards =>
    cards.map(c => {
      const r = c.getBoundingClientRect();
      return [Math.round(r.x), Math.round(r.y + scrollY), Math.round(r.width), Math.round(r.height)];
    }),
  );
}

/** Clicks where a reader would: a box anywhere on it, an arrow on its own line. */
async function clickItem(page: Page, item: Locator) {
  // Centred, so a long arrow's midpoint never sits under the sticky header.
  await item.evaluate(el => el.scrollIntoView({ block: 'center', inline: 'nearest' }));
  const [x, y] = await item.evaluate(el => {
    if (el instanceof SVGPathElement) {
      const p = el.getPointAtLength(el.getTotalLength() / 2);
      const m = el.getScreenCTM()!;
      return [p.x * m.a + p.y * m.c + m.e, p.x * m.b + p.y * m.d + m.f];
    }
    const r = el.getBoundingClientRect();
    return [r.x + r.width / 2, r.y + r.height / 2];
  });
  await page.mouse.click(x, y);
}

async function expectOpen(page: Page, key: string) {
  const drawer = page.locator('.pd-drawer');
  await expect(drawer).toHaveClass(/is-open/);
  await expect(drawer).toHaveAttribute('role', 'dialog');
  await expect(drawer.locator('#pd-title')).not.toHaveText('');
  await expect(drawer).toHaveAccessibleName(/\S/);
  // The page's own location: page.url() follows a pushState only once its event arrives.
  await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash.slice(1)))).toBe(key);
}

async function expectClosedWithFocusOn(page: Page, item: Locator) {
  await expect(page.locator('.pd-drawer')).not.toHaveClass(/is-open/);
  expect(await item.evaluate(el => el === document.activeElement)).toBe(true);
}

for (const width of [1440, 390]) {
  for (const colorScheme of ['light', 'dark'] as const) {
    test(`every box and arrow opens its details at ${width}px in ${colorScheme} mode`, async ({ page, request }) => {
      test.setTimeout(600_000);
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
      const pages = await interactivePages(request);
      expect(pages.length, 'the site has diagram-first pages').toBeGreaterThan(0);

      for (const path of pages) {
        await page.goto(path);
        const items = openable(page);
        const count = await items.count();
        expect(count, `${path} has boxes with details`).toBeGreaterThan(0);
        const before = await cardBoxes(page);

        for (let i = 0; i < count; i++) {
          const item = items.nth(i);
          const key = (await item.getAttribute('data-key'))!;
          const where = `${path} ${key}`;

          // Pointer: open, then Escape closes and focus returns to the item.
          await clickItem(page, item);
          await expectOpen(page, key);
          expect(await cardBoxes(page), `${where}: opening the drawer moved the page`).toEqual(before);
          await page.keyboard.press('Escape');
          await expectClosedWithFocusOn(page, item);

          // Keyboard: Enter on the focused item opens it, Escape closes it.
          await item.focus();
          await page.keyboard.press('Enter');
          await expectOpen(page, key);
          await page.keyboard.press('Escape');
          await expectClosedWithFocusOn(page, item);
        }

        // The hash links a box: loading it opens the drawer, and Back closes a
        // drawer the reader opened.
        const first = (await items.first().getAttribute('data-key'))!;
        await page.goto(`${path}#${encodeURIComponent(first)}`);
        await expectOpen(page, first);
        await page.goto(path);
        await clickItem(page, openable(page).first());
        await expectOpen(page, first);
        await page.goBack();
        await expect(page.locator('.pd-drawer')).not.toHaveClass(/is-open/);
        await expect.poll(() => page.evaluate(() => location.pathname + location.hash)).toBe(path);
      }
    });
  }
}

test('closing a drawer takes back the history entry opening it added', async ({ page }) => {
  // The home page has a diagram of its own; Back from this page goes to it.
  const path = 'how-pacto-works/';
  for (const how of ['Escape', 'close button'] as const) {
    await page.goto('./');
    const home = page.url();
    await page.goto(path);
    const item = openable(page).first();
    await clickItem(page, item);
    await expect(page.locator('.pd-drawer')).toHaveClass(/is-open/);
    if (how === 'Escape') await page.keyboard.press('Escape');
    else await page.locator('.pd-drawer .pd-close').click();
    await expect.poll(() => page.evaluate(() => location.hash), how).toBe('');
    // The step back stays on the page: no reload takes the focus from the box
    // the reader opened.
    await page.waitForTimeout(1000);
    await expectClosedWithFocusOn(page, item);
    // Back now leaves the page: no closed drawer is left in the history.
    await page.goBack();
    await expect.poll(() => page.url(), how).toBe(home);
  }
});

test('only a drawer\'s list of onward links gets the onward-link look', async ({ page }) => {
  // The registry box ends with two links; the known-limits box ends with facts.
  await page.goto('how-pacto-works/#registry');
  await expect(page.locator('.pd-drawer')).toHaveClass(/is-open/);
  await expect(page.locator('.pd-drawer .pd-body > ul:last-child')).toHaveClass(/pd-next/);
  await page.goto('investigate-a-problem/#limits');
  await expect(page.locator('.pd-drawer')).toHaveClass(/is-open/);
  await expect(page.locator('.pd-drawer .pd-body > ul:last-child')).not.toHaveClass(/pd-next/);
});

test('the page stays accessible with a drawer open', async ({ page, request }) => {
  // Every narrative page is diagram-first, so axe runs twice on each of them.
  test.setTimeout(600_000);
  for (const path of await interactivePages(request)) {
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
      await page.goto(path);
      await clickItem(page, openable(page).first());
      await expect(page.locator('.pd-drawer')).toHaveClass(/is-open/);
      await audit(page, `axe (${colorScheme}, drawer open) ${path}`);
    }
  }
});

test.describe('without JavaScript', () => {
  test.use({ javaScriptEnabled: false });

  test('every details section reads as text under its diagram', async ({ page, request }) => {
    for (const path of await interactivePages(request)) {
      await page.goto(path);
      await expect(page.locator('.pd-card svg.pd-svg:visible').first()).toBeVisible();
      // The drawing replaces its source: no Mermaid text reaches the reader.
      await expect(page.locator('pre.pd-mermaid')).toHaveCount(0);
      await expect(page.getByText(/^\s*(flowchart|graph) (LR|TB|RL|BT)\b/)).toHaveCount(0);
      const sections = page.locator('.pd-details section');
      expect(await sections.count(), path).toBeGreaterThan(0);
      for (const section of await sections.all()) await expect(section).toBeVisible();
    }
  });
});

for (const width of [1440, 390]) {
  test(`every diagram shows within 300 ms of DOMContentLoaded at ${width}px, with no diagram runtime`, async ({ page, request }) => {
    test.setTimeout(300_000);
    await page.setViewportSize({ width, height: 900 });
    const runtime: string[] = [];
    page.on('request', r => { if (/mermaid/i.test(r.url())) runtime.push(r.url()); });
    // Watch from the first byte: the time the first diagram has a box, against
    // the time DOMContentLoaded fired.
    await page.addInitScript(() => {
      const w = window as unknown as { __dcl?: number; __shown?: number };
      document.addEventListener('DOMContentLoaded', () => { w.__dcl = performance.now(); });
      const tick = () => {
        const box = [...document.querySelectorAll('.pd-card svg.pd-svg')].find(s => s.getBoundingClientRect().width > 0);
        if (box) w.__shown = performance.now();
        else requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    });
    const slow: string[] = [];
    for (const path of await diagramPages(request)) {
      await page.goto(path);
      const t = await page.waitForFunction(() => {
        const w = window as unknown as { __dcl?: number; __shown?: number };
        return w.__dcl !== undefined && w.__shown !== undefined ? w.__shown - w.__dcl : null;
      });
      const late = (await t.jsonValue()) as number;
      if (late > 300) slow.push(`${path}: ${late.toFixed(0)} ms after DOMContentLoaded`);
    }
    expect(slow).toEqual([]);
    expect(runtime, 'no page requests a diagram runtime').toEqual([]);
  });
}
