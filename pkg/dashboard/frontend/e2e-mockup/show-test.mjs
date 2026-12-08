import * as ENV from './env.mjs';
// The global scope switch is gone: Home starts by role; Home, Delivery and Metrics carry a local "Showing" filter in the URL with clear;
// Waiting for you stays on top of Home whatever the filter; other pages show no filter.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const { real } = await import('./names.mjs'); const R = (h) => (ENV.REAL ? real(h) : h); // the real build opens the demo's names (names.mjs)
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { await p.goto(BASE + h); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(1200); };
await go('#/'); ok(!(await p.locator('#scope, #scope-sel').count()), 'no scope switch in the top bar');
ok(new RegExp(R('payments-edge') + ' \\(your team\\)').test(await p.textContent('#show-row')) && (await p.isVisible('#me-queue')), 'Home starts on the person\'s team, with Waiting for you');
// another team than the person's: the mockup reads its seed model; the real build reads the filter's own Other teams group
const other = ENV.REAL ? await (async () => { await p.click('#show-row .show-btn'); await p.waitForTimeout(400); const t = await p.$$eval('#show-lb .lbx-g', (g) => { const o = g.find((x) => /Other teams/.test(x.textContent)); let n = o?.nextElementSibling; while (n && !n.matches('[role=option]')) n = n.nextElementSibling; return n?.getAttribute('data-v') || ''; }); await p.keyboard.press('Escape'); return t; })()
  : await p.evaluate(() => groupRows('team').map((r) => r.k).find((k) => k !== '(no owner)' && !myTeams().includes(k)));
await p.click('#show-row .show-btn'); await p.keyboard.type(other); await p.keyboard.press('Enter'); await p.waitForTimeout(1300);
// the real build keeps Waiting for you in the queue beside the map on a team's scope (#me-queue, home-11) and as #wfy on the fleet's
ok(decodeURIComponent(await p.evaluate(() => location.hash)).includes('show=' + other) && ((await p.isVisible('#wfy')) || (ENV.REAL && (await p.isVisible('#me-queue')))) && (await p.locator('.show-clear').count()) === 1, `choosing ${other} puts it in the URL; Waiting for you stays; a clear link appears`);
await p.click('.show-clear'); await p.waitForTimeout(1300); ok(!/show=/.test(await p.evaluate(() => location.hash)) && /Your team/.test(await p.textContent('#show-row')), '· clear goes back to the role default');
await go('#/?show=all'); ok((await p.isVisible('#wfy')) && /Everything/.test(await p.textContent('#show-row')) && (await p.isVisible('#fed')), 'Everything: Waiting for you on top, installations listed');
const opts = await p.$$eval('#show-lb .lbx-g', (g) => g.map((x) => x.textContent.trim())); // the real build lists child installations under Installations on Home only: the map cannot scope to one (ShowChip.svelte)
const want = ENV.REAL ? 'Your teams,Other teams' : 'Your teams,Other teams,Installations'; ok(opts.join() === want, `the filter lists ${want.replace(/,/g, ', ')} (${opts.join(', ')})`);
for (const r of ['#/delivery', '#/metrics']) { await go(r); ok((await p.locator('#app .ph .show-f').count()) === 1, `${r} has the Showing filter`); }
for (const r of ['#/services/invoices', '#/offerings', '#/build', '#/sources', '#/settings']) { await go(R(r)); ok(!(await p.locator('#app .show-f').count()), `${r} shows no filter`); }
await go('#/?show=all'); { const ax = await new AxeBuilder({ page: p }).include('#show-row').include('#wfy').analyze(); ok(!ax.violations.length, `axe on the filter and Waiting for you: ${ax.violations.map((v) => v.id).join(',') || 0}`); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `SHOW FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'showing filter: ALL PASS'); await b.close();
