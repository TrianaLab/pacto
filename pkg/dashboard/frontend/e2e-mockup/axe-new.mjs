import * as ENV from './env.mjs';
// axe on the routes this round added or rebuilt, both themes, 390 and 1440, plus the map panels
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { default: AxeBuilder } = await import(NM + '@axe-core/playwright/dist/index.mjs').catch(async () => import(NM + '@axe-core/playwright/dist/index.js'));
const routes = ['#/build/environments', '#/build/environments?x=1&org=large', '#/changes', '#/services/invoices/changes', '#/externals/stripe/changes', '#/offerings/dns-record', '#/offerings/dns-record/create?step=1', '#/build/new?block=certificate&step=2', '#/?ctx=cl%3Aeu-prod', '#/', '#/me', '#/build', '#/services/invoices'];
const b = await chromium.launch(); let bad = 0;
await Promise.all([[1440, 900], [390, 844]].flatMap(([w, h]) => ['light', 'dark'].map((theme) => [w, h, theme])).map(async ([w, h, theme]) => { /* the four combos in parallel */ const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage();
  for (const r of routes) { const [hash, qs] = r.split('?x=1&'); await p.goto(`${ENV.PAGE}?theme=${theme}&live=0${qs ? '&' + qs : ''}${hash}`); await p.waitForTimeout(700);
    const a = await new AxeBuilder({ page: p }).include('#main').analyze(); const v = a.violations.map((x) => `${x.id}(${x.nodes.length}) ${x.nodes[0].target}`); if (v.length) { bad++; console.log(w, theme, r, v.join('; ')); } }
  const dz = w < 700 ? '#/delivery?focus=env:staging' : '#/delivery'; for (const [r, sel] of [[dz, '#lm-host [data-tok]:visible'], [dz, '#lm-host .lm-g:visible'], ['#/delivery', '#lm-host .lm-nb[data-envd]']]) { await p.goto(`${ENV.PAGE}?theme=${theme}&live=0&n=${Math.random()}${r}`); await p.waitForTimeout(600); await p.click(sel); await p.waitForTimeout(300);
    const a = await new AxeBuilder({ page: p }).include('#dlg-root').analyze(); if (a.violations.length) { bad++; console.log(w, theme, 'panel', sel, a.violations.map((x) => `${x.id} ${x.nodes[0].target}`).join(',')); } }
}));
console.log('axe new routes issues:', bad); await b.close();
