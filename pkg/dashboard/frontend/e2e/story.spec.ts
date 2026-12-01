import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { storyAtRest, storyProblems, touchProblems } from './layoutGate';
import { settle } from './ready';

// The demo story (#640) on the built WASM demo: one story in three acts over the real
// dashboard. Each frame asks for one action, the story detects it and then settles
// (frame 1) or holds until Next; Skip performs the same action. Times are the engine's
// clock, so they match hh:mm and are never pinned; frame 3's refusal code arrives in P7.
// The walks run on desktop Chromium, then by touch on the iPhone and the iPad (WebKit);
// axe runs on every frame in both themes on all three.

const T = 30_000;
const HHMM = /\d{2}:\d{2}/;
const FRAMES = ['open', 'proposal', 'callers', 'refused', 'why', 'published', 'request', 'approve', 'explore'];

const frameOf = (page: Page) => new URL(page.url()).searchParams.get('frame');
const coach = (page: Page) => page.getByTestId('story-coach');
const narration = (page: Page) => page.getByTestId('story-narration');
// The same rules as e2e/axe.spec.ts.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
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

/** What a frame opened from its link shows first: the opening, the ending or the spotlit control. */
async function opened(page: Page, id: string) {
  const first = id === 'open' ? 'story-opening' : id === 'explore' ? 'story-ending' : 'story-spotlight';
  await expect(page.getByTestId(first)).toBeVisible({ timeout: T });
}

test.describe('the demo story', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the touch walks are below');
    await page.setViewportSize({ width: 1440, height: 900 });
  });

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
    // The refusal reads the code pacto ci gives, from the impact answer and the Audit log.
    await expect(page.getByTestId('refusal-header').getByTestId('refusal-code').first()).toHaveText('DependencyRangeBroken', { timeout: T });
    await expect(page.getByTestId('refusal-header')).toContainText('Nothing applied.');
    await expect(page.getByTestId('audit-card').getByTestId('audit-card-row').filter({ hasText: 'refused' }).first()).toContainText('DependencyRangeBroken', { timeout: T });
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
      // The coach line never covers what the frame points at.
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      expect(await storyProblems(page), seen[seen.length - 1]).toEqual([]);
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

test.describe('the demo story, for every reader', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'keys, focus and motion are the same in every browser');
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  test('focus lands on the narration after each move', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=callers');
    await expect(narration(page)).toBeFocused({ timeout: T });
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await next(page).click({ timeout: T });
    await at(page, 'refused');
    await expect(narration(page)).toBeFocused();
    await page.getByTestId('story-bar').getByRole('button', { name: 'Back' }).click();
    await at(page, 'callers');
    await expect(narration(page)).toBeFocused();
  });

  test('the live region says each frame once and each detection once', async ({ page }) => {
    test.setTimeout(120_000);
    await page.addInitScript(() => {
      const w = window as unknown as { __said: string[] };
      w.__said = [];
      let prev = '';
      new MutationObserver(() => {
        const t = document.querySelector('#pacto-story-root [role="status"]')?.textContent?.trim() ?? '';
        if (t !== prev && t) w.__said.push(t);
        prev = t;
      }).observe(document, { subtree: true, childList: true, characterData: true });
    });
    await page.goto('/?frame=callers');
    await expect(narration(page)).toBeVisible({ timeout: T });
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await next(page).click({ timeout: T });
    await at(page, 'refused');
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await expect(next(page)).toBeVisible({ timeout: T });
    await page.waitForTimeout(1000); // a second announcement would land by now
    expect(await page.evaluate(() => (window as unknown as { __said: string[] }).__said)).toEqual([
      'Two services call this endpoint in production and Pacto cannot see a third. Unknown stays unknown; it never counts as safe.',
      'Detected: caller selected ✓',
      "Pacto refused the agent's change with one code, named the two services that would break in production and gave the next command.",
      'Detected: proposal opened ✓',
    ]);
  });

  test('with reduced motion the spotlight jumps instead of moving', async ({ page }) => {
    test.setTimeout(120_000);
    const durations = async () => {
      const spot = page.getByTestId('story-spotlight');
      await expect(spot).toBeVisible({ timeout: T });
      return spot.evaluate((e) => getComputedStyle(e).transitionDuration.split(',').map((d) => parseFloat(d)));
    };
    await page.goto('/?frame=callers');
    expect(Math.max(...await durations()), 'the spotlight moves by default').toBeGreaterThan(0);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.reload();
    // The app's reduced-motion rule leaves a 0.001ms floor: that is no movement.
    expect(Math.max(...await durations()), 'reduced motion: no transition').toBeLessThan(0.01);
  });

  test('arrow keys inside the palette and the map leave the story where it is', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=callers');
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await expect(next(page)).toBeVisible({ timeout: T });
    // The palette: arrows move its options and Escape closes it, never the story.
    await page.getByTestId('navbar-search').first().click();
    const dialog = page.getByRole('dialog', { name: 'Command palette' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('combobox').fill('payments');
    for (const k of ['ArrowRight', 'ArrowLeft', 'ArrowDown', 'Escape']) await page.keyboard.press(k);
    await expect(dialog).toHaveCount(0);
    expect(frameOf(page)).toBe('callers');
    await expect(page.getByTestId('story-bar')).toBeVisible();
    // The map pans on the arrows.
    await page.evaluate(() => { location.hash = '#/fleet'; });
    const map = page.getByRole('img', { name: /^Dependency map/ });
    await map.focus({ timeout: T });
    for (const k of ['ArrowRight', 'ArrowLeft']) await page.keyboard.press(k);
    expect(frameOf(page)).toBe('callers');
    await expect(page.getByTestId('story-bar')).toBeVisible();
  });
});

// axe on every frame as its link opens it, in both themes, on desktop, the iPhone and the iPad.
for (const theme of ['dark', 'light'] as const) {
  test(`axe finds nothing on any frame (${theme})`, async ({ page }) => {
    test.setTimeout(600_000);
    await page.emulateMedia({ colorScheme: theme });
    if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
    const problems: string[] = [];
    for (const id of FRAMES) {
      await page.goto(`/?frame=${id}`);
      await opened(page, id);
      await storyAtRest(page);
      await settle(page);
      const r = await new AxeBuilder({ page }).withTags(TAGS).analyze();
      for (const v of r.violations) problems.push(`${id}: axe ${v.id} on ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}`);
    }
    expect(problems).toEqual([]);
  });
}

test.describe('the demo story by touch', () => {
  test.beforeEach(({}, info) => { test.skip(info.project.name === 'desktop', 'the desktop walks are above'); });

  /** The frame at rest: no sideways scroll, 44px targets and the chrome clear of the spotlit element. */
  async function fits(page: Page, where: string) {
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(over, `${where}: the page scrolls sideways by ${over}px`).toBeLessThanOrEqual(1);
    expect(await touchProblems(page), `${where}: touch targets`).toEqual([]);
    expect(await storyProblems(page), `${where}: story chrome`).toEqual([]);
  }

  // The phone shots (storyboard phone frames 3 and 7): the coach line in the page right
  // under what the frame points at, the controls in the thumb bar.
  async function phoneShot(page: Page, id: string) {
    const c = coach(page);
    // The result draws after the route changes: the line moves under it once it is there.
    await expect(async () => {
      expect(await c.evaluate((e) => !!e.closest('#app')), `${id}: the coach line sits in the page`).toBe(true);
      const spot = (await page.getByTestId('story-spotlight').boundingBox())!;
      const line = (await c.boundingBox())!;
      expect(line.y, `${id}: the coach line sits under the result`).toBeGreaterThanOrEqual(spot.y + spot.height - 13);
    }).toPass({ timeout: T });
    const thumb = page.getByTestId('story-thumb');
    await expect(thumb).toBeVisible();
    expect((await thumb.boundingBox())!.y + (await thumb.boundingBox())!.height).toBeCloseTo(page.viewportSize()!.height, 0);
  }

  test('walks the whole story by touch', async ({ page }, info) => {
    test.setTimeout(600_000);
    // The tablet turns to landscape; the phone stays portrait at 390px.
    if (info.project.name === 'webkit-tablet') {
      const v = page.viewportSize()!;
      await page.setViewportSize({ width: v.height, height: v.width });
    }
    const phone = page.viewportSize()!.width <= 640;
    // A phone acts from the thumb bar; wider, the coach line carries the controls.
    const bar = phone ? page.getByTestId('story-thumb') : coach(page);
    await page.goto('/');
    await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: T });
    expect(await touchProblems(page), 'opening: touch targets').toEqual([]);
    await page.getByTestId('story-start').tap({ timeout: T });
    await at(page, 'proposal');
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      const id = frameOf(page)!;
      seen.push(id);
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      await fits(page, id);
      await bar.getByRole('button', { name: phone && id === 'approve' ? 'Approve as alice@acme.io' : 'Skip' }).tap({ timeout: T });
      if (id !== 'proposal') {
        const nx = bar.getByRole('button', { name: 'Next' });
        await expect(nx).toBeVisible({ timeout: T });
        await fits(page, `${id}, detected`);
        if (phone && (id === 'refused' || id === 'approve')) await phoneShot(page, id);
        await nx.tap();
      }
      await expect.poll(() => frameOf(page), { timeout: T }).not.toBe(id);
    }
    expect(seen).toEqual(FRAMES.slice(1, -1));
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
    expect(await touchProblems(page), 'ending: touch targets').toEqual([]);
  });

  test('a swipe left is Next and a swipe right is Back', async ({ page }, info) => {
    test.skip(info.project.name !== 'webkit', 'one phone is enough');
    test.setTimeout(120_000);
    const swipe = (dx: number) => page.evaluate((d) => {
      const at = (type: string, x: number) => window.dispatchEvent(new PointerEvent(type, { pointerType: 'touch', clientX: x, clientY: 300, bubbles: true }));
      at('pointerdown', 195 - d / 2);
      at('pointerup', 195 + d / 2);
    }, dx);
    await page.goto('/?frame=callers');
    const thumb = page.getByTestId('story-thumb');
    await thumb.getByRole('button', { name: 'Skip' }).tap({ timeout: T });
    await expect(thumb.getByRole('button', { name: 'Next' })).toBeVisible({ timeout: T });
    await swipe(-200);
    await at(page, 'refused');
    await swipe(200);
    await at(page, 'callers');
  });
});
