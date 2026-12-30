// Cold test round 5, lane A (the draft and the temporary environment): each test reproduces a blocker the testers hit,
// with live polling on as a person has it (open() turns it off, which hid both).
import { type Page } from '@playwright/test';
import { test, expect, view, settled, LIVE } from './lib';

const SVC = 'payments-webhooks';
const EDIT = `#/services/${SVC}?edit=1`;
// the door a person takes: the service page's Edit, no environment in the address, the page polling live
const go = async (page: Page, hash: string) => { await page.goto(`?n=${Math.random().toString(36).slice(2)}${hash}`); await settled(page); };
const ready = (page: Page) => expect(view(page).locator(`.cb-room .iso-n[data-name="${SVC}"]`).last()).toBeVisible({ timeout: 30_000 });
const bar = (page: Page) => view(page).locator('[data-cb-bar]');
const addCache = async (page: Page) => { await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill(''); };
// whether leaving the page now asks first (a beforeunload listener cancels the event)
const warns = (page: Page) => page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented; });
// Try in a temporary environment, until it is ready
async function tryIt(page: Page) {
  await view(page).locator('[data-cb-preview]').click();
  const pv = view(page).locator('[data-cb-pv]');
  await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
  test.skip(!(await pv.count()), 'the host refused the preview');
  await expect(pv).toHaveAttribute('data-cb-pv', 'ready', { timeout: 60_000 });
}

test.describe('cold test round 5, lane A', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');

  test('r5 B1: reloading keeps the unpublished draft', async ({ page, context }) => {
    await go(page, EDIT); await ready(page);
    expect.soft(await warns(page), 'nothing to lose: leaving asks nothing').toBe(false);
    await addCache(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1');
    // R4-03: once the draft is kept in this browser a reload or a closed tab loses nothing, so leaving asks nothing
    await expect.poll(() => warns(page), 'the kept draft: a reload asks nothing').toBe(false);
    await page.reload(); await settled(page); await ready(page);
    await expect(bar(page), 'the draft came back after a reload').toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    // the testers' reload: the same address in a new tab (or the browser opened again), the publishes kept, the draft too
    await page.close();
    const again = await context.newPage();
    await go(again, EDIT); await ready(again);
    await expect(bar(again), 'the draft came back in a new tab').toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    await expect(view(again).locator(`[data-cb-conn="${SVC} uses cache"]`)).toHaveCount(1);
    // the environments read after the draft opened never swap it for another
    await again.waitForTimeout(6_000);
    await expect(bar(again)).toHaveAttribute('data-cb-bar', '1');
  });

  test('r4: starting a temporary environment adds nothing to Your changes', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1');
    await tryIt(page);
    // live ticks fold the preview's revision into the fleet: the draft is what the person made, no more and no less
    await page.waitForTimeout(6_000);
    await expect(bar(page), 'the draft still holds the one change (the cache with its connection, cold test 11 C17)').toHaveAttribute('data-cb-bar', '1');
    await expect(view(page).locator('[data-cf-review]'), 'and it can be published').toBeEnabled();
    // taken back out of the draft, the cache the preview runs never comes back into the drawing on its own
    await view(page).locator('[data-cb-mode="draft"]').click();
    for (let i = 0; i < 3 && (await bar(page).getAttribute('data-cb-bar')) !== '0'; i++) await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    expect(await warns(page), 'nothing left to publish: leaving asks nothing').toBe(false);
    await page.waitForTimeout(6_000);
    await expect(view(page).locator('.cb-room .iso-n[data-name="cache"]'), 'no block nobody added').toHaveCount(0);
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`), 'no connection nobody made').toHaveCount(0);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
  });

  test('r5 B2: a change only tried in a temporary environment is not the service\'s current state', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await tryIt(page);
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded', { timeout: 20_000 });
    await page.waitForTimeout(6_000);
    await expect(bar(page), 'the draft keeps the cache after the discard').toHaveAttribute('data-cb-bar', '1');
    await expect(view(page).locator('[data-cf-review]'), 'Review and publish stays enabled').toBeEnabled();
    // the service page: Uses lists what is published, never what was tried
    await page.evaluate((h) => { location.hash = h; }, `#/services/${SVC}`); await settled(page);
    await expect(view(page).locator('#svc-infra')).toBeVisible({ timeout: 20_000 });
    await page.waitForTimeout(4_000);
    await expect(view(page).locator('#svc-infra .rows a', { hasText: /^cache$/ }), 'Uses names no cache').toHaveCount(0);
    // edit mode offers the cache as a change again, and it publishes
    await page.evaluate((h) => { location.hash = h; }, EDIT); await settled(page); await ready(page);
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '1', { timeout: 20_000 });
    await expect(view(page).locator('[data-cf-review]')).toBeEnabled();
  });

  test('r5 B3: a temporary environment keeps its ID and end time across reloads and its link reopens it on its service', async ({ page, context }) => {
    test.setTimeout(240_000);
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await tryIt(page);
    // the status line names the environment and its end, written as every page writes a time: 24 hours, no AM or PM
    const said = async (p: Page) => {
      const st = view(p).locator('[data-cb-pv] .cb-pvst');
      await expect(st).toContainText(/preview-[a-z0-9]+/, { timeout: 30_000 });
      const t = (await st.textContent()) ?? '';
      return { env: t.match(/preview-[a-z0-9]+/)?.[0] ?? '', end: t.match(/ends ([^)]*)\)/)?.[1] ?? '' };
    };
    const first = await said(page);
    expect(first.end, 'the end in 24 hours').toMatch(/^\d{4}-\d\d-\d\d \d\d:\d\d$/);
    for (let i = 0; i < 2; i++) {
      await page.reload(); await settled(page); await ready(page);
      expect(await said(page), `reload ${i + 1}: the same environment and the same end`).toEqual(first);
    }
    // Delivery lists it with the same end, and its link names the service
    await page.evaluate(() => { location.hash = '#/delivery?focus=env:temporary'; }); await settled(page);
    const row = page.locator(`[data-tmp="${first.env}"]`);
    await expect(row).toHaveCount(1, { timeout: 30_000 });
    await expect(row, 'Delivery says the same end').toContainText(`expires ${first.end}`);
    const href = (await row.locator('[data-tmp-canvas]').getAttribute('href')) ?? '';
    expect(href).toContain(`#/services/${SVC}?edit=1&`);
    // the link in a new page reopens the same preview on its service
    const again = await context.newPage();
    await go(again, href);
    await expect(view(again).locator('h1').first()).toContainText(SVC, { timeout: 30_000 });
    expect(await said(again), 'the link reopens the same preview').toEqual(first);
    await expect(view(again).locator('[data-cb-pverr]'), 'never "ended or was discarded"').toHaveCount(0);
  });

  test('r5 C11, M6, r4 M19: the temporary environment says what it runs, how to read it and when the draft moved on', async ({ page }) => {
    test.setTimeout(180_000);
    await go(page, `${EDIT}&try=1`); await ready(page);
    const msg = view(page).locator('[data-cb-msg]');
    await expect(msg, 'the Try door says what to do first').toContainText('Add or change something');
    // cold test 12 C16: a service with no route is never promised something to open
    await expect(msg).toContainText('so you can check it');
    await addCache(page);
    // no route: said before it starts that it will have no address
    await expect(view(page).locator('[data-cb-noaddr]')).toContainText('no address');
    await expect(msg, 'the hint moved on with the change').not.toContainText('Add or change something');
    await tryIt(page);
    await expect(msg, 'ready, and the old hint is gone').toContainText('is ready');
    await expect(view(page).locator('[data-cb-pvruns]'), 'what it runs').toContainText('cache');
    // cold test 12 C16: what it runs is said in the temporary environment's name, never the service's environments
    await expect(view(page).locator('[data-cb-pvruns]')).toContainText(/ in preview-[a-z0-9]+/);
    await expect(view(page).locator('[data-cb-pvruns]')).not.toContainText(/ in (test|prod)\b/);
    // cold test 16 C12 (supersedes r8 M14): terminal commands wait under Details, and open there with their sentence
    await expect(view(page).locator('[data-cb-pvcli]')).toBeHidden();
    await view(page).locator('[data-cb-pvdetails] > summary').click();
    await expect(view(page).locator('[data-cb-pvcli]')).toContainText(/pacto fleet entity environment preview-[a-z0-9]+/);
    await expect(view(page).locator('[data-cb-pvstale]'), 'it runs the draft').toHaveCount(0);
    // Undo takes the change out of the draft: the preview says it no longer runs what the drawing shows
    await view(page).locator('[data-cb-mode="draft"]').click();
    for (let i = 0; i < 3 && (await bar(page).getAttribute('data-cb-bar')) !== '0'; i++) await view(page).getByRole('button', { name: 'Undo' }).click();
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    await expect(view(page).locator('[data-cb-pvstale]')).toContainText('none of these changes');
    // the change again plus another: Try again runs the draft as it is now and says so
    await addCache(page);
    await view(page).locator('[data-cb-pq]').fill('postgresql'); await view(page).locator('[data-cb-pal="off:postgresql"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    await expect(view(page).locator('[data-cb-pvupdate]')).toBeVisible({ timeout: 20_000 });
    // r8 C13: the button names what it does; r8 M13: the result names the environment that replaced the old one
    await expect(view(page).locator('[data-cb-pvupdate]')).toHaveText('Update the temporary environment to my draft');
    await view(page).locator('[data-cb-pvupdate]').click();
    await expect(view(page).locator('[data-cb-pvsaid]')).toHaveText(/^Updated: \S+ replaces \S+ and runs /, { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-pvruns]')).toContainText('postgresql');
    await expect(view(page).locator('[data-cb-pvstale]')).toHaveCount(0);
  });
  test('r5 C7: a to-do toast shows once and only for a to-do that was created', async ({ page }) => {
    test.setTimeout(420_000); // eleven page loads, each a full engine boot (past 25 s on a busy hosted runner)
    // every toast the page raises, across reloads (the page keeps its log in sessionStorage)
    await page.addInitScript(() => {
      // each toast once per time it shows: a toast raised again on the next page load is logged again
      let prev = '';
      new MutationObserver(() => { const t = document.querySelector('#toast:not([hidden])') as HTMLElement | null; const x = t?.innerText.trim() ?? ''; if (x && x !== prev) sessionStorage.setItem('r5c7', JSON.stringify([...JSON.parse(sessionStorage.getItem('r5c7') || '[]'), x])); prev = x; })
        .observe(document, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['hidden'] });
      // the testers' slow reads: while __miss is set, the delivery read of the environments fails, as a busy host's does
      // right after a page load (r5miss sets it from the load on)
      const w = window as unknown as { __miss?: boolean };
      w.__miss = sessionStorage.getItem('r5miss') === '1';
      let real: ((...a: unknown[]) => Promise<unknown>) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => (w.__miss && /^\/api\/delivery\/environments\b/.test(p) ? Promise.resolve({ status: 503, body: '{"code":"Unavailable","message":"busy"}', contentType: 'application/json' }) : real!(m, p, ...r))), set: (f) => { real = f; } });
    });
    const miss = (on: boolean) => page.evaluate((x) => { (window as unknown as { __miss?: boolean }).__miss = x; sessionStorage.setItem('r5miss', x ? '1' : ''); }, on);
    const todos = async () => (JSON.parse((await page.evaluate(() => sessionStorage.getItem('r5c7'))) || '[]') as string[]).filter((x) => x.startsWith('New to-do'));
    await go(page, EDIT); await ready(page);
    await addCache(page);
    await tryIt(page);
    // the preview's to-do is announced at most once, however many times the page loads while it runs
    const reload = async (h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await page.reload(); await settled(page); await page.waitForTimeout(6_000); };
    await page.waitForTimeout(6_000);
    for (const h of [EDIT, '#/', EDIT]) await reload(h);
    // a page load whose first read misses the preview never makes its to-do look new on the next read
    for (const h of [EDIT, '#/']) {
      await miss(true); await page.evaluate((x) => { location.hash = x; }, h); await page.reload(); await settled(page); await page.waitForTimeout(3_000);
      await miss(false); await page.evaluate(() => { location.hash = '#/delivery'; }); await settled(page); await page.waitForTimeout(5_000);
    }
    expect((await todos()).length, 'announced at most once').toBeLessThanOrEqual(1);
    // Home lists the to-do it announced, and the badge reads Home's count
    await reload('#/');
    const sum = page.locator('#mq-sum');
    await expect(sum).toBeVisible({ timeout: 20_000 });
    await expect(page.locator('#me-queue'), 'Home lists the preview to-do').toContainText('Your temporary environment is ready');
    for (let i = 0; i < 3; i++) {
      // the sum is read once its parts are in (aria-busy gone), by the figure it serves (data-fig-value), never its words
      // mid-read ("= …" read as NaN on a loaded runner)
      await expect(sum).not.toHaveAttribute('aria-busy', 'true', { timeout: 20_000 });
      const fig = Number(await sum.getAttribute('data-fig-value'));
      expect(fig, 'Home serves its count').not.toBeNaN();
      expect(Number(await page.locator('#nav-att').textContent()), 'the badge reads Home\'s count').toBe(fig);
      await page.waitForTimeout(2_500);
    }
    // discarded, it asks nothing: no to-do toast on any later page load
    await reload(EDIT); await ready(page);
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded', { timeout: 20_000 });
    const was = (await todos()).length;
    for (const h of ['#/', EDIT]) await reload(h);
    expect(await todos(), 'no to-do toast for a preview that was discarded').toHaveLength(was);
  });

  test('r5 M9: search says loading, never No match, while its data loads, and the header never shows placeholders', async ({ page }) => {
    await page.addInitScript(() => {
      // every text the person button shows from the first paint on
      const seen: string[] = ((window as unknown as { __who: string[] }).__who = []);
      new MutationObserver(() => { const b = document.querySelector('#user-btn') as HTMLElement | null; const x = b?.innerText.trim() ?? ''; if (b && seen[seen.length - 1] !== x) seen.push(x); })
        .observe(document, { subtree: true, childList: true, characterData: true });
      // the testers' slow host: the fleet search answers 4 s late
      let real: ((...a: unknown[]) => Promise<unknown>) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => (/^\/api\/fleet\/entities\b/.test(p) ? new Promise((ok) => setTimeout(ok, 4_000)).then(() => real!(m, p, ...r)) : real!(m, p, ...r))), set: (f) => { real = f; } });
    });
    await go(page, '#/');
    const who = page.locator('#user-btn');
    await expect(who, 'the signed-in person once the session answers').toContainText('Alice', { timeout: 30_000 });
    const shown = await page.evaluate(() => (window as unknown as { __who: string[] }).__who);
    expect(shown.filter((x) => /Menu|\?/.test(x)), 'never Menu or ? while loading').toEqual([]);
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('zzqq');
    const said = page.locator('#sres .sp-empty');
    await expect(said, 'loading while the search has not answered').toContainText('Loading services and teams', { timeout: 2_000 });
    await expect(said).not.toContainText('No match');
    await expect(said, 'no match once it answered').toContainText('No match for', { timeout: 15_000 });
  });

  test('r5 C8: the Connected toast closes when the connection is removed and never covers the drawing or the action bar', async ({ page }) => {
    for (const [w, h] of [[1280, 800], [1440, 900]]) {
      await page.setViewportSize({ width: w, height: h });
      await go(page, EDIT); await ready(page);
      await addCache(page);
      const t = page.locator('#toast');
      await expect(t).toContainText(`Connected: ${SVC} uses cache`);
      const box = (await t.boundingBox())!;
      expect(box.width, `${w}: never squeezed to a word a line`).toBeGreaterThanOrEqual(280);
      expect(box.x + box.width, `${w}: never clipped`).toBeLessThanOrEqual(w);
      for (const sel of ['.cb-stage', '.cb-bar', '.cb-side', '.cb-pal']) {
        const r = await view(page).locator(sel).first().boundingBox();
        if (!r) continue;
        const hit = box.x < r.x + r.width && box.x + box.width > r.x && box.y < r.y + r.height && box.y + box.height > r.y;
        expect(hit, `${w}: the toast covers ${sel}`).toBe(false);
      }
      // the connection removed: the toast that said it goes at once
      await view(page).locator('[data-cb-undo]').click();
      await expect(t, `${w}: gone with the connection`).toBeHidden({ timeout: 1_000 });
      for (let i = 0; i < 3 && (await bar(page).getAttribute('data-cb-bar')) !== '0'; i++) await view(page).locator('[data-cb-undo]').click();
      await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    }
  });

  test('r5 C14: Undo connect removes only the auto-made connection', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('cache'); await view(page).locator('[data-cb-pal="off:cache"]').click(); await view(page).locator('[data-cb-pq]').fill('');
    const list = view(page).locator('[data-cb-changes] li');
    // one change the person sees: the block with the connection it implies (cold test 11 C17)
    await expect(list).toHaveText([new RegExp(`^Add a cache (.* )?for ${SVC}`)]);
    // R12-25 (RC63): one undo control, and the toast carries no second one. Undo keeps one label (1a399f8ff4, one name per
    // control): while the auto-made connection is the last step its tooltip says it undoes the connection
    await expect(page.locator('#toast [data-toast-act]'), 'no second undo in the toast').toHaveCount(0);
    const undoConn = view(page).locator('[data-cb-undo]');
    await expect(undoConn).toHaveText('Undo');
    await expect(undoConn).toHaveAttribute('title', 'Undo the connection you just made');
    await undoConn.click();
    await expect(list, 'the block stays, unconnected').toHaveText([/^No service uses cache yet: use it in /]);
    await expect(view(page).locator('.cb-room .iso-n[data-name="cache"]')).toBeVisible();
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`)).toHaveCount(0);
    // then one Undo removes the block
    await view(page).locator('[data-cb-undo]').click();
    await expect(bar(page)).toHaveAttribute('data-cb-bar', '0');
    await expect(view(page).locator('.cb-room .iso-n[data-name="cache"]')).toHaveCount(0);
  });

  test('r10 B9, C8: the temporary environment is ready before publish and after every reload, its lines run full width, its actions stay in view and the first Discard ends it', async ({ page }) => {
    await go(page, EDIT); await ready(page);
    await page.waitForTimeout(20_000); // the tab's clock runs on before the person asks; each reload starts it at the epoch again
    await addCache(page);
    await tryIt(page);
    const pv = view(page).locator('[data-cb-pv]');
    for (let i = 0; i < 2; i++) {
      await page.reload(); await settled(page); await ready(page);
      await expect(pv, 'a reload keeps it ready, never starting again').toHaveAttribute('data-cb-pv', 'ready', { timeout: 15_000 });
    }
    const row = await view(page).locator('.cb-pvrow').evaluate((e) => e.getBoundingClientRect().width);
    const lines = await view(page).locator('.cb-pvrow > *').evaluateAll((es) => es.map((e) => e.getBoundingClientRect().width));
    expect(Math.min(...lines), 'no line of the row is a squeezed column').toBeGreaterThan(row * 0.9);
    expect(await view(page).locator('.cb-pvhead').evaluate((e) => getComputedStyle(e).position), 'the status and its actions stay in view').toBe('sticky');
    await expect(view(page).locator('.cb-pvhead [data-cb-discard]')).toBeEnabled();
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(pv, 'the first Discard ends it').toHaveCount(0, { timeout: 20_000 });
  });
});
