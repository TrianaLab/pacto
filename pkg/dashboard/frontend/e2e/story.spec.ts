import { test, expect, type Page } from '@playwright/test';

// The demo story (#640) on the built WASM demo, desktop: one story in three acts over the
// real dashboard. Each frame asks for one action, the story detects it and then settles
// (frame 1) or holds until Next; Skip performs the same action. Times are the engine's
// clock, so they match hh:mm and are never pinned; frame 3's refusal code arrives in P7.

const T = 30_000;
const HHMM = /\d{2}:\d{2}/;
const FRAMES = ['open', 'proposal', 'callers', 'refused', 'why', 'published', 'request', 'approve', 'explore'];

const frameOf = (page: Page) => new URL(page.url()).searchParams.get('frame');
const coach = (page: Page) => page.getByTestId('story-coach');
const next = (page: Page) => coach(page).getByRole('button', { name: 'Next' });

async function start(page: Page, short = false) {
  await page.goto('/');
  await page.getByTestId(short ? 'story-short' : 'story-start').click({ timeout: T });
  await expect.poll(() => frameOf(page), { timeout: T }).toBe('proposal');
}

async function at(page: Page, id: string) {
  await expect.poll(() => frameOf(page), { timeout: T }).toBe(id);
}

/** Holds: the detection is confirmed, then Next moves on. */
async function held(page: Page, id: string, then: string) {
  await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
  await expect.poll(() => frameOf(page)).toBe(id);
  await next(page).click();
  await at(page, then);
}

/** Skip performs the frame's action; a holding frame then waits for Next. */
async function skip(page: Page) {
  const id = frameOf(page)!;
  await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
  if (id === 'proposal') return; // settles on its own
  await expect(next(page)).toBeVisible({ timeout: T });
  await next(page).click();
}

async function approve(page: Page) {
  await page.getByTestId('decide-approve').click({ timeout: T });
  await page.getByTestId('confirm-go').click({ timeout: T });
}

test.describe('the demo story', () => {
  test.beforeEach(async ({ page }) => { await page.setViewportSize({ width: 1440, height: 900 }); });

  test('walks frames 0 to 8 by performing each action', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page);
    // 1: select the removed operation; it detects without a confirm and settles.
    const row = page.getByTestId('contract-operation').filter({ has: page.getByTestId('operation-removed') });
    await expect(row.getByTestId('operation-removed')).toHaveText('removed in 5.0.0', { timeout: T });
    await row.locator('a.rt-path').click();
    await at(page, 'callers');
    // 2: a caller in the drawing.
    await page.getByTestId('service-neighbourhood').getByRole('link', { name: 'checkout-api' }).click({ timeout: T });
    await held(page, 'callers', 'refused');
    // 3: open the proposal from its line on payments-api.
    await expect(page.getByTestId('audit-card').getByTestId('audit-card-row').filter({ hasText: 'published' })).toHaveCount(0);
    await page.getByTestId('proposal-open').click({ timeout: T });
    await expect(page.getByTestId('impact-figure')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('changes-proposal')).toContainText('The proposal 5.0.0, not published');
    await held(page, 'refused', 'why');
    // 4: checkout-api's red mark.
    await page.getByTestId('impact-figure').locator('a.chip', { hasText: 'checkout-api' }).click({ timeout: T });
    await held(page, 'why', 'published');
    // 5: the agent's publish arrives once the frame is entered.
    const published = page.getByTestId('audit-card').getByTestId('audit-card-row').filter({ hasText: 'published' }).first();
    await expect(published).toContainText(HHMM, { timeout: T });
    await published.locator('a.ac-obj').click();
    await expect(page.getByTestId('impact-figure')).toBeVisible({ timeout: T });
    await held(page, 'published', 'request');
    // 6: the request from the Offerings badge.
    // The badge sits far down a page still filling in above it, so a click can land while
    // the row moves: press again only while it is not pressed.
    const badge = page.getByTestId('offering-consumer').filter({ hasText: 'refunds-worker' }).getByTestId('provisioning-badge').first();
    await expect(async () => {
      if ((await badge.getAttribute('aria-pressed')) !== 'true') await badge.click({ timeout: 5_000 });
      await expect(page.getByTestId('offering-request')).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: T });
    await expect(page.getByTestId('offering-request')).toContainText('small', { timeout: T });
    await held(page, 'request', 'approve');
    // 7: the agent's refused approval, then alice approves.
    await expect(page.getByTestId('decision-agent-refused')).toContainText('AgentsMayNotApprove', { timeout: T });
    await approve(page);
    await held(page, 'approve', 'explore');
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
  });

  test('walks them again with Skip only', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page);
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      seen.push(frameOf(page)!);
      await skip(page);
      await expect.poll(() => frameOf(page), { timeout: T }).not.toBe(seen[seen.length - 1]);
    }
    expect(seen).toEqual(FRAMES.slice(1, -1));
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
  });

  test('the shorter story has seven frames and no frame 4', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page, true);
    expect(new URL(page.url()).searchParams.get('short')).toBe('1');
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      seen.push(frameOf(page)!);
      await skip(page);
      await expect.poll(() => frameOf(page), { timeout: T }).not.toBe(seen[seen.length - 1]);
    }
    expect(seen).toEqual(FRAMES.slice(1, -1).filter((f) => f !== 'why'));
  });

  test('every frame opens from its own link', async ({ page }) => {
    test.setTimeout(300_000);
    for (const id of FRAMES) {
      await page.goto(`/?frame=${id}`);
      if (id === 'open') { await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: T }); continue; }
      if (id === 'explore') { await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T }); continue; }
      await expect(page.getByTestId('story-narration')).toBeVisible({ timeout: T });
      await expect.poll(() => frameOf(page)).toBe(id);
      // The frame's route opens: the control it asks for is on screen.
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      await page.evaluate(() => sessionStorage.clear());
    }
  });

  test('a reload mid-story resumes at the same frame', async ({ page }) => {
    test.setTimeout(120_000);
    await start(page);
    await skip(page);
    await at(page, 'callers');
    await page.reload();
    await expect(page.getByTestId('story-narration')).toContainText('Two services call this endpoint', { timeout: T });
    expect(frameOf(page)).toBe('callers');
  });

  test('a keyboard alone walks a frame: the target, Enter, then the right arrow', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=callers');
    const link = page.getByTestId('service-neighbourhood').getByRole('link', { name: 'checkout-api' });
    await link.focus({ timeout: T });
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
    await page.keyboard.press('ArrowRight');
    await at(page, 'refused');
    await page.keyboard.press('ArrowLeft');
    await at(page, 'callers');
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
  });

  test('frame 7: Approve turns production ready and adds one approved entry by alice@acme.io', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=approve');
    await approve(page);
    const rows = page.getByTestId('audit-card').getByTestId('audit-card-row').filter({ hasText: 'approved' }).filter({ hasText: 'alice@acme.io' });
    await expect(rows).toHaveCount(1, { timeout: T });
    await expect(rows.first()).toContainText(HHMM);
    await expect(page.getByTestId('decide-approve')).toHaveCount(0);
  });

  test('Explore freely removes the bar and keeps the results in the Audit log', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=approve');
    await approve(page);
    await held(page, 'approve', 'explore');
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Replay the story' })).toBeVisible();
    await page.goto('/#/audit?object=refunds-worker');
    await expect(page.getByTestId('audit-event').filter({ hasText: 'approved' }).first()).toBeVisible({ timeout: T });
  });
});
