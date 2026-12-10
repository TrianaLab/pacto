import * as ENV from './env.mjs';
// The "{ } Code" button sits in the page header and opens the Code drawer on every detail page and builder step (1440 and 390)
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { real } = await import('./names.mjs'); /* REAL=1: the same routes with demo names */
const R = ['#/services/invoices', '#/services/invoices/contract', '#/services/invoices/changes', '#/stages/invoices/production', '#/owners/payments-edge', '#/offerings/postgresql', '#/offerings/dns-record', '#/golden-paths/go-http-postgres', '#/delivery/decisions/promote-billing', '#/delivery/decisions/raise-payments', '#/delivery/decisions/held', '#/build', '#/build/new?step=1', '#/build/new?from=found&step=1', '#/build/new?from=starter&step=1', '#/build/new?from=scratch&step=1', '#/build/new?block=vcluster&step=2', '#/build/new?block=kafka-topic&step=3', '#/build/new?block=prod-gate&step=4', '#/build/new?from=scratch&step=2&kind=offering', '#/build/new?from=scratch&kind=offering&step=3', '#/build/new?from=found&step=2&wrap=postgres-legacy', '#/build/new?from=found&wrap=postgres-legacy&step=3', '#/welcome', '#/settings', '#/delivery', '#/delivery/history', '#/delivery/published', '#/build/environments', '#/domains/shipping', '#/people/sven.T', '#/clusters/eu-prod', '#/sources/k8s-production-workloads', '#/externals/stripe', '#/services/legacy-billing', '#/offerings/postgresql/create?step=1', '#/golden-paths/go-http-postgres/create', '#/delivery/stages'];
// REAL: the demo's names; where the demo has no counterpart for a mockup route, the route the parity map opens instead
// (the payments Stage the story delivers, a second declared offering), and the mockup's third decision, whose id the demo
// does not hold, is covered by the two decision routes before it
const REAL_AS = { '#/stages/invoices/production': '#/stages/payments/prod', '#/offerings/dns-record': '#/offerings/objectstore', '#/delivery/decisions/held': '' };
if (ENV.REAL) R.splice(0, R.length, ...R.map((r) => (r in REAL_AS ? REAL_AS[r] : real(r))).filter(Boolean));
const b = await chromium.launch(); const bad = [];
for (const [w, h] of [[1440, 900], [390, 844]]) { const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const r of R) { await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}${r}`); await p.waitForSelector('#app h1, #app [data-port]', { state: 'attached', timeout: 20000 }).catch(() => {}); await p.waitForTimeout(600); /* the real build draws once its data has read; a route another phase ports shows data-port */
    if (await p.$('#hdr-assert')) bad.push(`${w} ${r}: the router assertion fired`);
    if (/^#\/build(\?|$)/.test(r)) { const sw = p.locator('#app .ph .vc-switch [data-vc="code"]'); if (!(await sw.count()) || !(await sw.isVisible())) { bad.push(`${w} ${r}: no Visual | Code switch in the header`); continue; } await sw.click(); await p.waitForTimeout(400); if (!(await p.$('#cv-src'))) bad.push(`${w} ${r}: Code did not show the declaration`); continue; }
    const btn = p.locator('#app .ph .code-btn, #app .ph-actions .code-btn').first(); if (!(await btn.count()) || !(await btn.isVisible())) { bad.push(`${w} ${r}: no Code button in the header`); continue; }
    await btn.click(); await p.waitForTimeout(300); const ok = await p.evaluate(() => !!document.querySelector('#dlg-root .dlg pre, #dlg-root .dlg .codeview')); if (!ok) bad.push(`${w} ${r}: Code did not open the drawer`); await p.keyboard.press('Escape'); } }
console.log(bad.length ? bad.join('\n') + `\nCODE FAILS ${bad.length}` : 'code buttons: ALL PASS'); await b.close();
