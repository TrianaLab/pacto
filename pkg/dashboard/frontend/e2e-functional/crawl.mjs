// Control-effect crawler (#600 M12b). For every parity-map.yaml route, at 1440x900 and 390x844, it enumerates every
// interactive control (button, link, input, select, chip, slider, toggle, tab, map canvas, the controls of the drawers and
// dialogs a click opens) and exercises each one on a freshly loaded route:
//   click controls     must do something observable: navigation, a DOM change, an API request, focus or scroll moving, a
//                      download or a popup (the dead-button rules of e2e-mockup/dead-button.mjs)
//   text fields        must take an edited value; cleared and given a prefix, they must suggest when the mockup suggests
//   selects, toggles,  must change their value
//   sliders
//   in-page links      must point at a route that draws (each distinct target is opened once)
// The mockup's behaviour for the same control is the expectation: MODE=record crawls the approved mockup (MOCK_BASE, its
// `mock:` hashes) into mock-controls.json, which is committed because the mockup itself is not in the repository. A field
// the mockup edits or that suggests there must edit and suggest on the real build too.
//
// Usage (from pkg/dashboard/frontend):
//   BASE=http://127.0.0.1:8026/next.html?live=0 node e2e-functional/crawl.mjs           check the real build
//   MODE=record MOCK_BASE=http://127.0.0.1:8011/452-post-C-dashboard.html?live=0 node e2e-functional/crawl.mjs
//   SHARD=0/4 P=4 ONLY="offerings offering-create" W=1440 ...                             a slice
//   BASE_URL + PACTO_TOKEN (the live kind dashboard) are read as BASE and a bearer token
// Output: OUT (default e2e-functional/.out/crawl-<shard>.json) and one line per failure:
//   FAIL <route> <vp> <selector> "<label>": expected <x>, got <y>
// A failure listed in known-defects.yaml prints as XFAIL <defect> and does not fail the run; a listed failure that no
// longer happens prints FIXED <defect> (delete its entry). Exit 1 on any other failure.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import yaml from 'js-yaml';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = await import(path.join(HERE, '..', 'node_modules', 'playwright', 'index.mjs'));
const MODE = process.env.MODE || 'check';
const RECORD = MODE === 'record';
const BASE = RECORD ? (process.env.MOCK_BASE || 'http://127.0.0.1:8011/452-post-C-dashboard.html?live=0') : (process.env.BASE_URL || process.env.BASE || 'http://127.0.0.1:8026/next.html?live=0');
const TOKEN = process.env.PACTO_TOKEN || '';
const MAP = yaml.load(fs.readFileSync(path.join(HERE, '..', 'e2e-mockup', 'parity-map.yaml'), 'utf8'));
const MOCKF = path.join(HERE, 'mock-controls.json');
const KNOWN = yaml.load(fs.readFileSync(path.join(HERE, 'known-defects.yaml'), 'utf8'))?.crawler || [];
const VPS = (process.env.W || '1440,390').split(',').map((w) => (w === '390' ? { w: 390, h: 844 } : { w: +w, h: 900 }));
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const ONLY = process.env.ONLY ? process.env.ONLY.split(/\s+/) : null;
const P = +process.env.P || 4;
const OUT = process.env.OUT || path.join(HERE, '.out', `crawl-${RECORD ? 'mock' : 'real'}-${SH}of${SN}.json`);
fs.mkdirSync(path.dirname(OUT), { recursive: true });
const routes = MAP.routes.filter((r) => !ONLY || ONLY.includes(r.id)).filter((_, i) => i % SN === SH).map((r) => ({ id: r.id, hash: RECORD ? r.mock : r.dashboard }));

// ---- in-page helpers (serialised into the page) ----
const PAGE_LIB = () => {
  const SEL = 'button, a[href], input:not([type=hidden]), select, textarea, summary, canvas, [contenteditable=true], [role=button], [role=link], [role=tab], [role=switch], [role=checkbox], [role=radio], [role=slider], [role=combobox], [role=menuitem], [tabindex="0"]';
  const vis = (x) => x.checkVisibility?.({ visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const label = (x) => (x.getAttribute('aria-label') || (x.labels && x.labels[0] && x.labels[0].textContent) || x.getAttribute('placeholder') || x.getAttribute('title') || x.textContent || x.getAttribute('name') || x.value || '').trim().replace(/\s+/g, ' ').slice(0, 60);
  const kind = (x) => {
    const r = x.getAttribute('role'), t = x.tagName.toLowerCase(), ty = (x.getAttribute('type') || '').toLowerCase();
    if (t === 'canvas') return 'canvas';
    if (t === 'select') return 'select';
    if (t === 'textarea' || x.isContentEditable) return 'text';
    if (t === 'input') { if (/^(checkbox|radio)$/.test(ty)) return 'toggle'; if (ty === 'range') return 'slider'; if (/^(button|submit|reset|image|file|color)$/.test(ty)) return 'button'; return 'text'; }
    if (r === 'combobox') return 'select'; // the themed select (kit/post.ts enhanceSelects)
    if (r === 'slider') return 'slider';
    if (/^(switch|checkbox|radio)$/.test(r || '')) return 'toggle';
    if (r === 'tab') return 'tab';
    if (t === 'a' && x.getAttribute('href') && !x.hasAttribute('data-act') && !x.hasAttribute('download')) { const h = x.getAttribute('href'); if (h !== '#' && !/^javascript:/.test(h)) return 'link'; }
    return 'button';
  };
  // an identifying CSS selector: id, name, data-*, else a short nth-of-type path below #app
  const css = (x) => {
    if (x.id && !/^(dd|svelte-)\d/.test(x.id)) return '#' + CSS.escape(x.id);
    const n = x.getAttribute('name'); if (n) return `${x.tagName.toLowerCase()}[name="${n}"]`;
    const parts = []; let e = x;
    while (e && e !== document.body && parts.length < 5) { let s = e.tagName.toLowerCase(); if (e.id && !/^(dd|svelte-)\d/.test(e.id)) { parts.unshift('#' + CSS.escape(e.id)); break; } const cl = [...e.classList].filter((c) => !/^svelte-/.test(c)).slice(0, 2); if (cl.length) s += '.' + cl.map((c) => CSS.escape(c)).join('.'); const sib = e.parentElement ? [...e.parentElement.children].filter((c) => c.tagName === e.tagName) : []; if (sib.length > 1) s += `:nth-of-type(${sib.indexOf(e) + 1})`; parts.unshift(s); e = e.parentElement; }
    return parts.join(' > ');
  };
  // the entity names on the page (path segments of its links) become * in a label, so "Details of postgresql" on the
  // mockup and "Details of messaging" on the demo are the same control; digits go too (counts, dates). Only the links of
  // the visible view and its overlays count: the mockup keeps every other view in the DOM, the build does not
  const names = () => { const s = new Set(); for (const a of scope().flatMap((r) => [...r.querySelectorAll('a[href^="#/"]')])) for (const seg of a.getAttribute('href').slice(2).split(/[/?&=]/)) if (seg.length > 2 && !/^(services|offerings|golden-paths|owners|people|clusters|domains|externals|targets|stages|delivery|sources|audit|settings|build|metrics|feed|changes|repositories|vulnerabilities|contract|create|step|tab|v)$/.test(seg)) s.add(decodeURIComponent(seg)); return [...s].sort((a, b) => b.length - a.length); };
  const norm = (l, N) => { let o = l; for (const n of N) if (o.includes(n)) o = o.replace(new RegExp('(?<![\\w-])' + n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?![\\w-])', 'g'), '*'); return o.replace(/\d[\d.,:%]*/g, '#').replace(/\b[a-z0-9]+(?:[-.@/][a-z0-9]+)+\b/gi, '*').slice(0, 48); };
  const scope = () => [document.querySelector('main .view.on') || document.querySelector('#app'), ...document.querySelectorAll('[role=dialog]:not([hidden]), dialog[open], .drawer.on, .drw.on, #dlg-root > *')].filter(Boolean);
  window.__ctl = {
    list(only) {
      const N = names(); const seen = new Map(); const out = [];
      for (const root of scope()) for (const x of root.querySelectorAll(SEL)) {
        if (!vis(x) || x.closest('.dd-native') || x.classList.contains('dd-native')) continue;
        if (only && !only.some((r) => r.contains(x))) continue;
        const k = kind(x), l = label(x); const key = k + ':' + (x.getAttribute('name') && k !== 'button' && k !== 'link' ? x.getAttribute('name').replace(/\..*$/, '.*') : norm(l, N));
        const dis = x.disabled || x.getAttribute('aria-disabled') === 'true' || !!x.closest('fieldset:disabled');
        const i = seen.get(key) || 0; seen.set(key, i + 1);
        out.push({ key, nth: i, kind: k, label: l, sel: css(x), dis, cur: x.getAttribute('aria-current') || x.getAttribute('aria-selected') === 'true' || x.getAttribute('aria-pressed') === 'true' || x.getAttribute('aria-checked') === 'true', href: x.getAttribute('href') || '', ro: !!x.readOnly, ty: x.getAttribute('type') || '', val: 'value' in x ? String(x.value ?? '') : '' });
      }
      return out;
    },
    find(key, nth) { const N = names(); let i = 0; for (const root of scope()) for (const x of root.querySelectorAll(SEL)) { if (!vis(x) || x.classList.contains('dd-native')) continue; const k = kind(x); const kk = k + ':' + (x.getAttribute('name') && k !== 'button' && k !== 'link' ? x.getAttribute('name').replace(/\..*$/, '.*') : norm(label(x), N)); if (kk === key && i++ === nth) return x; } return null; },
    arm() { window.__fx = 0; window.__h0 = [location.hash, scrollY, document.activeElement]; window.__mo?.disconnect(); window.__mo = new MutationObserver((m) => { if (m.some((x) => !(x.target.closest?.('[role=tooltip], #tip, #chart-tip, .apl, .dl-pv')) && !(x.type === 'attributes' && /^(class|style|title|data-ap-done|data-ap-row)$/.test(x.attributeName) && !x.target.closest?.('#app, #dlg-root, #toast, .view.on, .lbx-pop, .ovm-l, .dd-lb')))) window.__fx++; }); window.__mo.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true }); window.__ov0 = new Set(scope()); },
    fx(tgt) { const [h0, y0, a0] = window.__h0; const ae = document.activeElement; return { dom: window.__fx > 0, nav: location.hash !== h0, scroll: Math.abs(scrollY - y0) > 2, focus: ae !== a0 && ae !== tgt && !tgt?.contains(ae) }; },
    // the controls a click just opened (a dialog, drawer or popover that was not there before)
    opened() { const main = scope()[0]; return scope().filter((r) => !window.__ov0.has(r) && r !== main); },
    suggestions(x) { const ids = (x.getAttribute('aria-controls') || '') + ' ' + (x.getAttribute('aria-owns') || ''); const lists = ids.trim().split(/\s+/).filter(Boolean).map((i) => document.getElementById(i)).filter(Boolean); if (x.list) lists.push(x.list); const opts = [...lists.flatMap((l) => [...l.querySelectorAll('[role=option], option')]), ...[...document.querySelectorAll('[role=listbox] [role=option]')].filter(vis)]; return [...new Set(opts)].filter((o) => o.tagName === 'OPTION' || vis(o)).length; },
  };
};

const keyOf = (c) => c.key;
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|Timeout/.test(e.message);
const results = []; // { route, vp, key, nth, kind, label, sel, eff, editable, suggest, err, parent }
const linkTargets = new Map(); // href -> first {route, vp, sel, label}

// A canvas is clicked on something it draws: a node sits wherever its layout and the camera put it, so the probe walks a
// sunflower out from the centre and takes the first point where the map shows a pointer cursor (the mockup and the
// real map both set it over anything a click acts on); the centre when nothing under the probe does. The scroll and
// the probe's hover happen before the effect is armed, so only the click itself counts.
// ponytail: 8 px probe spacing out to 240 px; widen if a map ever draws its nodes sparser than that around the centre
async function canvasTarget(p, el, bb) {
  const cx = bb.x + bb.width / 2, cy = bb.y + bb.height / 2;
  for (let i = 0; i < 900; i++) {
    const r = 8 * Math.sqrt(i), th = i * 2.39996, x = cx + r * Math.cos(th), y = cy + r * Math.sin(th);
    if (x < Math.max(bb.x, 0) || x > Math.min(bb.x + bb.width, p.viewportSize().width) || y < Math.max(bb.y, 0) || y > Math.min(bb.y + bb.height, p.viewportSize().height)) continue;
    await p.mouse.move(x, y);
    if ((await el.evaluate((c) => c.style.cursor)) === 'pointer') return { x, y };
  }
  return { x: cx, y: cy };
}

async function crawlRoute(ctx, r, vp) {
  const p = await ctx.newPage(); p.setDefaultTimeout(3000);
  const perr = []; p.on('pageerror', (e) => perr.push(e.message.slice(0, 140)));
  let api = 0; p.on('request', (q) => { if (/\/api\//.test(q.url())) api++; });
  const load = async () => { for (let i = 0; i < 3; i++) { try { await p.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}n=${Math.random().toString(36).slice(2)}${r.hash}`, { timeout: 30000 }); await p.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60000, polling: 100 }); await p.waitForTimeout(300); return true; } catch (e) { if (!isReset(e) || i === 2) { results.push({ route: r.id, vp: vp.w, key: 'route:load', kind: 'route', err: e.message.slice(0, 120) }); return false; } } } return false; };
  if (!(await load())) { await p.close(); return; }
  const ctls = await p.evaluate(() => window.__ctl.list());
  // one exercise per distinct control: the first of each key (a repeated row action is the same control)
  const todo = ctls.filter((c) => c.nth === 0);
  let dirty = false;
  const exercise = async (c, parent) => {
    const rec = { route: r.id, vp: vp.w, key: (parent ? parent + ' > ' : '') + c.key, kind: c.kind, label: c.label, sel: c.sel };
    if (c.dis) { rec.eff = 'disabled'; results.push(rec); return; }
    if (c.cur && /tab|button|link/.test(c.kind)) { rec.eff = 'current'; results.push(rec); return; } // the current choice is a no-op by design
    if (c.kind === 'link' && !parent) { const h = c.href; const cur = r.hash; if (h.startsWith('#/') || h.startsWith('#')) { if (h !== cur) { rec.eff = 'nav'; if (h.startsWith('#/') && !linkTargets.has(h)) linkTargets.set(h, { route: r.id, vp: vp.w, sel: c.sel, label: c.label }); } else rec.eff = 'self'; } else rec.eff = /^https?:|^mailto:|^\.\/|\.(html|json|zip|yaml)$/.test(h) ? 'external' : 'nav'; results.push(rec); return; }
    if (dirty && !parent) { if (!(await load())) return; dirty = false; }
    const h = await p.evaluateHandle(([k, n]) => window.__ctl.find(k, n), [c.key, c.nth]);
    const el = h.asElement(); if (!el) { rec.err = 'vanished before it was exercised'; results.push(rec); return; }
    // a draft the page keeps in sessionStorage survives the reload, so an earlier exercise can leave this control disabled
    if (await el.evaluate((x) => x.disabled || x.getAttribute('aria-disabled') === 'true')) { rec.eff = 'disabled'; results.push(rec); return; }
    api = 0; let dl = false, pop = false; const ondl = () => (dl = true), onpop = () => (pop = true); p.on('download', ondl); ctx.on('page', onpop);
    await p.evaluate(() => window.__ctl.arm());
    try {
      if (c.kind === 'text') {
        const before = await el.evaluate((x) => x.value ?? x.textContent);
        rec.editable = false;
        if (!c.ro) { const sample = c.ty === 'number' ? '7' : c.ty === 'email' ? 'qa@example.com' : c.ty === 'url' ? 'https://example.com' : 'qa1'; try { await el.fill(sample, { timeout: 1500 }); const now = await el.evaluate((x) => x.value ?? x.textContent); rec.editable = now === sample || (now !== before && now.includes(sample)); } catch { rec.editable = false; } }
        if (rec.editable && !/^(number|email|url|date|time|datetime-local|month|week|password)$/.test(c.ty)) { const seed = (before && /^[a-z]/i.test(before) ? before : 'pa').slice(0, 2); await el.fill(''); await el.type(seed, { delay: 40 }); await p.waitForTimeout(350); rec.suggest = await el.evaluate((x) => window.__ctl.suggestions(x)); }
        dirty = true; rec.eff = rec.editable ? 'value' : 'none';
      } else if (c.kind === 'select') {
        const v0 = await el.evaluate((x) => x.tagName === 'SELECT' ? x.value : x.textContent.trim());
        if (await el.evaluate((x) => x.tagName === 'SELECT')) { const opts = await el.evaluate((x) => [...x.options].filter((o) => !o.disabled).map((o) => o.value)); const next = opts.find((o) => o !== v0); if (next !== undefined) await el.selectOption(next); }
        else { await el.click(); await p.waitForTimeout(250); const lb = await el.getAttribute('aria-controls'); const opt = lb ? p.locator(`#${lb} [role=option]:not([aria-selected=true]):not([aria-disabled=true])`).first() : null; if (opt && (await opt.count())) await opt.click(); }
        await p.waitForTimeout(300);
        const v1 = await el.evaluate((x) => x.tagName === 'SELECT' ? x.value : x.textContent.trim()).catch(() => null);
        rec.editable = v1 !== v0; dirty = true;
        const fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true }));
        rec.eff = rec.editable ? 'value' : fx.nav || fx.dom ? 'dom' : 'none';
      } else if (c.kind === 'slider') {
        const v0 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); await el.focus(); await p.keyboard.press('ArrowRight'); await p.waitForTimeout(200); let v1 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); if (v1 === v0) { await p.keyboard.press('ArrowLeft'); await p.keyboard.press('ArrowLeft'); v1 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); }
        rec.editable = v1 !== v0; rec.eff = rec.editable ? 'value' : 'none'; dirty = true;
      } else if (c.kind === 'toggle') {
        const v0 = await el.evaluate((x) => String(x.checked ?? x.getAttribute('aria-checked'))); await el.click({ timeout: 1500 }); await p.waitForTimeout(250); const v1 = await el.evaluate((x) => String(x.checked ?? x.getAttribute('aria-checked'))).catch(() => 'gone');
        rec.editable = v1 !== v0; rec.eff = rec.editable ? 'value' : 'none'; dirty = true;
      } else {
        // a click control (button, chip, tab, in-dialog link, canvas)
        if (c.kind === 'canvas') { await el.evaluate((x) => x.scrollIntoView({ block: 'center', inline: 'center' })); const bb = await el.boundingBox(); if (bb) { const at = await canvasTarget(p, el, bb); await p.evaluate(() => window.__ctl.arm()); await p.mouse.click(at.x, at.y); } } else { await el.evaluate((x) => x.scrollIntoView({ block: 'center', inline: 'center' })); await el.click({ timeout: 2000 }); }
        dirty = true; await p.waitForTimeout(450);
        const fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true }));
        const got = [fx.nav && 'nav', fx.dom && 'dom', fx.scroll && 'scroll', fx.focus && 'focus', api && 'api', dl && 'download', pop && 'popup'].filter(Boolean);
        rec.eff = got.length ? got.join('+') : 'none';
        // one level down: the fields of a dialog, drawer or form the click opened
        if (!parent && !fx.nav) { const kids = await p.evaluate(() => { const o = window.__ctl.opened(); return o.length ? window.__ctl.list(o).filter((c) => c.nth === 0 && /text|select|slider|toggle/.test(c.kind)) : []; }); for (const k of kids.slice(0, 12)) await exercise(k, c.key); }
      }
    } catch (e) {
      rec.err = e.message.split('\n')[0].slice(0, 120); dirty = true;
      // say why a click could not land: what covers the control's centre, or that it is off screen
      const why = await el.evaluate((x) => { const b = x.getBoundingClientRect(); if (b.bottom < 0 || b.top > innerHeight || b.right < 0 || b.left > innerWidth) return 'off screen'; const t = document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2); if (!t || x.contains(t) || t.contains(x)) return ''; const d = t.closest('[id]'); return 'covered by ' + t.tagName.toLowerCase() + (t.className && typeof t.className === 'string' ? '.' + t.className.split(' ')[0] : '') + (d ? ' in #' + d.id : ''); }).catch(() => '');
      if (why) rec.err = 'cannot click: ' + why;
    }
    p.off('download', ondl); ctx.off('page', onpop); results.push(rec);
  };
  for (const c of todo) await exercise(c);
  if (perr.length) results.push({ route: r.id, vp: vp.w, key: 'route:pageerror', kind: 'route', err: [...new Set(perr)].join(' | ').slice(0, 300) });
  await p.close();
}

const b = await chromium.launch();
const jobs = routes.flatMap((r) => VPS.map((vp) => ({ r, vp })));
async function worker(list) {
  for (const { r, vp } of list) {
    const ctx = await b.newContext({ viewport: { width: vp.w, height: vp.h }, acceptDownloads: true, ...(TOKEN ? { extraHTTPHeaders: { Authorization: `Bearer ${TOKEN}` } } : {}) });
    await ctx.addInitScript(PAGE_LIB);
    await ctx.route(/^https?:\/\/(?!127\.0\.0\.1|localhost)/, (rt) => rt.abort()).catch(() => {}); // nothing leaves the host under test
    try { await crawlRoute(ctx, r, vp); } catch (e) { results.push({ route: r.id, vp: vp.w, key: 'route:crash', kind: 'route', err: e.message.slice(0, 160) }); }
    await ctx.close();
  }
}
await Promise.all(Array.from({ length: P }, (_, k) => worker(jobs.filter((_, i) => i % P === k))));

// every distinct in-page link target draws a page (not the not-found answer) without a page error
if (!RECORD) {
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); const p = await ctx.newPage();
  for (const [h, from] of linkTargets) {
    const err = []; const on = (e) => err.push(e.message.slice(0, 100)); p.on('pageerror', on);
    try { await p.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}n=${Math.random()}${h}`, { timeout: 30000 }); await p.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60000 }); const nf = await p.evaluate(() => /not found|no such|unknown address/i.test((document.querySelector('main .view.on h1') || document.querySelector('#app h1'))?.textContent || '')); results.push({ route: from.route, vp: from.vp, key: 'link-target:' + h, kind: 'link-target', label: from.label, sel: from.sel, eff: nf ? 'not-found' : 'draws', err: err[0] }); } catch (e) { results.push({ route: from.route, vp: from.vp, key: 'link-target:' + h, kind: 'link-target', label: from.label, sel: from.sel, eff: 'none', err: e.message.slice(0, 100) }); }
    p.off('pageerror', on);
  }
  await ctx.close();
}
await b.close();

if (RECORD) {
  // merge this shard into mock-controls.json: per route and width, each control's kind and what it did on the mockup
  const prev = fs.existsSync(MOCKF) ? JSON.parse(fs.readFileSync(MOCKF, 'utf8')) : {};
  for (const r of routes) for (const vp of VPS) delete prev[`${r.id}@${vp.w}`];
  for (const x of results) { const k = `${x.route}@${x.vp}`; (prev[k] ||= {})[x.key] = { kind: x.kind, eff: x.eff || 'error', ...(x.editable !== undefined ? { editable: x.editable } : {}), ...(x.suggest !== undefined ? { suggest: x.suggest > 0 } : {}) }; }
  const sorted = Object.fromEntries(Object.keys(prev).sort().map((k) => [k, Object.fromEntries(Object.keys(prev[k]).sort().map((c) => [c, prev[k][c]]))]));
  fs.writeFileSync(MOCKF, JSON.stringify(sorted, null, 1) + '\n');
  fs.writeFileSync(OUT, JSON.stringify(results, null, 1));
  console.log(`crawl record: ${results.length} controls on ${routes.length} mockup routes x ${VPS.length} widths -> ${path.relative(process.cwd(), MOCKF)}`);
  process.exit(0);
}

// ---- compare with the mockup and judge ----
const MOCK = fs.existsSync(MOCKF) ? JSON.parse(fs.readFileSync(MOCKF, 'utf8')) : {};
const fails = [];
const F = (x, expected, got) => fails.push({ route: x.route, vp: x.vp, key: x.key, sel: x.sel || '', label: x.label || '', expected, got });
const realKeys = new Map(results.map((x) => [`${x.route}@${x.vp}|${x.key}`, x]));
for (const x of results) {
  if (x.kind === 'route') { F(x, 'the route loads without a page error', x.err); continue; }
  if (x.kind === 'link-target') { if (x.eff !== 'draws') F(x, `link ${x.key.slice(12)} opens a page`, x.err || x.eff); continue; }
  const m = MOCK[`${x.route}@${x.vp}`]?.[x.key];
  // the mockup itself could not exercise this control, or it did nothing there either: same behaviour, no finding
  if (m && (m.eff === 'error' || m.eff === 'none') && (x.err || x.eff === 'none')) continue;
  // a control under an overlay the route itself opens (the drill of home-drill, the accept drawer) is not reachable by
  // design while that overlay is open; a row re-rendered between listing and exercising is not a finding either
  if (x.err && /covered by .* in #(drill-root|dlg-root)|covered by div\.drawer|vanished before/.test(x.err)) continue;
  if (x.err) { F(x, 'the control can be exercised', x.err); continue; }
  if (x.eff === 'none') F(x, m ? `an effect (the mockup: ${m.eff})` : 'an observable effect', /text|select|slider|toggle/.test(x.kind) ? 'the value does not change' : 'nothing happened');
  if (m?.suggest && !x.suggest) F(x, 'suggestions when a prefix is typed (the mockup suggests)', 'no suggestions');
}
// a field the mockup edits on this route must exist and edit on the real build
for (const r of routes) for (const vp of VPS) { const said = new Set(); for (const [key, m] of Object.entries(MOCK[`${r.id}@${vp.w}`] || {})) {
  if (!/^(text|select|slider|toggle)$/.test(m.kind) || !m.editable) continue;
  const leaf = key.split(' > ').pop(); // a dialog field is the same field whatever the label of the button that opened it
  if (said.has(key)) continue; said.add(key); // each mockup field is its own finding (one DEFECTS.md row each)
  if (!realKeys.has(`${r.id}@${vp.w}|${key}`) && !results.some((x) => x.route === r.id && x.vp === vp.w && x.key.split(' > ').pop() === leaf)) F({ route: r.id, vp: vp.w, key }, `the field ${key} (editable on the mockup)`, 'missing');
} }
const fid = (f) => `${f.route}@${f.vp} ${f.key}`;
const known = (f) => KNOWN.find((k) => new RegExp(k.match).test(fid(f)) && (!k.got || new RegExp(k.got).test(f.got)));
let hard = 0; const hitKnown = new Set();
for (const f of fails) { const k = known(f); if (k) { hitKnown.add(k); console.log(`${k.defect ? 'XFAIL ' + k.defect : 'COVERED ' + k.spec} ${f.route} ${f.vp} ${f.sel} "${f.label}": expected ${f.expected}, got ${f.got}`); } else { hard++; console.log(`FAIL ${f.route} ${f.vp} ${f.sel} "${f.label}" [${f.key}]: expected ${f.expected}, got ${f.got}`); } }
for (const k of KNOWN) if (!hitKnown.has(k) && routes.some((r) => new RegExp(k.match).test(`${r.id}@`)) ) console.log(`FIXED? ${k.defect || k.spec} (${k.match}) did not fail in this slice: delete its known-defects.yaml entry once every slice agrees`);
fs.writeFileSync(OUT, JSON.stringify({ results, fails }, null, 1));
const ex = results.filter((x) => x.eff && !/disabled|current|self/.test(x.eff)).length;
console.log(`crawl: ${hard ? 'FAILS ' + hard : 'ALL PASS'} (${results.length} controls, ${ex} exercised, ${linkTargets.size} link targets, ${routes.length} routes x ${VPS.length} widths; ${fails.length - hard} expected failures)`);
process.exit(hard ? 1 : 0);
