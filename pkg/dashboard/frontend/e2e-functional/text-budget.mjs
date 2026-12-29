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

const FIX = { default: '', scale1000: 'scale=1000', empty: 'empty=1', long: 'state=long' };
const fixtures = (process.env.FIXTURES || Object.keys(FIX).join(',')).split(',');
const widths = (process.env.WIDTHS || '1440,390').split(',').map(Number);
const RX = process.env.ROUTES ? new RegExp(process.env.ROUTES) : null;
const [SH, SN] = shardOf();
const R = routes().filter((r) => r.hash && !/\[/.test(r.hash) && (!RX || RX.test(r.hash)));
// the history tables: a stamp is what their rows are about
const HISTORY = /^#\/(audit|delivery\/history|metrics\/runs)\b/;

// READ: the findings of one settled page, in the page
const READ = ({ budget, kinds, history }) => {
  const vis = (x) => !!x && x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && !x.closest('[aria-hidden=true], [inert], .visually-hidden, [hidden]');
  const T = (x) => (x?.textContent || '').replace(/\s+/g, ' ').trim();
  const main = document.querySelector('main') || document.querySelector('#app') || document.body;
  // a control's own words (its label, a field's hint, a disabled control's why, a pager) are the control's, not prose
  const NOTWORDS = 'button, .btn, [role=button], select, input, textarea, label, summary, .pager, [data-pager], [data-act-why], .who-can, code, pre, .cm-editor, svg, canvas, .visually-hidden, [aria-hidden=true], [hidden]';
  // the words an element shows by default: its visible text less its controls, code and nested rows
  const shown = (el, skip) => { let s = ''; const tw = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || p.closest(NOTWORDS) || (skip && p.closest(skip) && p.closest(skip) !== el) || !vis(p)) continue; s += ' ' + n.nodeValue; }
    return s.replace(/\s+/g, ' ').trim(); };
  const words = (s) => (s.match(/[A-Za-z0-9][^\s]*/g) || []).length;
  const label = (el) => (el.tagName.toLowerCase() + (typeof el.className === 'string' && el.className ? '.' + el.className.trim().split(/\s+/)[0] : ''));
  const out = [];
  for (const [kind, sel] of Object.entries(kinds)) for (const el of main.querySelectorAll(sel)) {
    if (!vis(el) || el.closest('nav, #side, [role=menu], [role=listbox], .cm-editor, table, [role=dialog]')) continue;
    if (kind === 'row' && el.parentElement?.closest('li')) continue;
    const s = shown(el, kind === 'card' ? 'li, .card, .tile, .plate, ol, ul' : kind === 'row' ? 'li' : null); const n = words(s);
    if (n > budget[kind]) out.push({ rule: 'budget', el: `${kind} ${label(el)}`, msg: `${n} words, budget ${budget[kind]}: "${s.slice(0, 110)}"` });
  }
  // the page's own names: its heading's name (less the kind word) and its Showing's team
  const h1 = T(main.querySelector('h1')).replace(/^(Team|Domain|Service|Offering|Cluster|Person|Golden path|Stage|Outside system|Repository)\s+/i, '');
  const showing = (T(document.querySelector('[data-scope-picker], button[aria-haspopup][aria-label^="Showing"], .scope-btn')).match(/Showing:?\s*([\w.-]+)/) || [])[1] || '';
  const names = [...new Set([h1, showing].map((x) => x.trim()).filter((x) => x && x.length >= 3 && !/\s/.test(x) && !/^(Home|Delivery|Build|Offerings|Metrics|Settings|everything|all)$/i.test(x)))];
  const esc = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const seen = new Set();
  // the name said as itself in the page's own prose: never inside a longer identifier or path (golden-path/http-service,
  // "hub-eu-west / prod / orders-service"), never in a row (a row's budget is its own), a crumb, a chip or a station, and never
  // in the words the server wrote that the page quotes ([data-served-text]: a finding, a refusal)
  if (names.length) { const re = new RegExp(`(?<![\\w./#-])(?<!/ )(?:${names.map(esc).join('|')})(?![\\w/-])(?! /)`, 'i');
    const tw = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || !re.test(n.nodeValue || '') || p.closest('a, button, h1, .ph, nav, label, select, option, input, code, pre, .mono, .crumb, .iso-crumb, .pager, [data-pager], [role=tab], [role=dialog], table, .cm-editor, svg, li, tr, .tag, .chip, .pill, .stn, .strip4, [data-served-text]') || !vis(p)) continue;
      const blk = p.closest('p, li, dd, td, summary, h2, h3, h4, span, div') || p; if (seen.has(blk)) continue; seen.add(blk);
      out.push({ rule: 'restates', el: label(blk), msg: `repeats the page's "${names.join('", "')}": "${T(blk).slice(0, 110)}"` }); } }
  if (!history) { const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || !/\b\d{4}-\d{2}-\d{2}\b/.test(n.nodeValue || '') || p.closest('table, [data-history], code, pre, input, textarea, select, .cm-editor, script, style') || !vis(p)) continue;
      const blk = p.closest('p, li, dd, td, summary, span, div') || p; if (seen.has(blk)) continue; seen.add(blk);
      out.push({ rule: 'stamp', el: label(blk), msg: `absolute time outside a tooltip: "${T(blk).slice(0, 110)}"` }); } }
  return { out, words: words(shown(main, null)) };
};

const settle = (p, cap) => p.evaluate((cap) => new Promise((res) => { const t0 = Date.now(); let last = Date.now();
  const mo = new MutationObserver(() => { last = Date.now(); }); mo.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
  const tick = () => { const busy = document.querySelector('#app')?.getAttribute('aria-busy') === 'true' || (window.__pactoFactsBusy && window.__pactoFactsBusy()) || typeof window.__pactoServe !== 'function';
    if ((!busy && Date.now() - last > 500) || Date.now() - t0 > cap) { mo.disconnect(); res(); } else setTimeout(tick, 100); }; tick(); }), cap).catch(() => {});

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
        // the route's own budget: the words the page shows by default, at its widest fixture and width (one figure a route)
        const rb = routeBudget(r.id); const key = r.id;
        if (!(key in counts) || got.words > counts[key].n) counts[key] = { n: got.words, at: `${fx}@${w}`, hash: r.hash, budget: rb };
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
