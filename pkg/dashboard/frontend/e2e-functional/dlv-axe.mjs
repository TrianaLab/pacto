import * as ENV from './env.mjs';
import { real } from './names.mjs';
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs').catch(async () => import(NM + '@axe-core/playwright/dist/index.js'));
const BASE = ENV.PAGE;const ORGQ = process.env.ORG ? '&org=' + process.env.ORG : '';
const routes0 = ['#/delivery', '#/delivery/stages', '#/delivery/autonomy', '#/delivery/history', '#/delivery/published', '#/delivery/decisions/promote-billing', '#/delivery/decisions/raise-payments', '#/delivery/decisions/ladder-perf', '#/delivery/decisions/held'];
// the real build opens the demo's decisions: the held promote, the service-wide raise and the signer question (held)
const DEC = { 'raise-payments': 'receipts-ramp-0a1b2c3d4e', 'ladder-perf': 'audit-log-trust-e44b0115a1', held: 'audit-log-trust-e44b0115a1' };
const routes = ENV.REAL ? [...new Set(routes0.map((r) => real(r.replace(/decisions\/([^/]+)$/, (m, id) => 'decisions/' + (DEC[id] || id)))))] : routes0;
const b = await chromium.launch(); let bad = 0;
await Promise.all([[1440, 900], [390, 844]].flatMap(([w, h]) => ['light', 'dark'].map((theme) => [w, h, theme])).map(async ([w, h, theme]) => { /* the four combos in parallel */ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  for (const r of routes) { await p.goto(`${BASE}?theme=${theme}&live=0${ORGQ}${r}`); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(300); const hs = await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
    const a = await new AxeBuilder({ page: p }).include('#app').analyze(); const v = a.violations.map((x) => `${x.id}(${x.nodes.length}) ${x.nodes[0].target}`);
    if (v.length || hs || errs.length) { bad++; console.log(w, theme, r, v.join('; '), hs ? 'HSCROLL' : '', errs.splice(0).join('|')); } }
  // the confirm dialog too
  await p.goto(`${BASE}?theme=${theme}&live=0${ORGQ}#/`); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(300); /* a decision is made on its own page (flow audit C2): To decide's Review (Home, #706 C8) opens it, its Approve opens the dialog */ await p.click('#me-queue [data-mq-review]'); await p.waitForURL(/#\/delivery\/decisions\//).catch(() => {}); await ENV.loaded(p).catch(() => {}); await p.click('main .ph [data-act^="approve:"]'); await p.waitForTimeout(300);
  const a = await new AxeBuilder({ page: p }).include('#dlg-root').analyze(); if (a.violations.length) { bad++; console.log(w, theme, 'dialog', a.violations.map((x) => x.id).join(',')); } }));
console.log('axe delivery issues:', bad); await b.close();
