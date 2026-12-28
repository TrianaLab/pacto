// one-home (R17-12, RC101): on every route of the route map and the extra flow routes, at 1440 once its data settled and
// again with every fold and every menu open, an action of the home registry (homes.mjs) is offered as a control only on a route of its
// home's family; anywhere else the page links to the home. The static half is src/app/data/oneHome.arch.test.ts.
import { browser, routes, pool, finish, shardOf } from './paths-lib.mjs';
import { HOMES } from './homes.mjs';

const live = HOMES.filter((h) => h.control);
const [SH, SN] = shardOf(); const R = routes().filter((r, i) => i % SN === SH && r.hash && !/\[/.test(r.hash));
const B = await browser(); const slot = pool(+process.env.WP || 2); const findings = new Set(); const errs = [];
const read = (p) => p.evaluate((hs) => hs.map(([id, sel]) => [id, [...document.querySelectorAll(sel)].filter((x) => !x.closest('[aria-hidden=true], [inert]')).length]), live.map((h) => [h.id, h.control]));
await Promise.all(R.map((r) => slot(async () => { const p = await B.page({ w: 1440, h: 900 });
  try { await p.open(r.hash);
    const check = async () => { for (const [id, n] of await read(p)) { const h = live.find((x) => x.id === id); if (n && !h.routes.test(r.hash)) findings.add(`${r.id} ${r.hash}: offers "${h.action}" (${n} control${n > 1 ? 's' : ''}) outside its home: link there instead`); } };
    await check();
    // every menu of the page (More, a row's ⋯): its items render once it opens, and an action in a menu is offered too
    const n = await p.evaluate(() => document.querySelectorAll('#app button[aria-haspopup="menu"], main button[aria-haspopup="menu"]').length);
    for (let i = 0; i < Math.min(n, 12); i++) { await p.evaluate((i) => document.querySelectorAll('#app button[aria-haspopup="menu"], main button[aria-haspopup="menu"]')[i]?.click(), i); await p.waitForTimeout(150); await check(); await p.keyboard.press('Escape'); }
    const k = await p.evaluate(() => { let n = 0; for (const d of document.querySelectorAll('#app details:not([open])')) { d.setAttribute('open', ''); n++; } return n; }); if (k) { await p.settle(); await check(); }
    for (const e of p.errs) errs.push(`${r.id}: page error ${e}`);
  } catch (e) { errs.push(`${r.id}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); })));
await B.close();
for (const e of [...new Set(errs)]) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('one-home', [...findings].sort(), `${R.length} routes, ${live.length} actions`, SH);
