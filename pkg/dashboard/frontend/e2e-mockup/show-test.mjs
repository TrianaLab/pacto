import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('show-test'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// The global scope switch is gone: Home starts by role; Home, Delivery and Metrics carry a local "Showing" filter in the URL with clear;
// Waiting for you stays on top of Home whatever the filter; other pages show no filter.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { await p.goto(BASE + h); await p.waitForTimeout(1200); };
await go('#/'); ok(!(await p.locator('#scope, #scope-sel').count()), 'no scope switch in the top bar');
ok(/payments-edge \(your team\)/.test(await p.textContent('#show-row')) && (await p.isVisible('#me-queue')), 'Home starts on the person\'s team, with Waiting for you');
const other = await p.evaluate(() => groupRows('team').map((r) => r.k).find((k) => k !== '(no owner)' && !myTeams().includes(k)));
await p.click('#show-row .show-btn'); await p.keyboard.type(other); await p.keyboard.press('Enter'); await p.waitForTimeout(1300);
ok(decodeURIComponent(await p.evaluate(() => location.hash)).includes('show=' + other) && (await p.isVisible('#wfy')) && (await p.locator('.show-clear').count()) === 1, `choosing ${other} puts it in the URL; Waiting for you stays; a clear link appears`);
await p.click('.show-clear'); await p.waitForTimeout(1300); ok(!/show=/.test(await p.evaluate(() => location.hash)) && /Your team/.test(await p.textContent('#show-row')), '· clear goes back to the role default');
await go('#/?show=all'); ok((await p.isVisible('#wfy')) && /Everything/.test(await p.textContent('#show-row')) && (await p.isVisible('#fed')), 'Everything: Waiting for you on top, installations listed');
const opts = await p.$$eval('#show-lb .lbx-g', (g) => g.map((x) => x.textContent.trim())); ok(opts.join() === 'Your teams,Other teams,Installations', `the filter lists your teams, other teams and installations (${opts.join(', ')})`);
for (const r of ['#/delivery', '#/metrics']) { await go(r); ok((await p.locator('#app .ph .show-f').count()) === 1, `${r} has the Showing filter`); }
for (const r of ['#/services/invoices', '#/offerings', '#/build', '#/sources', '#/settings']) { await go(r); ok(!(await p.locator('#app .show-f').count()), `${r} shows no filter`); }
await go('#/?show=all'); { const ax = await new AxeBuilder({ page: p }).include('#show-row').include('#wfy').analyze(); ok(!ax.violations.length, `axe on the filter and Waiting for you: ${ax.violations.map((v) => v.id).join(',') || 0}`); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `SHOW FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'showing filter: ALL PASS'); await b.close();
