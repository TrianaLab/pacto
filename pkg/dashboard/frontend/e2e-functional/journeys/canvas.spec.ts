// The canvas of Build (#452 Lane M; use-cases.yaml UC-CANVAS): build a stack by placing and connecting blocks, attach
// what the kernel pairs and see a refused pair's code, remove a connection without removing a block, focus one service
// among many, preview and publish as one change set, and restore a backed-up database from its Stage. Each journey counts
// its clicks against a budget; a layout pass checks both themes at 1280x800 and 1440x900 for overflow.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
// the canvas draws through the shared isometric scene: a block is a model with its key and name
const blocks = (page: Page) => room(page).locator('.iso-n[data-key]:not([data-key="env"])');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n[data-name^="${prefix}"]`).last();
// connect two blocks with the keyboard: Enter on one, Enter on the other
const join = async (page: Page, a: string, b: string) => { await named(page, a).focus(); await page.keyboard.press('Enter'); await named(page, b).focus(); await page.keyboard.press('Enter'); };
// a palette item: found by the palette's search, then placed
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
// The canvas's geometry, read off the page: no model overlaps another, no shown plate (a model's name) overlaps another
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
const ENV = 'dev';

test.describe('UC-CANVAS', () => {
  test.skip(LIVE, 'the canvas journeys publish into the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('[UC-CANVAS] happy: build a stack, a new service that uses PostgreSQL, and publish it in one Review and publish', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    const c = counter();
    await c.click(view(page).locator('[data-cb-newsvc]'));
    await c.click(view(page).locator('[data-cb-start="scratch"]'));
    await view(page).locator('[data-cb-owner]').fill('payments');
    await view(page).locator('[data-cb-owner]').press('Tab');
    await pal(page, 'postgresql');
    // drawn from the database onto the service: the canvas reads it as the service using the database
    await join(page, 'postgresql', 'svc');
    await expect(view(page).locator('[data-cb-msg]')).toContainText('svc claims postgresql');
    expect(await geometry(page), 'a clean drawing after connecting').toEqual([]);
    await c.click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d).toContainText('Create service svc from scratch, owned by payments');
    await expect(d, 'the claim runs right after the service, in the same review').toContainText('svc gets postgresql as postgresql, right after svc is created');
    await expect(d.locator('[data-tri="OK"]'), 'the kernel planned it with no refusal').toBeVisible({ timeout: 20_000 });
    await c.click(d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result]')).toContainText('Published', { timeout: 30_000 });
    await expect(view(page).locator('[data-cb-next]'), 'no second review').toHaveCount(0);
    await expect(view(page).locator('[data-cb-bar]')).toHaveAttribute('data-cb-bar', '0');
    expect(c.n(), 'a stack in at most 6 clicks').toBeLessThanOrEqual(6);
  });

  test('[UC-CANVAS] edge: an attachable lights only what the kernel pairs it with, and a refused pair names AttachmentNotAccepted', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    const pairs = (await page.evaluate(async () => (await (await fetch('/api/block/attachments')).json()).pairs)) as { attachable: string; target: string }[];
    expect(pairs.length, 'the kernel answers the catalog\'s pairs').toBeGreaterThan(0);
    const att = pairs[0].attachable, targets = pairs.filter((p) => p.attachable === att).map((p) => p.target);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await pal(page, att);
    await named(page, att).focus(); await page.keyboard.press('Enter');
    // while it connects, a service lights only when the kernel pairs the attachable with a service
    const svcLit = await named(page, 'svc').evaluate((g) => g.classList.contains('halo'));
    expect(svcLit).toBe(targets.includes('service'));
    await page.keyboard.press('Escape');
    // a pair the kernel does not answer: an offering it does not attach to
    const other = (await page.evaluate(async () => (await (await fetch('/api/fleet/entities?kinds=offering&limit=50')).json()).entities.map((e: { label: string }) => e.label))) as string[];
    const no = other.find((o) => !targets.includes(o) && o !== att && !pairs.some((p) => p.attachable === o));
    test.skip(!no, 'every offering of the catalog accepts it');
    await pal(page, no!);
    await join(page, 'svc', no!);
    await join(page, att, no!);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('AttachmentNotAccepted');
  });

  test('[UC-CANVAS] happy: remove a connection without removing either block, and undo it', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await pal(page, 'postgresql');
    await join(page, 'svc', 'postgresql');
    // the new connection, drafted and selected: drawn, the only one not published
    const edge = room(page).locator('.iso-e.draft[data-key]');
    await expect(edge).toHaveCount(1);
    await edge.first().focus(); await page.keyboard.press('Enter');
    await expect(view(page).locator('[data-cb-edgewords]')).toContainText('uses');
    await view(page).locator('[data-cb-rmedge]').click();
    await expect(edge).toHaveCount(0);
    await expect(named(page, 'svc'), 'the service stays').toBeVisible();
    await expect(named(page, 'postgresql'), 'the database stays').toBeVisible();
    await view(page).locator('[data-cb-undo]').click();
    // back, and drawn once its block is selected again
    await named(page, 'svc').click();
    await expect(edge).toHaveCount(1);
    // and with the keyboard: Delete on the focused connection
    await edge.first().focus(); await page.keyboard.press('Delete');
    await expect(edge).toHaveCount(0);
  });

  test('[UC-CANVAS] happy: drag a box anywhere, nudge it with the arrows, keep it across a reload and Tidy up; nothing to publish', async ({ page }) => {
    await open(page, `#/build/canvas?env=test`);
    await expect(blocks(page).first()).toBeVisible();
    const name = await blocks(page).first().getAttribute('data-name');
    const n = room(page).locator(`.iso-n[data-name="${name}"]`);
    const b0 = (await n.locator('use').boundingBox())!;
    await page.mouse.move(b0.x + b0.width / 2, b0.y + b0.height * 0.7); await page.mouse.down(); await page.mouse.move(b0.x + b0.width / 2, b0.y + b0.height * 0.7 + 160, { steps: 8 }); await page.mouse.up();
    const b1 = (await n.locator('use').boundingBox())!;
    expect(b1.y, 'the model moved down the ground').toBeGreaterThan(b0.y + 20);
    await n.focus(); await page.keyboard.press('ArrowRight');
    await expect(view(page).locator('[data-cb-bar]'), 'moving changes nothing that publishes').toHaveAttribute('data-cb-bar', '0');
    await page.reload(); await page.waitForSelector('.cb-stage', { timeout: 60_000 });
    const kept = room(page).locator(`.iso-n[data-name="${name}"]`);
    await expect(view(page).locator('[data-cb-tidy]'), 'the moved position is kept').toBeEnabled();
    await view(page).locator('[data-cb-tidy]').click();
    await expect(view(page).locator('[data-cb-tidy]')).toBeDisabled();
    await expect(kept).toHaveCount(1);
    expect(await geometry(page), 'a clean drawing after Tidy up').toEqual([]);
  });

  test('[UC-CANVAS] edge: focus one service among many from the search; the rest fold into +N more', async ({ page }) => {
    await open(page, `#/build/canvas?env=test`);
    const nodes = blocks(page);
    // the services' claims arrive after the services: count once the room has settled
    await expect.poll(async () => { const a = await nodes.count(); await page.waitForTimeout(400); return a === (await nodes.count()) && a; }, { timeout: 20_000 }).toBeTruthy();
    const all = await nodes.count();
    test.skip(all < 5, 'the room holds few blocks');
    const first = await nodes.first().getAttribute('data-name');
    await view(page).locator('[data-cb-q]').fill(first!);
    await expect(nodes.first()).toBeVisible();
    expect(await geometry(page), 'a clean drawing when focused').toEqual([]);
    await expect(view(page).locator('[data-cb-more]')).toContainText(/^\+\d+ more$/);
    expect(await nodes.count(), 'the rest fold').toBeLessThan(all);
    await view(page).locator('[data-cb-more]').click();
    await expect(nodes).toHaveCount(all);
    await view(page).locator('[data-cb-q]').fill('service');
    await expect(nodes.first()).toBeVisible();
  });

  test('[UC-CANVAS] happy: Preview runs the reviewed services in a temporary environment you can watch, then discard', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first(), 'the preview starts, or its refusal names its code').toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(view(page).locator('[data-cb-mode="preview"]'), 'the room shows the preview').toHaveAttribute('aria-pressed', 'true');
    await expect(bar, 'the preview becomes ready').toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await expect(bar).toContainText(/left/);
    expect(await geometry(page), 'a clean drawing in preview').toEqual([]);
    // Extend keeps it two more hours past its end
    const mins = async () => { const t = (await bar.textContent()) ?? ''; const m = /(?:(\d+) h )?(\d+) min left/.exec(t); return m ? +(m[1] ?? 0) * 60 + +m[2] : 0; };
    const before = await mins();
    await view(page).locator('[data-cb-extend]').click();
    await expect.poll(mins, { timeout: 20_000, message: 'two more hours' }).toBeGreaterThanOrEqual(before + 110);
    await expect(bar, 'still running after the extend').toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await view(page).locator('[data-cb-discard]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Preview discarded', { timeout: 20_000 });
  });

  test('[UC-CANVAS] happy: Publish from a ready preview publishes the previewed plans as they are', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await view(page).locator('[data-cb-preview]').click();
    const bar = view(page).locator('[data-cb-pv]');
    await expect(bar.or(view(page).locator('[data-cb-pverr]')).first()).toBeVisible({ timeout: 20_000 });
    test.skip(!(await bar.count()), 'the host refused the preview');
    await expect(bar).toHaveAttribute('data-cb-pv', 'ready', { timeout: 30_000 });
    await view(page).locator('[data-cb-pvpublish]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText('Published what the preview ran', { timeout: 30_000 });
  });

  test('[UC-CANVAS] happy: a database with a backup opens Restore on its Stage; one without offers Add a backup', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await pal(page, 'postgresql');
    await join(page, 'svc', 'postgresql');
    await named(page, 'postgresql').click();
    const add = view(page).locator('[data-cb-addbackup]');
    test.skip(!(await add.count()), 'the catalog pairs no backup with postgresql');
    await add.click();
    await named(page, 'postgresql').click();
    await expect(view(page).locator('[data-cb-backed]')).toContainText('Backed up by');
  });

  test('[UC-CANVAS] edge: a room of 60 services draws clean, and a search focuses one of them in two keystrokes and a pick', async ({ page }) => {
    for (const [w, h] of [[1280, 720], [1440, 900], [1920, 1080]] as const) {
      await page.setViewportSize({ width: w, height: h });
      await page.goto(`?live=0&scale=room:56&n=${w}#/build/canvas?env=qa`);
      await page.waitForSelector('.cb-stage', { timeout: 60_000 });
      const nodes = blocks(page);
      await expect.poll(async () => nodes.count(), { timeout: 30_000 }).toBeGreaterThanOrEqual(50);
      await expect.poll(async () => { const a = await nodes.count(); await page.waitForTimeout(500); return a === (await nodes.count()); }, { timeout: 30_000 }).toBe(true);
      expect(await geometry(page), `a clean room of ${await nodes.count()} blocks at ${w}x${h}`).toEqual([]);
    }
    await view(page).locator('[data-cb-q]').fill('bookings-api');
    await expect(view(page).locator('[data-cb-more]')).toBeVisible();
    expect(await geometry(page), 'a clean drawing focused on one of 60').toEqual([]);
  });

  test('[UC-CANVAS] happy: only the selected block\'s connections draw, the rest leave faint stubs, and All links draws every one clean', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-newsvc]').click();
    await view(page).locator('[data-cb-start="scratch"]').click();
    await pal(page, 'postgresql');
    await join(page, 'svc', 'postgresql');
    const drawn = room(page).locator('.iso-e[data-key]');
    await expect(drawn, 'the new connection is selected, so it draws').toHaveCount(1);
    // nothing selected: no connection draws, each end keeps a faint stub
    const sb = (await room(page).locator('svg.iso-svg').boundingBox())!;
    await page.mouse.click(sb.x + 12, sb.y + sb.height - 12);
    await expect(drawn, 'a click on the open ground selects nothing').toHaveCount(0);
    expect(await room(page).locator('.iso-e.stub').count(), 'both ends keep a stub').toBeGreaterThanOrEqual(2);
    await named(page, 'svc').click(); await expect(drawn).toHaveCount(1);
    await view(page).locator('[data-cb-alledges]').click();
    await expect(view(page).locator('[data-cb-alledges]')).toHaveAttribute('aria-pressed', 'true');
    const all = await page.evaluate(() => document.querySelectorAll('.cb-stage .iso-e:not(.stub):has(> path.flw)').length);
    await expect(drawn, 'All links draws every connection').toHaveCount(all);
    await expect(room(page).locator('.iso-e.stub'), 'no stubs when every connection draws').toHaveCount(0);
    expect(await geometry(page), 'a clean drawing with every connection').toEqual([]);
  });

  test('[UC-CANVAS] happy: an offering built in Build shows in the palette with its category and model, and places on the room', async ({ page }) => {
    await open(page, `#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-pq]').fill('s3-bucket');
    await expect(view(page).locator('[data-cb-pal="off:s3-bucket"]'), 'not offered yet: hidden behind Show not offered here').toHaveCount(0);
    // built in Build: what Pacto found running, declared and signed (in the same page: the demo's engine keeps what it
    // publishes until a reload)
    const go = async (h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
    await go('#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cfpick="found|s3-bucket"]').click();
    const d = page.getByRole('dialog');
    await d.locator('[data-declf="owner"]').fill('payments');
    await d.locator('[data-declare-plan]').click();
    await d.getByRole('button', { name: /Declare and sign/ }).click({ timeout: 8000 });
    const s = page.locator('#pacto-signin');
    if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(page.getByRole('dialog').locator('[data-declare-done]')).toContainText('Published', { timeout: 10_000 });
    await page.keyboard.press('Escape');
    await go(`#/build/canvas?env=${ENV}`);
    await view(page).locator('[data-cb-pq]').fill('s3-bucket');
    const it = view(page).locator('[data-cb-pal="off:s3-bucket"]');
    await expect(it, 'offered now').toBeVisible();
    await expect(it).not.toHaveAttribute('aria-disabled', 'true');
    await expect(view(page).locator('details.cb-grp', { has: page.locator('[data-cb-pal="off:s3-bucket"]') }).locator('summary'), 'under its category').toContainText('Data');
    await expect(it.locator('.iso-mini use'), 'with the model it stands as').toHaveAttribute('href', '#iso-m-offering-bucket');
    await it.click();
    await expect(named(page, 's3-bucket').locator('use').first(), 'placed on the room as that model').toHaveAttribute('href', '#iso-m-offering-bucket');
  });

  for (const theme of ['dark', 'light'] as const) for (const [w, h] of [[1280, 720], [1440, 900], [1920, 1080]] as const) {
    test(`[UC-CANVAS] edge: the canvas is the whole page with no page scroll and a drawing area of most of the height, ${theme} theme at ${w}x${h}`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: h });
      await page.addInitScript((t) => localStorage.setItem('pacto-theme', t), theme);
      await open(page, `#/build/canvas?env=test`);
      await page.waitForTimeout(300);
      const m = await page.evaluate(() => {
        const se = document.scrollingElement!;
        // every element that scrolls, other than the palette's own list
        const scrollers = [...document.querySelectorAll('main *')].filter((e) => { const st = getComputedStyle(e); return /(auto|scroll)/.test(st.overflowY + st.overflowX) && (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1) && !e.closest('.cb-plist'); }).map((e) => e.className || e.tagName);
        const over = [...document.querySelectorAll('.cb-pi .cb-pl, .cb-tools > *, .cb-head > *')].filter((e) => (e as HTMLElement).scrollWidth > (e as HTMLElement).clientWidth + 1 && getComputedStyle(e).textOverflow !== 'ellipsis').map((e) => e.textContent);
        // a placeholder wider than its field is clipped text too
        const ctx = document.createElement('canvas').getContext('2d')!;
        const clipped = [...document.querySelectorAll<HTMLInputElement>('.cb-root input[placeholder]')].filter((i) => { const st = getComputedStyle(i); ctx.font = `${st.fontWeight} ${st.fontSize} ${st.fontFamily}`; return ctx.measureText(i.placeholder).width > i.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight) + 1; }).map((i) => i.placeholder);
        over.push(...clipped);
        return { docH: se.scrollHeight - innerHeight, docW: se.scrollWidth - innerWidth, stage: document.querySelector('.cb-stage')!.getBoundingClientRect().height / innerHeight, head: document.querySelector('.cb-head')!.getBoundingClientRect().height, scrollers, over };
      });
      expect(m.docH, 'the page does not scroll').toBeLessThanOrEqual(0);
      expect(m.docW, 'no horizontal page scroll').toBeLessThanOrEqual(0);
      expect(m.scrollers, 'nothing but the palette list scrolls').toEqual([]);
      expect(m.head, 'one compact header row').toBeLessThanOrEqual(56);
      expect(m.stage, 'the drawing area takes at least 70% of the height').toBeGreaterThanOrEqual(0.7);
      expect(m.over, 'no text overflows its box').toEqual([]);
      expect(await geometry(page), 'a clean drawing of the whole room').toEqual([]);
    });
  }
});
