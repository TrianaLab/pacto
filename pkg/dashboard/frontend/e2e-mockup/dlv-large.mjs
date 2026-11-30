import * as ENV from './env.mjs';
// ?org=large on the map: environments from data in order, prod dots grouped, wave progress, held/unknown targets, details panel with
// 60 grouped targets and a filter, temporary as one box, Code shows the ladder, fits without horizontal scroll at 1440 and 390, flat has no arrows.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0&org=large';
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const noX = (p) => p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth && ![...document.querySelectorAll('*')].some((el) => /auto|scroll/.test(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth + 1 && el.checkVisibility()));
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  const names = await p.$$eval(w > 700 ? '#lm-host .lm-nb' : '#lm-host .mt-list .mt-sb b, #lm-host .lm-nb[data-envd]', (x) => x.map((e) => e.textContent)); ok(names.slice().sort().join(',') === 'Temporary,batch-soak,build,integration,partner-uat,pre-prod,prod,prod-canary' && names.indexOf('build') < names.indexOf('integration') && names.indexOf('prod-canary') < names.indexOf('prod'), `${w} environments from data, stations in promotion order: ${names}`);
  ok(await p.locator('#lm-host .lm-port').count() === 8 && await p.locator('#lm-host .mt-leg .mt-lb').count() === 3, `${w} 8 connections over 3 ladders (branch at integration, merge into prod)`);
  ok(await noX(p), `${w} no horizontal scroll anywhere`);
  const prod = p.locator('#lm-host [data-env="prod"]'); if (w > 700) { const lab = await prod.locator('.lm-dots').getAttribute('aria-label');
  ok(/60 targets: 52 current, 5 rolling, 2 held, 1 unknown/.test(lab), `${w} prod dots summarise: ${lab}`);
  ok(await prod.locator('.lmd').count() === 60 && await prod.locator('.lm-dg').count() === 4, `${w} 60 dots in 4 groups (3 + folded)`);
  ok(await prod.locator('.lmd-got').count() === 12, `${w} wave progress: 12 dots filled`);
  ok(await prod.locator('.lmd-held').count() === 2 && await prod.locator('.lmd-unknown').count() === 1, `${w} held and unknown targets marked`);
  const gates = await p.locator('#lm-host .lm-port[data-edge="prod-canary>prod"] .lm-g').allTextContents(); ok(gates.join(',') === 'impact,readiness 70,person,waves', `${w} gates on the arrow into prod: ${gates}`); }
  await p.locator('#lm-host [data-mst="prod"]:visible').first().click(); await p.waitForTimeout(600); ok(/focus=env%3Aprod/.test(await p.evaluate(() => location.hash)), `${w} prod zooms in on the map`); const dlg = p.locator('#lm-host .mt-card');
  ok(await dlg.locator('.envc').count() === 60, `${w} details: 60 targets`); ok((await dlg.locator('.envg h4').allTextContents()).some((t) => /region/.test(t)), `${w} grouped by region`);
  await dlg.locator('[data-envf]').fill('tenant-g'); await p.waitForTimeout(150); const shown = await dlg.locator('.envc:visible').allTextContents(); ok(shown.length >= 1 && shown.every((t) => /tenant-g/.test(t)), `${w} filter narrows to ${shown.length}`);
  await dlg.locator('.envc:visible').first().click(); await p.waitForTimeout(500); ok(/#\/clusters\/tenant-g/.test(await p.evaluate(() => location.hash)), `${w} target opens the cluster`);
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); const t = p.locator('#lm-host [data-env="temporary"]'); ok(/40/.test(await t.locator('.lm-nc').textContent()) && await t.locator('.lmd').count() === 40, `${w} temporary: one box, 40 dots`);
  await t.locator('.lm-nb').click(); await p.waitForTimeout(300); ok(await p.locator('#dlg-root .envc').count() === 40, `${w} temporary details list all 40`); await p.keyboard.press('Escape');
  await p.goto(BASE + '#/delivery?focus=env:pre-prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); ok(/inferred from namespaces \*-preprod/.test(await p.textContent('#lm-host .mt-card')) && /Build › Environments/.test(await p.textContent('#lm-host .mt-card')), `${w} Why? shows provenance and where it is edited`); await p.keyboard.press('Escape'); await p.waitForTimeout(500);
  await p.click('.code-btn'); await p.waitForTimeout(300); ok(/prod-canary/.test(await p.textContent('#dlg-root')) && /upstreams: \[integration\]/.test(await p.textContent('#dlg-root')) && /provenance/.test(await p.textContent('#dlg-root')), `${w} Code shows the org ladder`); await p.keyboard.press('Escape');
  await p.goto(BASE.replace('large', 'flat') + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); ok(/no promotion order/.test(await p.textContent('#lm-h')) && await p.locator('#lm-host .lm-c, #lm-host .lm-port').count() === 0 && await p.locator('#lm-host .lm-n').count() === 3, `${w} flat: 3 cluster groups, no arrows`); ok(await noX(p), `${w} flat: no horizontal scroll`);
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
