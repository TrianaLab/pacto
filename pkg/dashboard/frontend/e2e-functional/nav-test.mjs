import * as ENV from './env.mjs';
// Sidebar: Home, Build, Offerings, Delivery, Metrics on top; Data sources ... Settings (incl. Audit log) pinned at the bottom; no section labels;
// collapses to icons (toggle, "[" shortcut, remembered, collapsed by default below 1180px); drawer on 390; axe 0, no h-scroll.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const page = async (w, h = 900) => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const p = await c.newPage(); const g0 = p.goto.bind(p); p.goto = async (u) => { for (let i = 0; ; i++) { try { return await g0(u); } catch (e) { if (i === 3 || !/ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 600)); } } }; p.on('pageerror', (e) => errs.push(e.message)); return p; };
let p = await page(1440); await p.goto(BASE + '#/build'); await p.waitForTimeout(800);
const navAll = await p.$$eval('.side a[data-route]', (a) => a.map((x) => x.dataset.route)); const groups = await p.$$eval('.side [role=group] > .side-h', (h) => h.map((x) => x.textContent.trim()));
ok(navAll.join(',') === 'home,delivery,offerings,build,metrics,sources,audit,settings', `order: Home, Delivery, Offerings, then Build and Metrics, then Data sources, Audit log and Settings (${navAll.join(',')})`);
ok(groups.join(',') === 'Your work,Platform,Admin', `three groups: ${groups.join(',')}`);
ok(await p.evaluate(() => document.querySelector('#nav-col').getBoundingClientRect().top < document.querySelector('.side a[data-route="home"]').getBoundingClientRect().top), 'the collapse toggle sits at the top of the sidebar');
ok(!(await p.evaluate(() => document.body.classList.contains('nav-c'))), '1440 without a saved choice: expanded');
await p.click('#nav-col'); await p.waitForTimeout(250);
ok(await p.evaluate(() => document.body.classList.contains('nav-c')), 'the bottom toggle collapses to icons');
const wSide = await p.$eval('.side', (s) => s.getBoundingClientRect().width); ok(wSide <= 64, `collapsed width ${Math.round(wSide)}px`);
const names = await p.$$eval('.side a[data-route]', (as) => as.map((a) => { const r = a.getBoundingClientRect(); return [a.dataset.route, (a.innerText || '').trim(), r.width]; }));
ok(await p.$$eval('.side .nl', (n) => n.every((x) => x.getBoundingClientRect().width <= 1)), 'labels are hidden visually when collapsed');
const ax = await new AxeBuilder({ page: p }).include('#side').analyze(); ok(!ax.violations.length, `axe 0 on the collapsed sidebar: ${ax.violations.map((v) => v.id).join(',') || 0}`);
const acc = await p.$$eval('.side a[data-route]', (as) => as.map((a) => [a.querySelector('.nl')?.textContent.trim() || '', a.dataset.tip || '']));
ok(acc.length === navAll.length && acc.every(([n, t]) => n && n === t) && acc.map((x) => x[0]).join(',') === 'Home,Delivery,Offerings,Build,Metrics,Data sources,Audit log,Settings', `icon-only links keep their accessible names (${acc.map((x) => x[0]).join(',')})`);
await p.hover('.side a[data-route="delivery"]'); await p.waitForTimeout(150); const tip = await p.$eval('.side a[data-route="delivery"]', (a) => getComputedStyle(a, '::after').content); ok(/Delivery/.test(tip), `tooltip on hover shows the label (${tip})`);
ok(await p.waitForSelector('.side a[data-route="home"] .count', { state: 'visible', timeout: 15000 }).then(() => true, () => false) && !(await p.$('.side a[data-route="delivery"] .count')), 'one badge, on the Home icon'); // the real build reads the attention after it boots
await p.reload(); await p.waitForTimeout(700); ok(await p.evaluate(() => document.body.classList.contains('nav-c')), 'collapsed state remembered across reloads');
await p.locator('#main').click({ position: { x: 5, y: 5 } }).catch(() => {}); await p.keyboard.press('['); await p.waitForTimeout(200); ok(!(await p.evaluate(() => document.body.classList.contains('nav-c'))), '"[" expands it again');
await p.keyboard.press('?'); await p.waitForTimeout(200); ok(/Collapse or expand the sidebar/.test(await p.textContent('#dlg-root')), 'the keys dialog lists "["'); await p.keyboard.press('Escape');
ok(!(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)), 'no horizontal scroll at 1440');
p = await page(1100); await p.goto(BASE + '#/'); await p.waitForTimeout(800); ok(await p.evaluate(() => document.body.classList.contains('nav-c')), '1100 without a saved choice: collapsed by default');
ok(!(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)), 'no horizontal scroll at 1100 collapsed');
const icons = await p.$$eval('.side a[data-route] svg', (s) => s.map((x) => x.innerHTML)); ok(icons.length === navAll.length && new Set(icons).size === icons.length, `${icons.length} distinct icons, one per link`);
await p.screenshot({ path: ENV.ART + '/consolidate/sidebar-collapsed-1100.png', clip: { x: 0, y: 0, width: 400, height: 900 } });
p = await page(390, 844); await p.goto(BASE + '#/build'); await p.waitForTimeout(700); ok((await p.$eval('.side a[data-route="home"]', (a) => a.getBoundingClientRect().right)) <= 0, '390: the sidebar is a drawer, closed');
await p.click('#menu-btn'); await p.waitForTimeout(300); ok(await p.isVisible('.side a[data-route="home"] .nl') && !(await p.isVisible('#nav-col')), '390: the drawer opens with labels and no collapse toggle');
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); const nF = out.filter((x) => x.startsWith('FAIL')).length; console.log(nF ? `NAV FAILS ${nF}` : 'nav: ALL PASS'); await b.close(); process.exit(nF ? 1 : 0);
