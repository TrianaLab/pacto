import { test, expect, type Page } from '@playwright/test';

// A contract history of a thousand revisions (#600 P21) on the WASM demo's generated
// fleet of 3000 (?fleet=3000, internal/fleetgen seed 1): payments-00052 is the service
// HistoryDeep gives 1000 revisions. One boot serves every check: the strip draws within
// its budget after its read, brushing narrows the steps, a digest prefix and the last
// breaking anchor land, production against latest names the revisions that made each
// change, the keyboard picks A and B, a card opens its revision and the page never
// holds more than one page of steps. The strip's time is asserted where the spec runs
// alone (the scale leg) and logged elsewhere.
test.describe.configure({ mode: 'serial' });

const SERVICE = 'payments-00052';
const ASSERT = !!process.env.PACTO_LAYOUT_FULL || process.env.PW_LEG === 'scale';
type W = Window & { __pactoReady?: Promise<void> };

async function openDeep(page: Page): Promise<string> {
  await page.goto('/?fleet=3000#/');
  await page.evaluate(() => (window as W).__pactoReady);
  const key = await page.evaluate(async (s) => (await (await fetch(`/api/fleet/history?service=${s}`)).json()).anchors.latest.key as string, SERVICE);
  await page.goto(`/?fleet=3000#/fleet/revisions/${encodeURIComponent(key)}`);
  return key;
}

test('a thousand revisions read, narrow, jump and compare', async ({ page }) => {
  test.setTimeout(600_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  await openDeep(page);
  const h = page.getByTestId('contract-history');
  const steps = h.getByTestId('history-step');
  const matching = h.getByTestId('history-matching');

  await test.step('the strip draws the whole history within its budget after its read', async () => {
    await expect(h.getByTestId('history-strip-draw')).toHaveAttribute('aria-label', /^1,000 revisions from /, { timeout: 120_000 });
    await expect(matching).toHaveText('1,000 of 1,000 revisions');
    const ms = await page.waitForFunction(() => performance.getEntriesByName('history:strip', 'measure')[0]?.duration ?? null).then((v) => v.jsonValue() as Promise<number>);
    console.log(`history strip: ${Math.round(ms)} ms after its read`);
    if (ASSERT) expect(ms, 'the strip renders within 100 ms after its read').toBeLessThan(100);
  });

  await test.step('brushing the strip narrows the steps to that span', async () => {
    await h.locator('.hs-plot').scrollIntoViewIfNeeded();
    const box = (await h.locator('.hs-plot').boundingBox())!;
    await page.mouse.move(box.x + box.width * 0.6, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.7, box.y + box.height / 2, { steps: 4 });
    await page.mouse.up();
    await expect(page).toHaveURL(/hsince=/);
    await expect(matching).not.toHaveText('1,000 of 1,000 revisions');
    const n = Number((await matching.textContent())!.split(' of ')[0].replace(/,/g, ''));
    expect(n).toBeGreaterThan(0);
    expect(n).toBeLessThan(1000);
    await h.getByTestId('history-window-clear').click();
    await expect(matching).toHaveText('1,000 of 1,000 revisions');
  });

  await test.step('a group opens with at most one page of steps in the page', async () => {
    await h.getByRole('button', { name: /^Expand/ }).nth(1).click();
    await expect(steps.first()).toBeVisible();
    expect(await steps.count()).toBeLessThanOrEqual(60);
    expect(await page.locator('[data-testid="history-step"]').count(), 'one page of steps in the DOM').toBeLessThanOrEqual(60);
  });

  await test.step('a digest prefix jumps to its revision', async () => {
    const digest = (await steps.locator('.hst-dig').last().textContent())!.trim();
    expect(digest.length).toBeGreaterThanOrEqual(7);
    await h.getByRole('button', { name: /^Collapse/ }).click();
    await h.getByTestId('history-jump-input').fill(digest);
    await h.getByTestId('history-jump-input').press('Enter');
    await expect(h.locator('[data-jumped] .hst-dig')).toHaveText(digest);
  });

  await test.step('the last breaking anchor lands on a breaking revision', async () => {
    await h.getByTestId('history-anchor-last-breaking').click();
    await expect(h.locator('[data-jumped]')).toHaveAttribute('data-class', 'breaking');
  });

  await test.step('production against latest, and any two, name the revision that made each change', async () => {
    await h.getByTestId('history-prod-vs-latest').click();
    await expect(page).toHaveURL(/compare=running%3A|compare=running:/);
    const cv = page.getByTestId('compare-view');
    await expect(cv.getByTestId('compare-summary')).toBeVisible({ timeout: 60_000 });
    // Every environment of the generated fleet runs the latest revision, so production
    // against latest is no change; the first revision against latest names the rest.
    await h.getByTestId('history-compare-a').fill('first');
    await h.getByTestId('history-compare-b').fill('latest');
    await h.getByRole('button', { name: 'Compare', exact: true }).click();
    await expect(page).toHaveURL(/compare=first\.\.latest/);
    await expect(cv.getByTestId('compare-change').first()).toBeVisible({ timeout: 60_000 });
    await expect(cv.getByTestId('compare-introduced').first()).toBeVisible();
    await cv.getByTestId('compare-close').click();
    await expect(cv).toHaveCount(0);
  });

  await test.step('the keyboard picks A and B', async () => {
    await h.getByRole('button', { name: /^Expand 7\.9/ }).click();
    const first = steps.first().locator('.hst-card');
    await first.focus();
    await page.keyboard.press('Shift+ArrowRight');
    await expect(page).toHaveURL(/compare=[^&]+\.\.[^&]+/);
    await expect(page.getByTestId('compare-view')).toBeVisible();
  });

  await test.step('a step card opens its revision', async () => {
    const card = steps.nth(1).locator('.hst-card');
    const href = (await card.getAttribute('href'))!;
    await card.click();
    await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
  });
});
