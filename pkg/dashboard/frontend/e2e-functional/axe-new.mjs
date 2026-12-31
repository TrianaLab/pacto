import * as ENV from './env.mjs';
// axe on the routes this round added or rebuilt, both themes, 390 and 1440, plus the map panels
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs').catch(async () => import(NM + '@axe-core/playwright/dist/index.js'));
const routes0 = ['#/build/path', '#/build/path?x=1&org=large', '#/build/advanced', '#/services/invoices/changes', '#/externals/stripe/changes', '#/offerings/dns-record', '#/offerings/dns-record/create?step=1', '#/build/new?block=certificate&step=2', '#/?ctx=cl%3Aeu-prod', '#/', '#/build', '#/services/invoices'];
// the real build opens the demo's names (names.mjs) and the goal flow's step for the old block wizard
const { real } = await import('./names.mjs');
const routes = ENV.REAL ? routes0.map((r) => (r.startsWith('#/build/new?block=') ? '#/build/new?goal=offer&step=1' : real(r))) : routes0;
const b = await chromium.launch(); let bad = 0;
await Promise.all([[1440, 900], [390, 844]].flatMap(([w, h]) => ['light', 'dark'].map((theme) => [w, h, theme])).map(async ([w, h, theme]) => { /* the four combos in parallel */ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const r of routes) { const [hash, qs] = r.split('?x=1&'); await p.goto(`${ENV.PAGE}?theme=${theme}&live=0${qs ? '&' + qs : ''}${hash}`); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
    const a = await new AxeBuilder({ page: p }).include('#main').analyze(); const v = a.violations.map((x) => `${x.id}(${x.nodes.length}) ${x.nodes[0].target}`); if (v.length) { bad++; console.log(w, theme, r, v.join('; ')); } }
  const dz = w < 700 ? (ENV.REAL ? '#/delivery?focus=env:prod' : '#/delivery?focus=env:staging') : '#/delivery'; for (const [r, sel] of [[dz, '#lm-host [data-tok]:visible'], [dz, '#lm-host .lm-g:visible'], ['#/delivery', '#lm-host .lm-nb[data-envd]']]) { await p.goto(`${ENV.PAGE}?theme=${theme}&live=0&n=${Math.random()}${r}`); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); if (sel.includes('.lm-g')) { /* the step's gates draw once its served step lands, folded on a wide map: wait for them, then open the first visible fold */ await p.waitForSelector('#lm-host .lm-g', { state: 'attached', timeout: 20000 }).catch(() => {}); } if (sel.includes('.lm-g')) await p.evaluate(() => { if (![...document.querySelectorAll('#lm-host .lm-g')].some((e) => e.checkVisibility())) [...document.querySelectorAll('#lm-host .mt-gfold > summary')].find((e) => e.checkVisibility())?.click(); }); await p.click(sel); await p.waitForTimeout(300);
    const a = await new AxeBuilder({ page: p }).include('#dlg-root').analyze(); if (a.violations.length) { bad++; console.log(w, theme, 'panel', sel, a.violations.map((x) => `${x.id} ${x.nodes[0].target}`).join(',')); } }
}));
console.log('axe new routes issues:', bad); await b.close();
