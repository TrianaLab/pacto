// goal-divergence (unified audit plan, amendment 2026-12-17: every path is covered). Each action has one home, one
// component and one flow; this finds the places that do the same thing another way.
//   goals  for every use case of use-cases.yaml with a flow route (a wizard, drawer or builder: paths-lib FLOW), every
//          UI entry point that reaches it: the links of every route of route-map.yaml and extra-routes.yaml (Home,
//          the sidebar, Build, Offerings, entity pages, the builder) and the command palette's results for the goal's
//          verbs. Each entry is driven to its draft (the flow's first screen, then its primary with nothing chosen) and
//          the entries of one goal are compared: the draft's shape (route kind, step heading, stepper, fields), its
//          defaults, the refusal code and the next step. A goal with more than one shape, or entries that differ in
//          defaults, refusal or next step, fails.
//   rows   the 27 divergent paths of the plan's section 3 (divergence-rows.yaml): each place is driven; it holds when it
//          lands on the row's home, or opens what every other place opens; an action offered where the row says it must
//          not be fails. Rows marked na say who reads them instead; a place whose control is not drawn is uncovered.
//   agents every use case of kind write names a CLI path and an MCP path (unified audit R4-38, RC19): a goal a person
//          reaches in the dashboard and an agent or a terminal cannot is a divergence; internal/mcp
//          TestEveryWriteGoalHasAnAgentPath holds the same rule against the one task record (pkg/block Tasks), with every
//          example naming its tool's required arguments.
// CLI and MCP entry points are not driven here: the repository's agent parity lives in the journey specs (PACTO_BIN).
// Output: ART/divergence.txt (every entry and place with what it opened), one line per finding, the expected-red verdict.
import fs from 'fs';
import path from 'path';
import * as yaml from 'js-yaml';
import * as ENV from './env.mjs';
import { browser, pool, finish, routes, FLOW } from './paths-lib.mjs';

const UCS = yaml.load(fs.readFileSync(path.join(ENV.HERE, 'use-cases.yaml'), 'utf8')).usecases;
const ROWS = yaml.load(fs.readFileSync(path.join(ENV.HERE, 'divergence-rows.yaml'), 'utf8')).rows;
const R = routes(); const byId = new Map(R.map((r) => [r.id, r]));
// the kind of a hash: its path with every name made *, and the flags that pick a flow (goal=, declare, accept, edit, add)
const STATIC = new Set(['new', 'service', 'path', 'offer', 'golden-paths', 'create', 'connect', 'add-cluster', 'advanced', 'registry', 'decisions', 'requests', 'data', 'history', 'published', 'people', 'agents', 'clusters', 'repositories']);
const kindOf = (h) => { const [p, q = ''] = h.replace(/^#/, '').split('?'); const segs = p.split('/').filter(Boolean).map((s, i) => (i === 0 || STATIC.has(s) ? s : '*'));
  const sp = new URLSearchParams(q); const fl = ['goal', 'kind', 'how', 'lens', 'declare', 'accept', 'edit', 'add', 'connect', 'focus'].filter((k) => sp.has(k)).map((k) => (/^(goal|kind|how|lens)$/.test(k) ? `${k}=${sp.get(k)}` : k === 'focus' ? `focus=${(sp.get(k).match(/^[a-z]+/) || [''])[0]}` : k)); return '#/' + segs.join('/') + (fl.length ? '?' + fl.join('&') : ''); };
// a goal's targets: the kinds of its flow routes (its own routes and the extra routes it owns)
const GOALS = UCS.map((u) => ({ id: u.id, title: u.title, kinds: new Set([...(u.routes || []).map((id) => byId.get(id)).filter(Boolean), ...R.filter((r) => r.uc === u.id)].filter((r) => FLOW.test(r.hash)).map((r) => kindOf(r.hash))) })).filter((g) => g.kinds.size);
const goalOf = (h) => { const k = kindOf(h); return GOALS.filter((g) => g.kinds.has(k) || [...g.kinds].some((x) => k.startsWith(x.split('?')[0]) && x.includes('?') && k.includes(x.split('?')[1]))); };

// ---- in-page: what is open now, normalised (names become *, digits #) ----
const SHAPE = (names) => {
  const vis = (x) => x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const N = (t) => { let o = (t || '').trim().replace(/\s+/g, ' '); for (const n of names) if (n.length > 2) o = o.split(n).join('*'); return o.replace(/\b[a-z0-9]+(?:[-.][a-z0-9]+)+\b/g, '*').replace(/\d+/g, '#').slice(0, 70); };
  const ov = [...document.querySelectorAll('#dlg-root .dlg, #dlg-root [role=dialog], dialog[open], .drawer.on, .drw.on, [role=dialog]:not([hidden]), .ovm-l, .lbx-pop:not([hidden]), #sres, .apl, [role=menu]')].filter((d) => vis(d) && !d.closest('#pacto-signin')).pop();
  const sq = document.querySelector('#sq'); const ov2 = ov || (sq && vis(sq) ? sq.closest('[role=dialog], dialog, .pal, .palette') || sq.parentElement : null); /* the command palette */
  const root = ov2 || document.querySelector('main .view.on') || document.querySelector('main') || document.querySelector('#app');
  const cls = (e) => (typeof e.className === 'string' ? e.className : '').trim().split(/\s+/).filter((c) => !/^svelte-/.test(c)).slice(0, 2).join('.');
  const head = N((ov ? ov.querySelector('h1, h2, h3, header, .dlg-h, legend') : document.querySelector('#cf-h, main h2, main h1'))?.textContent);
  const fl = [...root.querySelectorAll('input:not([type=hidden]), select, textarea')].filter((x) => vis(x) || (x.classList.contains('dd-native') && x.parentElement && vis(x.parentElement))).map((x) => ({ k: x.dataset.cff || x.getAttribute('name') || N(x.labels?.[0]?.textContent || x.getAttribute('aria-label') || x.placeholder || x.type), v: x.type === 'checkbox' || x.type === 'radio' ? String(x.checked) : String(x.value ?? '') }));
  const steps = [...document.querySelectorAll('main .pipe li, main .cf-steps li, main ol.steps li, main [aria-current=step]')].filter(vis).map((x) => N(x.textContent)).slice(0, 8);
  const pr = [...root.querySelectorAll('.btn.primary, button.primary, [data-cfnext], [data-cfpublish], [data-next]')].filter(vis).pop();
  const errs = [...document.querySelectorAll('.ferr:not([hidden]), .cf-block, [role=alert], .callout.err')].filter((e) => vis(e) && e.textContent.trim()).map((e) => e.textContent.trim().replace(/\s+/g, ' ').slice(0, 120));
  const codes = [...new Set(errs.join(' ').match(/\b[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+\b/g) || [])].filter((c) => window.__vqaCodes?.has(c));
  const next = errs.length ? [...document.querySelectorAll('.ferr a[href], .cf-block a[href], [role=alert] a[href], .callout.err a[href]')].filter(vis).map((a) => N(a.textContent)).join(', ') : '';
  return { hash: location.hash.replace(/([?&])n=[a-z0-9]+&?/, '$1').replace(/[?&]$/, ''), ov: ov2 ? (sq && ov2.contains(sq) ? 'palette' : `${ov2.tagName.toLowerCase()}.${cls(ov2)}`) : '', head, fields: fl.map((f) => f.k).sort(), defaults: Object.fromEntries(fl.map((f) => [f.k, f.v])), steps, primary: pr ? { label: N(pr.textContent), dis: !!(pr.disabled || pr.getAttribute('aria-disabled') === 'true') } : null, errs, codes, next };
};
const shapeOf = (p, names) => p.evaluate(SHAPE, names);
const namesOf = (h) => decodeURIComponent(h).split(/[#/?&=:]/).filter((s) => s.length > 2 && !STATIC.has(s) && !/^(services|offerings|stages|build|sources|settings|delivery|goal|step|env|tab|add|true)$/.test(s));
const sig = (s) => [s.ov || kindOf(s.hash), s.head, s.steps.join('>'), s.fields.join(',')].join(' | ');
// a row's places act on different objects (the Code of a Stage, of the settings): the component, its steps and fields count, never its title
const rsig = (s) => [s.ov || kindOf(s.hash), s.steps.join('>'), s.fields.join(',')].join(' | ');

const log = []; const findings = []; const uncovered = [];
// ---- agents: a goal with no CLI or no MCP path (static, before any browser) ----
// Every goal has both (unified audit R5-38, RC19), save one whose reason says why no agent or terminal does it;
// a reason for a goal that has both paths is stale and fails too.
const NO_AGENT_PATH = {
  'UC-EVIDENCE': { mcp: 'evidence is sent, signed and verified by the workload and CI that produce it, never by an agent session' },
  'UC-INSTALL': { cli: 'the operator is installed and upgraded with helm, outside pacto', mcp: 'an agent never installs the operator' },
  'UC-GLOSSARY': { cli: 'a dashboard reading aid; pacto --help and the agent context define the same terms', mcp: 'pacto://agent-context defines the terms' },
  'UC-LIVE': { cli: 'how the dashboard refreshes; every CLI read is already current', mcp: 'every MCP read is already current' },
};
for (const u of UCS) {
  for (const side of ['cli', 'mcp']) {
    const has = (u[side] || []).length; const why = NO_AGENT_PATH[u.id]?.[side];
    if (!has && !why) findings.push(`goal ${u.id}: no ${side.toUpperCase()} path and no reason (use-cases.yaml ${side}, or NO_AGENT_PATH in goal-divergence.mjs)`);
    if (has && why) findings.push(`goal ${u.id}: a stale NO_AGENT_PATH reason for ${side}, which use-cases.yaml now lists`);
  }
}
const B = await browser(); const slot = pool(+process.env.WP || (process.env.CI ? 2 : 4));

// PART=goals or PART=rows runs one half (iteration); the suite runs both
const PART = process.env.PART || 'all';
// ---- goals: entry points from every route and from the palette ----
const entries = new Map(); // key goal|href -> {goal, href, from: Set}
const addEntry = (href, from, label) => { for (const g of goalOf(href)) { const k = g.id + '|' + href; if (!entries.has(k)) entries.set(k, { goal: g.id, href, from: new Set() }); entries.get(k).from.add(`${from} "${label}"`); } };
await Promise.all(R.filter(() => PART !== 'rows').map((r) => slot(async () => { const p = await B.page();
  try { await p.open(r.hash); const own = FLOW.test(r.hash) ? kindOf(r.hash) : null; /* a flow's own stepper and Back are no entry points */ for (const [h, l] of (await p.evaluate(() => [...document.querySelectorAll('main a[href^="#/"], #side a[href^="#/"], .ph a[href^="#/"], #dlg-root a[href^="#/"]')].filter((a) => a.checkVisibility()).map((a) => [a.getAttribute('href'), (a.getAttribute('aria-label') || a.textContent).trim().replace(/\s+/g, ' ').slice(0, 40)]))).filter(([h]) => !own || kindOf(h) !== own)) addEntry(h, r.id, l); } catch { /* a route that does not draw is the route jobs' finding */ }
  await p.close2(); })));
if (PART !== 'rows') { const VERBS = ['add', 'create', 'new', 'request', 'start', 'connect', 'declare', 'back up', 'restore', 'publish', 'offer', 'cluster', 'environment'];
  const p = await B.page(); await p.open('#/');
  for (const v of VERBS) { try { await p.keyboard.press('Control+k'); await p.locator('#sq').fill(v, { timeout: 4000 }); await p.waitForTimeout(500);
    for (const [h, l] of await p.evaluate(() => [...document.querySelectorAll('#sres a[href^="#/"], #sres [data-h], #sres [data-href]')].map((a) => [a.getAttribute('href') || a.dataset.h || a.dataset.href, a.textContent.trim().replace(/\s+/g, ' ').slice(0, 40)]))) if (h) addEntry(h, `palette "${v}"`, l);
    await p.keyboard.press('Escape'); } catch (e) { uncovered.push(`palette "${v}": ${e.message.split('\n')[0].slice(0, 80)}`); } }
  await p.close2(); }
// drive every entry (one per goal and address) to its draft, then press its primary with nothing chosen
const driven = [];
await Promise.all([...entries.values()].map((e) => slot(async () => { const p = await B.page(); const nm = namesOf(e.href);
  try { await p.open(e.href); let s = await shapeOf(p, nm); for (let i = 0; i < 10 && !s.fields.length; i++) { await p.waitForTimeout(400); s = await shapeOf(p, nm); } /* a draft a late read draws: its fields, not the frame before them */ let r = null;
    if (s.primary && !s.primary.dis) { await p.locator('main .btn.primary:visible, main button.primary:visible, main [data-cfnext]:visible').last().click({ timeout: 4000 }).catch(() => {}); await p.waitForTimeout(400); await p.settle(); r = await shapeOf(p, nm); }
    driven.push({ ...e, s, r }); } catch (x) { uncovered.push(`${e.goal} ${e.href}: ${x.message.split('\n')[0].slice(0, 80)}`); }
  await p.close2(); })));
for (const g of GOALS) { const es = driven.filter((d) => d.goal === g.id).sort((a, b) => a.href.localeCompare(b.href)); if (!es.length) { log.push(`${g.id}: no entry point reaches ${[...g.kinds].join(', ')}`); continue; }
  log.push(`${g.id} (${g.title.slice(0, 60)}): ${es.length} entry points`);
  for (const d of es) log.push(`  ${d.href} from ${[...d.from].slice(0, 4).join('; ')}${d.from.size > 4 ? ` +${d.from.size - 4}` : ''}\n    draft: ${sig(d.s)} · primary ${d.s.primary ? `"${d.s.primary.label}"${d.s.primary.dis ? ' disabled' : ''}` : 'none'}${d.r ? ` · with nothing chosen: ${d.r.hash !== d.s.hash ? 'moves to ' + d.r.hash : d.r.errs.length ? 'refuses ' + (d.r.codes.join(',') || '(no code)') + ': ' + d.r.errs[0] : 'stays'}` : ''}`);
  const shapes = new Map(); for (const d of es) { const k = sig(d.s); (shapes.get(k) || shapes.set(k, []).get(k)).push(d); }
  // a goal whose entries open different first screens of the same flow kind is one divergence; another flow kind (a list
  // that links on) is a different stage, compared within its kind
  // the same object only: two environments, offerings or golden paths draw their own fields (a temporary environment its
  // lifetime), so entries are compared when they open the same thing
  const byKind = new Map(); for (const d of es) { const k = kindOf(d.s.hash) + (namesOf(d.href).length ? ` (${namesOf(d.href).sort().join(', ')})` : '') + insAt(d.href); (byKind.get(k) || byKind.set(k, []).get(k)).push(d); }
  for (const [k, ds] of byKind) { const ss = new Map(); for (const d of ds) { const x = sig(d.s); (ss.get(x) || ss.set(x, []).get(x)).push(d); }
    if (ss.size > 1) findings.push(`goal ${g.id} ${k}: ${ss.size} different drafts from ${ds.length} entry points: ${[...ss.entries()].map(([x, v]) => `[${x}] from ${v.map((d) => d.href).slice(0, 3).join(' ')}`).join(' ≠ ')}`);
    for (const ds2 of ss.values()) { if (ds2.length < 2) continue;
      const diff = new Set(); for (const f of ds2[0].s.fields) { const vals = new Set(ds2.map((d) => d.s.defaults[f]).filter((v) => !namesOf(d0(ds2).href).includes(v))); const own = ds2.filter((d) => namesOf(d.href).some((n) => (d.s.defaults[f] || '').includes(n))); if (vals.size > 1 && own.length < ds2.length) diff.add(f); }
      if (diff.size) findings.push(`goal ${g.id} ${k}: the same draft starts with different defaults (${[...diff].join(', ')}) from ${ds2.map((d) => d.href).slice(0, 4).join(' ')}`);
      const ref = new Set(ds2.map((d) => (d.r ? `${d.r.hash === d.s.hash ? '' : 'moves '}${d.r.codes.join(',')}|${d.r.next}` : 'no primary'))); if (ref.size > 1) findings.push(`goal ${g.id} ${k}: the same draft refuses or moves on differently with nothing chosen (${[...ref].join(' ≠ ')}) from ${ds2.map((d) => d.href).slice(0, 4).join(' ')}`);
      const nx = new Set(ds2.map((d) => d.s.primary?.label || 'none')); if (nx.size > 1) findings.push(`goal ${g.id} ${k}: the same draft names its next step differently (${[...nx].join(' ≠ ')})`); } } }
function d0(a) { return a[0]; }
// an environment inserted between two steps of a ladder splits the step there, and only that insert offers to move its checks
// to the new step (EnvCreate's "Move them to the step into ..."); one inserted before the first or after the last splits
// nothing (divergence-rows.yaml, D11): the two are different drafts of one goal, never a divergence
function insAt(h) { const f = new URLSearchParams(h.split('?')[1] || '').get('focus') || ''; const m = f.match(/^ins:([^:]+):(\d+)$/); if (!m) return '';
  const i = +m[2]; return i > 0 && i < m[1].split('>').length ? ' between two steps' : ' at an end'; }
// two use cases that share a flow find the same divergence once, naming both
{ const m = new Map(); for (const f of findings.splice(0)) { const x = f.match(/^goal (\S+) (.*)$/); if (!x) { findings.push(f); continue; } (m.get(x[2]) || m.set(x[2], []).get(x[2])).push(x[1]); } for (const [t, ids] of m) findings.push(`goal ${ids.join(', ')} ${t}`); }

// ---- rows: the 27 divergent paths of section 3 ----
const rowOut = [];
for (const row of ROWS.filter(() => PART !== 'goals')) { if (row.na) { rowOut.push(`${row.id} ${row.action}: n/a (${row.na})`); continue; }
  const got = await Promise.all(row.places.map((pl) => slot(async () => { const p = await B.page(); const nm = namesOf(pl.at);
    try { await p.open(pl.at);
      if (pl.menu) { const m = p.locator('main .ph button[aria-label="More actions"], main button[aria-label="More actions"]').first(); if (await m.count()) { await m.click({ timeout: 3000 }).catch(() => {}); await p.waitForTimeout(300); } }
      let label = '';
      if (pl.key) { await p.keyboard.press(pl.key); label = pl.key; }
      else if (pl.find) { const re = new RegExp(pl.find, 'i');
        const h = await p.evaluateHandle((src) => { const re = new RegExp(src, 'i'); const vis = (x) => x.checkVisibility?.({ checkOpacity: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
          return [...document.querySelectorAll('main a[href], main button, main summary, main [role=button], main [role=menuitem], header a, header button, .ovm-l button, .ovm-l a, [role=menu] [role=menuitem], #dlg-root button')].find((x) => vis(x) && re.test((x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' '))) || null; }, pl.find);
        const el = h.asElement(); if (!el) { await p.close2(); return { pl, found: false }; }
        label = (await el.evaluate((x) => (x.getAttribute('aria-label') || x.textContent).trim().replace(/\s+/g, ' ').slice(0, 50))); void re;
        if (pl.want === 'absent') { await p.close2(); return { pl, found: true, label }; }
        await el.scrollIntoViewIfNeeded({ timeout: 2000 }).catch(() => {}); await el.click({ timeout: 4000 }).catch(() => el.evaluate((x) => x.click())); }
      // a drawer or dialog may open after a slow read: wait for one (at most 2.5 s) before reading what opened
      await p.waitForFunction(() => [...document.querySelectorAll('#dlg-root .dlg, [role=dialog]:not([hidden]), .drawer.on, #sq')].some((d) => d.checkVisibility()), null, { timeout: 2500 }).catch(() => {});
      await p.waitForTimeout(300); await p.settle(); const s = await shapeOf(p, nm); await p.close2(); return { pl, found: true, label, s };
    } catch (x) { await p.close2(); return { pl, found: false, err: x.message.split('\n')[0].slice(0, 80) }; } })));
  const home = row.home ? new RegExp(row.home) : null; const rl = [`${row.id} ${row.action}${home ? ` (home ${row.home})` : ''}`];
  const live = got.filter((g) => g.s); const ss = new Map(); for (const g of live) { const k = rsig(g.s); (ss.get(k) || ss.set(k, []).get(k)).push(g); }
  for (const g of got) { const where = `${g.pl.at}${g.pl.find ? ` "${g.label || g.pl.find}"` : g.pl.key ? ` ${g.pl.key}` : ' (address)'}`;
    if (g.pl.want === 'absent') { if (g.found) { findings.push(`row ${row.id} ${row.action}: ${where} offers it, and the row keeps it on its one path only`); rl.push(`  FAIL ${where}: offered here`); } else rl.push(`  ok   ${g.pl.at}: not offered (${g.pl.find})`); continue; }
    if (!g.found) { uncovered.push(`row ${row.id}: ${g.pl.at} draws no control matching ${g.pl.find}${g.err ? ' (' + g.err + ')' : ''}`); rl.push(`  ?    ${g.pl.at}: no control matching ${g.pl.find} (uncovered)`); continue; }
    const k = rsig(g.s); const atHome = home && home.test(g.s.hash);
    const bad = home ? !atHome : ss.size > 1 && (ss.get(k).length < Math.max(...[...ss.values()].map((v) => v.length)) || [...ss.values()].every((v) => v.length === 1) && g !== live[0]);
    rl.push(`  ${bad ? 'FAIL' : 'ok  '} ${where} → ${g.s.hash}${g.s.ov ? ' ' + g.s.ov : ''} "${g.s.head}"`);
    if (bad) findings.push(`row ${row.id} ${row.action}: ${where} opens ${g.s.hash}${g.s.ov ? ' ' + g.s.ov : ''} "${g.s.head}"${home ? `, not the one path (${row.home})` : `, unlike ${[...ss.keys()].filter((x) => x !== k).slice(0, 2).map((x) => `[${x}]`).join(' ')}`}`); }
  rowOut.push(...rl); }
await B.close();
const out = path.join(ENV.ART, 'divergence.txt');
fs.writeFileSync(out, [`# goal-divergence ${new Date().toISOString()} · ${GOALS.length} goals with a flow, ${entries.size} entry points`, '', '## goals', ...log, '', '## section 3 rows', ...rowOut, '', '## uncovered (a place or entry the job could not drive)', ...uncovered, '', '## findings', ...findings].join('\n') + '\n');
console.log(`divergence: ${out} (${GOALS.length} goals, ${entries.size} entry points, ${ROWS.length} rows, ${uncovered.length} uncovered)`);
finish('goal-divergence', findings, `${GOALS.length} goals, ${ROWS.filter((r) => !r.na).length} rows driven`);
