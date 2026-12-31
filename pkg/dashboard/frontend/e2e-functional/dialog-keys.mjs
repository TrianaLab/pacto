import * as ENV from './env.mjs';
// dialog-keys: keyboard traps. Every script-opened dialog/drawer/panel (OVERLAYS in vqa-routes) keeps Tab inside itself,
// cycles through more than one element, closes on Escape and hands focus back (never to <body>); every zoomed metro map
// lets Tab walk out of it (no trap in the zoom).
const { memServe } = await import('./serve-mem.mjs'); // the page from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { OVERLAYS } = await import('./vqa-routes.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const ZOOMS = (process.env.ZOOMS || '#/build?focus=env:staging #/build?focus=ladder:regulated #/build?focus=env:staging/offering:public-web #/build/path/sources?focus=src:argocd #/audit?focus=ev:e3 #/delivery?focus=env:staging').split(' ');
const b = await chromium.launch(); const bad = []; let n = 0;
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx); await ctx.addInitScript((await import('fs')).readFileSync(ENV.DET, 'utf8')); const p = await ctx.newPage(); p.setDefaultTimeout(4000); const perr = new Set(); p.on('pageerror', (e) => perr.add(e.message.slice(0, 120)));
const load = async (r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { timeout: 20000 }); await p.evaluate(() => window.__settle(150, 2000)); return true; } catch (e) { if (!isReset(e)) { bad.push(`${r}: load ${e.message.slice(0, 90)}`); return false; } await p.waitForTimeout(400); } } return false; };
const DLG = '[role=dialog], .dlg, .drawer';
const cur = () => p.evaluate((DLG) => { const d = [...document.querySelectorAll(DLG)].filter((x) => x.checkVisibility()).pop(); const a = document.activeElement; if (a && !a.__k) a.__k = Math.random(); return { open: !!d, inside: !!d && (d.contains(a) || a === document.body), k: a?.__k, body: !a || a === document.body, tag: a ? `${a.tagName.toLowerCase()}.${String(a.className).split(' ')[0]}` : '' }; }, DLG);
// a route the port has not reached yet (its not-yet state, RenderView.svelte) has none of its area's overlays or zooms:
// skipped and counted, never passed; the frame's own overlays (palette, keys, agents, connect, toast) still run there
const FRAME = /^(palette|keys|agents|connect|undo-toast)/; let pend = 0;
const pending = () => p.evaluate(() => !!document.querySelector('[data-port="pending"]'));
for (const [r, name, js] of OVERLAYS) { if (!(await load(r))) continue; if (!FRAME.test(name) && (await pending())) { pend++; continue; }
  // the trigger: whatever had focus before the script opened it (a real button when one exists)
  await p.evaluate(() => { const t = [...document.querySelectorAll('#app button, .view.on button')].find((x) => x.checkVisibility() && !x.disabled); t?.focus(); window.__trig = document.activeElement; });
  try { await p.evaluate(js); } catch (e) { bad.push(`${r} [${name}]: could not open (${e.message.slice(0, 60)})`); continue; } await p.waitForTimeout(400);
  const c0 = await cur(); if (!c0.open) continue; n++; // a toast or in-page panel: not a dialog
  const ks = new Set(); let out = 0, outEl = ''; for (let i = 0; i < 16; i++) { await p.keyboard.press('Tab'); const c = await cur(); if (!c.open) break; if (!c.inside) { out++; outEl ||= c.tag; } ks.add(c.k); }
  if (out) bad.push(`${r} [${name}]: Tab leaves the open dialog (${out}/16, e.g. to ${outEl})`);
  const nf = await p.evaluate((DLG) => [...document.querySelectorAll(DLG)].filter((x) => x.checkVisibility()).pop()?.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])').length || 0, DLG).catch(() => 0);
  if (ks.size < 2 && nf > 1) bad.push(`${r} [${name}]: Tab is stuck on one element (the dialog has ${nf} focusable)`);
  await p.keyboard.press('Escape'); await p.waitForTimeout(300); const c1 = await cur();
  if (c1.open) bad.push(`${r} [${name}]: Escape does not close it`); else if (c1.body) bad.push(`${r} [${name}]: focus falls to <body> after Escape (hand it back to the trigger)`);
  if (perr.size) { bad.push(`${r} [${name}]: pageerror ${[...perr].join(' | ')}`); perr.clear(); } }
// the real build zooms an audit event by its digest: the first event's Referrers link names it
if (ENV.REAL && ZOOMS.includes('#/audit?focus=ev:e3') && (await load('#/audit'))) { const h = await p.getAttribute('#app .aud-z', 'href').catch(() => null); if (h) ZOOMS[ZOOMS.indexOf('#/audit?focus=ev:e3')] = h; }
for (const r of ZOOMS) { if (!(await load(r))) continue; if (await pending()) { pend++; continue; } n++;
  const res = await p.evaluate(() => !!document.querySelector('.mt-wrap.zoomed'));
  if (!res) { bad.push(`${r}: route no longer opens a zoomed map (update ZOOMS)`); continue; }
  // focus inside the zoomed map, waiting out a late re-render (the zoom can redraw after the page settles)
  let inside = false; for (let k = 0; k < 6 && !inside; k++) { inside = await p.evaluate(() => { const z = document.querySelector('.mt-wrap.zoomed'); const f = [...(z?.querySelectorAll('button, [href], [tabindex]:not([tabindex="-1"])') ?? [])].find((x) => x.checkVisibility({ visibilityProperty: true })); f?.focus(); return !!z && z.contains(document.activeElement); }); if (!inside) await p.waitForTimeout(300); else { await p.waitForTimeout(200); inside = await p.evaluate(() => !!document.querySelector('.mt-wrap.zoomed')?.contains(document.activeElement)); } }
  if (!inside) { bad.push(`${r}: could not put focus inside the zoomed map`); continue; }
  let left = false; const ks = new Set(); for (let i = 0; i < 80 && !left; i++) { await p.keyboard.press('Tab'); const s = await p.evaluate(() => { const a = document.activeElement; if (a && !a.__k) a.__k = Math.random(); return [!a.closest('.mt-wrap.zoomed'), a.__k]; }); left = s[0]; ks.add(s[1]); }
  if (!left) bad.push(`${r}: keyboard trap in the zoomed map (80 Tabs never leave it, ${ks.size} distinct stops)`);
  if (perr.size) { bad.push(`${r}: pageerror ${[...perr].join(' | ')}`); perr.clear(); } }
await b.close(); console.log(bad.join('\n')); console.log(`dialog-keys: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'} (${n} dialogs and zoomed maps${pend ? `, ${pend} on routes not ported yet skipped` : ''})`); process.exit(bad.length ? 1 : 0);
