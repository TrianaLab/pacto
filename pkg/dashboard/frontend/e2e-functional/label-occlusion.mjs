// label-occlusion (visual direction A, maintainer feedback 7 point 4 and 9, 2026-12-17): on every route with a drawing
// (Home fleet drawing and its full screen: a canvas; service scene, offering models, builder scene: an svg; any visible
// top-level svg or canvas of at least 200x120, found at 1440 and then checked at 1280 and 390 too), every visible label of
// the drawing is fully paintable: over a grid of points in its box, elementsFromPoint (with pointer events on everywhere,
// so hit order is paint order) finds nothing painted above it. A label is svg text, text in an absolutely placed box over
// the drawing (signposts, plates), or a canvas fillText of the drawing's last frame (recorded by REC below; the canvas
// renderer places its own labels after every shape, so inside a canvas only the HTML above it can cover one).
// The first part checks itself first: a painted box laid over a label of the service scene and of the Home canvas must fail.
// Two class checks run on every svg drawing at 1280 and 1440 too (maintainer 2026-12-21, one rule for every drawing of
// environments, clusters and services): a label plate (a model's name plate, a signpost, a pill, a conduit's label) never
// covers drawn geometry under it (another model, a step's side face, the track: elementsFromPoint below the plate), and
// every drawn object (model, area, signpost: IsoStage's data-entity) maps to exactly one model entity: none without one,
// no entity drawn as two models and no area named twice (a cluster's areas on several steps are one entity, each
// (cluster, environment) area named on its own signpost). A canvas drawing (the Home fleet map) places its own labels
// clear of its dots (src/lib/fleetMap/render.ts) and is checked by the first part only. Their self-check: a copy of a
// signpost laid over a model of the Stage scene must fail both.
import { browser, pool, routes, finish, shardOf } from './paths-lib.mjs';

// REC: every canvas keeps the boxes (css px, relative to the canvas) of the text its last frame drew; a fillRect over the
// whole canvas starts a frame. window.__canvasLabels(canvas) reads them.
const REC = () => { const P = CanvasRenderingContext2D.prototype; const fr = P.fillRect, ft = P.fillText; const L = new WeakMap();
  window.__canvasLabels = (c) => L.get(c) || [];
  P.fillRect = function (x, y, w, h) { const c = this.canvas, m = this.getTransform(); if (x <= 0 && y <= 0 && (x + w) * m.a >= c.width - 1 && (y + h) * m.d >= c.height - 1) L.set(c, []); return fr.apply(this, arguments); };
  P.fillText = function (t, x, y) { const r = ft.apply(this, arguments);
    try { const c = this.canvas, m = this.getTransform(), mt = this.measureText(t), k = c.width / (c.clientWidth || c.width);
      const pt = (px, py) => [(m.a * px + m.c * py + m.e) / k, (m.b * px + m.d * py + m.f) / k];
      const [a, b] = [pt(x - mt.actualBoundingBoxLeft, y - mt.actualBoundingBoxAscent), pt(x + mt.actualBoundingBoxRight, y + mt.actualBoundingBoxDescent)];
      if (!L.has(c)) L.set(c, []); L.get(c).push({ text: String(t), l: Math.min(a[0], b[0]), t: Math.min(a[1], b[1]), r: Math.max(a[0], b[0]), b: Math.max(a[1], b[1]) }); } catch { /* a detached canvas */ }
    return r; }; };

const check = (deep = false) => {
  const vis = (e) => e.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
  const roots = [...document.querySelectorAll('svg, canvas')].filter((s) => { if (s.parentElement?.closest('svg') || !vis(s)) return false; const r = s.getBoundingClientRect(); return r.width >= 200 && r.height >= 120; });
  if (!roots.length) return null;
  const desc = (el) => (el.tagName || '').toLowerCase() + (el.id ? '#' + el.id : '') + ((el.getAttribute('class') || '').trim() ? '.' + el.getAttribute('class').trim().split(/\s+/).slice(0, 2).join('.') : '');
  const fixedOf = (el) => { for (let a = el; a && a !== document.body; a = a.parentElement) { const p = getComputedStyle(a).position; if (p === 'fixed' || p === 'sticky') return a; } return null; };
  const SHAPE = /^(path|rect|circle|ellipse|polygon|polyline|line|use|image|text|tspan|textPath|foreignObject)$/;
  const inText = (e, x, y) => [...e.childNodes].some((n) => { if (n.nodeType !== 3 || !n.data.trim()) return false; const rg = document.createRange(); rg.selectNodeContents(n); return [...rg.getClientRects()].some((r) => x >= r.left && x <= r.right && y >= r.top && y <= r.bottom); });
  // what e paints at (x, y): an svg shape's fill or stroke, an html box's background, border-box shadow or replaced content,
  // or its own text where that text is (a transparent box of text paints only its glyphs)
  const paints = (e, x, y) => { const s = getComputedStyle(e); if (+s.opacity === 0 || s.visibility !== 'visible') return false;
    if (e instanceof SVGElement) return SHAPE.test(e.localName) && ((s.fill !== 'none' && +s.fillOpacity > 0) || (s.stroke !== 'none' && parseFloat(s.strokeWidth) > 0 && +s.strokeOpacity > 0));
    if (/^(img|canvas|video|input|select|textarea|button)$/.test(e.localName) || !/^(rgba\(0, 0, 0, 0\)|transparent)$/.test(s.backgroundColor) || s.boxShadow !== 'none' || s.backgroundImage !== 'none') return true;
    return inText(e, x, y); };
  const st = document.createElement('style'); st.textContent = '* { pointer-events: auto !important; }'; document.head.append(st);
  const out = []; const done = new Set();
  // probe(name, under, box, lay): over 5x3 points of box (scrolled into the window first), the first element above under
  // (the label, or the canvas it is drawn on) that paints there. lay is the label's fixed or sticky layer (null in the flow):
  // a box of another such layer (the top bar, a toast, a sticky column) covers it only at some scroll, so it is passed
  // over; a box in the flow is never passed over, also when the drawing itself is sticky (Home's map, a service's scene)
  const probe = (name, under, box, lay) => { let r = box(); if (r.width < 2 || r.height < 2) return;
    if (r.top < 0 || r.bottom > innerHeight) { window.scrollBy(0, r.top - innerHeight / 2); r = box(); }
    const x0 = Math.max(r.left, 0), x1 = Math.min(r.right, innerWidth), y0 = Math.max(r.top, 0), y1 = Math.min(r.bottom, innerHeight); if (x1 - x0 < 2 || y1 - y0 < 2) return;
    const hits = new Map(); let n = 0;
    // a plate's own lines (a name wrapped onto a second line, its version beside it) are the label, never what covers it
    const own = under instanceof SVGElement && under.localName !== 'svg' ? under.closest('.pl, .lb, .iso-sign') || under.parentElement : null;
    for (let i = 0; i < 5; i++) for (let j = 0; j < 3; j++) { const x = x0 + (x1 - x0) * (0.1 + 0.2 * i), y = y0 + (y1 - y0) * (0.25 + 0.25 * j);
      const stack = document.elementsFromPoint(x, y); const k = stack.findIndex((e) => e === under || under.contains(e)); if (k < 0) continue; n++;
      for (const e of stack.slice(0, k)) { if (e.contains(under) || (own && own.contains(e)) || ((lyr) => lyr && lyr !== lay)(fixedOf(e)) || !paints(e, x, y)) continue; hits.set(e, (hits.get(e) || 0) + 1); break; } }
    for (const [e, c] of hits) out.push(`label "${name}" is covered by ${desc(e)} at ${c} of ${n} points`); };
  for (const root of roots) { const host = root.closest('figure') || root.parentElement;
    if (root.localName === 'canvas') { const lay = fixedOf(root);
      for (const l of (window.__canvasLabels?.(root) || []).filter((l) => /[\p{L}\p{N}].*[\p{L}\p{N}]/u.test(l.text)).slice(0, 300)) { const key = l.text + l.l + l.t; if (done.has(key)) continue; done.add(key);
        probe(`${l.text.slice(0, 40)}" (${desc(root)} text`, root, () => { const c = root.getBoundingClientRect(); const left = c.left + Math.max(l.l, 0), top = c.top + Math.max(l.t, 0); return new DOMRect(left, top, Math.min(c.left + l.r, c.right) - left, Math.min(c.top + l.b, c.bottom) - top); }, lay); }
      continue; }
    const L = [...root.querySelectorAll('text')].filter((t) => !t.parentElement.closest('text'));
    for (const e of host.querySelectorAll('*')) { if (e instanceof SVGElement || ![...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim())) continue; for (let a = e; a && a !== host; a = a.parentElement) if (getComputedStyle(a).position === 'absolute') { L.push(e); break; } }
    for (const lb of L.slice(0, 300)) { if (done.has(lb) || !(lb.textContent || '').trim() || !vis(lb)) continue; done.add(lb);
      probe(`${lb.textContent.trim().replace(/\s+/g, ' ').slice(0, 40)}" (${desc(lb)}`, lb, () => lb.getBoundingClientRect(), fixedOf(lb)); } }
  // label covers geometry (svg plates only): over 5x3 points of the plate, the first element under the plate that paints there
  // and is a drawn object other than what the plate names
  const GEO = '.iso-n use, .iso-p:not(.district) polygon.ql, .iso-p:not(.district) polygon.qr, .iso-e.track path.ch, .iso-e.track path.flw';
  const own = (lb) => lb.closest('.iso-sign, .pl, .lb, .iso-flag') || lb.parentElement;
  const gdone = new Set();
  if (deep) for (const root of roots.filter((r) => r.localName === 'svg' && r.classList.contains('iso-svg'))) {
    for (const lb of [...root.querySelectorAll('text')].slice(0, 300)) { const grp = own(lb); const plate = grp?.querySelector(':scope > rect, :scope > g > rect'); if (!plate || !vis(lb) || !vis(plate) || gdone.has(grp)) continue; gdone.add(grp);
      const owner = grp.closest('.iso-n'); let r = plate.getBoundingClientRect(); if (r.width < 4 || r.height < 4) continue;
      if (r.top < 0 || r.bottom > innerHeight) { window.scrollBy(0, r.top - innerHeight / 2); r = plate.getBoundingClientRect(); }
      const hits = new Map(); let n = 0;
      for (let i = 0; i < 5; i++) for (let j = 0; j < 3; j++) { const x = r.left + r.width * (0.1 + 0.2 * i), y = r.top + r.height * (0.25 + 0.25 * j); if (x < 0 || y < 0 || x > innerWidth || y > innerHeight) continue;
        const stack = document.elementsFromPoint(x, y); const k = stack.findIndex((e) => grp.contains(e)); if (k < 0) continue; n++;
        for (const e of stack.slice(k + 1)) { if (grp.contains(e) || (owner && owner.contains(e)) || !e.matches?.(GEO)) continue; if (e.localName !== 'use' && !paints(e, x, y)) continue; const g = e.closest('[data-entity]'); const key = g ? `${desc(g)} (${g.getAttribute('data-entity')})` : desc(e); hits.set(key, (hits.get(key) || 0) + 1); break; } }
      for (const [d, c] of hits) out.push(`label "${(grp.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}" covers ${d} under it at ${c} of ${n} points`); }
    // one drawn object per model entity
    const objs = [...root.querySelectorAll('g.iso-n, g.iso-p, g.iso-sign')];
    for (const o of objs) if (!o.getAttribute('data-entity')) out.push(`drawn object ${desc(o)} "${(o.getAttribute('aria-label') || o.textContent || '').trim().slice(0, 40)}" maps to no model entity`);
    // a name counts per area: a cluster's areas on several steps share its entity, and each (cluster, environment) area is
    // named on its own signpost (data-area); two names for one area still fail
    const count = (sel, area = false) => { const m = new Map(); for (const o of root.querySelectorAll(sel)) { const g = o.closest('[data-entity]'), e = g?.getAttribute('data-entity'), a = area && g.getAttribute('data-area'), k = e && (a ? `${e} (area ${a})` : e); if (k) m.set(k, [...(m.get(k) || []), (o.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 30)]); } return m; };
    for (const [k, v] of count('g.iso-n > use')) if (v.length > 1) out.push(`entity ${k} is drawn as ${v.length} models`);
    for (const [k, v] of count('g.iso-n > .pl, g.iso-sign', true)) if (v.length > 1) out.push(`entity ${k} is named ${v.length} times: ${v.map((t) => `"${t}"`).join(', ')}`);
  }
  // R5-24 (RC39), the overlay rule for controls: every visible control of a page header and of a drawing's own tools (the
  // builder's Done and Code, a page's actions, Full screen and its exit) lies inside the window, never cut at its edge by a
  // long name or pushed below the fold of a full-screen drawing
  for (const c of document.querySelectorAll('.cb-head :is(button, a.btn), .ph-actions :is(button, a.btn), #map-fs, .iso-ui :is(button, a.btn)')) { if (!vis(c)) continue;
    const r = c.getBoundingClientRect(); if (r.width < 2) continue;
    if (r.left < -1 || r.right > innerWidth + 1 || (c.id === 'map-fs' && document.body.classList.contains('fs') && (r.top < 0 || r.bottom > innerHeight + 1))) out.push(`control "${(c.textContent || c.getAttribute('aria-label') || '').trim().slice(0, 40)}" (${desc(c)}) is outside the window`); }
  st.remove(); window.scrollTo(0, 0); return out;
};
// coverGeo(): a copy of the first signpost laid over a model other than its own (the self-check of the two class checks)
const coverGeo = () => { const svg = document.querySelector('svg.iso-svg'); const sign = svg.querySelector('g.iso-sign'); const m = [...svg.querySelectorAll('g.iso-n > use')].find((u) => u.getBoundingClientRect().width > 8);
  const c = sign.cloneNode(true); svg.querySelector('.vp').append(c); const inner = c.querySelector(':scope > g'); const b = m.getBoundingClientRect(); const M = svg.querySelector('.vp').getScreenCTM().inverse();
  const p = new DOMPoint(b.left + b.width / 2, b.top + b.height / 2).matrixTransform(M); inner.setAttribute('transform', `translate(${p.x - 20},${p.y - 10})`); };

// twoLine(): a plate's name wrapped onto a second line drawn over the first (the self-check of a plate's own lines): a
// visible name in a drawing gets a sibling line laid on it; returns the name, which must not come back as covered
const twoLine = () => { const st = document.createElement('style'); st.textContent = '* { pointer-events: auto !important; }'; document.head.append(st); const hit = (t) => { window.scrollBy({ top: t.getBoundingClientRect().top - innerHeight / 2, behavior: 'instant' }); const r = t.getBoundingClientRect(); return r.width > 10 && document.elementsFromPoint(r.left + r.width / 2, r.top + r.height / 2).some((e) => e === t || t.contains(e)); };
  const t = [...document.querySelectorAll('svg text')].find((x) => !x.parentElement.closest('text') && x.parentElement.localName !== 'svg' && /\p{L}{3}/u.test(x.textContent || '') && hit(x)); if (!t) return '';
  const t2 = t.cloneNode(true); const ts = [...t2.querySelectorAll('tspan')]; if (ts.length) for (const n of ts) n.textContent = '2.0.0 2.0.0'; else t2.textContent = '2.0.0 2.0.0'; t.after(t2); return (t.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 20); };
// cover(): lay a painted box over the first label of the first drawing that has one (the self-check)
const cover = () => { const root = [...document.querySelectorAll('svg, canvas')].find((s) => !s.parentElement.closest('svg') && s.getBoundingClientRect().width >= 200);
  let r; if (root.localName === 'canvas') { const l = window.__canvasLabels(root).find((x) => /\p{L}\p{L}/u.test(x.text) && x.l > 0 && x.t > 0 && x.r < root.clientWidth && x.b < root.clientHeight); const c = root.getBoundingClientRect(); r = new DOMRect(c.left + l.l, c.top + l.t, l.r - l.l, l.b - l.t); }
  else { const t = [...root.querySelectorAll('text')].find((x) => x.getBoundingClientRect().width > 10); t.scrollIntoView({ block: 'center' }); r = t.getBoundingClientRect(); }
  const d = document.createElement('div'); Object.assign(d.style, { position: 'absolute', left: r.left + scrollX + 'px', top: r.top + scrollY + 'px', width: r.width + 'px', height: r.height + 'px', background: 'red', zIndex: 5 }); document.body.append(d); };

const [SH, SN] = shardOf(); const R = routes().filter((_, i) => i % SN === SH);
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 4)); const out = new Map(); const errs = []; let drawn = 0;
const page = async (w, h) => { const p = await B.page({ w, h }); await p.context().addInitScript(REC); return p; };
if (SH === 0) for (const h of ['#/services/payments-reconciler', '#/']) { const p = await page(1440, 900);
  try { await p.open(h); await p.evaluate(cover); const f = await p.evaluate(check); if (!f?.length) errs.push(`self-check: a box laid over a label of ${h} is not found`); } catch (e) { errs.push(`self-check ${h}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); }
if (SH === 0) { const h = '#/services/payments-reconciler/contract', p = await page(1280, 800);
  try { await p.open(h); const name = await p.evaluate(twoLine); const f = await p.evaluate(check, true) || [];
    if (!name) errs.push(`self-check: no plate with a name on ${h}`); else if (f.some((m) => m.includes(`label "${name}`) && / is covered by (text|tspan)/.test(m))) errs.push(`self-check: a plate's own second line on ${h} counts as covering it`); } catch (e) { errs.push(`self-check ${h}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); }
if (SH === 0) { const h = '#/stages/payouts-service/test', p = await page(1440, 900);
  try { await p.open(h); await p.evaluate(coverGeo); const f = await p.evaluate(check, true) || [];
    if (!f.some((m) => / covers .* under it /.test(m))) errs.push(`self-check: a signpost laid over a model of ${h} is not found covering it`);
    if (!f.some((m) => / is named 2 times/.test(m))) errs.push(`self-check: a second signpost of one entity on ${h} is not found`); } catch (e) { errs.push(`self-check ${h}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); }
const run = (r, w, h) => slot(async () => { const p = await page(w, h); let found = false;
  try { await p.open(r.hash); const f = await p.evaluate(check, w >= 1280); found = f !== null;
    for (const m of f || []) { const k = `${r.id} ${m.replace(/ at \d+ of \d+ points$/, '')}`; if (out.has(k)) out.get(k).w.push(w); else out.set(k, { line: `${r.id} ${r.hash}: ${m}`, w: [w] }); }
    for (const e of p.errs) errs.push(`${r.id}: page error ${e}`);
  } catch (e) { errs.push(`${r.id} @${w}: crashed ${e.message.split('\n')[0]}`); } await p.close2(); return found; });
await Promise.all(R.map(async (r) => { if (await run(r, 1440, 900)) { drawn++; await Promise.all([run(r, 1280, 800), run(r, 390, 844)]); } }));
await B.close();
for (const e of new Set(errs)) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('label-occlusion', [...out.values()].map((x) => `${x.line} (at ${x.w.sort((a, b) => a - b).join(', ')})`).sort(), `${R.length} routes, ${drawn} with a drawing, at 1280, 1440 and 390 (label over geometry and one object per entity at 1280 and 1440)`, SH);
