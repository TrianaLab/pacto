import * as ENV from './env.mjs';
// create-flow: every goal × step (1-4) × width (1440, 390) × theme of #/build/new?goal=…&step=…, plus the rail sheet opened on
// mobile. Runs the full detector set in each state and the create-flow checks:
//   reachable-empty-step  a step with no input controls and no explanation, or a later step reachable without a step-1 pick
//   whitespace-imbalance  a short main column next to a much taller rail leaving a large empty region (desktop)
//   sticky-rail           on a long step the rail's top stays in the viewport while scrolling (desktop)
//   sheet                 on mobile the rail opens as a sheet, passes the detectors, and closes again
//   label-inconsistency   app-wide: the shared actions (Code, Agent prompt) labelled differently anywhere (other data-* actions carry
//                         live counts and names, so only on-page duplicates of those are compared, by the detector)
// Usage: node create-flow.mjs   [GOALS="offer gate"] [W=1440,390] [T=light,dark] [P=4] [BASE=...]
const { memServe } = await import('./serve-mem.mjs'); // the mockup from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const WS = (process.env.W || '1440,390').split(',').map(Number), TS = (process.env.T || 'light,dark').split(',');
const b = await chromium.launch(); const bad = []; const seen = new Set(); const labels = new Map(); let states = 0;
const flag = (r, view, cat, el, msg) => { const k = [r, cat, el, msg.replace(/\d+/g, '#')].join('|'); if (seen.has(k)) return; seen.add(k); bad.push({ route: r, view, cat, el, msg }); };
const newPage = async (w, theme) => { const c = await b.newContext({ viewport: { width: w, height: w < 700 ? 844 : 900 }, reducedMotion: 'reduce' }); await memServe(c); await c.addInitScript(DET); const p = await c.newPage(); p.setDefaultTimeout(4000); p.perr = []; p.on('pageerror', (e) => p.perr.push(e.message.slice(0, 120))); p.theme = theme; return p; };
const load = async (p, r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&theme=${p.theme}&n=${Math.random()}${r}`, { timeout: 20000 }); await ENV.loaded(p, 30000).catch(() => {}); await p.evaluate(() => window.__settle(150, 8000)); /* a slow runner draws a step's form after its reads, past two seconds */ return true; } catch (e) { if (!isReset(e)) { flag(r, '', 'load', '', e.message.slice(0, 100)); return false; } await p.waitForTimeout(400); } } return false; };
const collect = async (p, r) => { for (const [k, l] of await p.evaluate(() => window.__actions().filter((a) => !a.list && (a.key === 'code' || a.key === 'agent-prompt')).map((a) => [a.key, a.label]))) { const m = labels.get(k) || labels.set(k, new Map()).get(k); if (!m.has(l)) m.set(l, r); } };
const goals = process.env.GOALS ? process.env.GOALS.split(' ') : await (async () => { const p = await newPage(1440, 'light'); await load(p, '#/build/new?goal=offer&step=1'); const g = ENV.REAL ? await (async () => { await load(p, '#/build/new'); await ENV.loaded(p).catch(() => {}); return p.evaluate(() => [...new Set([...document.querySelectorAll('a[href*="goal="]')].map((a) => (a.getAttribute('href').match(/goal=([\w-]+)/) || [])[1]).filter(Boolean))]); })() : await p.evaluate(() => CF_GOALS.map((x) => x[0])); /* the real build: the goals its create page links */ await p.context().close(); return g; })();
const jobs = []; for (const w of WS) for (const t of TS) for (const g of goals) for (const s of [1, 2, 3, 4]) jobs.push([w, t, `#/build/new?goal=${g}&step=${s}`, s]);
let ji = 0;
await Promise.all(Array.from({ length: +process.env.P || 6 }, async () => { const pages = {};
  while (ji < jobs.length) { const [w, t, r, s] = jobs[ji++]; const view = `${w} ${t}`; const p = pages[view] ||= await newPage(w, t); if (!(await load(p, r))) continue; states++;
    for (const x of await p.evaluate(() => window.__vqa())) flag(r, view, x.cat, x.el, x.msg);
    await collect(p, r);
    // every tab of the step (Found, Starters, Your own...) and the hosted-producer form behind "Your own": the detectors in each
    for (const tab of await p.evaluate(() => [...document.querySelectorAll('#app [data-cftab]')].filter((x) => x.checkVisibility()).map((x) => x.dataset.cftab))) {
      try { await p.click(`#app [data-cftab="${tab}"]`, { timeout: 2000 }); await p.evaluate(() => window.__settle(100, 1200)); } catch { continue; }
      for (const x of await p.evaluate(() => window.__vqa())) flag(`${r} [tab: ${tab}]`, view, x.cat, x.el, x.msg);
      if (await p.locator('#app [data-cfhosted]:visible').count()) { try { await p.click('#app [data-cfhosted]', { timeout: 2000 }); await p.evaluate(() => window.__settle(100, 1200)); for (const x of await p.evaluate(() => window.__vqa())) flag(`${r} [tab: ${tab} › hosted]`, view, x.cat, x.el, x.msg); } catch {} } }
    const c = await p.evaluate((s) => { const out = []; const app = document.querySelector('#app'); const form = app.querySelector('.cf-form, .cf') || app; const rail = app.querySelector('.cf-rail'); const tb = document.querySelector('header.topbar')?.getBoundingClientRect().bottom || 0;
      const vis = (e) => e.checkVisibility(); const nav = (e) => e.closest('.cf-nav, .actions, .ph, .cf-steps, .cf-rail, nav');
      const ctl = [...form.querySelectorAll('input:not([type=hidden]), select:not(.dd-native), textarea, .dd-btn, [role=radio], [role=checkbox], [role=option], [role=switch], [data-cfpick], [data-cfquick], [data-cfaddrule], [contenteditable=true]')].filter((e) => vis(e) && !nav(e));
      const expl = [...form.querySelectorAll('p, li, dd, .empty')].filter((e) => vis(e) && !nav(e) && !e.closest('.visually-hidden') && (e.textContent || '').trim().length >= 25);
      if (!ctl.length && !expl.length) out.push(['reachable-empty-step', 'form', `step ${s} renders with no input controls and no explanation`]);
      if (s > 1) { const next = [...form.querySelectorAll('.cf-nav .primary, [data-cfnext]')].find(vis); const why = expl.some((e) => /step 1|first|go back|nothing (is )?(picked|chosen)|no .{0,30}(picked|chosen)|pick .{0,40} first|choose .{0,40} first/i.test(e.textContent));
        if (next && !next.disabled && next.getAttribute('aria-disabled') !== 'true' && !ctl.length && !why) out.push(['reachable-empty-step', 'Next', `step ${s} is reachable without a step-1 pick and offers Next with nothing to decide`]); }
      if (rail && vis(rail) && innerWidth >= 1024) { const fr = form.getBoundingClientRect(), rr = rail.getBoundingClientRect(); if (fr.height < innerHeight * 0.4 && rr.height > fr.height * 2 && rr.bottom - fr.bottom > innerHeight * 0.3) out.push(['whitespace-imbalance', 'main column', `main column ${Math.round(fr.height)}px next to a ${Math.round(rr.height)}px rail: ${Math.round(rr.bottom - fr.bottom)}px of empty page beside the rail`]); }
      return out; }, s);
    for (const [cat, el, msg] of c) flag(r, view, cat, el, msg);
    if (w >= 1024) { const st = await p.evaluate(async () => { const rail = document.querySelector('#app .cf-rail'); if (!rail || !rail.checkVisibility()) return []; const H = document.documentElement.scrollHeight; if (H < innerHeight * 1.3) return []; const tb = document.querySelector('header.topbar')?.getBoundingClientRect().bottom || 0; const out = [];
        for (const f of [0.5, 1]) { window.scrollTo(0, (H - innerHeight) * f); await new Promise((r) => setTimeout(r, 120)); const rr = rail.getBoundingClientRect(); if (!(rr.top >= tb - 2 && rr.top < innerHeight)) out.push(`at ${Math.round(f * 100)}% scroll the rail's top is at ${Math.round(rr.top)}px (viewport ${Math.round(tb)}..${innerHeight}px)`); } window.scrollTo(0, 0); return out; });
      for (const m of st) flag(r, view, 'sticky-rail', 'aside.cf-rail', m); }
    if (w < 700) { const sb = p.locator('#app .cf-sheet-btn:visible').first();
      if (await sb.count()) { try { await sb.click({ timeout: 2000 }); await p.waitForTimeout(300); } catch {} const open = await p.evaluate(() => { const r = document.querySelector('#app .cf-rail'); return !!r && r.checkVisibility() && r.getBoundingClientRect().height > 40; });
        if (!open) flag(r, view, 'sheet', '.cf-sheet-btn', 'the rail sheet does not open on mobile'); else { for (const x of await p.evaluate(() => window.__vqa())) flag(r + ' [rail open]', view, x.cat, x.el, x.msg);
          const cl = p.locator('#app .cf-rail [data-cfsheet="0"]:visible').first(); if (await cl.count()) { await cl.click().catch(() => {}); await p.waitForTimeout(250); } else await p.keyboard.press('Escape');
          if (await p.evaluate(() => { const r = document.querySelector('#app .cf-rail'); return !!r && r.checkVisibility() && r.getBoundingClientRect().top < innerHeight - 60; })) flag(r, view, 'sheet', '.cf-rail', 'the rail sheet does not close again'); } } }
    if (p.perr.length) { flag(r, view, 'pageerror', '', [...new Set(p.perr)].join(' | ')); p.perr.length = 0; } }
  for (const p of Object.values(pages)) await p.context().close(); }));
// app-wide label comparison: one render of every route at 1440 light adds its actions
if (WS.includes(1440) && !process.env.BASE) { /* once per suite: the 1440 job */ const list = [...ROUTES]; let ri = 0; await Promise.all(Array.from({ length: +process.env.P || 6 }, async () => { const p = await newPage(1440, 'light'); while (ri < list.length) { const r = list[ri++]; if (await load(p, r)) await collect(p, r); } await p.context().close(); })); }
for (const [k, m] of labels) if (m.size > 1) flag('(app-wide)', '1440 light', 'label-inconsistency', k, `one action, ${m.size} labels: ${[...m].slice(0, 4).map(([l, r]) => `"${l}" (${r})`).join(' vs ')}`);
await b.close(); fs.writeFileSync(process.env.BASE ? ENV.ART + '/proof/create-flow.json' : ENV.ART + '/create-flow-' + WS.join('-') + '.json', JSON.stringify(bad, null, 1)); // proof copies never overwrite the real findings
const by = {}; for (const x of bad) by[x.cat] = (by[x.cat] || 0) + 1;
for (const x of bad.slice(0, 60)) console.log(`${x.route} ${x.view} ${x.cat} ${String(x.el).slice(0, 60)} ${x.msg.slice(0, 140)}`);
console.log(`create-flow: ${bad.length ? 'FAILS ' + bad.length + ' ' + JSON.stringify(by) : 'ALL PASS'} (${states} states, ${goals.length} goals)`); process.exit(bad.length ? 1 : 0);
