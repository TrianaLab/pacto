// one-ladder (W5 P1, product review #706 C2): the path-to-production scene is the only ladder drawing. On every route of
// the route map and the extra flow routes, at 1440 once settled and again with every fold open, every environment station
// drawn ([data-rung], [data-mst], [data-env]) lies inside the scene (.metro) or its isometric stage (.iso-stage); a
// station anywhere else is a second ladder renderer. Delivery's side boxes (.lm-side: the temporary environments and the
// environments proposed from what Pacto found) hold environments on no ladder. The static half is
// src/app/views/delivery/ladder.arch.test.ts.
import { browser, routes, pool, finish, shardOf } from './paths-lib.mjs';

const SEL = '[data-rung], [data-mst], [data-env]';
const [SH, SN] = shardOf(); const R = routes().filter((r, i) => i % SN === SH && r.hash && !/\[/.test(r.hash));
const B = await browser(); const slot = pool(+process.env.WP || 2); const findings = new Set(); const errs = [];
const read = (p) => p.evaluate((sel) => [...document.querySelectorAll(sel)].filter((x) => !x.closest('.metro, .iso-stage, .lm-side, [aria-hidden=true], [inert]') && x.checkVisibility?.()).map((x) => `${x.tagName.toLowerCase()}${x.className && typeof x.className === 'string' ? '.' + x.className.trim().split(/\s+/)[0] : ''}[${['data-rung', 'data-mst', 'data-env'].find((a) => x.hasAttribute(a))}]`), SEL);
await Promise.all(R.map((r) => slot(async () => { const p = await B.page({ w: 1440, h: 900 });
  try { await p.open(r.hash);
    for (const el of await read(p)) findings.add(`${r.id} ${r.hash}: ${el} is drawn outside the path-to-production scene`);
    const k = await p.evaluate(() => { let n = 0; for (const d of document.querySelectorAll('#app details:not([open])')) { d.setAttribute('open', ''); n++; } return n; });
    if (k) { await p.settle(); for (const el of await read(p)) findings.add(`${r.id} ${r.hash}: ${el} is drawn outside the path-to-production scene (fold open)`); }
    for (const e of p.errs) errs.push(`${r.id}: page error ${e}`);
  } catch (e) { errs.push(`${r.id}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); })));
await B.close();
for (const e of [...new Set(errs)]) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('one-ladder', [...findings].sort(), `${R.length} routes`, SH);
