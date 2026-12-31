// tab-title (release C backlog, maintainer 2026-12-17 12:45): on every route of the route map and the extra flow routes,
// the tab title is the visible h1 followed by " - Pacto" (Home: "Home - Pacto"), never the product name twice.
import { browser, pool, routes, finish, shardOf } from './paths-lib.mjs';

const [SH, SN] = shardOf(); const R = routes().filter((_, i) => i % SN === SH);
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 4)); const out = []; const errs = [];
await Promise.all(R.map((r) => slot(async () => { const p = await B.page();
  try { await p.open(r.hash);
    const [title, h1] = await p.evaluate(() => [document.title, [...document.querySelectorAll('h1')].find((h) => h.checkVisibility())?.innerText.replace(/\s+/g, ' ').trim() ?? null]);
    if (title === 'Pacto - Pacto') out.push(`${r.id} ${r.hash}: the tab title reads "Pacto - Pacto"${h1 ? ` (h1 "${h1}")` : ''}`);
    else if (h1 === null) out.push(`${r.id} ${r.hash}: no visible h1 to name the tab (title "${title}")`);
    else if (title !== `${h1} - Pacto`) out.push(`${r.id} ${r.hash}: the tab title reads "${title}", not "${h1} - Pacto"`);
  } catch (e) { errs.push(`${r.id}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); })));
await B.close();
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('tab-title', out.sort(), `${R.length} routes`, SH);
