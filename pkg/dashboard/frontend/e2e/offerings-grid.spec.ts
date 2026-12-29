import { test, expect, type Page } from '@playwright/test';
import { loaded } from './page';

// Offerings uses the space (#600 M16 phase 13c, maintainer 2026-12-14): one dense grid of cards across every category,
// each led by its isometric model, at every width from 1280 up never scrolling sideways; and a catalog grown past one
// page (?scale=, examples/demo/source_scale.go) pages its cards instead of drawing them all.

const WIDTHS = [{ width: 1280, height: 800 }, { width: 1440, height: 900 }, { width: 1920, height: 1080 }];

async function open(page: Page, url: string) {
  await page.goto(url);
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await loaded(page);
  await expect(page.locator('.offcards > li, .gpcards > li').first()).toBeVisible();
}

const grid = (page: Page) => page.evaluate(() => {
  const cards = [...document.querySelectorAll<HTMLElement>('.offcards > li, .gpcards > li')];
  const top = cards[0]?.getBoundingClientRect().top;
  return {
    hscroll: document.documentElement.scrollWidth - document.documentElement.clientWidth,
    cards: cards.length,
    perRow: cards.filter((c) => c.getBoundingClientRect().top === top).length,
    // the card's first child is its model: a kind of its own or the neutral offering block, never an empty box
    noModel: cards.filter((c) => !c.firstElementChild?.matches('.ocard-fig') || !c.querySelector('.ocard-fig svg[data-model] [class]')).map((c) => c.querySelector('h3 a')?.textContent),
    headings: document.querySelectorAll('.off-grp').length,
  };
});

for (const tab of ['', '?tab=start']) for (const vp of WIDTHS) {
  test(`Offerings${tab} at ${vp.width}: one grid, every card led by its model, no sideways scroll`, async ({ page }) => {
    await page.setViewportSize(vp);
    await open(page, `/index.html?live=0#/offerings${tab}`);
    const g = await grid(page);
    expect(g.hscroll, 'the page never scrolls sideways').toBeLessThanOrEqual(0);
    expect(g.noModel, 'every card has a model or the neutral block').toEqual([]);
    expect(g.headings, 'no heading per category').toBe(0);
    if (!tab) expect(g.perRow, 'about four cards a row at 1440 and five or six at 1920').toBeGreaterThanOrEqual(vp.width >= 1920 ? 5 : 4);
  });
}

test('Offerings pages a catalog grown past 200 offerings', async ({ page }) => {
  test.setTimeout(120_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, '/index.html?live=0&scale=offerings:300#/offerings');
  const g = await grid(page);
  expect(g.cards, 'one page of cards, never every offering at once').toBeLessThanOrEqual(100);
  expect(g.noModel).toEqual([]);
  expect(g.hscroll).toBeLessThanOrEqual(0);
  // the cards are the offerings you can request (13e): the scale offerings declare nothing to request, so they fold under
  // Not available to you, counted whole
  await expect(page.locator('[data-not-available] > summary'), 'every offering you cannot request is counted').toHaveText(/^Not available to you: (3\d\d|[1-9],\d{3}) offerings \(/);
  // a tab is a word, never a count (one figure, one place, W1 batch 2 876715e865): how many you can request is the
  // section's own figure, never repeated on its tab
  await expect(page.locator('.tabs a').first(), 'the tab counts nothing').not.toHaveText(/\d/);
});
