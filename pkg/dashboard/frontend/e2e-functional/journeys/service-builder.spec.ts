// The service builder (#452 Lane M, item 15; use-cases.yaml UC-SERVICE-BUILD): one service and its direct neighbours on
// its isometric view, opened from the service page's Edit or Build > Build a service. Add PostgreSQL and see what the app
// receives, put a certificate or a backup on the database, route the service through the shared gateway, detach a live
// connection, preview with Extend and publish, and start a new service from a golden path. Each journey counts its clicks;
// a layout pass checks both themes at three sizes, and a geometry pass checks the drawing.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE, publishes, pickOwner, signInAgain, inMore, blockAct } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n:is([data-name="${prefix}"], [data-name="${prefix}-2"], [data-name="${prefix}-3"])`).last();
// connect two blocks with the keyboard: Enter on one, Enter on the other
const join = async (page: Page, a: string, b: string) => { await named(page, a).focus(); await page.keyboard.press('Enter'); await named(page, b).focus(); await page.keyboard.press('Enter'); };
// an item of the Add list: found by its search, then added
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
// The drawing's geometry, read off the page: no model overlaps another, no shown plate (a model's name) overlaps another
// model or another plate, no shown connection label sits on a model, nothing over the drawing (the status strip, the plan
// bar, the controls) covers a model, and no drawn connection runs through a model that is not one of its ends. Empty when
// the drawing is clean.
const geometry = (page: Page) => page.evaluate(() => {
  const out: string[] = [];
  const hit = (a: DOMRect, b: DOMRect, m = 1) => a.left < b.right - m && b.left < a.right - m && a.top < b.bottom - m && b.top < a.bottom - m;
  const shown = (e: Element | null) => !!e && getComputedStyle(e).display !== 'none' && getComputedStyle(e).visibility !== 'hidden' && +getComputedStyle(e.closest('.iso-e') ?? e).opacity > 0;
  const stage = document.querySelector('.cb-stage svg.iso-svg')!.getBoundingClientRect();
  const nodes = [...document.querySelectorAll<SVGGElement>('.cb-stage .iso-n[data-key]')].map((g) => ({ i: g.dataset.i!, name: g.dataset.name!, box: g.querySelector('use')!.getBoundingClientRect(), plate: shown(g.querySelector('.pl')) ? g.querySelector('.pl rect')!.getBoundingClientRect() : null }))
    .filter((n) => hit(n.box, stage, 0));
  for (let i = 0; i < nodes.length; i++) for (let j = i + 1; j < nodes.length; j++) {
    const [a, b] = [nodes[i], nodes[j]];
    if (hit(a.box, b.box, 3)) out.push(`model ${a.name} overlaps model ${b.name}`);
    if (a.plate && hit(a.plate, b.box, 3)) out.push(`plate of ${a.name} overlaps model ${b.name}`);
    if (b.plate && hit(b.plate, a.box, 3)) out.push(`plate of ${b.name} overlaps model ${a.name}`);
    if (a.plate && b.plate && hit(a.plate, b.plate)) out.push(`plate of ${a.name} overlaps plate of ${b.name}`);
  }
  for (const l of document.querySelectorAll('.cb-stage .iso-e .lb')) { if (!shown(l)) continue; const r = l.getBoundingClientRect(); for (const n of nodes) if (hit(r, n.box, 3)) out.push(`label ${l.textContent} sits on model ${n.name}`); }
  for (const sel of ['.cb-status', '.cb-bar', '.cb-stage .iso-ui']) for (const e of document.querySelectorAll(sel)) { const r = e.getBoundingClientRect(); for (const n of nodes) if (hit(r, n.box)) out.push(`${sel} covers model ${n.name}`); }
  for (const g of document.querySelectorAll<SVGGElement>('.cb-stage .iso-e[data-key]')) {
    if (!shown(g)) continue;
    const p = g.querySelector('path.flw')! as SVGPathElement, m = p.getScreenCTM(); if (!m) continue;
    const ends = (g.dataset.e ?? '').split(' '), L = p.getTotalLength();
    for (let d = 4; d < L - 4; d += 4) {
      const q = p.getPointAtLength(d), x = m.a * q.x + m.c * q.y + m.e, y = m.b * q.x + m.d * q.y + m.f;
      const n = nodes.find((n) => !ends.includes(n.i) && x > n.box.left + 4 && x < n.box.right - 4 && y > n.box.top + 4 && y < n.box.bottom - 4);
      if (n) { out.push(`connection ${g.getAttribute('aria-label')} runs through model ${n.name}`); break; }
    }
  }
  return [...new Set(out)];
});
const counter = () => { let n = 0; return { n: () => n, click: async (l: ReturnType<Page['locator']>) => { n++; await l.click(); } }; };
// payments-webhooks: team payments (the demo's Alice), running in test, calling payments-worker and using no offering yet
const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/services/${SVC}?edit=1&env=${ENV}`; // the one builder address (kit/doors.ts builderHref)
const ready = async (page: Page) => { await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 }); };

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:canvas:')).forEach((k) => localStorage.removeItem(k))); });

  test('[UC-SERVICE-BUILD] happy: from the service page, Edit adds PostgreSQL, shows what the app receives and publishes in one review', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    const c = counter();
    await c.click(view(page).locator('[data-svc-edit]'));
    // C1: the page in its full-height edit mode, at the top, with nothing of the overview under it
    await expect(view(page).locator('.cb-root h1.cb-h1')).toHaveText(`Editing ${SVC}`);
    await expect(view(page).locator('#s-more'), 'the overview folds away while editing').toHaveCount(0);
    expect(await page.evaluate(() => scrollY), 'at the top').toBe(0);
    await ready(page);
    await view(page).locator('[data-cb-pq]').fill('postgresql');
    await c.click(view(page).locator('[data-cb-pal="off:postgresql"]'));
    await expect(view(page).locator('[data-cb-msg]'), 'added to the service at once').toContainText(`${SVC} uses postgresql`);
    // M2: Your changes stays on the right; the connection opens on request and says what the app receives
    await expect(view(page).locator('[data-cb-changes]')).toBeVisible();
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    await expect(view(page).locator('[data-cb-edgewords]')).toContainText(`${SVC} uses postgresql`);
    await expect(view(page).locator('.cb-side'), 'what the app receives').toContainText(/receives/i);
    expect(await geometry(page), 'a clean drawing').toEqual([]);
    await c.click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText('Add a postgresql database');
    await expect(d).toContainText(`${SVC} uses postgresql`);
    await expect(d, 'C2: the name is said once').not.toContainText('as postgresql');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
    await c.click(d.locator('[data-cf-publish]')); await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-bar]')).toHaveAttribute('data-cb-bar', '0');
    await expect(view(page).locator('[data-cb-undo]:enabled'), 'cold test 12 m5: nothing to undo once it is published').toHaveCount(0);
    // cold test 4: the live check that planned the draft before the publish never refuses what the publish just made
    await page.waitForTimeout(1500);
    await expect(view(page).locator('.cb-side'), 'no refusal of the published database').not.toContainText('ArgumentInvalid');
    expect(c.n(), 'in at most 4 clicks').toBeLessThanOrEqual(4);
    await view(page).locator('[data-cb-done]').click();
    await expect(view(page).locator('.cb-root'), 'Done leaves editing').toHaveCount(0);
    await expect.poll(() => page.evaluate(() => scrollY), { message: 'C1: Done lands at the top of the page' }).toBe(0);
  });

  test('[UC-SERVICE-BUILD] edge: an attachable lights only what the kernel pairs it with, and a refused pair names AttachmentNotAccepted', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    const pairs = (await page.evaluate(async () => (await (await fetch('/api/block/attachments')).json()).pairs)) as { attachable: string; target: string }[];
    expect(pairs.length, 'the kernel answers the catalog\'s pairs').toBeGreaterThan(0);
    const att = pairs[0].attachable, targets = pairs.filter((p) => p.attachable === att).map((p) => p.target);
    await pal(page, att);
    await named(page, att).focus(); await page.keyboard.press('Enter');
    const svcLit = await named(page, SVC).evaluate((g) => g.classList.contains('halo'));
    expect(svcLit, 'the service lights only when the kernel pairs the attachable with a service').toBe(targets.includes('service'));
    await page.keyboard.press('Escape');
    const other = (await page.evaluate(async () => (await (await fetch('/api/fleet/entities?kinds=offering&limit=50')).json()).entities.map((e: { label: string }) => e.label))) as string[];
    const no = other.find((o) => !targets.includes(o) && o !== att && !pairs.some((p) => p.attachable === o));
    test.skip(!no, 'every offering of the catalog accepts it');
    await pal(page, no!);
    await join(page, att, no!);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('AttachmentNotAccepted');
  });

  test('[UC-SERVICE-BUILD] happy: a certificate goes on the database, and a backup with Add a backup', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = await blockAct(page, '[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await named(page, 'postgresql').click();
    await expect(view(page).locator('[data-cb-backed]')).toContainText('Backed up by');
    // with the database selected, a certificate from the list goes on it
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    // cold test 12 C1: it asks what it goes on, the selected database first
    await expect(view(page).locator('[data-cb-choice]').first()).toHaveAttribute('data-cb-choice', 'postgresql');
    await view(page).locator('[data-cb-choice="postgresql"]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(/certificate is attached to postgresql|does not attach/);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 12 C1 an attachable asks what it goes on, by keyboard, and a loose one blocks publishing with one instruction', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    // nothing selected: the certificate never lands on the service by itself, the picker asks with the database first
    await pal(page, 'certificate');
    const picker = view(page).locator('[data-cb-picker]');
    await expect(picker).toContainText('Attach certificate to');
    await expect(picker.locator('[data-cb-choice]').first(), 'the likeliest first').toHaveAttribute('data-cb-choice', 'postgresql');
    // V30 / R18-44 (unified audit round 2): it asks before anything is placed, so Not now adds nothing and no orphan block
    // waits on the drawing
    await picker.locator('[data-cb-pickcancel]').click();
    await expect(picker).toHaveCount(0);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('You added nothing');
    await expect(view(page).locator('[data-cb-changes] li', { hasText: 'certificate' })).toHaveCount(0);
    // asked again, the picker works by keyboard: the likeliest choice has the focus, Enter places it there (the search is
    // not cleared first: clearing it takes the focus back to the search box)
    await view(page).locator('[data-cb-pq]').fill('certificate'); await view(page).locator('[data-cb-pal="off:certificate"]').click();
    await expect(picker.locator('[data-cb-choice="postgresql"]')).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(picker).toHaveCount(0);
    // attached, nothing is loose and its host is set, so Review and publish opens (cold test 15 C5)
    await expect(view(page).locator('[data-cf-review]')).toBeEnabled();
    // the rename the attach makes is said, never silent
    await expect(page.locator('#toast')).toContainText('Renamed certificate to postgresql-certificate');
    // cold test 15 B1 and C5: attached with the internal issuer, it takes the name the app already reaches postgresql by
    // (POSTGRESQL_HOST) at once, which needs no DNS record, and the form's own check accepts it; the panel asks for a DNS
    // record only when the server says so (R15-fields)
    await named(page, 'postgresql-certificate').click();
    await expect(view(page).locator('[data-cb-hostwhy]')).toContainText('the name the app reaches postgresql by');
    await expect(view(page).locator('[data-cb-hostwhy]')).not.toContainText('DNS record');
    await expect(view(page).locator('.cb-side input[name="p.host"]')).toHaveValue('postgresql');
    await expect(view(page).locator('[data-sf-live="host"]')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-missing]:has-text("host")')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-usehost]'), 'nothing left to suggest').toHaveCount(0);
    // and the plan agrees with the form: no surface refuses the host the panel suggested (cold test 15 B1)
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer] [data-cf-verdict="ok"], [data-cf-drawer] [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
    await expect(page.locator('[data-cf-drawer]')).not.toContainText(/outside the installation's allowed domains|HostNeedsDnsRecord|DNS record/);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 13 M1 each block placed lands inside the stage with its label, even past the zoom floor', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, BUILD); await ready(page);
    // cold test 15 M1: inside the part of the stage the controls leave visible, and every label shown, not only the new one
    const inside = async (prefix: string) => {
      const st = (await room(page).locator('.cb-stage').boundingBox())!, tl = (await room(page).locator('.iso-ui.tl').boundingBox())!;
      const y0 = Math.max(st.y, tl.y + tl.height);
      for (const part of ['use', '.pl rect']) {
        const b = (await named(page, prefix).locator(part).first().boundingBox())!;
        expect(b.x >= st.x - 1 && b.y >= y0 - 1 && b.x + b.width <= st.x + st.width + 1 && b.y + b.height <= st.y + st.height + 1, `${prefix}'s ${part} inside the stage, below its controls`).toBe(true);
      }
      for (const b of await room(page).locator('.iso-n .pl:not(.hide) rect').evaluateAll((rs) => rs.map((r) => { const x = r.getBoundingClientRect(); return { x: x.x, y: x.y, w: x.width, h: x.height, t: r.closest('.iso-n')?.getAttribute('aria-label') ?? '' }; })))
        expect(b.x >= st.x - 1 && b.y >= y0 - 1 && b.x + b.w <= st.x + st.width + 1 && b.y + b.h <= st.y + st.height + 1, `${b.t}'s label inside the stage, below its controls`).toBe(true);
    };
    let placed = 0;
    for (const o of ['postgresql', 'redis', 'bucket', 'mysql', 'kafka', 'rabbitmq']) {
      await view(page).locator('[data-cb-pq]').fill(o);
      const card = view(page).locator(`[data-cb-pal="off:${o}"]`);
      if (!(await card.count())) continue;
      await card.click(); await view(page).locator('[data-cb-pq]').fill('');
      await expect(named(page, o)).toBeVisible();
      await expect(async () => inside(o)).toPass({ timeout: 5_000 });
      if (++placed === 4) break;
    }
    expect(placed, 'the catalog offers blocks to place').toBeGreaterThan(1);
  });

  test('[UC-SERVICE-BUILD] happy: route the service through the shared gateway', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('edge-gateway');
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it:
    // it is listed only under Show not offered here, muted with that reason, and never as a service to call
    await expect(view(page).locator('[data-cb-palsvc="edge-gateway"]'), 'not offered').toHaveCount(0);
    await view(page).locator('[data-cb-showmuted]').check();
    const gw = view(page).locator('[data-cb-palsvc="edge-gateway"]');
    await expect(gw).toHaveAttribute('aria-disabled', 'true');
    // #706 W3: one line, its chip the short state; the whole reason is the row's own (data-cb-gwwhy, the chip's title)
    await expect(gw).toContainText('not offered');
    await expect(gw).toHaveAttribute('data-cb-gwwhy', /not offered: (its certificate covers only bookings\.apps\.example\.io|the registry holds no)/, { timeout: 15_000 });
    await expect(view(page).locator('details.cb-grp', { hasText: 'Services to call' }).locator('[data-cb-palsvc="edge-gateway"]')).toHaveCount(0);
    await gw.click({ force: true });
    await expect(named(page, 'edge-gateway'), 'a muted entry takes no click').toHaveCount(0);
    // the gateway page's Route a service through this gateway still routes it, and Review says what the certificate lacks
    await open(page, `${BUILD}&through=edge-gateway`); await ready(page);
    await expect(named(page, 'edge-gateway')).toBeVisible();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 15_000 });
    await expect(view(page).locator('.cb-side')).toContainText(/reached through edge-gateway/);
    // its api listens on a port, so the kernel plans the route
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText(`${SVC} is reached through edge-gateway on its api interface`);
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
  });

  test('[UC-SERVICE-BUILD] happy: C8 a route field that names another configuration offers to add one, and the route is drawn to the gateway it names', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'http-route');
    await named(page, 'http-route').click();
    const side = view(page).locator('.cb-side');
    // the route's login names an oidc-auth configuration the service does not have: the field offers to add one
    await expect(side.locator('[data-cb-nodep="oidc-auth"]')).toContainText(`${SVC} has no oidc-auth yet`);
    // #706 W3: the panel asks only for required fields; the login is optional, so it sits under More settings
    await side.locator('[data-sf-more] > summary').first().click();
    await side.locator('[data-cb-adddep="oidc-auth"]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('attached to http-route as its policy');
    await named(page, 'http-route').click();
    await expect(side.locator('select[name="p.auth.policy"]'), 'the field picks from the ones that exist').toHaveValue('oidc-auth');
    // picking the shared gateway draws it next to the route, the route's line ending there
    const fold = side.locator('[data-sf-more]').first();
    if (await fold.locator('select[name="p.gateway"]').count() && !(await fold.getAttribute('open') !== null)) await fold.locator('> summary').click();
    await side.locator('select[name="p.gateway"]').selectOption('edge-gateway', { force: true });
    await expect(named(page, 'edge-gateway')).toBeVisible();
    await expect(room(page).locator('.iso-e[data-key^="via:"]')).toHaveCount(1);
    await expect(side.locator('[data-cb-nodep]'), 'the gateway serves the certificate, DNS name and login').toHaveCount(0);
    expect(await geometry(page), 'a clean drawing').toEqual([]);
  });

  test('[UC-SERVICE-BUILD] happy: C8 a published route\'s request page says where it answers, through which gateway and who must accept it', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'http-route');
    await named(page, 'http-route').click();
    const side = view(page).locator('.cb-side');
    const fold = side.locator('[data-sf-more]').first();
    if (await fold.locator('select[name="p.gateway"]').count() && !(await fold.getAttribute('open') !== null)) await fold.locator('> summary').click();
    await side.locator('select[name="p.gateway"]').selectOption('edge-gateway', { force: true });
    await side.locator('select[name="p.visibility"]').selectOption('public', { force: true });
    // a route through a shared gateway takes its address under Public address (r5 B4), one per environment: host is tunable
    { const a = side.locator('[data-cb-addr="test"] input'); await expect(a).toHaveValue(/apps\.example\.io$/, { timeout: 15_000 }); await a.fill('webhooks.apps.example.io'); await a.press('Tab'); }
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText(/http-route answers at https:\/\/webhooks\.apps\.example\.io\/ in test and \S+ in prod through edge-gateway/);
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await view(page).locator('[data-cb-follow-off="http-route"]').click({ timeout: 30_000 });
    const r = view(page).locator('[data-rq-route]');
    await expect(r, 'the words of the review').toContainText(/http-route answers at https:\/\/webhooks\.apps\.example\.io\/ (in test and \S+ in prod )?through edge-gateway\./, { timeout: 20_000 }); // ponytail: the request page reads each environment's host only from the revision the environments run, not one published and not delivered yet
    await expect(r).toContainText(/edge-gateway (belongs to .+, who do not need to sign: a route is owned by the service the gateway sends traffic to|has no owner Pacto can read; nobody needs to sign the route)/);
  });

  test('[UC-SERVICE-BUILD] edge: removing a block that goes on nothing leaves no stale refusal of it behind', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('.cb-pal summary, .cb-pal button').filter({ hasText: /^Data/ }).first().click();
    await view(page).locator('.cb-pal button').filter({ hasText: /^backup/ }).first().click();
    await expect(view(page).locator('[data-cb-remove]')).toBeVisible();
    await page.waitForTimeout(2500); // the check of the draft answers, refusing the loose backup
    await view(page).locator('[data-cb-remove]').click();
    // at once: the answer about a block that is gone never shows as an error
    expect(await view(page).locator('[role=alert]').filter({ hasText: 'goes on nothing yet' }).count()).toBe(0);
  });

  test('[UC-SERVICE-BUILD] edge: M12 the service drawing\'s labels stay readable on screen', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await open(page, `#/services/${SVC}`);
    const svg = view(page).locator('.iso-stage svg.iso-svg').first();
    await expect(svg.locator('.iso-n .pl').first()).toBeAttached({ timeout: 30_000 });
    await page.waitForTimeout(600);
    // a model's name and a platform's name at least 11.5 px, a kind line and a line's label at least 10 px, once the
    // drawing settles (its label scale follows the framing a frame or two later, later on a busy machine)
    const read = () => svg.evaluate((s) => [...s.querySelectorAll<SVGTextElement>('.iso-n .pl:not(.hide) > text, .iso-e .lb:not(.hide) text, .iso-p text')]
      .filter((t) => { const c = getComputedStyle(t); return c.display !== 'none' && c.visibility !== 'hidden' && t.getBoundingClientRect().width > 0; })
      .map((t) => { const m = t.getScreenCTM()!; return { t: t.textContent, min: t.matches('.k, .lb text') ? 10 : 11.5, px: Math.round(parseFloat(getComputedStyle(t).fontSize) * Math.hypot(m.c, m.d) * 10) / 10 }; }));
    await expect.poll(async () => (await read()).length, { message: 'labels show', timeout: 15_000 }).toBeGreaterThan(0);
    await expect.poll(async () => (await read()).filter((x) => x.px < x.min), { message: 'none smaller', timeout: 8_000 }).toEqual([]);
  });

  test('[UC-SERVICE-BUILD] happy: detach a connection that runs today, see it in the changes, and undo it', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    // one it makes: a call from payments-webhooks (a call to it belongs to the caller, which its own builder changes)
    const live = room(page).locator(`.iso-e[data-key^="dep:${SVC}:"]`);
    await expect.poll(async () => live.count(), { timeout: 20_000 }).toBeGreaterThan(0);
    await live.first().focus(); await page.keyboard.press('Enter');
    await expect(view(page).locator('[data-cb-rmedge]')).toHaveText('Remove connection');
    await view(page).locator('[data-cb-rmedge]').click();
    await expect(view(page).locator('[data-cb-bar]')).toHaveAttribute('data-cb-bar', '1');
    await expect(view(page).locator('.cb-side')).toContainText(/stops (calling|using)/);
    await view(page).locator('[data-cb-undo]').click();
    await expect(view(page).locator('[data-cb-bar]')).toHaveAttribute('data-cb-bar', '0');
    // a call to it is the caller's to change: its builder is linked instead
    const theirs = room(page).locator(`.iso-e[data-key$=":${SVC}"]`).first();
    test.skip(!(await theirs.count()), 'nothing calls it');
    await theirs.focus(); await page.keyboard.press('Enter');
    await expect(view(page).locator('[data-cb-theirs]')).toContainText('to change it, edit');
  });

  test('[UC-SERVICE-BUILD] happy: a neighbour links to its own builder', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    const n = room(page).locator(`.iso-n[data-key^="stage:"]:not([data-name="${SVC}"])`).first();
    await expect(n).toBeVisible({ timeout: 20_000 });
    const name = (await n.getAttribute('data-name'))!;
    await n.click();
    await view(page).locator(`[data-cb-open-builder="${name}"]`).click();
    await expect(page).toHaveURL(new RegExp(`#/services/${name}\\?edit=1`));
    await expect(view(page).locator('h1')).toHaveText(`Editing ${name}`);
  });

  test('[UC-SERVICE-BUILD] happy: drag a block anywhere, nudge it with the arrows, keep it across a reload and Tidy up; nothing to publish', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    const n = named(page, SVC);
    const b0 = (await n.locator('use').boundingBox())!;
    // open ground below it (cold test 4 B5: dropped onto another block it connects instead of moving)
    const x0 = b0.x + b0.width / 2, y0 = b0.y + b0.height * 0.7;
    const dx = await page.evaluate(([x, y, me]) => [0, -120, 120, -240, 240].find((d) => !document.elementsFromPoint(x + d, y + 160).some((e) => e.tagName === 'use' && e.closest('.iso-n')?.getAttribute('data-name') !== me)) ?? 0, [x0, y0, SVC] as const);
    await page.mouse.move(x0, y0); await page.mouse.down(); await page.mouse.move(x0 + dx, y0 + 160, { steps: 8 }); await page.mouse.up();
    const b1 = (await n.locator('use').boundingBox())!;
    expect(b1.y, 'the model moved down the ground').toBeGreaterThan(b0.y + 20);
    await n.focus(); await page.keyboard.press('ArrowRight');
    await expect(view(page).locator('[data-cb-bar]'), 'moving changes nothing that publishes').toHaveAttribute('data-cb-bar', '0');
    await page.reload(); await page.waitForSelector('.cb-stage', { timeout: 60_000 }); await ready(page);
    await expect(view(page).locator('[data-cb-tidy]'), 'the moved position is kept').toBeEnabled();
    await view(page).locator('[data-cb-tidy]').click();
    await expect(view(page).locator('[data-cb-tidy]')).toBeDisabled();
    expect(await geometry(page), 'a clean drawing after Tidy up').toEqual([]);
  });

  test('[UC-SERVICE-BUILD] happy: cold test 4 B5 a block dragged by its body onto the service connects them and goes back; the service stays under the pointer', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'redis');
    await view(page).locator(`[data-cb-conn="${SVC} uses redis"]`).click();
    await view(page).getByRole('button', { name: 'Remove connection' }).click();
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses redis"]`)).toHaveCount(0);
    const r0 = (await named(page, 'redis').locator('use').boundingBox())!;
    await page.mouse.move(r0.x + r0.width / 2, r0.y + r0.height / 2); await page.mouse.down();
    // aim at the service where it is drawn at each step, as a person does: it must not move out of the way
    for (let i = 0; i < 4; i++) { const s = (await named(page, SVC).locator('use').boundingBox())!; await page.mouse.move(s.x + s.width / 2, s.y + s.height / 2, { steps: 5 }); }
    await page.mouse.up();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} uses redis`);
    await view(page).locator('.cb-side').getByText('Your changes').click();
    await expect(view(page).locator(`[data-cb-conn="${SVC} uses redis"]`), 'connected by the drop').toHaveCount(1);
    expect(await geometry(page), 'the dropped block went back off the service: a clean drawing').toEqual([]);
  });

  test('[UC-SERVICE-BUILD] happy: Preview runs the change in a temporary environment, Extend keeps it longer, then discard', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first(), 'the preview starts, or its refusal names its code').toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(view(page).locator('[data-cb-mode="preview"]'), 'the drawing shows the preview').toHaveAttribute('aria-pressed', 'true');
    // RC17 (unified audit round 2 V29a, cold test 18 R18-24): the Try button leaves, and the temporary environment's row
    // owns its one entry; no second Open sits in the bar doing nothing visible
    await expect(view(page).locator('[data-cb-preview]')).toHaveCount(0);
    await expect(view(page).getByRole('button', { name: 'Open temporary environment' })).toHaveCount(0);
    await expect(view(page).locator('[data-cb-modewhy]')).toContainText('Draft shows what you are changing');
    await expect(bar, 'the preview becomes ready').toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await expect(bar).toContainText(/left/);
    // C10, cold test 9 B2: always an open action: the route's address, else its status and logs, which say why there is no address
    const openAct = view(page).locator('[data-cb-openapp]').or(view(page).locator('[data-cb-openstatus]')).first();
    await expect(openAct, 'C10: an Open link, or its status and logs').toBeVisible();
    if (await view(page).locator('[data-cb-openstatus]').count()) {
      await view(page).locator('[data-cb-openstatus]').click();
      await expect(view(page).locator('[data-cb-pvstatus] [data-cb-pvres]').first(), 'each resource with its state').toBeVisible();
      await expect(view(page).locator('[data-cb-noapp]'), 'and why it has no address').toBeVisible();
      // R18-30: each block it uses says what the app receives there and whether it is ready, from the connection record
      await expect(view(page).locator('[data-cb-pvconn="postgresql"]')).toContainText('the app receives', { timeout: 20_000 });
      // cold test 13 C16: it is tried from its logs, read in the panel, never only through kubectl
      await expect(view(page).locator('[data-logs-pod]').first(), 'its newest log lines').toContainText('GET /healthz 200', { timeout: 20_000 });
      await view(page).locator('[data-cb-openstatus]').click();
    }
    expect(await geometry(page), 'a clean drawing in preview').toEqual([]);
    const mins = async () => { const t = (await bar.textContent()) ?? ''; const m = /(?:(\d+) h )?(\d+) min left/.exec(t); return m ? +(m[1] ?? 0) * 60 + +m[2] : 0; };
    // B10: the preview has its own row; its status, time left and every control fit inside it
    const fits = await page.evaluate(() => { const row = document.querySelector('.cb-pvrow')!.getBoundingClientRect(); return [...document.querySelectorAll('.cb-pvrow .btn, .cb-pvrow .cb-pvst')].every((e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.left >= row.left - 1 && r.right <= row.right + 1 && r.right <= innerWidth; }) && [...document.querySelectorAll('.cb-pvst')].every((e) => e.scrollWidth <= e.clientWidth + 1); });
    expect(fits, 'nothing of the preview is cut off').toBe(true);
    // cold test 12 m2: the drawing keeps its readable height beside a running temporary environment, and the row's command
    // box shows whole (the room scrolls to it, never a row clipped inside its own scroll); cold test 15 M9: the drawing
    // gives up height to the row down to its floor (.cb-room:has(.cb-pvrow) > .cb-stage, 38dvh), never below it
    expect(await page.evaluate(() => document.querySelector('.cb-stage')!.getBoundingClientRect().height / innerHeight), 'never a thumbnail').toBeGreaterThanOrEqual(0.38);
    // R18-27 (cold test 18, supersedes 12 m2's room scroll): the room never scrolls the drawing and its tools away; the
    // temporary environment's status and logs scroll in a region of their own under it
    expect(await page.evaluate(() => { const r = document.querySelector('.cb-room')!; return r.scrollHeight <= r.clientHeight + 1; }), 'the room keeps the drawing and its tools in view').toBe(true);
    const before = await mins();
    await view(page).locator('[data-cb-extend]').dblclick();
    await expect(view(page).locator('[data-cb-pvsaid]'), 'the new end is confirmed').toContainText('Extended: it now ends at', { timeout: 20_000 });
    // cold test 13 C18: the confirmation sits beside the control that caused it, never below the fold
    expect(await page.evaluate(() => { const b = document.querySelector('[data-cb-extend]')!.getBoundingClientRect(), r = document.querySelector('[data-cb-pvsaid]')!.getBoundingClientRect(); return r.top - b.bottom < 80 && r.bottom <= innerHeight; }), 'the result is next to Extend').toBe(true);
    await expect.poll(mins, { timeout: 20_000, message: 'two more hours, once for a double click' }).toBeGreaterThanOrEqual(before + 110);
    expect(await mins(), 'a double click extends once').toBeLessThan(before + 240);
    await expect(bar, 'still running after the extend').toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    // the same preview, opened from a link (a to-do, the Delivery list), offers Extend and Discard
    const name = await page.evaluate(() => document.querySelector('[data-cb-pv] b')?.textContent?.replace(/^Temporary environment /, '') ?? '');
    // B10: the service page lists the running preview under Where it runs
    await page.evaluate((h) => { location.hash = h; }, `#/services/${SVC}`); await settled(page);
    await expect(view(page).locator(`[data-svc-try][data-svc-preview="${name}"]`), 'C10: the Try button is the status of the preview').toContainText('Temporary environment', { timeout: 20_000 });
    await page.evaluate((h) => { location.hash = h; }, `#/build/service?env=${ENV}&preview=${name}`); await settled(page);
    await expect(view(page).locator('[data-cb-pv]')).toContainText(name, { timeout: 20_000 });
    await expect(view(page).locator('[data-cb-extend]')).toBeVisible();
    await view(page).locator('[data-cb-discard]').click(); await page.locator('[data-confirm^="discard:"]').click(); // R8-08: Discard confirms first
    await expect(view(page).locator('[data-cb-msg]')).toContainText('discarded: nothing runs there now', { timeout: 20_000 });
  });

  test('[UC-SERVICE-BUILD] happy: Publish from a ready preview publishes the previewed plans as they are', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(bar).toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    // C7: one ship action: the review offers what the temporary environment runs, never a second button
    await expect(view(page).locator('[data-cb-pvpublish]')).toHaveCount(0);
    // the draft moves on past what the preview runs, so the review offers both (cold test 6, M11)
    await view(page).locator('[data-cb-mode="draft"]').click().catch(() => undefined);
    await pal(page, 'cache');
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await d.locator('[data-cf-from] label', { hasText: 'What the temporary environment' }).click();
    await publishes(page, d.locator('[data-cf-publish]'));
    const msg = view(page).locator('[data-cb-msg]');
    await expect(msg).toContainText('Published what the temporary environment ran', { timeout: 30_000 });
    await expect(msg, 'it says what became of the temporary environment').toContainText(/is removed|keeps running/);
    expect(await msg.evaluate((e) => e.scrollWidth <= e.clientWidth + 1 && getComputedStyle(e).textOverflow !== 'ellipsis'), 'the result is never cut off').toBe(true);
  });

  test('[UC-SERVICE-BUILD] invariant: starting a temporary environment and publishing never change the draft (cold test 4)', async ({ page }) => {
    await open(page, `#/services/${SVC}?edit=1&env=${ENV}`); await ready(page);
    await pal(page, 'cache');
    const bar = view(page).locator('[data-cb-bar]');
    const n0 = await bar.getAttribute('data-cb-bar');
    const names = () => room(page).locator('.iso-n[data-name]').evaluateAll((L) => L.map((x) => x.getAttribute('data-name')).sort());
    const drawn = await names();
    await view(page).locator('[data-cb-preview]').click();
    const pv = view(page).locator('[data-cb-pv]');
    await expect(pv.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await pv.count()), 'the host refused the preview');
    await expect(pv).toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await expect(bar, 'the temporary environment adds nothing to the draft').toHaveAttribute('data-cb-bar', n0!);
    expect(await names(), 'nor to the drawing').toEqual(drawn);
    await view(page).locator('[data-cf-review]').click();
    await publishes(page, page.locator('[data-cf-drawer] [data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result]')).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cf-next]'), 'the result names the next step and links to it').toContainText(/^Next: (Approve|See|Follow) /);
    await expect(bar, 'the publish leaves nothing behind in the draft').toHaveAttribute('data-cb-bar', '0', { timeout: 20_000 });
    expect((await names()).filter((x) => !drawn.includes(x!)), 'and draws no block nobody added').toEqual([]);
  });

  test('[UC-SERVICE-BUILD] happy: Build a service starts a new service from a golden path and publishes it', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    const c = counter();
    await expect(view(page).locator('h1')).toHaveText('New service');
    const gp = view(page).locator('[data-cb-start="golden-path"]').first();
    await expect(gp).toBeVisible();
    await c.click(gp);
    await expect(view(page).locator('h1'), 'the new service is the one it builds').toHaveText(/^New service /);
    await view(page).locator('[name="svc.name"]').fill('e2e-gp-svc'); await view(page).locator('[name="svc.name"]').press('Tab');
    await pickOwner(view(page)); // U04: picked from the known teams
    await expect(view(page).locator('h1')).toHaveText('New service e2e-gp-svc');
    await c.click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText('Create service e2e-gp-svc from a golden path');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await c.click(d.locator('[data-cf-publish]')); await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    expect(c.n(), 'in at most 3 clicks').toBeLessThanOrEqual(3);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 11 C20 and minor 7 a new service reopened after a reload shows its form, its controls wait until they work, and Review says it runs nowhere yet', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="scratch"]').click();
    // the heading says what the door does until the service is published: New service <name>, Editing only a published one
    // (kit/doors doorTitle, 1a4e74ebaf); alice is on two teams, so a new service is named for no team (/api/me owner, 0a22349c59)
    await expect(view(page).locator('h1')).toHaveText('New service new-service');
    // leave and come back in the page (the suite's reload starts with a clean draft), so the draft reopens as after a reload
    const back = await page.evaluate(() => location.hash);
    await page.evaluate(() => { location.hash = '#/'; }); await settled(page);
    await page.evaluate((h) => { location.hash = h; }, back);
    // the address names the new service it started (draft=, R10-08 04bb554fb9), so coming back to it reopens that draft;
    // Build a service with no draft= still asks Which service? (U29)
    expect(back, 'the address names the draft').toContain('draft=new-service');
    await expect(view(page).locator('h1')).toHaveText('New service new-service', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-reading]'), 'the controls say they are not ready yet').toHaveCount(0, { timeout: 60_000 });
    await expect(view(page).locator('.cb-app')).not.toHaveClass(/cb-wait/);
    await expect(view(page).locator('[name="svc.name"]'), 'its Name and Owner form is open again').toBeVisible({ timeout: 20_000 });
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d, 'it names where it runs: nowhere yet').toContainText(/runs nowhere until (you|they) do/, { timeout: 20_000 });
    await expect(d, 'never every environment of a service that has none').not.toContainText('approval into each environment');
  });

  test('[UC-SERVICE-BUILD] edge: cold test 3 lane J a new service deleted from the builder leaves no read waiting: it says so and offers the next step', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="scratch"]').click();
    // the heading says what the door does until the service is published: New service <name>, Editing only a published one
    // (kit/doors doorTitle, 1a4e74ebaf); alice is on two teams, so a new service is named for no team (/api/me owner, 0a22349c59)
    await expect(view(page).locator('h1')).toHaveText('New service new-service');
    await view(page).locator('[data-cb-remove]').click();
    const side = view(page).locator('.cb-side');
    await expect(view(page).locator('[data-cb-msg]')).toContainText('new-service was deleted.');
    await expect(side.getByRole('heading', { name: 'Which service?' }), 'the next step: pick a service or start one').toBeVisible();
    await expect(side.locator('[data-cb-start="scratch"]')).toBeVisible();
    await expect(view(page).locator('h1')).toHaveText('New service');
    await expect(view(page).getByText(/Reading new-service/)).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] happy: a service created from scratch and published, which nobody uses, retires and is gone everywhere', async ({ page }) => {
    const NAME = 'e2e-retire-svc';
    // in-page navigation: a reload would start a new tab, without what this one published
    const go = async (hash: string) => { await page.evaluate((h) => { location.hash = h; }, hash); await settled(page); };
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[name="svc.name"]').fill(NAME); await view(page).locator('[name="svc.name"]').press('Tab');
    await pickOwner(view(page)); // U04: picked from the known teams
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await page.waitForTimeout(2000); // the builder reads the published service's neighbours: it draws it once, never twice
    await expect(view(page).locator(`g.iso-n[data-name="${NAME}"]`), 'one node for the service it published').toHaveCount(1);
    await go(`#/services/${NAME}`);
    await expect(view(page).locator('h1')).toHaveText(NAME);
    await inMore(page, `[data-del^="retire"]`);
    const dlg = page.locator('#dlg-root .dlg');
    await expect(dlg, 'nobody uses it, so the retire plans with no refusal').toContainText('Nothing uses it.', { timeout: 15_000 });
    await expect(dlg.locator('[role=alert]'), 'no VersionInUse for a consumer that does not exist').toHaveCount(0);
    // cold test 4 B4: its only version, so the menu item is Remove service and its dialog says the service goes
    await expect(dlg.locator('h2')).toContainText('Remove service');
    await expect(dlg.locator('[data-del-note]')).toContainText(`removes the service ${NAME}`);
    // cold test 5 C13: the review's Publish is the confirm, in the same dialog, and the removal lands on Home with what it did
    await publishes(page, dlg.locator('[data-cf-publish]:enabled'));
    // the removal ends on its result (cold test 11 C21), whose Continue lands on Home
    const dlgDone = page.locator('#dlg-root .dlg');
    await expect(dlgDone).toContainText(`Removed ${NAME}.`, { timeout: 15_000 });
    await dlgDone.locator('[data-cf-next]').click();
    await expect(page.locator('#dlg-root .dlg'), 'the dialog closes once it lands on Home').toHaveCount(0);
    await go(`#/services/${NAME}`);
    await expect(view(page)).toContainText(`No service named ${NAME}`);
    await expect(page.getByText(`Reading ${NAME}`)).toHaveCount(0);
    await go('#/');
    // Done today keeps what you did (the publish); the fleet Home draws lists it no more
    await expect.poll(() => page.evaluate((n) => { const m = document.querySelector('main')!.cloneNode(true) as Element; m.querySelectorAll('.mq-done').forEach((e) => e.remove()); return m.textContent!.includes(n); }, NAME), { message: 'Home lists it no more' }).toBe(false);
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially(NAME, { delay: 20 });
    await page.waitForTimeout(800);
    await expect(page.locator(`#sres [role=option][data-h="#/services/${NAME}"]`), 'search finds it no more').toHaveCount(0);
    await page.keyboard.press('Escape');
    await go(`#/audit?q=${NAME}`);
    // the row itself, never the legend's "retired or deleted"
    await expect(view(page), 'the Audit log keeps the retire, said as the Remove service dialog said it (r5 M10)').toContainText(new RegExp(`removed\\s*${NAME} 0\\.1\\.0`), { timeout: 15_000 });
    await expect(page.getByText(`Reading ${NAME}`), 'no panel waits on a read of it').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: a name that is not a service says so and keeps the picker', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-pick]').fill('no-such-service-e2e'); await view(page).locator('[data-cb-pick]').press('Enter');
    await view(page).locator('[data-cb-pick]').dispatchEvent('change');
    await expect(view(page).locator('[data-cb-msg]')).toContainText('No published service is called no-such-service-e2e');
    await view(page).locator('[data-cb-pick]').fill(SVC); // a name that names a service opens its builder as it is typed
    await expect(page).toHaveURL(new RegExp(`#/services/${SVC}\\?edit=1`));    // a link to a preview that ended says so, in plain words
    await open(page, `#/build/service?env=${ENV}&preview=preview-gone-e2e`);
    await expect(view(page).locator('[data-cb-pverr]')).toContainText('has ended or was discarded');
  });

  test('[UC-SERVICE-BUILD] happy: an offering built in Build shows in the Add list with its category and model, and goes on the service', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('s3-bucket');
    await expect(view(page).locator('[data-cb-pal="off:s3-bucket"]'), 'not offered yet: hidden behind Show not offered here').toHaveCount(0);
    // built in Build: what Pacto found running, declared and signed (in the same page: the demo's engine keeps what it
    // publishes until a reload)
    const go = async (h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
    // R17-12 (RC101): offered through the offer wizard with it picked, the one flow
    // team platform offers it (offerings are its kind); then back to the service's own team
    await page.evaluate(() => (window as unknown as { __pactoSetPersona: (n: string, f: boolean) => Promise<string> }).__pactoSetPersona('pat', false)); await settled(page);
    await go('#/build/offer/s3-bucket?accept=1');
    await expect(page).toHaveURL(/use=found%3As3-bucket/, { timeout: 15_000 });
    for (const step of [1, 2]) { await view(page).locator(`[data-cfnext="${step}"]`).click(); await settled(page); }
    const o = view(page).locator('[data-cff="owner"]'); await o.fill('payments'); await o.blur();
    await view(page).locator('[data-cfnext="3"]').click(); await settled(page);
    await view(page).locator('[data-cf-publish]').click({ timeout: 15_000 });
    await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 10_000 });
    await page.evaluate(() => (window as unknown as { __pactoSetPersona: (n: string, f: boolean) => Promise<string> }).__pactoSetPersona('alice', false)); await settled(page);
    await go(BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('s3-bucket');
    const it = view(page).locator('[data-cb-pal="off:s3-bucket"]');
    await expect(it, 'offered now').toBeVisible();
    await expect(view(page).locator('details.cb-grp', { has: page.locator('[data-cb-pal="off:s3-bucket"]') }).locator('summary'), 'under its category').toContainText('Data');
    await expect(it.locator('.iso-mini use'), 'with the model it stands as').toHaveAttribute('href', '#iso-m-offering-bucket');
    await it.click();
    await expect(named(page, 's3-bucket').locator('use').first(), 'on the service as that model').toHaveAttribute('href', '#iso-m-offering-bucket');
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} uses s3-bucket`);
  });

  // ── cold test 1 (2026-12-14) ──
  test('[UC-SERVICE-BUILD] happy: R3 Request on Offerings and Request a resource open the same builder, the offering added, with what the app receives', async ({ page }) => {
    await open(page, `#/offerings?tab=add&for=${SVC}`);
    await view(page).locator('[data-request="postgresql"]').click();
    await expect(page).toHaveURL(new RegExp(`#/services/${SVC}\\?edit=1`));
    await expect(view(page).locator('.cb-root h1.cb-h1')).toHaveText(`Editing ${SVC}`);
    await expect(named(page, 'postgresql'), 'the offering is added').toBeVisible({ timeout: 30_000 });
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    await expect(view(page).locator('[data-cb-edgewords]')).toContainText(`${SVC} uses postgresql`);
    await expect(view(page).locator('[data-cb-edgewords]'), 'cold test 15 M5: the body says how, never the heading again').toContainText('environment variables listed below');
    // C2: the real Secret name, the keys as environment variables with an example, optional names that read as names
    await expect(view(page).locator('[data-cb-secret]')).not.toContainText('{name}');
    await expect(view(page).locator('[data-cb-conn-how]')).toContainText('environment variable');
    // B5: it leads with what the app gets; renaming is a secondary action with no placeholder that reads as a value, its
    // bulk button one short line
    // every figure is served (509eff5d59): the line counts none of its own, the variables are listed below it
    await expect(view(page).locator('[data-cb-conn-gets]')).toHaveText(/^Your app reads the environment variables below, named exactly as the container sees them/);
    // cold test 11 C3: NAME=example as the container sees it, prefixed by its block from the start
    await expect(view(page).locator('[data-cb-conn-vars] li code').first(), 'r4 C4: each variable in code').toHaveText(/^POSTGRESQL_[A-Z_]+=.+$/);
    // Pacto names each variable by its configuration already (POSTGRESQL_URI), so renaming stays folded until asked for
    await view(page).locator('[data-cb-rename] summary').click();
    await expect(view(page).locator('[data-cb-envmap]').first()).toBeEditable();
    await expect(view(page).locator('[data-cb-envmap]').first()).not.toHaveAttribute('placeholder', /.+/);
    await expect(view(page).locator('[data-cb-envsuggest-done]')).toBeVisible();
    await expect(view(page).locator('[data-cb-conn-how]')).toContainText('the variable names stay the same');
    await expect.poll(() => page.evaluate(() => new URLSearchParams(location.hash.split('?')[1]).has('add')), { message: 'done once: a reload adds nothing again' }).toBe(false);
    // cold test 11 C17: the block and the connection that adds it are one item, one person action
    await room(page).locator('svg.iso-svg').click({ position: { x: 8, y: 8 } });
    await expect(view(page).locator('[data-cb-changes] li')).toHaveCount(1);
    // C5: the review says the environments and the version, and the button names the offering
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('.cf-sents'), 'every environment it runs in').toContainText(/ in [a-z-]+ and [a-z-]+/);
    await expect(d.locator('[data-cf-version]'), 'C2: the new version, explained in one line').toContainText(/\d+\.\d+\.\d+ follows \d+\.\d+\.\d+|gets its first version/, { timeout: 20_000 });
    // cold test 13 C15 and M3: one publish label, naming the version the publish makes
    await expect(d.locator('[data-cf-publish]')).toHaveText(new RegExp(`^Publish ${SVC} \\d+\\.\\d+\\.\\d+$`));
    // C10: one name for adding a resource: More has no second Request a resource
    await open(page, `#/services/${SVC}`);
    await page.locator('main .view.on .ph-more > button').click();
    await expect(page.locator('[data-svc-request]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] happy: B4 the service page shows Data with Add, Add resource beside Uses and one Change that opens the builder; the palette has the commands', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await expect(view(page).locator('[data-svc-nodata]'), 'an empty Data section says so').toHaveText(/This service has no database yet/, { timeout: 20_000 });
    await expect(view(page).locator('[data-svc-data-add]')).toHaveAttribute('href', `#/services/${SVC}?edit=1&find=database`);
    await expect(view(page).locator('#s-uses-h [data-svc-addres]')).toHaveText('Add a dependency');
    await expect(view(page).getByText(`Edit what ${SVC} uses`), 'no second entry point under the drawing').toHaveCount(0);
    await view(page).locator('[data-svc-change]').click();
    await expect(view(page).locator('.cb-root')).toBeVisible();
    await expect.poll(async () => (await view(page).locator('.cb-root').boundingBox())?.y ?? 9999, { message: 'C1: Change opens the editor at the top' }).toBeLessThan(150);
    await expect(view(page).locator('[data-cb-preview]'), 'where Try in a temporary environment lives').toHaveText('Try in a temporary environment');
    // Add on the Data section searches the Add list for a database
    await open(page, `#/services/${SVC}?edit=1&find=database`);
    await expect(view(page).locator('[data-cb-pq]')).toHaveValue('database');
    await expect(view(page).locator('[data-cb-pal="off:postgresql"]'), 'B5: database finds postgresql').toBeVisible({ timeout: 20_000 });
    // the palette: Change, Add a database and Try in a temporary environment (U19: the builder's name)
    await open(page, `#/services/${SVC}`);
    await page.locator('#top-search').click();
    for (const [q, t] of [['change', `Change ${SVC}`], ['database', `Add a database to ${SVC}`], ['preview', `Try in a temporary environment: ${SVC}`]]) {
      await page.locator('#sq').fill(q);
      await expect(page.locator('#sres [role=option]').filter({ hasText: t }).first(), q).toBeVisible({ timeout: 10_000 });
    }
    // C1: the palette's Change opens the same full-height editor, never the overview
    await page.locator('#sq').fill('change');
    await page.locator('#sres [role=option]').filter({ hasText: `Change ${SVC}` }).first().click();
    await expect(view(page).locator('.cb-root h1.cb-h1')).toHaveText(`Editing ${SVC}`);
    await expect(view(page).locator('#s-more')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: B1 a certificate asks for its host and issuer and the review blocks while they are empty; a block runs today only when a target runs it', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await named(page, SVC).click();
    // its targets run where its Stages deliver, test and prod, so a target runs it in test today
    await expect(view(page).locator('[data-cb-runs]'), `a target runs ${SVC} in ${ENV}`).toHaveText(/^It runs today/);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    await view(page).locator('[data-cb-choice="postgresql"]').click();
    // cold test 12 C3: once on the database it takes the one naming rule, <target>-<kind>, which the promoter prefixes with the service
    await named(page, `postgresql-certificate`).click();
    // cold test 15 C5: the host is applied on attach; emptied, the review blocks and names it
    const host = view(page).locator('.cb-side input[name="p.host"]');
    await expect(host).toHaveValue('postgresql');
    await host.fill(''); await host.press('Tab');
    await expect(view(page).locator('[data-cb-missing]'), 'the empty required fields are named').toContainText(/host/);
    await expect(view(page).locator('.cb-side fieldset.ci-envv'), 'the form shows them').toContainText(/Host/);
    await expect(view(page).locator('[data-cb-preview]'), 'Preview cannot work yet and says why').toBeDisabled();
    // R15-fields: the stop is the plan's refusal at the field, said where the field is (the panel), never a check of the builder's
    await expect(view(page).locator('.cb-side [role=alert][data-code="ParameterRequired"], .cb-side .ferr').first(), 'the plan names the empty field').toContainText(/host/i, { timeout: 20_000 });
    await expect(view(page).locator('.cb-root'), 'no raw code').not.toContainText('ValuesMissing');
    // C1: the certificate block is labelled, and its claim and attachment are one item, with no parts (cold test 11 C17)
    await expect(named(page, `postgresql-certificate`).locator('.pl'), 'the certificate is labelled').not.toHaveClass(/hide/);
    await room(page).locator('svg.iso-svg').click({ position: { x: 8, y: 8 } });
    const grouped = view(page).locator('[data-cb-changes] li', { hasText: 'postgresql gets a certificate' });
    await expect(grouped).toHaveCount(1);
    await expect(view(page).locator('[data-cb-changes]')).not.toContainText('parts');
  });

  test('[UC-SERVICE-BUILD] edge: C1 the Add list shows no duplicate of an offering and no raw key; B6 shared gateways come first, marked', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    for (const w of ['certificate', 'cache']) {
      await view(page).locator('[data-cb-pq]').fill(w);
      await expect(view(page).locator(`[data-cb-palsvc="${w}"]`), `${w} shows once, as the offering`).toHaveCount(0);
    }
    await view(page).locator('[data-cb-pq]').fill('');
    expect(await view(page).locator('[data-cb-palsvc]').evaluateAll((b) => b.map((x) => x.getAttribute('data-cb-palsvc')).filter((n) => /[:/]/.test(n ?? ''))), 'no raw key').toEqual([]);
    // R12-07: the gateways are listed in one place: the shared ones first, in the group that lists the gateway offering
    await view(page).locator('[data-cb-showmuted]').check();
    const grp = view(page).locator('details.cb-grp', { has: page.locator('[data-cb-pal="off:gateway"]') });
    await grp.locator('summary').click();
    const first = grp.locator('.cb-items > li').first().locator('button');
    await expect(first).toHaveAttribute('data-cb-palsvc', 'edge-gateway');
    await expect(first, 'marked a shared gateway').toHaveAttribute('data-cb-gw', '1');
    await expect(first).toHaveAttribute('title', /shared gateway/);
    await expect(view(page).locator('[data-cb-gwgrp]'), 'no second gateway group').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] happy: B6 a shared gateway says so on its page and routes a service through it in the builder', async ({ page }) => {
    await open(page, '#/services/edge-gateway');
    await expect(view(page).locator('[data-svc-gw]')).toHaveText('shared gateway', { timeout: 20_000 });
    await view(page).locator('[data-svc-through]').click();
    // cold test 14 C11: a dialog picks the service, never an empty builder of no service; a typed name waits for the pick
    const dlg = view(page).locator('dialog[data-svc-route]');
    await expect(dlg).toBeVisible();
    await expect(dlg.locator('h2')).toHaveText('Route a service through edge-gateway');
    await dlg.locator('[data-svc-route-pick]').fill(SVC);
    await page.waitForTimeout(800);
    await expect(page, 'typing never picks').toHaveURL(/#\/services\/edge-gateway/);
    await dlg.locator('[data-svc-routego]').click();
    // the service's own builder opens with the route added
    await expect(page).toHaveURL(new RegExp(`#/services/${SVC}\\?(.*&)?edit=1`), { timeout: 20_000 });
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 30_000 });
    await view(page).locator('[data-cf-review]').click();
    await expect(page.locator('[data-cf-drawer] [data-cf-verdict="ok"], [data-cf-drawer] [data-cf-verdict="warn"]'), 'planned with no refusal').toBeVisible({ timeout: 20_000 });
  });

  test('[UC-SERVICE-BUILD] edge: B7 an empty name says so at the field and keeps the draft; C10 a golden-path draft is named after it and its owner is the person\'s pick', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="golden-path"]').first().click();
    const name = view(page).locator('[name="svc.name"]');
    await expect(name, 'the name takes the focus').toBeFocused();
    // Alice is on two teams, so no owner is picked for her (/api/me owner, 0a22349c59): the draft is named after the golden
    // path alone and its owner waits for her pick
    await expect(name, 'named after the template, never svc').toHaveValue(/^http-service/);
    await expect(view(page).locator('[name="svc.owner"]'), 'no team picked for a person on two').toHaveValue('');
    const was = await name.inputValue();
    await name.fill(''); await name.press('Tab');
    // R15-forms: the server's name rule says it (validation.NameRefusal, POST /api/field-check), as every write does
    await expect(view(page).locator('[data-cb-name-err]')).toContainText('Give the service a name.');
    // the heading says what the door does until the service is published (kit/doors doorTitle, 1a4e74ebaf)
    await expect(view(page).locator('h1'), 'the draft stays').toHaveText(`New service ${was}`);
    await expect(view(page).locator('[data-cb-bar]')).not.toHaveAttribute('data-cb-bar', '0');
    await name.fill('payments-notify'); await name.press('Tab');
    await expect(view(page).locator('h1')).toHaveText('New service payments-notify');
    // M18: the status line says the new name, and Tab from the name never lands on Remove
    await expect(view(page).locator('[data-cb-msg]')).toContainText('payments-notify');
    expect(await page.evaluate(() => document.activeElement?.hasAttribute('data-cb-remove')), 'Remove is later in the tab order').toBe(false);
    await expect(view(page).locator('[data-cb-name-err]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: #706 W3 a new service\'s name the fleet holds is refused inline, naming its owner, with Open it', async ({ page }) => {
    await open(page, `#/build/service?env=${ENV}`);
    await view(page).locator('[data-cb-start="golden-path"]').first().click();
    const name = view(page).locator('[name="svc.name"]');
    await expect(name).toBeFocused();
    const was = await name.inputValue();
    await name.fill('payments-webhooks'); await name.press('Tab');
    const err = view(page).locator('[data-cb-name-err]');
    await expect(err).toContainText(/The service payments-webhooks already exists, owned by \S+: open it or pick another name\./, { timeout: 15_000 });
    await expect(err.locator('[data-cb-name-open]')).toHaveText('Open it');
    await expect(err.locator('[data-cb-name-open]')).toHaveAttribute('href', /#\/services\/payments-webhooks$/);
    await expect(view(page).locator('h1'), 'the draft keeps its name').toHaveText(`New service ${was}`);
    await name.fill('gift-cards-e2e'); await name.press('Tab');
    await expect(err).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] happy: C3 M6 Back up this database puts a backup on it with its schedule and a storage location picked from the installation\'s list', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = await blockAct(page, '[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await expect(add).toHaveText('Back up this database');
    await add.click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('backs up postgresql');
    const loc = view(page).locator('.cb-side select[name$="storageLocation"]');
    await expect(loc, 'a list with a default').toHaveValue('default');
    // M6: the choices are the storage locations the installation allows (detected.json), never a guess
    await expect.poll(() => loc.locator('option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value).filter(Boolean))).toEqual(['default', 'offsite']);
  });

  test('[UC-SERVICE-BUILD] happy: B5 a database with a backup links to its page from the builder and the service page, and the palette finds its restore', async ({ page }) => {
    await open(page, '#/services/subscriptions');
    const r = view(page).locator('[data-svc-box="database"] a.t1');
    await expect(r, 'the Data section links the box').toHaveAttribute('href', '#/services/subscriptions/data/database', { timeout: 20_000 });
    await expect(view(page).locator('[data-svc-restore]'), 'the service page has no restore of its own').toHaveCount(0);
    await page.locator('#top-search').click();
    for (const q of ['restore', 'recover', 'point in time', 'snapshot']) {
      await page.locator('#sq').fill(q);
      await expect(page.locator('#sres [role=option]').filter({ hasText: 'Restore the postgresql database of subscriptions' }).first(), q).toBeVisible({ timeout: 10_000 });
    }
    await page.keyboard.press('Escape');
    await open(page, '#/build/service/subscriptions');
    await named(page, 'database').click({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-mark]'), 'the backup mark links to the box page').toHaveAttribute('href', '#/services/subscriptions/data/database');
    await expect(view(page).locator('[data-cb-restore]'), 'no restore on the canvas (backlog item 9)').toHaveCount(0);
    await expect(view(page).getByRole('button', { name: /back up now|restore/i }), 'no back up now or restore on the canvas').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 3 B3 C3 M11 a database published and not delivered lists once under Data, offers no Back up now or Restore and says to deliver it first', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = await blockAct(page, '[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // M11: the database and its backup are listed once, together, under Data; Uses lists neither
    await open(page, `#/services/${SVC}`);
    const row = view(page).locator('[data-svc-box="postgresql"]');
    await expect(row.locator('[data-svc-box-status]'), 'the Data row says the version is not delivered').toContainText(/not in \w[\w, ]* yet \(it comes with /, { timeout: 20_000 });
    await expect(row, 'with its backup').toContainText(/with \S*backup/);
    await expect(view(page).locator('#svc-infra a[href="#/offerings/postgresql"], #svc-infra a[href="#/offerings/backup"]'), 'Uses lists no data store or backup').toHaveCount(0);
    // B3: no Back up now or Restore on a database nothing runs yet; the page names the version to deliver and links to its Stage
    await row.locator('a.t1').click();
    const b = view(page).locator('[data-db-backups]');
    await expect(b.locator('[data-db-deliver]')).toHaveText(/^Deliver \S+ to \w+ first$/, { timeout: 20_000 });
    // the decision waiting for that version when one waits (r4 C1), else the Stage page
    await expect(b.locator('[data-db-deliver]')).toHaveAttribute('href', new RegExp(`^#/(stages/${SVC}/\\w+|delivery/decisions/\\S+)$`));
    await expect(b.locator('[data-db-backup-now]')).toBeDisabled();
    await expect(b.locator('[data-db-restore]')).toBeDisabled();
    await expect(b.locator('[data-db-range]'), 'no range of another database').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] happy: M1 the Add list shows each offering on one line and says what attaches means', async ({ page }) => {
    await open(page, `#/services/${SVC}?edit=1`); await ready(page);
    const pg = view(page).locator('[data-cb-pal="off:postgresql"]');
    await pg.scrollIntoViewIfNeeded().catch(() => undefined);
    if (!(await pg.isVisible())) await view(page).locator('.cb-grp summary', { hasText: 'Data' }).click();
    // #706 W3: one line: its name, which is its accessible name, and one chip
    await expect(pg).toHaveAccessibleName('postgresql');
    await expect(pg.locator('[data-cb-chip]')).toHaveCount(1);
    // cold test 7 C6: the whole card is one button: its summary is part of the click target
    const tag = view(page).locator('[data-cb-attachtag]').first();
    if (!(await tag.isVisible())) await view(page).locator('.cb-grp summary', { hasText: 'Security' }).click();
    await expect(tag).toHaveAttribute('title', /^It attaches: drag it onto .+, and the platform sets it up there\. No service calls it\.$/);
  });

  test('[UC-SERVICE-BUILD] edge: the wheel over the drawing is left to the page; Ctrl and the wheel zoom it', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    await open(page, `#/services/${SVC}?edit=1`); await ready(page);
    await page.evaluate(() => window.scrollTo(0, 0));
    const b = (await room(page).locator('svg.iso-svg').boundingBox())!;
    await page.mouse.move(b.x + b.width / 2, Math.min(b.y + 40, 700));
    const zoom = () => room(page).locator('.visually-hidden[aria-live]').first().textContent();
    const z0 = await zoom();
    // the editor is the whole page (cold test 3 C1), so nothing scrolls: the wheel is left to the page, never taken
    await page.evaluate(() => addEventListener('wheel', (e) => { (window as unknown as { wp: boolean }).wp = e.defaultPrevented; }, { once: true }));
    await page.mouse.wheel(0, 300);
    await expect.poll(() => page.evaluate(() => (window as unknown as { wp?: boolean }).wp), { message: 'the wheel reached the page' }).toBe(false);
    expect(await zoom(), 'the drawing did not zoom').toBe(z0);
  });

  test('[UC-SERVICE-BUILD] happy: Use this template on a template\'s page starts a service from it in Build a service', async ({ page }) => {
    await open(page, '#/services/http-service');
    const use = view(page).locator('[data-svc-usetmpl]');
    test.skip(!(await use.count()), 'the demo shows no template page for http-service');
    await use.click();
    await expect(view(page).locator('[name="svc.name"]')).toHaveValue(/http-service/, { timeout: 20_000 });
  });

  test('[UC-SERVICE-BUILD] edge: B5 Add a database finds the databases, scrolls the editor into view with the search in focus, and an empty search says so with Clear', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    await open(page, `#/services/${SVC}?edit=1&find=database`); await ready(page);
    const pq = view(page).locator('[data-cb-pq]');
    await expect(pq).toBeFocused({ timeout: 10_000 });
    await expect.poll(async () => (await view(page).locator('.cb-root').boundingBox())?.y ?? 9999, { message: 'the editor is in view' }).toBeLessThan(200);
    await expect(view(page).locator('[data-cb-pal="off:postgresql"]')).toBeVisible();
    await expect(view(page).locator('[data-cb-nomatch]')).toHaveCount(0);
    await pq.fill('nothing-like-it');
    await expect(view(page).locator('[data-cb-nomatch]')).toContainText('Nothing matches');
    await view(page).locator('[data-cb-clearq]').click();
    await expect(pq).toHaveValue('');
    await expect(view(page).locator('[data-cb-pal="off:postgresql"]').or(view(page).locator('summary', { hasText: 'Data' })).first()).toBeVisible();
  });

  test('[UC-SERVICE-BUILD] edge: M12 a refresh of ?edit=1 keeps you editing; C2 the review drawer shows its title and close control above the page, in plain sentences', async ({ page }) => {
    await open(page, `#/services/${SVC}?edit=1`);
    await expect(view(page).locator('.cb-root'), 'the editor opens from the address').toBeVisible({ timeout: 20_000 });
    await ready(page);
    // M11: nothing to publish looks disabled
    await expect(view(page).locator('[data-cf-review]')).toHaveText('Nothing to publish');
    await expect(view(page).locator('[data-cf-review]')).not.toHaveClass(/primary/);
    await pal(page, 'postgresql');
    await expect(view(page).locator('[data-cb-msg]'), 'M3: what it gives by default').toContainText('By default you get');
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    const h = d.locator('header h2');
    await expect(h).toHaveText('Review and publish');
    const top = await h.evaluate((e) => { const r = e.getBoundingClientRect(); return !!document.elementFromPoint(r.left + 4, r.top + r.height / 2)?.closest('[data-cf-drawer]'); });
    expect(top, 'the title is not covered by the top bar').toBe(true);
    await expect(d.locator('[data-cf-verdict]'), 'the verdict is the worst finding: ready, or ready with warnings').toHaveAttribute('data-cf-verdict', /^(ok|warn)$/, { timeout: 20_000 });
    await expect(d.locator('[data-cf-impact]')).toContainText(/affect|needs a change|needs no change/);
    await expect(d, 'no jargon').not.toContainText(/refusal|is reached:/);
    await d.locator('header [aria-label="Close"]').click();
    await expect(d).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: C5 a certificate on the database hangs under it and never reads as a dependency; C4 it suggests the host; M5 its panel opens at the top with its tab marked', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await pal(page, 'certificate');
    await view(page).locator('[data-cb-choice="postgresql"]').click();
    // cold test 12 C3: once on the database it takes the one naming rule, <target>-<kind>, which the promoter prefixes with the service
    await named(page, `postgresql-certificate`).click();
    await expect(view(page).locator('[data-cb-attaches]')).toContainText('It goes on postgresql');
    await expect(view(page).locator('[data-cb-attaches]'), 'never usually gateway').not.toContainText('usually');
    const lines = await room(page).locator('.iso-e[data-key]').evaluateAll((g) => g.map((x) => x.getAttribute('aria-label')));
    expect(lines, 'no line from the service to the certificate').not.toContain(`Connection: ${SVC} uses certificate`);
    expect(lines).toContain(`Connection: postgresql-certificate is attached to postgresql`);
    // the allowed issuers are a dropdown (the native select is drawn as the app's own combobox right after it)
    await expect(view(page).locator('.cb-side select[name="p.issuer"] + .dd [role="combobox"]'), 'C4: the issuer is a choice of the allowed ones').toBeVisible();
    // cold test 3 C4: an in-cluster target gets the internal issuer, each option says when it fits, and the host says why
    await expect(view(page).locator('.cb-side select[name="p.issuer"]')).toHaveValue('internal-ca');
    await expect(view(page).locator('[data-cb-issuers] li')).toHaveCount(2);
    await expect(view(page).locator('[data-cb-hostwhy]')).toContainText('the name the app reaches postgresql by');
    await expect(view(page).locator('[data-sf-help="host"]'), 'M4: the allowed domains are said once').not.toContainText('Allowed domains:');
    // M6: Produces waits for the plan to list objects (the certificate has no host yet, so nothing plans)
    await expect(view(page).locator('[data-cb-tab="produces"]')).toHaveCount(0);
    await expect(view(page).locator('[data-cb-tab="settings"]')).toHaveAttribute('aria-selected', 'true');
    expect(await view(page).locator('[data-cb-tab="settings"]').evaluate((e) => getComputedStyle(e).fontWeight), 'the tab that shows is marked').not.toBe(await view(page).locator('[data-cb-tab="live"]').evaluate((e) => getComputedStyle(e).fontWeight));
    await view(page).locator('.cb-side').evaluate((e) => { e.scrollTop = e.scrollHeight; });
    await named(page, 'postgresql').click();
    await expect.poll(() => view(page).locator('.cb-side').evaluate((e) => e.scrollTop), { message: 'the next block opens at its top' }).toBe(0);
    await expect(view(page).locator('.cb-side'), 'plain wording').not.toContainText('names no object');
  });

  test('[UC-SERVICE-BUILD] happy: C6 every connection is listed and opens what the app receives, a line is easy to hit, and a publish keeps the zoom', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await pal(page, 'postgresql');
    const conns = view(page).locator('[data-cb-conns] [data-cb-conn]');
    await expect(conns.first()).toBeVisible();
    await view(page).locator(`[data-cb-conn="${SVC} uses postgresql"]`).click();
    await expect(view(page).locator('.cb-side')).toContainText('What the app receives');
    await view(page).locator('[data-cb-back]').click();
    await expect(view(page).locator('[data-cb-changes]')).toBeVisible();
    expect(await room(page).locator('.iso-e[data-key] path.hit').count(), 'every connection has a wide hit area').toBe(await room(page).locator('.iso-e[data-key]').count());
    // the zoom: SVG units per pixel (the stage grows a result row under it, cold test 3 C11 keeps the scale, not the box)
    const vb = () => room(page).locator('svg.iso-svg').evaluate((s) => { const r = s.getBoundingClientRect(), v = s.viewBox.baseVal; return Math.round(Math.min(r.width / v.width, r.height / v.height) * 100) / 100; });
    const before = await vb();
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await publishes(page, d.locator('[data-cf-publish]'), { timeout: 20_000 });
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await page.waitForTimeout(800);
    expect(Math.abs((await vb()) - before), 'the zoom stays where it was').toBeLessThanOrEqual(0.02 + 1e-9); // both rounded to 0.01
    expect(await geometry(page), 'a clean drawing after the publish').toEqual([]);
    // C12: selecting the published box shows that box, never its connection; its own code opens in the shared Code view
    await named(page, 'postgresql').click();
    await expect(view(page).locator('.cb-side h2')).toContainText('postgresql');
    await expect(view(page).locator('[data-cb-edgewords]')).toHaveCount(0);
    await view(page).locator('.cb-blkacts [data-code]').click();
    const code = page.locator('#dlg-root');
    await expect(code.locator('[data-codefile="0"], .codeview').first()).toBeVisible();
    await expect(code).toContainText('postgresql.yaml');
    await expect(code, 'no unexplained internal terms').not.toContainText(/\bOCI\b|GitOps|operator/);
    await page.keyboard.press('Escape');
    await expect(code.locator('.codeview')).toHaveCount(0);
    // M19: one name for each control: the Details panel and the Legend
    await expect(view(page).locator('[data-cb-sidetoggle]')).toHaveAccessibleName('Details panel');
    await expect(room(page).locator('[data-iso-leg]')).toHaveText('Legend');
  });

  test('[UC-SERVICE-BUILD] happy: C7 the service page offers Try a change in a temporary environment, which opens this builder with its Try button; M6 a backup schedule reads in words', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    // C10: Change and try… is a primary action beside Change, never under More; cold test 15 C10: it says a change comes first
    const t = page.locator('main .view.on .ph-actions [data-svc-change] + [data-svc-try]');
    await expect(t).toHaveText('Try a change first'); // V29b: said apart from Change
    await expect(t).toHaveAttribute('data-href', `#/services/${SVC}?edit=1&try=1`);
    await t.click();
    await ready(page);
    await expect(view(page).locator('[data-cb-pq]'), 'where a change starts').toBeFocused({ timeout: 10_000 });
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Try in a temporary environment');
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = await blockAct(page, '[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await expect(view(page).locator('[data-sf-cron]')).toContainText(/UTC|Every/);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 3 M1 M2 M3 the Add list reads in plain words, nothing clipped, its models visible and Other services on one line', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('backup');
    const card = view(page).locator('[data-cb-pal="off:backup"]');
    await expect(card).not.toHaveText(/Velero|CSI|snapshot/i);
    const clip = await card.evaluate((b) => { const t = b.querySelector('[data-cb-attachtag]')!.getBoundingClientRect(), l = b.getBoundingClientRect(); return t.width > 0 && t.left >= l.left - 1 && t.right <= l.right + 1; });
    expect(clip, 'the attaches tag shows whole inside the card').toBe(true);
    const mini = await card.locator('.iso-mini').evaluate((m) => getComputedStyle(m).getPropertyValue('--iso-sw').trim());
    expect(Number(mini), 'the model in the list is drawn with lines thick enough to see').toBeGreaterThanOrEqual(2);
    await view(page).locator('[data-cb-pq]').fill('');
    const svc = view(page).locator('details.cb-grp summary', { hasText: 'Services to call' });
    await expect(svc).not.toContainText('type a name');
    expect((await svc.boundingBox())!.height, 'one line').toBeLessThan(40);
  });

  test('[UC-SERVICE-BUILD] edge: cold test 3 C11 M15 an added block says it is connected, the drawing keeps its size and the defaults read in words', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await page.waitForTimeout(500);
    const scale = () => room(page).locator('svg.iso-svg').evaluate((s) => { const r = s.getBoundingClientRect(), v = s.viewBox.baseVal; return Math.min(r.width / v.width, r.height / v.height); });
    const before = await scale();
    await pal(page, 'cache');
    // said in the one toast, which never covers the new block (cold test 5 C8)
    const flash = page.locator('#toast');
    await expect(flash).toContainText(`Connected: ${SVC} uses cache`);
    const [f, n] = [await flash.boundingBox(), await named(page, 'cache').boundingBox()];
    expect(f!.y + f!.height <= n!.y || f!.x + f!.width <= n!.x || f!.x >= n!.x + n!.width, 'clear of the new block').toBe(true);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('memory 256 MiB');
    await expect(view(page).locator('[data-cb-msg]')).not.toContainText('allkeys-lru');
    await page.waitForTimeout(500);
    expect(await scale(), 'the drawing never shrinks past a readable size').toBeGreaterThanOrEqual(Math.min(before, 0.9) - 0.01);
    // the tooltip of a draft block explains its state, stands beside it and hides while it is dragged
    await named(page, 'cache').locator('use').hover();
    const tip = room(page).locator('.iso-tip');
    await expect(tip).toContainText('Not published yet');
    const [t, pl] = [await tip.boundingBox(), await named(page, 'cache').locator('.pl rect').first().boundingBox()];
    expect(t!.x >= pl!.x + pl!.width - 1 || t!.x + t!.width <= pl!.x + 1, 'the tooltip leaves its name plate free').toBe(true);
    await page.mouse.down();
    await page.mouse.move(n!.x + 80, n!.y + 60, { steps: 5 });
    await expect(tip, 'hidden while it is dragged').toBeHidden();
    await page.mouse.up();
    const after = await named(page, 'cache').locator('use').boundingBox();
    for (const o of await room(page).locator('.iso-n[data-key]').all()) {
      if ((await o.getAttribute('data-name')) === 'cache') continue;
      const b = (await o.locator('use').boundingBox())!;
      expect(after!.x < b.x + b.width - 3 && b.x < after!.x + after!.width - 3 && after!.y < b.y + b.height - 3 && b.y < after!.y + after!.height - 3, `cache dropped on ${await o.getAttribute('data-name')}`).toBe(false);
    }
  });

  test('[UC-SERVICE-BUILD] edge: cold test 3 M16 M17 a block that gives no Secret says so in plain words, its connection is marked, and a block with no settings says so', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    // C11: dropped on the service, it is added and connected once, said next to it
    await view(page).locator('[data-cb-pq]').fill('redis');
    await view(page).locator('[data-cb-pal="off:redis"]').dragTo(named(page, SVC).locator('use'));
    await expect(page.locator('#toast')).toContainText(`Connected: ${SVC} uses redis`);
    await expect(view(page).locator('[data-cb-msg]')).not.toContainText('connected already');
    await view(page).locator(`[data-cb-conn="${SVC} uses redis"]`).click();
    await expect(view(page).locator('[data-cb-conn-none]')).toContainText('passes nothing to the app');
    await expect(view(page).locator('[data-cb-conn-none]')).not.toContainText('producers.yaml');
    await expect(room(page).locator('.iso-e.sel[data-key]'), 'the selected connection is marked').toHaveCount(1);
    await view(page).locator('[data-cb-back]').click();
    await named(page, 'redis').locator('use').click();
    await expect(view(page).locator('[data-cb-nosettings]')).toContainText('This block has no settings');
  });

  for (const theme of ['dark', 'light'] as const) for (const [w, h] of [[1280, 720], [1440, 900], [1920, 1080]] as const) {
    test(`[UC-SERVICE-BUILD] edge: the builder is the whole page with no page scroll and a drawing area of most of the height, ${theme} theme at ${w}x${h}`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: h });
      await page.addInitScript((t) => localStorage.setItem('pacto-theme', t), theme);
      await open(page, BUILD); await ready(page);
      await page.waitForTimeout(300);
      const m = await page.evaluate(() => {
        const se = document.scrollingElement!;
        const scrollers = [...document.querySelectorAll('main *')].filter((e) => { const st = getComputedStyle(e); return /(auto|scroll)/.test(st.overflowY + st.overflowX) && (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1) && !e.closest('.cb-plist'); }).map((e) => e.className || e.tagName);
        const over = [...document.querySelectorAll('.cb-pi .cb-pl, .cb-tools > *, .cb-head > *')].filter((e) => (e as HTMLElement).scrollWidth > (e as HTMLElement).clientWidth + 1 && getComputedStyle(e).textOverflow !== 'ellipsis').map((e) => e.textContent);
        const ctx = document.createElement('canvas').getContext('2d')!;
        const clipped = [...document.querySelectorAll<HTMLInputElement>('.cb-root input[placeholder]')].filter((i) => { const st = getComputedStyle(i); ctx.font = `${st.fontWeight} ${st.fontSize} ${st.fontFamily}`; return ctx.measureText(i.placeholder).width > i.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight) + 1; }).map((i) => i.placeholder);
        over.push(...clipped);
        return { docH: se.scrollHeight - innerHeight, docW: se.scrollWidth - innerWidth, stage: document.querySelector('.cb-stage')!.getBoundingClientRect().height / innerHeight, head: document.querySelector('.cb-head')!.getBoundingClientRect().height, scrollers, over };
      });
      expect(m.docH, 'the page does not scroll').toBeLessThanOrEqual(0);
      expect(m.docW, 'no horizontal page scroll').toBeLessThanOrEqual(0);
      expect(m.scrollers, 'nothing but the Add list scrolls').toEqual([]);
      expect(m.head, 'one compact header row').toBeLessThanOrEqual(56);
      expect(m.stage, 'the drawing area takes at least 70% of the height').toBeGreaterThanOrEqual(0.7);
      expect(m.over, 'no text overflows its box').toEqual([]);
      expect(await geometry(page), 'a clean drawing').toEqual([]);
    });
  }
});

// #706: a single-letter shortcut never fires while the person types, nor right after a field lost focus (lib/live.svelte.ts
// shortcutAllowed): letters typed once the Add list's search blurs neither navigate (g m), open the search (/) nor remove
// the selected block (Backspace)
test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys keep drafts in the browser demo\'s tab');
  test('[UC-SERVICE-BUILD] edge: #706 letters typed right after a field blurs fire no shortcut', async ({ page }) => {
    const SVC = 'payments-webhooks';
    await open(page, `#/build/service/${SVC}?env=test`);
    await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    const hash = await page.evaluate(() => location.hash);
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pq]').press('Tab');
    await page.keyboard.type('gm/');
    await page.keyboard.press('Backspace');
    expect(await page.evaluate(() => location.hash), 'g m did not navigate').toBe(hash);
    await expect(page.locator('#search .spal'), '/ did not open the search').toHaveCount(0);
    await expect(named(page, SVC), 'Backspace removed nothing').toBeVisible();
  });
});
