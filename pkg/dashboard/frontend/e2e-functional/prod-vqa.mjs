import * as ENV from './env.mjs';
// Visual detectors + axe on every step of the producer-first create flow, every kind, 390/1024/1440, both themes
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const BASE = `${ENV.PAGE}?live=0`;
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const SEEDS = { offering: { prod: 'xrd', xrd: 's3-bucket', xver: 'v1.4', req: ['payments-core', 'payments-data'] }, helm: { prod: 'helm', hver: '14.6.0' }, hosted: { prod: 'pacto' }, hostedPub: { name: 'pgdb', prod: 'pacto', hp: { pub: true, inst: { production: 'installed', 'eu-prod': 'installed', 'us-west': 'pending' } } }, hostedCode: { prod: 'pacto', hp: { view: 'code' } }, hostedChart: { prod: 'pacto', hp: { base: 'chart', view: 'code' } }, bad: { prod: 'helm', hchart: 'nochart' } };
const R = []; for (const [k, sd] of Object.entries(SEEDS)) for (const st of [2, 3, 4, 5, 6]) R.push([`offering/${k} step ${st}`, `#/build/new?from=scratch&kind=offering&step=${st}`, sd]);
for (const k of ['golden-path', 'environment', 'gate', 'agent', 'integration']) for (const st of [2, 5]) R.push([`${k} step ${st}`, `#/build/new?from=scratch&kind=${k}&step=${st}`, {}]);
R.push(['kind chooser', '#/build/new?from=scratch&step=1', null]);
const combos = []; for (const theme of ['light', 'dark']) for (const wh of [[390, 844], [1024, 800], [1440, 900]]) combos.push([theme, wh]);
await Promise.all(combos.map(async ([theme, [w, h]]) => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  for (const [n, r, sd] of R) { await p.goto(BASE + '&theme=' + theme + r); await p.evaluate((sd) => { sessionStorage.clear(); if (sd) sessionStorage.setItem('pacto-scratch', JSON.stringify(sd)); }, sd); await p.reload(); await p.waitForTimeout(500);
    const v = await p.evaluate((src) => { (0, eval)(src); return window.__vqa(); }, DET); ok(!v.length, `${theme} ${w} ${n}: detectors ${v.length} ${v.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + x.msg).join(' | ')}`);
    if (w !== 1024) { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${theme} ${w} ${n}: axe ${ax.violations.map((x) => x.id + ' ' + x.nodes[0].target).join(',') || 0}`); } }
  ok(!errs.length, `${theme} ${w}: no page errors ${errs.slice(0, 2).join(' | ')}`); await c.close(); }));
const f = out.filter((x) => x.startsWith('FAIL')); console.log(f.join('\n')); console.log(f.length ? `PROD VQA FAILS ${f.length}` : `producer vqa: ALL PASS (${out.length})`); await b.close();
