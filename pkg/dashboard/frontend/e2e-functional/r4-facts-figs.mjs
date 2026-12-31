import * as ENV from './env.mjs';
// r4-facts-figs (unified audit round 3, W12 W08 W11, RC12 RC23 RC32): one figure, one value, on every route.
// Every element that shows a registered figure carries data-fig (its id in data/figures.ts), data-fig-scope (person, view,
// fleet or object:<key>) and data-fig-value. This job opens each route, at demo size and at scale (?scale=1000), under each
// Showing scope and lens, and fails when one id in one scope shows two values, or when the reader's own badge (todo.own,
// scope person) moves with the page's scope, lens or filters.
const { memServe } = await import('./serve-mem.mjs');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const ROUTES = ['#/', '#/?show=all', '#/?lens=security', '#/?show=all&lens=problems', '#/metrics', '#/metrics?fig=services', '#/offerings', '#/delivery', '#/delivery/history', '#/audit',
  '#/services/payments-batch', '#/services/payments-service', '#/teams/payments', '#/build/path/sources', '#/build'];
const SCALES = ['', '&scale=1000'];
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
for (const sc of SCALES) {
  const seen = new Map(); // id|scope -> [value, route]
  let marks = 0;
  for (const r of ROUTES) {
    await p.goto(`${ENV.BASE}${sc}&n=${Math.random()}${r}`).catch(() => {});
    await ENV.loaded(p, sc ? 180000 : 60000).catch(() => {});
    await p.waitForTimeout(800);
    const figs = await p.evaluate(() => [...document.querySelectorAll('[data-fig-value]')].filter((e) => e.checkVisibility()).map((e) => [e.dataset.fig, e.dataset.figScope || '', e.dataset.figValue]));
    marks += figs.length;
    for (const [id, scope, v] of figs) {
      // a view figure is compared on routes that share the view (the same Showing scope and lens); person and fleet everywhere
      const view = scope.startsWith('view') ? new URLSearchParams(r.split('?')[1] || '').toString() : '';
      const k = `${id}|${scope}|${view}`;
      const was = seen.get(k);
      if (!was) { seen.set(k, [v, r]); continue; }
      ok(was[0] === v, `${sc ? 'scale ' : ''}${id} (${scope}) reads ${v} on ${r} and ${was[0]} on ${was[1]}`);
    }
  }
  ok(marks > ROUTES.length, `${sc ? 'scale: ' : ''}${marks} figure marks read across ${ROUTES.length} routes`);
  // the reader's badge is on every route and never follows the page's state
  ok([...seen.keys()].some((k) => k.startsWith('todo.own|person')), `${sc ? 'scale: ' : ''}the Home badge carries its figure`);
}
ok(!errs.length, `no page errors${errs.length ? ' — ' + [...new Set(errs)].slice(0, 2).join(' | ') : ''}`);
await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `R4-FACTS-FIGS FAILS ${f.length}` : 'r4-facts-figs: ALL PASS'); process.exit(f.length ? 1 : 0);
