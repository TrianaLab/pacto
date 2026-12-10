import * as ENV from './env.mjs';
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs').catch(async () => import(NM + '@axe-core/playwright/dist/index.js'));
const BASE = ENV.PAGE;
const { real } = await import('./names.mjs');
const routes0 = ['#/build/new?from=scratch&kind=offering&step=3', '#/build/new?from=scratch&kind=golden-path&step=3', '#/build/new?from=scratch&kind=offering&step=6', '#/build/new?from=found&wrap=postgres-legacy&step=3', '#/build/new?from=found&wrap=reports-api&step=4', '#/build/new?from=starter&step=1', '#/build/registry', '#/build/registry?repo=offerings/postgresql&ver=16.1.0', '#/build', '#/build/new?step=1', '#/build/new?block=kafka-topic&step=2', '#/build/new?block=kafka-topic&step=3', '#/build/new?block=prod-gate&step=4', '#/build/new?block=kafka-topic&step=done', '#/welcome', '#/', '#/metrics', '#/me?demo=clear', '#/me', '#/services/invoices', '#/owners/' , '#/delivery', '#/delivery/decisions/promote-billing', '#/offerings', '#/services/legacy-billing', '#/clusters/ap-dev', '#/stages/invoices/production', '#/services/invoices/contract?env=', '#/externals/stripe', '#/sources', '#/settings', '#/settings?as=viewer'];
const routes = ENV.REAL ? routes0.map(real) : routes0; // the real build opens the demo's names (names.mjs)
const b = await chromium.launch();
const out = [];
await Promise.all([[1440, 900], [390, 844]].flatMap(([w, h]) => ['light', 'dark'].map((theme) => [w, h, theme])).map(async ([w, h, theme]) => { /* the four combos in parallel */
  const ctx = await b.newContext({ viewport: { width: w, height: h }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(ctx); const p = await ctx.newPage();
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  for (let r of routes) {
    // a loaded runner draws a page's rows after its reads: wait for them (a link to an owner), then for the page itself
    if (r === '#/owners/') { await p.goto(`${BASE}?theme=${theme}&live=0#/owners`); await p.waitForSelector('main a[href^="#/owners/"]', { state: 'attached', timeout: 60000 }).catch(() => {}); r = await p.$eval('main a[href^="#/owners/"]', (a) => a.getAttribute('href')); }
    await p.goto(`${BASE}?theme=${theme}&live=0${r}`); await ENV.booted(p, 60000); await p.waitForTimeout(900);
    // overlap / overflow of the visible affordances
    const bad = await p.$$eval('.ap', (els) => { const res = []; const vw = document.documentElement.clientWidth; for (const el of els) { const rc = el.getBoundingClientRect(); if (!rc.width || el.closest('[hidden], .view:not(.on)')) continue; if (rc.right > vw + 1 || rc.left < -1) res.push('overflow ' + el.textContent.slice(0, 20) + ' ' + Math.round(rc.right)); const par = el.parentElement; for (const sib of par.children) { if (sib === el || !sib.getBoundingClientRect().width) continue; const s = sib.getBoundingClientRect(); const ov = Math.min(rc.right, s.right) - Math.max(rc.left, s.left), oh = Math.min(rc.bottom, s.bottom) - Math.max(rc.top, s.top); if (ov > 2 && oh > 2 && getComputedStyle(sib).position !== 'absolute') res.push('overlap ' + (sib.className || sib.tagName) + ' / ap in ' + (par.className || par.tagName)); } } return res; });
    const hs = await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
    const axe = await new AxeBuilder({ page: p }).include('#app, #me-queue, #me-bar').analyze();
    const v = axe.violations.map((x) => `${x.id}(${x.nodes.length})`);
    out.push(`${w} ${theme} ${r}: ap=${await p.$$eval('.view.on .ap', (x) => x.length)} ${bad.length ? 'BAD ' + [...new Set(bad)].join('; ') : ''}${hs ? ' HSCROLL' : ''} axe=[${v.join(',')}] ${errs.splice(0).join('|')}`);
  }
  await ctx.close();
}));
console.log(out.join('\n')); await b.close();
