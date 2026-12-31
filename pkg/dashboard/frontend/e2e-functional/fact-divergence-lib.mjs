// fact-divergence-lib: what fact-divergence.mjs reads off a settled page (COLLECT, run in the page) and the six rules it
// holds those readings to (judge, run in node), apart from the browser walk so the probes (fact-divergence-probe.mjs) hold
// each rule to a constructed page. The seven rules (unified audit round 16, RC12 RC06 RC60 RC10 RC02 RC85; round 17 rule 7):
//   1 equal fact, equal number   one fact key over one scope reads one number on every route and component (a figure, or a
//                                fact said in words), the number the served fact (GET /api/facts with that scope) holds,
//                                (a sum and its parts are rule 7's)
//   2 a figure equals its rows   a figure that heads a list equals the list's de-duplicated rows, or the list says how many
//                                more it folds ("+N more", "Show all N", the pager's "of N") consistently
//   3 settled means known        once the facts settle no surface says unknown, could not read or still reading, unless the
//                                fixture failed that read; an empty fixture says empty, never unknown
//   4 one status per object      an object (service, Stage, cluster, team, environment) reads one tone everywhere
//   5 one answer per person      every control the one permission path draws (data-may-ask) is offered exactly when the served
//                                person.may allows it, a known owner never reads as unknown to the gate, every To do figure
//                                is the served todo.* fact, and no read says "a change nobody on this page made"
//   6 scope is honoured          a page filtered by Showing draws its figures over that team, each the fact read with it;
//                                a Home lens whose objects belong to no team (found running, no owner, not described)
//                                looks across everything, as its banner says, so its page draws no team's figure. A fact
//                                the server takes no team for (pkg/facts Def.Scopes: the Audit log's registries, the
//                                reader's offerings) is the same under every team: drawing it is no breach
//   7 related facts agree       every relation the facts registry declares between DIFFERENT facts (pkg/facts Relations,
//                                testdata/facts-relations.json) holds on the rendered page: a sum drawn with two of its
//                                parts draws every part and adds up (a legend and its headline); a subset never draws more
//                                than its whole, and a share drawn beside a different whole says it "of" that whole; a
//                                page never says "Nothing to do" over a scope whose open problems it does not name who
//                                fixes (reason); a figure that opens its rows is drawn as a link to them (opens); and
//                                one object reads one state word on every page (oneword); and no page says "a version Pacto cannot name" for a service and
//                                environment whose served versions name what runs there (names)
//                                The relations about a person's own flow (lane flow, kinds pristine, refresh and landing)
//                                hold here too: pristine (a page nobody typed in shows no field error, no refusal of its
//                                values and no failed check), refresh (N background refreshes leave every open form and
//                                drawer mounted) and landing (every next step lands on a page that draws, uses every
//                                setting its address carries, focuses what it names and lets the reader act, at their level)
//                                and a figure of a key registered person-scoped (addressed: pkg/facts Def.PersonScoped,
//                                a fleet fact never reads its viewer) stands in words addressed to its reader (you, your,
//                                To do), never as the fleet's ("3 decisions wait at a gate" from todo.decide)
//   8 one figure, one place      (maintainer decision 2026-12-29) every number a page draws is a figure of a registered key
//                                (FactFig, factAttrs, figAttrs, or a fact said in words): a bare number in visible text
//                                (a chip, a legend, a plate, a path chip, a tab, a fold summary, a map label) is a
//                                violation. A version, a date, a clock time, a duration, a name holding digits, a score
//                                or threshold, a step of a wizard, a workload's replicas and a pager are values, never
//                                counts (a range of anything else is two counts); a drawing that declares its keys
//                                (data-fig-home, kit/Fig fig=, each key of one home) draws their figures at their home in what
//                                the drawing itself draws (SVG text, the isometric stage's svg, a bar's value), never in its
//                                caption, legend, foot, aside or prose; a spend in a currency the cost lens formats is a value
//                                only on its home, Metrics' Cost lens. A home is a page by the router's same-page rule
//                                (pageKey: a page and its tabs). And a figure drawn
//                                away from its key's home (pkg/facts homes.go, testdata/facts-homes.json) is the identical
//                                fact its home draws: the same key over the same scope, else it is a link with no number
// A violation is { a, route, key, seen, where }; the walk adds fixture and persona.
import fs from 'fs';
import { sameOwner, sameTeam, teamKey, teamOwnerKey } from '../src/lib/team.ts';
import { pageKey } from '../src/app/pageKey.ts';
// the relations the server declares, written by examples/demo TestRelationsGolden: rule 7 holds every page to each
export const RELATIONS = JSON.parse(fs.readFileSync(new URL('../src/app/data/testdata/facts-relations.json', import.meta.url), 'utf8'));
// rule 8: every key's home, written by pkg/facts TestHomesGolden
export const HOMES = JSON.parse(fs.readFileSync(new URL('../src/app/data/testdata/facts-homes.json', import.meta.url), 'utf8'));
// pk: the page a route shows, by the router's one same-page rule (router.ts pageKey: a page's tabs are that page); the query
// is the page's filter, never its place
const pk = (route) => pageKey(route.replace(/^#/, '').split('?')[0] || '/');
const esc = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
// homeRx: a home route as a regex over a page key: ":name" one segment (vals[name] when the figure names that object), "*"
// one segment, a trailing "/*" any rest. A home covers no sub-page the router does not fold into it
const homeRx = (h, vals = {}) => { const segs = pk(h).split('/'); const tail = segs.length > 1 && segs.at(-1) === '*' ? (segs.pop(), '(?:/.*)?') : '';
  return new RegExp('^' + segs.map((s) => (s === '*' ? '[^/]+' : s[0] === ':' ? (vals[s.slice(1)] != null ? esc(vals[s.slice(1)]) : '[^/]+') : esc(s))).join('/') + tail + '$'); };
// onHome: route (an address or a link's href, with its # and query) is on home's page. homeRx is a regex over a page key
// (pk), never over an address: a caller that tested an address with it never matched a home (stress.spec's total check
// read every link to the Audit log as leading nowhere), so only this and the rules here test it
export const onHome = (home, route) => homeRx(home).test(pk(route.replace(/^[^#]*/, '')));
// SCOPE_HOMES: a population taken over ONE object's scope is counted on that object's page (pkg/facts scopeHomes, written
// to testdata/facts-scope-homes.json by TestScopeHomesGolden): its dimensions joined by "+", each ":name" its value. A key
// over {object} is at home on its own key's home with that object in its ":name" segments (homeVals)
export const SCOPE_HOMES = JSON.parse(fs.readFileSync(new URL('../src/app/data/testdata/facts-scope-homes.json', import.meta.url), 'utf8'));
// the object's own segment: its value as the page's address writes it (a team key "team:media" is the team media)
const seg = (k, v) => encodeURIComponent(k === 'team' ? teamKey(String(v)) : String(v));
const scopeJSON = (at) => { try { const sc = JSON.parse(at || '{}'); return sc && typeof sc === 'object' ? sc : {}; } catch { return {}; } };
// OBJECT_DIMS: the scope dimensions that name one object; a figure with none is unscoped (a window is no object)
const OBJECT_DIMS = ['object', 'team', 'domain', 'cluster', 'service', 'env'];
// homeVals: a home's ":name" segments filled from the figure's scope: an {object} fills them in order ("svc/env" fills
// both), else each by its own dimension (":team" from team). A scoped figure fills an unnamed segment with nothing, so
// it is at home only on its own object's page; an unscoped figure (the key's own whole) keeps the wildcard
const homeVals = (h, sc) => { const ps = (h.match(/:[a-z]+/g) || []).map((p) => p.slice(1));
  if (!ps.length || !OBJECT_DIMS.some((k) => sc[k])) return {};
  const vs = sc.object ? String(sc.object).split('/') : [];
  return Object.fromEntries(ps.map((p, i) => [p, sc.object ? (vs.length === ps.length ? seg('', vs[i]) : '\0') : sc[p] ? seg(p, sc[p]) : '\0'])); };
const scopeHome = (sc, route) => {
  const dims = Object.keys(sc).filter((k) => sc[k]).sort();
  const h = SCOPE_HOMES[dims.join('+')]; if (!h) return false;
  return homeRx(h, Object.fromEntries(dims.map((k) => [k, seg(k, sc[k])]))).test(pk(route));
};
// atHome: route is key's home (its ":name" segments the object the figure is taken over), or the page of the one object
// the figure's scope names; the drill is one overlay on every page, so a drill figure is at home wherever the drill is open
export const atHome = (key, route, at = '') => { const h = HOMES[key];
  if ((key === 'drill' || key.startsWith('drill.')) && /[?&]drill=/.test(route)) return true;
  const sc = scopeJSON(at);
  return (!!h && homeRx(h, homeVals(h, sc)).test(pk(route))) || scopeHome(sc, route); };
// famHomes: the homes of a key a drawing declares (data-fig-home, kit/Fig fig=): its own, else every home of the keys of
// that family. A family whose keys live on more than one home names no one home, and fails rule 8 where it is declared
export const famHomes = (k) => (HOMES[k] ? [HOMES[k]] : [...new Set(Object.entries(HOMES).filter(([kk]) => kk.startsWith(k + '.')).map(([, h]) => h))]);

// ---- in the page ----
// COLLECT: the page's figures, lists, words, statuses and controls, read once the facts settled. Self-contained: it runs in
// the page through page.evaluate, and in the probes on a constructed page.
export const COLLECT = () => {
  const vis = (x) => !!x && x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && !x.closest('[aria-hidden=true], [inert], .visually-hidden');
  const T = (x) => (x?.textContent || '').replace(/\s+/g, ' ').trim();
  const num = (t) => { const m = (t || '').match(/(\d[\d,]*(?:\.\d+)?)\s*([kKM])?\b/); if (!m) return null; let n = Number(m[1].replace(/,/g, '')); if (m[2]) n *= m[2] === 'M' ? 1e6 : 1e3; return n; };
  const head = (x) => { let e = x; while (e && e !== document.body) { let s = e.previousElementSibling; while (s) { if (/^H[1-4]$/.test(s.tagName) || s.matches?.('summary, .h4, legend')) return T(s).slice(0, 60); s = s.previousElementSibling; } e = e.parentElement; if (e && /^H[1-4]$/.test(e.tagName)) return T(e).slice(0, 60); } return ''; };
  // the component a figure is drawn in: the place the audit names it by
  const comp = (x) => x.closest('#side, nav[aria-label], .badge, .nb') ? 'badge' : x.closest('svg, canvas, .disc, .bub, .bubs') ? 'circle' : x.closest('h1, h2, h3, h4, summary, .h4, legend') ? 'heading' : x.closest('aside, .rail, [class*=rail]') ? 'rail' : x.closest('.tabs') ? 'tab' : x.closest('li, tr, [role=row]') ? 'list' : x.closest('.plate, .card, .tile, .ph') ? 'plate' : x.closest('.lens, .modebar, [role=status]') ? 'banner' : 'text';
  const root = document.querySelector('main') || document.querySelector('#app') || document.body;
  // said (rule 7): the sentence a figure stands in and the visible heading of every section around it, read whole (a
  // visually hidden landmark heading, "What the contracts give you", addresses nobody on the screen)
  const said = (x) => { const hs = []; for (let s = x.parentElement?.closest('section, article, aside, .card, details, [role=region]'); s; s = s.parentElement?.closest('section, article, aside, .card, details, [role=region]')) { const h = [...s.querySelectorAll(':scope > h1, :scope > h2, :scope > h3, :scope > h4, :scope > summary, :scope > .h4, :scope > header h1, :scope > header h2, :scope > header h3, :scope > div > h2, :scope > div > h3')].find(vis); if (h) hs.push(T(h).slice(0, 60)); }
    return { sent: T(x.closest('p, li, h1, h2, h3, h4, summary, td, dd, label, [role=status]') || x).slice(0, 160), sec: hs.join(' / ') }; };
  // a heading's figure opens its rows when the heading heads that fact's own list and every row there is a link to one of
  // them (EnvPanel "To look at 13 Stages" over the Stages it counts): the rows are the way to open them
  const opensBelow = (e) => { const h = e.closest('h1, h2, h3, h4, .h4'); if (!h) return false; for (let s = h.nextElementSibling; s && !/^H[1-4]$/.test(s.tagName) && !s.matches('.h4'); s = s.nextElementSibling) { const l = s.matches(`[data-fact-list="${e.dataset.fact}"]`) ? s : s.querySelector(`[data-fact-list="${e.dataset.fact}"]`); if (l) { const rs = [...l.children].filter(vis); return rs.length > 0 && rs.every((r) => r.querySelector('a[href]')); } } return false; };
  const figs = [];
  for (const e of document.querySelectorAll('[data-fact]')) {
    if (!vis(e) || e.querySelector('[data-fact]')) continue; // a wrapper names the figure inside it
    const t = e.tagName === 'CANVAS' ? '' : T(e); const unknown = /^unknown$/i.test(t) || /unknown, Pacto cannot tell/.test(e.title || ''); const loading = t === '…' || e.title === 'reading…';
    if (e.tagName === 'CANVAS') continue; // the map's canvas carries its fact for its label only
    const n = loading || unknown ? null : e.dataset.factValue != null && e.dataset.factValue !== '' && num(t) == null ? Number(e.dataset.factValue) : num(t);
    const blk = T(e.closest('p, li, h1, h2, h3, h4, summary, td, .tile, .card, .lg, [role=status], div') || e.parentElement).slice(0, 200);
    figs.push({ key: e.dataset.fact, at: e.dataset.factAt || '', of: e.dataset.factOf || '', val: e.dataset.factValue ?? '', text: t.slice(0, 50), n, unknown, loading, comp: comp(e), where: head(e), blk, link: !!e.closest('a[href]') || opensBelow(e), ...said(e) });
  }
  // a fact said in words (data/fact.svelte.ts factSaid notes each one, __pactoFactsSaid): every visible text outside a figure
  // that holds those words is that fact over its scope, held like any figure
  const saidAll = window.__pactoFactsSaid ? window.__pactoFactsSaid() : [];
  if (saidAll.length) {
    const texts = []; const tws = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let nd = tws.nextNode(); nd; nd = tws.nextNode()) { const el = nd.parentElement; const t = (nd.nodeValue || '').replace(/\s+/g, ' '); if (!/\d/.test(t) || !el || el.closest('[data-fact], script, style, code, pre, textarea') || !vis(el)) continue; texts.push([t, el]); }
    const esc = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); const got = new Set();
    for (const sd of saidAll) { const re = new RegExp('(^|[^\\d.,])' + esc(sd.text) + '(?!\\w)');
      for (const [t, el] of texts) { if (!re.test(t)) continue; const k = sd.key + '|' + JSON.stringify(sd.scope) + '|' + comp(el) + '|' + head(el); if (got.has(k)) continue; got.add(k);
        figs.push({ key: sd.key, at: JSON.stringify(sd.scope || {}), of: '', val: String(sd.total), text: t.slice(0, 50), n: sd.total, unknown: false, loading: false, comp: comp(el), where: head(el), said: true, ...said(el) }); } }
  }
  // lists a figure heads: a heading holding one figure, then the rows up to the next heading
  const lists = [];
  for (const h of root.querySelectorAll('h2, h3, h4, summary, .h4')) {
    if (!vis(h)) continue; const fs = [...h.querySelectorAll('[data-fact]')].filter((x) => vis(x) && !x.querySelector('[data-fact]'));
    if (fs.length !== 1) continue; const f = fs[0]; const n = num(T(f)); if (n == null || /unknown|…/.test(T(f))) continue;
    const box = h.tagName === 'SUMMARY' ? h.parentElement : null; const rows = new Set(); let more = null; let all = null; let of = null;
    const scan = (el) => { for (const li of el.querySelectorAll('li, tr:not(:first-child), [role=row]')) { if (!vis(li) || li.parentElement.closest('li') || li.querySelector('.more-row')) continue; const k = (li.querySelector('a[href]')?.getAttribute('href') || T(li)).slice(0, 120); if (k) rows.add(k); }
      const tx = T(el); const m1 = tx.match(/\+\s?(\d[\d,]*) more/); if (m1) more = Number(m1[1].replace(/,/g, '')); const m2 = tx.match(/Show all (\d[\d,]*)/i); if (m2) all = Number(m2[1].replace(/,/g, '')); const m3 = tx.match(/\bof (\d[\d,]*)\b/); if (m3 && el.querySelector('.pager, [data-pager], nav[aria-label*=age]')) of = Number(m3[1].replace(/,/g, '')); };
    if (box) { for (const c of box.children) if (c !== h) scan(c); } else { let s = h.nextElementSibling; while (s && !/^H[1-4]$/.test(s.tagName) && !s.matches('.h4')) { if (vis(s)) scan(s); s = s.nextElementSibling; } }
    if (!rows.size) continue;
    lists.push({ key: f.dataset.fact, at: f.dataset.factAt || '', n, rows: rows.size, more, all, of, where: T(h).slice(0, 60) });
  }
  // FactList: its rows are the fact's page; with no pager they are all of it
  const factLists = [...root.querySelectorAll('[data-fact-list]')].filter(vis).map((l) => ({ key: l.dataset.factList, at: l.dataset.factAt || '', rows: new Set([...l.children].filter(vis).map((c) => T(c).slice(0, 120))).size, pager: !!l.parentElement?.querySelector('.pager, [data-pager]'), where: head(l) }));
  // the words a settled page must not say: every visible text block of the page, the sidebar and the toasts
  const words = []; const seen = new Set();
  const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let nd = tw.nextNode(); nd; nd = tw.nextNode()) {
    const s = nd.nodeValue; if (!s || !/unknown|could not read|couldn.t read|cannot tell|still reading|Reading/i.test(s)) continue;
    const el = nd.parentElement; if (!el || !vis(el) || el.closest('script, style, code, pre, .cm-editor, textarea, #dlg-root .code')) continue;
    const blk = el.closest('p, li, h1, h2, h3, h4, summary, td, button, a, label, .more, .toast-t, [role=status], div') || el; const t = T(blk).slice(0, 160);
    if (!seen.has(t)) { seen.add(t); words.push({ text: t, comp: comp(blk), where: head(blk) }); }
  }
  const waiting = [...document.querySelectorAll('.waiting, [data-waiting], [aria-busy=true]')].filter((x) => vis(x) && x.id !== 'app').map((x) => T(x).slice(0, 80) || x.tagName.toLowerCase());
  // statuses: a row that names one object and draws one tone
  const ENT = /^#\/(services|stages|clusters|teams|environments|offerings|domains)\/([^?#]+)/;
  const TONE = (r) => { const t = new Set(); for (const g of r.querySelectorAll('.g, .st, .pill, [class*=tone-]')) { if (!vis(g)) continue; const c = typeof g.className === 'string' ? g.className : g.className?.baseVal || ''; const m = c.match(/\b(?:g-|tone-)?(ok|warn|err|wait)\b/); if (m) t.add(m[1]); }
    const tx = T(r); if (/✕/.test(tx)) t.add('err'); if (/▲/.test(tx)) t.add('warn'); if (/✓/.test(tx) && !/✕|▲/.test(tx)) t.add('ok'); return t; };
  const status = [];
  for (const a of root.querySelectorAll('a[href^="#/"], [data-ent]')) {
    if (!vis(a)) continue; const h = a.getAttribute('href') || ''; const m = h.match(ENT); const ent = a.dataset.ent || (m ? `${m[1]}:${decodeURIComponent(m[2]).replace(/\/$/, '')}` : ''); if (!ent || /\/(data|edit|create)\b/.test(h)) continue;
    const r = a.closest('li, tr, .tile, .card, [role=row]'); if (!r || r.closest('nav, #side, .crumb')) continue;
    const ents = new Set([...r.querySelectorAll('a[href^="#/"], [data-ent]')].map((x) => x.dataset.ent || (x.getAttribute('href') || '').match(ENT)?.slice(1, 3).join(':')).filter(Boolean)); if (ents.size !== 1) continue;
    const t = TONE(r); if (t.size !== 1) continue; status.push({ ent, tone: [...t][0], comp: comp(r), where: head(r), text: T(r).slice(0, 70) });
  }
  // controls of the one permission path (kit/Act: data-may-ask)
  const acts = [...document.querySelectorAll('[data-may-ask]')].filter(vis).map((b) => { const d = b.getAttribute('aria-describedby'); const why = (d && T(document.getElementById(d))) || b.title || '';
    return { ask: b.dataset.mayAsk, label: (b.getAttribute('aria-label') || T(b)).slice(0, 50), enabled: !b.disabled && b.getAttribute('aria-disabled') !== 'true' && b.getAttribute('aria-busy') !== 'true', busy: b.getAttribute('aria-busy') === 'true', why: why.slice(0, 160), where: head(b) }; });
  // a write offered outside the one permission path (no data-may-ask): enabled, worded as a write (r4-act-viewonly's words)
  const WRITE = /^(?:✓\s*)?(publish|review and publish|approve|re-approve|accept|create|new service|join|sign|restore|back up|request|declare|take ownership|add to draft|add to a service|give an agent|let an agent)\b/i;
  const writes = [...root.querySelectorAll('button, a.btn, [role=button]')].filter((b) => vis(b) && !b.closest('[data-may-ask]') && !b.hasAttribute('data-may-ask') && !b.disabled && b.getAttribute('aria-disabled') !== 'true' && WRITE.test((b.getAttribute('aria-label') || T(b)))).map((b) => ({ label: (b.getAttribute('aria-label') || T(b)).slice(0, 50), where: head(b) }));
  // rule 7: what a page claims there is none of (data-none: the key, data-fact-at: its scope; data-none-reason: it says why
  // and who acts instead), and every place it says it cannot name a version
  const nones = [...document.querySelectorAll('[data-none]')].filter(vis).map((x) => ({ key: x.dataset.none, at: x.dataset.factAt || '', reason: x.hasAttribute('data-none-reason') || !!x.querySelector('[data-none-reason]'), text: T(x).slice(0, 120), where: head(x) }));
  const unnamed = []; const tu = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let nd = tu.nextNode(); nd; nd = tu.nextNode()) { if (!/cannot name/i.test(nd.nodeValue || '') || !/version/i.test(nd.nodeValue || '')) continue; const el = nd.parentElement; if (!el || !vis(el) || el.closest('script, style, code, pre, textarea')) continue; unnamed.push({ text: T(el).slice(0, 120), where: head(el) }); }
  // rule 7 (oneword): every state word a page draws for one object (data-state-of, data-state-word)
  const stateWords = [...document.querySelectorAll('[data-state-of]')].filter(vis).map((x) => ({ obj: x.dataset.stateOf, word: x.dataset.stateWord || T(x).slice(0, 60), where: head(x) }));
  // rule 7 (R17-21): a lens banner states its count (a figure of a served fact) in every mode
  const lenses = [...document.querySelectorAll('[data-lens]')].filter(vis).map((x) => ({ lens: x.dataset.lens, fig: [...x.querySelectorAll('[data-fact]')].some(vis), text: T(x).slice(0, 100) }));
  // rule 7 pristine: what a page nobody typed in says about its fields: a field error shown, a field marked invalid, a
  // refusal of the values or a check that could not run (the walk never types, so each is said before input)
  const PRISTINE = /Fix this before you continue|could not check these values|refused the request at|is required: give\b/;
  const pristine = [...document.querySelectorAll('.ferr, [aria-invalid=true], [data-act-why], [data-form-why]')].filter((x) => vis(x) && !x.closest('.cm-editor, code, pre') && (x.getAttribute('aria-invalid') === 'true' || (x.matches('.ferr') && T(x)) || PRISTINE.test(T(x))))
    .map((x) => ({ text: (x.getAttribute('aria-invalid') === 'true' ? `field "${x.getAttribute('aria-label') || x.getAttribute('name') || x.dataset.field || x.tagName.toLowerCase()}" marked invalid` : T(x)).slice(0, 140), where: head(x) }));
  // rule 7 landing: the next steps the page offers (a drill's, the builder's, a Result's), followed by the walk
  // role: data-next-role, act when the step asks an operation of its reader where it lands, look when it opens a page to read
  const nexts = [...document.querySelectorAll('[data-dc-next], [data-cb-nextact], [data-cf-next]')].filter((a) => vis(a) && a.getAttribute('href')?.startsWith('#/')).map((a) => ({ href: a.getAttribute('href'), text: T(a).slice(0, 100), role: a.dataset.nextRole || '', where: head(a) }));
  // rule 7 once: a sentence a page says twice (a notice, a restriction, a reason) and an action offered twice to the same place
  // (two buttons or links of one label and one address), outside a list of rows, where repeating is the list's job
  // an open modal dialog or drawer is what the reader is in: its own repeats count, the page behind it is out of reach
  const once = [...document.querySelectorAll('[role=dialog][aria-modal=true], dialog[open]')].find(vis) ?? root;
  const seenT = new Map(); const seenA = new Map(); const repeats = [];
  for (const x of once.querySelectorAll('p, .callout, [role=status], [role=note], small, [data-act-why]')) {
    if (!vis(x) || x.closest('li, [role=listitem], tr, [role=row], code, pre, .cm-editor, nav, #side') || x.querySelector('p, .callout')) continue;
    // its first sentence: the same fact said with another tail is still said twice
    const t = T(x); const k = t.split(/(?<=[.:;])\s/)[0].toLowerCase(); if (k.length < 30) continue; if (seenT.has(k)) { if (seenT.get(k) === 1) repeats.push({ kind: 'fact', text: t.slice(0, 120), where: head(x) }); seenT.set(k, 2); } else seenT.set(k, 1);
  }
  for (const b of once.querySelectorAll('a[href].btn, button.btn, a.btn')) {
    if (!vis(b) || b.closest('li, [role=listitem], tr, [role=row], nav, #side, .pager')) continue;
    const k = ((b.getAttribute('aria-label') || T(b)) + '|' + (b.getAttribute('href') || b.dataset.mayAsk || '')).toLowerCase(); if (!T(b)) continue;
    if (seenA.has(k)) { if (seenA.get(k) === 1) repeats.push({ kind: 'action', text: (b.getAttribute('aria-label') || T(b)).slice(0, 80), where: head(b) }); seenA.set(k, 2); } else seenA.set(k, 1);
  }
  // identities (R17-20, RC38): every team a page names, as its link or entity names it, with the words it is drawn with
  const idents = [...root.querySelectorAll('a[href^="#/teams/"], [data-ent^="team:"]')].filter(vis).map((a) => ({ raw: a.dataset.ent?.slice(5) || decodeURIComponent((a.getAttribute('href') || '').slice(8).split(/[?#/]/)[0]), text: T(a).slice(0, 60), where: head(a) }));
  // rule 7: the groups a canvas draws, in its own words (data-groups: key, count shown, the served whole population, the words)
  // rule 7 (R17-21): a filter chip not picked is a choice: never struck through as if it were none
  const struck = [...document.querySelectorAll('[role=group][aria-label^="Filter"] .chip[aria-pressed=false]')].filter((c) => vis(c) && getComputedStyle(c).textDecorationLine.includes('line-through')).map((c) => T(c).slice(0, 60));
  // rule 7 (R17-03): each change chip's "goes on its own" mark and the Stage it goes into
  const chips = [...document.querySelectorAll('[data-tok][data-step-of]')].filter(vis).map((c) => ({ obj: c.dataset.stepOf, auto: c.dataset.auto === '1', text: T(c).slice(0, 60) }));
  const canvasMarks = [...document.querySelectorAll('canvas[data-marks]')].filter((c) => !c.closest('[hidden]')).flatMap((c) => { try { return [JSON.parse(c.dataset.marks || '{}')]; } catch { return []; } });
  const canvasGroups = [...document.querySelectorAll('canvas[data-groups]')].filter((c) => !c.closest('[hidden]')).flatMap((c) => { try { return JSON.parse(c.dataset.groups || '[]'); } catch { return []; } });
  // rule 7 (R17-03): a page's sentence about a step and its gate list come from one evaluation: "no person decides" never
  // stands beside a gate that waits for a person
  const pageText = T(root);
  // rule 7 (R17-03): every readiness minimum a page says is one served minimum ("raise readiness … to 80", "meets 80")
  const minScores = [...new Set([...pageText.matchAll(/raise readiness(?: from \d+)? to (\d+)|readiness \d+ meets (?:min score )?(\d+)/g)].map((m) => m[1] ?? m[2]))]; const decides = { none: /no person decides/i.test(pageText), waits: /Waits for a person/.test(pageText) };
  // rule 8: every number drawn in visible text outside a figure (said facts taken out). Values are never counts: versions and
  // ranges, dates, clock times and zones, names holding digits, durations, a readiness score or minimum, a wizard's step
  const VALUES = [/\bpods\s+\d+\s+of\s+\d+\s+used\b|\bmoves in \d+ waves?\b/gi, /\b[vV]?\d+(?:\.\d+){1,3}(?:[-+][\w.]+)?\b/g, /[\^~><=]+\s?\d+(?:\.\d+)*/g, /\b\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}(?::\d{2})?(?:Z|[+-]\d{2}:?\d{2})?)?/g,
    /\b\d{1,2}:\d{2}(?::\d{2})?\b/g, /\b(?:GMT|UTC)[+-]\d{1,2}\b/g, /\b[\w-]*[A-Za-z][\w-]*\d[\w-]*\b|\b\d[\w-]*[A-Za-z][\w-]*\b/g,
    /\b\d+\s*(?:ms|s|sec|seconds?|min|minutes?|h|hours?|d|days?|w|weeks?|months?|years?)\b(?:\s+ago)?/gi, /\bstep \d+ of \d+\b/gi,
    /\breadiness reaches \d+(?: \(now \d+ of \d+\))?/g, /\b(?:readiness|minimum|min score|scores?)\s*:?\s+(?:(?:of|from|is|to)\s+)?\d+(?:\s*[–-]\s*\d+|\s+to\s+\d+|\s+of\s+\d+(?=\s*(?:%|points?\b)))?/gi, /\bfrom \d+ to \d+(?=:?\s*(?:replicas?\b|ResourceQuota\b))/gi,
    // a version series ("1.x"), a line of a file, a workload's replicas, a document's own version number, a range of scores ("80–100") and an
    // observed error budget are values of one object, never a count of a population
    /\b\d+\.x\b/g, /\bline \d+\b/gi, /\b\d+(?:\s+to\s+\d+)?\s+replicas?(?:,\s*\d+\s+now)?\b|\breplicas\s+\d+\b|\b\d+\s+more\s+pods?\b|\bResourceQuota\s+\S+/gi, /\b\d{7,}\b/g, /\b[Vv]ersion \d+\b/g, /\berror budget \d+%/gi,
    // a spend is the cost lens's figure (Cost's home is Metrics, 2026-12-29): an amount in a currency is a value there, and
    // a number with no fact anywhere else. A currency is one the lens can emit (kit money: Intl, currencyDisplay code): a
    // currency the page's cost lens serves (data-cur), or EUR, USD and GBP; never any ISO code ("CVE 12" is no spend)
    ...(/^#\/metrics(?:\?|$)/.test(location.hash) ? ((c) => [new RegExp(`\\b(?:${c})[\\s\\u00a0]?[\\d,.]+\\b|\\b[\\d.,]+[\\s\\u00a0]?(?:${c})\\b`, 'g')])([...new Set(['EUR', 'USD', 'GBP', ...[...document.querySelectorAll('[data-cur]')].map((e) => e.dataset.cur).filter((c) => /^[A-Z]{3}$/.test(c))])].join('|')) : [])];
  const strays = []; const tws8 = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const said8 = (saidAll || []).map((sd) => String(sd.text));
  // an element's own words read whole (its direct text, one node or several a template split): a value split across nodes
  // ("Scaling 0 to " "12" " replicas") is still one value
  const seen8 = new Set();
  for (let nd = tws8.nextNode(); nd; nd = tws8.nextNode()) {
    if (!/\d/.test(nd.nodeValue || '')) continue;
    // a drawing's label wrapped on lines (SVG tspans) is one label, read whole
    const tx = nd.parentElement?.closest('svg text'); const el = tx || nd.parentElement;
    if (!el || seen8.has(el)) continue; seen8.add(el);
    let t = tx ? ([...tx.querySelectorAll('tspan')].map((c) => c.textContent).join(' ') || [...tx.childNodes].filter((c) => c.nodeType === 3).map((c) => c.nodeValue).join('')) : [...el.childNodes].filter((c) => c.nodeType === 3).map((c) => c.nodeValue).join('');
    if (el.closest('[data-fact], [data-fig], script, style, code, pre, textarea, input, select, option, .mono, time, kbd, .cm-editor, #dlg-root .code, .pager, [data-pager], title') || !vis(el)) continue;
    // words quoted from an address or a field ("ins:test>prod:1", “2.0.0”) are values the reader typed or followed: one
    // token, no space, holding a non-digit; a quoted phrase ("4 services") or a bare quoted number ("12") is words like any other
    t = t.replace(/“(?=[^”\s]*[^\d”\s])[^”\s]*”|"(?=[^"\s]*[^\d"\s])[^"\s]*"/g, ' ');
    for (const x of said8) t = t.split(x).join(' ');
    for (const re of VALUES) t = t.replace(re, ' ');
    const m = t.match(/(?<![\w./-])\d[\d,]*(?:\.\d+)?%?(?![\w/-])/g); if (!m) continue;
    const blk = el.closest('li, tr, p, h1, h2, h3, h4, summary, button, a, label, td, dd, .chip, text, div') || el;
    // a drawing that declares the key it draws (kit/Fig fig=, data-fig-home): at that key's home the numbers the drawing
    // itself draws (its SVG text, the isometric stage's svg, a bar chart's value beside its bar) are its figures; its caption,
    // legend, foot, aside and prose are text, and so is the stage's HTML (legend, side list, crumb, tooltip) and an svg in them
    const drawnBy = el.closest('svg, ol.bars > li > .v') && !el.closest('figcaption, .legend, .iso-leg, .iso-side, .iso-ui, .iso-tip') ? el.closest('[data-fig-home]') : null;
    strays.push({ n: m.join(' '), text: T(blk).slice(0, 100), comp: comp(blk), where: head(blk), home: drawnBy?.getAttribute('data-fig-home') || '' });
  }
  // landed: the address the page settled on (a route that redirects, #/clusters to #/sources/clusters, is judged where it landed)
  return { landed: location.hash, figs, lists, factLists, words, waiting, status, acts, writes, nones, unnamed, idents, strays, stateWords, lenses, canvasGroups, canvasMarks, struck, chips, minScores, decides, pristine, nexts, repeats, toasts: [...(window.__fdToasts || [])] };
};

// LANDED: what a next step's page offers once it settled (rule 7 landing), read in the page. focus: the focus the address
// names; it is resolved when the focused element or the selection names it
export const LANDED = (focus) => {
  const vis = (x) => !!x && x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true });
  const T = (x) => (x?.textContent || '').replace(/\s+/g, ' ').trim();
  const a = document.activeElement; const sel = [...document.querySelectorAll('.cb-side, [aria-selected=true], .sel, [aria-current=true], dialog[open], [role=dialog]')].filter(vis).map(T).join(' ');
  return { drawn: !!document.querySelector('main h1, main h2, #app h1, #app h2'), notFound: !!document.querySelector('[data-notfound]'), unknown: [...document.querySelectorAll('[data-unknown-params], [data-refused-param]')].filter(vis).map(T).join(' ').slice(0, 160),
    // the focused element's row names it: in its words, its label or a value typed in it (an interface row holds its name in an input)
    focused: !focus || (a && a !== document.body && a.id !== 'main' && a.tagName !== 'MAIN' && ((row) => T(row).includes(focus) || (a.getAttribute('aria-label') || '').includes(focus) || [...row.querySelectorAll('input, select, textarea')].some((x) => x.value === focus))(a.closest('li, label, tr, section') || a)) || sel.includes(focus),
    acts: [...document.querySelectorAll('[data-may-ask], main button, main a.btn')].filter((b) => vis(b) && !b.closest('nav, .topbar, #side')).map((b) => ({ label: (b.getAttribute('aria-label') || T(b)).slice(0, 50), enabled: !b.disabled && b.getAttribute('aria-disabled') !== 'true', ask: b.hasAttribute('data-may-ask') })) };
};

// SERVED: the served answers for the facts the page drew, read through the page's own fetch (so a fixture that empties or
// fails reads answers the same way the page does). qs: [[key, scopeJSON]] -> { "<key>|<scopeJSON>": {known,total,rows} }
export const SERVED = async (qs) => {
  const out = {};
  await Promise.all(qs.map(async ([key, at]) => {
    const sc = at ? JSON.parse(at) : {}; const u = new URLSearchParams({ keys: key, ...Object.fromEntries(Object.entries(sc).filter(([, v]) => v !== '' && v != null)) });
    // noTeam: the server refuses a team for this key (pkg/facts checkScope: "this fact takes no team scope")
    try { const r = await fetch('/api/facts?' + u); const j = await r.json(); const f = (j.facts || []).find((x) => x.key === key); out[key + '|' + at] = f ? { known: !!f.known, total: f.total, rows: f.rows || [] } : { known: false, failed: true, ...(/takes no team scope/.test(JSON.stringify(j)) ? { noTeam: true } : {}) }; } catch { out[key + '|' + at] = { known: false, failed: true }; }
  }));
  return out;
};

// ANSWERS: the answers the page holds (data/fact.svelte.ts __pactoFactsAnswers), read in the page
export const ANSWERS = () => (window.__pactoFactsAnswers ? window.__pactoFactsAnswers() : []);

// ---- in node ----
const PERSONAL = /^(person\.|todo\.own|object\.owner)/; // the reader's own, whatever the page shows
// rule 7 (addressed): the words that address a figure's reader
const ADDRESSED = /\b(you|your|yours|yourself)\b|\bTo do\b|\bTo decide\b/i;
const OBJECTISH = ['object', 'service', 'env', 'cluster', 'configuration', 'domain'];
const norm = (at) => { if (!at) return ''; try { const o = JSON.parse(at); return JSON.stringify(Object.fromEntries(Object.entries(o).filter(([k, v]) => v !== '' && v != null && k !== 'offset' && k !== 'rows').sort())); } catch { return at; } };
// scopeOf: one fact's scope id: the scope the server took it over, else the object it names, else the route it is on (a
// figure with no scope of its own is compared only with the figures of its own page)
export const scopeOf = (f, route) => (f.at ? 'at:' + norm(f.at) : /[^|,\s]/.test(f.of || '') ? 'of:' + f.of : 'route:' + route);
// showOf: the team a route's Showing names ('' for none, 'all' for everyone); a Home lens whose objects belong to no team
// (kit/scope.ts FLEET_LENSES) shows everyone whatever ?show= names
const FLEET_LENS = new Set(['inferred', 'unowned', 'linked']);
export const showOf = (route) => { const q = new URLSearchParams((route.split('?')[1] || '')); const s = q.get('show') || ''; return s === 'all' || s === 'fleet' || (/^#\/?(\?|$)/.test(route) && FLEET_LENS.has(q.get('lens') || '')) ? 'all' : s ? s.split(',').filter((t) => !t.startsWith('inst:')).map(teamOwnerKey).join(',') : ''; };
// a phrase that says a read failed or is still on its way (rule 3); in an empty fixture any unknown is one
const NOT_SETTLED = /could not read|couldn.t read|cannot tell|still reading|Reading unknown|unknown (?:of|match|declared|\()|:\s*unknown\b|\bis unknown\b|\bare unknown\b/i;
// a notice that names the read that failed and why (a registry that did not answer, a partial answer, clusters not read):
// the demo fleet fails those reads on purpose, so saying so is the true state, never a placeholder
// (a fleet limitation names the source it could not read: "could not read the Pacto targets ... from source scale-fleet")
const NAMED_FAILURE = /did not answer|\bpartial\b|\bnot read: |could not read every (source|repository)|could not read .{0,80}\bfrom source \S+/i;
// a figure drawn as a duration or a share: its words are not its count
const MEASURE = /\d\s*(%|ms|s|m|h|d|w|min|hours?|days?|weeks?)\b/;
// rows that tell what happened (History, the published versions, the Audit log): an event's or a signature's mark is the event's, never the object's status
// and a comparison of two versions (what a change would do) marks what it would do, not what is
const EVENTS = /^#\/(delivery\/(history|published)|audit)|[?&]compare=/;
const PERM = /view-only|Only team \S+ can|has not read which team owns|Agents propose|No team owns|who proposed it, can withdraw|still reading who may act/i;

// svcEnvOf: the service (and environment) a route names: a Stage's page or a service's
export const svcEnvOf = (route) => { const m = route.match(/^#\/stages\/([^/?#]+)\/([^/?#]+)/) || route.match(/^#\/services\/([^/?#]+)/); return m ? { svc: decodeURIComponent(m[1]), env: m[2] ? decodeURIComponent(m[2]) : '' } : null; };

// queries(obs, route): the served reads judge needs for one page's readings
export function queries(obs, route) {
  const q = new Set();
  for (const f of obs.figs) if (f.at) q.add(JSON.stringify([f.key, norm(f.at)]));
  for (const l of obs.factLists) q.add(JSON.stringify([l.key, norm(l.at)]));
  const show = showOf(route);
  if (show && show !== 'all') for (const f of obs.figs) if (!PERSONAL.test(f.key) && f.at) { const o = JSON.parse(norm(f.at) || '{}'); if (!o.team && !OBJECTISH.some((k) => o[k])) q.add(JSON.stringify([f.key, JSON.stringify({ team: show })])); }
  // rule 7: the fact a relation holds a page's none and its unnamed versions to
  for (const x of obs.nones || []) for (const r of RELATIONS) if (r.kind === 'reason' && r.parts.includes(x.key)) q.add(JSON.stringify([r.key, norm(x.at)]));
  const svc = svcEnvOf(route); if (svc && (obs.unnamed || []).length) q.add(JSON.stringify(['service.versionStates', JSON.stringify({ object: svc.svc })]));
  for (const c of obs.chips || []) q.add(JSON.stringify(['step.evaluation', JSON.stringify({ object: c.obj })]));
  for (const a of obs.acts) { q.add(JSON.stringify(['person.may', JSON.stringify({ object: a.ask })])); const ref = a.ask.split('|')[0]; if (ref.startsWith('@') && ref !== '@mine') q.add(JSON.stringify(['object.owner', JSON.stringify({ object: ref.slice(1) })])); }
  return [...q].map((s) => JSON.parse(s));
}

// held(answers, qs): the served answers the page itself holds for qs ({ "<key>|<scope>": {known,total,rows} }) and the
// queries it holds none for (read from the server then): every surface is held to the answer the page read, at the moment
// it read it, so a fact the demo's clock moves between two reads is never a divergence
export function held(answers, qs) {
  const m = new Map(); for (const a of answers) { const k = a.key + '|' + norm(JSON.stringify(a.scope || {})); const was = m.get(k); if (!was || (was.state !== 'known' && a.state === 'known')) m.set(k, a); }
  const served = {}; const missing = [];
  // the page holds the first row of each answer: a fact rule 7 reads row by row (a names relation's versions) is read whole
  const whole = new Set(RELATIONS.filter((r) => r.kind === 'names').map((r) => r.key));
  for (const [key, at] of qs) { const a = whole.has(key) ? null : m.get(key + '|' + norm(at || '{}')); if (a) served[key + '|' + at] = { known: a.state === 'known', total: a.total, rows: a.rows || [] }; else missing.push([key, at]); }
  return { served, missing };
}
const mayRow = (r) => { const q = new URLSearchParams(String(r ?? '')); return { allowed: q.get('allowed') === 'true', why: q.get('why') || '', na: q.get('na') || '', who: q.get('who') || '' }; };

// judge(pages, ctx): every violation of the six rules over one fixture and persona's pages ([{route, obs, served}]).
// ctx: { failed: the fixture fails reads, empty: the fixture is the empty organization, viewOnly: the persona may change nothing }
// WORDED (rule 8, maintainer 2026-12-31): a figure its own sentence or heading words as one population reads that
// population's one key: "Who follows it" drew the services with a Stage on the ladder's environments (ladders.services)
// while LadderInUse named the services its rules place on it, two "followers" figures for one ladder
export const WORDED = [[/\bfollow(s|ers?)?\b/i, 'ladders.followers']];
export const wordedKey = (f) => WORDED.find(([re]) => re.test(f.sent || '') || re.test(f.where || ''))?.[1] ?? null;
export function judge(pages, ctx = {}) {
  const V = []; const add = (a, route, key, seen, where) => V.push({ a, route, key, seen, where });
  const byFact = new Map(); const byEnt = new Map();
  for (const { route, obs, served } of pages) {
    // 1 (and 5 for the To do): one number per fact and scope, and the served one
    for (const f of obs.figs) {
      { const w = wordedKey(f); if (w && f.key !== w) add(8, route, f.key, `is worded as ${w}'s population ("${(f.sent || f.where || '').slice(0, 60)}") but draws ${f.key}`, `${f.comp} "${f.where}"`); }
      const h = f.at ? served[f.key + '|' + norm(f.at)] : null;
      if (f.n != null) { const k = f.key + ' ' + scopeOf(f, route); (byFact.get(k) || byFact.set(k, []).get(k)).push({ n: f.n, route, comp: f.comp, where: f.where, held: !!h?.known && h.total === f.n }); }
      if (f.n != null && f.val !== '' && Number(f.val) !== f.n && !MEASURE.test(f.text)) add(f.key.startsWith('todo.') ? 5 : 1, route, f.key, `draws ${f.n}, its own fact value ${f.val}`, `${f.comp} "${f.where}"`);
      if (!f.at) continue; const s = served[f.key + '|' + norm(f.at)]; if (!s) continue;
      const a = f.key.startsWith('todo.') ? 5 : 1;
      if (s.known && f.n != null && s.total !== f.n && !MEASURE.test(f.text)) add(a, route, f.key, `draws ${f.n}, the served fact at ${norm(f.at) || 'no scope'} is ${s.total}`, `${f.comp} "${f.where}"`);
      if (s.known && (f.unknown || f.loading) && !ctx.failed) add(3, route, f.key, `draws ${f.loading ? '"…" (loading)' : '"unknown"'}, the served fact is known (${s.total})`, `${f.comp} "${f.where}"`);
      if (!s.known && !ctx.failed && !s.failed) add(3, route, f.key, `the served fact at ${norm(f.at) || 'no scope'} is unknown on a fixture that fails no read (drawn "${f.text}")`, `${f.comp} "${f.where}"`);
      if (!s.known && f.n != null) add(1, route, f.key, `draws ${f.n} for a fact the server cannot tell`, `${f.comp} "${f.where}"`);
    }
    // 2: a figure equals its rows
    for (const l of obs.lists) {
      const ok = l.rows === l.n || (l.more != null && l.rows + l.more === l.n) || (l.all != null && l.all === l.n) || (l.of != null && l.of === l.n);
      if (!ok) add(2, route, l.key, `heading says ${l.n}, the list under it holds ${l.rows} distinct rows${l.more != null ? ` and "+${l.more} more"` : ''}${l.all != null ? ` and "Show all ${l.all}"` : ''}${l.of != null ? ` and "of ${l.of}"` : ''}`, `"${l.where}"`);
    }
    for (const l of obs.factLists) { const s = served[l.key + '|' + norm(l.at)]; if (s?.known && !l.pager && l.rows !== s.total && l.rows < 24) add(2, route, l.key, `the list draws ${l.rows} rows with no pager, the served fact holds ${s.total}`, `"${l.where}"`); }
    // 3: settled means known
    if (!ctx.failed) {
      for (const w of obs.words) if ((NOT_SETTLED.test(w.text) && !NAMED_FAILURE.test(w.text)) || (ctx.empty && /\bunknown\b/i.test(w.text))) add(3, route, '', `says "${w.text}"`, `${w.comp} "${w.where}"`);
      for (const w of obs.waiting) add(3, route, '', `still busy after the facts settled: "${w}"`, 'page');
    }
    // 4: one status per object (collected over the fixture, judged below)
    if (!EVENTS.test(route)) for (const s of obs.status) (byEnt.get(s.ent) || byEnt.set(s.ent, []).get(s.ent)).push({ ...s, route });
    // 5: one answer per person
    for (const c of obs.acts) {
      const s = served['person.may|' + JSON.stringify({ object: c.ask })]; if (!s) continue;
      if (!s.known) { if (!ctx.failed) add(5, route, 'person.may', `the served answer for ${c.ask} is unknown ("${c.label}" ${c.enabled ? 'offered' : 'refused'})`, `"${c.where}"`); continue; }
      const m = mayRow(s.rows[0]);
      if (c.enabled && !m.allowed && !m.na) add(5, route, 'person.may', `"${c.label}" is offered, the served answer for ${c.ask} refuses it (${m.why || 'no reason'})`, `"${c.where}"`);
      if (!c.enabled && m.allowed && PERM.test(c.why)) add(5, route, 'person.may', `"${c.label}" is refused ("${c.why.slice(0, 90)}"), the served answer for ${c.ask} allows it`, `"${c.where}"`);
      const ref = c.ask.split('|')[0]; const o = ref.startsWith('@') ? served['object.owner|' + JSON.stringify({ object: ref.slice(1) })] : null;
      const owner = o?.known && o.rows?.length ? String(o.rows[0]) : '';
      if (m.why === 'noowner' && owner) add(5, route, 'person.may', `"${c.label}": the gate reads no owner for ${ref.slice(1)}, while its served owner is ${owner}`, `"${c.where}"`);
    }
    if (ctx.viewOnly) for (const w of obs.writes || []) add(5, route, 'person.may', `"${w.label}" is offered to a view-only person, outside the one permission path`, `"${w.where}"`);
    for (const t of obs.toasts) if (/nobody on this page made/i.test(t)) add(5, route, 'todo.view', `toast "${t.slice(0, 120)}" while nobody changed anything`, 'toast');
    // 5 (one identity, R17-20, RC38): one team reads one name on a page: two spellings of one team (commerce-team and
    // commerce, the one name teamKey reads) drawn on one page are two identities for one team
    // (the words a person reads: a team link's own text when it is a spelling of that team, never a tab's or a filter's)
    { const seen = new Map(); for (const i of obs.idents || []) { const k = teamOwnerKey(i.raw); if (/\s/.test(i.text) || !sameTeam(i.text, i.raw)) continue; (seen.get(k) || seen.set(k, new Set()).get(k)).add(i.text); }
      for (const [k, ws] of seen) if (ws.size > 1) add(5, route, k, `one team drawn as ${[...ws].map((w) => `"${w}"`).join(' and ')}`, 'page'); }
    // 6: scope is honoured
    const show = showOf(route);
    if (show) for (const f of obs.figs) {
      // a fact said in words is held to rule 6 too: its number is the fact over the scope it names
      if (PERSONAL.test(f.key) || !f.at) continue; const o = JSON.parse(norm(f.at) || '{}'); if (OBJECTISH.some((k) => o[k])) continue;
      if (show === 'all') { if (o.team) add(6, route, f.key, `draws a team figure (${o.team}) on a page that shows every team`, `${f.comp} "${f.where}"`); continue; }
      if (o.team && !sameOwner(o.team, show)) { add(6, route, f.key, `draws the figure over ${o.team}, the page shows ${show}`, `${f.comp} "${f.where}"`); continue; }
      if (!o.team) { const s = served[f.key + '|' + JSON.stringify({ team: show })]; if (s?.noTeam) continue; add(6, route, f.key, `draws the unscoped figure ${f.n ?? f.text} on a page that shows ${show}${s?.known ? ` (the fact over ${show} is ${s.total})` : ''}`, `${f.comp} "${f.where}"`); }
    }
    // 7 (R17-01): a canvas group that shows part of its served population says it ("29 of 32 services shown"), and never more
    for (const g of obs.canvasGroups || []) {
      if (g.of == null) continue;
      if (g.n > g.of) add(7, route, 'group:' + g.key, `draws ${g.n}, more than its whole ${g.of}`, 'canvas');
      else if (g.n < g.of && !/\bof\b/.test(g.said || '')) add(7, route, 'group:' + g.key, `draws "${g.said}" for ${g.n} of ${g.of}, without saying it shows part`, 'canvas');
    }
    // 7 (R17-03): a chip marked as going on its own goes into a Stage whose served step evaluation asks no person
    for (const c of obs.chips || []) { if (!c.auto) continue; const sv = served['step.evaluation|' + JSON.stringify({ object: c.obj })]; const r = sv?.known && sv.rows[0] ? new URLSearchParams(String(sv.rows[0])) : null;
      if (r && r.getAll('gate').some((g) => g.startsWith('person:') && g !== 'person:nothere')) add(7, route, 'step.evaluation', `the chip "${c.text}" goes on its own while the step into ${c.obj} asks a person`, 'chip'); }
    for (const c of obs.struck || []) add(7, route, 'chip', `the filter chip "${c}" is struck through though it is only not picked`, 'chips');
    // 7 (R17-21): every service with a problem keeps its mark under no mode, the Problems mode and a blast
    for (const m of obs.canvasMarks || []) if (['', 'problems', 'blast'].includes(m.mode) && (m.unmarked || []).length) add(7, route, 'marks', `the map leaves ${m.unmarked.length} services with a problem unmarked${m.mode ? ` under ${m.mode}` : ''} (${m.unmarked.slice(0, 3).join(', ')})`, 'canvas');
    if ((obs.minScores || []).length > 1 && /#\/(stages|services|delivery\/decisions)\//.test(route)) add(7, route, 'readiness', `says ${obs.minScores.join(' and ')} as one Stage's readiness minimum`, 'page');
    // 7 (R17-03): the step's sentence and its gate list agree on whether a person decides
    if (obs.decides?.none && obs.decides?.waits) add(7, route, 'step.evaluation', 'says no person decides the change while a gate waits for a person', 'page');
    // 7 (R17-21): a lens banner states its count from a served fact, whatever the mode
    for (const l of obs.lenses || []) if (!l.fig) add(7, route, 'lens:' + l.lens, `the ${l.lens} lens banner states no count ("${l.text}")`, 'banner');
    // 7: related facts agree (pkg/facts Relations)
    related(obs, route, served, add, ctx.relations || RELATIONS);
  }
  // 7: related facts agree, the flow relations (kinds pristine, refresh and landing): each is held only while the registry
  // declares it, as every relation of rule 7 is
  const rels = ctx.relations || RELATIONS, has = (k) => rels.some((r) => r.kind === k);
  for (const { route, obs } of pages) {
    if (has('pristine')) for (const x of obs.pristine || []) add(7, route, 'pristine', `says "${x.text}" before anything was typed`, `"${x.where}"`);
    if (has('once')) for (const x of obs.repeats || []) add(7, route, 'once', `says the same ${x.kind} twice: "${x.text}"`, `"${x.where}"`);
    if (has('refresh')) for (const x of obs.refreshLost || []) add(7, route, 'refresh', `a background refresh unmounted the open ${x}`, 'page');
    const l = obs.landing; if (!l || !has('landing')) continue;
    if (!l.drawn) add(7, route, 'landing', `the next step "${l.text}" lands on a page that does not draw`, l.from);
    else if (l.notFound) add(7, route, 'landing', `the next step "${l.text}" lands on Page not found`, l.from);
    if (l.unknown) add(7, route, 'landing', `the next step "${l.text}" carries a setting its page does not use: "${l.unknown}"`, l.from);
    if (!l.focused) add(7, route, 'landing', `the next step "${l.text}" names ${l.focus} and its page focuses nothing of it`, l.from);
    // a step worded as something to do lands where the reader can do it, or names who does: a page whose every control is
    // refused to them is the wrong level
    if (l.role !== 'act' && l.role !== 'look') add(7, route, 'landing', `the next step "${l.text}" names no role (data-next-role act or look)`, l.from);
    if (l.role === 'act' && l.acts.length && l.acts.filter((x) => x.ask).length && !l.acts.some((x) => x.ask && x.enabled)) add(7, route, 'landing', `the next step "${l.text}" lands on a page where every control is refused to the reader`, l.from);
  }
  // two pages that each draw the answer they read, read at two moments of the demo's clock, moved with time: never a
  // divergence; two surfaces of one page, or a surface that draws other than what it read, are
  for (const [k, xs] of byFact) { const vals = new Map(); for (const x of xs) (vals.get(x.n) || vals.set(x.n, []).get(x.n)).push(x); if (vals.size < 2) continue;
    const pagesOf = new Map(); for (const x of xs) (pagesOf.get(x.route) || pagesOf.set(x.route, new Set()).get(x.route)).add(x.n);
    if (xs.every((x) => x.held) && [...pagesOf.values()].every((v) => v.size === 1)) continue;
    const [key] = k.split(' '); add(key.startsWith('todo.') ? 5 : 1, xs[0].route, key, `${k.slice(key.length + 1)} reads ${[...vals.keys()].join(' vs ')}`, [...vals.entries()].map(([n, v]) => `${n} on ${[...new Set(v.map((x) => `${x.route} ${x.comp} "${x.where}"`))].slice(0, 3).join(', ')}`).join(' | ')); }
  // 7 (oneword): an object reads one state word on every page of the fixture (the Requests list, its page, its service's page)
  if ((ctx.relations || RELATIONS).some((r) => r.kind === 'oneword')) {
    const byObj = new Map(); for (const { route, obs } of pages) for (const w of obs.stateWords || []) (byObj.get(w.obj) || byObj.set(w.obj, []).get(w.obj)).push({ ...w, route });
    for (const [obj, xs] of byObj) { const ws = new Set(xs.map((x) => x.word)); if (ws.size > 1) add(7, xs[0].route, obj, `reads ${[...ws].map((w) => `"${w}"`).join(' and ')}`, xs.map((x) => `${x.route} "${x.where}": ${x.word}`).slice(0, 3).join(' | ')); }
  }
  // 8 one figure, one place: a bare number is no figure; a figure away from its home is the fact its home draws
  const homeAt = new Set(); const walked = pages.map(({ route, obs }) => obs.landed || route);
  for (const { route: asked, obs } of pages) { const route = obs.landed || asked; for (const f of obs.figs) if (atHome(f.key, route, f.at)) homeAt.add(f.key + '|' + norm(f.at)); }
  for (const { route: asked, obs } of pages) { const route = obs.landed || asked;
    // a number a drawing draws (its SVG text, its isometric stage) under a declared key is that key's figure at its one home
    const mixed = new Set();
    for (const x of obs.strays || []) {
      const ks = x.home ? x.home.split(' ').filter(Boolean) : [];
      for (const k of ks) { const hs = famHomes(k); if (hs.length > 1 && !mixed.has(k)) { mixed.add(k); add(8, route, k, `a drawing declares ${k}, whose keys live on ${hs.length} homes (${hs.join(', ')}): declare its keys`, `${x.comp} "${x.where}"`); } }
      if (!ks.some((k) => { const hs = famHomes(k); return hs.length === 1 && homeRx(hs[0]).test(pk(route)); })) add(8, route, '', `draws ${x.n} with no fact`, `${x.comp} "${x.where}": ${x.text}`);
    }
    const off = new Set();
    for (const f of obs.figs) {
      if (atHome(f.key, route, f.at) || homeAt.has(f.key + '|' + norm(f.at))) continue;
      // ponytail: an object's home (a service's page) is compared only when the walk read that object's home (its ":name"
      // segments filled from the figure's scope); the route map names one object per kind, so an object never walked is
      // not judged here (the walk would need its address)
      const h = HOMES[f.key] || '';
      if (/:[a-z]/.test(h)) { const rx = homeRx(h, homeVals(h, scopeJSON(f.at))); if (!walked.some((r) => rx.test(pk(r)))) continue; }
      const k = f.key + '|' + norm(f.at); if (off.has(k)) continue; off.add(k);
      add(8, route, f.key, `draws ${f.n ?? f.text} away from its home ${h || '(none)'}, over a scope its home never draws (${norm(f.at) || 'none'})`, `${f.comp} "${f.where}"`);
    }
  }
  for (const [ent, xs] of byEnt) { const tones = new Set(xs.map((x) => x.tone)); if (!(tones.has('ok') && (tones.has('err') || tones.has('warn')))) continue;
    add(4, xs[0].route, ent, `reads ${[...tones].join(' and ')}`, [...tones].map((t) => { const x = xs.find((y) => y.tone === t); return `${t} on ${x.route} ${x.comp} "${x.where}" (${x.text})`; }).join(' | ')); }
  return V;
}

// related: rule 7 over one page, each relation the server declares (rels)
function related(obs, route, served, add, rels) {
  const drawn = (k, sc) => obs.figs.find((x) => x.key === k && x.n != null && x.at && norm(x.at) === sc);
  for (const r of rels) {
    if (r.kind === 'sum') for (const f of obs.figs) {
      if (f.key !== r.key || f.n == null || !f.at) continue; const sc = norm(f.at); const ps = r.parts.map((p) => drawn(p, sc));
      const n = ps.filter(Boolean).length; if (n < 2) continue;
      if (n < ps.length) { add(7, route, r.key, `draws ${f.n} and ${n} of its parts over ${sc || 'no scope'}, leaving out ${r.parts.filter((_, i) => !ps[i]).join(', ')} (${r.says})`, `${f.comp} "${f.where}"`); continue; }
      const sum = ps.reduce((a, x) => a + x.n, 0);
      if (sum !== f.n) add(7, route, r.key, `draws ${f.n}, its parts over ${sc || 'no scope'} draw ${ps.map((x, i) => `${r.parts[i]} ${x.n}`).join(' + ')} = ${sum} (${r.says})`, `${f.comp} "${f.where}"`);
    }
    if (r.kind === 'subset' || r.kind === 'share') for (const f of obs.figs) {
      if (f.key !== r.parts[0] || f.n == null || !f.at) continue; const w = drawn(r.key, norm(f.at)); if (!w) continue;
      if (f.n > w.n) add(7, route, f.key, `draws ${f.n}, more than its whole ${r.key} ${w.n} over ${norm(f.at) || 'no scope'} (${r.says})`, `${f.comp} "${f.where}"`);
      else if (r.kind === 'share' && f.n !== w.n && !new RegExp(`\\bof ${w.n.toLocaleString('en-US')}\\b|\\bof ${w.n}\\b`).test(f.blk || '')) add(7, route, f.key, `draws ${f.n} beside ${r.key} ${w.n} without saying it is ${f.n} of ${w.n} ("${(f.blk || '').slice(0, 80)}", ${r.says})`, `${f.comp} "${f.where}"`);
    }
    // addressed: a figure of a person-scoped key stands in a sentence, or under a heading, addressed to its reader
    if (r.kind === 'addressed') for (const f of obs.figs) if (f.key === r.key && !ADDRESSED.test(`${f.sent ?? f.blk ?? ''} | ${f.where} | ${f.sec ?? ''}`)) add(7, route, f.key, `draws the reader's own ${f.key} (${f.n ?? f.text}) in words addressed to nobody: "${(f.sent || f.text).slice(0, 90)}" (${r.says})`, `${f.comp} "${f.where}"`);
    // a figure opens its rows when it is a link, or heads its own list whose every row is a link (COLLECT opensBelow)
    if (r.kind === 'opens') for (const f of obs.figs) if (f.key === r.key && f.n && !f.link) add(7, route, r.key, `draws ${f.n} ("${(f.blk || '').slice(0, 60)}") with no way to open them (${r.says})`, `${f.comp} "${f.where}"`);
    if (r.kind === 'reason') for (const x of obs.nones || []) {
      if (!r.parts.includes(x.key) || x.reason) continue; const s = served[r.key + '|' + norm(x.at)];
      if (s?.known && s.total > 0) add(7, route, r.key, `says "${x.text}" while ${s.total} ${r.key} wait over ${norm(x.at) || 'no scope'}, naming nobody who fixes them (${r.says})`, `"${x.where}"`);
    }
    if (r.kind === 'names' && (obs.unnamed || []).length) {
      const se = svcEnvOf(route); if (!se) continue; const s = served['service.versionStates|' + JSON.stringify({ object: se.svc })]; if (!s?.known) continue;
      const runs = s.rows.map((row) => String(row).split('\t')).filter(([, st, envs]) => (st === 'running' || st === 'unpublished') && envs && (!se.env || envs.split(',').includes(se.env)));
      if (runs.length) for (const u of obs.unnamed) add(7, route, r.key, `says "${u.text}" while ${se.svc} runs ${runs.map(([v, , e]) => `${v} in ${e}`).join(', ')} (${r.says})`, `"${u.where}"`);
    }
  }
}
