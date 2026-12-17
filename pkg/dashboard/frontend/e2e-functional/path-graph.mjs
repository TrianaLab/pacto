// path-graph (unified audit plan, amendment 2026-12-17: every path is covered). A state-machine walker generated from
// the DOM over every wizard, drawer and builder flow. wizard-walk.mjs walked one happy path per wizard (it picks first,
// in ?live=0); this walks every choice a reader has:
//   tabs, radio and pick cards, mode switches, selects (a few options each), folds, every primary and secondary action,
//   "primary with nothing chosen" (the primary is pressed before anything is picked) and a fill of the empty fields
// on every state, in ?live=0 and live, after the data settled (the whole graph) and before it settled (the choices of
// the first screen). A state is the route plus the controls it draws and which are disabled, the open dialog and the step heading (visited-state
// hash), replayed from its seed on a fresh page. Every leaf ends in a next step, done, or a disabled control that says
// why. A leaf fails when a click shows an error, does nothing, raises a page error, or lands on a state with a raw
// refusal code or a dead-end notice (vqa-detect.js raw-code and dead-end, read after every interaction).
// Seeds: the starts of wizard-walk.mjs, the flow routes of route-map.yaml and extra-routes.yaml, and every flow link the
// Build, Offerings and Data sources pages draw. Coverage is the whole graph: no cap is set by default (CHOICES per group
// of alike choices, ACTIONS per state, STATES per seed and mode, DEPTH, PER transitions per walk and BUDGET exist only
// to narrow a local run); every path a cap or a lost replay drops is counted, and the job fails unless it drops none.
// Output: ART/paths.txt (every transition and its outcome), one line per failing leaf, the expected-red verdict.
// Usage: BASE=... SERVE=... node e2e-functional/path-graph.mjs   SHARD=i/n MODES=settled0,settled1,early0,early1 ONLY=<seed substr>
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
import { browser, pool, finish, routes, shardOf, FLOW } from './paths-lib.mjs';

const CHOICES = +process.env.CHOICES || Infinity, ACTIONS = +process.env.ACTIONS || Infinity, STATES = +process.env.STATES || Infinity, DEPTH = +process.env.DEPTH || Infinity;
// transitions per walk: unbounded unless narrowed for a local run
const PER = { settled0: +process.env.PER0 || Infinity, settled1: +process.env.PER1 || Infinity, early0: Infinity, early1: Infinity };
const MODES = (process.env.MODES || 'settled0,settled1,early0,early1').split(',');
const [SH, SN] = shardOf();
// a hash inside a flow (FLOW): the walker keeps expanding it; any other hash is a leaf that left the flow (next step)
const DONE_H = /step=done|step=[5-7]\b|js=|[?&]signed=/i;

// ---- seeds ----
const ww = fs.readFileSync(path.join(ENV.HERE, 'wizard-walk.mjs'), 'utf8');
const seeds = new Map(); const addSeed = (h, from) => { h = h.replace(/[?&]n=[a-z0-9]+/, ''); if (!seeds.has(h)) seeds.set(h, from); };
for (const m of ww.matchAll(/'(#\/[^']+)'/g)) if (FLOW.test(m[1]) || /\/build\/(offer|path)/.test(m[1])) addSeed(m[1], 'wizard-walk W[]');
for (const r of routes()) if (FLOW.test(r.hash)) addSeed(r.hash, `route ${r.id}`);

// ---- in-page: the state and its actions (serialised into the page) ----
const SENSE = (CH) => {
  const vis = (x) => x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const sign = document.querySelector('#pacto-signin'); const signOn = sign && vis(sign.querySelector('button.primary') || sign);
  const dlg = [...document.querySelectorAll('#dlg-root .dlg, #dlg-root [role=dialog], dialog[open], .drawer.on, .drw.on, [role=dialog]:not([hidden])')].filter((d) => vis(d) && !d.closest('#pacto-signin')).pop();
  const root = dlg || document.querySelector('main .view.on') || document.querySelector('main') || document.querySelector('#app');
  const SKIP = '.ph, .crumb, nav[aria-label=Breadcrumb], .crumbs, #side, header.topbar, [data-code], .code-btn, .apb, .ap, .agent-prompt, [download], .mt-map, canvas, svg, .cv, pre, .dd-native, #toast';
  const label = (x) => (x.getAttribute('aria-label') || (x.labels && x.labels[0] && x.labels[0].textContent) || x.textContent || x.getAttribute('title') || x.getAttribute('name') || '').trim().replace(/\s+/g, ' ').slice(0, 50);
  const data = (x) => [...x.attributes].filter((a) => a.name.startsWith('data-') && !/^data-(v|vqa|tip|sweep|dd)/.test(a.name)).map((a) => a.name + '=' + a.value).sort().join(' ');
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
  const dis = (x) => x.disabled || x.getAttribute('aria-disabled') === 'true' || !!x.closest('fieldset:disabled');
  // why a disabled control is disabled: its described-by text, its title, or a reason line in the same form
  const why = (x) => { const ids = (x.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean); const t = ids.map((i) => document.getElementById(i)).filter((e) => e && (vis(e) || e.closest('[role=tooltip]'))).map((e) => e.textContent.trim()).join(' ').trim();
    if (t) return t; if ((x.getAttribute('title') || '').trim()) return x.getAttribute('title').trim();
    const host = x.closest('.actions, .cf-nav, .flow-nav, form, section, .dlg') || x.parentElement; const near = host && [...host.querySelectorAll('.why, .blocked, .reason, .cf-gatenote, [role=status], .more, small')].find((e) => vis(e) && e.textContent.trim().length > 8 && !e.contains(x));
    return near ? near.textContent.trim() : ''; };
  const els = [...root.querySelectorAll('button, a[href], select, summary, input[type=radio], input[type=checkbox], [role=tab], [role=radio], [role=checkbox], [role=switch], [role=option]')].filter((x) => vis(x) && !x.closest(SKIP) && !(x.tagName === 'A' && /^(https?:|mailto:)/.test(x.getAttribute('href') || '')) && !(x.tagName === 'A' && (x.getAttribute('aria-current') && x.getAttribute('aria-current') !== 'false' || x.getAttribute('href') === location.hash)) /* the step or tab the reader is on */ && !/^(Copy|Download|Fit|Zoom|Show the|Hide the|Ask an agent)/i.test(label(x)));
  const seen = new Map(); const acts = []; const gids = new Map();
  for (const x of els) { const k = kindOf(x); const key = (k + '|' + label(x) + '|' + data(x)).replace(/\d+/g, '#'); /* counts load late: a key never holds one */ const nth = seen.get(key) || 0; seen.set(key, nth + 1);
    // a group of alike choices: the same parent and the same tag and class
    const grp = k === 'choice' || k === 'tab' ? (x.closest('[role=radiogroup], [role=tablist], ul, .cf-cards, .cf-own2, fieldset') || x.parentElement) : null;
    acts.push({ key, nth, kind: k, label: label(x), dis: dis(x), on: on(x), why: dis(x) ? why(x) : '', href: x.getAttribute('href') || '', grp: grp ? (gids.get(grp) ?? gids.set(grp, gids.size).get(grp)) : -1, opts: k === 'select' ? [...x.options].filter((o) => o.value && !o.disabled).map((o) => o.value) : null, val: k === 'select' ? x.value : '' }); }
  // alike choices: CH of each group (first, second, last), the rest counted as dropped
  const byG = new Map(); for (const a of acts) if (a.grp >= 0) (byG.get(a.grp) || byG.set(a.grp, []).get(a.grp)).push(a);
  let dropped = 0; const keep = new Set(acts.filter((a) => a.grp < 0));
  for (const g of byG.values()) { const idx = g.length <= CH ? g.map((_, i) => i) : [0, 1, g.length - 1].slice(0, CH); idx.forEach((i) => keep.add(g[i])); dropped += g.length - idx.length; }
  const fields = [...root.querySelectorAll('input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=search]), textarea')].filter((x) => vis(x) && !x.readOnly && !x.disabled && !x.closest(SKIP) && !x.value);
  const errSel = '.ferr:not([hidden]), .cf-block, [role=alert], .callout.err, .err-msg, .fld-err';
  const errors = [...document.querySelectorAll(errSel)].filter((e) => vis(e) && e.textContent.trim()).map((e) => e.textContent.trim().replace(/\s+/g, ' ').slice(0, 120));
  const head = (dlg?.querySelector('h1, h2, h3, header, .dlg-h') || document.querySelector('#cf-h, main h2, main h1'))?.textContent.trim().replace(/\s+/g, ' ').slice(0, 60) || '';
  // a state is what the reader can do next, not which alike choice was picked: the controls drawn and which are disabled.
  // Every choice is still clicked; picks that leave the same controls in the same state merge (no combinatorial blow-up,
  // no choice dropped), while a pick that enables a primary or opens fields is a new state
  const sel = [...new Set(acts.map((a) => (a.dis ? '!' : '') + a.key))].sort().join(',');
  const hash = location.hash.replace(/([?&])n=[a-z0-9]+&?/, '$1').replace(/[?&]$/, '');
  const done = DONE(hash) || !!document.querySelector('#app .peak, #app .del-st, #app .stamp.ok, #app .cf-done');
  return { hash, sig: [hash, dlg ? 'dlg:' + head : head, sel, fields.length].join(' # '), head, dlg: !!dlg, sign: !!signOn, acts: [...keep], dropped, nActs: acts.length, fields: fields.length, errors, done, text: (root.innerText || '').length };
};
const DONE_SRC = `const DONE = (h) => ${DONE_H}.test(h);`;
// ---- one action on a page: true when it was applied ----
async function apply(p, a) {
  if (a.kind === 'fill') { await p.evaluate(() => { const vis = (x) => x.checkVisibility?.() && x.getBoundingClientRect().width > 0;
    const V = { name: 'walk-pg', version: '9.9.9', owner: 'payments', ownRef: 'bitnami/redis:19.0.1' };
    for (const x of document.querySelectorAll('main input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([type=search]), main textarea, #dlg-root input:not([type=hidden]):not([type=radio]):not([type=checkbox]), #dlg-root textarea')) {
      if (!vis(x) || x.readOnly || x.disabled || x.value) continue; const k = x.dataset.cff || x.name || ''; const v = V[k] || (x.type === 'number' ? '1' : x.type === 'email' ? 'walk@acme.example' : x.type === 'url' ? 'https://example.com' : 'walk-x');
      const set = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(x), 'value').set; set.call(x, v); x.dispatchEvent(new Event('input', { bubbles: true })); x.dispatchEvent(new Event('change', { bubbles: true })); x.dispatchEvent(new Event('blur', { bubbles: true })); } }); return true; }
  if (a.kind === 'signin') { await p.locator('#pacto-signin button.primary').first().click({ timeout: 4000 }); return true; }
  const h = await p.evaluateHandle(({ key, nth }) => { const st = window.__pgLast; if (!st) return null; const c = st.filter((x) => x.k === key); return c[nth]?.el || null; }, a);
  const el = h.asElement(); if (!el) return false;
  if (a.kind === 'select') { await el.evaluate((s, v) => { s.value = v; s.dispatchEvent(new Event('input', { bubbles: true })); s.dispatchEvent(new Event('change', { bubbles: true })); }, a.opt); return true; }
  await el.scrollIntoViewIfNeeded({ timeout: 2000 }).catch(() => {});
  await el.click({ timeout: 4000 }).catch(async () => { await el.evaluate((x) => x.click()); });
  return true;
}
// the sense with the elements it saw kept in the page (window.__pgLast), so apply() finds the nth of a key
const senseKeep = (p) => p.evaluate(`(() => { ${DONE_SRC} const S = (${SENSE.toString().replace('acts.push({ key, nth,', 'window.__pgLast.push({ k: key, el: x }); acts.push({ key, nth,').replace('const seen = new Map(); const acts = [];', 'const seen = new Map(); const acts = []; window.__pgLast = [];')}); return S(${CHOICES}); })()`);

// ---- the walk of one seed in one mode ----
const SEEN = new Map(); const BUDGET = +process.env.BUDGET || Infinity;
const lines = []; const FAILS = new Map(); const capLog = []; let transitions = 0; let droppedPaths = 0; const drop = (n, note) => { droppedPaths += n; capLog.push(note); };
async function walk(B, seed, mode) {
  const live = mode.endsWith('1'); const early = mode.startsWith('early'); const tag = `${live ? 'live' : 'live=0'} ${early ? 'early' : 'settled'}`;
  const p = await B.page({ live }); const visited = SEEN.get(mode) || SEEN.set(mode, new Map()).get(mode); const q = [{ path: [], depth: 0 }]; let nStates = 0; const failed = new Set(); let mine = 0; let dropped = 0; const per = PER[mode] ?? 30;
  // one finding per mode, state and action, whichever seed and path reach it first (a notice or a code: per state)
  const F = (where, what) => { const [pth, hash = ''] = where.split(' @ '); const own = /^(raw-code|dead-end): /.test(what); const k = `${tag} | ${hash} | ${own ? '' : pth.split(' > ').pop() + ' | '}${what}`;
    if (!FAILS.has(k)) FAILS.set(k, `${k} | via ${seed} ${pth}`); void failed; };
  let start = null; let softMiss = 0; const SOFT = !early; // early opens a fresh document every time: before the data settles is a cold start
  const replay = async (pth) => { let fresh = !start || !SOFT || softMiss > 6;
    if (!fresh) { await p.soft(seed); const s0 = await senseKeep(p).catch(() => null); if (!s0 || s0.sig !== start) { fresh = true; if (++softMiss === 7) capLog.push(`${seed} | ${tag}: soft resets reached another start state 7 times (last ${s0?.sig} ≠ ${start}), fresh documents from here`); } }
    if (fresh) { await p.open(seed, { early }); if (!early) await p.settle(); if (!start) start = (await senseKeep(p)).sig; } for (const a of pth) { await senseKeep(p); if (!(await apply(p, a))) return false; await p.quick(); } return true; };
  const desc = (a) => a.kind === 'fill' ? 'fill empty fields' : a.kind === 'signin' ? 'sign in' : `${a.kind} "${a.label}"${a.opt ? ' = ' + a.opt : ''}${a.nth ? ' #' + (a.nth + 1) : ''}`;
  try {
    while (q.length && mine < per) { const { path: pth, depth } = q.shift();
      if (!(await replay(pth))) { droppedPaths++; lines.push(`${seed} | ${tag} | ${pth.map(desc).join(' > ')} | DROPPED replay lost a control (dynamic page): not expanded`); continue; }
      const s = await senseKeep(p); if (visited.has(s.sig)) { if (!pth.length) { lines.push(`${seed} | ${tag} | (start) | a state another seed walks (${visited.get(s.sig)})`); break; } continue; } visited.set(s.sig, `${seed} ${pth.map(desc).join(' > ')}`.trim()); nStates++;
      const where = pth.map(desc).join(' > ') || '(start)';
      for (const f of await p.findings()) F(`${where} @ ${s.hash}`, `${f.cat}: ${f.msg}`);
      if (s.done) { lines.push(`${seed} | ${tag} | ${where} | done at ${s.hash}`); continue; }
      if (depth >= DEPTH) { drop(s.acts.length || 1, `${seed} | ${tag} | ${where}: DEPTH ${DEPTH} reached, its ${s.acts.length} actions not tried`); continue; }
      if (transitions >= BUDGET) { drop(1, `${seed} | ${tag} | ${where}: BUDGET ${BUDGET} transitions reached, state not expanded`); continue; }
      if (nStates > STATES) { drop(1, `${seed} | ${tag} | ${where}: STATES ${STATES} reached, state not expanded`); continue; }
      if (s.dropped) drop(s.dropped, `${seed} | ${tag} | ${where}: CHOICES ${CHOICES} kept of each alike group, ${s.dropped} choices dropped`);
      // the actions of this state: a sign-in first and alone; else every control (a select: each of up to CHOICES options),
      // the primary even with nothing chosen, and one fill when fields are empty
      let acts = [];
      if (s.sign) acts = [{ kind: 'signin', key: 'signin', nth: 0, label: 'Sign in' }];
      else { for (const a of s.acts) { if (a.kind === 'select') { for (const o of (a.opts || []).filter((o) => o !== a.val).slice(0, CHOICES)) acts.push({ ...a, opt: o }); continue; } if ((a.kind === 'choice' || a.kind === 'tab') && a.on) continue; acts.push(a); }
        if (s.fields) acts.push({ kind: 'fill', key: 'fill', nth: 0, label: 'fill' }); }
      if (early) acts = acts.filter((a) => /^(choice|tab|select|primary)$/.test(a.kind)); // before the data settles: the first screen's choices and its primary only (DEPTH 1)
      if (acts.length > ACTIONS) { drop(acts.length - ACTIONS, `${seed} | ${tag} | ${where}: ACTIONS ${ACTIONS} of ${acts.length} tried, dropped ${acts.slice(ACTIONS).map(desc).join(', ')}`); acts = acts.slice(0, ACTIONS); }
      for (const a of acts) { const ap = [...pth, a]; const w2 = ap.map(desc).join(' > '); if (mine >= per) { dropped++; continue; } mine++; transitions++;
        if (a.dis) { // a disabled control is a leaf: it says why, or it fails
          if (a.why) lines.push(`${seed} | ${tag} | ${w2} | disabled, says why: ${a.why.slice(0, 80)}`); else { lines.push(`${seed} | ${tag} | ${w2} | FAIL disabled, says nothing`); F(`${w2} @ ${s.hash}`, `${a.kind} "${a.label}" is disabled and says nothing about why`); }
          continue; }
        if (ap.length > 1 || early) { if (!(await replay(pth))) { droppedPaths++; lines.push(`${seed} | ${tag} | ${w2} | DROPPED replay lost a control: not tried`); continue; } }
        else if (!(await replay(pth))) continue;
        const b = await senseKeep(p); const e0 = p.errs.length; const url0 = p.url();
        let ok = false; try { ok = await apply(p, a); } catch (e) { lines.push(`${seed} | ${tag} | ${w2} | FAIL click threw ${e.message.split('\n')[0].slice(0, 80)}`); F(`${w2} @ ${b.hash}`, `the click threw ${e.message.split('\n')[0].slice(0, 80)}`); continue; }
        if (!ok) { lines.push(`${seed} | ${tag} | ${w2} | control gone before the click: not tried`); continue; }
        await p.waitForTimeout(early ? 60 : 120); await p.quick();
        { const cf = p.locator('#dlg-root [data-confirm], #dlg-root [data-cfconfirm]').filter({ visible: true }).first(); if (await cf.count().catch(() => 0)) lines.push(`${seed} | ${tag} | ${w2} | opens a confirm`); }
        const s2 = await senseKeep(p).catch(() => null); if (!s2) { lines.push(`${seed} | ${tag} | ${w2} | FAIL the page went away`); F(w2, 'the page went away'); continue; }
        const newErr = s2.errors.filter((x) => !b.errors.includes(x));
        const outs = [];
        if (p.errs.length > e0) { outs.push('FAIL page error ' + p.errs.slice(e0).join(' | ').slice(0, 100)); F(`${w2} @ ${b.hash}`, `page error: ${p.errs.slice(e0).join(' | ').slice(0, 100)}`); }
        if (newErr.length && a.kind === 'fill') outs.push(`validates the filled values: ${newErr[0].slice(0, 80)}`); /* the walker's own values may be refused; a raw code there still fails below */
        else if (newErr.length) { outs.push(`FAIL shows an error: ${newErr[0]}`); F(`${w2} @ ${b.hash}`, `${a.kind === 'primary' && !b.acts.some((x) => x.on) ? 'primary with nothing chosen ' : ''}shows an error after the click: "${newErr.join(' / ').slice(0, 140)}"`); }
        for (const f of await p.findings()) F(`${w2} @ ${s2.hash}`, `${f.cat}: ${f.msg}`);
        const left = s2.hash !== b.hash && !FLOW.test(s2.hash);
        if (s2.done) outs.push(`done at ${s2.hash}`);
        else if (left) outs.push(`next: leaves the flow to ${s2.hash}`);
        else if (s2.sig !== b.sig) { outs.push(visited.has(s2.sig) ? `next: a visited state (${s2.head})` : `next: ${s2.hash}${s2.dlg ? ' dialog' : ''} "${s2.head}"`); if (!visited.has(s2.sig) && !early) q.push({ path: ap, depth: depth + 1 }); }
        else if (p.url() !== url0 || s2.text !== b.text || s2.dlg !== b.dlg || s2.sign !== b.sign) outs.push(s2.sign && !b.sign ? 'next: asks to sign in' : 'in place: the view changed');
        else if (a.kind !== 'fold') { outs.push('FAIL nothing happened'); F(`${w2} @ ${b.hash}`, `${a.kind} "${a.label}" did nothing`); }
        lines.push(`${seed} | ${tag} | ${w2} | ${outs.join(' · ') || 'in place'}`); } }
  } catch (e) { F('(walk)', 'crashed ' + e.message.split('\n')[0].slice(0, 120)); }
  if (dropped || q.length) drop(dropped + q.length, `${seed} | ${tag}: PER ${per} transitions per walk reached: ${dropped} actions not tried, ${q.length} queued states not expanded`);
  lines.push(`${seed} | ${tag} | (summary) | ${visited.size} states`);
  await p.close2();
}

// ---- discovery: flow links on the hubs and on every seed's first screen ----
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 4));
if (!process.env.ONLY) { const hubs = ['#/build', '#/offerings', '#/sources', '#/build/offer', '#/build/golden-paths', '#/golden-paths', '#/', ...seeds.keys()];
  await Promise.all(hubs.map((h) => slot(async () => { const p = await B.page(); try { await p.open(h); const hs = await p.evaluate(() => [...document.querySelectorAll('main a[href^="#/"], #app a[href^="#/"]')].map((a) => a.getAttribute('href'))); for (const x of hs) if (FLOW.test(x)) addSeed(x, `link on ${h}`); } catch { /* a hub that does not draw is the route jobs' finding */ } await p.close2(); }))); }
// alike seeds (the same flow with another name: add=, use=, cl=, focus=, ep=, svc=, a golden path's or offering's name):
// CHOICES of each class (first, second, last); the hand-listed and mapped seeds are always kept
const classOf = (h) => h.replace(/\/(golden-paths|offerings)\/[^/?]+\//, '/$1/*/').replace(/([?&](add|use|cl|focus|ep|svc)=)[^&]*/g, '$1*').replace(/(focus=\*)/, (m) => m);
const focusKind = (h) => (h.match(/focus=([a-z]+)(%3A|:)/) || [])[1] || '';
const cls = new Map(); for (const h of [...seeds.keys()].sort()) { const k = classOf(h) + focusKind(h); (cls.get(k) || cls.set(k, []).get(k)).push(h); }
const seedDrop = []; for (const [k, hs] of cls) { const auto = hs.filter((h) => /^link on/.test(seeds.get(h))); if (auto.length <= CHOICES) continue; const keep = new Set([auto[0], auto[1], auto[auto.length - 1]].slice(0, CHOICES)); for (const h of auto) if (!keep.has(h)) { seeds.delete(h); seedDrop.push(h); } if (auto.length > keep.size) drop(auto.length - keep.size, `(seeds) ${k}: CHOICES ${CHOICES} of ${auto.length} alike seeds kept, dropped ${auto.filter((h) => !keep.has(h)).join(' ')}`); }
const SEEDS = [...seeds.keys()].filter((s) => !process.env.ONLY || s.includes(process.env.ONLY)).sort();
if (process.env.DRY) { console.log(SEEDS.map((x) => `${x}  (${seeds.get(x)})`).join('\n')); process.exit(0); }
// before the data settles is walked from the hand-listed and mapped seeds (a discovered link is a later screen of one)
const units = SEEDS.filter((_, i) => i % SN === SH).flatMap((s) => MODES.filter((m) => !m.startsWith('early') || !/^link on/.test(seeds.get(s))).map((m) => [s, m])); /* a part walks its seeds in every mode */
let walked = 0; const beat = setInterval(() => process.stderr.write(`path-graph: ${walked}/${units.length} walks, ${transitions} transitions\n`), 60000);
await Promise.all(units.map(([s, m]) => slot(() => walk(B, s, m).finally(() => walked++))));
clearInterval(beat);
await B.close();
const out = path.join(ENV.ART, SN > 1 ? `paths-${SH}of${SN}.txt` : 'paths.txt');
fs.writeFileSync(out, [`# path-graph ${new Date().toISOString()} · ${SEEDS.length} seeds (${[...seeds.entries()].filter(([s]) => SEEDS.includes(s)).map(([s, f]) => `${s} from ${f}`).join('; ')})`, `# modes ${MODES.join(',')} · caps CHOICES ${CHOICES} ACTIONS ${ACTIONS} STATES ${STATES} DEPTH ${DEPTH} · shard ${SH}/${SN}`, `# dropped paths: ${droppedPaths}`, '# seed | mode | path | outcome', ...lines, '', '# caps: what each cap dropped', ...capLog, '', '# failing leaves (mode | state | action | what | via seed path)', ...[...FAILS.values()].sort()].join('\n') + '\n');
console.log(`paths: ${out} (${lines.length} lines, ${transitions} transitions, ${droppedPaths} dropped paths)`);
if (droppedPaths) console.log(`FAIL path-graph: ${droppedPaths} paths dropped (see the caps section of ${out}): coverage is the whole graph`);
finish('path-graph', [...FAILS.values()].sort(), `${units.length} seed walks, ${transitions} transitions`, SH);
