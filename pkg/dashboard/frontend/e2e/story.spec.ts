import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle, storyAtRest, storyProblems, touchProblems } from './page';

// The demo story on the built WASM demo: one story in three acts (See, Gate and Deliver) over the real dashboard. Each
// frame asks for one action, the story detects it and holds until Next; Skip performs the
// same action. Times are the engine's clock, so they are never pinned. The walks run on desktop Chromium, then by touch
// on the iPhone and the iPad (WebKit); axe runs on every frame in both themes.

const T = 30_000;
const FRAMES = ['open', 'proposal', 'callers', 'refused', 'why', 'published', 'request', 'approve', 'explore'];
const AGENT = 'agent:refunds-agent';
// The story's own chrome, which keeps 44px touch targets; the dashboard under it keeps its own rule.
const STORY = '#pacto-story-root';

const frameOf = (page: Page) => new URL(page.url()).searchParams.get('frame');
const coach = (page: Page) => page.getByTestId('story-coach');
const narration = (page: Page) => page.getByTestId('story-narration');
// The same rules as the dashboard's own axe checks.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
const next = (page: Page) => coach(page).getByRole('button', { name: 'Next' });
const app = (page: Page) => page.locator('#app');
// A model of a page's isometric drawing that links an entity's page; its name reads "<kind> <name>, <state>".
const model = (page: Page, name: string) => app(page).locator(`figure svg.iso-svg [role="link"][aria-label*=" ${name},"]`);

async function start(page: Page) {
  await page.goto('/');
  await page.getByTestId('story-start').click({ timeout: T });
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
  await expect(next(page)).toBeVisible({ timeout: T });
  await next(page).click();
}

/** Approve on the decision page, through its confirmation. */
async function approve(page: Page) {
  await app(page).locator('.actions button[data-act^="approve"]').click({ timeout: T });
  await page.locator('[data-confirm]').click({ timeout: T });
}

/** What a frame opened from its link shows first: the opening, the ending or the spotlit control. */
async function opened(page: Page, id: string) {
  const first = id === 'open' ? 'story-opening' : id === 'explore' ? 'story-ending' : 'story-spotlight';
  await expect(page.getByTestId(first)).toBeVisible({ timeout: T });
}

/** The newest Audit log events about an object, as the dashboard reads them. */
async function auditOf(page: Page, object: string): Promise<{ action: string; actor: string; code?: string }[]> {
  return page.evaluate(async (o) => (await (await fetch(`/api/audit?object=${o}&limit=20`)).json()).events ?? [], object);
}

test.describe('the demo story', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the touch walks are below');
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  test('a bare address opens the story; Open the dashboard without the story lands on Home', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('story-opening')).toContainText('Let agents change your platform safely.');
    await page.getByTestId('story-skip-all').click();
    await expect(page.getByTestId('story-opening')).toHaveCount(0);
    await expect.poll(() => new URL(page.url()).hash, { timeout: T }).toBe('#/');
    await expect(page.locator('.view.on h1').first()).toContainText('Home', { timeout: T });
    // a hash route is the full dashboard, with no story chrome
    await page.goto('/#/services/payments-api');
    await expect(app(page).locator('h1').first()).toHaveText('payments-api', { timeout: T });
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
  });

  test('walks frames 0 to 8 by performing each action', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page);
    // 1: what the proposal changes; the reader reads it, then presses Next.
    const changed = app(page).locator('figure details.md', { has: page.locator('summary', { hasText: /^What changed/ }) });
    await changed.locator('summary').click({ timeout: T });
    await expect(changed).toContainText('/v1/refunds');
    await held(page, 'proposal', 'callers');
    // 2: a caller in the drawing.
    await model(page, 'checkout-api').click({ timeout: T });
    await held(page, 'callers', 'refused');
    // 3: open the proposal from payments-api's Audit log: the agent's actor line, then the refusal and its code.
    const proposed = app(page).locator('.aud-mini li', { hasText: 'proposed' }).first();
    await expect(proposed).toContainText(AGENT, { timeout: T });
    await expect(proposed).toContainText('on behalf of alice@acme.io');
    await expect(app(page).locator('.aud-mini li', { hasText: 'refused' }).first()).toContainText('DependencyRangeBroken');
    await proposed.locator('a[href*="proposal="]').click();
    const refusal = app(page).locator('.chg-ref');
    await expect(refusal.locator('.t1').first()).toHaveText('DependencyRangeBroken', { timeout: T });
    await expect(refusal).toContainText('Refused: payments-api 5.0.0. Nothing applied.');
    await expect(app(page).locator('.chg-prop')).toContainText('4.2.0 → 5.0.0 proposed, not published');
    await expect(app(page).locator('.gate .stamp')).toHaveText('Blocked');
    await held(page, 'refused', 'why');
    // 4: checkout-api among the incompatible.
    await app(page).locator('.vlane.vl-err a.chipl[data-ent="svc:checkout-api"]').click({ timeout: T });
    await held(page, 'why', 'published');
    // 5: the agent's publish arrives once the frame is entered, and breaks nobody.
    // on payments-api's History tab, then its Changes tab (#600 M16 phase 7)
    await expect(app(page).locator('.aud-mini li', { hasText: 'published' }).first()).toContainText('published payments-api 4.3.0', { timeout: T });
    await app(page).locator('nav.tabs a[href="#/services/payments-api/changes"]').click({ timeout: T });
    await expect(app(page).locator('.gate .stamp')).toHaveText('Clear', { timeout: T });
    await held(page, 'published', 'request');
    // 6: the offering refunds-worker claims, and what a consumer may set on it.
    await app(page).locator('#svc-infra a[href="#/offerings/postgresql"]').click({ timeout: T });
    await expect(app(page).locator('.folds summary', { hasText: 'What a consumer may set' })).toBeVisible({ timeout: T });
    await held(page, 'request', 'approve');
    // 7: alice approves production, which the agent could not.
    expect((await auditOf(page, 'refunds-worker')).some((e) => e.action === 'refused' && e.code === 'AgentsMayNotApprove' && e.actor.startsWith(AGENT))).toBe(true);
    // the decision itself says the agent tried to approve, who and when, not only the service's Audit log
    await expect(app(page).locator('[data-refused]')).toContainText(/tried to approve.*AgentsMayNotApprove/, { timeout: T });
    await approve(page);
    await held(page, 'approve', 'explore');
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('story-ending')).toContainText('approved');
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

  test('the opening offers one Start and no shorter story', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByTestId('story-start')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('story-short')).toHaveCount(0);
    await expect(page.getByText('Shorter story')).toHaveCount(0);
    // an old link's short=1 opens the one story, frame 4 included
    await page.goto('/?frame=refused&short=1');
    await expect(narration(page)).toHaveText(/^Pacto refused the agent's change/, { timeout: T });
    await expect.poll(() => new URL(page.url()).searchParams.get('short'), { timeout: T }).toBeNull();
    expect(frameOf(page)).toBe('refused');
  });

  test('every frame opens from its own link', async ({ page }) => {
    test.setTimeout(300_000);
    for (const id of FRAMES) {
      await page.goto(`/?frame=${id}`);
      await opened(page, id);
      if (id !== 'open' && id !== 'explore') await expect.poll(() => frameOf(page)).toBe(id);
      await page.evaluate(() => sessionStorage.clear());
    }
  });

  test('a reload mid-story resumes at the same frame', async ({ page }) => {
    test.setTimeout(120_000);
    await start(page);
    await skip(page);
    await at(page, 'callers');
    await page.reload();
    await expect(narration(page)).toContainText('Two services call payments-api', { timeout: T });
    expect(frameOf(page)).toBe('callers');
  });

  test('a keyboard alone walks a frame: the target, Enter, then the right arrow', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=callers');
    const node = model(page, 'checkout-api');
    await node.focus({ timeout: T });
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
    await page.keyboard.press('ArrowRight');
    await at(page, 'refused');
    await page.keyboard.press('ArrowLeft');
    await at(page, 'callers');
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
  });

  test('frame 7: Approve as alice@acme.io records one approved entry by her', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=approve');
    await approve(page);
    await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
    await expect(app(page).locator('.headline')).toContainText('Done at', { timeout: T });
    await expect.poll(async () => (await auditOf(page, 'refunds-worker')).filter((e) => e.action === 'approved' && e.actor === 'alice@acme.io').length, { timeout: T }).toBe(1);
  });

  test('Explore freely removes the bar and keeps the results in the Audit log', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=approve');
    await approve(page);
    await held(page, 'approve', 'explore');
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Replay the story' })).toBeVisible();
    await page.goto('/#/services/refunds-worker?tab=history');
    await expect(app(page).locator('.aud-mini li', { hasText: 'approved' }).first()).toContainText('alice@acme.io', { timeout: T });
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
      'Two services call payments-api in production and Pacto cannot see a third. Unknown stays unknown; it never counts as safe.',
      'Detected: caller selected ✓',
      "Pacto refused the agent's change with one code, named the services that would break in production and gave the next command.",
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
    expect(Math.max(...await durations()), 'reduced motion: no transition').toBeLessThan(0.01);
  });

  test('arrow keys inside the palette and the drawing leave the story where it is', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=callers');
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await expect(next(page)).toBeVisible({ timeout: T });
    // The palette: arrows move its options and Escape closes it, never the story.
    await page.locator('#top-search').click();
    const box = page.locator('input[role="combobox"]').last();
    await expect(box).toBeVisible();
    await box.fill('payments');
    for (const k of ['ArrowRight', 'ArrowLeft', 'ArrowDown', 'Escape']) await page.keyboard.press(k);
    await expect(box).toHaveCount(0);
    expect(frameOf(page)).toBe('callers');
    await expect(page.getByTestId('story-bar')).toBeVisible();
    // The isometric drawing pans on the arrows.
    await page.evaluate(() => { location.hash = '#/services/payments-api'; });
    const stage = app(page).locator('.iso-stage').first();
    await stage.focus({ timeout: T });
    for (const k of ['ArrowRight', 'ArrowLeft']) await page.keyboard.press(k);
    expect(frameOf(page)).toBe('callers');
    await expect(page.getByTestId('story-bar')).toBeVisible();
  });
});

// axe on every frame as its link opens it, in both themes.
for (const theme of ['dark', 'light'] as const) {
  test(`axe finds nothing on any frame (${theme})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'one browser is enough for the rules');
    test.setTimeout(600_000);
    if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
    const problems: string[] = [];
    for (const id of FRAMES) {
      await page.goto(`/?frame=${id}`);
      await opened(page, id);
      await storyAtRest(page);
      await settle(page);
      const r = await new AxeBuilder({ page }).withTags(TAGS).include('#pacto-story-root').analyze();
      for (const v of r.violations) problems.push(`${id}: axe ${v.id} on ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}`);
    }
    expect(problems).toEqual([]);
  });
}

test.describe('the demo story by touch', () => {
  test.beforeEach(({}, info) => { test.skip(info.project.name === 'desktop', 'the desktop walks are above'); });

  /** The frame at rest: no sideways scroll, touch targets and the chrome clear of the spotlit element. */
  async function fits(page: Page, where: string) {
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(over, `${where}: the page scrolls sideways by ${over}px`).toBeLessThanOrEqual(1);
    expect(await touchProblems(page, 44, STORY), `${where}: touch targets of the story chrome`).toEqual([]);
    expect(await storyProblems(page), `${where}: story chrome`).toEqual([]);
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
    expect(await touchProblems(page, 44, STORY), 'opening: touch targets').toEqual([]);
    await page.getByTestId('story-start').tap({ timeout: T });
    await at(page, 'proposal');
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      const id = frameOf(page)!;
      seen.push(id);
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      await fits(page, id);
      await bar.getByRole('button', { name: phone && id === 'approve' ? 'Approve as alice@acme.io' : 'Skip' }).tap({ timeout: T });
      const nx = bar.getByRole('button', { name: 'Next' });
      await expect(nx).toBeVisible({ timeout: T });
      await fits(page, `${id}, detected`);
      await nx.tap();
      await expect.poll(() => frameOf(page), { timeout: T }).not.toBe(id);
    }
    expect(seen).toEqual(FRAMES.slice(1, -1));
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
    expect(await touchProblems(page, 44, STORY), 'ending: touch targets').toEqual([]);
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
