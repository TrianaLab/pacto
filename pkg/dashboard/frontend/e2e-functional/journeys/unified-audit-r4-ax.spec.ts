// Unified audit round 4, lane ax: one regression journey per finding this lane fixed, each over the shared rule that fixes
// its class (W05 RC52, W20 RC15, W28 RC22, W29 RC42, W30 RC24, W38 RC34), walking the next step a person takes after it.
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-HOME', () => {
  test('[UC-CONNECT-SOURCE] edge: W05 Connect\'s Read as writes its own key, never the identity, and the person stays', async ({ page }) => {
    test.skip(LIVE, 'the identity switch and the demo people are the browser demo’s');
    await page.goto('?live=0#/build/path/sources/connect?kind=ci&step=2');
    await settled(page);
    const read = view(page).locator('select[data-f="auth"]');
    if (await read.count()) {
      await read.selectOption('static');
      await expect(page).toHaveURL(/auth=static/);
      await expect(page).not.toHaveURL(/[?&]as=/);
      // the next step: reload the address it wrote, the tab acts as the same person
      await page.reload();
      await settled(page);
    }
    expect(await page.evaluate(() => (window as unknown as { __pactoAs?: string }).__pactoAs)).toBe('alice');
    await expect(page.locator('#user-btn')).not.toContainText('pay-agent');
  });

  test('[UC-METRICS] edge: W05 a value a page does not take is said, with a way to drop it', async ({ page }) => {
    await open(page, '#/metrics/runs?metric=bogus');
    const note = view(page).locator('[data-refused-param="metric"]');
    await expect(note, 'the page says it does not know metric bogus').toContainText('bogus', { timeout: 15_000 });
    await note.locator('a').click();
    await expect(page).not.toHaveURL(/metric=/);
  });

  test('[UC-ADD-CLUSTER] edge: W05 a name that arrives by address replaces the one typed', async ({ page }) => {
    await open(page, '#/build/path/clusters/add');
    const nm = view(page).locator('input[data-f="nm"]');
    await expect(nm).toBeVisible({ timeout: 15_000 });
    await nm.fill('typed-name');
    await page.evaluate(() => { location.hash = '#/build/path/clusters/add?nm=from-address'; });
    await expect(nm).toHaveValue('from-address', { timeout: 10_000 });
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] edge: W20 the map\'s find box and the palette find the team by its kind word', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('payments team');
    await expect(page.locator('#sres [role=option]').first()).toContainText(/payments/, { timeout: 15_000 });
    await page.keyboard.press('Escape');
    const q = page.locator('#q');
    if (await q.count()) {
      await q.fill('zzz-no-such-thing');
      // the one no-match state offers the next step: a search of everything
      await expect(page.locator('[data-nomatch-everywhere]')).toBeVisible({ timeout: 15_000 });
      await page.locator('[data-nomatch-everywhere]').click();
      await expect(page.locator('#sq')).toHaveValue('zzz-no-such-thing');
    }
  });
});

test.describe('UC-SEARCH not found', () => {
  for (const [addr, title] of [['#/teams/nope-team', 'Team not found'], ['#/services/payments-service/data/nope', 'Database not found'], ['#/offerings/requests/nope.nope', 'Request not found']] as const) {
    test(`[UC-SEARCH] edge: W30 ${addr} is the one not-found with search and a way back`, async ({ page }) => {
      await open(page, addr);
      await expect(view(page).locator('h1')).toHaveText(title, { timeout: 15_000 });
      const back = view(page).locator('[data-notfound] a');
      await expect(back).toHaveAttribute('href', /^#\//);
      await expect(view(page).locator('[data-notfound] [data-empty-act]')).toHaveText('Search for it');
      await back.click();
      await expect(view(page).locator('h1')).not.toHaveText(title);
    });
  }
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] edge: W28 W29 W38 Settings reads the scan age in units and the reader view by its own key', async ({ page }) => {
    await open(page, '#/settings?view=reader');
    await expect(view(page).locator('[data-view-only]')).toBeVisible({ timeout: 15_000 });
    const text = (await view(page).textContent()) ?? '';
    expect(text).not.toMatch(/\b168h\b|maxScanAge|break-?glass/i);
  });
});
