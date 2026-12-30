// Home, map, search, changes, glossary, live updates and the agent prompt (#600 M12b; use-cases.yaml UC-HOME,
// UC-MAP, UC-SEARCH, UC-CHECK-CHANGE, UC-GLOSSARY, UC-LIVE, UC-AGENT, UC-LEGACY-READS).
import { type Page } from '@playwright/test';
import POSITIONING from '../../src/lib/generated/positioning.json' with { type: 'json' };
import { test, expect, open, view, title, api, known, draws, pagesIfLong, settled, nodeAt, LIVE } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
// feedback 6: one read of the rail (key figures over the to do list) and the drawing, so a line that fills in above them
// between two reads never skews the comparison
// (the skeleton Home draws first has no key figures: wait for them)
const railBoxes = async (page: Page) => (await page.locator('#tiles').waitFor(), page).evaluate(() => ['#mapwrap > .fv-rail', '#tiles', '#me-queue', '#mapwrap .graph', '#mapwrap .fv-main'].map((s) => { const r = document.querySelector(s)!.getBoundingClientRect(); return { x: r.x, y: r.y, width: r.width, height: r.height }; }));
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();

test.describe('UC-HOME', () => {
  // maintainer finding 2026-12-23: in the To do rail the billing-cycles row under payments-batch drew its title a letter a
  // line ('b / i / l…') beside Why? and Fix the range of postgresql. At every width the row's words keep a readable column
  // (at least 8 characters a line, no word broken inside itself) and its actions sit beside them only when both fit.
  for (const w of [390, 1280, 1440, 2000]) {
    test(`[UC-HOME] edge: a To do row's words keep a readable column beside its actions (${w})`, async ({ page }) => {
      test.skip(LIVE, 'billing-cycles and payments-batch are the browser demo’s');
      await page.setViewportSize({ width: w, height: 900 });
      await open(page, '#/');
      const row = view(page).locator('.mq-i[data-att="fix:checks:billing-cycles:lifecycle"]');
      for (const more of await view(page).locator('.mq-more button').all()) if (!(await row.count())) await more.click();
      await expect(row).toBeVisible();
      await expect(row.locator('.mq-acts')).toContainText('Fix the range of postgresql');
      const bad = await row.evaluate((li) => {
        const out: string[] = [];
        for (const el of li.querySelectorAll<HTMLElement>('.mq-t, .mq-why')) {
          const r = document.createRange(); r.selectNodeContents(el);
          const lines = new Set([...r.getClientRects()].filter((x) => x.width > 0.5).map((x) => Math.round(x.top))).size;
          const n = (el.textContent ?? '').trim().length;
          if (lines > 2 && n / lines < 8) out.push(`${el.textContent}: ${lines} lines for ${n} characters`);
        }
        const m = li.querySelector('.mq-main')!.getBoundingClientRect(), a = li.querySelector('.mq-acts')!.getBoundingClientRect();
        if (a.top < m.bottom - 2 && m.width < 120) out.push(`actions beside a ${Math.round(m.width)}px text column`);
        return out;
      });
      expect(bad).toEqual([]);
    });
  }
  test('[UC-HOME] edge: the List fold pages its services when they pass one table page (50), and the page numbers go with the pager', async ({ page }) => {
    await open(page, '#/?group=team');
    const fold = view(page).locator('#ov-list');
    await fold.locator(':scope > summary').click();
    const rows = await fold.locator('table tbody tr').count();
    expect(rows, 'the table draws its first page').toBeGreaterThan(0);
    // the demo's fleet fits one page, so no page number is drawn; a larger fleet numbers its pages beside the pager
    if (rows < 50) await expect(fold.locator('button[aria-label^="Page "]'), 'a fleet that fits one page draws no page numbers').toHaveCount(0);
    await pagesIfLong(page, fold);
  });
  test('[UC-HOME] happy: Home leads with what there is to do, in Decide, Fix and Review, with real work', async ({ page }) => {
    await open(page, '#/');
    await expect(view(page).locator('#home-lead')).toHaveText(/^\d+ things? to do for team \S+\. Your team page$/) /* round 11: the lead names the team as every page does and links its page */;
    for (const h of ['Decide', 'Fix', 'Review']) await expect(view(page).locator('#me-queue h3', { hasText: h })).toBeVisible();
    await expect(view(page), 'alice has real work (the rich demo)').not.toContainText('Nothing to fix');
    for (const g of ['team', 'env']) { await open(page, `#/?group=${g}`); await expect(view(page)).toContainText(g === 'team' ? 'Teams by attention' : 'Environments'); }
  });
  // the purpose line ends with the two doors (pkg/positioning through lib/generated/positioning.json): each a link to its
  // own guide, on every Home variant, the same words the CLI, the docs and the story's opening say
  test('[UC-HOME] happy: the purpose line ends with the two doors', async ({ page }) => {
    for (const h of ['#/', '#/?group=team', '#/?fold=externals', '#/?show=payments']) {
      await open(page, h);
      const doors = view(page).locator('p.purpose a[data-door]');
      await expect(doors).toHaveCount(POSITIONING.doors.length);
      for (const [i, d] of POSITIONING.doors.entries()) { await expect(doors.nth(i)).toHaveText(d.label); await expect(doors.nth(i)).toHaveAttribute('href', d.url); }
    }
  });
  test('[UC-HOME] edge: the Problems lens is the one way to narrow to problems, in normal and full screen, and an unknown drill is honest', async ({ page }) => {
    await open(page, '#/');
    // R13-18 (RC32): one control per narrowing: no Only problems beside the Problems lens, and Gaps only is a Show choice
    await expect(view(page).getByRole('button', { name: 'Only problems' })).toHaveCount(0);
    const op = view(page).locator('[data-lens-pick="problems"]');
    await expect(op).toBeVisible();
    const cv = view(page).locator('#mapwrap canvas#cv');
    await expect(cv).toBeVisible();
    const before = await cv.screenshot(); await op.click();
    await expect(op).toHaveAttribute('aria-pressed', 'true');
    await expect(page).toHaveURL(/[?&]lens=problems/);
    await expect.poll(async () => Buffer.compare(await cv.screenshot(), before) !== 0, { message: 'the map redraws with what has no problem dimmed' }).toBe(true);
    // an old Only problems link reads as the lens
    await open(page, '#/?only=1');
    await expect(view(page).locator('[data-lens-pick="problems"]')).toHaveAttribute('aria-pressed', 'true');
    // full screen keeps every narrowing control
    await open(page, '#/?full=1');
    for (const sel of ['[data-lens-pick="problems"]', '#kpi-gaps']) await expect(view(page).locator(sel), `${sel} in full screen`).toHaveCount(1);
    await draws(page, '#/?drill=checks%3Ano-such-e2e%3Aruntime');
  });
  // #600 M16 phase 6: Home draws the whole fleet in 2D, grouped by domain, team or environment, with the to do list above
  // it (direction A: beside the key figures); clicking a node filters the list to it and offers its page, the drawing opens that service in 3D and Whole
  // fleet leads back
  test('[UC-HOME] edge: clicking a node filters the list to it, offers Open <service> and Whole fleet leads back to 2D', async ({ page }) => {
    for (const h of ['#/', '#/?group=team']) {
      await open(page, h);
      const st = page.locator('#mapwrap .graph > .iso-stage'), cv = page.locator('#mapwrap canvas#cv');
      await expect(cv, `${h} draws the fleet in 2D`).toBeVisible();
      await expect(st, `${h} draws no 3D of the whole fleet`).toHaveCount(0);
      const [q, g] = [await page.locator('#me-queue').boundingBox(), await page.locator('#mapwrap .graph').boundingBox()];
      expect(q && g && q.x + q.width <= g.x + 1, `${h} the list sits in the rail beside the map (feedback 6)`).toBe(true);
      const name = (await page.locator('#me-queue #mq-fix ~ ol .mq-t b').first().innerText()).trim();
      // bring the drawing into view before clicking a node
      await page.locator('#mapwrap .graph').scrollIntoViewIfNeeded();
      const at = await nodeAt(page, name);
      await page.mouse.click(at.x, at.y); // 1
      const pick = page.locator('#me-queue [data-mq-pick]');
      await expect(pick, `${h} the list names the node`).toContainText(new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')} · \\d+ of the \\d+`));
      await expect(pick.locator('a[data-open]')).toHaveText(`Open ${name}`);
      for (const b of await page.locator('#me-queue .mq-i .mq-t b').allInnerTexts()) expect(b, `${h} the list holds only ${name}`).toBe(name);
      await expect(page.locator('#mapwrap')).toHaveAttribute('data-focus', name);
      await pick.locator('[data-back]').click();
      await expect(st, `${h} the way back leaves the 3D`).toHaveCount(0);
      await expect(cv, `${h} the 2D map is back`).toBeVisible();
      await expect(pick).toHaveCount(0);
    }
  });
  // meMap: the to do list sits above the map beside the key figures (direction A), whatever answers first; each reload holds back a
  // different read (the session's teams, the attention list, the map, the delivery decisions) at the engine's entry point
  test('[UC-HOME] edge: the key figures and the to do list stay in the rail beside the map, whatever answers first', async ({ page }) => {
    test.slow(); // five cold loads (or one per picker option): past the default budget on a loaded CI runner
    await page.addInitScript(() => {
      const slow = [/^\/api\/me\b/, /^\/api\/fleet\/attention\b/, /^\/api\/fleet\/map\b/, /^\/api\/delivery\b/][(() => { try { return +(sessionStorage.getItem('wfy-n') || 0) % 5; } catch { return 4; } })()];
      let real: ((...a: unknown[]) => unknown) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => (slow?.test(p) ? new Promise((ok) => setTimeout(ok, 1200)) : Promise.resolve()).then(() => real!(m, p, ...r))), set: (f) => { real = f; } });
    });
    for (let n = 0; n < 5; n++) {
      await page.goto('about:blank');
      await open(page, '#/');
      await page.evaluate((i) => sessionStorage.setItem('wfy-n', String(i + 1)), n);
      const q = page.locator('#me-queue');
      await expect(q.getByRole('heading', { name: /^To do/ }), `reload ${n}: the to do list is on the page`).toBeAttached();
      await expect(page.locator('#wfy'), `reload ${n}: no second Waiting for you on top`).toHaveCount(0);
      // measured once both are drawn: the map draws after its own read, which this reload may hold back
      await expect(page.locator('#mapwrap .graph'), `reload ${n}: the map is drawn`).toBeVisible({ timeout: 30_000 });
      // measured at once, the held-back read still out: the rail keeps its floor while it reads, so the layout never waits on it
      const [rl, k, q2, g] = await railBoxes(page);
      expect(k.y + k.height <= q2.y + 1 && Math.abs(k.x - q2.x) < 2, `reload ${n}: the key figures top the rail, the to do list under them (${JSON.stringify([k, q2])})`).toBe(true);
      expect(rl.x + rl.width <= g.x + 1, `reload ${n}: the drawing sits beside the rail (${JSON.stringify([rl, g])})`).toBe(true);
    }
  });
});

// maintainer preview 2026-12-04, laid out again by direction A (2026-12-15): the to do list sits above the map beside the
// key figures, whatever order the reads land in:
// a first /api/me that fails (an engine still starting) or answers late never opens Home on the whole fleet's layout,
// where the queue moves on top and the map needs a long scroll
test.describe('UC-HOME layout', () => {
  // #600 M16 phase 13d: a page that fits the screen fills it exactly (the shell is the viewport tall); the screen-reader
  // only text that follows the app (#live-sum) once added one pixel of page scroll on every such page
  // the full-screen map (13e) is the map alone and the screen tall: it once scrolled by the list and the fold under it
  test('[UC-HOME] edge: a page that fits the screen adds no page scroll, not even one pixel', async ({ page }) => {
    for (const vp of [{ width: 1280, height: 800 }, { width: 1440, height: 900 }]) {
      await page.setViewportSize(vp);
      for (const r of ['#/services/no-such-service', '#/?full=1']) {
        await open(page, r);
        await expect(title(page)).toBeVisible();
        await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight - innerHeight), { message: `scroll height of ${r} at ${vp.width}x${vp.height}` }).toBe(0);
      }
    }
  });
  // feedback 6 (2026-12-17): the actions live in the left rail beside the drawing, the drawing starts above the fold at
  // 1280x800, and below 1180px the rail stacks above the drawing
  test('[UC-HOME] happy: the rail and the drawing share a row at 1280 and 1440, and stack below 1180', async ({ page }) => {
    for (const vp of [{ width: 1280, height: 800 }, { width: 1440, height: 900 }, { width: 1100, height: 800 }]) {
      await page.setViewportSize(vp);
      await open(page, '#/');
      await expect(page.locator('#me-queue')).toBeVisible();
      await expect(page.locator('#mapwrap .graph')).toBeVisible();
      const [rl, , , g, m] = await railBoxes(page);
      const at = `${vp.width}x${vp.height} ${JSON.stringify([rl, g])}`;
      if (vp.width > 1180) {
        expect(rl.x + rl.width <= g.x + 1 && Math.abs(rl.y - m.y) < 2, `the rail and the drawing share a row at ${at}`).toBe(true);
        expect(g.y + 120, `the drawing starts above the fold at ${at}`).toBeLessThan(vp.height);
      } else expect(rl.y + rl.height <= m.y + 1, `the rail stacks above the drawing at ${at}`).toBe(true);
    }
  });
  // maintainer finding 2026-12-26: the To do rail ran far below the map and left a hole under it. Side by side, the map's
  // column runs the rail's height and the map travels in it: scrolled to the rail's foot, the map is still beside it, whole
  for (const vp of [{ width: 1280, height: 800 }, { width: 1440, height: 900 }, { width: 1920, height: 1080 }]) {
    test(`[UC-HOME] edge: the map stays beside the To do rail down to its last row, no hole under it (${vp.width})`, async ({ page }) => {
      await page.setViewportSize(vp);
      await open(page, '#/');
      await expect(page.locator('#me-queue')).toBeVisible();
      await expect(page.locator('#mapwrap .graph')).toBeVisible();
      // the rail grows as its reads land (the demo's queue runs past the map): the map's column follows it to its foot
      await expect(page.locator('#me-queue .mq-i').first()).toBeVisible();
      await expect.poll(async () => { const [rl, , , , m] = await railBoxes(page); return Math.round(Math.abs(rl.y + rl.height - (m.y + m.height))); }, { message: "the map's column ends with the rail" }).toBeLessThan(2);
      await page.evaluate(() => { const r = document.querySelector('#mapwrap > .fv-rail')!.getBoundingClientRect(); scrollBy(0, r.bottom - innerHeight + 8); });
      const g = await page.locator('#mapwrap .graph').evaluate((e) => { const r = e.getBoundingClientRect(); return { top: r.top, bottom: r.bottom }; });
      expect(g.top >= 0 && g.bottom <= vp.height, `the map is whole on screen beside the rail's foot (${JSON.stringify(g)} in ${vp.height})`).toBe(true);
    });
  }
  for (const [name, wrap] of [['answers late', 'late'], ['fails once', 'fail']] as const) {
    test(`[UC-HOME] edge: the queue stays in the rail beside the map, under the key figures, when /api/me ${name}`, async ({ page }) => {
      await page.addInitScript((mode) => {
        let n = 0;
        const iv = setInterval(() => {
          const s = (window as unknown as { __pactoServe?: ((...a: unknown[]) => Promise<unknown>) & { w?: 1 } }).__pactoServe;
          if (!s || s.w) return;
          const w = Object.assign(async (m: string, p: string, ...r: unknown[]) => {
            if (/^\/api\/me(\?|$)/.test(p) && n++ === 0) { if (mode === 'fail') throw new Error('the engine is starting'); await new Promise((res) => setTimeout(res, 2500)); }
            return s(m, p, ...r);
          }, { w: 1 as const });
          (window as unknown as { __pactoServe: unknown }).__pactoServe = w;
          clearInterval(iv);
        }, 2);
      }, wrap);
      await open(page, '#/');
      const q = page.locator('#me-queue'), g = page.locator('#mapwrap .graph');
      await expect(q).toBeVisible();
      await expect(g).toBeVisible();
      const [rl, kb, qb, , mb] = await railBoxes(page);
      expect(kb.y + kb.height <= qb.y + 1 && rl.x + rl.width <= mb.x + 1 && Math.abs(rl.y - mb.y) < 2, `the rail holds the key figures over the queue, level with the drawing (${JSON.stringify([rl, kb, qb, mb])})`).toBe(true);
      await expect(page.locator('#wfy'), 'no Waiting for you above the map').toHaveCount(0);
    });
  }
});

// maintainer preview 2026-12-04: the security issues are reachable from Home: the critical advisory takes the oldest row
// of Now and leads to its page, and the Security lens says what the evidence holds
test.describe('UC-SECURITY-LENS from Home', () => {
  test('[UC-SECURITY-LENS] happy: Home names the critical advisory and opens it', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#sec-lens').click();
    const bar = page.locator('#modebar');
    await expect(bar).toContainText(/open advisor/);
    await bar.locator('a[href^="#/vulnerabilities/"]').first().click();
    await expect(page).toHaveURL(/#\/vulnerabilities\/CVE-/);
    await open(page, '#/?show=all&lens=security');
    await expect(page.locator('#modebar')).toContainText(/open advisor/);
    await expect(page.locator('#modebar')).not.toContainText('reads no vulnerability source');
  });
});

// 13e: an attention item names its service's owner, so the unowned lens keeps only the services that declare none
test.describe('UC-HOME unowned', () => {
  test('[UC-HOME] edge: the unowned lens lists only the services that declare no owner', async ({ page }) => {
    await open(page, '#/?show=all&lens=unowned');
    const fold = view(page).locator('#ov-needs');
    await fold.locator('> summary').click();
    // RC12: under the lens the fold counts and lists one population, the findings of no owner (findings.unowned)
    // one figure, one place (2026-12-29): the fold names what it holds; its list (findings.unowned) counts it inside
    await expect(fold.locator('> summary')).not.toContainText(/\d/);
    await expect(fold.locator('.prob-row', { hasText: 'payments-worker' }), 'an owned service is no unowned one').toHaveCount(0);
  });
  // cold test 12 C4: the List fold says whom its count is over
  test('[UC-HOME] edge: the list says whom it searches over', async ({ page }) => {
    await open(page, '#/');
    // text diet (2026-12-29): the Showing chip names the scope; the fold says what it is, not the scope again
    await expect(view(page).locator('#ov-list [data-ov-count]')).toHaveText('fine search');
  });
});

test.describe('UC-MAP', () => {
  test('[UC-MAP] happy: full screen draws the same 2D fleet map, and each Group by draws its groups', async ({ page }) => {
    // Home's own bar groups by Domain, Team and Environment, the same three full screen offers
    await open(page, '#/');
    for (const g of ['domain', 'team', 'env']) await expect(page.locator(`#seg-group [data-v="${g}"]`), `Group by ${g} on Home`).toBeVisible();
    await open(page, '#/?full=1');
    const cv = page.locator('#mapwrap.fleet-view canvas#cv');
    await expect(cv).toBeVisible();
    await expect(page.locator('#mapwrap .iso-stage'), 'no 3D of the whole fleet').toHaveCount(0);
    await expect(page.locator('#ov-cov, #map-list'), 'full screen is the map alone').toHaveCount(0);
    for (const g of ['team', 'env', 'domain']) {
      await page.locator(`#seg-group [data-v="${g}"]`).click();
      await expect(page.locator('#mapwrap')).toHaveAttribute('data-group', g === 'env' ? 'environment' : g);
      await expect(cv).toBeVisible();
    }
    await expect(page.locator('#summary'), 'no stats strip over the drawing').toHaveCount(0);
    await expect(page.locator('#seg-group [data-v="cluster"]'), 'no Cluster grouping').toHaveCount(0);
    // grouped by environment, each environment holds its clusters
    const m = await api(page, 'GET', '/api/fleet/map?groupBy=environment');
    const subs = ((m.body as { groups?: { kind: string; subs?: { label?: string; key: string }[] }[] }).groups ?? []).filter((x) => x.kind === 'environment').flatMap((x) => x.subs ?? []);
    expect(subs.length, 'environments carry their clusters').toBeGreaterThan(0);
    expect(subs.some((x) => /domain/i.test(x.label ?? '')), 'an environment nests clusters, not domains').toBe(false);
    const n = await api(page, 'GET', '/api/fleet/neighborhood?key=service:payments-service'); expect(n.status).toBeLessThan(500);
  });
  // #600 M15t: 3D is the detail level of one service. A search hit on Home swaps the 2D map for the isometric
  // neighbourhood the service page draws (same models, same range labels), with Whole fleet › domain › service.
  test('[UC-MAP] edge: searching a service on Home opens its 3D neighbourhood, and Whole fleet returns to 2D', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#q').fill('payments-service');
    await page.locator('#q-list [role=option]', { hasText: 'payments-service' }).first().click();
    const st = page.locator('#mapwrap .graph > .iso-stage');
    await expect(st, 'the focus is the isometric neighbourhood').toBeVisible();
    await expect(st.locator('.iso-crumb')).toHaveText(/^Whole fleet › \S+ › payments-service$/);
    await expect(page.locator('#me-queue [data-mq-pick]'), 'the list names the service and offers its page').toContainText(/^payments-service · \d+ of the \d+Open payments-service/);
    await expect(page.locator('#modebar [data-hops]'), 'no 2D hop control').toHaveCount(0);
    const home = await st.locator('g.iso-n').count();
    const labels = (await st.locator('.iso-e .lb text').allTextContents()).sort();
    expect(labels.some((l) => /^accepts /.test(l)), 'each call carries the range it accepts').toBe(true);
    await expect(page.locator('#ladder'), 'the 2D controls step aside').toHaveCount(0);
    await st.locator('[data-iso-up]').click();
    await expect(st, 'Whole fleet leaves the focus').toHaveCount(0);
    await expect(page.locator('#mapwrap canvas#cv'), 'the 2D map is back').toBeVisible();
    // the service page embeds the same fleet view focused on it: the same models and the same conduit labels
    await open(page, '#/services/payments-service');
    const fig = view(page).locator('#mapwrap.fleet-view .iso-stage');
    await expect(fig).toBeVisible();
    await expect(view(page).locator('#mapwrap')).toHaveAttribute('data-focus', 'payments-service');
    expect(await fig.locator('g.iso-n').count(), 'the same models').toBe(home);
    expect((await fig.locator('.iso-e .lb text').allTextContents()).sort()).toEqual(labels);
  });
  // #600 M15t: the service page draws only that service, in 3D, with the same controls; Group by groups its
  // neighbourhood, and its way up leads to Home's 2D map, never to a 3D of the whole fleet
  test('[UC-MAP] edge: a service page draws its 3D neighbourhood, Group by groups it and Home is the way up', async ({ page }) => {
    await open(page, '#/services/payments-service');
    const wrap = view(page).locator('#mapwrap.fleet-view'), st = wrap.locator('.graph > .iso-stage');
    await expect(st).toBeVisible();
    await expect(wrap.locator('canvas'), 'no 2D map on a service page').toHaveCount(0);
    await view(page).locator('#seg-group [data-v="team"]').click();
    await expect(page).toHaveURL(/#\/services\/payments-service\?.*group=team/);
    await expect(wrap).toHaveAttribute('data-group', 'team');
    await expect(wrap, 'the focus holds through a new grouping').toHaveAttribute('data-focus', 'payments-service');
    await expect(st.locator('.iso-crumb')).toHaveText(/^Home › /);
    await st.locator('[data-iso-up]').click();
    await expect(page).toHaveURL(/#\/(\?|$)/);
    await expect(view(page).locator('#mapwrap canvas#cv'), 'Home draws the fleet in 2D').toBeVisible();
  });
  // #600 M15n leftover (d): a focus on an inferred service draws its neighbourhood from what Pacto observed
  test('[UC-MAP] edge: a focus on an inferred service draws its observed neighbourhood instead of opening its page', async ({ page }) => {
    await open(page, '#/');
    const inf = await api(page, 'GET', '/api/fleet/entities?kinds=service&declaration=inferred&limit=1');
    const name = (inf.body as { entities?: { label: string }[] }).entities?.[0]?.label;
    test.skip(!name, 'the demo has no inferred service');
    await open(page, `#/?focus=${encodeURIComponent(name!)}`);
    await expect(page.locator('#mapwrap')).toHaveAttribute('data-focus', name!);
    await expect(page).toHaveURL(/#\/(\?|$)/);
  });
  test('[UC-MAP] edge: the neighbourhood of an unknown entity is refused, never invented', async ({ page }) => {
    await open(page, '#/?full=1');
    const n = await api(page, 'GET', '/api/fleet/neighborhood?key=service:no-such-e2e');
    expect(n.status >= 400 || !JSON.stringify(n.body).includes('"no-such-e2e"') || /not found|unknown/i.test(JSON.stringify(n.body))).toBe(true);
  });
});

test.describe('UC-FEED', () => {
  test('[UC-FEED] happy: the old feed address opens the Audit log, which lists the changes', async ({ page }) => {
    await open(page, '#/feed');
    await expect(page).toHaveURL(/#\/audit/);
    await expect(title(page)).toHaveText('Audit log');
    const f = await api(page, 'GET', '/api/fleet/feed'); expect(f.status).toBe(200);
  });
  test('[UC-FEED] edge: an address nothing answers says Page not found, with search', async ({ page }) => {
    await open(page, '#/nowhere-e2e');
    await expect(title(page)).toHaveText('Page not found');
    await expect(view(page).getByRole('button', { name: 'Search for it' })).toBeVisible();
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] happy: the palette finds a service by prefix and opens it', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await expect(box).toBeVisible();
    await box.pressSequentially('payments-se', { delay: 40 });
    // the service itself, which the server's search adds to the list as the typing pauses
    const hit = page.locator('#sres [role=option][data-h="#/services/payments-service"]');
    await expect(hit).toBeVisible();
    await hit.click(); await settled(page);
    await expect(page).toHaveURL(/payments-service/);
  });
  test('[UC-SEARCH] happy: the palette names a Stage by its service and environment and opens its page', async ({ page }) => {
    await open(page, '#/');
    const env = await api(page, 'GET', '/api/delivery/environments');
    const s = ((env.body?.environments ?? []) as { service?: string; environment: string }[]).find((r) => r.service);
    expect(s, 'the demo delivers at least one service through a Stage').toBeTruthy();
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially(`Stage ${s!.service}`, { delay: 30 });
    const hit = page.locator('[role=option]').filter({ hasText: `Stage ${s!.service} ${s!.environment}` }).first();
    await expect(hit).toBeVisible();
    await hit.click(); await settled(page);
    await expect(page).toHaveURL(new RegExp(`#/stages/${encodeURIComponent(s!.service!)}/${encodeURIComponent(s!.environment)}$`));
  });
  test('[UC-SEARCH] happy: the palette finds an advisory by its id and opens its page (M15l)', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially('CVE-2026-48213', { delay: 30 });
    const hit = page.locator('[role=option]').filter({ hasText: 'CVE-2026-48213' }).first();
    await expect(hit).toBeVisible();
    await hit.click(); await settled(page);
    await expect(page).toHaveURL(/#\/vulnerabilities\/CVE-2026-48213$/);
  });
  test('[UC-SEARCH] edge: a query matching nothing says so', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially('zzzz-no-such-thing-e2e', { delay: 20 });
    await expect(page.locator('[role=dialog]:visible, .pal:visible').first()).toContainText(/no match|nothing|no result|not found/i);
  });
});

test.describe('UC-CHECK-CHANGE', () => {
  test('[UC-CHECK-CHANGE] happy: checking a change shows who it breaks, with verdicts', async ({ page }) => {
    await open(page, '#/services/payments-service/changes?compare=2.1.2..2.1.3');
    await expect(view(page)).toContainText(/Who does .* break/);
    const r = await api(page, 'POST', '/api/fleet/impact', { serviceKey: 'service:payments-service' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeLessThan(500);
  });
  test('[UC-CHECK-CHANGE] edge: the impact of an unknown revision is refused and the old Changes address opens a service picker that lands on the Changes tab', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'POST', '/api/fleet/impact', { fromRevisionKey: 'rev:no-such', toRevisionKey: 'rev:no-such-2' });
    expect(r.status >= 400 || /not found|unknown|refus/i.test(JSON.stringify(r.body)), JSON.stringify(r.body).slice(0, 200)).toBe(true);
    await open(page, '#/changes?svc=payments-service');
    await expect(page, 'a service named lands on its Changes').toHaveURL(/#\/services\/payments-service\/changes/);
    // #706 4.1: no service named opens the picker, never Home; a pick lands on that service's Changes tab
    await open(page, '#/changes');
    await expect(page).toHaveURL(/#\/changes$/);
    await expect(view(page).locator('h1')).toHaveText('Changes');
    await view(page).locator('#chg-q').fill('payments-service');
    await view(page).locator('#chg-o0[data-chgv="payments-service"]').click();
    await expect(page, 'a pick lands on its Changes tab').toHaveURL(/#\/services\/payments-service\/changes/);
  });
});

test.describe('UC-GLOSSARY', () => {
  test('[UC-GLOSSARY] happy: the glossary defines terms, in a dialog over the page', async ({ page }) => {
    await open(page, '#/glossary'); // open waits for the engine's boot, which a loaded runner takes longer than 10 s for
    const d = dialog(page);
    await expect(d.locator('h2')).toHaveText('Glossary', { timeout: 10_000 });
    await expect(d.locator('dt').first()).toBeVisible({ timeout: 3000 });
  });
  test('[UC-GLOSSARY] edge: a term link on a page opens its definition', async ({ page }) => {
    await open(page, '#/offerings/postgresql?tab=built');
    const t = view(page).locator('dfn').first();
    await expect(t).toBeVisible(); await t.hover();
    await expect(page.locator('[role=tooltip]:visible, #tip:visible').first()).toBeVisible();
  });
});

test.describe('UC-LIVE', () => {
  test('[UC-LIVE] happy: the page says as-of and refresh answers', async ({ page }) => {
    await open(page, '#/');
    await expect(page.locator('.asof-t, [data-asof]').first()).toBeVisible();
    const r = await api(page, 'POST', '/api/refresh'); expect(r.status).toBeLessThan(500);
  });
  test('[UC-LIVE] edge: with live polling on the page keeps its open panel through a tick', async ({ page }) => {
    await page.goto('?n=live#/'); await settled(page);
    await page.waitForTimeout(11_000);
    await expect(title(page)).toBeVisible();
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] happy: the agent prompt names real MCP tools and the Code view opens', async ({ page }) => {
    await open(page, '#/golden-paths/http-service');
    await view(page).getByRole('button', { name: /^Ask an agent/ }).first().click();
    const ta = page.locator('.apdrawer textarea, [role=dialog] textarea').filter({ visible: true }).first();
    await expect(ta).toBeVisible();
    expect(await ta.inputValue(), 'the prompt names an MCP tool').toMatch(/pacto_[a-z_]+/);
    await page.keyboard.press('Escape');
    await open(page, '#/build/advanced');
    await expect(view(page).getByLabel('Platform map declarations, YAML')).toHaveValue(/ladders|environments/);
  });
  test('[UC-AGENT] edge: no prompt names a tool that does not exist', async ({ page }) => {
    await open(page, '#/delivery');
    const text = await page.locator('body').innerText();
    for (const t of ['pacto_platform_blocks', 'pacto_delivery_stages', 'pacto_ladder_plan']) expect(text, `${t} is not a real tool`).not.toContain(t);
  });
});

test.describe('UC-LEGACY-READS', () => {
  test('[UC-LEGACY-READS] happy: the service list and sources reads answer', async ({ page }) => {
    await open(page, '#/');
    const s = await api(page, 'GET', '/api/sources'); expect(s.status).toBe(200);
    // the service list a live dashboard serves is /api/fleet/services; /api/services belongs to the offline export
    const f = await api(page, 'GET', '/api/fleet/services'); expect(f.status, '/api/fleet/services is served').toBe(200);
    const r = await api(page, 'GET', '/api/services');
    expect(r.status).toBe(404); expect(String(r.body?.detail), 'the legacy read names the fleet read').toContain('/api/fleet/services');
  });
  test('[UC-LEGACY-READS] edge: an unknown service read is a 404 problem', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'GET', '/api/services/no-such-e2e'); expect(r.status).toBe(404); expect(typeof r.body, 'a problem document, not the router 404').toBe('object');
    expect(r.body?.code).toBe('NotFound');
  });
});

// The navigation model (#600 M16 phase 3): the grouped sidebar, the User menu and search. Click budgets count visible
// navigation only; typing in search does not count.
test.describe('UC-GLOSSARY', () => {
  test('[UC-GLOSSARY] edge: "What does rung mean" takes 2 clicks: search, then the Step result', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click(); // 1
    await page.locator('#sq').fill('rung');
    await page.locator('#sres [role=option][data-h="gloss:step"]').click(); // 2
    const d = dialog(page);
    await expect(d.locator('h2')).toHaveText('Glossary');
    await expect(d.locator('.gloss .on dt')).toHaveText('Step');
    await expect(d.locator('.gloss .on dd')).toContainText('One environment on a ladder');
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] edge: switching to pay-agent takes 2 clicks from any page: the User menu, then pay-agent', async ({ page }) => {
    test.skip(!!process.env.BASE_URL, 'a live install signs people in through its identity provider, not a person list');
    await open(page, '#/delivery');
    await page.locator('#user-btn').click(); // 1
    await page.locator('#user-menu [data-person="pay-agent"]').click(); // 2
    await expect.poll(() => page.evaluate(() => (window as unknown as { __pactoAs?: string }).__pactoAs)).toBe('pay-agent');
    await expect(page.locator('#user-menu')).toHaveCount(0);
  });
});

test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] edge: every member link on every team page resolves to a person, by handle or email (#600 M16)', async ({ page }) => {
    test.slow(); // one page per team and per member
    await open(page, '#/?group=team');
    const teams = [...new Set(await page.locator('main a[href^="#/teams/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')!.split('?')[0])))];
    expect(teams.length, 'Home grouped by team links its teams').toBeGreaterThan(0);
    const people = new Set<string>();
    for (const t of teams) {
      await open(page, t);
      for (const h of await view(page).locator('a[href^="#/people/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')!))) people.add(h);
    }
    expect(people.size, 'the team pages list members').toBeGreaterThan(0);
    const bad: string[] = [];
    for (const h of [...people, '#/people/alice%40example.com']) {
      await open(page, h);
      if (/not found/i.test((await title(page).textContent()) ?? '')) bad.push(h);
    }
    expect(bad, 'member links that lead to Person not found').toEqual([]);
  });
});

// Home rebuilt on the shared parts (#600 M16 phase 6): the to do list left, the 2D drawing right, the first actionable
// item above the fold at 1280x800, no fix text only in a tooltip, a skeleton while it reads, and the journeys that start
// on it. Click budgets count visible navigation only.
test.describe('UC-HOME rebuilt', () => {
  test.use({ viewport: { width: 1280, height: 800 } });
  test('[UC-HOME] happy: "What needs me?" takes 0 clicks: the headline, the groups and the first action are above the fold', async ({ page }) => {
    await open(page, '#/');
    await expect(view(page).locator('#home-lead')).toHaveText(/^\d+ things? to do for team \S+\. Your team page$/) /* round 11: the lead names the team as every page does and links its page */;
    // the sum line is drawn once its served parts land (FactFig reads '…' until then)
    await expect(view(page).locator('#mq-sum')).toHaveText(/^To decide \d+ \+ \d+ things? you can fix \+ Review \d+ = \d+/, { timeout: 20_000 });
    const sum = await view(page).locator('#mq-sum').innerText();
    const [, d, f, r, t] = sum.match(/^To decide (\d+) \+ (\d+) things? you can fix \+ Review (\d+) = (\d+)/)!.map(Number);
    expect(d + f + r, 'the parts add up to the total').toBe(t);
    expect((await view(page).locator('#home-n').innerText()).trim(), 'the headline is the total').toBe(String(t));
    const first = view(page).locator('#me-queue .mq-acts > button, #me-queue .mq-acts > a').first();
    await expect(first).toBeVisible();
    const b = (await first.boundingBox())!;
    expect(b.y + b.height, 'the first actionable item is above the fold at 1280x800').toBeLessThanOrEqual(800);
    // one total on the page: no stats strip, no second count, no Now strip, one as-of
    for (const gone of ['#summary', '.meline', '#home-now', '#me-bar']) await expect(view(page).locator(gone), gone).toHaveCount(0);
    await expect(view(page)).not.toContainText(/things need you|need you\b|Needs someone/);
    await expect(view(page).getByText(/as of /i), 'one as-of on the page').toHaveCount(1);
    await expect(view(page).locator('#home-stopped'), 'one line closes the page').toContainText(/^(Last 24 h: (Pacto stopped breaking changes|no breaking change stopped) before prod\.|Pacto reads no run records here)/);
    // one figure, one place (29993e3e62): how many it stopped is Metrics', the line counts nothing
    await expect(view(page).locator('#home-stopped')).not.toContainText(/\d+ breaking changes?/);
  });
  test('[UC-HOME] edge: no fix text exists only in a tooltip, and every Fix says which release it keeps waiting', async ({ page }) => {
    await open(page, '#/');
    const q = view(page).locator('#me-queue');
    await q.locator('#mq-fix ~ .mq-more button[aria-expanded]').click();
    // a served figure still read titles itself "reading…" with no data-fact yet: judge the list once its figures landed
    await expect(q.locator('.fact:not([data-fact])'), 'every figure of the list landed').toHaveCount(0, { timeout: 20_000 });
    const shown = await q.innerText();
    // a served figure's title is its provenance (unit, scope, as-of: kit/FactFig), never a fix text
    // text diet (2026-12-29, supersedes "shows in text, not only in a tooltip"): a row's detail is on hover; every tooltip says something
    void shown;
    for (const t of await q.locator('[title]:not([data-fact])').evaluateAll((els) => els.map((e) => e.getAttribute('title') || ''))) expect(t.trim()).not.toBe('');
    // where a Fix keeps a release waiting is its chip ("holds prod"), its sentence the chip's title; one that keeps none says nothing
    for (const c of await q.locator('#mq-fix ~ ol .mq-i .mq-keeps').all()) { await expect(c).toHaveText(/^holds \S+$/); await expect(c).toHaveAttribute('title', /^Keeps \S+ \S+ waiting at \S+$/); }
    // a decision names its environment, never a digest
    for (const t of await q.locator('#mq-decide ~ ol .mq-t').allInnerTexts()) expect(t).not.toMatch(/sha256:/);
  });
  test('[UC-HOME] edge: Home draws a skeleton in both columns while its first answers read', async ({ page }) => {
    await page.addInitScript(() => {
      let real: ((...a: unknown[]) => unknown) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => (/^\/api\/fleet\/map\b/.test(p) ? new Promise((ok) => setTimeout(ok, 2500)) : Promise.resolve()).then(() => real!(m, p, ...r))), set: (f) => { real = f; } });
    });
    await page.goto(`?live=0&n=${Math.random().toString(36).slice(2)}#/`);
    await expect(page.locator('main .home-skel'), 'the skeleton while the map reads').toBeVisible({ timeout: 30_000 });
    await settled(page);
    await expect(page.locator('main .home-skel'), 'the page replaces it').toHaveCount(0);
  });
  // FIND WHAT BLOCKS A SERVICE: from #/, "Why is chargebacks-service 1.3.0 not reaching prod?" in 3 clicks or fewer, by the
  // Fix row or by the node; the Why? drawer names the failing check, its owner and the Agent prompt
  test('[UC-HOME] happy: why chargebacks-service 1.3.0 is not reaching prod takes 3 clicks or fewer, from the Fix row or the node', async ({ page }) => {
    test.skip(LIVE, 'the seeded chargebacks-service story is the demo\'s');
    const check = async () => {
      const c = page.locator('.drill .dcause').first();
      // R6-15: the cause names the failing check with its figures, and the wait line beside it never repeats them
      await expect(c.locator('.dc-why'), 'the failing check').toContainText(/Readiness scores 50, below its minimum of 80/);
      await expect(c.locator('.dc-keeps'), 'the release it keeps waiting, the figures said once').toHaveText('Keeps chargebacks-service 1.3.0 waiting at prod');
      await expect(c.locator('.dc-owner'), 'who is asked: the service owner').toHaveText(/^The \S+ team is asked to fix it\.$/);
      await expect(c.locator('[data-fix]'), 'no Fix: the dashboard cannot change a readiness score, so it offers no action it cannot carry out').toHaveCount(0);
      await expect(c.locator('.dc-acts .apb'), 'the Agent prompt instead').toBeVisible();
    };
    await open(page, '#/');
    const row = view(page).locator('#me-queue .mq-i', { hasText: 'chargebacks-service' }).first();
    await expect(row.locator('.mq-keeps')).toHaveText('holds prod'); // text diet: the chip, its sentence on hover
    await expect(row.locator('.mq-keeps')).toHaveAttribute('title', 'Keeps chargebacks-service 1.3.0 waiting at prod');
    await row.locator('[data-why]').click(); // 1
    await check();
    await open(page, '#/');
    // Home paints before its node pages read (r4 M1): nodeAt waits until the drawing has placed the service
    await page.locator('#mapwrap .graph').scrollIntoViewIfNeeded(); // the drawing sits under the list and the key figures
    const at = await nodeAt(page, 'chargebacks-service');
    await page.mouse.click(at.x, at.y); // 1
    await view(page).locator('#me-queue [data-mq-pick="chargebacks-service"]').waitFor();
    await view(page).locator('#me-queue .mq-i', { hasText: 'chargebacks-service' }).first().locator('[data-why]').click(); // 2
    await check();
  });
  test('[UC-HOME] edge: Fix opens the change on the exact contract line, and a finding with no such line offers no Fix', async ({ page }) => {
    await open(page, '#/');
    const q = view(page).locator('#me-queue');
    await q.locator('#mq-fix ~ .mq-more button[aria-expanded]').click();
    const range = q.locator('#mq-fix ~ ol .mq-i', { hasText: /: accept \S+ \d/ }).first();
    test.skip(!(await range.count()), 'no range finding in this fleet');
    await expect(range.locator('[data-fix]'), 'cold test 17 C3: the Fix button says what it fixes').toHaveText(/^Fix the range of \S+$/);
    await range.locator('[data-fix]').click();
    const d = dialog(page);
    await expect(d.locator('[data-fix-line]'), 'the line as the contract holds it').toContainText(/dependencies:\n\s+- name: \S+\n\s+compatibility: /);
    await expect(d.locator('[data-fix-to]'), 'prefilled with the range that fixes it').toHaveValue(/\|\| \^\d+\.0\.0$/);
    await d.locator('[data-cf-review]').click();
    await expect(d.locator('.cf-sents'), 'the change in a plain sentence').toContainText(/accept .* → /);
    await expect(d.locator('[data-cf-publish]')).toBeVisible();
    await d.locator('[data-dclose]').last().click();
    const other = q.locator('#mq-fix ~ ol .mq-i', { hasText: 'raise readiness' }).first();
    if (await other.count()) await expect(other.locator('[data-fix]'), 'never a Fix the dashboard cannot carry out').toHaveCount(0);
  });
});

// A reload keeps the view (#452): the overview's choices and the folds a reader opened stay in the address, and the map's
// camera in the tab's session, keyed by the page; Fit and another page or entity start fresh.
test.describe('the view a page keeps', () => {
  const level = (page: Page) => view(page).locator('#ladder [aria-current=step]').getAttribute('data-l');
  test('[UC-HOME] happy: a reload keeps the map\'s camera, the overview\'s choices and the folds a reader opened', async ({ page }) => {
    await open(page, '#/');
    await view(page).getByRole('button', { name: 'Team', exact: true }).click();
    await expect(page).toHaveURL(/group=team/);
    await view(page).getByRole('button', { name: 'Expected', exact: true }).click();
    await expect(page).toHaveURL(/layer=expected/);
    // the framing this address opens on, which Fit comes back to
    await page.reload();
    await settled(page);
    await expect(view(page).locator('#ladder [aria-current=step]')).toBeVisible();
    const start = await level(page);
    // the map opens this framing on Names, as far out as the map goes: zooming in leaves it. Beside the to do rail the
    // drawing is narrower and opens further out, so a level takes more steps: one press at a time until it moves
    for (let i = 0; i < 10 && (await level(page)) === start; i++) { await view(page).locator('#zin:not([disabled])').click(); await page.waitForTimeout(400); }
    await expect.poll(() => level(page), { message: 'zoomed in a level' }).not.toBe(start);
    // the glide settles before the level is read: two reads a moment apart agree
    let lv: string | null = null;
    await expect.poll(async () => { const a = await level(page); await page.waitForTimeout(400); const b = await level(page); lv = b; return a === b; }).toBe(true);
    const fold = view(page).locator('#ov-ext');
    await fold.locator(':scope > summary').click();
    await expect(fold).toHaveAttribute('open', '');
    // the fold's toggle event writes the address a task later: the reload comes once the address names it
    await expect(page).toHaveURL(/folds=ov-ext/);
    await page.reload();
    await settled(page);
    await expect(page, 'the overview\'s choices stay in the address').toHaveURL(/group=team/);
    await expect(page).toHaveURL(/layer=expected/);
    await expect.poll(() => level(page), { message: 'the camera is where the reader left it' }).toBe(lv);
    await expect(view(page).locator('#ov-ext'), 'the fold the reader opened stays open').toHaveAttribute('open', '');
    // Fit forgets the camera: the next reload opens on the address's own framing
    await view(page).locator('#zfit').click();
    await page.reload();
    await settled(page);
    await expect.poll(() => level(page)).toBe(start);
  });
  const cam = (page: Page) => view(page).locator('.iso-stage g.vp').first().getAttribute('transform');
  const FRAMED = 'translate(0,0) scale(1.000)';
  for (const [what, a, b] of [['a service page', '#/services/payments-service', '#/services/orders-service'], ['an offering', '#/offerings/postgresql', '#/offerings/s3-bucket']] as const) {
    test(`[UC-HOME] edge: a reload keeps the model's camera on ${what}, and another one starts framed`, async ({ page }) => {
      await open(page, a);
      await expect.poll(() => cam(page)).toBe(FRAMED);
      await view(page).locator('.iso-stage [data-z="1.25"]').first().click();
      await view(page).locator('.iso-stage [data-z="1.25"]').first().click();
      const zoomed = await cam(page);
      expect(zoomed, 'the camera moved').not.toBe(FRAMED);
      await page.reload();
      await settled(page);
      await expect.poll(() => cam(page), { message: 'the reload keeps the camera' }).toBe(zoomed);
      await open(page, b);
      await expect.poll(() => cam(page), { message: 'another entity does not inherit it' }).toBe(FRAMED);
    });
  }
});

// #706 4.1, D12 and spec 5.2: Home by persona. The persona sets the default scope (team platform reads the whole fleet,
// anyone else their own team) and the facts the watch strip reads; an empty or small fleet draws the first-run steps and
// the starting points; the sidebar is seven entries with no New service.
test.describe('UC-WELCOME', () => {
  test.skip(LIVE, 'the demo plays the empty fleet and its personas');

  test('[UC-WELCOME] happy: an empty fleet shows the first-run steps and the starting points, with one primary next action', async ({ page }) => {
    await page.goto('?live=0&empty=1#/');
    await settled(page);
    const fr = page.locator('[data-home-block="first-run"]');
    await expect(fr.locator('[data-fr-step]')).toHaveText([/Create a service/, /Add Pacto to CI/, /Invite a teammate/, /Set a spending budget/]);
    // the starting points answer with their estimates, or say they are unknown: never an empty list
    await expect(fr.locator('[data-fr-door], [data-fr-doors-unknown]').first()).toBeVisible();
    await expect(fr.locator('[data-fr-step="Set a spending budget"] [data-fr-budget]')).toBeVisible();
    await expect(fr.locator('.btn.primary')).toHaveCount(1);
  });

  test("[UC-WELCOME] happy: Set a spending budget from Home's first run opens the field and plans the settings block", async ({ page }) => {
    await page.goto('?live=0&empty=1&as=pat#/');
    await settled(page);
    await page.locator('[data-fr-step="Set a spending budget"] a').click();
    await expect(page).toHaveURL(/#\/settings\?q=budget/);
    await settled(page);
    const f = view(page).locator('#set-budget-monthly');
    await expect(f, 'the budget field of the settings schema form, never a second editor').toBeVisible();
    await f.fill('25'); await f.blur();
    const p = view(page).locator('#set-pend');
    await expect(p, 'the change waits in the pending card').toContainText('Budget › Monthly: not set → 25');
    await p.locator('[data-cf-review]').click();
    await expect(p.locator('[data-cf-verdict]'), 'the kernel planned the settings block').toBeVisible({ timeout: 15_000 });
    await expect(p.locator('[data-tri="Problem"]'), 'planned with no refusal').toHaveCount(0);
  });

  test('[UC-WELCOME] happy: Invite a teammate from Home opens People and copies the dashboard link to send', async ({ page }) => {
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => {});
    await page.goto('?live=0&empty=1&as=pat#/');
    await settled(page);
    await page.locator('[data-fr-step="Invite a teammate"] a').click();
    await expect(page).toHaveURL(/#\/settings$/);
    await settled(page);
    const b = view(page).locator('[data-set-invite] button');
    await b.click();
    await expect(b, 'the control that copied confirms it').toHaveAttribute('data-copied', '');
    await expect(page.locator('#copy-live')).toContainText('add them under Default approvers');
    // the palette finds it too (spec 5.2)
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('invite');
    await expect(page.locator('#sres [role=option]').filter({ hasText: 'Invite a teammate' }).first()).toBeVisible();
  });

  test('[UC-WELCOME] edge: a platform member lands in platform scope with the platform watch strip; an app-team member in team scope', async ({ page }) => {
    await page.goto('?live=0&as=pat#/');
    await settled(page);
    await expect(page.locator('.show-btn').first()).toContainText(/Everything/);
    await expect(page.locator('[data-home-block="watch"] [data-watch="services.error"]')).toHaveCount(0);
    await page.goto('?live=0&as=alice#/');
    await settled(page);
    await expect(page.locator('.show-btn').first()).toContainText(/payments/);
    await expect(page.locator('[data-home-block="watch"] [data-watch="services.error"]')).toBeVisible();
  });

  test('[UC-WELCOME] edge: the sidebar is seven entries, Build has no New service button and the A service door opens the builder', async ({ page }) => {
    await open(page, '#/build');
    await expect(page.locator('.side a[data-route]')).toHaveCount(7);
    await expect(page.locator('[data-nav-new], [data-bk-new]')).toHaveCount(0);
    await view(page).locator('[data-bk-door="service"]').click();
    await expect(page).toHaveURL(/#\/build\/service/);
  });
});
