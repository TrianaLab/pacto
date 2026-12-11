// Home, map, feed, search, changes, glossary, live updates and the agent prompt (#600 M12b; use-cases.yaml UC-HOME,
// UC-MAP, UC-FEED, UC-SEARCH, UC-CHECK-CHANGE, UC-GLOSSARY, UC-LIVE, UC-AGENT, UC-LEGACY-READS).
import { type Page } from '@playwright/test';
import { test, expect, open, view, title, api, known, draws, pages, pagesIfLong, settled } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();

test.describe('UC-HOME', () => {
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
  test('[UC-HOME] happy: Home leads with now live, wins and what waits for me, with real work', async ({ page }) => {
    await open(page, '#/');
    for (const h of ['Now live', 'Needs you']) await expect(view(page)).toContainText(h);
    await expect(view(page), 'alice has real work (the rich demo)').not.toContainText('Nothing to fix');
    for (const g of ['team', 'env']) { await open(page, `#/?group=${g}`); await expect(view(page)).toContainText(g === 'team' ? 'Teams by attention' : 'Environments'); }
  });
  test('[UC-HOME] edge: only-problems filters the map and an unknown drill is honest', async ({ page }) => {
    await open(page, '#/');
    const op = btn(page, 'Only problems');
    await expect(op).toBeVisible();
    // Only problems is pressed, rides in the address and redraws the 2D map with what has no problem dimmed
    const cv = view(page).locator('#mapwrap canvas#cv');
    await expect(cv).toBeVisible();
    const before = await cv.screenshot(); await op.click();
    await expect(op).toHaveAttribute('aria-pressed', 'true');
    await expect(page).toHaveURL(/[?&]only=1/);
    await expect.poll(async () => Buffer.compare(await cv.screenshot(), before) !== 0, { message: 'the map redraws with what has no problem dimmed' }).toBe(true);
    await draws(page, '#/?drill=checks%3Ano-such-e2e%3Aruntime');
  });
  // #600 M15t: Home draws the whole fleet in 2D, grouped by domain, team or environment, with the problems on its left;
  // selecting a problem opens its service in 3D, the list narrows to what the drawing shows and Whole fleet leads back
  test('[UC-HOME] edge: selecting a problem opens its service in 3D and Whole fleet leads back to the 2D map', async ({ page }) => {
    for (const h of ['#/', '#/?group=team', '#/?group=env', '#/me']) {
      await open(page, h);
      const st = page.locator('#mapwrap .graph > .iso-stage'), cv = page.locator('#mapwrap canvas#cv'), first = page.locator('#me-queue .mq-i[data-mq="0"]');
      await expect(cv, `${h} draws the fleet in 2D`).toBeVisible();
      await expect(st, `${h} draws no 3D of the whole fleet`).toHaveCount(0);
      const [q, g] = [await page.locator('#me-queue').boundingBox(), await page.locator('#mapwrap .graph').boundingBox()];
      expect(q && g && q.x + q.width <= g.x + 1, `${h} the problems sit left of the map`).toBe(true);
      const name = (await first.locator('.mq-t b').innerText()).trim();
      await first.locator('a.mq-main').focus();
      await expect(st.locator('.iso-crumb'), `${h} the problem opens its service in 3D`).toHaveText(new RegExp(`^Whole fleet › .* › ([^›]+: )?${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
      await expect(page.locator('#mapwrap')).toHaveAttribute('data-focus', name);
      const listed = await page.locator('#me-queue .mq-i .mq-t b').allInnerTexts();
      expect(listed, `${h} the list holds the focused service`).toContain(name);
      await st.locator('[data-iso-up]').click();
      await expect(st, `${h} Whole fleet leaves the 3D`).toHaveCount(0);
      await expect(cv, `${h} the 2D map is back`).toBeVisible();
    }
  });
  // meMap: Waiting for you sits left of the map, beside it, whatever answers first; each reload holds back a
  // different read (the session's teams, the attention list, the map, the delivery decisions) at the engine's entry point
  test('[UC-HOME] edge: Waiting for you stays left of the map whatever answers first', async ({ page }) => {
    await page.addInitScript(() => {
      const slow = [/^\/api\/me\b/, /^\/api\/fleet\/attention\b/, /^\/api\/fleet\/map\b/, /^\/api\/delivery\b/][(() => { try { return +(sessionStorage.getItem('wfy-n') || 0) % 5; } catch { return 4; } })()];
      let real: ((...a: unknown[]) => unknown) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => (slow?.test(p) ? new Promise((ok) => setTimeout(ok, 1200)) : Promise.resolve()).then(() => real!(m, p, ...r))), set: (f) => { real = f; } });
    });
    for (let n = 0; n < 5; n++) {
      await page.goto('about:blank');
      await open(page, '#/');
      await page.evaluate((i) => sessionStorage.setItem('wfy-n', String(i + 1)), n);
      const q = page.locator('#me-queue'), g = page.locator('#mapwrap .graph');
      await expect(q.getByRole('heading', { name: /^Needs you/ }), `reload ${n}: Waiting for you is beside the map`).toBeVisible();
      await expect(page.locator('#wfy'), `reload ${n}: no second Waiting for you on top`).toHaveCount(0);
      const [a, b] = [await q.boundingBox(), await g.boundingBox()];
      expect(a && b && a.x + a.width <= b.x + 1, `reload ${n}: the queue is left of the map (${JSON.stringify([a, b])})`).toBe(true);
      expect(a && b && a.y < b.y + b.height && b.y < a.y + a.height, `reload ${n}: on the same row`).toBe(true);
    }
  });
});

// maintainer preview 2026-12-04: Waiting for you sits left of the map, whatever order the reads land in:
// a first /api/me that fails (an engine still starting) or answers late never opens Home on the whole fleet's layout,
// where the queue moves on top and the map needs a long scroll
test.describe('UC-HOME layout', () => {
  for (const [name, wrap] of [['answers late', 'late'], ['fails once', 'fail']] as const) {
    test(`[UC-HOME] edge: the queue stays left of the map when /api/me ${name}`, async ({ page }) => {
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
      const [qb, gb] = [await q.boundingBox(), await g.boundingBox()];
      expect(qb && gb && qb.x + qb.width <= gb.x + 1 && Math.abs(qb.y - gb.y) < 2, 'the queue is left of the map, level with it').toBe(true);
      await expect(page.locator('#wfy'), 'no Waiting for you above the map').toHaveCount(0);
    });
  }
});

// maintainer preview 2026-12-04: the security issues are reachable from Home: the critical advisory takes the oldest row
// of Now and leads to its page, and the Security lens says what the evidence holds
test.describe('UC-SECURITY-LENS from Home', () => {
  test('[UC-SECURITY-LENS] happy: Home names the critical advisory and opens it', async ({ page }) => {
    await open(page, '#/');
    const row = page.locator('#home-now #home-adv');
    await expect(row).toContainText(/critical advisor(y|ies) affects? \d+ services?, (\d+ in production|production unknown)/);
    await expect(row.getByRole('link', { name: 'Security lens' })).toHaveAttribute('href', /lens=security/);
    await row.locator('a[href^="#/vulnerabilities/"]').first().click();
    await expect(page).toHaveURL(/#\/vulnerabilities\/CVE-/);
    await open(page, '#/?show=all&lens=security');
    await expect(page.locator('#modebar')).toContainText(/open advisor/);
    await expect(page.locator('#modebar')).not.toContainText('reads no vulnerability source');
  });
});

test.describe('UC-MAP', () => {
  test('[UC-MAP] happy: full screen draws the same 2D fleet map, and each Group by draws its groups', async ({ page }) => {
    await open(page, '#/graph');
    const cv = page.locator('#mapwrap.fleet-view canvas#cv');
    await expect(cv).toBeVisible();
    await expect(page.locator('#mapwrap .iso-stage'), 'no 3D of the whole fleet').toHaveCount(0);
    for (const g of ['team', 'env', 'domain']) {
      await page.locator(`#seg-group [data-v="${g}"]`).click();
      await expect(page.locator('#mapwrap')).toHaveAttribute('data-group', g === 'env' ? 'environment' : g);
      await expect(cv).toBeVisible();
      await expect(page.locator('#summary')).toContainText(g === 'team' ? /teams?/ : g === 'env' ? /environments?/ : /domains?/);
    }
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
    await expect(page.locator('#modebar'), 'the mode bar counts callers and callees').toContainText(/Focus: payments-service · \d+ call it · it calls \d+/);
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
    await open(page, '#/graph');
    const n = await api(page, 'GET', '/api/fleet/neighborhood?key=service:no-such-e2e');
    expect(n.status >= 400 || !JSON.stringify(n.body).includes('"no-such-e2e"') || /not found|unknown/i.test(JSON.stringify(n.body))).toBe(true);
  });
});

test.describe('UC-FEED', () => {
  test('[UC-FEED] happy: the feed lists more than one page of changes', async ({ page }) => {
    await open(page, '#/feed');
    await pages(page);
    const f = await api(page, 'GET', '/api/fleet/feed'); expect(f.status).toBe(200);
  });
  test('[UC-FEED] edge: a page past the end is honest and the changes page draws', async ({ page }) => {
    await draws(page, '#/feed?page=9999');
    await draws(page, '#/changes');
  });
});

test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] happy: the palette finds a service by prefix and opens it', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await expect(box).toBeVisible();
    await box.pressSequentially('payments-se', { delay: 40 });
    const hit = page.locator('[role=option]').filter({ hasText: 'payments-service' }).first();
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
    await open(page, '#/services/payments-service/changes');
    await expect(view(page)).toContainText(/Who does .* break/);
    const r = await api(page, 'POST', '/api/fleet/impact', { serviceKey: 'service:payments-service' });
    expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeLessThan(500);
  });
  test('[UC-CHECK-CHANGE] edge: the impact of an unknown revision is refused and Check impact opens from Home', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'POST', '/api/fleet/impact', { fromRevisionKey: 'rev:no-such', toRevisionKey: 'rev:no-such-2' });
    expect(r.status >= 400 || /not found|unknown|refus/i.test(JSON.stringify(r.body)), JSON.stringify(r.body).slice(0, 200)).toBe(true);
    await btn(page, 'Check impact').click();
    await expect(title(page)).toHaveText('Check impact');
    await expect(view(page)).toContainText('see who it would break');
  });
});

test.describe('UC-GLOSSARY', () => {
  test('[UC-GLOSSARY] happy: the glossary defines terms', async ({ page }) => {
    await open(page, '#/glossary'); // open waits for the engine's boot, which a loaded runner takes longer than 10 s for
    { await expect(view(page).locator('h1')).toBeVisible({ timeout: 10_000 }); await expect(view(page).locator('dt, dfn, h2, h3').first()).toBeVisible({ timeout: 3000 }); }
  });
  test('[UC-GLOSSARY] edge: a term link on a page opens its definition', async ({ page }) => {
    await open(page, '#/offerings');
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
    await open(page, '#/offerings');
    await view(page).getByRole('button', { name: /^Agent prompt/ }).first().click();
    const ta = page.locator('.apdrawer textarea, [role=dialog] textarea').filter({ visible: true }).first();
    await expect(ta).toBeVisible();
    expect(await ta.inputValue(), 'the prompt names an MCP tool').toMatch(/pacto_[a-z_]+/);
    await page.keyboard.press('Escape');
    await open(page, '#/build');
    await btn(page, /Code/).click();
    await expect(dialog(page).or(view(page)).first()).toContainText(/pacto|apiVersion|kind:/);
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
