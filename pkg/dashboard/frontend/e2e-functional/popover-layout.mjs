import * as ENV from './env.mjs';
// popover-layout (maintainer finding 2026-12-24, the User menu): every menu, dropdown and popover on every route, opened
// one at a time at 390, 1280 and 1440 in light and dark, keeps its text readable. Inside what opened it fails on
//   overlap   two text boxes that overlap (a wrapped line running into the next row)
//   clipped   text cut by a container that neither scrolls nor ends it with an ellipsis, or by the viewport
//   row       a row (menuitem, option) whose text runs outside its own box
// The desktop viewports are 720 px tall, a laptop: a menu capped to the window height squeezed its rows there and not at 900.
// open-states runs the general detectors over open states; this job is the text geometry inside them, at every width.
// Usage: W=390,1280,1440 THEME=light,dark SHARD=k/n ROUTES='#/ #/audit' node popover-layout.mjs
const { memServe, jobContext } = await import('./serve-mem.mjs');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = ENV.BASE;
const WS = (process.env.W || '390,1280,1440').split(',').map(Number), THEMES = (process.env.THEME || 'light,dark').split(',');
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const routes = (process.env.ROUTES ? process.env.ROUTES.split(' ') : [...new Set(ROUTES.filter((r) => !/\[/.test(r)))]).filter((_, i) => i % SN === SH);
// a trigger of a menu, a listbox or a popover; a dialog opens a dialog (open-states and dialog-keys test those). A summary
// counts only when what it opens is positioned over the page (a disclosure in the flow is page layout)
const SEL = ['[aria-haspopup]:not([aria-haspopup=dialog]):not([aria-haspopup=false])', 'summary'].map((x) => `${x}:not([aria-disabled=true]):not([disabled])`).join(', ');
const KEYS = (L) => L.filter((x) => x.checkVisibility()).map((x) => [x.closest('header, .topbar') ? 'top' : '', x.tagName, (x.getAttribute('aria-label') || x.textContent).trim().replace(/\s+/g, ' ').slice(0, 30), x.className, x.getAttribute('aria-controls') || ''].join('|'));

// inspect(trigger): runs in the page. Finds what the trigger opened and returns its text-geometry findings, or null when
// nothing positioned opened
function inspect(t) {
  const vis = (e) => e && e.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  const POP = '[role=menu], [role=listbox], [role=tooltip], .umenu, .ovm-l, .dd-lb, .lbx-pop';
  let p = null;
  const ctl = t.getAttribute('aria-controls'); if (ctl) p = document.getElementById(ctl);
  if (!vis(p)) p = null;
  if (!p && t.tagName === 'SUMMARY') p = [...t.parentElement.children].find((c) => c !== t && vis(c) && /absolute|fixed/.test(getComputedStyle(c).position)) || null;
  if (!p) p = [...document.querySelectorAll(POP)].filter(vis).find((x) => x.getBoundingClientRect().width > 0 && !x.closest('#app .view:not(.on)')) || null;
  if (!p) return null;
  // the popup's own surface: the positioned box it lives in
  while (p.parentElement && !/absolute|fixed/.test(getComputedStyle(p).position) && p.parentElement.contains(p) && p.parentElement !== document.body && !p.matches(POP)) p = p.parentElement;
  const name = (e) => e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\s+/)[0] : '');
  const out = []; const vw = document.documentElement.clientWidth, vh = innerHeight;
  const pr = p.getBoundingClientRect();
  if (pr.left < -1 || pr.right > vw + 1 || pr.top < -1 || (getComputedStyle(p).position === 'fixed' && pr.bottom > vh + 1)) out.push(`clipped: ${name(p)} runs off the viewport (${Math.round(pr.left)}..${Math.round(pr.right)} x ${Math.round(pr.top)}..${Math.round(pr.bottom)}, viewport ${vw}x${vh})`);
  const boxes = []; const tw = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
  for (let n = tw.nextNode(); n; n = tw.nextNode()) {
    if (!n.textContent.trim()) continue; const el = n.parentElement; if (!vis(el)) continue;
    const rg = document.createRange(); rg.selectNodeContents(n);
    let rs = [...rg.getClientRects()].filter((q) => q.width > 1 && q.height > 1).map((q) => ({ l: q.left, r: q.right, t: q.top, b: q.bottom }));
    if (!rs.length) continue;
    const said = n.textContent.trim().replace(/\s+/g, ' ').slice(0, 30);
    // clip each line by every ancestor up to the popup that cuts its overflow; a cut that is neither a scroller nor an ellipsis is a finding
    for (let a = el; a && p.contains(a); a = a.parentElement) {
      const cs = getComputedStyle(a); if (cs.overflowX === 'visible' && cs.overflowY === 'visible') continue;
      if (a.offsetWidth <= 1 || a.offsetHeight <= 1) { rs = []; break; } // a visually hidden label (the sr-only pattern) shows nothing
      const ar = a.getBoundingClientRect(); const ell = cs.textOverflow === 'ellipsis' && /nowrap|pre/.test(cs.whiteSpace);
      const sx = /auto|scroll/.test(cs.overflowX), sy = /auto|scroll/.test(cs.overflowY);
      for (const q of rs) {
        if (cs.overflowX !== 'visible' && !sx && !ell && (q.l < ar.left - 1 || q.r > ar.right + 1)) out.push(`clipped: "${said}" cut sideways by ${name(a)}`);
        if (cs.overflowY !== 'visible' && !sy && (q.t < ar.top - 1 || q.b > ar.bottom + 1)) out.push(`clipped: "${said}" cut top or bottom by ${name(a)}`);
        if (cs.overflowX !== 'visible') { q.l = Math.max(q.l, ar.left); q.r = Math.min(q.r, ar.right); }
        if (cs.overflowY !== 'visible') { q.t = Math.max(q.t, ar.top); q.b = Math.min(q.b, ar.bottom); }
      }
      rs = rs.filter((q) => q.r - q.l > 1 && q.b - q.t > 1);
    }
    for (const q of rs) if (q.l < -1 || q.r > vw + 1) out.push(`clipped: "${said}" runs off the viewport`);
    const row = el.closest('[role=menuitem], [role=menuitemradio], [role=menuitemcheckbox], [role=option]');
    if (row && p.contains(row)) { const rr = row.getBoundingClientRect(); for (const q of rs) if (q.t < rr.top - 1 || q.b > rr.bottom + 1 || q.l < rr.left - 1 || q.r > rr.right + 1) { out.push(`row: "${said}" runs outside its row ${name(row)} (${Math.round(q.t)}..${Math.round(q.b)} in ${Math.round(rr.top)}..${Math.round(rr.bottom)})`); break; } }
    boxes.push({ n, said, rs });
  }
  for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
    const A = boxes[i], B = boxes[j];
    const hit = A.rs.some((a) => B.rs.some((b) => Math.min(a.r, b.r) - Math.max(a.l, b.l) > 2 && Math.min(a.b, b.b) - Math.max(a.t, b.t) > 2));
    if (hit) out.push(`overlap: "${A.said}" and "${B.said}"`);
  }
  return { name: name(p), out: [...new Set(out)] };
}

const b = await chromium.launch(); const bad = []; let opened = 0;
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);

// self-check: a menu whose rows are squeezed (the User menu before the fix) and one that is fine, on a blank page
{ const sc = await b.newContext(); jobContext(sc); const p = await sc.newPage(); await p.setContent(`<style>.m{position:absolute;top:0;left:0;display:flex;flex-direction:column;width:200px;max-height:90px;overflow-y:auto}.m button{min-height:30px;font:14px/18px sans-serif;text-align:left}.ok{top:200px;max-height:none}.e{display:block;width:80px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}.c{display:block;width:80px;height:18px;overflow:hidden}</style>
  <button id="t1" aria-controls="m1">x</button><div class="m" id="m1" role="menu"><button role="menuitem">Alice<br>team payments<br>changes</button><button role="menuitem">Sam<br>team payments<br>approves</button><button role="menuitem">Lena<br>billing<br>restores</button></div>
  <button id="t2" aria-controls="m2">y</button><div class="m ok" id="m2" role="menu"><button role="menuitem"><span class="e">a very long line that ends in an ellipsis</span></button><button role="menuitem"><span class="c">a line that wraps and is cut by its box</span></button></div>`);
  const r1 = await p.locator('#t1').evaluate(inspect), r2 = await p.locator('#t2').evaluate(inspect);
  if (!r1?.out.some((x) => x.startsWith('overlap:')) || !r1.out.some((x) => x.startsWith('row:'))) throw new Error('popover-layout self-check: a squeezed menu passes ' + JSON.stringify(r1));
  if (!r2?.out.some((x) => x.startsWith('clipped:')) || r2.out.some((x) => /ellipsis/.test(x))) throw new Error('popover-layout self-check: the clip rules misread ' + JSON.stringify(r2));
  await sc.close(); }

async function worker(W, THEME, list) {
  const ctx = await b.newContext({ viewport: { width: W, height: W < 700 ? 844 : 720 }, reducedMotion: 'reduce' }); await memServe(ctx);
  const p = await ctx.newPage(); p.setDefaultTimeout(3000); const SEEN = new Set(); let booted = false;
  // one document per width and theme: a route after the first is opened by its hash through a route that draws nothing (the
  // path-graph's soft reset), so no route boots the engine again; opening a popover writes nothing. A load that fails boots
  // a fresh document (popover-layout-0 ran 50 minutes when every route and every reopened route booted its own)
  const hop = async (r) => { await p.evaluate(async (h) => { location.hash = '#/__path-graph-reset'; await new Promise((res) => setTimeout(res, 60)); location.hash = h; }, r.slice(r.indexOf('#'))); };
  for (const r of list) {
    const load = async () => { for (let i = 0; i < 4; i++) { try { if (booted && i === 0 && r.includes('#')) await hop(r); else { await p.goto(`${BASE}&theme=${THEME}&n=${Math.random()}${r}`, { timeout: 20000 }); booted = true; } await ENV.booted(p, 60000); await p.waitForFunction(() => !document.querySelector('[aria-busy="true"]'), null, { timeout: 15000, polling: 100 }).catch(() => {}); await p.waitForTimeout(400); return true; } catch (e) { if (!isReset(e)) { bad.push(`${r}@${W}/${THEME} load: ${e.message.slice(0, 100)}`); return false; } await p.waitForTimeout(400); } } return false; };
    if (!(await load())) continue;
    const area = (r.split('#/')[1] || '').split(/[/?]/)[0];
    const keys = await p.locator(SEL).evaluateAll(KEYS); let dirty = false;
    for (const k of keys) {
      const key = (k.startsWith('top|') ? '' : area) + '|' + k; if (SEEN.has(key)) continue; SEEN.add(key);
      if (dirty && !(await load())) break; dirty = false;
      const j = (await p.locator(SEL).evaluateAll(KEYS)).indexOf(k); if (j < 0) continue;
      const t = p.locator(SEL).filter({ visible: true }).nth(j); const h0 = await p.evaluate(() => location.hash);
      // a trigger in the phone's drawer needs the drawer open: not visible here, so it is reached at the desktop widths
      try { await t.scrollIntoViewIfNeeded(); await t.click({ timeout: 2000 }); } catch { continue; }
      await p.waitForTimeout(250);
      if ((await p.evaluate(() => location.hash)) !== h0) { dirty = true; continue; } // a link, not a popover
      const res = await t.evaluate(inspect).catch(() => null);
      if (res) { opened++; for (const x of res.out.slice(0, 4)) bad.push(`${r}@${W}/${THEME} [open: ${k.split('|')[2]}] ${res.name} ${x}`); }
      await p.keyboard.press('Escape'); await p.waitForTimeout(100);
      dirty = await t.evaluate((x) => x.getAttribute('aria-expanded') === 'true' || (x.tagName === 'SUMMARY' && x.parentElement.open)).catch(() => true) || (await p.evaluate(() => location.hash)) !== h0;
    }
  }
  await ctx.close();
}
const P = +process.env.P || 6; const jobs = [];
for (const W of WS) for (const T of THEMES) jobs.push([W, T]);
// P contexts at a time: each width x theme pair splits its routes between ceil(P / pairs) contexts
const per = Math.max(1, Math.ceil(P / jobs.length)); const tasks = [];
for (const [W, T] of jobs) for (let k = 0; k < per; k++) tasks.push(() => worker(W, T, routes.filter((_, i) => i % per === k)));
const run = async () => { while (tasks.length) await tasks.shift()(); };
await Promise.all(Array.from({ length: Math.min(P, tasks.length) }, run));
await b.close();
const uniq = [...new Set(bad)]; console.log(uniq.join('\n'));
console.log(`popover-layout: ${uniq.length ? 'FAILS ' + uniq.length : 'ALL PASS'} (${opened} popovers opened on ${routes.length} routes at ${WS.join('/')} in ${THEMES.join('/')})`);
process.exit(uniq.length ? 1 : 0);
