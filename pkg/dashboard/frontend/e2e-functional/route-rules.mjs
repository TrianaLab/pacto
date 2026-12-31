import * as ENV from './env.mjs';
// route-rules: on EVERY route (one load each) for one combo (COMBO=dark1440 | light1440 | light390):
//   axe (all rules incl. color-contrast), focus-ring (Tab through chrome and page content, each focus must change outline,
//   shadow, border, background or color on the element or its two nearest ancestors), sticky-covered (after scrolling,
//   every sticky/fixed element in page content paints on top of what scrolls under it and never hides under the top bar),
//   reduced-motion (with prefers-reduced-motion: reduce nothing animates forever or for longer than 200 ms),
//   and the detector's copy / no-name / empty-error / hscroll categories.
// Usage: COMBO=dark1440 node route-rules.mjs   [ROUTES="#/ #/build"]  [BASE=file:///path/to/page.html?live=0]
const { memServe } = await import('./serve-mem.mjs'); // the page from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const COMBO = process.env.COMBO || 'dark1440'; const THEME = COMBO.startsWith('dark') ? 'dark' : 'light'; const W = +COMBO.replace(/\D/g, '');
// defaults: the detector categories (copy, no-name, empty-error, hscroll) already run in vqa at these same combos, so det is opt-in here;
// colour contrast needs both themes (axe at 1440 light and dark); focus rings and motion do not depend on width; sticky layout does.
const CHECKS = new Set((process.env.CHECKS || { light1440: 'axe', dark1440: 'axe,focus,sticky,motion', light390: 'sticky' }[COMBO] || 'axe,focus,sticky,motion').split(','));
const routes = process.env.ROUTES ? process.env.ROUTES.split(' ') : ROUTES;
const DETCATS = new Set(['copy', 'no-name', 'empty-error', 'hscroll']);
const b = await chromium.launch(); const bad = []; const seen = new Set();
const flag = (r, cat, el, msg) => { const k = cat + '|' + el + '|' + msg.replace(/\d+/g, '#'); if (seen.has(k)) return; seen.add(k); bad.push({ route: r, combo: COMBO, cat, el, msg }); };
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|socket hang up|page.goto: Timeout/.test(e.message); // transport only; page errors are never retried
async function worker(list) {
  const ctx = await b.newContext({ viewport: { width: W, height: W < 700 ? 844 : 900 }, reducedMotion: 'reduce' }); await memServe(ctx); await ctx.addInitScript(DET);
  const p = await ctx.newPage(); p.setDefaultTimeout(5000); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let n = 0; for (const r of list) {
    // retry only a connection reset, never a page error
    // a full load per route (RELOAD_EVERY=n reuses the page for n routes via hash navigation: faster, but hover/dim state from one route leaks into the next)
    if (n++ % (+process.env.RELOAD_EVERY || 1) && await p.evaluate((h) => { document.activeElement?.blur(); document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); if (document.querySelector('#dlg-root .dlg, .drill, #search .spal')) return false; location.hash = h; window.scrollTo(0, 0); return true; }, r).catch(() => false)) { await p.evaluate(() => window.__settle(150, 2000)); await p.evaluate(() => window.scrollTo(0, 0)); errs.length = 0; } else {
    let ok = false; for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&theme=${THEME}&n=${Math.random()}${r}`, { timeout: 20000 }); ok = true; break; } catch (e) { if (!isReset(e)) { flag(r, 'load', '', e.message.slice(0, 120)); break; } await p.waitForTimeout(500); } }
    if (!ok) continue; await ENV.loaded(p, 30000).catch(() => {}); /* a slow runner draws the page's heading after its reads */ await p.waitForSelector('main h1', { timeout: 20000 }).catch(() => {}); /* a page drawn in parts (the Audit log) draws its h1 with its first answer */ await p.evaluate(() => window.__settle(150, 2000)); /* a part still reading (the builder reads the golden paths) is dimmed on purpose: judged once it answers, never forever */ for (let k = 0; k < 2; k++) { await p.waitForFunction(() => !document.querySelector('[aria-busy="true"]'), null, { timeout: 15000, polling: 100 }).catch(() => {}); await p.evaluate(() => window.__settle(150, 2000)); } /* twice: a lazy part mounts reading after the first answer */ errs.length = 0; }
    if (CHECKS.has('det')) for (const x of await p.evaluate(() => window.__vqa())) if (DETCATS.has(x.cat)) flag(r, x.cat, x.el, x.msg);
    if (CHECKS.has('motion')) for (const m of await p.evaluate(() => document.getAnimations().filter((a) => a.playState === 'running').map((a) => { const t = a.effect?.getTiming?.() || {}; const tg = a.effect?.target; return { inf: t.iterations === Infinity, d: +t.duration || 0, name: a.animationName || a.transitionProperty || a.id || 'animation', el: tg ? `${tg.tagName?.toLowerCase()}.${String(tg.className?.baseVal ?? tg.className).split(' ')[0]}` : '?' }; }).filter((x) => x.inf || x.d > 200)))
      flag(r, 'reduced-motion', m.el, `${m.name} runs ${m.inf ? 'forever' : m.d + 'ms'} under prefers-reduced-motion: reduce`);
    if (CHECKS.has('axe')) { const ax = await new AxeBuilder({ page: p }).exclude('#mock-bar').analyze().catch((e) => ({ violations: [{ id: 'axe-crash', nodes: [{ target: [e.message.slice(0, 60)] }] }] }));
      for (const v of ax.violations) flag(r, 'axe', String(v.nodes[0].target), `${v.id} (${v.nodes.length} nodes)`); }
    if (CHECKS.has('focus')) {
      await p.evaluate(() => { window.scrollTo(0, 0); window.__fr = []; });
      const tabs = async (n) => { for (let i = 0; i < n; i++) { await p.keyboard.press('Tab'); const stop = await p.evaluate(() => { const a = document.activeElement; if (!a || a === document.body) return false; if (a.closest('[role=dialog], .dlg')) return true; // a dialog opened by focus: stop
          const sig = (el) => { const s = getComputedStyle(el); return [s.outlineStyle === 'none' || parseFloat(s.outlineWidth) === 0 ? 'none' : s.outlineStyle + s.outlineWidth + s.outlineColor + s.outlineOffset, s.boxShadow, s.borderTopColor + s.borderBottomColor + s.borderBottomWidth, s.backgroundColor, s.color, s.textDecorationLine, s.stroke, s.strokeWidth, s.fill].join('|'); }; const ring = (a) => [a, a.parentElement, a.parentElement?.parentElement, ...[...a.querySelectorAll('*')].slice(0, 40)].map((x) => (x ? sig(x) : ''));
          if (!window.__fr.some((x) => x.el === a)) window.__fr.push({ el: a, f: ring(a) }); return false; }); if (stop) break; } };
      await tabs(10); // chrome: skip link, top bar, sidebar
      await p.evaluate(() => { const m = document.querySelector('#main') || document.querySelector('main'); if (m) { if (!m.hasAttribute('tabindex')) m.setAttribute('tabindex', '-1'); m.focus({ preventScroll: true }); } });
      await tabs(25); await p.keyboard.press('Escape').catch(() => {});
      for (const x of await p.evaluate(() => { const sig = (el) => { const s = getComputedStyle(el); return [s.outlineStyle === 'none' || parseFloat(s.outlineWidth) === 0 ? 'none' : s.outlineStyle + s.outlineWidth + s.outlineColor + s.outlineOffset, s.boxShadow, s.borderTopColor + s.borderBottomColor + s.borderBottomWidth, s.backgroundColor, s.color, s.textDecorationLine, s.stroke, s.strokeWidth, s.fill].join('|'); }; const ring = (a) => [a, a.parentElement, a.parentElement?.parentElement, ...[...a.querySelectorAll('*')].slice(0, 40)].map((x) => (x ? sig(x) : ''));
        document.activeElement?.blur(); const out = [];
        for (const { el, f } of window.__fr) { if (!el.isConnected || !el.checkVisibility()) continue; const u = ring(el); if (u.length === f.length && u.every((v, i) => v === f[i])) out.push(`${el.tagName.toLowerCase()}${el.id ? '#' + el.id : ''}.${String(el.className?.baseVal ?? el.className).split(' ')[0]} "${(el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 30)}"`); }
        return out; })) flag(r, 'focus-ring', x, 'keyboard focus changes nothing visible on it, its two ancestors or its descendants (outline, shadow, border, background, colour, stroke)');
    }
    if (CHECKS.has('sticky')) for (const y of [600, 1400]) {
      const res = await p.evaluate(async (y) => { window.scrollTo(0, Math.min(y, document.documentElement.scrollHeight - innerHeight)); await new Promise((f) => setTimeout(f, 150)); if (scrollY < 100) return [];
        const top = document.querySelector('header.topbar'); const tb = top?.getBoundingClientRect(); const OVL = '.dd-lb,[role=dialog],#toast,.dlg,.drawer-bg,[role=tooltip],#tip,#chart-tip,#gloss-tip,.lbx-pop,.ovm-l,.create-l,#mock-bar,.spal,.skip';
        const out = []; for (const el of document.querySelectorAll('#app *, .view.on *, #main *')) { const s = getComputedStyle(el); if (s.position !== 'sticky' && s.position !== 'fixed') continue; if (!el.checkVisibility() || s.pointerEvents === 'none' || el.closest(OVL)) continue;
          const r = el.getBoundingClientRect(); if (r.width < 8 || r.height < 8 || r.bottom <= 0 || r.top >= innerHeight) continue; const name = `${el.tagName.toLowerCase()}.${String(el.className?.baseVal ?? el.className).split(' ')[0]}`;
          if (top && !top.contains(el) && s.position === 'sticky' && Math.abs(r.top - parseFloat(s.top)) < 1 && r.top < tb.bottom - 1 && r.bottom > tb.bottom) { out.push([name, `stuck at top ${s.top}, under the top bar (which ends at ${Math.round(tb.bottom)})`]); continue; }
          let hit = null; for (let i = 1; i < 6 && !hit; i++) for (let j = 1; j < 4 && !hit; j++) { const x = r.left + (r.width * i) / 6, yy = r.top + (r.height * j) / 4; if (yy < (tb?.bottom ?? 0) || x < 0 || x > innerWidth || yy > innerHeight) continue; const h = document.elementFromPoint(x, yy); if (h && h !== document.documentElement && !el.contains(h) && !h.closest(OVL) && !(top && top.contains(h)) && !h.contains(el)) hit = `${h.tagName.toLowerCase()}.${String(h.className?.baseVal ?? h.className).split(' ')[0]}@${Math.round(x)},${Math.round(yy)}`; }
          if (hit) out.push([name, `scrolled content paints over this sticky element: ${hit}`]); }
        return out; }, y);
      for (const [el, msg] of res) flag(r, 'sticky-covered', el, msg);
    }
    if (errs.length) flag(r, 'pageerror', '', [...new Set(errs)].join(' | ').slice(0, 200));
  }
  await ctx.close();
}
const T0 = Date.now(); const P = +process.env.P || 6; await Promise.all(Array.from({ length: P }, (_, k) => worker(routes.filter((_, i) => i % P === k))));
await b.close(); fs.writeFileSync(process.env.BASE ? `${ENV.ART}/proof/route-rules-${COMBO}.json` : `${ENV.ART}/route-rules-${COMBO}.json`, JSON.stringify(bad, null, 1)); // runs against a proof copy never overwrite the real findings
const by = {}; for (const x of bad) by[x.cat] = (by[x.cat] || 0) + 1;
for (const x of bad.slice(0, 40)) console.log(`${x.route} ${x.cat} ${x.el.slice(0, 70)} ${x.msg.slice(0, 120)}`);
console.log(`route-rules ${COMBO}: ${bad.length ? 'FAILS ' + bad.length + ' ' + JSON.stringify(by) : 'ALL PASS'} (${routes.length} routes, ${Math.round((Date.now() - T0) / 1000)}s)`); process.exit(bad.length ? 1 : 0);
