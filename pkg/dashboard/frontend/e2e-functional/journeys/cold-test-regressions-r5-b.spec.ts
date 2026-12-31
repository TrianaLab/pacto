// Cold test round 5, lane C (canvas interaction): each test reproduces a finding of
// docs/superpowers/plans/2026-12-16-builder-cold-test-5.md (and the round 4 findings it reopens) and fails on bace7c09d.
import { type Page } from '@playwright/test';
import { test, expect, open, view, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n:is([data-name="${prefix}"], [data-name="${prefix}-2"], [data-name="${prefix}-3"])`).last();
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/build/service/${SVC}?env=${ENV}`;
const ready = async (page: Page) => { await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 }); };
const centre = async (page: Page, prefix: string) => { const b = (await named(page, prefix).locator('use').boundingBox())!; return { x: b.x + b.width / 2, y: b.y + b.height / 2 }; };
// every point along every connection that lies off the models and their rings, and what a click there lands on
const lineHits = (page: Page) => page.evaluate(() => {
  const out: { key: string; x: number; y: number; top: string }[] = [];
  const svg = document.querySelector('.cb-stage svg.iso-svg')!.getBoundingClientRect();
  const off = [...document.querySelectorAll('.cb-stage .iso-n use, .cb-stage .iso-port, .cb-stage .iso-n g.pl rect')].map((e) => e.getBoundingClientRect());
  for (const g of document.querySelectorAll<SVGGElement>('.cb-stage g.iso-e[data-key][tabindex]')) {
    const p = g.querySelector('path.flw') as SVGPathElement, m = p.getScreenCTM(); if (!m) continue;
    const L = p.getTotalLength();
    for (let d = 6; d < L - 6; d += 3) {
      const q = p.getPointAtLength(d), x = m.a * q.x + m.c * q.y + m.e, y = m.b * q.x + m.d * q.y + m.f;
      if (x < svg.left + 4 || x > svg.right - 4 || y < svg.top + 4 || y > svg.bottom - 4) continue;
      if (off.some((r) => x > r.left - 4 && x < r.right + 4 && y > r.top - 4 && y < r.bottom + 4)) continue;
      const t = document.elementFromPoint(x, y);
      if (!t?.closest('svg.iso-svg')) continue; // an overlay of the stage (its controls) answers there
      out.push({ key: g.dataset.key!, x, y, top: t.closest('.iso-e[data-key], [data-hit]') ? 'edge' : t.closest('.iso-n') ? `block ${t.closest('.iso-n')!.getAttribute('data-name')}` : t.tagName });
    }
  }
  return out;
});

test.describe('cold test round 5, lane C', () => {
  test.skip(LIVE, 'the builder journeys draft in the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('r5 B5: a click on a connection selects it anywhere off the blocks and their names (r17 M2); Delete removes only it and Escape clears the selection', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'cache');
    const hits = await lineHits(page);
    expect(hits.length, 'the connections are drawn').toBeGreaterThan(10);
    expect(hits.filter((h) => h.top !== 'edge').map((h) => `${h.key} at ${Math.round(h.x)},${Math.round(h.y)}: ${h.top}`), 'a line takes a click everywhere off the models').toEqual([]);
    const key = (await room(page).locator('g.iso-e[data-key][tabindex]').evaluateAll((gs) => gs.map((g) => [g.getAttribute('data-key'), g.getAttribute('aria-label')])) as string[][]).find(([, a]) => a === `Connection: ${SVC} uses cache`)![0];
    const at = hits.filter((h) => h.key === key);
    await page.mouse.click(at[Math.floor(at.length / 2)].x, at[Math.floor(at.length / 2)].y);
    await expect(view(page).locator('[data-cb-edgewords]'), 'the connection is selected').toContainText(`${SVC} uses cache`);
    // the focus stays where it was (nothing on the drawing): Delete still removes what is selected
    await view(page).locator('.cb-side h2').click();
    await page.keyboard.press('Delete');
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`), 'the connection is gone').toHaveCount(0);
    await expect(named(page, 'cache'), 'the block stays').toBeVisible();
    await named(page, 'cache').locator('use').click();
    await expect(view(page).locator('.cb-side h2')).toContainText('cache');
    await page.keyboard.press('Escape');
    await expect(view(page).locator('.cb-side h2').first(), 'Escape clears the selection').toContainText('Your changes');
  });

  test('r5 B5: removing a block with connections says so and one Undo brings both back', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'cache');
    await named(page, 'cache').locator('use').click();
    await page.keyboard.press('Delete');
    await expect(named(page, 'cache')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-msg]')).toContainText(/Removed cache and its connection to payments-webhooks.*Undo/);
    await view(page).locator('[data-cb-undo]').click();
    await expect(named(page, 'cache')).toBeVisible();
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses cache"]`), 'the connection is back with the block').toHaveCount(1);
  });

  test('r5 M11: while a block is dragged the block under the pointer lights up', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'cache');
    await view(page).locator(`[data-cb-conn="${SVC} uses cache"]`).click();
    await view(page).getByRole('button', { name: 'Remove connection' }).click();
    const r = await centre(page, 'cache');
    await page.mouse.move(r.x, r.y); await page.mouse.down();
    const s = await centre(page, SVC);
    await page.mouse.move(s.x, s.y, { steps: 6 }); await page.mouse.move(s.x + 1, s.y + 1);
    await expect(named(page, SVC), 'the drop target is marked').toHaveClass(/\bdrop\b/);
    await expect(room(page).locator('.iso-tip'), 'no card covers it').toBeHidden();
    await page.mouse.up();
    await expect(room(page).locator('.iso-n.drop')).toHaveCount(0);
  });

  test('r5 C3 / r4 M10: a shared gateway stands on the entry side and its line points into the service', async ({ page }) => {
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${BUILD}&through=edge-gateway`); await ready(page);
    await expect(named(page, 'edge-gateway')).toBeVisible();
    const [g, s, w] = [await centre(page, 'edge-gateway'), await centre(page, SVC), await centre(page, 'payments-worker')];
    expect(g.y, 'the gateway stands with what calls the service, above it').toBeLessThan(s.y - 30);
    expect(Math.abs(g.y - w.y), 'never level with what the service calls').toBeGreaterThan(30);
    // every line at the gateway leaves it: its arrow ends at the other block
    const ends = await room(page).locator('g.iso-e[data-key][tabindex]').evaluateAll((gs) => gs.map((x) => { const p = x.querySelector('path.flw') as SVGPathElement, m = p.getScreenCTM()!, L = p.getTotalLength(), a = p.getPointAtLength(0), b = p.getPointAtLength(L); return { label: x.getAttribute('aria-label') ?? '', a: [m.a * a.x + m.c * a.y + m.e, m.b * a.x + m.d * a.y + m.f], b: [m.a * b.x + m.c * b.y + m.e, m.b * b.x + m.d * b.y + m.f] }; }));
    const gwLines = ends.filter((e) => e.label.includes('edge-gateway'));
    expect(gwLines.length).toBeGreaterThan(0);
    for (const e of gwLines) expect(Math.hypot(e.a[0] - g.x, e.a[1] - g.y), `${e.label} starts at the gateway`).toBeLessThan(Math.hypot(e.b[0] - g.x, e.b[1] - g.y));
  });

  test('r5 C15: an edit keeps every block where it stood; names are always drawn; the drawing re-fits but never below a readable size', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await page.waitForTimeout(400);
    const where = () => room(page).locator('.iso-n[data-key]').evaluateAll((gs) => Object.fromEntries(gs.map((g) => [g.getAttribute('data-key'), g.querySelector('use')!.getAttribute('transform')])));
    await pal(page, 'cache');
    await page.waitForTimeout(400);
    const before = await where();
    // removing the block placed first leaves every other one where it stood (it never moves up into the free place)
    await named(page, 'postgresql').locator('use').click();
    await view(page).locator('[data-cb-remove]').click();
    await pal(page, 'certificate');
    await page.waitForTimeout(400);
    const after = await where();
    for (const [k, t] of Object.entries(before)) if (!k.includes('postgresql') && after[k]) expect(after[k], `${k} stays where it stood`).toBe(t);
    expect(Object.keys(after).length).toBeGreaterThan(3);
    // every name is drawn (never hidden for want of room, at a low zoom or when something is selected)
    const hidden = () => room(page).locator('.iso-n[data-key]').evaluateAll((gs) => gs.filter((g) => { const p = g.querySelector('.pl'); return !p || getComputedStyle(p).display === 'none'; }).map((g) => g.getAttribute('data-name')));
    expect(await hidden(), 'every block shows its name').toEqual([]);
    await named(page, 'cache').locator('use').click();
    expect(await hidden(), 'with a block selected too').toEqual([]);
    await view(page).locator('[data-cb-pq]').fill('ca');
    expect(await hidden(), 'while the Add list is searched').toEqual([]);
    await view(page).locator('[data-cb-pq]').fill('');
    for (let i = 0; i < 6; i++) await room(page).locator('[data-z="0.8"]').click();
    expect(await hidden(), 'zoomed out').toEqual([]);
    // an edit frames the drawing again, never smaller than a readable scale
    const scale = () => room(page).locator('svg.iso-svg').evaluate((s) => { const r = s.getBoundingClientRect(), v = s.viewBox.baseVal, g = s.querySelector('g.vp')!.getAttribute('transform')!; const k = +(/scale\(([\d.]+)\)/.exec(g)?.[1] ?? 1); return Math.min(r.width / v.width, r.height / v.height) * k; });
    await pal(page, 'backup');
    await page.waitForTimeout(500);
    expect(await scale(), 'readable after the edit').toBeGreaterThanOrEqual(0.89);
  });

  test('r5 M12: a block dropped beside another, or near the zoom buttons, keeps its name', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    const svg = room(page).locator('svg.iso-svg');
    const drop = async (offering: string, x: number, y: number) => { await view(page).locator('[data-cb-pq]').fill(offering); const r = (await svg.boundingBox())!; await view(page).locator(`[data-cb-pal="off:${offering}"]`).dragTo(svg, { targetPosition: { x: x - r.x, y: y - r.y } }); await expect(named(page, offering)).toBeVisible(); };
    const w = await centre(page, 'payments-worker'), z = (await room(page).locator('[data-z="1.25"]').boundingBox())!;
    await drop('cache', w.x + 30, w.y + 70);
    await drop('postgresql', z.x - 60, z.y + 20);
    await page.waitForTimeout(400);
    for (const n of ['cache', 'postgresql']) {
      const plate = named(page, n).locator('.pl');
      await expect(plate, `${n} shows its name`).toBeVisible();
      const [p, ui] = [(await plate.boundingBox())!, (await room(page).locator('.zoom').boundingBox())!];
      expect(p.x + p.width <= ui.x || p.x >= ui.x + ui.width || p.y >= ui.y + ui.height || p.y + p.height <= ui.y, `the zoom buttons leave the name of ${n} free`).toBe(true);
    }
  });

  test('r5 C18 / r4 M3: at 1280x800 the bars wrap instead of clipping, the zoom buttons stay put and the review keeps Publish in view', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, BUILD); await ready(page);
    const zoom0 = (await room(page).locator('[data-z="1.25"]').boundingBox())!;
    await pal(page, 'postgresql');
    await page.waitForTimeout(300);
    const row = await page.evaluate(() => { const b = (s: string) => document.querySelector(s)!.getBoundingClientRect(); const r = b('[data-cf-review]'); return { reviewH: r.height }; });
    // the bar wraps to a second row rather than cut a control off: Review and publish may stand under Undo at 1280
    expect(row.reviewH, 'Review and publish on one line').toBeLessThan(40);
    const clipped = await page.evaluate(() => { const st = document.querySelector('.cb-room')!.getBoundingClientRect(); return [...document.querySelectorAll('.cb-room .iso-ui.tl .btn, .cb-room .cb-bar .btn')].filter((e) => { const r = e.getBoundingClientRect(); return r.width > 0 && (r.right > st.right + 1 || r.left < st.left - 1 || e.scrollWidth > e.clientWidth + 1); }).map((e) => e.textContent); });
    expect(clipped, 'no control is cut off').toEqual([]);
    const zoom1 = (await room(page).locator('[data-z="1.25"]').boundingBox())!;
    expect(Math.abs(zoom1.y - zoom0.y), 'the zoom buttons keep their place as the status changes').toBeLessThan(2);
    // the plan's refusal wraps inside the panel: the builder judges nothing itself (575c50a770 deleted its blockedOf, R15-forms).
    // A value not given yet is a hint (kit/validation pristine) until Review is pressed: Review stays enabled, opens nothing,
    // and the hint becomes the panel's alert, in words, whole
    await pal(page, 'http-route');
    // the hint and the press's alert stand beside Review and Try (kit/ChangeFlow pending, d6dd02a7b0), whatever block is selected
    await expect(view(page).locator('[role=status][data-pending] li').filter({ hasText: 'host is required' }).first(), 'a hint before any press').toBeVisible({ timeout: 20_000 });
    await expect(view(page).locator('[data-cf-pending-alert] li').filter({ hasText: 'host is required' }), 'no alert before the press').toHaveCount(0);
    await expect(view(page).locator('[data-cf-review]'), 'a value not given yet never disables Review').toBeEnabled();
    await view(page).locator('[data-cf-review]').click();
    const why = view(page).locator('[data-cf-pending-alert] li').filter({ hasText: 'host is required' }).first();
    await expect(why, 'Review moves it into the alert').toBeVisible({ timeout: 20_000 });
    await expect(page.locator('[data-cf-drawer] [data-cf-publish]'), 'and opens no review').toHaveCount(0);
    const cut = await why.evaluate((e) => { const r = e.getBoundingClientRect(), st = e.closest('ul')!.getBoundingClientRect(); return e.scrollWidth > e.clientWidth + 1 || r.right > st.right + 1 || r.right > innerWidth || getComputedStyle(e).whiteSpace === 'nowrap'; });
    expect(cut, 'the reason publishing would be refused shows whole').toBe(false);
    await named(page, 'http-route').locator('use').click();
    await page.keyboard.press('Delete');
    await view(page).locator('[data-cf-review]').click();
    const pub = page.locator('[data-cf-drawer] [data-cf-publish]');
    await expect(pub).toBeVisible({ timeout: 20_000 });
    const inView = await pub.evaluate((e) => { const r = e.getBoundingClientRect(); return r.bottom <= innerHeight && document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2) === e; });
    expect(inView, 'Publish stands at the bottom of the review, in view').toBe(true);
  });

  test('r4 M4: the protocol picker shows its whole value and the suggested host fits its button', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, '#/build/service?env=test'); await page.waitForSelector('[data-cb-start="scratch"]', { timeout: 30_000 });
    await view(page).locator('[data-cb-start="scratch"]').click();
    const sel = view(page).locator('.cb-ports select[aria-label="Protocol"]').first();
    await expect(sel).toBeAttached();
    const cut = await sel.evaluate((s) => { const shown = (s.nextElementSibling?.querySelector('[role="combobox"]') ?? s) as HTMLElement; return shown.scrollWidth > shown.clientWidth + 1 || /…/.test(shown.textContent ?? ''); });
    expect(cut, 'HTTP reads whole').toBe(false);
  });

  test('r5 M2 / r4 C5 C6: the Add list opens at its top, reads whole and says what each entry is', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('gateway');
    await page.waitForTimeout(300);
    expect(await view(page).locator('.cb-plist').evaluate((l) => l.scrollTop), 'the results open at their top').toBe(0);
    const team = view(page).locator('[data-cb-palsvc="api-gateway"]');
    const cut = await team.evaluate((b) => [...b.querySelectorAll('*')].filter((e) => (e as HTMLElement).scrollWidth > (e as HTMLElement).clientWidth + 1 || getComputedStyle(e).textOverflow === 'ellipsis' && (e as HTMLElement).scrollWidth > (e as HTMLElement).clientWidth).map((e) => e.textContent));
    expect(cut, 'the team reads whole').toEqual([]);
    await view(page).locator('[data-cb-pq]').fill('');
    await view(page).locator('details.cb-grp summary', { hasText: 'Data' }).click();
    const sums = await view(page).locator('details.cb-grp[open] [data-cb-pal]').evaluateAll((bs) => bs.map((b) => [b.getAttribute('data-cb-pal'), (b.querySelector('[data-cb-fact]') ?? b.querySelector('[data-cb-sum]'))?.textContent ?? '']));
    expect(sums.length).toBeGreaterThan(1);
    // one description per entry (builder round 10 C15): its summary, else the derived fact
    for (const [k, f] of sums) expect(f, `${k} says what it is`).not.toBe('');
    const cache = sums.find(([k]) => k === 'off:cache')?.[1], redis = sums.find(([k]) => k === 'off:redis')?.[1];
    expect(cache, 'cache and redis read different').not.toBe(redis);
  });

  test('r5 M3 M16 / r4 M17: the environment picker says it only picks what is shown, the connections list reads evenly and the tooltip covers no other block', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    // round 7 reworded "view only": the picker shows what runs in an environment and says where a publish reaches
    await expect(view(page).locator('.cb-envp')).toContainText('Showing what runs in');
    await expect(view(page).locator('[data-cb-envwhy]')).toContainText('A change you publish reaches');
    await pal(page, 'postgresql');
    const rows = await view(page).locator('[data-cb-conns] > li').evaluateAll((ls) => ls.map((l) => (l as HTMLElement).children.length + ':' + [...l.children].map((c) => getComputedStyle(c).display).join(',')));
    expect(new Set(rows).size, 'every row is laid out the same way').toBe(1);
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    await expect(view(page).locator('.cb-side h2').first(), 'a heading in plain words').not.toContainText(/Connection (uses|calls)/);
    await named(page, 'payments-router').locator('use').hover();
    const tip = room(page).locator('.iso-tip');
    await expect(tip).toBeVisible();
    const over = await page.evaluate(() => { const t = document.querySelector('.iso-tip')!.getBoundingClientRect(); return [...document.querySelectorAll('.cb-stage .iso-n[data-key]')].filter((g) => g.getAttribute('data-name') !== 'payments-router').filter((g) => [g.querySelector('use'), g.querySelector('.pl rect')].some((e) => { if (!e) return false; const r = e.getBoundingClientRect(); return r.width > 0 && t.left < r.right && r.left < t.right && t.top < r.bottom && r.top < t.bottom; })).map((g) => g.getAttribute('data-name')); });
    expect(over, 'the tooltip leaves every other block free').toEqual([]);
  });
});
