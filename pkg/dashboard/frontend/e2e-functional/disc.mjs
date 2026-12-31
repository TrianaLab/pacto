import * as ENV from './env.mjs';
// Discoverability of Build's three doors (cold test 8): Create ▾ on Home names them, Build lists them, each a click from its start, and Ctrl K lands every create word on a door's start.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const DOORS = ['#/build/service', '#/build/path', '#/build/catalog'];
// isStart: the page is one door's start (or a goal's start behind one), with its heading drawn
const isStart = async (p, door) => { const h = await p.evaluate(() => location.hash); const at = door ? h.startsWith(door) : /^#\/(build(\/(service|path|catalog|new\?goal=)|\/?$|\?)|sources\/connect)/.test(h); return at && !!(await p.textContent('#app h1').catch(() => '')); };
// what the page shows when Create ▾ cannot be found: the address, the view and whether the engine or a sign-in holds it
const why = (p) => p.evaluate(() => `${location.hash} view=${document.querySelector('.view.on')?.id || 'none'} h1=${document.querySelector('h1')?.textContent?.trim().slice(0, 30) || 'none'} signin=${!!document.querySelector('#pacto-signin')?.checkVisibility?.()} createm=${document.querySelectorAll('[data-createm]').length}`).catch((e) => e.message);
const openCreate = async (p, scope) => { await p.locator(`${scope} [data-createm]`).first().click().catch(async (e) => { throw new Error(`${e.message.split('\n')[0]} (${await why(p)})`); }); await p.waitForTimeout(200); await p.locator('.menu-pop [data-create-door="catalog"]').first().click(); };
const jobs = [];
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  await p.goto(BASE + '#/?scope=fleet'); await ENV.booted(p, 60000); await p.waitForTimeout(900); // a loaded runner boots the engine for longer
  const btn = p.locator('.view.on [data-createm]').first(); out.push(`${w} overview: visible=${await btn.isVisible()}`); await openCreate(p, '.view.on'); await p.waitForTimeout(500); out.push(`${w} overview Create ▾ The catalog -> the catalog: ${await isStart(p, '#/build/catalog')}`);
  for (const r of ['#/?scope=me', '#/services/invoices', '#/delivery', '#/metrics', '#/build/path/sources']) {
    await p.goto(BASE + '&n=' + Math.random() + r); await ENV.booted(p, 60000); await p.waitForTimeout(700);
    if (w < 1000) { await p.click('#menu-btn'); await p.waitForTimeout(200); }
    await p.click('.side a[data-route=build]'); await p.waitForSelector('#app [data-bk-door]', { timeout: 15000 }).catch(() => {});
    await p.click('#app [data-bk-door="catalog"]').catch(() => {}); await p.waitForTimeout(500); out.push(`${w} ${r} nav + The catalog -> the catalog: ${await isStart(p, '#/build/catalog')}`);
  }
  for (const term of ['create', 'block', 'golden path', 'build']) {
    await p.goto(BASE + '&n=' + Math.random() + '#/services'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200);
    const first = (await p.textContent('#sres [role=option]')).trim(); await p.keyboard.press('Enter'); await p.waitForTimeout(500); out.push(`${w} Ctrl K "${term}": first="${first.slice(0, 40)}" -> a door's start: ${await isStart(p)}`);
  }
})()));

// Check a change (#600 M16): no global picker; the old #/changes addresses land on the service's Changes, or on Home
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  await p.goto(BASE + '#/changes?svc=invoices'); await ENV.booted(p, 60000); await p.waitForTimeout(500); out.push(`${w} old #/changes?svc= redirects: ${(await p.evaluate(() => location.hash)).startsWith('#/services/invoices/changes')}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/changes'); await ENV.booted(p, 60000); await p.waitForTimeout(500); out.push(`${w} old #/changes lands on Home: ${/^#\/(\?|$)/.test(await p.evaluate(() => location.hash))}`);
  out.push(`${w} no Change analysis nav item: ${!(await p.$('.side a[data-route=changes]'))}`);
})()));

// Consolidated navigation: Ctrl K "services", "owners", "teams", "domains" land on the Overview with the right grouping; no list pages in the nav
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const [term, g] of [['services', 'domain'], ['owners', 'team'], ['teams', 'team'], ['domains', 'domain'], ['clusters', 'env']]) {
    await p.goto(BASE + '&n=' + Math.random() + '#/metrics'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200); await p.keyboard.press('Enter'); await p.waitForTimeout(700);
    const hsh = await p.evaluate(() => location.hash); const pressed = await p.getAttribute(`#seg-group [data-v="${g}"]`, 'aria-pressed');
    out.push(`${w} Ctrl K "${term}" -> Overview grouped by ${g}: ${hsh === '#/?group=' + g && pressed === 'true'}`); }
  const nav = await p.$$eval('.side a[data-route]', (as) => as.map((a) => a.dataset.route).join(','));
  out.push(`${w} nav is Home, Delivery, Offerings, Build, Metrics, Data sources, Audit log, Settings: ${nav === 'home,delivery,offerings,build,metrics,sources,audit,settings'}`);
  for (const [old, g] of [['#/services', 'domain'], ['#/owners', 'team'], ['#/domains', 'domain'], ['#/services?domain=billing', 'domain']]) { await p.goto(BASE + '&n=' + Math.random() + old); await ENV.booted(p, 60000); await p.waitForTimeout(700); const hsh = await p.evaluate(() => location.hash); out.push(`${w} ${old} redirects to Overview group=${g}${/domain=billing/.test(old) ? ' with the chip' : ''}: ${hsh.startsWith('#/?') && hsh.includes('group=' + g) && (!/domain=billing/.test(old) || (await p.isVisible('#ov-chip')))}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/glossary'); await ENV.booted(p, 60000); await p.waitForTimeout(500); out.push(`${w} glossary explains Group by: ${/Group by/.test(await p.textContent('#dlg-root'))}`);
})()));
// Build: a first-time user sees three doors on #/build and reaches each door's start in 1 click; the catalog offers its two starts
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const d of ['service', 'platform', 'catalog']) {
    await p.goto(BASE + '&n=' + Math.random() + '#/build'); await ENV.booted(p, 60000); await p.waitForTimeout(700);
    const l = p.locator(`#app [data-bk-door="${d}"]`).first(); if (!((await l.count()) && (await l.isVisible()))) { out.push(`${w} #/build door ${d} visible: false`); continue; }
    await l.click(); await p.waitForTimeout(500); out.push(`${w} #/build door ${d} -> its start in 1 click: ${await isStart(p, DOORS[['service', 'platform', 'catalog'].indexOf(d)])}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/build'); await ENV.booted(p, 60000); await p.waitForTimeout(700); out.push(`${w} #/build has three doors and no Create ▾: ${(await p.locator('#app [data-bk-door]').count()) === 3 && !(await p.locator('#app [data-createm]').count())}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/build/catalog'); await ENV.booted(p, 60000); await p.waitForTimeout(700);
  for (const t of ['Offer to teams', 'Save as a golden path']) out.push(`${w} the catalog "${t}" visible: ${await p.getByRole('link', { name: t, exact: true }).first().isVisible()}`);
})()));

// Home: My work and Overview are one page; Ctrl K "my work", "overview", "home" land on it; #/me redirects to Home on your team
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const term of ['my work', 'overview', 'home']) { await p.goto(BASE + '&n=' + Math.random() + '#/metrics'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200); const first = (await p.textContent('#sres [role=option]')).trim(); await p.keyboard.press('Enter'); await p.waitForTimeout(700); out.push(`${w} Ctrl K "${term}" -> Home (first "${first.slice(0, 30)}"): ${/^#\/(\?|$)/.test(await p.evaluate(() => location.hash)) && (await p.textContent('#title')) === 'Home'}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/me'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} #/me redirects to Home, which starts on your team with Waiting for you: ${(await p.evaluate(() => location.hash)) === '#/' && (await p.isVisible('#me-queue')) && /Your team/.test(await p.textContent('[data-lbx="show"]'))}`);
  out.push(`${w} no global scope switch in the top bar: ${!(await p.locator('#scope, #scope-sel').count())}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/?show=all'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} Showing Everything shows the platform card and Waiting for you stays on top: ${(await p.isVisible('#ov-lead .ovblocks')) && (await p.isVisible('#me-queue'))}`);
  out.push(`${w} Group by works with Everything: ${await p.isVisible('#seg-group')}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/services/invoices'); await ENV.booted(p, 60000); await p.waitForTimeout(700); out.push(`${w} pages other than Home, Delivery and Metrics show no filter: ${!(await p.locator('.show-f').count())}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} Group by and search work on your team: ${(await p.isVisible('#seg-group')) && (await p.isVisible('#q'))}`);
})()));
await Promise.all(jobs); console.log(out.join('\n')); await b.close();
