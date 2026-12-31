import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { settle, storyAtRest, storyProblems, touchProblems, walkDemo } from './page';

// The demo story on the built WASM demo (#600 M16 phase 12): one story in five chapters over the rebuilt dashboard.
// 1 Fix payments-service on Home, 2 publish 2.3.0, 3 watch it reach prod and wait there in place of 2.2.0, 4 approve
// it, 5 see it in the Audit log. Each chapter spotlights one control and holds until the reader presses Next; Skip
// performs the same action. Times are the engine's clock, so they are never pinned. The walks run on desktop Chromium,
// then by touch on the iPhone and the iPad (WebKit); axe runs on every frame in both themes.

const T = 30_000;
const FRAMES = ['open', 'fix', 'publish', 'prod', 'approve', 'audit', 'explore'];
const SERVICE = 'payments-service';
// The story's own chrome, which keeps 44px touch targets; the dashboard under it keeps its own rule.
const STORY = '#pacto-story-root';

const frameOf = (page: Page) => new URL(page.url()).searchParams.get('frame');
const coach = (page: Page) => page.getByTestId('story-coach');
const narration = (page: Page) => page.getByTestId('story-narration');
// The same rules as the dashboard's own axe checks.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
const next = (page: Page) => coach(page).getByRole('button', { name: 'Next' });
const app = (page: Page) => page.locator('#app');

async function start(page: Page) {
  await page.goto('/?story');
  await page.getByTestId('story-start').click({ timeout: T });
  await expect.poll(() => frameOf(page), { timeout: T }).toBe('fix');
}

async function at(page: Page, id: string) {
  await expect.poll(() => frameOf(page), { timeout: T }).toBe(id);
}

/** Holds: the detection is confirmed, the story stays until the reader presses Next, then moves on. */
async function held(page: Page, id: string, then: string) {
  await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
  await expect.poll(() => frameOf(page)).toBe(id);
  await next(page).click();
  await at(page, then);
}

/** Skip performs the frame's action; a holding frame then waits for Next. */
async function skip(page: Page) {
  await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
  await expect(next(page)).toBeVisible({ timeout: T });
  await next(page).click();
}

/** What a frame opened from its link shows first: the opening, the ending or the spotlit control. */
async function opened(page: Page, id: string) {
  const first = id === 'open' ? 'story-opening' : id === 'explore' ? 'story-ending' : 'story-spotlight';
  await expect(page.getByTestId(first)).toBeVisible({ timeout: 60_000 });
}

/** The newest Audit log events about payments-service, as the dashboard reads them. */
async function auditOf(page: Page): Promise<{ action: string; actor: string; tags?: string[] }[]> {
  return page.evaluate(async (o) => (await (await fetch(`/api/audit?object=${o}&limit=20`)).json()).events ?? [], SERVICE);
}

/** The phase 1 invariants once the story is over: Home's badge is its headline is Decide + Fix + Review, nothing about
 *  payments-service still waits to be decided, 2.2.0 left every list and the Audit log holds one publish and one
 *  approval of 2.3.0 by the reader. */
async function invariantsHold(page: Page) {
  await page.evaluate(() => { location.hash = '#/'; });
  const sum = page.locator('#mq-sum');
  await expect(sum).toHaveText(/^To decide \d+ \+ \d+ things? you can fix \+ Review \d+ = \d+/, { timeout: T });
  const [, d, f, r, t] = (await sum.innerText()).match(/^To decide (\d+) \+ (\d+) things? you can fix \+ Review (\d+) = (\d+)/)!.map(Number);
  expect(d + f + r, 'Decide + Fix + Review is the total').toBe(t);
  await expect(page.locator('#home-n'), 'the headline is the total').toHaveText(String(t));
  await expect(page.locator('a[data-route="home"]'), 'the badge is the total').toHaveAttribute('aria-label', new RegExp(`^Home, ${t} things? to do for `));
  await expect(page.locator('#me-queue')).not.toContainText(`Approve ${SERVICE} 2.2.0`);
  // the approval is recorded once it is signed, when its 10 s undo window ends
  const mineOf = async () => (await auditOf(page)).filter((e) => e.tags?.includes('2.3.0'));
  await expect.poll(async () => (await mineOf()).filter((e) => e.action === 'approved').length, { message: 'one approval of 2.3.0', timeout: T }).toBe(1);
  const mine = await mineOf();
  expect(mine.filter((e) => e.action === 'published').length, 'one publish of 2.3.0').toBe(1);
  expect(new Set(mine.map((e) => e.actor)).size, 'both by the reader').toBe(1);
  const inbox = await page.evaluate(async () => (await (await fetch('/api/delivery/inbox')).json()).held ?? []);
  expect(inbox.filter((h: { stage: string }) => h.stage === 'payments-service'), 'nothing of payments-service waits').toEqual([]);
  // the Audit log's histogram adds up to what it counts, the story's records included
  await page.evaluate(() => { location.hash = '#/audit'; });
  const key = app(page).locator('.aud-key');
  await expect(key).toBeVisible({ timeout: T });
  // the legend's parts, its total and the Export's count are one served answer (audit.events and its parts, asked in one
  // request): read together, in one task, once the total is stated (the key states it only when they agree in time)
  const read = () => app(page).locator('.aud-key').evaluate((k) => {
    const num = (x: string | null | undefined) => +((x ?? '').match(/[\d,]+/)?.[0] ?? 'NaN').replace(/,/g, '');
    const drawn = [...k.querySelectorAll('[data-legend-n]')].reduce((a, x) => a + num(x.textContent), 0);
    return { drawn, total: num(k.getAttribute('data-legend-total')), exported: num(document.querySelector('#app .aud-xb b')?.textContent) };
  });
  await expect.poll(async () => !Number.isNaN((await read()).total), { message: 'the legend states its total', timeout: T }).toBe(true);
  const got = await read();
  expect(got.drawn, 'the legend adds up to its total').toBe(got.total);
  // the Audit log counts the view's events once, on its Export ("N rows"); its heading carries no figure since the facts round
  expect(got.drawn, 'and to what the Audit log counts').toBe(got.exported);
}

test.describe('the demo story', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the touch walks are below');
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  test('a bare address opens the dashboard as Alice; ?story opens the story, and Open the dashboard without the story lands on Home', async ({ page }) => {
    // a signed-in person lands on the dashboard, never on a menu of demos (cold test C9)
    await page.goto('/');
    await expect(page.locator('.view.on h1').first()).toContainText('Home', { timeout: T });
    await expect(page.locator('#user-btn')).toContainText('Alice', { timeout: T }); // the shell names the person once the engine answers, after Home's heading
    await expect(page.getByTestId('story-opening')).toHaveCount(0);
    await page.goto('/?story');
    await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('story-opening')).toContainText('Let agents change your platform safely.');
    await page.getByTestId('story-skip-all').click();
    await expect(page.getByTestId('story-opening')).toHaveCount(0);
    await expect.poll(() => new URL(page.url()).hash, { timeout: T }).toBe('#/');
    await expect(page.locator('.view.on h1').first()).toContainText('Home', { timeout: T });
    // a hash route is the full dashboard, with no story chrome
    await page.goto(`/#/services/${SERVICE}`);
    await expect(app(page).locator('h1').first()).toHaveText(SERVICE, { timeout: T });
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
  });

  test('walks the five chapters by performing each action, and the counts and the Audit log still agree', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page);
    // 1: Home lists the Fix of payments-service; it opens on the contract line it changes.
    const fix = page.locator('#me-queue [data-fix="checks:payments-service:lifecycle"]');
    await fix.click({ timeout: T });
    await expect(page.locator('[data-fix-line]')).toContainText('compatibility: ^16.0.0');
    await held(page, 'fix', 'publish');
    // 2: review, then publish 2.3.0 as the reader, who signs in again first.
    await page.locator('[data-cf-review]').click({ timeout: T });
    await page.locator('[data-cf-publish]').click({ timeout: T });
    await page.getByTestId('demo-signin-submit').click({ timeout: T });
    await expect(page.locator('[data-cf-result="Published"]')).toContainText(`${SERVICE} 2.3.0 is published.`, { timeout: T });
    await held(page, 'publish', 'prod');
    // 3: the service names approving 2.3.0 into prod as its next step once the promoter brings it there (nextOf); 2.2.0 waits no more.
    await expect(app(page).locator('.ph-verdict')).toHaveText('Next: approve 2.3.0 into prod.', { timeout: T });
    // the header's Approve is a button that opens the confirm dialog (cold test 15, r14 M14)
    await app(page).locator('.ph [data-svc-decide]', { hasText: /^Approve .+ into / }).click();
    await page.locator('[data-confirm]').waitFor({ timeout: T });
    await held(page, 'prod', 'approve');
    // 4: the reader approves, through the confirm step.
    for (const b of await page.locator('[data-accept-gate]').all()) await b.check(); // the reader accepts each unknown gate first
    await page.locator('[data-confirm]').click({ timeout: T });
    await expect(page.locator('#toast')).toContainText(/Approve [^:]+: in \d+ s, even if you leave/, { timeout: T });
    await held(page, 'approve', 'audit');
    // 5: approved from the service page, the side bar opens the Audit log, the reader's approval and publish at the top.
    await page.locator('a[data-route="audit"]').click({ timeout: T });
    await expect.poll(() => new URL(page.url()).hash, { timeout: T }).toMatch(/^#\/audit/);
    await expect(app(page).locator('.aud-e').first()).toContainText(/approved payments-service 2\.3\.0[\s\S]*prod/, { timeout: T });
    await held(page, 'audit', 'explore');
    const end = page.getByTestId('story-ending');
    await expect(end).toContainText('published payments-service 2.3.0', { timeout: T });
    await expect(end).toContainText('approved payments-service 2.3.0');
    await end.getByRole('button', { name: 'Explore freely' }).click();
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
    await invariantsHold(page);
  });

  test('walks them again with Skip only, and the invariants hold after it', async ({ page }) => {
    test.setTimeout(300_000);
    await start(page);
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      seen.push(frameOf(page)!);
      // Every chapter's spotlight has its target, and the coach line never covers it.
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      expect(await storyProblems(page), seen[seen.length - 1]).toEqual([]);
      await skip(page);
      await expect.poll(() => frameOf(page), { timeout: T }).not.toBe(seen[seen.length - 1]);
    }
    expect(seen).toEqual(FRAMES.slice(1, -1));
    await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await invariantsHold(page);
  });

  test('the reader decides when to go on: a detected chapter waits for Next', async ({ page }) => {
    test.setTimeout(120_000);
    await start(page);
    await page.locator('#me-queue [data-fix="checks:payments-service:lifecycle"]').click({ timeout: T });
    await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
    await page.waitForTimeout(5_000); // a story that moves on by itself would have by now
    expect(frameOf(page)).toBe('fix');
    await expect(next(page)).toBeVisible();
  });

  test('the opening offers one Show me how menu, one demo per user story and no shorter story', async ({ page }) => {
    await page.goto('/?story');
    await expect(page.getByTestId('story-start')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('story-short')).toHaveCount(0);
    await expect(page.getByText('Shorter story')).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'Show me how' })).toBeVisible();
    await expect(page.locator('[data-story-pick]')).toHaveText([/^Fix a problem/, /^See who a change breaks/, /^Ship a change through Delivery/, /^Offer something to teams/, /^Request infrastructure/, /^Add an environment/, /^Try a change before it ships/]);
    await expect(page.getByTestId('story-start')).toHaveAttribute('data-story-pick', 'fix');
  });

  test('every frame opens from its own link, its spotlight on its one control', async ({ page }) => {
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
    await at(page, 'publish');
    await page.reload();
    await expect(narration(page)).toContainText('publish payments-service 2.3.0', { timeout: T });
    expect(frameOf(page)).toBe('publish');
  });

  test('a keyboard alone walks a frame: the target, Enter, then the right arrow', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=fix');
    const fix = page.locator('#me-queue [data-fix="checks:payments-service:lifecycle"]');
    await fix.focus({ timeout: T });
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('story-detected')).toBeVisible({ timeout: T });
    await page.keyboard.press('Escape'); // closes the Fix dialog, never the story
    await expect(page.getByTestId('story-bar')).toBeVisible();
    // the story takes no key while a dialog is still open, so the arrow waits for the Fix dialog to be gone
    await expect(page.locator('[aria-modal="true"], dialog[open]')).toHaveCount(0, { timeout: T });
    // Escape closed only the dialog: the frame stays detected, so Next is offered and the arrow takes it
    await expect(page.getByTestId('story-detected')).toBeVisible();
    await expect(next(page)).toBeEnabled();
    await narration(page).focus();
    await page.keyboard.press('ArrowRight');
    await at(page, 'publish');
    await page.keyboard.press('ArrowLeft');
    await at(page, 'fix');
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('story-bar')).toHaveCount(0);
  });
});

test.describe('the demo story, for every reader', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'keys, focus and motion are the same in every browser');
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  test('focus lands on the narration after each move', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=fix');
    await expect(narration(page)).toBeFocused({ timeout: T });
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await next(page).click({ timeout: T });
    await at(page, 'publish');
    await expect(narration(page)).toBeFocused();
    await page.getByTestId('story-bar').getByRole('button', { name: 'Back' }).click();
    await at(page, 'fix');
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
    await page.goto('/?frame=fix');
    await expect(narration(page)).toBeVisible({ timeout: T });
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await next(page).click({ timeout: T });
    await at(page, 'publish');
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await expect(next(page)).toBeVisible({ timeout: T });
    await page.waitForTimeout(1000); // a second announcement would land by now
    expect(await page.evaluate(() => (window as unknown as { __said: string[] }).__said)).toEqual([
      "Home lists what your team has to do. payments-service accepts only postgresql 16, so it cannot take the platform's 17. Open its Fix.",
      'Detected: Fix opened ✓',
      'Fix shows the one contract line it changes. Review the change, then publish payments-service 2.3.0. Pacto asks you to sign in again, then publishes it as you.',
      'Detected: 2.3.0 published ✓',
    ]);
  });

  test('with reduced motion the spotlight jumps instead of moving', async ({ page }) => {
    test.setTimeout(120_000);
    const durations = async () => {
      const spot = page.getByTestId('story-spotlight');
      await expect(spot).toBeVisible({ timeout: T });
      return spot.evaluate((e) => getComputedStyle(e).transitionDuration.split(',').map((d) => parseFloat(d)));
    };
    await page.goto('/?frame=fix');
    expect(Math.max(...await durations()), 'the spotlight moves by default').toBeGreaterThan(0);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.reload();
    expect(Math.max(...await durations()), 'reduced motion: no transition').toBeLessThan(0.01);
  });

  test('arrow keys inside the palette and the drawing leave the story where it is', async ({ page }) => {
    test.setTimeout(120_000);
    await page.goto('/?frame=prod');
    await coach(page).getByRole('button', { name: 'Skip' }).click({ timeout: T });
    await expect(next(page)).toBeVisible({ timeout: T });
    // the Skip opened the confirm dialog from the service header: Cancel closes it
    await page.locator('#dlg-root [data-dclose]').last().click({ timeout: T });
    // The palette: arrows move its options and Escape closes it, never the story.
    await page.locator('#top-search').click();
    const box = page.locator('#search input[role="combobox"]');
    await expect(box).toBeVisible();
    await box.fill('payments');
    for (const k of ['ArrowRight', 'ArrowLeft', 'ArrowDown', 'Escape']) await page.keyboard.press(k);
    await expect(box).toHaveCount(0);
    expect(frameOf(page)).toBe('prod');
    await expect(page.getByTestId('story-bar')).toBeVisible();
    // The isometric drawing pans on the arrows.
    await page.evaluate(() => { location.hash = '#/services/payments-service'; });
    const stage = app(page).locator('.iso-stage').first();
    await stage.focus({ timeout: T });
    for (const k of ['ArrowRight', 'ArrowLeft']) await page.keyboard.press(k);
    expect(frameOf(page)).toBe('prod');
    await expect(page.getByTestId('story-bar')).toBeVisible();
  });
});

// axe on every frame as its link opens it, in both themes.
for (const theme of ['dark', 'light'] as const) {
  test(`axe finds nothing on any frame (${theme})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'one browser is enough for the rules');
    test.setTimeout(600_000);
    await page.addInitScript((t) => { try { localStorage.setItem('pacto-theme', t); } catch { /* private mode */ } }, theme);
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
    await page.goto('/?story');
    await expect(page.getByTestId('story-opening')).toBeVisible({ timeout: T });
    expect(await touchProblems(page, 44, STORY), 'opening: touch targets').toEqual([]);
    await page.getByTestId('story-start').tap({ timeout: T });
    await at(page, 'fix');
    const seen: string[] = [];
    while (frameOf(page) !== 'explore') {
      const id = frameOf(page)!;
      seen.push(id);
      await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
      await fits(page, id);
      await bar.getByRole('button', { name: phone && id === 'approve' ? 'Approve 2.3.0' : 'Skip' }).tap({ timeout: T });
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
    await page.goto('/?frame=fix');
    // a Skip tapped before Home lists the row moves on as a skipped step, so the reader taps it once the row is there
    await expect(page.locator('#me-queue [data-fix="checks:payments-service:lifecycle"]')).toBeVisible({ timeout: T });
    const thumb = page.getByTestId('story-thumb');
    await thumb.getByRole('button', { name: 'Skip' }).tap({ timeout: T });
    await expect(thumb.getByRole('button', { name: 'Next' })).toBeVisible({ timeout: T });
    await swipe(-200);
    await at(page, 'publish');
    await swipe(200);
    await at(page, 'fix');
  });
});

// One short demo per user story (#600 M16 phase 12b): each completes with only the reader's clicks (and the one name
// it asks to type), every step checked as story-timing.spec.ts checks it, and leaves what its story promises.
test.describe('the short demos', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the touch walks are above');
    await page.setViewportSize({ width: 1440, height: 900 });
  });
  const api = (page: Page, path: string) => page.evaluate(async (p) => (await fetch(p)).json(), path);

  test('see who a change breaks: the proposal opens on its Changes tab with the breaking change and the consumer it breaks', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'who-breaks', problems)).toEqual(['change', 'breaking', 'consumer']);
    expect(problems).toEqual([]);
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    // the ending stays on payments-api's Changes tab at the proposed pair, checkout-api (^4.0) under incompatible (examples/demo TestStoryRequest1BlocksTwoConsumers)
    await expect.poll(() => new URL(page.url()).hash).toMatch(/^#\/services\/payments-api\/changes\?proposal=/);
    await expect(app(page).locator('.vl-err a[data-ent="svc:checkout-api"]')).toBeVisible({ timeout: T });
  });

  test('ship a change through Delivery: it waits, the reader approves it, it reaches prod and the Audit log has it', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'delivery', problems)).toEqual(['see', 'why', 'approve', 'move', 'audit']);
    expect(problems).toEqual([]);
    const events: { action: string; tags?: string[] }[] = (await api(page, `/api/audit?object=${SERVICE}&action=approved&limit=20`)).events ?? [];
    expect(events.filter((e) => e.tags?.includes('2.2.0')).length, 'one approval of 2.2.0').toBe(1);
    const held: { stage: string; namespace: string }[] = (await api(page, '/api/delivery/inbox')).held ?? [];
    expect(held.filter((x) => x.stage === SERVICE && x.namespace === 'prod'), 'nothing of payments-service waits at prod').toEqual([]);
  });

  test('offer something to teams: a new offering built from an interface in Build is published and listed in Offerings', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'offer', problems)).toEqual(['build', 'new', 'pick', 'adapter', 'publish', 'see']);
    expect(problems).toEqual([]);
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await expect(app(page).locator('[data-ent="off:jobs-queue"] [data-request="jobs-queue"]')).toBeVisible({ timeout: T });
    // built from the interface with the adapter picked, as Build's page of it says
    await page.evaluate(() => { location.hash = '#/build/offer/jobs-queue?tab=built'; });
    await expect(app(page).locator('#off-impl [data-impl-adapters]')).toContainText('queue', { timeout: T });
  });

  test('request infrastructure: the request goes Ready and the service keeps its data in the offering', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'request', problems)).toEqual(['find', 'pick', 'review', 'ready', 'uses', 'requested']);
    expect(problems).toEqual([]);
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await page.evaluate(() => { location.hash = '#/offerings/requests/settlement-reports.postgresql'; });
    await expect(app(page).locator('[data-rq-at]')).toHaveAttribute('data-rq-at', 'Ready', { timeout: T });
    await page.evaluate(() => { location.hash = '#/services/settlement-reports'; });
    // a database is listed under Data (cold test 3 M11)
    await expect(app(page).locator('[data-svc-box] a[href="#/offerings/postgresql"]')).toBeVisible({ timeout: T });
  });

  test('add an environment: staging goes between test and prod and Delivery draws the new ladder', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'environment', problems)).toEqual(['insert', 'name', 'publish', 'ladder']);
    expect(problems).toEqual([]);
    await page.getByTestId('story-ending').getByRole('button', { name: 'Explore freely' }).click();
    await page.evaluate(() => { location.hash = '#/delivery'; });
    await expect(app(page).locator('#lm-host [data-mseg^="test>staging>prod|staging>prod"]').first()).toBeAttached({ timeout: T });
  });

  test('try a change before it ships: a new service runs in a preview, turns ready and is discarded', async ({ page }) => {
    test.setTimeout(420_000);
    const problems: string[] = [];
    expect(await walkDemo(page, 'preview', problems)).toEqual(['place', 'preview', 'ready', 'discard']);
    expect(problems).toEqual([]);
  });

  // A curious reader (demo QA, #600 M16 phase 13b-1): a reader who leaves the step's page is offered the way back, browser
  // Back re-routes the page with the address, a Skip whose action cannot happen never says Detected, and the demo bar
  // stays in reach when the story scrolls.
  test('a reader who wanders off finds the way back, and Skip never claims what did not happen', async ({ page }) => {
    test.setTimeout(180_000);
    await page.goto('/?story=environment&frame=insert');
    await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: 90_000 });
    await page.locator('.side a[href="#/audit"]').click();
    await expect(page.getByTestId('story-take-back')).toBeVisible({ timeout: T });
    await page.getByTestId('story-take-back').click();
    await expect.poll(() => new URL(page.url()).hash).toBe('#/build/path');
    await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
    // Back changes the hash and the query together: the dashboard follows the address, the address keeps the frame
    await page.locator('.side a[href="#/delivery"]').click();
    await expect.poll(() => new URL(page.url()).hash).toBe('#/delivery');
    await page.goBack();
    await expect.poll(() => new URL(page.url()).hash).toBe('#/build/path');
    await expect(app(page).locator('[data-mins="test>prod|1"]')).toBeVisible({ timeout: T });
    expect(frameOf(page)).toBe('insert');
    // the demo bar stays on screen after a scroll
    await page.mouse.wheel(0, 1500);
    await expect(page.getByTestId('story-bar')).toBeInViewport();
  });

  test("an area's Show me how opens help in place, its demo only on request, and stands aside while a demo runs", async ({ page }) => {
    test.setTimeout(180_000);
    await page.goto('/#/delivery');
    const show = app(page).locator('[data-show-me]');
    await expect(show).toHaveText('Show me how', { timeout: T });
    await show.click();
    // help for this page, in place: the page and the engine stay as they are (cold test minor 8)
    await expect(app(page).locator('.ph-help')).toContainText('Delivery shows each change');
    expect(new URL(page.url()).hash).toBe('#/delivery');
    await app(page).locator('[data-show-me-demo]').click();
    await expect.poll(() => new URL(page.url()).searchParams.get('frame'), { timeout: 60_000 }).toBe('see');
    expect(new URL(page.url()).searchParams.get('story')).toBe('delivery');
    await expect(page.getByTestId('story-spotlight')).toBeVisible({ timeout: T });
    await expect(app(page).locator('[data-show-me]')).toBeHidden();
  });
});
