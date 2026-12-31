// path-graph (unified audit plan, amendments 2026-12-17 and 2026-12-18: every path is covered, as EDGE coverage). A
// state-machine walker generated from the DOM over every wizard, drawer and builder flow: it takes every transition a
// reader has, once. A transition (an edge) is a control of a state: every tab, radio and pick card, mode switch, select
// (another value), fold, primary (also with nothing chosen), secondary action and link, and a fill of the empty fields.
// A state's signature is its route plus the set of kinds of the chosen controls, never their values: picking one card or
// another of a group lands on the same state, so alike picks collapse while each card is still an edge of its own.
// Every edge is taken once in each mode: ?live=0 and live, after the data settled (the whole graph) and before it settled
// (the first screen's edges, on a fresh document each, the only moment a click can race the load). An edge is taken where
// the page stands when it is on the edge's state, else on the state opened by its address (its hash) when that lands on the
// same signature, else replayed from its seed along the path that first reached its state. Every leaf is judged: a next step (a new or a known state,
// or a page outside the flow), done, a view that changed in place, or a disabled control that says why. A leaf fails when
// a click shows an error, does nothing, raises a page error, or lands on a state with a raw refusal code or a dead-end
// notice (vqa-detect.js raw-code and dead-end, read after every interaction).
// No caps: an edge that could not be taken (its replay lost the control, or the part ran out of its time, JOB_TIMEOUT less five minutes) is
// an unvisited edge, listed in paths.txt, and the job fails while any is left ("# unvisited edges: 0" is the pass). In CI
// (PG_MERGE=1) an edge a part left is judged over every part that ran instead: an edge is a (mode, signature × control)
// pair, the same on every part, and paths-merge.mjs fails on any edge no part took.
// Seeds: the starts of wizard-walk.mjs, the flow routes of route-map.yaml and extra-routes.yaml, and every flow link the
// Build, Offerings and Data sources pages draw. Two seeds of one flow (a golden path or offering by another name) share
// their states (ROUTE folds the name), so the second walks only what the first did not reach.
// A part takes its (flow, mode) pairs from parts() in paths-lib.mjs (SHARD=i/n) and walks each whole on PG_WALKERS pages
// that share its queue of edges, so a product change never leaves a stale slice behind. A control's key folds the item it
// acts on (named() in SENSE), so a flow's edges stay bounded by its controls, not by the catalog it lists. The parts that
// walk one family of flows in one mode walk one graph (the Path to production seeds converge on about 3900 edges a mode,
// past what a live walk takes in a part's time on a four-core runner): each edge has one owner among the running parts of
// that family (PG_PEERS, paths-merge.mjs owner()), which takes it before the edges it does not own, so what one part
// leaves at its deadline another has taken.
// Output: ART/paths.txt (paths-<i>of<n>.txt per part): every transition and its outcome, the unvisited edges and the
// failing leaves, then the expected-red verdict over the failing leaves (known-defects.yaml jobs:); and
// paths-edges-<i>of<n>.tsv, every edge the part registered and whether it took it, for the merge, and paths-left-<i>of<n>.jsonl,
// every edge it left with the seed and path that reach it, for the re-deal. The record is always written: at the end, or by
// a watchdog GRACE seconds after the deadline when a step hung (paths-merge.mjs MARGIN, GRACE), its edges not taken as late.
// PG_REDEAL=<jsonl> (the re-deal job): walk only those edges, each from its seed along its path, registering no new ones;
// the record is paths-edges-redeal.tsv, part 0.
// Usage: BASE=... SERVE=... node e2e-functional/path-graph.mjs   SHARD=i/n MODES=settled0,settled1,early0,early1 PG_ONLY=<seed substr> (run.sh exports ONLY, its own job filter)
import fs from 'fs';
import os from 'os';
import path from 'path';
import * as ENV from './env.mjs';
import { browser, pool, finish, routes, shardOf, parts, FLOW, KD } from './paths-lib.mjs';
import { owner, record, leftEntry, MARGIN, GRACE } from './paths-merge.mjs';

const MODES = (process.env.MODES || 'settled0,settled1,early0,early1').split(',');
const [SH, SN] = shardOf();
const DEADLINE = Date.now() + ((+process.env.JOB_TIMEOUT || 3300) - MARGIN) * 1000; // a part's wall clock, five minutes inside run.sh's job cap (its one time budget) so the part writes paths.txt before the cap: what is left then stays unvisited, and fails
// a hash inside a flow (FLOW): the walker keeps expanding it; any other hash is a leaf that left the flow (next step)
// (a declare walk is done once it declared: Declare's signed write comes back to its page with declared=, and what that page
// shows then is the service's or the catalog's, with its own view toggles, not the flow's)
const DONE_H = /step=done|step=[5-7]\b|js=|[?&](signed|declared)=/i;
// a state's route: the hash path with an entity's name folded where a flow is the same for every entity (a golden path's or
// offering's create flow, a service's builder: its Other services open the same builder on each of 120 services), and the query's keys with the values of the keys that pick a screen (step, goal, tab, mode,
// view, lens); every other value (a pick, a name, a cluster) is the reader's choice, not another screen
const ROUTE = (h) => { const [p, q = ''] = h.replace(/^#/, '').split('?'); const keep = /^(step|goal|tab|mode|view|lens|focus)$/;
  const qs = q.split('&').filter(Boolean).map((kv) => { const [k, v = ''] = kv.split('='); return k === 'n' ? '' : keep.test(k) ? `${k}=${k === 'focus' ? decodeURIComponent(v).split(/[:%]/)[0] : v}` : k; }).filter(Boolean).sort();
  return p.replace(/^\/(golden-paths|offerings)\/[^/]+\//, '/$1/*/').replace(/^\/(services|build\/service)\/[^/]+/, '/$1/*') + (qs.length ? '?' + qs.join('&') : ''); };

// ---- seeds ----
const ww = fs.readFileSync(path.join(ENV.HERE, 'wizard-walk.mjs'), 'utf8');
const seeds = new Map(); const addSeed = (h, from) => { h = h.replace(/[?&]n=[a-z0-9]+/, ''); if (!seeds.has(h)) seeds.set(h, from); };
for (const m of ww.matchAll(/'(#\/[^']+)'/g)) if (FLOW.test(m[1]) || /\/build\/(offer|path)/.test(m[1])) addSeed(m[1], 'wizard-walk W[]');
for (const r of routes()) if (FLOW.test(r.hash)) addSeed(r.hash, `route ${r.id}`);

// ---- in-page: the state and its actions (serialised into the page) ----
const SENSE = () => {
  const vis = (x) => x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const sign = document.querySelector('#pacto-signin'); const signOn = sign && vis(sign.querySelector('button.primary') || sign);
  // the dialog on top: the one that holds the focus (a leave guard opens over a review), else the last one drawn
  const dlgs = [...document.querySelectorAll('#dlg-root .dlg, #dlg-root [role=dialog], dialog[open], .drawer.on, .drw.on, [role=dialog]:not([hidden])')].filter((d) => vis(d) && !d.closest('#pacto-signin'));
  const dlg = dlgs.find((d) => d.contains(document.activeElement)) || dlgs.pop();
  const root = dlg || document.querySelector('main .view.on') || document.querySelector('main') || document.querySelector('#app');
  // a Chain's blocks and referrers (.ch-blk, .ch-ref) are the Audit log's live records: the newest ones a boot draws are not
  // the next boot's, so their replay cannot reach the same one (the crawl reads them by presence, asym.mjs)
  // Which service's Continue your new service (data-cb-resume) offers a draft an earlier branch of the walk left in the
  // browser: a replay from a clean browser has none (the journeys continue one, cold-test-regressions-r16-builder.spec.ts)
  // the Code button (.code-btn) shows the raw text behind plain words: no flow step. A notice that keeps its code for tools
  // (data-code on a refusal's line) is walked like any other, so its way forward (Change it, Go to step) is an edge too
  const SKIP = '.ph, .crumb, nav[aria-label=Breadcrumb], .crumbs, #side, header.topbar, .code-btn, .apb, .ap, .agent-prompt, [download], .mt-map, canvas, svg, .cv, pre, .dd-native, #toast, .ch-blk, .ch-ref, [data-cb-resume]';
  const label = (x) => (x.getAttribute('aria-label') || (x.labels && x.labels[0] && x.labels[0].textContent) || x.textContent || x.getAttribute('title') || x.getAttribute('name') || '').trim().replace(/\s+/g, ' ').slice(0, 50);
  const own = (x) => [...x.attributes].filter((a) => a.name.startsWith('data-') && !/^data-(v|vqa|tip|sweep|dd)/.test(a.name));
  const data = (x) => own(x).map((a) => a.name + '=' + a.value).sort().join(' ');
  // a control's name in its key folds the item it acts on (its data values and every kebab-case name): "Edit api-gateway"
  // and "Edit fraud" are one control of the state, as picking one card or another is one state (amendment 2026-12-18).
  // Without it, every service of a 120-service catalog brought its own Call, Edit and uses controls into the same state,
  // and each of those its own, so the builder's edges grew with the catalog and no part took them in its time. A pick card
  // (a choice, a palette or start card) keeps its name: each card is still an edge of its own
  const pick = (x, k) => k === 'choice' || own(x).some((a) => /^data-(cb-(pal|palsvc|gp|start)|cfpick|cftab)$/.test(a.name));
  const named = (x, k, t) => { if (pick(x, k)) return t; const vs = [...new Set(own(x).flatMap((a) => a.value.split(/\s+/)).filter((v) => v.length > 2 && !/^[\d.#]+$/.test(v)))].sort((a, b) => b.length - a.length);
    for (const v of vs) t = t.replace(new RegExp('(^|[^\\w-])' + v.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&') + '(?![\\w-])', 'g'), '$1*'); return t.replace(/\b[a-z0-9]+(?:-[a-z0-9]+)+\b/g, '*'); };
  const labelFull = (x) => (x.getAttribute('aria-label') || (x.labels && x.labels[0] && x.labels[0].textContent) || x.textContent || x.getAttribute('title') || x.getAttribute('name') || '').trim().replace(/\s+/g, ' ');
  const kindOf = (x) => {
    if (x.tagName === 'SELECT') return 'select';
    if (x.tagName === 'SUMMARY') return 'fold';
    if (x.getAttribute('role') === 'tab') return 'tab';
    if (x.matches('[role=radio], input[type=radio], input[type=checkbox], [role=checkbox], [role=switch], [aria-pressed], [data-cfpick], [data-cftab], .dcard.pick, .cf-card-b, [role=radiogroup] button, [role=option]')) return 'choice';
    if (x.matches('.primary, [data-cfnext], [data-cfpublish], [data-next], [data-cinext]')) return 'primary';
    if (x.tagName === 'A' && !x.classList.contains('btn')) return 'link';
    return 'secondary';
  };
  const on = (x) => x.getAttribute('aria-selected') === 'true' || x.getAttribute('aria-checked') === 'true' || x.getAttribute('aria-pressed') === 'true' || x.checked === true || x.classList.contains('on') || !!x.closest('.cf-card.on');
  // a busy control (kit/Act busy: aria-disabled with aria-busy) is no disabled one: it keeps the click and acts once its
  // read lands (R4-13 first click acts), so an early walk that meets it mid-read clicks it instead of failing it
  const dis = (x) => x.disabled || (x.getAttribute('aria-disabled') === 'true' && !(x.tagName === 'BUTTON' && x.getAttribute('aria-busy') === 'true')) || !!x.closest('fieldset:disabled');
  // why a disabled control is disabled: its described-by text, its title, or a reason line in the same form
  const why = (x) => { const ids = (x.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean); const t = ids.map((i) => document.getElementById(i)).filter((e) => e && (vis(e) || e.closest('[role=tooltip]'))).map((e) => e.textContent.trim()).join(' ').trim();
    if (t) return t; if ((x.getAttribute('title') || '').trim()) return x.getAttribute('title').trim();
    const host = x.closest('.actions, .cf-nav, .flow-nav, form, section, .dlg') || x.parentElement; const near = host && [...host.querySelectorAll('.why, .blocked, .reason, .cf-gatenote, [role=status], .more, small')].find((e) => vis(e) && e.textContent.trim().length > 8 && !e.contains(x));
    return near ? near.textContent.trim() : ''; };
  const els = [...root.querySelectorAll('button, a[href], select, summary, input[type=radio], input[type=checkbox], [role=tab], [role=radio], [role=checkbox], [role=switch], [role=option]')].filter((x) => vis(x) && !x.closest(SKIP) && !(x.tagName === 'A' && /^(https?:|mailto:)/.test(x.getAttribute('href') || '')) && !(x.getAttribute('aria-current') && x.getAttribute('aria-current') !== 'false') && !(x.tagName === 'A' && x.getAttribute('href') === location.hash) /* the step, tab or object the reader is on */ && !/^(Copy|Download|Fit|Zoom|Show the|Hide the|Ask an agent)/i.test(label(x)));
  const seen = new Map(); const acts = []; const gids = new Map();
  // Services to call (the builder palette's [data-cb-palsvc] rows, the fleet's services): one control, a copy per service,
  // keyed alike, so the walk takes it as one edge whose copies all place a service the same way onto the same state
  // signature (route and control kinds), as the crawl folds such rows into <data rows>; paths.txt says how many folded
  const ALIKE = (x) => x.matches('[data-cb-palsvc]:not([data-cb-gw])') ? 'a service to call (one of the fleet\'s services)' : '';
  for (const x of els) { const k = kindOf(x); const key = (k + '|' + (ALIKE(x) || named(x, k, labelFull(x)).slice(0, 50)) + '|' + (ALIKE(x) ? '' : named(x, k, data(x)))).replace(/\b(?=[0-9a-f]*\d)[0-9a-f]{6,}\b/g, '#').replace(/\d+/g, '#'); /* counts load late, and a generated name's hex suffix (preview-c23245b3) is new on every run: a key never holds one */ const nth = seen.get(key) || 0; seen.set(key, nth + 1);
    // a group of alike choices: the same parent and the same tag and class
    const grp = k === 'choice' || k === 'tab' ? (x.closest('[role=radiogroup], [role=tablist], ul, .cf-cards, .cf-own2, fieldset') || x.parentElement) : null;
    acts.push({ key, nth, dk: data(x) ? k + '|' + data(x) : '', kind: k, label: label(x), dis: dis(x), on: on(x), why: dis(x) ? why(x) : '', href: x.getAttribute('href') || '', grp: grp ? (gids.get(grp) ?? gids.set(grp, gids.size).get(grp)) : -1, opts: k === 'select' ? [...x.options].filter((o) => o.value && !o.disabled).map((o) => o.value) : null, val: k === 'select' ? x.value : '' }); }
  const keep = acts; const dropped = 0;
  const fields = [...root.querySelectorAll('input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=search]), textarea')].filter((x) => vis(x) && !x.readOnly && !x.disabled && !x.closest(SKIP) && !x.value);
  const errSel = '.ferr:not([hidden]), .cf-block, [role=alert], .callout.err, .err-msg, .fld-err';
  const errors = [...document.querySelectorAll(errSel)].filter((e) => vis(e) && e.textContent.trim()).map((e) => e.textContent.trim().replace(/\s+/g, ' ').slice(0, 120));
  // a value not given yet, said as a hint (kit/validation pristine: role=status data-pending) until its action is pressed
  const hints = [...document.querySelectorAll('[data-pending]')].filter((e) => vis(e) && e.textContent.trim()).map((e) => e.textContent.trim().replace(/\s+/g, ' ').slice(0, 120));
  const head = (dlg?.querySelector('h1, h2, h3, header, .dlg-h') || document.querySelector('#cf-h, main h2, main h1'))?.textContent.trim().replace(/\s+/g, ' ').slice(0, 60) || '';
  // the kinds of the chosen controls, never their values (amendment 2026-12-18): picking one card or another of a group is
  // the same state; a select counts once it holds a value, a field once it holds text
  const kinds = new Set(acts.filter((a) => a.on).map((a) => a.kind)); if (acts.some((a) => a.kind === 'select' && a.val)) kinds.add('select');
  if ([...root.querySelectorAll('input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=search]), textarea')].some((x) => vis(x) && !x.readOnly && !x.disabled && x.value)) kinds.add('field');
  const hash = location.hash.replace(/([?&])n=[a-z0-9]+&?/, '$1').replace(/[?&]$/, '');
  const done = DONE(hash) || !!document.querySelector('#app .peak, #app .del-st, #app .stamp.ok, #app .cf-done');
  // fp: the whole concrete state (every control, on or not, and the empty fields), so a soft reset that kept a choice the
  // flow holds in memory is told from a fresh start
  const fp = [hash, ...acts.map((a) => a.key + (a.on ? '*' : '') + (a.dis ? '!' : '') + (a.val ? '=' + a.val : '')), fields.length].join('|');
  return { hash, fp, sig: [ROUTE(hash), dlg ? 'dialog' : 'page', [...kinds].sort().join('+') || 'nothing chosen'].join(' # '), head, dlg: !!dlg, sign: !!signOn, acts: keep, dropped, nActs: acts.length, fields: fields.length, errors, hints, check: !!dlg?.querySelector('.del-steps'), done, vals: [...root.querySelectorAll('input:not([type=hidden]):not([type=radio]):not([type=checkbox]), textarea')].map((x) => x.value).join('\u0000').split('').reduce((h, c) => (h * 31 + c.charCodeAt(0)) | 0, 0), /* the typed values' hash: a fill that kept its values changed the page even where a list draws a new empty row, so the empty count stays */ toast: (document.querySelector('#toast')?.innerText || '').trim().slice(0, 200), text: [...(root.innerText || '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) | 0, 0) }; // the text's hash: a line that names another draft keeps its length
};
const DONE_SRC = `const DONE = (h) => ${DONE_H}.test(h); const ROUTE = ${ROUTE.toString()};`;
// ---- one action on a page: true when it was applied ----
async function apply(p, a) {
  p.lastEl = null;
  if (a.kind === 'fill') { await p.evaluate(() => { const vis = (x) => x.checkVisibility?.() && x.getBoundingClientRect().width > 0;
    const V = { name: 'walk-pg', version: '9.9.9', owner: 'payments', ownRef: 'bitnami/redis:19.0.1', gpRef: 'default/springboot-service' };
    for (const x of document.querySelectorAll('main input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=search]), main textarea, #dlg-root input:not([type=hidden]):not([type=radio]):not([type=checkbox]), #dlg-root textarea')) {
      if (!vis(x) || x.readOnly || x.disabled || x.value) continue; const k = x.dataset.cff || x.name || ''; const v = V[k] || (x.type === 'number' ? '1' : x.type === 'email' ? 'walk@acme.example' : x.type === 'url' ? 'https://example.com' : 'walk-x');
      const set = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(x), 'value').set; set.call(x, v); x.dispatchEvent(new Event('input', { bubbles: true })); x.dispatchEvent(new Event('change', { bubbles: true })); x.dispatchEvent(new Event('blur', { bubbles: true })); } }); return true; }
  if (a.kind === 'signin') { await p.locator('#pacto-signin button.primary').first().click({ timeout: 4000 }); return true; }
  if (a.kind === 'goto') { if (await p.writes()) await p.open(a.hash); else await p.soft(a.hash); return true; }
  // by its key; else by its data-* identity, when its label names a state that changed since (a pick "Already in your catalog")
  const h = await p.evaluateHandle(({ key, nth, dk }) => { const st = window.__pgLast; if (!st) return null; /* an alike control's copy by its own identity first: a replay places the same service, so the controls named after it are there again */ if (dk && /\|a service to call /.test(key)) { const d = st.filter((x) => x.dk === dk); if (d.length === 1) return d[0].el; } const c = st.filter((x) => x.k === key); if (c[nth]) return c[nth].el; if (nth && c.length) return c[c.length - 1].el; /* a list a live read draws shorter: its last copy of the same control stands in */ const d = dk ? st.filter((x) => x.dk === dk) : []; return d.length === 1 ? d[0].el : null; }, a);
  const el = h.asElement(); if (!el) return false; p.lastEl = el;
  if (a.kind === 'select') { await el.evaluate((s, v) => { s.value = v; s.dispatchEvent(new Event('input', { bubbles: true })); s.dispatchEvent(new Event('change', { bubbles: true })); }, a.opt); return true; }
  const t0 = Date.now(); let k = 'click';
  await el.scrollIntoViewIfNeeded({ timeout: 2000 }).catch(() => {});
  await el.click({ timeout: 4000 }).catch(async () => { k = 'click-fallback'; await el.evaluate((x) => x.click()); });
  tally(k, Date.now() - t0); return true;
}
// stable(p): the state once two reads 300 ms apart agree (at most 2 s): a list a late read collapses (a pick that folds its
// cards) is no state whose controls a replay could find again
const stable = async (p) => { let a = await senseKeep(p).catch(() => null); for (let i = 0; i < 6; i++) { await p.waitForTimeout(300); const b = await senseKeep(p).catch(() => null); if (!a || !b || a.fp === b.fp) return b || a; a = b; } return a; };
// the sense with the elements it saw kept in the page (window.__pgLast), so apply() finds the nth of a key
const senseKeep = (p) => p.evaluate(`(() => { ${DONE_SRC} const S = (${SENSE.toString().replace('acts.push({ key, nth,', 'window.__pgLast.push({ k: key, dk: data(x) ? k + "|" + data(x) : "", el: x }); acts.push({ key, nth,').replace('const seen = new Map(); const acts = [];', 'const seen = new Map(); const acts = []; window.__pgLast = [];')}); return S(); })()`);

// ---- the walk: every edge of every state a seed reaches, in one mode ----
const lines = []; if (process.env.PG_TRACE) { const push = lines.push.bind(lines); lines.push = (...x) => { for (const l of x) process.stderr.write(l + '\n'); return push(...x); }; } /* PG_TRACE=1: every transition as it happens */
const FAILS = new Map(); let transitions = 0;
// the edges of each mode, shared by the seeds of this part: the walker that first sees an edge owns it and takes it
const EDGES = new Map(); const edgesOf = (mode) => EDGES.get(mode) || EDGES.set(mode, new Map()).get(mode);
const desc = (a) => a.kind === 'fill' ? 'fill empty fields' : a.kind === 'signin' ? 'sign in' : a.kind === 'goto' ? `open ${a.hash}` : `${a.kind} "${a.label}"${a.opt ? ' = ' + a.opt : ''}${a.nth ? ' #' + (a.nth + 1) : ''}`;
// the actions of a state: a sign-in alone; else every control (a select: another value than it holds), and one fill when
// fields are empty. A choice or tab already on is no transition.
// a state offers action a: a fill or a sign-in always, a control once its nth copy is drawn; loose, once any copy is,
// after the waits, for a live list that draws fewer (apply() then takes its last copy)
const has = (s, a, loose) => (a.kind === 'fill' ? s.fields > 0 : a.kind === 'signin') /* a fill only where a field is empty: a state of one signature may hold its fields filled (a draft opened by its address) */ || a.kind === 'goto' || s.acts.filter((x) => x.key === a.key).length > (loose ? 0 : a.nth || 0) || (!!a.dk && s.acts.filter((x) => x.dk === a.dk).length === 1);
// the copy of a's control this state draws (its nth, else its last), and whether it is drawn as a was: enabled or not and
// chosen or not. A state of the same signature opened by its address (or stood on) may draw the control disabled or already
// chosen (a fresh flow's defaults): pressing it there is another edge than the one registered
const copyOf = (s, a) => { const c = s.acts.filter((x) => x.key === a.key); return c[a.nth || 0] || c[c.length - 1] || null; };
const drawnAs = (s, a) => { const c = copyOf(s, a); return !c || (c.dis === a.dis && c.on === a.on); };
const actsOf = (s) => { if (s.sign) return [{ kind: 'signin', key: 'signin', nth: 0, label: 'Sign in' }];
  const out = []; for (const a of s.acts) { if (a.kind === 'select') { const o = (a.opts || []).find((v) => v !== a.val); if (o) out.push({ ...a, opt: o }); continue; } if ((a.kind === 'choice' || a.kind === 'tab') && a.on) continue; out.push(a); }
  if (s.fields) out.push({ kind: 'fill', key: 'fill', nth: 0, label: 'fill' }); return out; };
const REDEAL = process.env.PG_REDEAL ? fs.readFileSync(process.env.PG_REDEAL, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : null;
async function walk(B, seed, mode) {
  const live = mode.endsWith('1'); const early = mode.startsWith('early'); const tag = `${live ? 'live' : 'live=0'} ${early ? 'early' : 'settled'}`;
  // the edges this part owns among the parts walking this family of flows in this mode (paths-merge.mjs): taken before
  // the rest, so what a part leaves at its deadline is another part's to take
  const peers = peersOf(seed, mode), owns = (x) => peers.length < 2 || owner(`${mode}|${x.k}`, peers) === SH + 1;
  const E = edgesOf(mode); const mine = []; let states = 0;
  // a re-deal walks the edges it was given (the parts' leftovers), and only them
  if (REDEAL) for (const x of REDEAL) if (x.seed === seed && x.m === mode && !E.has(x.k)) { const e = { ...x, st: 'todo' }; delete e.m; E.set(e.k, e); mine.push(e); } let softMiss = 0; let softHit = 0; let reused = 0; let jumped = 0;
  // a state's address is its key where the app keeps the state in it: the walker opens the edge's state by its hash (the same
  // document by p.soft, a fresh one after a write) and takes the edge there when the page lands on the same signature and
  // draws the control, instead of replaying the whole path to it (a settled builder or Path to production walk replayed 5.6
  // clicks an edge on average and ran out of its part's time). A state whose address does not hold it (a draft kept in
  // sessionStorage, a typed field, an open dialog) misses; after JUMP_MISS misses with no hit its edges replay from the seed
  // straight away. Counted by the state's signature, not its route: a route's page opens by its address while its dialogs
  // and typed fields never do, and counted by route they kept trying (239 misses beside 385 hits in a 15-minute part)
  const jumps = new Map(); const JUMP_MISS = 3;
  const PK = (pth) => pth.map(desc).join(' > '); // a path's key: where a walker's page stands
  // the refusals each fill of this mode drew for the walker's own values (by the fill's path key): the same refusal shown
  // again later on that path (a step left and come back to, its values kept in the address) is still the fill's answer
  const fillErrs = new Map();
  const sigCount = new Map(); // how often each state signature brought controls not seen at it before
  const F = (where, what) => { const [pth, hash = ''] = where.split(' @ '); const own = /^(raw-code|dead-end): /.test(what); const k = `${tag} | ${ROUTE(hash)} | ${own ? '' : pth.split(' > ').pop() + ' | '}${what}`;
    if (!FAILS.has(k)) FAILS.set(k, `${k} | via ${seed} ${pth}`); };
  const SOFT = !early; // before the data settles is a cold start: a fresh document every time
  // a walker: one page with its own start state; PG_WALKERS of them take the walk's edges from one queue, so a big flow
  // runs on as many pages as the part gives it
  const walker = async () => { const p = prof(await B.page({ live })); let start = null;
  const replay = async (pth, fresh0 = false, slow = false) => { let fresh = fresh0 || !start || !SOFT;
    if (!fresh && (await p.writes())) { fresh = true; softMiss++; } /* the last walk wrote to the engine: its registry is no longer the seed's */
    if (!fresh) { await p.soft(seed); let s0 = await senseKeep(p).catch(() => null); if (s0 && s0.fp !== start) { await p.settle(); s0 = await stable(p); } /* a page that reads its data again after the reset: its start once it stands still */ if (!s0 || s0.fp !== start) { if (softMiss < 3) { const a = new Set(start.split('|')), b = new Set((s0?.fp ?? '').split('|')); lines.push(`${seed} | ${tag} | (soft reset) | the start differs: +${[...b].filter((x) => !a.has(x)).slice(0, 4).join(', ')} -${[...a].filter((x) => !b.has(x)).slice(0, 4).join(', ')}`.slice(0, 400)); } fresh = true; softMiss++; } else softHit++; }
    if (fresh) { await p.open(seed, { early }); if (!early && (!start || (await senseKeep(p).catch(() => null))?.fp !== start)) await p.settle(); /* open() settled already: a start that matches needs no second wait */ if (!start) start = (await senseKeep(p)).fp; }
    // each step of the path waits for its control as the edge's own does (a control a late read draws), so a heavy flow's
    // replay never loses its way on a control that was only still drawing
    for (const a of pth) { let s = await senseKeep(p).catch(() => null); for (let w = 0; w < (slow ? 20 : 8) && !(s && has(s, a)); w++) { await p.waitForTimeout(400); s = await senseKeep(p).catch(() => null); } if (!(await apply(p, a))) return false; await p.quick(); if (slow) await p.settle(); } return true; }; /* slow: the last try lets every step's reads settle, for a runner under load */
  // register the edges of a state reached along pth that no walker of this mode owns yet
  const seen = async (s, pth) => { const where = pth.map(desc).join(' > ') || '(start)';
    for (const f of await p.findings()) F(`${where} @ ${s.hash}`, `${f.cat}: ${f.msg}`);
    if (s.done || REDEAL) return; let n = 0;
    // a state signature is the route and the chosen control kinds, never their values: one that keeps bringing controls of
    // its own past SIG_BOUND times is a value leaking into the controls' keys or a loop, and fails loudly with the seed and
    // the path named instead of running out the clock (its new controls stop being registered)
    // a state whose controls are all known already brought nothing: only a state that brings an edge no walker owns counts
    const fresh = actsOf(s).filter((a) => !E.has(`${s.sig} :: ${a.key}`)); if (!fresh.length) return;
    const sc = (sigCount.get(s.sig) || 0) + 1; sigCount.set(s.sig, sc);
    if (sc > SIG_BOUND) { if (sc === SIG_BOUND + 1) F(`${where} @ ${s.hash}`, `the state ${s.sig} brought new controls ${SIG_BOUND} times on the walk of ${seed}: a value leaks into its controls' keys, or the walk loops`); return; }
    for (const a of fresh) { const k = `${s.sig} :: ${a.key}`; if (E.has(k)) continue; const e = { k, sig: s.sig, hash: s.hash, path: pth, a, st: 'todo', seed }; E.set(k, e); mine.push(e); n++;
      // an alike control (one key, a copy per data row): its last copy is taken too, and the two must reach one signature
      const same = s.acts.filter((x) => x.key === a.key), copies = same.length; if (/\|a service to call /.test(a.key) && copies > 1) { const l = { ...e, k: k + ' :: last', a: { ...a, nth: copies - 1, dk: same[copies - 1].dk }, alike: { of: e, copies } }; e.paired = true; E.set(l.k, l); mine.push(l); } }
    if (n) states++; };
  // jump(e): the page on e's state by its address, or null (then the edge replays its path)
  const jump = async (e) => { const j = jumps.get(e.sig) || jumps.set(e.sig, { hit: 0, miss: 0 }).get(e.sig); if (!j.hit && j.miss >= JUMP_MISS) return null;
    if (await p.writes()) await p.open(e.hash); else await p.soft(e.hash);
    let s = await senseKeep(p).catch(() => null); if (!s || s.sig !== e.sig) { await p.settle(); s = await stable(p); }
    if (s && s.sig === e.sig) { j.hit++; return s; } j.miss++; return null; };
  return { p, replay, seen, jump, here: null, at: null }; };
  const w0 = await walker();
  try {
    if (!(await w0.replay([]))) throw new Error('the seed did not open');
    await w0.seen(await senseKeep(w0.p), []);
    const step = async (w, e) => { const { p, replay, seen } = w; let { a } = e; const pth = e.path; let w2 = [...pth, a].map(desc).join(' > ');
      if (Date.now() > DEADLINE) { e.st = 'unvisited'; e.why = 'the part ran out of time'; return; }
      transitions++;
      const disabled = () => { e.st = 'taken'; // a disabled control is a leaf: it says why, or it fails
        if (a.why) lines.push(`${seed} | ${tag} | ${w2} | disabled, says why: ${a.why.slice(0, 80)}`); else { lines.push(`${seed} | ${tag} | ${w2} | FAIL disabled, says nothing`); F(`${w2} @ ${e.hash}`, `${a.kind} "${a.label}" is disabled and says nothing about why`); } };
      if (a.dis) return disabled();
      // replay to the edge's state; a soft reset that lands elsewhere, or a control the replay lost, gets one fresh document
      let b = null; const offers = (s) => has(s, a);
      // the page already stands on the edge's state (the step before reached it, and this edge is one of that state's): no
      // replay, when the control is there; else the replay below
      // base: the steps the page took to stand where it does, which a state this edge reaches records as its path. The page
      // may stand on the edge's state changed in place since (a fill, a fold, a pick, a next page an earlier edge took
      // there), or on it opened by its address: a path that left those steps out replayed to another state, its control
      // missing ("the replay did not reach the control", 82 and 113 edges of two parts, each after two fresh documents)
      const atHere = w.here === PK(pth) && !!w.at; w.here = null; let base = pth; const at = w.at; w.at = null;
      if (atHere) { const s = await senseKeep(p).catch(() => null); if (s && has(s, a, true) && drawnAs(s, a)) { b = s; base = at; reused++; } }
      if (!b && SOFT && pth.length && e.hash !== seed) { const s = await w.jump(e); if (s && has(s, a, true) && drawnAs(s, a)) { b = s; base = [{ kind: 'goto', key: 'goto', nth: 0, hash: e.hash, label: e.hash }]; jumped++; } }
      // a replay that lost a control on its path gets a fresh document, then a fresh one whose steps each settle; then the
      // edge is unvisited, never left todo
      for (let t = 0; t < 3 && !b; t++) { if (!(await replay(pth, t > 0, t === 2))) continue; let s = await senseKeep(p); for (let w = 0; w < (t === 2 ? 30 : 8) && !offers(s); w++) { await p.waitForTimeout(400); s = await senseKeep(p); } /* a control a late read draws; the last try waits 12 s for a live list */ if (has(s, a, true)) b = s; }
      if (b) w2 = [...base, a].map(desc).join(' > ');
      // a replay reaches the edge's state as it stands now: its control is judged as this state draws it (disabled, it says
      // why or fails; chosen, choosing it again keeps it), never as the state that first registered the edge drew it
      { const c = b && a.kind !== 'fill' ? copyOf(b, a) : null; if (c) { a = { ...a, dis: c.dis, why: c.why, on: c.on }; if (a.dis) return disabled(); } }
      if (!b) { e.st = 'unvisited'; e.why = 'the replay did not reach the control'; lines.push(`${seed} | ${tag} | ${w2} | UNVISITED the replay did not reach the control`); return; }
      const e0 = p.errs.length; const url0 = p.url(); const pop0 = p.popups; const ask0 = p.leaveAsked || 0;
      let ok = false; try { ok = await apply(p, a); } catch (err) { ok = null; e.st = 'taken'; lines.push(`${seed} | ${tag} | ${w2} | FAIL click threw ${err.message.split('\n')[0].slice(0, 80)}`); F(`${w2} @ ${b.hash}`, `the click threw ${err.message.split('\n')[0].slice(0, 80)}`); }
      if (ok === null) return;
      if (!ok) { e.st = 'unvisited'; e.why = 'the control went away before the click'; lines.push(`${seed} | ${tag} | ${w2} | UNVISITED the control went away before the click`); return; }
      e.st = 'taken';
      await p.waitForTimeout(early ? 60 : 120); await p.quick();
      { const cf = p.locator('#dlg-root [data-confirm], #dlg-root [data-cfconfirm]').filter({ visible: true }).first(); if (await cf.count().catch(() => 0)) lines.push(`${seed} | ${tag} | ${w2} | opens a confirm`); }
      // the focus left the clicked control for another one (Fill in …, Change it): the control acted
      const moved = a.kind === 'fill' || !p.lastEl ? false : await p.lastEl.evaluate((x) => { const f = document.activeElement; return !!f && f !== document.body && f !== x && !x.contains(f) && !f.contains(x); }).catch(() => false);
      const s2 = await senseKeep(p).catch(() => null); if (!s2) { lines.push(`${seed} | ${tag} | ${w2} | FAIL the page went away`); F(w2, 'the page went away'); return; }
      // an error that only narrowed (one block of two still lacks its values: the same first clause, shorter) is not new
      const clause = (t) => t.split(/[;:]/)[0].trim(); const own = base.flatMap((x, i) => (x.kind === 'fill' ? fillErrs.get(PK(base.slice(0, i + 1))) || [] : []));
      const newErr = s2.errors.filter((x) => !b.errors.includes(x) && !b.errors.some((y) => y !== x && y.includes(clause(x))) && !own.includes(x));
      if (a.kind === 'fill' && newErr.length) fillErrs.set(PK([...base, a]), newErr);
      const outs = [];
      // the dirty-form guard asked before the step dropped the typed input, and the walker discarded it (serve-mem leaveGuard)
      if ((p.leaveAsked || 0) > ask0) outs.push('asks before it drops the typed input');
      if (p.errs.length > e0) { outs.push('FAIL page error ' + p.errs.slice(e0).join(' | ').slice(0, 300)); F(`${w2} @ ${b.hash}`, `page error: ${p.errs.slice(e0).join(' | ').slice(0, 300)}`); }
      if (newErr.length && a.kind === 'fill') outs.push(`validates the filled values: ${newErr[0].slice(0, 80)}`); /* the walker's own values may be refused; a raw code there still fails below */
      // a removal's dialog opens on its Check step, which plans the removal and says the kernel's answer (VersionInUse names
      // what still relies on it): that answer is the step's outcome, not an error of the click (kit/DelMenu.svelte)
      else if (newErr.length && s2.check && !b.check) outs.push(`opens its removal check, which answers: ${newErr[0].slice(0, 80)}`);
      // the pristine rule's press (kit/validation press): Review or Try with a value not given yet starts nothing and says the
      // hint the state showed as its alert: the answer of the press, never an error the click raised
      else if (newErr.length && newErr.every((x) => b.hints.includes(x))) outs.push(`says what is still missing: ${newErr[0].slice(0, 80)}`);
      // a path whose fill was refused carries the walker's own refused values on: a step away and back draws the same refusal
      // again, in the words of the step it lands on (a wizard's summary names its fields as the field did), so it is the form
      // still answering the walker's values, never an error of this click
      else if (newErr.length && own.length && a.kind !== 'primary') outs.push(`still refuses the filled values: ${newErr[0].slice(0, 80)}`);
      else if (newErr.length) { outs.push(`FAIL shows an error: ${newErr[0]}`); F(`${w2} @ ${b.hash}`, `${a.kind === 'primary' && !b.acts.some((x) => x.on) ? 'primary with nothing chosen ' : ''}shows an error after the click: "${newErr.join(' / ').slice(0, 140)}"`); }
      const left = s2.hash !== b.hash && !FLOW.test(s2.hash);
      if (s2.done) { outs.push(`done at ${s2.hash}`); for (const f of await p.findings()) F(`${w2} @ ${s2.hash}`, `${f.cat}: ${f.msg}`); }
      else if (left) { outs.push(`next: leaves the flow to ${s2.hash}`); for (const f of await p.findings()) F(`${w2} @ ${s2.hash}`, `${f.cat}: ${f.msg}`); }
      else if (s2.sig !== b.sig || s2.acts.some((x) => !b.acts.some((y) => y.key === x.key))) { outs.push(`next: ${s2.sig === b.sig ? 'the same state, more controls' : s2.sig}${s2.dlg ? ` "${s2.head}"` : ''}`); if (early) { for (const f of await p.findings()) F(`${w2} @ ${s2.hash}`, `${f.cat}: ${f.msg}`); } else { await p.settle(); const st = (await stable(p)) || s2; e.settled = `next: ${st.sig}`; await seen(st, [...base, a]); w.here = PK([...base, a]); w.at = [...base, a]; } } /* the state's edges once its reads settled: a control a pending read draws for a moment is no edge */
      else if (p.url() !== url0 || s2.text !== b.text || s2.fp !== b.fp || (a.kind === 'fill' && s2.vals !== b.vals) || s2.dlg !== b.dlg || s2.sign !== b.sign || s2.head !== b.head || (s2.toast && s2.toast !== b.toast) || moved) /* fp: a control pressed or chosen in place; head: another dialog on top; moved: a Fill in that takes the reader to its field */ { outs.push(s2.sign && !b.sign ? 'next: asks to sign in' : s2.toast && s2.toast !== b.toast && s2.text === b.text && s2.fp === b.fp ? `in place: says ${s2.toast.slice(0, 60)}` : moved && s2.text === b.text && s2.fp === b.fp ? 'in place: the focus moved to the field it names' : 'in place: the view changed'); for (const f of await p.findings()) F(`${w2} @ ${s2.hash}`, `${f.cat}: ${f.msg}`); if (!early && (e.alike || e.paired)) { await p.settle(); e.settled = `next: ${((await stable(p)) || s2).sig}`; } /* an alike copy is judged by the signature it settles on: a placed service's controls a late read draws read as in place to the first look */ if (s2.sig === b.sig && !s2.dlg === !b.dlg) { w.here = PK(pth); w.at = [...base, a]; } } /* in place on the same signature: the state's next edge is taken where the page stands */
      else if (p.popups > pop0) outs.push('next: opens a new tab');
      // the control the step before pressed, pressed again (an Edit that is open, a pick already made): its first press
      // was judged on the state before, and doing nothing more is its answer
      else if (base.length && base[base.length - 1].key === a.key && (base[base.length - 1].nth || 0) === (a.nth || 0)) outs.push('in place: the same control again, already done');
      // a choice already chosen (aria-pressed, checked): choosing it again keeps it, the only answer it has
      else if (a.kind === 'choice' && a.on) outs.push('in place: already chosen');
      // a press answered by a message (the pristine hint said again as its alert, a refusal, a removal check) acted: the
      // message is its visible effect, judged above, even when the page text around it is the same
      else if (a.kind !== 'fold' && !newErr.length) { outs.push('FAIL nothing happened'); F(`${w2} @ ${b.hash}`, `${a.kind} "${a.label}" did nothing`); }
      e.out = outs.join(' · ') || 'in place'; lines.push(`${seed} | ${tag} | ${w2} | ${e.out}`); };
    const ws = [w0, ...(await Promise.all(Array.from({ length: Math.max(0, (+process.env.PG_WALKERS || 2) + (heavy(ROUTE(seed), mode) ? +(process.env.PG_HEAVY_EXTRA ?? 2) : 0) - 1) }, walker)))]; /* a heavy walk takes two pages more (PG_HEAVY_EXTRA): a builder walk with its preview and catalog branches ran past the deadline on three. Six held the four-core runner at a load of 7 to 14, and its late reads failed leaves that pass on four (an alike pair, a write's read-back notice), and a live walk took fewer edges than on four */ let next = 0, busy = 0;
    // a walker that stands on a state takes that state's next edge first (no replay); every other edge in queue order
    const take = (w) => { if (w.here) { const j = mine.findIndex((x, i) => i >= next && !x.claimed && PK(x.path) === w.here); if (j >= 0) { mine[j].claimed = true; return mine[j]; } } if (peers.length > 1) { const j = mine.findIndex((x, i) => i >= next && !x.claimed && owns(x)); if (j >= 0) { mine[j].claimed = true; return mine[j]; } } while (next < mine.length && mine[next].claimed) next++; return next < mine.length ? mine[next++] : null; };
    await Promise.all(ws.map(async (w) => { for (;;) { const e = take(w); if (e) { busy++; try { await step(w, e); } catch (err) { e.st = 'unvisited'; e.why = 'the walker crashed: ' + err.message.split('\n')[0].slice(0, 80); } busy--; continue; } if (!busy) return; await new Promise((r) => setTimeout(r, 100)); tally('idle', 100); } }));
    for (const w of ws) await w.p.close2();
    // the proof that an alike control's copies are one edge: its first and its last copy reach the same signature
    for (const l of mine.filter((x) => x.alike)) { const f = l.alike.of, same = f.out && l.out && (f.settled && l.settled ? f.settled === l.settled : f.out.replace(/ #\d+/g, '') === l.out.replace(/ #\d+/g, '')); /* the state each copy settles on: a placed service's panel opens once its read answers, sooner for one read before */
      lines.push(`${seed} | ${tag} | (alike) | ${l.a.label}: ${l.alike.copies} copies at ${l.sig}, the first and the last ${same ? 'reach the same signature: one edge' : `differ (${f.settled ?? f.out} / ${l.settled ?? l.out})`}`);
      if (!same && f.st === 'taken' && l.st === 'taken') F(`(alike) @ ${l.hash}`, `the copies of "${l.a.label}" reach different states, so they are not one edge`); }
  } catch (err) { F('(walk)', `${seed} ${tag}: crashed ${err.message.split('\n')[0].slice(0, 120)}`); for (const e of mine) if (e.st === 'todo') { e.st = 'unvisited'; e.why = 'the walk crashed'; } }
  lines.push(`${seed} | ${tag} | (summary) | ${mine.length} edges on ${states} states · soft resets ${softHit} reached the start, ${softMiss} did not (a fresh document instead) · ${reused} edges taken where the page stood, ${jumped} on the state opened by its address, with no replay (${[...jumps.values()].reduce((m, j) => m + j.miss, 0)} openings missed its signature) · busiest signature brought new controls ${Math.max(0, ...sigCount.values())} times (bound ${SIG_BOUND})`);
  await w0.p.close2().catch(() => {});
}

// ---- discovery: flow links on the hubs and on every seed's first screen ----
// where a part's page time goes (paths.txt's # page time line): each page method's total seconds and calls; evaluate holds
// quick, settle, findings and every sense, waitForTimeout<ms> the fixed waits
// click (Playwright's click with its actionability waits) and click-fallback (one that timed out and was dispatched), and
// idle: a walker waiting for an edge while the others expand theirs
const PROF = new Map(); const tally = (k, ms) => { const v = PROF.get(k) || [0, 0]; v[0] += ms; v[1]++; PROF.set(k, v); }; const prof = (p) => { for (const m of ['open', 'soft', 'quick', 'settle', 'findings', 'waitForTimeout', 'evaluate']) { const f = p[m].bind(p); p[m] = async (...a) => { const t = Date.now(); try { return await f(...a); } finally { const k = m === 'waitForTimeout' ? m + a[0] : m; const v = PROF.get(k) || [0, 0]; v[0] += Date.now() - t; v[1]++; PROF.set(k, v); } }; } return p; };
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 4));
if (!process.env.PG_ONLY && !REDEAL) { const hubs = ['#/build', '#/offerings', '#/sources', '#/build/offer', '#/build/golden-paths', '#/golden-paths', '#/', '#/services/legacy-billing' /* a found service: its Describe it in a contract is the builder's adopt door */, ...seeds.keys()];
  await Promise.all(hubs.map((h) => slot(async () => { const p = await B.page(); try { await p.open(h); const hs = await p.evaluate(() => [...document.querySelectorAll('main a[href^="#/"], #app a[href^="#/"]')].map((a) => a.getAttribute('href'))); for (const x of hs) if (FLOW.test(x)) addSeed(x, `link on ${h}`); } catch { /* a hub that does not draw is the route jobs' finding */ } await p.close2(); }))); }
const SEEDS = REDEAL ? [...new Set(REDEAL.map((x) => x.seed))].sort() : [...seeds.keys()].filter((s) => !process.env.PG_ONLY || s.includes(process.env.PG_ONLY)).sort();
if (!SEEDS.length) { console.log('FAIL path-graph: no seed to walk (a walk of nothing proves nothing)'); process.exit(1); }
if (process.env.DRY) { console.log(SEEDS.map((x) => `${x}  (${seeds.get(x)})`).join('\n')); process.exit(0); }
// a part's (flow, mode) pairs come from parts() in paths-lib.mjs: the heavy pairs first, one to a part (a settled walk of
// the builder or of Path to production takes a thousand edges, and two of them in one part ran it out of time); every
// other pair fills the parts after them
const HEAVY = /^\/(build\/(service|path)|services\/)/;
const heavy = (f, m) => m.startsWith('settled') && HEAVY.test(f);
// a heavy flow with many seeds (the builder's ?add=<offering>, one per catalog entry) splits into groups of HEAVY_SEEDS,
// each a pair of its own: nineteen builder seeds in one part ran it out of time, and six with the merged builder's
// offerings ran close to it
const HEAVY_SEEDS = 2;
// the most times one state signature may bring new controls on one walk: Path to production's one focus signature
// (each environment and gate it focuses draws its own controls) passed 60 on a walk that ended in 11 minutes; a runaway
// signature brings thousands. Each walk's summary in paths.txt says its busiest signature's count
const SIG_BOUND = +process.env.PG_SIG_BOUND || 300;
const ALL = parts(SEEDS, MODES, SN, ROUTE, heavy, HEAVY_SEEDS); const mine = REDEAL ? [...new Set(REDEAL.map((x) => `${x.m}\t${x.seed}`))].sort().map((u) => { const [m, s] = u.split('\t'); return [ROUTE(s), m, [s]]; }) : ALL[SH];
// the parts that walk a heavy seed's family of flows (its route's path: /build/path, /build/service) in its mode, of those
// running (PG_PEERS: their 1-based numbers, CI's matrix; all parts when unset): they share its edges (paths-merge.mjs)
const RUNNING = (process.env.PG_PEERS || '').split(',').filter(Boolean).map(Number); const fam = (f) => f.split('?')[0];
const peersOf = (seed, m) => { const f = ROUTE(seed); if (!heavy(f, m) || REDEAL) return []; return (RUNNING.length ? RUNNING : ALL.map((_, k) => k + 1)).filter((k) => (ALL[k - 1] || []).some(([g, mm]) => mm === m && heavy(g, mm) && fam(g) === fam(f))); };
const units = mine.flatMap(([, m, g]) => g.map((s) => [s, m]));
// the states another PR owns (known-defects.yaml jobs: path-graph owned:, a regex over a state's route): an edge left there
// is one of that job's counted findings, not a hard failure; every other state's edges must all be taken
const OWNED = new RegExp((KD.jobs || []).find((j) => j.job === 'path-graph')?.owned || '(?!)');
const TAG = REDEAL ? 'redeal' : `${SH}of${SN}`;
// the record (every edge this part registered, for the merge over all parts) and the re-deal entries of the edges it left,
// written once: at the end, or by the watchdog (cut) while a hung step still runs, every edge not taken then counted late
let recorded = null;
const writeRecord = (cut) => { if (recorded) return recorded;
  const all = [...EDGES.entries()].flatMap(([m, es]) => [...es.values()].map((e) => ({ ...e, m })));
  for (const e of all) if (e.st === 'todo') e.why ??= cut ? 'the part ran out of time' : 'never taken (its walker ended first)';
  for (const e of all) e.rst = e.st === 'taken' ? 'taken' : OWNED.test(e.sig.split(' # ')[0]) ? 'owned' : e.why === 'the part ran out of time' ? 'late' : 'unvisited';
  fs.writeFileSync(path.join(ENV.ART, `paths-edges-${TAG}.tsv`), record(REDEAL ? 0 : SH + 1, SN, all.map((e) => [e.m, e.rst, e.k])));
  fs.writeFileSync(path.join(ENV.ART, `paths-left-${TAG}.jsonl`), all.filter((e) => e.rst === 'late' || e.rst === 'unvisited').map((e) => leftEntry(e) + '\n').join(''));
  return (recorded = all); };
const dog = setTimeout(() => { writeRecord(true); console.log(`FAIL path-graph: the walk still ran ${GRACE}s past its deadline (a step hung): the record holds every edge it had not taken as late, for the re-deal`); process.exit(1); }, DEADLINE - Date.now() + GRACE * 1000); dog.unref();
// a part that crashes or is stopped still writes what it knows: an exit for any reason writes the record (its edges not taken
// unvisited), and the cap's TERM writes them as late
process.on('exit', () => writeRecord(false)); process.once('SIGTERM', () => { writeRecord(true); process.exit(143); });
let walked = 0; const LOAD = []; const beat = setInterval(() => { LOAD.push(os.loadavg()[0]); process.stderr.write(`path-graph: ${walked}/${units.length} walks, ${transitions} transitions, load ${LOAD.at(-1).toFixed(1)}\n`); }, 60000);
const walk1 = (s, m) => { const t0 = Date.now(); process.stderr.write(`path-graph: walk ${s} ${m}\n`); return walk(B, s, m).finally(() => { walked++; process.stderr.write(`path-graph: walked ${s} ${m} in ${Math.round((Date.now() - t0) / 1000)}s\n`); }); };
// a heavy pair's seeds walk one after the other in one slot: each heavy walk takes PG_WALKERS + 2 pages, and the two seeds
// of a heavy group walked at once put eight pages on a two-core runner (part 50 of 192: 568 edges unvisited, a soft reset
// 3 s and a fresh document 47 s where a part with one heavy walk took 0.4 s and 18 s). They share their mode's edges
// either way, so the second walks only what the first did not reach
await Promise.all(mine.map(([f, m, g]) => (heavy(f, m) ? slot(async () => { for (const s of g) await walk1(s, m); }) : Promise.all(g.map((s) => slot(() => walk1(s, m)))))));
clearInterval(beat);
await B.close();
clearTimeout(dog); const all = writeRecord(false);
const unvisited = all.filter((e) => e.st !== 'taken');
const ownedU = unvisited.filter((e) => e.rst === 'owned'); const hardU = unvisited.filter((e) => !ownedU.includes(e));
const leaves = [...FAILS.values()].sort(); const ownedL = leaves.filter((f) => OWNED.test(f.split(' | ')[1])); const hardL = leaves.filter((f) => !ownedL.includes(f));
const out = path.join(ENV.ART, REDEAL ? 'paths-redeal.txt' : SN > 1 ? `paths-${SH}of${SN}.txt` : 'paths.txt');
// PG_MERGE=1 (CI): an edge this part left is the merge's to judge, over every part that ran; a part fails on its failing leaves
const MERGE = process.env.PG_MERGE === '1';
fs.writeFileSync(out, [`# path-graph ${new Date().toISOString()} · ${SEEDS.length} seeds, part ${SH + 1} of ${SN}: ${[...new Set(units.map(([s]) => s))].map((s) => `${s} from ${seeds.get(s)}`).join('; ')}`, `# modes ${MODES.join(',')} · edge coverage: every (state signature × control) once per mode, no caps`,
  `# edges: ${all.length}, taken ${all.length - unvisited.length}`, `# runner: ${os.cpus().length} cpus, load (1 min, sampled each minute) mean ${(LOAD.reduce((a, b) => a + b, 0) / (LOAD.length || 1)).toFixed(1)} max ${Math.max(0, ...LOAD).toFixed(1)}`, `# page time (s/calls): ${[...PROF].map(([k, [t, n]]) => `${k} ${Math.round(t / 1000)}/${n}`).join(', ')}`, `# unvisited edges: ${hardU.length}`, `# unvisited edges in owned states (counted findings): ${ownedU.length}`, '# seed | mode | path | outcome', ...lines, '',
  '# unvisited edges (mode | state | control | why | seed path)', ...unvisited.map((e) => `${e.m} | ${e.sig} | ${desc(e.a)} | ${e.why} | ${e.seed} ${e.path.map(desc).join(' > ')}`), '',
  '# failing leaves (mode | state | action | what | via seed path)', ...[...FAILS.values()].sort()].join('\n') + '\n');
console.log(`paths: ${out} (${all.length} edges, ${transitions} transitions, ${unvisited.length} unvisited)`);
if (hardU.length && MERGE) console.log(`path-graph: ${hardU.length} edges left to the merge over every part (paths-merge.mjs fails on any no part took)`);
else if (hardU.length) { for (const e of hardU.slice(0, 40)) console.log(`FAIL unvisited edge: ${e.m} | ${e.sig} | ${desc(e.a)} | ${e.why}`); console.log(`FAIL path-graph: ${hardU.length} unvisited edges (coverage is whole at 0)`); }
for (const f of hardL) console.log(`FAIL failing leaf outside the owned states: ${f}`);
finish('path-graph', [...ownedL, ...ownedU.map((e) => `${e.m} | ${e.sig} | ${desc(e.a)} | unvisited: ${e.why}`)], `${units.length} seed walks, ${all.length} edges, ${transitions} transitions, ${hardU.length} unvisited (${ownedU.length} in owned states), ${hardL.length} failing leaves outside them`, SH, (!MERGE && hardU.length > 0) || hardL.length > 0);
