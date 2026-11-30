import * as ENV from './env.mjs';
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs').catch(async () => import(NM + '@axe-core/playwright/dist/index.js'));
const BASE = ENV.PAGE;const ORGQ = process.env.ORG ? '&org=' + process.env.ORG : '';
const routes = ['#/delivery', '#/delivery/stages', '#/delivery/autonomy', '#/delivery/history', '#/delivery/published', '#/delivery/decisions/promote-billing', '#/delivery/decisions/raise-payments', '#/delivery/decisions/ladder-perf', '#/delivery/decisions/held'];
const b = await chromium.launch(); let bad = 0;
await Promise.all([[1440, 900], [390, 844]].flatMap(([w, h]) => ['light', 'dark'].map((theme) => [w, h, theme])).map(async ([w, h, theme]) => { /* the four combos in parallel */ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  for (const r of routes) { await p.goto(`${BASE}?theme=${theme}&live=0${ORGQ}${r}`); await p.waitForTimeout(700); const hs = await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
    const a = await new AxeBuilder({ page: p }).include('#app').analyze(); const v = a.violations.map((x) => `${x.id}(${x.nodes.length}) ${x.nodes[0].target}`);
    if (v.length || hs || errs.length) { bad++; console.log(w, theme, r, v.join('; '), hs ? 'HSCROLL' : '', errs.splice(0).join('|')); } }
  // the confirm dialog too
  await p.goto(`${BASE}?theme=${theme}&live=0${ORGQ}#/delivery`); await p.waitForTimeout(600); await p.click('.nu [data-act]'); await p.waitForTimeout(300);
  const a = await new AxeBuilder({ page: p }).include('#dlg-root').analyze(); if (a.violations.length) { bad++; console.log(w, theme, 'dialog', a.violations.map((x) => x.id).join(',')); } }));
console.log('axe delivery issues:', bad); await b.close();
