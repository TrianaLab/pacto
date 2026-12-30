import * as ENV from './env.mjs';
// no-remount-on-live-tick (P36d): a live update patches in place. For every route, the open state it loads with plus the zooms and
// popovers a click opens (one per kind, capped): record the open elements (zoom card, dialog, drawer, drill, panel, popover, open
// disclosure, expanded trigger), their boxes, opacity and visibility, the focused element and the scroll positions; then force a live tick
// with a changed answer and one with the same answer (window.__liveTick) and fail when an open element was detached or re-created, focus
// was lost, anything scrolled, an opacity/visibility flash or animation started, or a box moved although its data did not change.
// The unchanged tick must also keep every element inside the open state. Self-check: the page with the pre-fix remount put back
// (pre-remount.js, the zoomed environment in Delivery) must fail, so the detector is proven to catch the original remount.
// Usage: node no-remount-on-live-tick.mjs   [ROUTES="#/delivery ..."] [CAP=2] [W=1440] [SHARD=k/n] [SELF=0 skips the self-check]
const { memServe } = await import('./serve-mem.mjs');
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const PRE = fs.readFileSync(ENV.HERE + '/pre-remount.js', 'utf8'); // the pre-fix remount, put back for the self-check
const CAP = +process.env.CAP || 2, W = +process.env.W || 1440;
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const routes = (process.env.ROUTES ? process.env.ROUTES.split(' ') : [...new Set(ROUTES.filter((r) => !/\[/.test(r)))]).filter((_, i) => i % SN === SH);
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const ZSEL = '[data-chz], [data-ev], .ch-blk, a[href*="focus="], .mt-st button, .mt-gate, .mt-mk, [data-tok], .lm-nb, .src-n, .src-c, [data-drill], [data-zoom], [data-envd], .cdot, a.fn';
const PSEL = ['[aria-haspopup]', '[aria-expanded="false"]', 'summary'].map((x) => `#app ${x}:not([aria-disabled=true]):not(.apb):not(.code-btn)`).join(', ');
// in the page: mark what is open, tick, check
const NRM = `window.__nrmTick = (ch) => { if (window.__liveTick) return window.__liveTick(ch); const p = LIVE.paused; LIVE.paused = false; if (ch) { liveTick(); lmTick(); } else { for (const el of document.querySelectorAll('[data-live]')) if (LIVE_R[el.dataset.live]) applyRegion(el); lmRefresh(); } LIVE.paused = p; };
window.__nrmMark = async () => { const S = window.__OPEN_SEL + ', details[open], .drill, [aria-expanded=true]';
  const els = [...document.querySelectorAll(S)].filter((x) => x.checkVisibility() && x.getBoundingClientRect().height > 4 && !x.closest('.side, header.topbar, #toast, .upd-bar')).slice(0, 40);
  if (!els.length) return 0; const a = document.activeElement; if (!a || a === document.body) els.map((e) => e.querySelector('button:not([disabled]), [href], input, select, textarea, summary')).find((x) => x && x.checkVisibility())?.focus({ preventScroll: true });
  for (const e of els) if (e.scrollHeight > e.clientHeight + 20 && /auto|scroll/.test(getComputedStyle(e).overflowY)) e.scrollTop = 12;
  // the scroll set here is dispatched on the next frames, and what follows its scroller (a popover placed on its trigger) moves
  // then: the boxes are recorded after it lands, so the mark's own scroll is never read as a move made by the tick
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  const st = (e) => { const r = e.getBoundingClientRect(); const cs = getComputedStyle(e); return { x: r.x, y: r.y, w: r.width, h: r.height, op: cs.opacity, vis: cs.visibility, txt: e.textContent.replace(/\\s+/g, ' ').trim(), sc: e.scrollTop }; };
  const hs = [...document.querySelectorAll('#app *')].filter((x) => !x.closest('svg')).slice(0, 8000).map((x) => { const r = x.getBoundingClientRect(); return [x, r.y, r.height]; });
  window.__NRM = { els, st, hs, before: els.map(st), sub: els.flatMap((e) => [...e.querySelectorAll('*')].filter((x) => !x.closest('svg') || x.tagName === 'svg')).slice(0, 6000), act: document.activeElement, y: scrollY, anim: new Set(document.getAnimations()) }; return els.length; };
window.__nrmCheck = (changed) => { const N = window.__NRM, out = []; const nm = (e) => e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + '.' + String(e.className?.baseVal ?? e.className).trim().split(/\\s+/).slice(0, 2).join('.');
  const tick = changed ? 'changed' : 'unchanged';
  // why(e, y): what above e changed height and pushed it, the innermost such element (none when e moved on its own)
  const why = (e, y) => { const g = N.hs.filter(([x, y0, h]) => x.isConnected && y0 < y && !x.contains(e) && !e.contains(x) && Math.abs(x.getBoundingClientRect().height - h) > 0.5).pop(); return g ? ', pushed by ' + nm(g[0]) + ' height ' + g[2].toFixed(1) + ' -> ' + g[0].getBoundingClientRect().height.toFixed(1) + ' "' + g[0].textContent.replace(/\\s+/g, ' ').trim().slice(0, 60) + '"' : ''; };
  N.els.forEach((e, i) => { if (!e.isConnected) { out.push('remount: ' + nm(e) + ' was detached and re-created by the ' + tick + ' tick'); return; } const a = N.before[i], b = N.st(e);
    if (a.op !== b.op || a.vis !== b.vis) out.push('flash: ' + nm(e) + ' opacity/visibility ' + a.op + '/' + a.vis + ' -> ' + b.op + '/' + b.vis + ' (' + tick + ' tick)');
    if (Math.abs(a.sc - b.sc) > 1) out.push('scroll: ' + nm(e) + ' scrollTop ' + a.sc + ' -> ' + b.sc + ' (' + tick + ' tick)');
    if ((!changed || a.txt === b.txt) && (Math.abs(a.x - b.x) > 1 || Math.abs(a.y - b.y) > 1 || Math.abs(a.w - b.w) > 1 || Math.abs(a.h - b.h) > 1)) out.push('moved: ' + nm(e) + ' box ' + [a.x, a.y, a.w, a.h].map(Math.round) + ' -> ' + [b.x, b.y, b.w, b.h].map(Math.round) + ' with unchanged data (' + tick + ' tick)' + why(e, a.y)); });
  if (N.act && N.act !== document.body && document.activeElement !== N.act) out.push('focus: ' + nm(N.act) + (N.act.isConnected ? ' lost focus' : ' was re-created') + ' on the ' + tick + ' tick');
  if (Math.abs(scrollY - N.y) > 1) out.push('scroll: the page scrolled ' + N.y + ' -> ' + scrollY + ' (' + tick + ' tick)');
  if (!changed) { const gone = N.sub.filter((x) => !x.isConnected); if (gone.length) out.push('remount: ' + gone.length + ' element(s) inside the open state re-created by the unchanged tick, e.g. ' + nm(gone[0])); }
  for (const an of document.getAnimations()) { if (N.anim.has(an)) continue; const t = an.effect?.target; if (!t || !N.els.some((e) => e.contains(t))) continue; const kf = an.effect.getKeyframes?.() || [];
    if (!changed || kf.some((k) => 'opacity' in k || 'visibility' in k)) out.push('flash: an animation started on ' + nm(t) + ' (' + tick + ' tick)'); }
  return out; };`;
const b = await chromium.launch(); const bad = []; let states = 0; let dlvZoom = 0; const SEEN = new Set();
async function newPage(pre) { const ctx = await b.newContext({ viewport: { width: W, height: W < 700 ? 844 : 900 }, reducedMotion: 'reduce' }); await memServe(ctx);
  if (pre) await ctx.addInitScript(PRE);
  await ctx.addInitScript(DET); await ctx.addInitScript(NRM); const p = await ctx.newPage(); p.setDefaultTimeout(3000); return { ctx, p }; }
// one open state: mark, changed tick, mark again, unchanged tick; returns the findings
async function probe(p) { const out = [];
  for (const ch of [true, false]) { const n = await p.evaluate(() => window.__nrmMark()).catch(() => 0); if (!n) return { n: 0, out };
    await p.evaluate((c) => window.__nrmTick(c), ch).catch((e) => out.push('tick threw: ' + e.message.slice(0, 80))); await p.waitForTimeout(120);
    out.push(...(await p.evaluate((c) => window.__nrmCheck(c), ch).catch(() => []))); }
  return { n: 1, out }; }
async function worker(list, base = BASE, pre = false) { const { ctx, p } = await newPage(pre); const found = []; const perr = new Set(); p.on('pageerror', (e) => perr.add(e.message.slice(0, 120)));
  const load = async (r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${base}&n=${Math.random()}${r}`, { timeout: 20000 }); await p.evaluate(() => window.__settle(150, 2000)); return true; } catch (e) { if (!isReset(e)) { found.push(`${r}: load ${e.message.slice(0, 90)}`); return false; } await p.waitForTimeout(400); } } return false; };
  for (const r of list) { if (!(await load(r))) continue; const area = (r.split('#/')[1] || '').split(/[/?]/)[0];
    { const x = await probe(p); states += x.n; for (const f of x.out) found.push(`${r} [as loaded] ${f}`); }
    // the zooms and popovers a click opens: one per kind (zooms) or per unseen trigger (popovers), CAP each
    for (const [sel, kindOf] of [[ZSEL, 'zoom'], [PSEL, 'open']]) { const tried = new Set(); let nr = 0;
      for (let k = 0; k < 12 && nr < CAP; k++) { if (!(await load(r))) break;
        const pick = await p.evaluate(({ sel, tried, kindOf }) => { const kind = (e) => kindOf === 'zoom' ? sel.split(', ').find((s) => e.matches(s)) : [e.tagName, (e.getAttribute('aria-label') || e.textContent).trim().replace(/\s+/g, ' ').slice(0, 30), e.className].join('|');
          const C = [...document.querySelectorAll(sel)].filter((e) => e.checkVisibility() && e.getBoundingClientRect().width > 4 && !e.closest('[aria-hidden=true], [data-vqa-overlay], .side, header.topbar') && !tried.includes(kind(e)));
          const e = C[0]; if (!e) return null; e.scrollIntoView({ block: 'center' }); e.setAttribute('data-nrm', '1'); return { kind: kind(e), label: (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40) }; }, { sel, tried: [...tried], kindOf });
        if (!pick) break; tried.add(pick.kind); if (kindOf === 'open') { const key = area + '|' + pick.kind; if (SEEN.has(key)) continue; SEEN.add(key); }
        await p.evaluate(() => window.__openMark());
        try { await p.locator('[data-nrm]').first().click({ timeout: 2000 }); } catch { continue; } await p.waitForTimeout(400); await p.evaluate(() => window.__settle(150, 2000)); /* what the open reads, and a face its text asks for, land before the tick */
        const o = await p.evaluate(() => window.__opened()).catch(() => null); if (!o) continue; nr++;
        // what opened may still read (a dialog that shows Reading… first): its content lands before the ticks, never during them
        await p.waitForFunction(() => ![...document.querySelectorAll('[role=dialog], .dlg, .mt-card, .drawer')].some((d) => d.querySelector('[aria-busy="true"]') || [...d.querySelectorAll('[role=status], .more')].some((e) => /^Reading /.test(e.textContent.trim()))), null, { timeout: 10000 }).catch(() => {}); await p.evaluate(() => window.__settle(150, 3000));
        if (/#\/delivery/.test(await p.evaluate(() => location.hash)) && (await p.locator('.mt-wrap.zoomed .mt-card').count())) dlvZoom++;
        const x = await probe(p); states += x.n; for (const f of x.out) found.push(`${r} [${kindOf}: ${pick.label}] ${f}`); } }
    if (perr.size) { found.push(`${r} pageerror: ${[...perr].join(' | ')}`); perr.clear(); } }
  await ctx.close(); return found; }
// self-check: the pre-fix copy must fail on a zoomed environment in Delivery
if (process.env.SELF !== '0' && SH === 0) {
  { const s0 = states, d0 = dlvZoom, seen = new Set(SEEN); const f = await worker(['#/delivery'], BASE, true); states = s0; dlvZoom = d0; SEEN.clear(); for (const k of seen) SEEN.add(k);
    if (!f.some((x) => /zoom: .*remount: (div|section)\.mt-(card|wrap)/.test(x))) bad.push('self-check: the detector missed the pre-fix remount of the zoomed environment card in Delivery' + (f.length ? ` (it saw: ${f[0].slice(0, 100)})` : ''));
    else console.log(`self-check: the pre-fix copy fails as expected (${f.length} findings, e.g. ${f.find((x) => /remount: (div|section)\.mt-/.test(x)).slice(0, 110)})`); } }
const P = +process.env.P || 4; const res = await Promise.all(Array.from({ length: P }, (_, k) => worker(routes.filter((_, i) => i % P === k)))); bad.push(...res.flat());
// on the port, Delivery may not be ported yet (its not-yet state, RenderView.svelte): then there is no zoom to test, said so
const pending = async (r) => { const c = await b.newContext(); await memServe(c); const p = await c.newPage(); await p.goto(`${BASE}&n=${Math.random()}${r}`); await p.waitForTimeout(1500); const v = await p.evaluate(() => !!document.querySelector('[data-port="pending"]')); await c.close(); return v; };
if (routes.includes('#/delivery') && !dlvZoom) { if (await pending('#/delivery')) console.log('#/delivery is not ported yet: the zoomed environment case waits for it'); else bad.push('#/delivery: no zoomed environment was opened, so the original case went untested'); }
await b.close(); console.log(bad.join('\n')); console.log(`no-remount-on-live-tick: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${states} open states on ${routes.length} routes)`); process.exit(bad.length ? 1 : 0);
