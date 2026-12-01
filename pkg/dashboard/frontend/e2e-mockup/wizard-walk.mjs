import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('wizard-walk'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// Walk every wizard end to end: on each step the primary action must advance (the URL step moves, or the flow reaches done).
// The building-block entries are migrated to the goal flow (#/build/new?goal=offer&…); backup in wizard-walk.pre-goalflow.mjs.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = `${ENV.PAGE}?live=0`;
const W = [ // name, start, seed (sessionStorage pacto-scratch), first click (a choice, not a primary), done test
  ['data source connect', '#/sources/connect?step=1', null, '#app a.dcard.pick'],
  ['add cluster', '#/sources/add-cluster', null, '#app a.btn[aria-label="Join ap-dev"]'], /* the first action is a choice: join a cluster Pacto found */
  ['offering create (claim)', '#/offerings/postgresql/create?step=1&svc=invoices', null, null],
  ['offering from a Composition found', '#/build/new?goal=offer&step=1', null, async (p) => { await p.click('[data-cfpick="xrd|s3-bucket"]'); }],
  ['offering with a producer built in Pacto', '#/build/new?goal=offer&step=1', null, async (p) => { await p.click('[data-cftab="own"]'); await p.waitForTimeout(250); await p.click('[data-cfownmode="build"]'); await p.waitForTimeout(300);
    for (const r of ['provider-aws|Instance', 'provider-aws|SubnetGroup']) { await p.click(`[data-cfres="${r}"]`); await p.waitForTimeout(250); } await p.click('.cf-hosted > summary'); await p.waitForTimeout(250); await p.click('[data-hppub]'); await p.waitForTimeout(3500); await p.click('[data-cfbuild]'); }],
  ['offering from what Pacto found', '#/build/new?goal=offer&use=kafka-topic&step=2', null, null],
  ['offering wrapping a running release', '#/build/new?goal=offer&use=run:postgres-legacy&step=2', null, null],
  ['golden path create service', '#/golden-paths/go-http-postgres/create', null, null],
  ['ladder', '#/build/environments?step=1', null, null],
];
const PRIMARY = ['#app [data-cfnext]', '#app [data-cfpublish]:not([disabled])', '.flow-nav [data-next]:not([aria-disabled="true"])', '#app [data-cinext]', '#app .actions a.btn.primary:not([aria-disabled="true"])', '#app button.btn.primary:not([disabled]):not([aria-disabled="true"])', '#app a.btn.primary:not([aria-disabled="true"])'];
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
const open = async (p, u) => { for (let i = 0; ; i++) { try { return await p.goto(u, { timeout: 20000 }); } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } } };
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
await Promise.all((W).map((v0) => [v0]).map(async ([[name, start, seed, first]]) => { const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(10000);
  try {
  await open(p, BASE + start); if (start.includes('goal=')) { await p.evaluate(() => sessionStorage.clear()); await open(p, BASE + '&n=1' + start); } if (seed) { await p.evaluate((s) => sessionStorage.setItem('pacto-scratch', JSON.stringify(s)), seed); await p.reload(); } await p.waitForTimeout(700);
  const path = [await p.evaluate(() => location.hash)]; let stuck = '';
  if (first) { if (typeof first === 'function') await first(p); else await p.locator(first).first().click(); await p.waitForTimeout(600); path.push(await p.evaluate(() => location.hash)); }
  for (let i = 0; i < 12; i++) { const h0 = await p.evaluate(() => location.hash); const sig0 = await p.evaluate(() => document.querySelector('#app').innerText.length + '|' + (document.querySelector('#app .pipe .cur, #app [aria-current="step"]')?.textContent || ''));
    if (/step=done|step=7\b|js=4|\/create\?step=6/.test(h0) || (await p.locator('#app .peak, #app .del-st, #app .cf-done').count())) break;
    if (/environments\?step=[12]/.test(h0) && (await p.locator('[data-led="name"]').count())) { await p.locator('[data-led="name"]').first().fill('devbox'); await p.locator('[data-led="name"]').first().press('Tab'); await p.waitForTimeout(300); } // a ladder publish needs a change
    if (/goal=offer/.test(h0) && /step=3/.test(h0) && !(await p.locator('[data-cfenv]:checked').count())) { await p.click('[data-cfenv="staging"]'); await p.waitForTimeout(300); } /* an offering needs one environment */
    let el = null; for (const s of PRIMARY) { const l = p.locator(s).filter({ visible: true }).first(); if (await l.count()) { el = l; break; } }
    if (!el) { stuck = `no primary action at ${h0}`; break; }
    const label = (await el.textContent()).trim().slice(0, 40); await el.click(); await p.waitForTimeout(450);
    const cf = p.locator('#dlg-root [data-confirm], #dlg-root [data-cfconfirm]').filter({ visible: true }).first(); if (await cf.count()) { await cf.click(); await p.waitForTimeout(800); }
    const h1 = await p.evaluate(() => location.hash); const sig1 = await p.evaluate(() => document.querySelector('#app').innerText.length + '|' + (document.querySelector('#app .pipe .cur, #app [aria-current="step"]')?.textContent || ''));
    if (h1 === h0 && sig1 === sig0) { stuck = `"${label}" did not advance at ${h0}`; break; } path.push(h1 === h0 ? `${h1} (in place: ${label})` : h1); }
  const end = await p.evaluate(() => location.hash); const done = /step=done|step=[5-7]\b|js=|created|ready/i.test(end) || (await p.locator('#app .peak, #app .del-st, #app .stamp.ok, #app .cf-done').count()) > 0;
  ok(!stuck && done && !errs.length, `${name}: ${path.length - 1} steps → ${end}${stuck ? ' · ' + stuck : ''}${errs.length ? ' · errors ' + errs.join(' | ') : ''}`);
  } catch (e) { ok(false, `${name}: crashed ${e.message.split('\n')[0]}`); } await p.context().close(); })); /* parallel: each iteration has its own page */
// delete: the ⋯ menu's lifecycle dialog confirms and leaves a status with undo
{ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.setDefaultTimeout(8000); try { await open(p, BASE + '#/offerings/dns-record'); await p.waitForTimeout(700);
  if (await p.locator('#app .ph .ovm > summary').count()) { await p.click('#app .ph .ovm > summary'); await p.click('.ovm-i:has-text("Delete offering")'); } else await p.click('#app .ph .ph-del:has-text("Delete offering")'); await p.waitForTimeout(300); await p.click('#dlg-root .dlg [data-act^="del:"]'); await p.waitForTimeout(250); await p.click('#dlg-root [data-confirm]'); await p.waitForTimeout(500);
  ok(await p.locator('.del-st').count() > 0, 'delete: the primary action of each dialog step advances to a status with undo'); } catch (e) { ok(false, 'delete: crashed ' + e.message.split('\n')[0]); } ok(!errs.length, 'delete: no page errors ' + errs.slice(0, 2).join(' | ')); }
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `WIZARD FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'wizards: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
