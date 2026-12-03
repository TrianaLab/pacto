import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// Calm live updates (#600 Decision 12) against the built WASM demo. The demo answers
// every API call in the tab through window.__pactoServe, so a new fleet snapshot is
// simulated there: the overview's snapshotId changes when window.__snap is set.
const T = 20_000;

function fakeSnapshots() {
  type Res = { status: number; body: string; contentType?: string };
  type Serve = (method: string, path: string, body: string | null, headers?: Record<string, string>) => Promise<Res>;
  const w = window as unknown as { __snap?: string; __advanced?: boolean };
  let real: Serve | undefined;
  // One held promotion in the inbox; window.__advanced moves it on to the next digest,
  // as a promotion advancing does while the reader has the inbox open.
  const held = () => ({ namespace: 'prod', name: 'payments-live-1', stage: 'payments-prod', type: 'delivery.pacto.trianalab.io/promote',
    from: 'sha256:' + '1'.repeat(64), to: 'sha256:' + (w.__advanced ? '3' : '2').repeat(64), phase: 'Held', decision: 'approve',
    question: 'payments removes a field checkout reads. Ship it?', owners: ['team-checkout'], consumers: ['checkout'] });
  const wrapped: Serve = async (method, path, body, headers) => {
    const res = await (real as Serve)(method, path, body, headers);
    if (method === 'GET' && path.split('?')[0] === '/api/delivery/inbox' && res.status === 200) {
      const data = JSON.parse(res.body);
      return { ...res, body: JSON.stringify({ ...data, held: [held()], heldShared: 0, heldPage: undefined }) };
    }
    if (!w.__snap || method !== 'GET' || path.split('?')[0] !== '/api/fleet/overview') return res;
    const data = JSON.parse(res.body);
    data.meta.snapshotId = w.__snap;
    return { ...res, body: JSON.stringify(data) };
  };
  Object.defineProperty(window, '__pactoServe', { configurable: true, get() { return real ? wrapped : undefined; }, set(v: Serve) { real = v; } });
}

/** A new snapshot lands: the overview answers another snapshot id and the app polls now. */
async function land(page: Page, id: string) {
  await page.evaluate((s) => {
    (window as unknown as { __snap: string }).__snap = s;
    window.dispatchEvent(new Event('pacto:refresh'));
  }, id);
}

test.describe('live updates queue where you read', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(fakeSnapshots);
    await appReady(page, '/#/');
    await expect(page.locator('[data-live] button').first()).toBeVisible({ timeout: T });
  });

  test('an update waits behind the bar while focus is in a live region, and focus stays', async ({ page }) => {
    const inside = page.locator('[data-live] button').first();
    await inside.focus();
    await page.evaluate(() => { (document.activeElement as HTMLElement).dataset.wasFocused = '1'; });
    // The first snapshot id the app saw may still be on its way: land until one is new to it.
    const bar = page.getByTestId('update-bar');
    let n = 0;
    await expect(async () => {
      await land(page, `snap-${++n}`);
      await expect(bar).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: T });
    await expect(bar).toContainText('waiting where you are reading');
    expect(await page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset.wasFocused)).toBe('1');
    const waiting = Number((await bar.textContent())?.match(/(\d+) updates? waiting/)?.[1]);
    await land(page, `snap-${++n}`);
    await expect(bar).toContainText(`${waiting + 1} updates waiting`, { timeout: T });
    await expect(page.getByTestId('live-announce')).toContainText('waiting');

    await bar.getByRole('button', { name: 'Apply' }).click();
    await expect(bar).toHaveCount(0);
    // Focus goes back where the reader was, never to the page body.
    expect(await page.evaluate(() => document.activeElement === document.body)).toBe(false);
  });

  test('an update lands in place when the reader is elsewhere', async ({ page }) => {
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    await page.mouse.move(2, 2);
    await land(page, 'snap-c');
    await page.waitForTimeout(500);
    await expect(page.getByTestId('update-bar')).toHaveCount(0);
  });
});

test.describe('a card that changes while it is open says so', () => {
  test('a promotion advancing marks the open inbox card Changed since you opened it', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(fakeSnapshots);
    await appReady(page, '/#/delivery/inbox');
    const card = page.getByTestId('inbox-held').locator('li', { has: page.locator('a[href="#/delivery/changes/prod/payments-live-1"]') });
    await expect(card).toBeVisible({ timeout: T });
    await expect(card.getByTestId('changed-since-open')).toHaveCount(0);
    // The reader reads elsewhere, so the next poll lands in place.
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    await page.mouse.move(2, 2);
    await page.evaluate(() => {
      (window as unknown as { __advanced: boolean }).__advanced = true;
      window.dispatchEvent(new Event('pacto:refresh'));
    });
    await expect(card.getByTestId('changed-since-open')).toHaveText('Changed since you opened it', { timeout: T });
  });
});
