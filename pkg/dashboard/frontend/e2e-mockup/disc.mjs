import * as ENV from './env.mjs';
// Discoverability of Create ▾ (offering, golden path, environment, gate…): 1 click from the Overview, 2 from any page (nav + button), and through Ctrl K.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const isChooser = async (p) => { const h = await p.evaluate(() => location.hash); return (/kind=offering&step=2/.test(h) && /New offering/.test(await p.textContent('#app .ph h1'))) || (/#\/build\/new\?step=1$/.test(h) && /What do you want to create/.test(await p.textContent('#app .ph h1'))) || (/kind=(golden-path|gate)&step=2/.test(h) && /New (golden path|gate)/.test(await p.textContent('#app .ph h1'))); };
// what the page shows when Create ▾ cannot be found: the address, the view and whether the engine or a sign-in holds it
const why = (p) => p.evaluate(() => `${location.hash} view=${document.querySelector('.view.on')?.id || 'none'} h1=${document.querySelector('h1')?.textContent?.trim().slice(0, 30) || 'none'} signin=${!!document.querySelector('#pacto-signin')?.checkVisibility?.()} createm=${document.querySelectorAll('[data-createm]').length}`).catch((e) => e.message);
const openCreate = async (p, scope) => { await p.locator(`${scope} [data-createm]`).first().click().catch(async (e) => { throw new Error(`${e.message.split('\n')[0]} (${await why(p)})`); }); await p.waitForTimeout(200); await p.locator(`.menu-pop a`, { hasText: "Offering" }).first().click(); };
const jobs = [];
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  await p.goto(BASE + '#/?scope=fleet'); await ENV.booted(p, 60000); await p.waitForTimeout(900); // a loaded runner boots the engine for longer
  const btn = p.locator('.view.on [data-createm]').first(); out.push(`${w} overview: visible=${await btn.isVisible()}`); await openCreate(p, '.view.on'); await p.waitForTimeout(500); out.push(`${w} overview Create ▾ Offering -> New offering: ${await isChooser(p)}`);
  for (const r of ['#/?scope=me', '#/services/invoices', '#/delivery', '#/metrics', '#/sources']) {
    await p.goto(BASE + '&n=' + Math.random() + r); await ENV.booted(p, 60000); await p.waitForTimeout(700);
    if (w < 1000) { await p.click('#menu-btn'); await p.waitForTimeout(200); }
    await p.click('.side a[data-route=build]'); await p.waitForTimeout(500);
    await openCreate(p, '#app'); await p.waitForTimeout(500); out.push(`${w} ${r} nav + Create ▾ -> New offering: ${await isChooser(p)}`);
  }
  for (const term of ['create', 'block', 'golden path', 'build']) {
    await p.goto(BASE + '&n=' + Math.random() + '#/services'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200);
    const first = (await p.textContent('#sres [role=option]')).trim(); await p.keyboard.press('Enter'); await p.waitForTimeout(500); out.push(`${w} Ctrl K "${term}": first="${first.slice(0, 40)}" -> chooser: ${await isChooser(p)}`);
  }
})()));

// Check a change: one global entry (Overview + Ctrl K), picker with autocomplete, no preselection, lands on the service Changes view
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  await p.goto(BASE + '#/'); await ENV.booted(p, 60000); await p.waitForTimeout(900); const ov = p.getByRole('link', { name: 'Check a change' }).first(); out.push(`${w} overview Check a change visible=${await ov.isVisible()}`); await ov.click(); await p.waitForTimeout(400);
  out.push(`${w} picker opens empty (no preselection): ${(await p.inputValue('#chg-q')) === '' && /#\/changes$/.test(await p.evaluate(() => location.hash))}`);
  out.push(`${w} picker suggests before typing: ${(await p.locator('#chg-l .chg-o').count()) > 0}`);
  await p.fill('#chg-q', 'zzzz'); await p.waitForTimeout(100); out.push(`${w} empty state says what to type: ${await p.isVisible('.chg-empty')}`);
  await p.fill('#chg-q', 'invoi'); await p.waitForTimeout(100); out.push(`${w} type-ahead finds invoices: ${/invoices/.test(await p.textContent('#chg-l'))}`);
  await p.fill('#chg-q', 'pay'); await p.waitForTimeout(100); await p.keyboard.press('ArrowDown'); const sel = await p.getAttribute('#chg-l [aria-selected="true"]', 'data-chgv'); await p.keyboard.press('Enter'); await p.waitForTimeout(500);
  out.push(`${w} keyboard Enter lands on ${sel} Changes: ${(await p.evaluate(() => location.hash)).startsWith('#/services/' + sel + '/changes')}`);
  await p.goto(BASE + '#/changes'); await ENV.booted(p, 60000); await p.waitForTimeout(400); out.push(`${w} recent item first: ${(await p.getAttribute('#chg-l .chg-o', 'data-chgv')) === sel}`);
  await p.keyboard.press('Control+k'); await p.fill('#sq', 'check a change'); await p.waitForTimeout(200); await p.keyboard.press('Enter'); await p.waitForTimeout(400); out.push(`${w} Ctrl K "check a change" -> picker: ${/#\/changes$/.test(await p.evaluate(() => location.hash))}`);
  await p.goto(BASE + '#/changes?svc=invoices'); await ENV.booted(p, 60000); await p.waitForTimeout(500); out.push(`${w} old #/changes?svc= redirects: ${(await p.evaluate(() => location.hash)).startsWith('#/services/invoices/changes')}`);
  out.push(`${w} no Change analysis nav item: ${!(await p.$('.side a[data-route=changes]'))}`);
})()));

// Consolidated navigation: Ctrl K "services", "owners", "teams", "domains" land on the Overview with the right grouping; no list pages in the nav
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const [term, g] of [['services', 'domain'], ['owners', 'team'], ['teams', 'team'], ['domains', 'domain'], ['clusters', 'cluster']]) {
    await p.goto(BASE + '&n=' + Math.random() + '#/metrics'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200); await p.keyboard.press('Enter'); await p.waitForTimeout(700);
    const hsh = await p.evaluate(() => location.hash); const pressed = await p.getAttribute(`#seg-group [data-v="${g}"]`, 'aria-pressed');
    out.push(`${w} Ctrl K "${term}" -> Overview grouped by ${g}: ${hsh === '#/?group=' + g && pressed === 'true'}`); }
  const nav = await p.$$eval('.side a[data-route]', (as) => as.map((a) => a.dataset.route).join(','));
  out.push(`${w} nav is Home, Build, Offerings, Delivery, Metrics, Data sources, Audit log, Settings: ${nav === 'home,build,offerings,delivery,metrics,sources,audit,settings'}`);
  for (const [old, g] of [['#/services', 'domain'], ['#/owners', 'team'], ['#/domains', 'domain'], ['#/services?domain=billing', 'domain']]) { await p.goto(BASE + '&n=' + Math.random() + old); await ENV.booted(p, 60000); await p.waitForTimeout(700); const hsh = await p.evaluate(() => location.hash); out.push(`${w} ${old} redirects to Overview group=${g}${/domain=billing/.test(old) ? ' with the chip' : ''}: ${hsh.startsWith('#/?') && hsh.includes('group=' + g) && (!/domain=billing/.test(old) || (await p.isVisible('#ov-chip')))}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/glossary'); await ENV.booted(p, 60000); await p.waitForTimeout(500); out.push(`${w} glossary explains Group by: ${/Group by/.test(await p.textContent('#app'))}`);
  out.push(`${w} Start here names the Overview grouping: ${/groups the fleet by domain, team or cluster/.test(await p.textContent('#hint'))}`);
})()));
// Build: a first-time user reaches "from scratch <kind>" in 1 click from #/build through a visible labelled control, for every kind
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const [kind, word] of [['environment', 'environment'], ['offering', 'offering'], ['golden-path', 'golden path'], ['gate', 'gate or policy']]) { // agent access and integrations are created where they live (Settings › Agents, Data sources)
    await p.goto(BASE + '&n=' + Math.random() + '#/build'); await ENV.booted(p, 60000); await p.waitForTimeout(700);
    const l = p.getByRole('link', { name: `New ${word}`, exact: true }).first(); const vis = (await l.count()) && (await l.isVisible());
    if (!vis) { out.push(`${w} #/build "+ New ${word}" visible: false`); continue; }
    await l.click(); await p.waitForTimeout(500); const hsh = await p.evaluate(() => location.hash);
    out.push(`${w} #/build "+ New ${word}" -> from scratch ${kind} in 1 click: ${hsh.includes('from=scratch') && hsh.includes('kind=' + kind) && /from scratch/i.test(await p.textContent('#app .ph'))}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/build'); await ENV.booted(p, 60000); await p.waitForTimeout(700); out.push(`${w} #/build primary Create ▾ visible: ${await p.locator('#app [data-createm].btn.primary').first().isVisible()}`);
  for (const [r, t] of [['#/offerings', '+ New offering'], ['#/offerings?tab=golden-paths', '+ New golden path'], ['#/sources', 'Connect a data source'], ['#/settings', '+ New agent access']]) { await p.goto(BASE + '&n=' + Math.random() + r); await ENV.booted(p, 60000); await p.waitForTimeout(600); out.push(`${w} ${r} "${t}" visible: ${await p.getByRole('link', { name: t.replace('+ ', '') }).first().isVisible()}`); }
})()));

// Home: My work and Overview are one page; Ctrl K "my work", "overview", "home" land on it; #/me redirects to Home with scope Me
jobs.push(...[[1440, 900], [390, 844]].map(([w, h]) => (async () => { /* every block and width in parallel */
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const term of ['my work', 'overview', 'home']) { await p.goto(BASE + '&n=' + Math.random() + '#/metrics'); await ENV.booted(p, 60000); await p.waitForTimeout(600); await p.keyboard.press('Control+k'); await p.fill('#sq', term); await p.waitForTimeout(200); const first = (await p.textContent('#sres [role=option]')).trim(); await p.keyboard.press('Enter'); await p.waitForTimeout(700); out.push(`${w} Ctrl K "${term}" -> Home (first "${first.slice(0, 30)}"): ${/^#\/(\?|$)/.test(await p.evaluate(() => location.hash)) && (await p.textContent('#title')) === 'Home'}`); }
  await p.goto(BASE + '&n=' + Math.random() + '#/me'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} #/me redirects to Home, which starts on your team with Waiting for you: ${(await p.evaluate(() => location.hash)) === '#/' && (await p.isVisible('#me-queue')) && /Your team/.test(await p.textContent('#show-row'))}`);
  out.push(`${w} no global scope switch in the top bar: ${!(await p.locator('#scope, #scope-sel').count())}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/?show=all'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} Showing Everything shows the platform card and Waiting for you stays on top: ${(await p.isVisible('#ov-lead .ovblocks')) && (await p.isVisible('#wfy'))}`);
  out.push(`${w} Group by works with Everything: ${await p.isVisible('#seg-group')}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/services/invoices'); await ENV.booted(p, 60000); await p.waitForTimeout(700); out.push(`${w} pages other than Home, Delivery and Metrics show no filter: ${!(await p.locator('.show-f').count())}`);
  await p.goto(BASE + '&n=' + Math.random() + '#/'); await ENV.booted(p, 60000); await p.waitForTimeout(1200); out.push(`${w} Group by and search work on your team: ${(await p.isVisible('#seg-group')) && (await p.isVisible('#q'))}`);
})()));
await Promise.all(jobs); console.log(out.join('\n')); await b.close();
