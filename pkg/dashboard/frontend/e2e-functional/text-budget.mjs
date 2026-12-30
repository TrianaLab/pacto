// text-budget (text diet, maintainer 2026-12-29: "the dashboard abuses text everywhere"): every route of route-map.yaml and
// extra-routes.yaml, under each fixture (the default fleet, ?scale=1000, ?empty=1, ?state=long) at 1440 and 390, once it
// settled, holds what the page shows by default to three rules:
//   budget     a list row, card, chip and caption shows at most its words of src/app/kit/textBudget.ts (TEXT_BUDGET, one
//              config): detail sits on expand, on hover or on the object's page. A control's label, a nested list, code and
//              what only the accessible name says are not counted
//   restates   no visible sentence repeats the page's own heading or scope: the name its h1 or its Showing names, said again
//              in the page's own prose ("Asked of team payments." on team payments). A link, a row, a chip, a crumb, a name
//              inside a longer identifier or path and the server's own words the page quotes ([data-served-text]) are not counted
//   stamp      no absolute timestamp ("2026-11-09 12:35", "2026-11-09") is shown outside a tooltip or a history table (the
//              Audit log, Delivery's History, a run list): a time reads relative ("7 weeks ago"), its stamp in its title
// Findings are one line per route, rule and element. FIXTURES=default,long picks fixtures; WIDTHS=1440 picks widths;
// ROUTES=<regex> narrows routes; SHARD=i/n. A known-defects.yaml jobs: entry holds the count still red.
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
import { routes, finish, shardOf } from './paths-lib.mjs';
import { TEXT_BUDGET, TEXT_KINDS, routeBudget } from '../src/app/kit/textBudget.ts';
import { READ } from './text-budget-lib.mjs';
import { execFileSync } from 'child_process';

const FIX = { default: '', scale1000: 'scale=1000', empty: 'empty=1', long: 'state=long' };
const fixtures = (process.env.FIXTURES || Object.keys(FIX).join(',')).split(',');
const widths = (process.env.WIDTHS || '1440,390').split(',').map(Number);
const RX = process.env.ROUTES ? new RegExp(process.env.ROUTES) : null;
const [SH, SN] = shardOf();
const R = routes().filter((r) => r.hash && !/\[/.test(r.hash) && (!RX || RX.test(r.hash)));
// the history tables: a stamp is what their rows are about
const HISTORY = /^#\/(audit|delivery\/history|metrics\/runs)\b/;

const settle = (p, cap) => p.evaluate((cap) => new Promise((res) => { const t0 = Date.now(); let last = Date.now();
  const mo = new MutationObserver(() => { last = Date.now(); }); mo.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
  const tick = () => { const busy = document.querySelector('#app')?.getAttribute('aria-busy') === 'true' || (window.__pactoFactsBusy && window.__pactoFactsBusy()) || typeof window.__pactoServe !== 'function';
    if ((!busy && Date.now() - last > 500) || Date.now() - t0 > cap) { mo.disconnect(); res(); } else setTimeout(tick, 100); }; tick(); }), cap).catch(() => {});

// the probes first: a rule that cannot fire on a constructed page proves nothing on a real one; PROBE=1 runs them alone
execFileSync(process.execPath, [path.join(ENV.HERE, 'text-budget-probe.mjs')], { stdio: 'inherit' });
if (process.env.PROBE) process.exit(0);
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const { memServe } = await import('./serve-mem.mjs');
const b = await chromium.launch(); const findings = new Map(); const counts = {}; const errs = []; const combos = fixtures.flatMap((f) => widths.map((w) => [f, w])).filter((_, i) => i % SN === SH);
for (const [fx, w] of combos) {
  const c = await b.newContext({ viewport: { width: w, height: w > 600 ? 900 : 844 } }); await memServe(c); const p = await c.newPage();
  const cap = fx === 'scale1000' ? 60000 : 15000;
  try {
    await p.goto(`${ENV.PAGE}?live=0${FIX[fx] ? '&' + FIX[fx] : ''}&n=${Math.random().toString(36).slice(2, 7)}#/`, { timeout: 60000 });
    await p.waitForFunction(() => typeof window.__pactoServe === 'function' && !!document.querySelector('main h1, #app h1, #app h2'), null, { timeout: 240000, polling: 100 }).catch(() => {});
    for (const r of R) {
      try { await p.evaluate((h) => { location.hash = h; }, r.hash); await p.waitForTimeout(60); await settle(p, cap);
        const got = await p.evaluate(READ, { budget: TEXT_BUDGET, kinds: TEXT_KINDS, history: HISTORY.test(r.hash) });
        // the route's own budget under this fixture: the words the page shows by default, at its widest width (an empty
        // organization's page is held to its own words, never to the busiest fixture's)
        const rb = routeBudget(r.id, fx); const c0 = (counts[r.id] ??= {});
        if (!(fx in c0) || got.words > c0[fx].n) c0[fx] = { n: got.words, at: `${fx}@${w}`, hash: r.hash, budget: rb };
        if (got.words > rb) { const k = `${r.id} words ${fx}@${w}`; findings.set(k, `${r.id} ${r.hash} ${fx}@${w} words: main · ${got.words} words, route budget ${rb}`); }
        for (const f of got.out) {
          const k = `${r.id} ${f.rule} ${f.el} ${f.msg.replace(/\d+ words/, '# words').slice(0, 80)}`; if (!findings.has(k)) findings.set(k, `${r.id} ${r.hash} ${fx}@${w} ${f.rule}: ${f.el} · ${f.msg}`); }
      } catch (e) { errs.push(`${fx}@${w} ${r.id}: not read (${e.message.split('\n')[0].slice(0, 100)})`); }
    }
  } catch (e) { errs.push(`${fx}@${w}: did not open (${e.message.split('\n')[0]})`); }
  await c.close();
}
await b.close();
const all = [...findings.values()].sort();
const rules = ['budget', 'restates', 'stamp', 'words'].map((x) => `${x}=${all.filter((f) => f.includes(` ${x}: `)).length}`).join(' ');
fs.writeFileSync(path.join(ENV.ART, `text-budget-${SH}.txt`), all.join('\n') + '\n');
fs.writeFileSync(path.join(ENV.ART, `text-words-${SH}.json`), JSON.stringify(counts, null, 1) + '\n');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('text-budget', all, `${R.length} routes, ${combos.length} fixture-widths, ${rules}`, SH);
