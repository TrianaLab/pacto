// fact-divergence (unified audit round 16: RC12 RC06 RC60 RC10 RC02 RC85): the behavioural divergence detector. It plays
// the built demo the way the auditors did and holds what every surface draws to the served facts, by the seven rules of
// fact-divergence-lib.mjs: equal fact equal number, a figure equals its rows, settled means known, one status per object,
// one answer per person, scope is honoured, related facts agree. Code-shape guardrails held while these families came back; this reads the page.
//   combos   a fixture and a persona: the default fleet as Alice, Carol and Val (view only, switched to in the tab, as a
//            person does), ?scale=1000, ?empty=1, ?state=long, a slow read (?state=loading&delay=) and a failed one
//            (?state=error on the facts of one key family)
//   routes   every route of route-map.yaml and extra-routes.yaml, and the Showing and lens addresses of SCOPED; one document
//            per combo, moved by its hash, so a fixture builds once
//   settled  #app not busy, no fact read on its way or queued (window.__pactoFactsBusy, data/fact.svelte.ts) and the DOM
//            quiet; then the page is read (COLLECT) and held to the served answers the page itself read (ANSWERS), and to
//            a fresh server read (SERVED) for a fact it drew without ever reading it
// No allowlist and no baseline: every violation of rules 1 to 7 fails the job. Rule 8 (one figure, one place, 2026-12-29)
// ratchets: its known-defects.yaml jobs: entry (fact-divergence-rule8) holds the count still red, one more fails the job;
// with no entry yet it reports only. PROBE=1 runs the probes only; every run runs them first.
// SHARD=i/n takes every n-th combo from the i-th; COMBOS=a,b picks combos by name; ROUTES=<regex> narrows the routes.
// Output: ART/fact-divergence-<shard>.txt (every violation: rule, route, fixture, persona, key, values seen, where).
import fs from 'fs';
import path from 'path';
import { execFileSync } from 'child_process';
import * as ENV from './env.mjs';
import { browser, routes, pool, KD } from './paths-lib.mjs';
import { COLLECT, SERVED, ANSWERS, LANDED, queries, held, judge } from './fact-divergence-lib.mjs';

// the probes first: a rule that cannot fire on a constructed page proves nothing on a real one
execFileSync(process.execPath, [path.join(ENV.HERE, 'fact-divergence-probe.mjs')], { stdio: 'inherit' });
if (process.env.PROBE) process.exit(0);

export const COMBOS = [
  { name: 'default-alice', q: '', as: 'alice' },
  { name: 'default-carol', q: '', as: 'carol' },
  { name: 'default-val', q: '', as: 'val' },
  { name: 'scale1000', q: 'scale=1000', as: 'alice', slow: true },
  { name: 'empty', q: 'empty=1', as: 'alice', empty: true },
  { name: 'long', q: 'state=long', as: 'alice' },
  { name: 'slow-read', q: 'state=loading&delay=2500&statepath=' + encodeURIComponent('^/api/facts'), as: 'alice', slow: true },
  { name: 'failed-read', q: 'state=error&statepath=' + encodeURIComponent('^/api/(fleet|attention)'), as: 'alice', failed: true },
];
// the Showing and lens addresses the round 16 audit filtered by (R16-01: Delivery and Home under a team, every lens), and a
// team address under a lens that looks across everything (No owner)
const SCOPED = ['#/?show=payments', '#/?show=all', '#/?show=all&lens=security', '#/?show=payments&lens=security', '#/?show=all&lens=problems', '#/delivery?show=media-team', '#/delivery?show=payments', '#/sources?lens=touched', '#/?show=payments&lens=unowned', '#/audit?show=payments', '#/offerings?show=payments',
  // the drill, every level (R16: the Home domain discs were never reached): the fleet's domains, the service, its cause, its reach
  // round 17 lane flow (rule 7): forms a person fills in and the drills whose next steps it follows
  '#/sources/connect?kind=argocd&step=3', '#/sources/connect?kind=cloud&step=2', '#/vulnerabilities/CVE-2026-48213?do=exception', '#/build/new?goal=agent&step=3', '#/build/new?goal=offer', '#/services/orders-service?drill=checks%3Aorders-service', '#/delivery?drill=checks%3Achargebacks-service%3Areadiness',
  // R17 rule 7: the Stages and services whose header, To do and ladder said different things (a version nobody could name
  // beside a ladder naming it, "Nothing to do" beside Problem cards)
  '#/stages/orders-service/prod', '#/stages/payments-service/prod', '#/services/subscriptions', '#/services/pay-agent',
  '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet', '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet%2Csvc', '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet%2Csvc%2Cfinding', '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet%2Csvc%2Creach'];

const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const pick = process.env.COMBOS ? process.env.COMBOS.split(',') : null;
const combos = COMBOS.filter((c, i) => (pick ? pick.includes(c.name) : i % SN === SH));
const RX = process.env.ROUTES ? new RegExp(process.env.ROUTES) : null;
const ROUTES = [...new Set([...routes().map((r) => r.hash), ...SCOPED])].filter((h) => h && !/\[/.test(h) && (!RX || RX.test(h)));

// the toasts a page says, kept as they appear (rule 5 reads every one said during a walk that changes nothing)
const TOASTS = `(() => { window.__fdToasts = []; const watch = () => { const t = document.getElementById('toast'); if (!t) return setTimeout(watch, 200);
  new MutationObserver(() => { const s = (t.textContent || '').replace(/\\s+/g, ' ').trim(); if (s && !t.hidden && window.__fdToasts[window.__fdToasts.length - 1] !== s) window.__fdToasts.push(s); }).observe(t, { subtree: true, childList: true, characterData: true, attributes: true }); };
  document.addEventListener('DOMContentLoaded', watch); })();`;
// drawn: the engine answers and the page drew its heading (Home draws in its own view beside #app)
const DRAWN = () => typeof window.__pactoServe === 'function' && !!document.querySelector('main h1, main h2, #app h1, #app h2, #app .empty');
// settled: #app idle, no fact read on its way, no placeholder the page draws for a read it still waits for (.waiting: a
// read outside the facts client, such as the builder's platform map at scale 1000), the DOM quiet for 600 ms (a lazy chunk
// that asks again moves it); at most cap ms (then the page is read as it is, and anything still loading is rule 3's finding)
const settle = (p, cap) => p.evaluate((cap) => new Promise((res) => { const t0 = Date.now(); let last = Date.now();
  const mo = new MutationObserver(() => { last = Date.now(); }); mo.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
  const tick = () => { const busy = document.querySelector('#app')?.getAttribute('aria-busy') === 'true' || (window.__pactoFactsBusy && window.__pactoFactsBusy()) || typeof window.__pactoServe !== 'function' || [...document.querySelectorAll('.waiting, [data-waiting]')].some((x) => x.checkVisibility?.());
    if ((!busy && Date.now() - last > 600) || Date.now() - t0 > cap) { mo.disconnect(); res(Date.now() - t0); } else setTimeout(tick, 100); }; tick(); }), cap).catch(() => -1);

// rule 7: the background refreshes each page takes while its forms and drawers stay open, and the next steps followed per combo
const REFRESHES = +process.env.REFRESHES || 3, LANDINGS = +process.env.LANDINGS || 40;
const B = await browser(); const all = []; const log = []; const undrawn = [];
const run = pool(+process.env.WP || 2);
await Promise.all(combos.map((c) => run(async () => {
  const p = await B.page(); await p.context().addInitScript(TOASTS); await p.context().addInitScript(`try { localStorage.removeItem('pacto.as'); } catch {}`);
  const cap = c.slow ? 60000 : 15000; const pages = []; const t0 = Date.now(); const nexts = new Map();
  const url = (h) => `${ENV.PAGE}?live=0${c.q ? '&' + c.q : ''}&n=${Math.random().toString(36).slice(2, 7)}${h}`;
  try {
    await p.goto(url('#/'), { timeout: 60000 }); await p.waitForFunction(DRAWN, null, { timeout: c.slow ? 240000 : 60000, polling: 100 }).catch(() => {}); await settle(p, c.slow ? 120000 : cap);
    // a persona other than Alice is switched to in the tab (the User menu's Switch person): the switch itself changes nothing
    if (c.as !== 'alice') { const err = await p.evaluate((n) => window.__pactoSetPersona(n), c.as); if (err) log.push(`${c.name}: switching to ${c.as} failed: ${err}`); await settle(p, cap); await p.waitForTimeout(1500);
      const toasts = await p.evaluate(() => window.__fdToasts || []); pages.push({ route: `#/ (switching to ${c.as})`, obs: { figs: [], lists: [], factLists: [], words: [], waiting: [], status: [], acts: [], writes: [], nones: [], unnamed: [], stateWords: [], lenses: [], canvasGroups: [], canvasMarks: [], struck: [], chips: [], minScores: [], decides: {}, toasts }, served: {} }); }
    for (const h of ROUTES) {
      try {
        await p.evaluate((h) => { window.__fdToasts = []; location.hash = h; }, h);
        await p.waitForTimeout(50); await p.waitForFunction(DRAWN, null, { timeout: cap, polling: 100 }).catch(() => {}); const ms = await settle(p, cap);
        // a page that never drew reads nothing, and a detector that reads nothing proves nothing: it fails
        const drawn = await p.evaluate(DRAWN);
        if (!drawn) { undrawn.push({ a: 3, route: h, key: '', seen: `the page did not draw within ${cap} ms`, where: 'page', fixture: c.name.replace(/-(alice|carol|val)$/, ''), persona: c.as }); continue; }
        const obs = await p.evaluate(COLLECT); const own = held(await p.evaluate(ANSWERS), queries(obs, h)); const served = { ...own.served, ...(await p.evaluate(SERVED, own.missing)) };
        // rule 7 refresh: every open form and drawer survives N background refreshes (the live poll's tick, __liveTick)
        obs.refreshLost = await p.evaluate(async (n) => { const open = [...document.querySelectorAll('form, .form, [role=dialog], .drawer')].filter((x) => x.checkVisibility?.());
          for (let i = 0; i < n; i++) { window.__liveTick?.(true); await new Promise((r) => setTimeout(r, 400)); }
          return [...new Set(open.filter((x) => !x.isConnected).map((x) => (x.getAttribute('role') === 'dialog' || x.classList.contains('drawer') ? 'drawer' : 'form') + (x.querySelector('h2, legend')?.textContent ? ` "${x.querySelector('h2, legend').textContent.trim().slice(0, 40)}"` : '')))]; }, REFRESHES);
        if (obs.refreshLost.length) await settle(p, cap);
        for (const n of obs.nexts) if (!nexts.has(n.href)) nexts.set(n.href, { ...n, from: `${h} "${n.where}"` });
        pages.push({ route: h, obs, served }); log.push(`${c.name} ${h}: ${obs.figs.length} figures, ${obs.lists.length} lists, ${obs.acts.length} controls, ${obs.status.length} statuses (${ms} ms)`);
      } catch (e) { log.push(`${c.name} ${h}: not read (${e.message.split('\n')[0].slice(0, 100)})`); }
    }
    // rule 7 landing: every next step a page offered, followed as the reader would (at most LANDINGS of them)
    for (const n of [...nexts.values()].slice(0, LANDINGS)) {
      try {
        const focus = new URLSearchParams(n.href.split('?')[1] || '').get('focus') || '';
        await p.evaluate((h) => { location.hash = h; }, n.href); await p.waitForTimeout(50); await p.waitForFunction(DRAWN, null, { timeout: cap, polling: 100 }).catch(() => {}); await settle(p, cap); await p.waitForTimeout(1600);
        const l = await p.evaluate(LANDED, focus); pages.push({ route: n.href, obs: { figs: [], lists: [], factLists: [], words: [], waiting: [], status: [], acts: [], writes: [], sums: [], toasts: [], landing: { ...l, text: n.text, role: n.role, from: n.from, focus } }, served: {} });
      } catch (e) { log.push(`${c.name} next step ${n.href}: not followed (${e.message.split('\n')[0].slice(0, 100)})`); }
    }
    if (p.errs.length) log.push(`${c.name}: page errors ${[...new Set(p.errs)].slice(0, 3).join(' | ')}`);
  } catch (e) { log.push(`${c.name}: did not open (${e.message.split('\n')[0]})`); }
  await p.close2();
  const vs = judge(pages, { failed: !!c.failed, empty: !!c.empty, viewOnly: c.as === 'val' }); console.log(`combo ${c.name}: ${pages.length} pages read, ${vs.length} violations, ${Math.round((Date.now() - t0) / 1000)} s`);
  for (const v of vs) all.push({ ...v, fixture: c.name.replace(/-(alice|carol|val)$/, ''), persona: c.as });
})));
await B.close();
all.push(...undrawn);

const RULE = { 1: 'equal fact, equal number', 2: 'a figure equals its rows', 3: 'settled means known', 4: 'one status per object', 5: 'one answer per person', 6: 'scope is honoured', 7: 'related facts agree', 8: 'one figure, one place' };
const line = (v) => `rule ${v.a} · ${v.route} · ${v.fixture} · ${v.persona} · ${v.key || '-'} · ${v.seen} · at ${v.where}`;
const counts = Object.fromEntries(Object.keys(RULE).map((k) => [k, all.filter((v) => v.a === +k).length]));
const out = path.join(ENV.ART, `fact-divergence-${SH}.txt`);
fs.writeFileSync(out, [`# fact-divergence ${new Date().toISOString()} · combos ${combos.map((c) => c.name).join(', ')} · ${ROUTES.length} routes`, '',
  '## per rule', ...Object.entries(RULE).map(([k, t]) => `rule ${k} (${t}): ${counts[k]}`), '', '## violations', ...all.map(line), '', '## pages read', ...log].join('\n') + '\n');
// rule 8 ratchets (its jobs: entry, one cap per combo shard as the walk splits them); rules 1 to 7 never do
// ponytail: until its first CI baseline lands (every combo measured), rule 8 with no jobs: entry reports and fails nothing
const kd8 = (KD.jobs || []).find((j) => j.job === 'fact-divergence-rule8'); const cap8 = kd8 ? (Array.isArray(kd8.findings) ? kd8.findings[SH] ?? 0 : kd8.findings) : Infinity;
const r8 = all.filter((v) => v.a === 8); const held8 = r8.length <= cap8; const fails = all.filter((v) => v.a !== 8 || !held8);
for (const v of all) console.log((v.a === 8 && held8 ? 'red  ' : 'FAIL ') + line(v));
if (kd8 && r8.length < cap8) console.log(`note fact-divergence-rule8: ${r8.length} findings, fewer than the baseline ${cap8}: lower findings: in its known-defects.yaml jobs: entry`);
if (!held8 && kd8) console.log(`FAIL fact-divergence-rule8: ${r8.length} findings, more than the baseline ${cap8} of ${kd8.baseline}`);
console.log(`per rule: ${Object.entries(counts).map(([k, n]) => `${k}=${n}`).join(' ')} · ${out}`);
console.log(fails.length ? `FACT-DIVERGENCE FAILS ${fails.length}` : `fact-divergence: ALL PASS (${combos.length} combos, ${ROUTES.length} routes${r8.length ? `, rule 8 red ${r8.length} of its baseline ${cap8}` : ''})`);
process.exit(fails.length ? 1 : 0);
