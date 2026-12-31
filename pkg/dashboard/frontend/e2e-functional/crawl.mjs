// Control-effect crawler (#600 M12b). For every route-map.yaml route, at 1440x900 and 390x844, it enumerates every
// interactive control (button, link, input, select, chip, slider, toggle, tab, map canvas, the controls of the drawers and
// dialogs a click opens) and exercises each one on a freshly loaded route:
//   click controls     must do something observable: navigation, a DOM change, an API request, focus or scroll moving, a
//                      download or a popup (the dead-button rules of dead-button.mjs)
//   text fields        must take an edited value; cleared and given a prefix, they must suggest when the baseline suggests
//   selects, toggles,  must change their value
//   sliders
//   in-page links      must point at a route that draws (each distinct target is opened once)
//   repeated cards     a card lacks no control two or more of its siblings have (sibling:<key>, copy-lint.mjs siblingGaps)
//   confirms           a write confirmed inside an overlay on the demo reaches its signed end (<key> > end): the simulated
//                      sign-in is answered and the toast says it signed, never "Not signed" or a copied command
// controls-baseline.json is the expectation: per route and width, each control's kind and the effect it must have. A field
// the baseline edits or that suggests there must edit and suggest on the page too.
//
// Usage (from pkg/dashboard/frontend):
//   BASE=http://127.0.0.1:8026/index.html?live=0 node e2e-functional/crawl.mjs           check the built demo
//   SHARD=0/4 P=4 ONLY="offerings offering-create" W=1440 ...                             a slice
//   BASE_URL + PACTO_TOKEN (the live kind dashboard) are read as BASE and a bearer token
// Output: OUT (default e2e-functional/.out/crawl-<shard>.json) and one line per failure:
//   FAIL <route> <vp> <selector> "<label>": expected <x>, got <y>
// A failure listed in known-defects.yaml prints as XFAIL <defect> and does not fail the run; a listed failure that no
// longer happens prints FIXED <defect> (delete its entry). Exit 1 on any other failure.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import * as yaml from 'js-yaml';
import { lint, hrefLint, siblingGaps, hrefNames, controlName } from './copy-lint.mjs';
import { dropNotInChart } from './chart-scope.mjs';
import { UNREACHABLE } from './overlay.mjs';
import { routeOf } from './check-kinds.mjs';
import { jobContext } from './serve-mem.mjs';
import { dealByCost, unitCost } from './deal.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = await import(path.join(HERE, '..', 'node_modules', 'playwright', 'index.mjs'));
const BASE = process.env.BASE_URL || process.env.BASE || 'http://127.0.0.1:8026/index.html?live=0';
const TOKEN = process.env.PACTO_TOKEN || '';
const MAP = yaml.load(fs.readFileSync(path.join(HERE, 'route-map.yaml'), 'utf8'));
// the flow, focus, lens and second-entity URLs the route map does not carry (blind audit 2026-12-03, suite change 6)
MAP.routes.push(...yaml.load(fs.readFileSync(path.join(HERE, 'extra-routes.yaml'), 'utf8')).routes);
const BASELINE = path.join(HERE, 'controls-baseline.json');
// what each control opened on the baseline, read before the crawl so a slow opener is waited for
const OPENS = JSON.parse(fs.readFileSync(BASELINE, 'utf8'));
const KNOWN = yaml.load(fs.readFileSync(path.join(HERE, 'known-defects.yaml'), 'utf8'))?.crawler || [];
const VPS = (process.env.W || '1440,390').split(',').map((w) => (w === '390' ? { w: 390, h: 844 } : { w: +w, h: 900 }));
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);
const ONLY = process.env.ONLY ? process.env.ONLY.split(/\s+/) : null;
const P = +process.env.P || 4;
// A slice's wall clock (run.sh's one time budget, JOB_TIMEOUT; crawl.sh caps the crawl at it): it stops itself three
// minutes inside the cap, as a path-graph part does, so it judges and writes its report before the cap. A control, link
// target or route width not reached by then is not exercised: each is a left record, named, which fails the slice, so a
// cut slice says what it left instead of dying at the cap with no report (slice 25 of run 52927098767).
const DEADLINE = process.env.JOB_TIMEOUT ? Date.now() + (+process.env.JOB_TIMEOUT - 180) * 1000 : Infinity; // unset (a run by hand): no cut
const over = () => Date.now() > DEADLINE;
const OUT = process.env.OUT || path.join(HERE, '.out', `crawl-real-${SH}of${SN}.json`);
fs.mkdirSync(path.dirname(OUT), { recursive: true });
// a slice is the route widths dealt to it by their cost (deal.mjs): a route width's controls on the baseline, plus a route's
// own load and reads; one the baseline has not seen yet counts as the heaviest. Every route width is in one slice
const units = dealByCost(MAP.routes.filter((r) => !ONLY || ONLY.includes(r.id)).flatMap((r) => VPS.map((vp) => ({ r: { id: r.id, hash: r.dashboard }, vp }))), (u) => unitCost(OPENS, u.r.id, u.vp.w), SN, (u) => `${u.r.id}@${u.vp.w}`)[SH];
const routes = [...new Map(units.map(({ r }) => [r.id, r])).values()];

// ---- in-page helpers (serialised into the page) ----
const PAGE_LIB = () => {
  const SEL = 'button, a[href], input:not([type=hidden]), select, textarea, summary, canvas, [contenteditable=true], [role=button], [role=link], [role=tab], [role=switch], [role=checkbox], [role=radio], [role=slider], [role=combobox], [role=menuitem], [tabindex="0"]';
  // the demo host's simulated sign-in (#pacto-signin, boot.js) stands in for the identity provider's login page, which a
  // live host leaves the dashboard for: none of its controls are the dashboard's
  const vis = (x) => x.checkVisibility?.({ visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert], #pacto-signin');
  const label = (x) => window.__controlName(x);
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
  // the entity names on the page (its links' hrefNames, copy-lint.mjs: path segments, never a query key or value, and the name a service or external link reads when its
  // address names it by another key, as an inferred workload's) become * in a label, so "Details of postgresql" on the
  // baseline and "Details of messaging" on the demo are the same control; digits go too (counts, dates). Only the links of
  // the visible view and its overlays count: the baseline keeps every other view in the DOM, the build does not
  const names = () => { const s = new Set(); for (const a of scope().flatMap((r) => [...r.querySelectorAll('a[href^="#/"]')])) for (const n of window.__hrefNames(a.getAttribute('href'))) s.add(n); for (const a of scope().flatMap((r) => [...r.querySelectorAll('a[href^="#/services/"], a[href^="#/externals/"]')])) { const t = a.textContent.trim(); if (t.length > 2 && /^[a-z0-9][a-z0-9.-]*$/.test(t)) s.add(t); } return [...s].sort((a, b) => b.length - a.length); };
  // a name drawn twice in a row (an SVG node's text and its <title>) is still one name
  const norm = (l, N) => { let o = l; for (const n of N) if (o.includes(n)) { const e = n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); o = o.replace(new RegExp('(?<![\\w-])' + e + '(?:' + e + ')?(?![\\w-])', 'g'), '*'); } return o.replace(/\d[\d.,:%]*/g, '#').replace(/\b[a-z0-9]+(?:[-.@/][a-z0-9]+)+\b/gi, '*').slice(0, 48); };
  // the demo's simulated sign-in is the identity provider's page, never an overlay of the dashboard (see vis), whether it is
  // drawn on its own or inside the shared dialog (SignInDialog.svelte): a confirm that asks it is held to its signed end
  // an open menu (kit/MenuButton: the page header's More, the Audit log's Export) floats on its own layer (kit/ovm.ts
  // moves it to the end of the page): its items are the page's, so they are listed and exercised with it
  const scope = () => [document.querySelector('main .view.on') || document.querySelector('#app'), ...[...document.querySelectorAll('[role=dialog]:not([hidden]), dialog[open], .drawer.on, .drw.on, #dlg-root > *')].filter((x) => !x.matches('#pacto-signin') && !x.querySelector('#pacto-signin')), ...[...document.querySelectorAll('body > .ovm-l')].filter((l) => l._d)].filter(Boolean);
  window.__ctl = {
    list(only) {
      const N = names(); const seen = new Map(); const out = [];
      // a modal open over the page (a route that opens its review drawer, kit/ChangeFlow's portal on the body) leaves the
      // page under it out of reach: its controls are listed once the modal closes, never clicked through it (crawl
      // 2026-12-31: x-connect-argocd3's Ask an agent was "covered by div.drawer")
      const page = scope()[0], modal = [...document.querySelectorAll('[role=dialog][aria-modal=true], dialog[open]')].some((d) => vis(d) && !d.closest('#pacto-signin'));
      for (const root of scope()) if (!(modal && root === page)) for (const x of root.querySelectorAll(SEL)) {
        if (!vis(x) || x.closest('.dd-native') || x.classList.contains('dd-native') || x.matches('pre[tabindex], [role=region][tabindex], [draggable=true][aria-keyshortcuts]:not(button, a, [role])')) continue; // a focusable scroll region is no control, nor a step you reorder by drag or Alt+arrow (its own buttons are)
        if (only && !only.some((r) => r.contains(x))) continue;
        const k = kind(x), l = label(x); const key = k + ':' + (x.getAttribute('name') && k !== 'button' && k !== 'link' ? x.getAttribute('name').replace(/\..*$/, '.*') : norm(l, N));
        const dis = x.disabled || x.getAttribute('aria-disabled') === 'true' || !!x.closest('fieldset:disabled');
        const i = seen.get(key) || 0; seen.set(key, i + 1);
        out.push({ key, nth: i, kind: k, label: l, sel: css(x), dis, cur: x.getAttribute('aria-current') || x.getAttribute('aria-selected') === 'true' || x.getAttribute('aria-pressed') === 'true' || x.getAttribute('aria-checked') === 'true', href: x.getAttribute('href') || '', ro: !!x.readOnly, ty: x.getAttribute('type') || '', val: 'value' in x ? String(x.value ?? '') : '' });
      }
      return out;
    },
    find(key, nth) { const N = names(); let i = 0; for (const root of scope()) for (const x of root.querySelectorAll(SEL)) { if (!vis(x) || x.classList.contains('dd-native') || x.matches('pre[tabindex], [role=region][tabindex], [draggable=true][aria-keyshortcuts]:not(button, a, [role])')) continue; const k = kind(x); const kk = k + ':' + (x.getAttribute('name') && k !== 'button' && k !== 'link' ? x.getAttribute('name').replace(/\..*$/, '.*') : norm(label(x), N)); if (kk === key && i++ === nth) return x; } return null; },
    // arm() runs after the control is scrolled into view and hovered, so only the click itself counts. A class or style
    // change (a hover, a pressed state) is never an effect; a change of the view's text, a newly opened overlay, newly
    // visible controls, navigation, a request, a download or a popup is. A toast is an effect unless it says the action
    // failed or is not there (FAIL_TOAST); a copy's in-place Copied mark (data-copied, R7-16: one confirmation) counts as that toast, seen whenever it was set since the click (it lasts 2 s, so a slow clipboard answer on a loaded runner set it and cleared it between two looks: crawl 2 metrics-runs Copy artifact at 390)
    arm() { window.__fx = 0; window.__h0 = [location.hash, scrollY, document.activeElement, this.text(), this.nctl(), (document.querySelector('#toast') || {}).innerText || '', this.tip()]; window.__mo?.disconnect(); window.__mo = new MutationObserver((m) => { if (m.some((x) => !(x.target.closest?.('[role=tooltip], #tip, #chart-tip, .apl, .dl-pv')))) window.__fx++; }); window.__mo.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['open', 'hidden', 'aria-expanded', 'aria-hidden'] }); window.__cp = false; window.__cpo?.disconnect(); window.__cpo = new MutationObserver((m) => { if (m.some((x) => x.target.hasAttribute?.('data-copied'))) window.__cp = true; }); window.__cpo.observe(document.body, { subtree: true, attributes: true, attributeFilter: ['data-copied'] }); window.__ov0 = new Set(scope()); },
    text() { return scope().map((r) => r.innerText).join('\n'); },
    tip() { return [...document.querySelectorAll('[role=tooltip], #tip, #chart-tip')].filter(vis).map((t) => t.innerText).join('|'); },
    nctl() { let n = 0; for (const r of scope()) for (const x of r.querySelectorAll(SEL)) if (vis(x)) n++; return n; },
    // a fold the reader opens writes itself into the address in place (?folds=, kit/keep.ts): that is no navigation
    fx(tgt) { const unfolded = (h) => h.replace(/([?&])folds=[^&]*&?/, '$1').replace(/[?&]$/, ''); const [h0, y0, a0, t0, n0, toast0, tip0] = window.__h0; const ae = document.activeElement; const toast = (document.querySelector('#toast:not([hidden])') || {}).innerText || ''; return { dom: window.__fx > 0, nav: unfolded(location.hash) !== unfolded(h0), scroll: Math.abs(scrollY - y0) > 2, focus: ae !== a0 && ae !== tgt && !tgt?.contains(ae), text: this.text() !== t0, ctl: this.nctl() !== n0, toast: toast && toast !== toast0 ? toast.trim().slice(0, 80) : '', tip: this.tip() !== tip0, copied: window.__cp || !!tgt?.closest?.('[data-copied]') }; },
    // open every closed fold of the view, so the controls inside it are listed and exercised
    // a page's overflow menu (.ovm, kit/MenuButton) opens too: the baseline's controls were recorded with it open, so its items
    // (Retire, Delete, Copy reference) are listed and exercised on both sides. A Build map station's More for menu
    // (details.mt-ovm) stays closed: its button is exercised opening it, as the baseline's was recorded
    unfold() { let n = 0; for (const r of scope()) for (const d of r.querySelectorAll('details:not([open]):not(.mt-ovm), .ovm:not([open]):not(.mt-ovm)')) { d.setAttribute('open', ''); n++; } return n; },
    // the words a person reads (no files, commands or prompts), the headings and titles, and every link target
    copy(only) { const roots = only || scope(); const skip = 'pre, code, textarea, .codeview, [contenteditable=true], .visually-hidden, .sr-only, .mtx th'; const parts = [], prose = [], heads = [], hrefs = [];
      for (const r of roots) { const w = document.createTreeWalker(r, NodeFilter.SHOW_TEXT); for (let n = w.nextNode(); n; n = w.nextNode()) { const e = n.parentElement; if (!e || e.closest(skip) || !vis(e)) continue; const t = n.textContent.trim(); if (t) { parts.push(t); if (!e.closest('.mono')) prose.push(t); } }
        for (const h of r.querySelectorAll('h1, h2, h3, [role=dialog] > header, .dlg-h, dialog > h2')) if (vis(h)) heads.push(h.innerText.trim());
        for (const a of r.querySelectorAll('a[href]')) if (vis(a)) hrefs.push(a.getAttribute('href')); }
      return { text: parts.join(' \u2063 '), prose: prose.join(' \u2063 '), heads, hrefs }; },
    // what an overlay shows: its title, its buttons and its section headings
    overlay(roots) { const N = names(); const o = { title: '', buttons: [], headings: [] }; for (const r of roots) { const t = r.querySelector('h1, h2, header, [id$=-title], .dlg-h'); if (t && !o.title) o.title = norm(t.innerText.trim().replace(/\s+/g, ' '), N); for (const b of r.querySelectorAll('button, a.btn, [role=button]')) if (vis(b)) o.buttons.push(norm(label(b), N)); for (const h of r.querySelectorAll('h2, h3, h4, dt, .h4')) if (vis(h)) o.headings.push(norm(h.innerText.trim().replace(/\s+/g, ' '), N)); } o.buttons = [...new Set(o.buttons)].filter(Boolean).sort(); o.headings = [...new Set(o.headings)].filter(Boolean).sort(); return o; },
    // layout faults: text nobody can see, text cut at the narrow width, text another region draws over
    layout(only) { const out = []; const roots = only || scope(); const alpha = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return c === 'transparent' ? 0 : 1; const v = m[1].split(/[ ,/]+/).filter(Boolean); return v.length > 3 ? parseFloat(v[3]) : 1; };
      for (const r of roots) for (const e of r.querySelectorAll('*')) { if (!vis(e) || e.closest('svg, .visually-hidden, .sr-only, [role=tooltip]')) continue;
        const field = /^(TEXTAREA|INPUT)$/.test(e.tagName); const own = field ? (e.value || '').trim() : [...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('').trim(); if (!own) continue;
        const cs = getComputedStyle(e); if (cs.opacity === '0' || cs.visibility === 'hidden') continue;
        // a code editor's transparent textarea is read through the highlighted copy drawn under it
        if ((alpha(cs.color) === 0 || alpha(cs.webkitTextFillColor || 'rgb(0,0,0)') === 0) && !(field && e.parentElement?.querySelector(':scope > .cv-hl'))) { out.push({ rule: 'invisible-text', sample: css(e) + ' "' + own.slice(0, 40) + '"' }); continue; }
        if (innerWidth <= 400 && !field && e.closest('.ph, header, h1, h2, [role=dialog], dialog') && e.scrollWidth > e.clientWidth + 1 && cs.textOverflow !== 'ellipsis' && !/auto|scroll/.test(cs.overflowX) && cs.display !== 'inline') out.push({ rule: 'clipped', sample: css(e) + ' "' + own.slice(0, 40) + '"' });
        const b = e.getBoundingClientRect(); if (b.top < 60 || b.bottom > innerHeight || b.left < 0 || b.right > innerWidth || b.width < 4 || b.height < 4) continue;
        const t = document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2); if (!t || e.contains(t) || t.contains(e) || t.closest('[role=tooltip], #tip, #chart-tip, #toast, .apl')) continue;
        let f = t; while (f && f !== document.body && !/fixed|sticky/.test(getComputedStyle(f).position)) f = f.parentElement; if (f && f !== document.body) continue;
        if (!r.contains(t) || t.closest('canvas, svg') || t.tagName === 'CANVAS') out.push({ rule: 'covered', sample: css(e) + ' "' + own.slice(0, 30) + '" under ' + t.tagName.toLowerCase() + (typeof t.className === 'string' && t.className ? '.' + t.className.split(' ')[0] : '') }); }
      if (innerWidth <= 400 && document.documentElement.scrollWidth > innerWidth + 1) out.push({ rule: 'page-overflow', sample: `the page is ${document.documentElement.scrollWidth}px wide at ${innerWidth}px` });
      return out; },
    // the controls a click just opened (a dialog, drawer or popover that was not there before)
    opened() { const main = scope()[0]; return scope().filter((r) => !window.__ov0.has(r) && r !== main); },
    suggestions(x) { const ids = (x.getAttribute('aria-controls') || '') + ' ' + (x.getAttribute('aria-owns') || ''); const lists = ids.trim().split(/\s+/).filter(Boolean).map((i) => document.getElementById(i)).filter(Boolean); if (x.list) lists.push(x.list); const opts = [...lists.flatMap((l) => [...l.querySelectorAll('[role=option], option')]), ...[...document.querySelectorAll('[role=listbox] [role=option]')].filter(vis)]; return [...new Set(opts)].filter((o) => o.tagName === 'OPTION' || vis(o)).length; },
  };
};

const keyOf = (c) => c.key;
// the confirm buttons of a write, and what their end says. An ask of the owning team (kit/OwnerLine: who may not publish
// asks, R13-22 puts that ask in More, so on a narrow screen it sits in the removal's dialog) ends as a draft in that team's
// Review: Asked, Proposed or Added to your open draft (kit/propose proposedSaid) is its end, as Requested is a request's
const CONFIRM = /^button:(Delete|Retire|Remove|Withdraw|Deprecate|Approve|Confirm|Sign|Publish|Accept|Declare|Request|Reject)/;
const SIGNED = /Signed as|signed by|@sha256:|Added to your open draft|\b(Asked|Proposed|Accepted|Declared|Withdrew|Withdrawn|Retired|Deleted|Published|is published|Joined|Approved|Rejected|Requested|confirmed|recorded)\b/;
const UNSIGNED = /Not signed|cannot sign|PersonSigningUnavailable|nobody signs|has no sign-in|Copied the command|Not done/i;
// endState(p): answer the simulated sign-in if it asks, then wait for a toast (or the view) to say how the write ended
// ponytail: 12 s covers the 10 s undo window of a delivery decision (data/api/delivery.ts WINDOW); one wait per confirm
async function endState(p) {
  // the sign-in may open after a plan the confirm waits on, so it is answered whenever it shows during the wait
  const s = p.locator('#pacto-signin button.primary');
  // a removal opens its review first (DelMenu's ChangeFlow): its Publish is the write, answered like the sign-in
  const y = p.locator('#dlg-root [data-cf-publish]:not([disabled])');
  let last = '';
  for (let i = 0; i < 24; i++) { if (await y.isVisible().catch(() => false)) await y.click().catch(() => {}); if (await s.isVisible().catch(() => false)) await s.click().catch(() => {}); last = await p.evaluate(() => ((document.querySelector('#toast:not([hidden])') || {}).innerText || '').trim()).catch(() => ''); if (UNSIGNED.test(last)) return 'unsigned: ' + last.slice(0, 100); if (SIGNED.test(last)) return 'signed'; await p.waitForTimeout(500); }
  const t = await p.evaluate(() => window.__ctl.text()).catch(() => '');
  // an ask the kernel refuses ends on its refusal in words (kit/OwnerLine "Not asked: <why>": an offering still in use names
  // who uses it): the result it names, as a refused field's code is
  const na = /Not asked: (\S[^\n]{9,})/.exec(t); if (na) return 'named: ' + na[1].slice(0, 80).replace(/\s+/g, ' ');
  const u = t.match(UNSIGNED); if (u) return 'unsigned: ' + t.slice(Math.max(0, u.index - 30), u.index + 70).replace(/\s+/g, ' ');
  // a write a dialog ends in place (a draft withdrawn) says so in its status line, with no toast
  const st = await p.evaluate(() => [...document.querySelectorAll('#dlg-root [role=status], main .view.on [role=status]')].filter((e) => e.checkVisibility()).map((e) => e.innerText).join('\n')).catch(() => '');
  if (SIGNED.test(st) && !UNSIGNED.test(st)) return 'signed';
  // a field the write needs and the crawler left empty is refused with its code beside the field (a .ferr, as the baseline's
  // own Scale and Break-glass refuse an empty reason): the result it names. Only a field error counts: the same code in a
  // toast, a plan's verdicts or an audit row is not a refusal of this write
  const r = await p.evaluate(() => [...document.querySelectorAll('.ferr')].filter((e) => e.offsetParent).map((e) => e.innerText.trim()).find((x) => /^Parameter(Required|OutOfRange)\b/.test(x)) || '').catch(() => ''); if (r) return 'named: ' + r.slice(0, 80).replace(/\s+/g, ' ');
  return 'no end: ' + (last || 'no toast and no signed state in the view').slice(0, 100);
}
// a toast that says the click did not do its job is a failure, never an effect
const FAIL_TOAST = /Copy failed|Not done|not available|arrives? with|Copied the command|could not|failed/i;
// a link target that opened, drew a heading and then says it has nothing there
// "if it does not exist" is a condition, never a missing page
const NOT_THERE = /not found|no such|unknown address|(?<!if it )does not exist|isn.t (known|in)|cannot find|couldn.t find|\bNo [a-z]+ [a-z0-9-]+-[0-9a-f]{6,}|not on the new dashboard yet|could not load|\[object Object\]|\bundefined\b/i;
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|Timeout/.test(e.message);
const results = []; // { route, vp, key, nth, kind, label, sel, eff, editable, suggest, err, parent }
const linkTargets = new Map(); // href -> first {route, vp, sel, label}

// A canvas is clicked on something it draws: a node sits wherever its layout and the camera put it, so the probe walks a
// sunflower out from the centre and takes the first point where the map shows a pointer cursor (the baseline and the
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
  // every console error (the engine exiting, a chunk failing to load) and every failed request on this host is a finding
  const cerr = [], rfail = []; p.on('console', (m) => { if (m.type() === 'error') cerr.push(m.text().slice(0, 140)); }); p.on('requestfailed', (q) => { if (/^https?:\/\/(127\.0\.0\.1|localhost)/.test(q.url()) && !/ERR_ABORTED/.test(q.failure()?.errorText || '')) rfail.push(`${q.failure()?.errorText} ${q.url().replace(/^https?:\/\/[^/]+/, '').slice(0, 80)}`); });
  let api = 0; p.on('request', (q) => { if (/\/api\//.test(q.url())) api++; });
  // a freshly loaded route starts from the demo's seed: the demo host keeps every write the page made in this browser and
  // replays it after a reload (boot.js pacto.demo.writes), so a confirm that reached its signed end (Declare and sign turns an
  // inferred service into a declared one) would otherwise change the page every later control is exercised on
  // each load starts framed: a camera an earlier exercise left in the tab's session (kit/keep.ts) is forgotten first
  const load = async () => { await p.evaluate(() => { try { localStorage.removeItem('pacto.demo.writes'); } catch { /* no storage */ } }).catch(() => {}); for (let i = 0; i < 3; i++) { if (i) results.push({ route: r.id, vp: vp.w, key: 'route:reset', kind: 'route', err: 'the load needed a retry' }); try { await p.evaluate(() => { for (const k of Object.keys(sessionStorage)) if (k.startsWith('pacto-cam:')) sessionStorage.removeItem(k); }).catch(() => {}); await p.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}crawlseed=1&n=${Math.random().toString(36).slice(2)}${r.hash}`, { timeout: 30000 }); await p.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60000, polling: 100 }); await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"], #drill-root [aria-busy="true"], main [data-waiting]'), null, { timeout: 15000, polling: 100 }).catch(() => {}); /* a part still reading (a source's panel, a drill on its own layer, a page's Waiting line such as the builder's Reading the platform, which CI's four parallel engines keep up past the first draw) is waited for, never forever */ await p.waitForTimeout(300); return true; } catch (e) { if (!isReset(e) || i === 2) { results.push({ route: r.id, vp: vp.w, key: 'route:load', kind: 'route', err: e.message.slice(0, 120) }); return false; } } } return false; };
  if (!(await load())) { await p.close(); return; }
  // the closed folds open first: their controls are listed too; then the copy, the links and the layout are read once
  await p.evaluate(() => window.__ctl.unfold()); await p.waitForTimeout(150);
  // a part that reads late without saying it is busy (an offering's interface rows on a loaded runner) lists its controls
  // once their count holds for two samples, as for what a click opens, so a slow runner lists what a person sees
  for (let i = 0, last = -1, held = 0; i < 20 && held < 2; i++) { const n = await p.evaluate(() => window.__ctl.list().length).catch(() => 0); held = n === last ? held + 1 : 0; last = n; if (held < 2) await p.waitForTimeout(250); }
  const lintRoot = async (only, parent) => {
    const c = await p.evaluate((o) => window.__ctl.copy(o ? window.__ctl.opened() : undefined), !!only);
    for (const h of lint(c)) results.push({ route: r.id, vp: vp.w, key: (parent ? parent + ' > ' : '') + 'lint:' + h.rule, kind: 'lint', err: h.sample });
    for (const h of new Set(c.hrefs)) { const why = hrefLint(h); if (why) results.push({ route: r.id, vp: vp.w, key: (parent ? parent + ' > ' : '') + 'lint:' + why, kind: 'lint', err: h.slice(0, 100) }); }
    const seen = new Set(); for (const l of await p.evaluate((o) => window.__ctl.layout(o ? window.__ctl.opened() : undefined), !!only)) if (!seen.has(l.rule)) { seen.add(l.rule); results.push({ route: r.id, vp: vp.w, key: (parent ? parent + ' > ' : '') + 'layout:' + l.rule, kind: 'layout', err: l.sample }); }
  };
  await lintRoot();
  // a repeated card lacking a control its siblings have (catalog-07): one finding per card and control
  for (const g of await p.evaluate(siblingGaps)) results.push({ route: r.id, vp: vp.w, key: 'sibling:' + g.key, kind: 'sibling', err: `the card "${g.card}" lacks it` });
  const ctls = await p.evaluate(() => window.__ctl.list());
  // one exercise per distinct control: the first of each key (a repeated row action is the same control)
  const todo = ctls.filter((c) => c.nth === 0);
  // a bare environment word whose href carries it folds to * like the fleet's names (the Stage links' "test"): the first
  // of the key stands for it, so the environment words of its other members are kept for asym.mjs to pair (D-76)
  const ENVW = /^(dev|development|test|qa|staging|stage|preview|prod|production|edge|audit|perf|data|web|regulated|temporary|prod-[a-z]+|eu-prod|us-west)$/;
  for (const c of todo) { const e = ctls.filter((x) => x.key === c.key && ENVW.test(x.label.trim())).map((x) => x.label.trim()); if (e.length) c.envs = [...new Set(e)]; }
  let dirty = false; const endSeen = new Set();
  // a decision the demo's live promoter made since this boot (Delivery's Moving now) has a name a fresh boot never
  // made: its link is followed in the same boot, as a person follows it, never by reloading on its address
  const sameBoot = async (h) => {
    const rec = { route: r.id, vp: vp.w, key: 'link-target:' + h, kind: 'link-target', label: h };
    try { await p.evaluate((x) => { location.hash = x.slice(1); }, h); await p.waitForFunction(() => { const v = document.querySelector('main .view.on'); return !!v && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 15000 }); await p.waitForTimeout(300); const t = await p.evaluate(() => document.querySelector('main .view.on')?.innerText || ''); const m = t.match(NOT_THERE); rec.eff = m ? 'not-found: ' + t.slice(Math.max(0, m.index - 20), m.index + 60).replace(/\s+/g, ' ') : 'draws'; } catch (e) { rec.eff = 'none'; rec.err = e.message.slice(0, 100); }
    /* back to the route the way a person goes back, with no reload; a page that does not come back is reloaded */
    try { await p.evaluate(() => history.back()); await p.waitForFunction((x) => location.hash === x, r.hash, { timeout: 5000 }); await p.waitForTimeout(400); await p.evaluate(() => window.__ctl.unfold()); } catch { dirty = true; }
    return rec;
  };
  // settled(): the one busy signal every walker waits on (paths-lib quick): no busy control and no read or check on its way,
  // capped at 5 s
  const settled = () => p.waitForFunction(() => !(document.querySelector('#app[aria-busy=true], button[aria-busy=true], a[aria-busy=true]') || window.__pactoFactsBusy?.()), null, { timeout: 5000, polling: 50 }).catch(() => {});
  const exercise = async (c, parent) => {
    const rec = { route: r.id, vp: vp.w, key: (parent ? parent + ' > ' : '') + c.key, kind: c.kind, label: c.label, sel: c.sel, ...(c.envs ? { envs: c.envs } : {}) };
    if (over()) { results.push({ ...rec, kind: 'left' }); return; }
    if (c.dis) { rec.eff = 'disabled'; results.push(rec); return; }
    if (c.cur && /tab|button|link/.test(c.kind)) { rec.eff = 'current'; results.push(rec); return; } // the current choice is a no-op by design
    if (c.kind === 'link' && !parent) { const h = c.href; const cur = r.hash; if (h.startsWith('#/') || h.startsWith('#')) { if (h !== cur) { rec.eff = 'nav'; if (/^#\/delivery\/decisions\//.test(h) && !linkTargets.has(h)) { linkTargets.set(h, { done: true }); results.push(await sameBoot(h)); } else if (h.startsWith('#/') && !linkTargets.has(h)) linkTargets.set(h, { route: r.id, vp: vp.w, sel: c.sel, label: c.label }); } else rec.eff = 'self'; } else rec.eff = /^https?:|^mailto:|^\.\/|\.(html|json|zip|yaml)$/.test(h) ? 'external' : 'nav'; results.push(rec); return; }
    if (dirty && !parent) { if (!(await load())) return; await p.evaluate(() => window.__ctl.unfold()); dirty = false; }
    // a reloaded page may still be drawing its list (Home's items land after its heading): the control is looked for up to 3 s
    let el = null; for (let i = 0; i < 12 && !el; i++) { if (i) await p.waitForTimeout(250); el = (await p.evaluateHandle(([k, n]) => window.__ctl.find(k, n), [c.key, c.nth])).asElement(); }
    if (!el) { rec.err = 'vanished before it was exercised'; results.push(rec); return; }
    // an item of one open menu is used with that menu alone open: the unfolded menus float on their own layer, where
    // one can lie over another's items (a person opens one menu at a time)
    if (await el.evaluate((x) => { const l = x.closest('body > .ovm-l'); const o = l ? [...document.querySelectorAll('body > .ovm-l')].filter((y) => y !== l && y._d) : []; /* a menu left open over a control outside it is closed too, as a person clicking away would */ const r0 = x.getBoundingClientRect(), cov = document.elementFromPoint(r0.left + r0.width / 2, r0.top + r0.height / 2)?.closest('body > .ovm-l'); if (!l && cov?._d?.open) o.push(cov); for (const y of o) y._d.open = false; return o.length > 0; })) await p.evaluate(() => new Promise((r) => setTimeout(r, 50))); // the closed menus' toggle lands before the click is armed
    // a draft the page keeps in sessionStorage survives the reload, so an earlier exercise can leave this control disabled
    // a control disabled until a read lands (Upgrade waits for the versions it offers) is given a moment on a loaded runner
    // a control is judged once the page's checks have answered (the one busy signal, settled): a field check an earlier
    // sibling's edit started can disable it a moment later, and a click that raced it waited out its timeout on a button
    // no longer enabled (crawl 2026-12-31: Fix the range > Review and publish, after its range field was edited)
    await settled();
    const off = () => el.evaluate((x) => x.disabled || x.getAttribute('aria-disabled') === 'true');
    if ((await off()) && (await p.waitForTimeout(1500), await off())) { rec.eff = 'disabled'; results.push(rec); return; }
    // a Remove beside the fields of its own form row (a contact route, a list item) edits the form, never a write: it is
    // left out of the signed-end check only when its click also asked nothing of the server, toasted nothing and asked
    // no sign-in (localEdit below), so a row button that does write is still held to its signed end
    const rowEdit = await el.evaluate((x) => !!x.closest('li')?.querySelector('input, select, textarea'));
    api = 0; let dl = false, pop = false; const ondl = () => (dl = true), onpop = () => (pop = true); p.on('download', ondl); ctx.on('page', onpop);
    await p.evaluate(() => window.__ctl.arm());
    try {
      // a suggestion field or a dropdown left open by the control before covers what is below it: a reader moving on to
      // another control leaves it first (blur closes its popup), as the select branch does
      await el.evaluate((x) => { const a = document.activeElement; if (a instanceof HTMLElement && a.getAttribute('role') === 'combobox' && !a.contains(x) && !x.contains(a)) a.blur(); }).catch(() => {});
      if (c.kind === 'text') {
        const before = await el.evaluate((x) => x.value ?? x.textContent);
        rec.editable = false;
        // a native date field takes only a date inside its own bounds (its min, or its max where the field already holds the min)
        const dateIn = c.ty === 'date' ? await el.evaluate((x) => (x.min && x.min !== x.value ? x.min : x.max && x.max !== x.value ? x.max : '2026-01-02')) : '';
        if (!c.ro) { const sample = c.ty === 'date' ? dateIn : c.ty === 'number' ? '7' : c.ty === 'email' ? 'qa@example.com' : c.ty === 'url' ? 'https://example.com' : 'qa1'; try { await el.fill(sample, { timeout: 1500 }); const now = await el.evaluate((x) => x.value ?? x.textContent); rec.editable = now === sample || (now !== before && now.replace(sample, '') !== now); } catch { rec.editable = false; } }
        if (rec.editable && !/^(number|email|url|date|time|datetime-local|month|week|password)$/.test(c.ty)) { const seed = (before && /^[a-z]/i.test(before) ? before : 'pa').slice(0, 2); await el.fill(''); await el.type(seed, { delay: 40 }); await p.waitForTimeout(350); rec.suggest = await el.evaluate((x) => window.__ctl.suggestions(x)); /* a field the baseline suggests on that asks the engine answers late on a busy runner: waited for, a little */ for (let i = 0; i < 8 && !rec.suggest && OPENS[`${r.id}@${vp.w}`]?.[rec.key]?.suggest; i++) { await p.waitForTimeout(250); rec.suggest = await el.evaluate((x) => window.__ctl.suggestions(x)); } }
        dirty = true; rec.eff = rec.editable ? 'value' : 'none';
      } else if (c.kind === 'select') {
        const v0 = await el.evaluate((x) => x.tagName === 'SELECT' ? x.value : x.textContent.trim());
        if (await el.evaluate((x) => x.tagName === 'SELECT')) { const opts = await el.evaluate((x) => [...x.options].filter((o) => !o.disabled).map((o) => o.value)); const next = opts.find((o) => o !== v0); if (next !== undefined) await el.selectOption(next); }
        else { /* a field that took focus opens its suggestions (or a dropdown its options) when they arrive, over the fields below on a phone: a reader moving on leaves it first */ await el.evaluate((x) => { const a = document.activeElement; if (a instanceof HTMLElement && a.getAttribute('role') === 'combobox' && !a.contains(x)) a.blur(); /* a suggestion field or a dropdown: blur closes its popup */ }); await el.click(); await p.waitForTimeout(250); const lb = await el.getAttribute('aria-controls'); const opt = lb ? p.locator(`#${lb} [role=option]:not([aria-selected=true]):not([aria-disabled=true])`).first() : null; if (opt && (await opt.count())) await opt.click(); }
        await p.waitForTimeout(300);
        const v1 = await el.evaluate((x) => x.tagName === 'SELECT' ? x.value : x.textContent.trim()).catch(() => null);
        rec.editable = v1 !== v0; dirty = true;
        const fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true }));
        rec.eff = rec.editable ? 'value' : fx.nav || fx.dom ? 'dom' : 'none';
      } else if (c.kind === 'slider') {
        const v0 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); await el.focus(); await p.keyboard.press('ArrowRight'); await p.waitForTimeout(200); let v1 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); if (v1 === v0) { await p.keyboard.press('ArrowLeft'); await p.keyboard.press('ArrowLeft'); v1 = await el.evaluate((x) => x.value ?? x.getAttribute('aria-valuenow')); }
        rec.editable = v1 !== v0; rec.eff = rec.editable ? 'value' : 'none'; dirty = true;
        // a radio already chosen stays chosen when clicked, by design: the one option of its group, never a dead control
        if (!rec.editable && v0 === 'true' && (await el.evaluate((x) => x.type === 'radio' || x.getAttribute('role') === 'radio').catch(() => false))) rec.eff = 'selected';
      } else if (c.kind === 'toggle') {
        const v0 = await el.evaluate((x) => String(x.checked ?? x.getAttribute('aria-checked'))); await el.click({ timeout: 1500 }); await p.waitForTimeout(250); const v1 = await el.evaluate((x) => String(x.checked ?? x.getAttribute('aria-checked'))).catch(() => 'gone');
        rec.editable = v1 !== v0; rec.eff = rec.editable ? 'value' : 'none'; dirty = true;
        // a radio already chosen stays chosen when clicked, by design: the one option of its group, never a dead control
        if (!rec.editable && v0 === 'true' && (await el.evaluate((x) => x.type === 'radio' || x.getAttribute('role') === 'radio').catch(() => false))) rec.eff = 'selected';
      } else {
        // a click control (button, chip, tab, in-dialog link, canvas)
        if (c.kind === 'canvas') { await el.evaluate((x) => x.scrollIntoView({ block: 'center', inline: 'center' })); const bb = await el.boundingBox(); if (bb) { const at = await canvasTarget(p, el, bb); await p.evaluate(() => window.__ctl.arm()); await p.mouse.click(at.x, at.y); } } else { await el.evaluate((x) => { for (const d of document.querySelectorAll('details.mt-gfold[open]')) if (!d.contains(x)) d.open = false; x.scrollIntoView({ block: 'center', inline: 'center' }); /* an isometric model pans into the drawing's middle when it takes focus, as a keyboard reader reaches it */ if (x instanceof SVGElement && x.closest('.iso-n, .iso-p')) x.focus({ preventScroll: true }); }); await el.hover({ timeout: 1500 }).catch(() => {}); /* an unfolded gate chip (Delivery's map) that does not hold the control is closed first, so its list never covers it */ await p.waitForTimeout(60); await el.evaluate(async (x) => { const g = x instanceof SVGElement && x.closest('.iso-n, .iso-p') ? x.closest('svg')?.querySelector('g.vp') : null; if (!g) return; let was = ''; for (let i = 0; i < 12; i++) { const now = (g.getAttribute('transform') || '') + getComputedStyle(g).transform; if (now === was) return; was = now; await new Promise((r) => setTimeout(r, 50)); } }).catch(() => {}); /* the model's pan ends before it is clicked: mid-pan, a neighbour's plate can lie over it on a slow runner */ api = 0; await p.evaluate(() => window.__ctl.arm());
          // a drawing's control (an isometric model: its model and its plate in one group) is clicked where it is on top, as a
          // person clicks it: the centre of its whole box may lie between the two, or in an arch's opening, on whatever stands behind
          const hit = await el.evaluate((x) => { if (!(x instanceof SVGElement)) return null; for (const c of [x, ...x.querySelectorAll('*')]) { const b = c.getBoundingClientRect(); if (!b.width || !b.height) continue; for (const [fx, fy] of [[.5, .5], [.5, .8], [.5, .2], [.2, .5], [.8, .5], [.3, .7], [.7, .7], [.3, .3], [.7, .3]]) { const px = b.x + b.width * fx, py = b.y + b.height * fy; const t = document.elementFromPoint(px, py); if (t && x.contains(t)) return { px, py }; } } return null; });
          if (hit) await p.mouse.click(hit.px, hit.py); else await el.click({ timeout: 2000 }); }
        dirty = true; await p.waitForTimeout(450);
        // the effect is judged once the page's work is done, by the one busy signal every walker waits on (paths-lib quick):
        // a control still busy (aria-busy) or a read still on its way (__pactoFactsBusy) has not answered yet, capped at 5 s
        // (crawl 18: a golden path's start read its template past 450 ms on a loaded runner and was judged by its focus alone)
        await settled();
        let fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true }));
        // a control whose answer waits on the engine (an action's dialog opens once its plan is read) is given longer on a
        // loaded runner before it counts as doing nothing
        const quiet = (f) => !f.nav && !f.tip && !f.text && !f.ctl && !f.scroll && !f.focus && !f.toast && !f.copied;
        if (quiet(fx) && !(await p.evaluate(() => window.__ctl.opened().length).catch(() => 0))) { await p.waitForTimeout(1500); fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true })); }
        // a click that asks the demo's simulated sign-in leaves for the identity provider on a live host and comes back:
        // the sign-in is answered, and the effect is what the person sees once back (the address it returns to only adds
        // the signed intent, which is no navigation of its own)
        if (!parent && await p.locator('#pacto-signin').isVisible().catch(() => false)) {
          await p.locator('#pacto-signin button.primary').click().catch(() => {}); await p.waitForTimeout(900);
          fx = await p.evaluate((t) => window.__ctl.fx(t), el).catch(() => ({ nav: true }));
          const unsigned = (h) => h.replace(/([?&])signed=[^&]*&?/, '$1').replace(/[?&]$/, '');
          const [h0, h1] = await p.evaluate(() => [window.__h0[0], location.hash]).catch(() => ['', '']);
          if (fx.nav && h0 && unsigned(h0) === unsigned(h1)) fx.nav = false;
        }
        // a control the baseline opens something with may open it once its plan is read: a loaded runner waits up to 3 s for it
        if (!fx.nav && OPENS[`${r.id}@${vp.w}`]?.[rec.key]?.opens) for (let i = 0; i < 12 && !(await p.evaluate(() => window.__ctl.opened().length).catch(() => 1)); i++) await p.waitForTimeout(250);
        const opened = !fx.nav && (await p.evaluate(() => window.__ctl.opened().length).catch(() => 0)) > 0;
        // a glossary term, an isometric model with no link (focusable as in the 3D copy) and a help button (the builder's
        // What is this?) answer hover and focus, before any click, with what they are: the term's sentence in the one
        // #gloss-tip, the model's card in its stage's .iso-tip, the help in the tooltip the button is described by
        if (!fx.tip) fx.tip = await el.evaluate((x) => (x.matches('dfn.term[data-term]') && x.getAttribute('aria-describedby') === 'gloss-tip' && !document.querySelector('#gloss-tip')?.hidden) ||
          (x.matches('g.iso-n') && !!x.closest('.iso-stage')?.querySelector('.iso-tip:not([hidden])')) ||
          (x.matches('button[aria-describedby]') && !!document.getElementById(x.getAttribute('aria-describedby'))?.matches('[role=tooltip]') && !!document.getElementById(x.getAttribute('aria-describedby')).checkVisibility())).catch(() => false);
        // a Copy button that says it copied did its job: "Copied the command" fails only an action that copies instead of acting
        const failToast = fx.toast && FAIL_TOAST.test(fx.toast) && !(/^Copy\b/.test(c.label || '') && /^Copied\b/.test(fx.toast)) ? fx.toast : '';
        const got = [fx.nav && 'nav', opened && 'open', fx.text && 'text', fx.ctl && 'ctl', fx.scroll && 'scroll', fx.focus && 'focus', fx.tip && 'tip', api && 'api', dl && 'download', pop && 'popup', (fx.toast && !failToast || fx.copied) && 'toast'].filter(Boolean);
        rec.eff = failToast && !got.some((g) => /nav|open|text|ctl|api|download|popup/.test(g)) ? 'fail-toast' : got.length ? got.join('+') : 'none';
        if (failToast) rec.toast = failToast;
        // a confirm inside an overlay reaches its signed end on the demo: the simulated sign-in is answered, the undo
        // window is waited out, and the toast or the view must say it signed, never that it could not (suite change 2);
        // a confirm that opens the next dialog is not the end yet
        const localEdit = rowEdit && !api && !fx.toast && !(await p.locator('#pacto-signin').isVisible().catch(() => false));
        if (parent && !TOKEN && !opened && !localEdit && CONFIRM.test(c.key) && !endSeen.has(rec.key)) { endSeen.add(rec.key); rec.end = await endState(p); }
        // what the click opened: its title, buttons and headings, its copy and layout; then one level down, its fields
        // and its buttons (a destructive confirm only on the demo, never on a live dashboard)
        if (!parent && opened) {
          // what it opened may still be reading (a dialog that plans before it shows its buttons): its controls are
          // listed once their count holds for two samples, so a loaded runner lists what a person sees
          for (let i = 0, last = -1, held = 0; i < 20 && held < 2; i++) { const n = await p.evaluate(() => window.__ctl.opened().some((o) => o.querySelector('[aria-busy="true"]')) ? -1 : window.__ctl.list(window.__ctl.opened()).length).catch(() => 0); held = n >= 0 && n === last ? held + 1 : 0; last = n; if (held < 2) await p.waitForTimeout(250); }
          rec.opens = await p.evaluate(() => window.__ctl.overlay(window.__ctl.opened()));
          // a form never opens on a validation refusal: before the person types anything, what it plans is what is published
          // (the Producer Upgrade once opened on "missing property 'version'")
          rec.early = await p.evaluate(() => window.__ctl.opened().flatMap((o) => [...o.querySelectorAll('[data-refusal][data-code]')]).map((x) => x.dataset.code).filter((c) => /^(ContractInvalid|ParameterRequired|ParameterOutOfRange|ArgumentInvalid)$/.test(c)).join(' ')).catch(() => '');
          await lintRoot(true, c.key);
          const kids = await p.evaluate(() => window.__ctl.list(window.__ctl.opened()).filter((c) => c.nth === 0 && c.kind !== 'link'));
          // a list of pick chips (Change owner's teams) is one control repeated: its first three stand for it, picked right
          // after the fields (a later Ask an agent or Close hides them), so two dozen chips never push the dialog's own
          // actions past the 16 exercised
          const chipOf = (k) => (/^(.*\.chips) > button\.chip\b/.exec(k.sel || '') || [])[1], seen = new Map();
          const few = (k) => { const g = chipOf(k); if (!g) return true; seen.set(g, (seen.get(g) || 0) + 1); return seen.get(g) <= 3; };
          const order = (k) => /text|select|slider|toggle/.test(k.kind) ? 0 : chipOf(k) ? 0.5 : /^button:(Close|Cancel|✕|×|Back)/.test(k.key) ? 2 : 1;
          for (const k of kids.filter((k) => !(TOKEN && /^button:(Delete|Retire|Remove|Withdraw|Deprecate|Approve|Confirm|Sign|Publish)/.test(k.key))).filter(few).sort((a, b) => order(a) - order(b)).slice(0, 16)) await exercise(k, c.key);
        }
      }
    } catch (e) {
      rec.err = e.message.split('\n')[0].slice(0, 120); dirty = true;
      // say why a click could not land: what covers the control's centre (any part of a drawer is the drawer), or that it
      // is off screen
      const why = await el.evaluate((x) => { const b = x.getBoundingClientRect(); if (b.bottom < 0 || b.top > innerHeight || b.right < 0 || b.left > innerWidth) return 'off screen'; const t = document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2); if (!t || x.contains(t) || t.contains(x)) return ''; if (t.closest('.drawer, .drawer-bg')) return 'covered by div.drawer'; const d = t.closest('[id]'); return 'covered by ' + t.tagName.toLowerCase() + (t.className && typeof t.className === 'string' ? '.' + t.className.split(' ')[0] : '') + (d ? ' in #' + d.id : ''); }).catch(() => '');
      if (why) rec.err = 'cannot click: ' + why;
    }
    p.off('download', ondl); ctx.off('page', onpop); results.push(rec);
  };
  for (const c of todo) await exercise(c);
  if (perr.length) results.push({ route: r.id, vp: vp.w, key: 'route:pageerror', kind: 'route', err: [...new Set(perr)].join(' | ').slice(0, 300) });
  if (cerr.length) results.push({ route: r.id, vp: vp.w, key: 'route:console', kind: 'route', err: [...new Set(cerr)].join(' | ').slice(0, 300) });
  if (rfail.length) results.push({ route: r.id, vp: vp.w, key: 'route:requestfailed', kind: 'route', err: [...new Set(rfail)].join(' | ').slice(0, 300) });
  await p.close();
}

const b = await chromium.launch();
const jobs = units;
async function worker(list) {
  for (const { r, vp } of list) {
    if (over()) { results.push({ route: r.id, vp: vp.w, key: 'route', kind: 'left' }); continue; }
    const ctx = await b.newContext({ viewport: { width: vp.w, height: vp.h }, acceptDownloads: true, ...(TOKEN ? { extraHTTPHeaders: { Authorization: `Bearer ${TOKEN}` } } : {}) });
    jobContext(ctx); await ctx.addInitScript(`window.__hrefNames = ${hrefNames}; window.__controlName = ${controlName};`); await ctx.addInitScript(PAGE_LIB);
    // a route load starts from the seed even when the page it leaves wrote a held action as it unloaded (kit/acting.ts
    // commitOnLeave): the demo's kept writes are dropped before boot.js reads them, on the loads that ask (crawlseed=1)
    await ctx.addInitScript(() => { if (location.search.includes('crawlseed=1')) try { localStorage.removeItem('pacto.demo.writes'); } catch { /* no storage */ } });
    await ctx.route(/^https?:\/\/(?!127\.0\.0\.1|localhost)/, (rt) => rt.abort()).catch(() => {}); // nothing leaves the host under test
    const t0 = Date.now(); try { await crawlRoute(ctx, r, vp); } catch (e) { results.push({ route: r.id, vp: vp.w, key: 'route:crash', kind: 'route', err: e.message.slice(0, 160) }); }
    await ctx.close(); console.log(`crawl: ${r.id}@${vp.w} took ${Math.round((Date.now() - t0) / 1000)}s (cost ${unitCost(OPENS, r.id, vp.w)})`); // the deal's cost against the time it took
  }
}
// the workers take the slice's route widths from one queue, the costliest first, so one heavy route never waits behind
// another on the same worker while the others stand idle
const queue = [...jobs].sort((x, y) => unitCost(OPENS, y.r.id, y.vp.w) - unitCost(OPENS, x.r.id, x.vp.w));
await Promise.all(Array.from({ length: P }, () => worker({ [Symbol.iterator]: () => ({ next: () => (queue.length ? { value: queue.shift(), done: false } : { done: true }) }) })));

// every distinct in-page link target draws a page (not the not-found answer) without a page error
{
  // the whole view text is judged, not only the heading; a target whose last segment is a hashed id is opened a second
  // time in a fresh browser context, so an id that changes on every boot of the engine fails
  // ponytail: one context reused for the first visit; a fresh one per hashed target (they are a few dozen)
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); jobContext(ctx); const p = await ctx.newPage();
  await ctx.route(/^https?:\/\/(?!127\.0\.0\.1|localhost)/, (rt) => rt.abort()).catch(() => {});
  const visit = async (pg, h) => { await pg.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}n=${Math.random()}${h}`, { timeout: 30000 }); await pg.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty') && (typeof window.__pactoServe === 'function' || typeof window.__pactoReady === 'undefined'); }, null, { timeout: 60000 }); const t = await pg.evaluate(() => (document.querySelector('main .view.on') || document.querySelector('#app'))?.innerText || ''); const m = t.match(NOT_THERE); return m ? 'not-found: ' + t.slice(Math.max(0, m.index - 20), m.index + 60).replace(/\s+/g, ' ') : 'draws'; };
  for (const [h, from] of linkTargets) {
    if (from.done) continue; // followed in its own boot (sameBoot)
    if (over()) { results.push({ route: from.route, vp: from.vp, key: 'link-target:' + h, kind: 'left', label: from.label, sel: from.sel }); continue; }
    const err = []; const on = (e) => err.push(e.message.slice(0, 100)); p.on('pageerror', on);
    const rec = { route: from.route, vp: from.vp, key: 'link-target:' + h, kind: 'link-target', label: from.label, sel: from.sel };
    try { rec.eff = await visit(p, h); if (rec.eff === 'draws' && /-[0-9a-f]{6,}$/.test(h)) { const c2 = await b.newContext({ viewport: { width: 1440, height: 900 } }); jobContext(c2); const eff2 = await visit(await c2.newPage(), h).catch((e) => 'none: ' + e.message.slice(0, 60)); await c2.close(); if (eff2 !== 'draws') rec.eff = 'unstable: on a second boot ' + eff2; } rec.err = err[0]; } catch (e) { rec.eff = 'none'; rec.err = e.message.slice(0, 100); }
    results.push(rec); p.off('pageerror', on);
  }
  await ctx.close();
}
// ---- the demo states (R6-39, RC72) ----
// every state the audit plan names opens from the one switch (?state=<name>, examples/demo/README.md) and draws a page a
// person can use: a heading or a state notice with its action, never a white page, a raw code or the default story. The
// first slice visits each on Home (stopped opens its decision page).
const DEMO_STATES = ['empty', 'loading', 'error', 'large', 'long', 'restricted', 'stopped'];
if (SH === 0 && !ONLY) {
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); jobContext(ctx);
  for (const st of DEMO_STATES) {
    const p = await ctx.newPage(); const err = []; p.on('pageerror', (e) => err.push(e.message.slice(0, 100)));
    const rec = { route: `state-${st}`, vp: 1440, key: `state:${st}`, kind: 'state' };
    try {
      await p.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}state=${st}&delay=4000&n=${Math.random().toString(36).slice(2)}#/`, { timeout: 30000 });
      // the page is judged once its reads end (kit/Waiting's [data-waiting] gone, the engine's start included): read at the
      // first heading, Home's h1 drew over the starting engine and an empty or failed state was judged before it came
      // (crawl 2026-12-31: state-error read no Try again); loading is judged while it waits
      await p.waitForFunction((loading) => loading ? !!document.querySelector('[data-waiting], main [aria-busy=true]') : !!document.querySelector('main h1, main h2, main .empty, main [role=alert]') && !document.querySelector('[data-waiting]'), st === 'loading', { timeout: st === 'large' ? 180000 : 60000, polling: 200 });
      const seen = await p.evaluate(() => ({ state: (window.__pactoFixture || {}).state || '', text: (document.querySelector('main') || document.body).innerText, alert: !!document.querySelector('[data-load-error] [data-load-error-act]'), empty: !!document.querySelector('main .empty'), hash: location.hash, waiting: !!document.querySelector('[data-waiting], main [aria-busy=true]') }));
      const why = seen.state !== st ? `the page opened state "${seen.state}"` : err.length ? `a page error: ${err[0]}`
        : st === 'error' && !seen.alert ? 'no "could not load" with Try again'
        : st === 'empty' && !seen.empty ? 'no empty state'
        : st === 'loading' && !seen.waiting ? 'no loading state'
        : st === 'stopped' && !/decisions\/[^/]+\/pay-agent-promote-expired/.test(seen.hash) ? 'not the stopped decision'
        : st !== 'error' && NOT_THERE.test(seen.text) ? 'a not-found or raw notice' : '';
      if (why) rec.err = why;
    } catch (e) { rec.err = e.message.slice(0, 120); }
    results.push(rec); await p.close();
  }
  await ctx.close();
}
await b.close();

// ---- compare with the baseline and judge ----
const MOCK = dropNotInChart(JSON.parse(fs.readFileSync(BASELINE, 'utf8')));
const fails = [];
const F = (x, expected, got) => fails.push({ route: x.route, vp: x.vp, key: x.key, sel: x.sel || '', label: x.label || '', expected, got });
// the baseline's control for a real key: the same key, or, where the crawler took a word of the real page for the fleet's
// data (a *: the demo's postgresql names a link on that page, the baseline's does not), the baseline key that word matches
const mockOf = (rk, key) => {
  const R = MOCK[rk]; if (!R || R[key] || !key.includes('*')) return R?.[key];
  const re = new RegExp('^' + key.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '\\S+') + '$');
  const k = Object.keys(R).find((c) => re.test(c));
  return k ? R[k] : undefined;
};
const realKeys = new Map(results.map((x) => [`${x.route}@${x.vp}|${x.key}`, x]));
for (const x of results) {
  if (x.kind === 'left') { F(x, `exercised inside the slice's time budget (JOB_TIMEOUT ${process.env.JOB_TIMEOUT} s)`, 'left: the slice ran out of time first'); continue; }
  if (x.kind === 'route') { F(x, x.key === 'route:reset' ? 'the route loads at the first try' : x.key === 'route:console' ? 'no console error' : x.key === 'route:requestfailed' ? 'no failed request' : 'the route loads without a page error', x.err); continue; }
  if (x.kind === 'state') { if (x.err) F(x, 'the demo state opens from its switch and draws a page a person can use', x.err); continue; }
  if (x.kind === 'lint') { F(x, 'copy a person can read (copy-lint.mjs ' + x.key.split('lint:').pop() + ')', x.err); continue; }
  if (x.kind === 'sibling') { F(x, 'every card has the controls most of its siblings have', x.err); continue; }
  if (x.end && x.end !== 'signed' && !x.end.startsWith('named: ')) F({ ...x, key: x.key + ' > end' }, 'the write reaches its signed end (Signed as, or the result it names)', x.end);
  if (x.kind === 'layout') { F(x, 'a layout with every text visible and in place', x.err); continue; }
  if (x.kind === 'link-target') { if (x.eff !== 'draws') F(x, `link ${x.key.slice(12)} opens a page`, x.err ? x.err + ' ' + x.eff : x.eff); continue; }
  if (x.early) F({ ...x, key: x.key + ' > early-refusal' }, 'a dialog opens with no validation refusal before any input', x.early);
  const m = mockOf(`${x.route}@${x.vp}`, x.key);
  // a link to the page it is on does nothing; where the baseline's same link navigates, that is a finding
  if (x.eff === 'self' && m && /nav/.test(m.eff)) { F(x, `navigation (the baseline: ${m.eff})`, 'a link to the current page'); continue; }
  if (x.eff === 'fail-toast') { F(x, m ? `an effect (the baseline: ${m.eff})` : 'an observable effect', `a failure toast: "${x.toast}"`); continue; }
  // the baseline itself could not exercise this control, or it did nothing there either: same behaviour, no finding
  if (m && (m.eff === 'error' || m.eff === 'none') && (x.err || x.eff === 'none')) continue;
  // a control under an overlay the route itself opens (the drill of home-drill, the accept drawer) is not reachable by
  // design while that overlay is open; a row re-rendered between listing and exercising is not a finding either
  if (x.err && UNREACHABLE.test(x.err)) continue;
  if (x.err) { F(x, 'the control can be exercised', x.err); continue; }
  if (x.eff === 'none') F(x, m ? `an effect (the baseline: ${m.eff})` : 'an observable effect', /text|select|slider|toggle/.test(x.kind) ? 'the value does not change' : 'nothing happened');
  if (m?.suggest && !x.suggest) F(x, 'suggestions when a prefix is typed (the baseline suggests)', 'no suggestions');
}
// a field the baseline edits on this route must exist and edit on the page; "the N consumer(s)" counts the fleet's
// data, so the plural follows the count (asym.mjs counts)
// a ladder's step select and an environment's find box are named by the ladder or the environment ("Add an environment to
// edge" on the baseline, "Add an environment to test → prod" on the demo): the fleet's names, one field (asym.mjs folds them to <env>)
const counts = (k) => k.replace(/# (change|target|consumer)s\b/g, '# $1').replace(/^(select:Add an environment to |text:Find a target or environment in ).+$/, '$1<env>')
  // a cluster's install checkbox and a cloud identity's binding name the fleet's clusters: the baseline's hub, the demo's production
  .replace(/^toggle:[a-z0-9*-]+ \(control plane\)$/, 'toggle:<hub> (control plane)').replace(/^select:(\S+) on \S+ binds to$/, 'select:$1 on <cluster> binds to');
// both labels were cut at 48 characters, so the plural the fold removed lets one more character in: compare the shorter
const sameField = (a, b) => { const x = counts(a), y = counts(b); return x === y || (a.length >= 48 && b.length >= 48 && x.slice(0, 46) === y.slice(0, 46)); };
// an offering request's values form names each field by the offering's parameter, the fleet's data (asym.mjs PARAMS): the
// baseline's parameter field is there when the page edits a parameter field of the same kind
const PARAMS = /^(offering-create)$/, param = (k) => /^(text|select|toggle):[A-Za-z][\w.]*(\.\*)?$/.test(k) && k !== 'text:svc';
const sameParam = (rid, a, b) => PARAMS.test(rid) && param(a) && param(b) && a.split(':')[0] === b.split(':')[0];
// a route width the budget cut short is judged by what it exercised: its unreached fields are left records, not missing
const cut = new Set(results.filter((x) => x.kind === 'left').map((x) => `${x.route}@${x.vp}`));
for (const { r, vp } of units.filter(({ r, vp }) => !cut.has(`${r.id}@${vp.w}`))) { const said = new Set(); for (const [key, m] of Object.entries(MOCK[`${r.id}@${vp.w}`] || {})) {
  if (!/^(text|select|slider|toggle)$/.test(m.kind) || !m.editable) continue;
  const leaf = key.split(' > ').pop(); // a dialog field is the same field whatever the label of the button that opened it
  if (said.has(key)) continue; said.add(key); // each baseline field is its own finding (one DEFECTS.md row each)
  if (!realKeys.has(`${r.id}@${vp.w}|${key}`) && !results.some((x) => x.route === r.id && x.vp === vp.w && (sameField(x.key.split(' > ').pop(), leaf) || (x.editable && sameParam(r.id, leaf, x.key.split(' > ').pop()))))) F({ route: r.id, vp: vp.w, key }, `the field ${key} (editable on the baseline)`, 'missing');
} }
const fid = (f) => `${f.route}@${f.vp} ${f.key}`;
const known = (f) => KNOWN.find((k) => new RegExp(k.match).test(fid(f)) && (!k.got || new RegExp(k.got).test(f.got)));
let hard = 0; const hitKnown = new Set();
for (const f of fails) { const k = known(f); if (k) { hitKnown.add(k); console.log(`${k.defect ? 'XFAIL ' + k.defect : 'COVERED ' + k.spec} ${f.route} ${f.vp} ${f.sel} "${f.label}": expected ${f.expected}, got ${f.got}`); } else { hard++; console.log(`FAIL ${f.route} ${f.vp} ${f.sel} "${f.label}" [${f.key}]: expected ${f.expected}, got ${f.got}`); } }
for (const k of KNOWN) if (!hitKnown.has(k) && routes.some((r) => VPS.some((vp) => !cut.has(`${r.id}@${vp.w}`) && new RegExp(routeOf(k.match)).test(`${r.id}@${vp.w}`)))) console.log(`FIXED? ${k.defect || k.spec} (${k.match}) did not fail in this slice: delete its known-defects.yaml entry once every slice agrees`);
fs.writeFileSync(OUT, JSON.stringify({ results, fails }, null, 1));
const ex = results.filter((x) => x.eff && !/disabled|current|self/.test(x.eff)).length;
const left = results.filter((x) => x.kind === 'left');
if (left.length) console.log(`crawl: the time budget (JOB_TIMEOUT ${process.env.JOB_TIMEOUT} s) left ${left.length} controls, link targets or route widths unexercised, on ${[...cut].join(', ')}`);
console.log(`crawl: ${hard ? 'FAILS ' + hard : 'ALL PASS'} (${results.length} controls, ${ex} exercised, ${linkTargets.size} link targets, ${routes.length} routes, ${units.length} route widths; ${fails.length - hard} expected failures)`);
process.exit(hard ? 1 : 0);
