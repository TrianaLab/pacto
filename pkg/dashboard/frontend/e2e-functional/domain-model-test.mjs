// domain-model-test (#600 M15c): the relations of domain-model.yaml, read from the page the dashboard draws over the demo
// engine and from the answers it reads (fetched from the page, through the demo's fetch shim). Each check type below
// states how the product stores and offers the relation; where the product keeps a relation in another document than the
// kind's own (a golden path's ladder lives in the platform map's assignments, an offering's environments in the platform
// map's availability), the check reads that one store.
//   DM_ONLY=gate,environment ...   a subset of kinds
import fs from 'fs';
import * as ENV from './env.mjs';
import { real } from './names.mjs';
import { badValue, codeEnumHits } from './domain-model-lib.mjs';
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const yaml = await import(ENV.NM + 'js-yaml/dist/js-yaml.mjs');
const { memServe } = await import('./serve-mem.mjs');
const { REAL_ROUTES } = await import('./vqa-routes.mjs');
const MODEL = yaml.load(fs.readFileSync(new URL('./domain-model.yaml', import.meta.url), 'utf8'));
const ONLY = process.env.DM_ONLY ? process.env.DM_ONLY.split(',') : null;
// SHARD=k/n: every n-th check from the k-th (0-based) and every n-th route of the vocabulary crawl, so run.sh spreads them over the CI shards
const [SH, SN] = (process.env.SHARD || '0/1').split('/').map(Number);

const t0 = Date.now();
const b = await chromium.launch(); const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx);
const p = await ctx.newPage(); p.setDefaultTimeout(10000); const pageErrs = []; p.on('pageerror', (e) => pageErrs.push(e.message));
const res = []; const out = (ok, kind, name, detail) => res.push({ ok, line: `${ok ? 'ok  ' : 'FAIL'} ${kind.padEnd(18)} ${name}${detail ? ' :: ' + detail : ''}` });

// a route in the demo's names (names.mjs: '/services/invoices' is '#/services/payments-service')
const R = (route) => real('#' + route.replace(/^#/, ''));
async function go(route) {
  await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}${R(route)}`, { timeout: 30000 });
  await ENV.loaded(p, 45000).catch(() => {}); await p.waitForTimeout(300);
}
const text = (sel = '#app') => p.evaluate((s) => [...document.querySelectorAll(s)].map((e) => e.innerText.trim() || e.textContent).join('\n'), sel); /* a section folded under More details draws no text: its words are still the page's */

// The platform map (the ladder block: environments, their offerings, ladders and their gates) and the joined members.
let G0 = null;
async function graph() {
  if (G0) return G0;
  if (!(await p.evaluate(() => location.hash))) await go('/build/path');
  await go('/build/path');
  G0 = await p.evaluate(async () => {
    const m = (await window.platformMap()) || { rungs: [], ladders: [], avail: {} }; const cl = await (await fetch('/api/fleet/clusters')).json();
    const pm = await (await fetch('/api/block/list?kind=ladder&pageSize=10')).json(); const v = pm.blocks?.[0]?.values || {};
    const nm = (id) => (m.rungs.find((r) => r.id === id) || {}).name || id;
    return { envs: m.rungs.map((r) => r.name), ladders: m.ladders.map((l) => ({ id: l.id, name: l.name, path: l.path.map(nm), ids: l.path, gates: l.gates })), avail: m.avail || {},
      gates: (v.ladders || []).flatMap((l) => Object.values(l.gates || {}).flat()),
      members: [cl.hub?.name, ...(cl.clusters || []).filter((c) => c.state === 'approved').map((c) => c.name)].filter(Boolean),
      memberEnvs: (cl.clusters || []).filter((c) => c.state === 'approved').flatMap((c) => (c.environments || []).map((e) => e.name)) };
  });
  return G0;
}

// The page's Code view: every file the header's Code button opens, as the dialog draws it.
async function codeFiles() {
  const btn = p.locator('main .code-btn, .view.on .code-btn').first();
  if (!(await btn.count())) return null;
  await btn.click(); await p.waitForSelector('pre.codeview', { timeout: 10000 }).catch(() => {});
  const files = []; const n = Math.max(1, await p.locator('[data-codefile]').count());
  for (let i = 0; i < n; i++) {
    if (n > 1) { await p.click(`[data-codefile="${i}"]`); await p.waitForTimeout(80); }
    files.push(await p.evaluate(() => ({ name: document.querySelector('pre.codeview')?.getAttribute('aria-label') || '', body: document.querySelector('pre.codeview')?.textContent || '' })));
  }
  await p.keyboard.press('Escape'); await p.waitForTimeout(150);
  return files;
}
// One pass over every real route (the demo's fixture profiles aside): each route's body text and its Code, read once for
// the vocabulary and enum-shape checks.
let CRAWL = null;
async function crawl() {
  if (CRAWL) return CRAWL; CRAWL = [];
  for (const r of REAL_ROUTES.filter((x) => !/[?&](org|load|demo)=/.test(x)).filter((_, i) => i % SN === SH)) { // SHARD: this part's routes
    await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}${r}`, { timeout: 30000 }); await ENV.loaded(p, 45000).catch(() => {});
    const body = await text('body'); const F = await codeFiles().catch(() => null);
    CRAWL.push({ r, body, code: F ? F.map((f) => f.body).join('\n') : null });
  }
  return CRAWL;
}
const docKinds = (y) => [...y.matchAll(/^kind:\s*(\S+)/gm)].map((m) => m[1]);
const sameKind = (a, b) => String(a || '').toLowerCase().replace(/-/g, '') === String(b || '').toLowerCase().replace(/-/g, '');

// Open the create flow at a step with a valid draft. An offering or golden path starts from a pick made on step 1 (a
// starter or what Pacto found, as a person picks it); the other kinds' drafts are their own session draft, written as the
// form writes it, then the step is opened.
const KIND_OF = { offer: 'pacto-cf', 'golden-path': 'pacto-cf' };
async function at(goal, step, patch = {}) {
  await go('/build/path');
  const pt = { ...patch }; delete pt.s1; delete pt.pick; delete pt.pickItem; delete pt.nsScope;
  if (pt.rules) pt.rules = pt.rules.map((r) => ({ ...r, who: [].concat(r.who || []).join(', ') }));
  if (KIND_OF[goal]) {
    await p.evaluate(() => sessionStorage.clear());
    await go(`/build/new?goal=${goal}&step=1`);
    const pick = patch.pickItem || patch.pick ? { tab: (patch.pickItem || patch.pick).tab || (patch.pick || {}).src || 'starter', id: (patch.pickItem || patch.pick).id } : goal === 'offer' ? { tab: 'starter', id: 'postgresql' } : { tab: 'starter', id: null };
    if (goal === 'golden-path' && !patch.pickItem && !patch.pick) {
      // a golden path takes no starter (round 9 B4) and what Pacto found opens the Declare dialog: a person points to a
      // template their portal holds
      await p.click('[data-cftab="own"]'); await p.fill('[data-cfownref]', 'default/springboot-service'); await p.click('[data-cfuseown]');
    } else if (pick.tab === 'starter' && pick.id) {
      // a starter already in the catalog draws as a link to its page once Pacto answers (held), so a click races that
      // answer: a ?use= link picks it the same way every time, and the name is made free below
      // (the starter's own id: go() would rename it into the demo's names, names.mjs)
      await p.goto(`${ENV.PAGE}?live=0&n=${Math.random()}#/build/new?goal=${goal}&use=starter:${encodeURIComponent(pick.id)}&step=1`, { timeout: 30000 }); await ENV.loaded(p, 45000).catch(() => {});
      await p.waitForFunction(() => document.querySelector('[data-cff="name"]')?.value, null, { timeout: 10000 }).catch(() => {});
      if (!(await p.inputValue('[data-cff="name"]').catch(() => ''))) return `no starter item ${pick.id} to start from`;
    } else {
      await p.click(`[data-cftab="${pick.tab}"]`).catch(() => {});
      const card = pick.id ? p.locator(`[data-cfpick$="|${pick.id}"]`).first() : p.locator('[data-cfpick]').first();
      if (!(await card.count())) return `no ${pick.tab} item ${pick.id || ''} to start from`;
      await card.click();
    }
    await p.waitForTimeout(150);
    if (pt.name) await p.fill('[data-cff="name"]', pt.name); else await ENV.freeName(p); // a starter already in the catalog holds step 1
  } else {
    // the wizard draft lives in the one draft store (data/draftStore.ts): pacto.draft:wizard:<goal>
    await p.evaluate(([g, d]) => { sessionStorage.clear(); localStorage.setItem('pacto.draft:wizard:' + g, JSON.stringify({ kind: 'wizard', name: g, target: { kind: g, name: d.name ?? '' }, rev: '', base: null, value: d, asked: null, at: 0 })); }, [goal, pt]);
  }
  await p.evaluate((h) => { location.hash = h; }, `#/build/new?goal=${goal}&step=${step}`);
  await p.waitForFunction((st) => document.querySelector('.cf-form')?.dataset.cfstep === String(st), step, { timeout: 15000 }).catch(() => {});
  await ENV.loaded(p, 45000).catch(() => {}); await p.waitForTimeout(250);
  const got = await p.evaluate(() => document.querySelector('.cf-form')?.dataset.cfstep);
  return String(got) === String(step) ? null : `the flow opened step ${got}`;
}
const cfYaml = async () => ((await codeFiles()) || []).map((f) => f.body).join('\n---\n');
// The platform map as declarations (Build > Advanced > Code), with what the shared draft holds
const mapCode = async () => { await go('/build/advanced'); return p.inputValue('#cv-src').catch(() => ''); };
// Path to production's create mode for an environment (+ New environment), from an empty draft
const envCreate = async () => { await go('/build/path'); await p.evaluate(() => sessionStorage.clear()); await go('/build/path?focus=new:env'); return (await p.locator('.mt-card [data-envc-name]').count()) ? null : 'no create mode for an environment on Path to production'; };

// What a step offers for one relation: the controls in the form that set it, and whether they choose one or many.
const DET = {
  environment: '.cf-form [data-cfenv], .cf-form [data-cfagenv], .cf-form [data-cff="env"], .cf-form [data-cff="envs"]',
  ladder_pick_one: '.cf-form input[name="cflad"], .cf-form [data-cff="ladder"]',
  skeleton: '.cf-form [data-cfskel]',
  offering: '.cf-form [data-cfoff]',
  target_kind: '.cf-form [data-cff="where"]',
  cluster: '.cf-form [data-cff="cluster"]',
  segment: '.cf-form [data-cff="seg"]',
  ladder_membership: '.cf-form [data-cfjoin], .cf-form [data-cfladpos]',
};
const offers = (rel) => p.evaluate((sel) => { const els = [...document.querySelectorAll(sel)].filter((e) => e.offsetParent !== null || e.closest('details')); const types = [...new Set(els.map((e) => e.tagName === 'SELECT' ? (e.multiple ? 'multi' : 'select') : e.type))]; return { n: els.length, types }; }, DET[rel]);
const cardOf = (o) => (!o.n ? 'none' : o.types.every((t) => t === 'radio' || t === 'select') && !(o.types.includes('select') && o.n > 1) ? 'one' : 'many');

const CHECK = {
  async cf_offers(k, c) {
    // an offering's environments: the platform map's availability, chosen per environment on Your platform (each
    // offering's Add to... lists every environment), never one environment on the create flow
    if (c.goal === 'offer' && c.relation === 'environment') {
      const r = await at('offer', c.step); if (r) return [false, r]; const own = await offers('environment');
      const G = await graph(); const env = G.envs[0]; await go(`/build/path?focus=env:${env}`);
      const s = await p.evaluate(() => ({ avail: !!document.querySelector('.mt-card .pe-chips'), add: document.querySelectorAll('.mt-card .mp-addto').length }));
      const per = s.avail && s.add === 1; const n = per ? G.envs.length : 0; const got = own.n ? 'one' : n > 1 ? 'many' : n === 1 ? 'one' : 'none';
      return [got === c.expect, `offer step ${c.step} sets no environment (${own.n} controls); its environments are the platform map's availability, chosen per environment in each environment's panel on Path to production (Available here ${s.avail ? 'shown' : 'missing'}, Add… ${s.add}, ${G.envs.length} environments): ${got}, model says ${c.expect}`];
    }
    // a golden path's ladder: one assignment in the platform map (the ladder its services follow), never environments
    if (c.goal === 'golden-path' && c.relation === 'ladder_pick_one') {
      const r = await at('golden-path', c.step); if (r) return [false, r]; const own = await offers('environment');
      const as = await p.evaluate(async () => ((await (await fetch('/api/block/list?kind=ladder&pageSize=10')).json()).blocks || []).find((b) => b.name === 'platform-map')?.values?.assignments || []);
      const one = as.length > 0 && as.every((x) => typeof x.ladder === 'string' && x.ladder);
      return [one && !own.n, `golden path step ${c.step} picks no environment; the ladder its services follow is one assignment in the platform map (${one ? 'the published platform map assigns one ladder per rule' : 'no assignment in the published platform map'})`];
    }
    if (c.goal === 'golden-path' && c.relation === 'skeleton') {
      const r = await at('golden-path', c.step); if (r) return [false, r]; const t = await text('.cf-form');
      return [/version/i.test(t) && !(await p.$('.cf-form [data-cff="language"]')), 'golden path step 2: the template picked on step 1 is the one start (its own repository skeleton); no language list nobody declared'];
    }
    const r = await at(c.goal, c.step, c.patch); if (r) return [false, r]; const o = await offers(c.relation); const got = cardOf(o);
    return [got === c.expect, `step ${c.step} offers ${c.relation}: ${got} (${o.n} controls, ${o.types.join('/') || '-'}), model says ${c.expect}`];
  },

  // sizes are never invented: step 2 lists exactly the choices the picked item carries, as Pacto read them
  async cf_sizes_iff_sizing() {
    const bad = []; let n = 0;
    for (const tab of ['starter']) { // what Pacto found opens the Declare dialog, which takes the item as it runs
      // go first: the first check of a part starts on a blank page, whose sessionStorage is not the app's
      await go('/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear()); await p.click(`[data-cftab="${tab}"]`).catch(() => {});
      // every starter, held or not (one already in the catalog draws as a link to its page): at() picks it by ?use=
      await p.waitForSelector('[data-cfpick^="starter|"], [data-cfheld]').catch(() => {});
      const ids = await p.$$eval('[data-cfpick^="starter|"], [data-cfheld]', (E) => E.map((e) => e.dataset.cfpick || 'starter|' + e.dataset.cfheld));
      for (const id of ids.slice(0, 6)) { const r = await at('offer', 2, { pickItem: { tab, id: id.split('|')[1] } }); if (r) { bad.push(`${id}: ${r}`); continue; } n++;
        const s = await p.evaluate(() => ({ sizes: !!document.querySelector('.cf-form .cf-sizes'), choose: [...document.querySelectorAll('.cf-form .cf-res li')].map((l) => l.textContent.trim()) }));
        if (s.sizes) bad.push(`${id}: a sizes preset the item does not carry`); }
    }
    { const r = await at('agent', 2, { name: 'x1' }); if (!r && await p.$('.cf-form .cf-sizes')) bad.push('agent: sizes shown on a kind with no sizing'); }
    if (!(await envCreate()) && await p.$('.mt-card .cf-sizes')) bad.push('environment: sizes shown on a kind with no sizing');
    return [!bad.length && n > 0, bad.length ? bad.join('; ') : `${n} offer items, agent access and an environment: no size Pacto did not read from the item`];
  },

  async cf_no_placement_for_offering() { const r = await at('offer', 1); if (r) return [false, r]; const n = await p.$$eval('.cf-form .plc, .cf-form [data-plc-in], .cf-form [data-cff="cluster"]', (L) => L.length); return [n === 0, n ? 'the offering create flow places it' : 'no placement on an offering']; },

  async yaml_forbids(k, c) { const r = await at(c.goal, Math.min(4, c.goal === 'gate' ? 2 : 1), { name: 'x1', ...c.patch }); if (r) return [false, r]; const y = await cfYaml(); const hits = c.patterns.filter((re) => new RegExp(re, 'm').test(y)); return [!hits.length && !!y, hits.length ? `create-flow Code has ${hits.map((h) => '/' + h + '/').join(', ')}${c.why ? ' — ' + c.why : ''}` : y ? 'Code holds no forbidden relation' : 'no Code']; },

  async yaml_kind(k, c) { const r = await at(c.goal, 1, c.patch); if (r) return [false, r]; const ks = docKinds(await cfYaml()); return [sameKind(ks[0], c.expect), `create-flow Code prints kind ${ks.join(' + ')}; model says ${c.expect}`]; },

  async page_code(k, c) {
    const F = c.route === '/build/advanced' ? [{ name: 'ladder.yaml', body: await mapCode() }] : (await go(c.route), await codeFiles()); if (!F) return [false, `no Code for ${c.route}`];
    const f = (c.file && (F.find((x) => x.name === c.file) || F.find((x) => x.name.endsWith(c.file.split('/').pop())))) || F[0]; const bad = [];
    for (const re of c.requires || []) if (!new RegExp(re, 'm').test(f.body)) bad.push(`missing /${re}/`);
    for (const re of c.forbids || []) if (new RegExp(re, 'm').test(f.body)) bad.push(`has /${re}/`);
    if (c.gate_values_are_refs) { const G = await graph();
      const pol = await p.evaluate(async () => ((await (await fetch('/api/block/list?kind=policy&pageSize=50')).json()).blocks || []).map((x) => x.name));
      for (const g of [...new Set(G.gates)]) { if (pol.includes(g)) continue; /* a policy block (gate blocks are kind policy) */ await go(`/build/path?focus=gb:${g}`); const t = await text('.mt-card'); if (!/gate/.test(t) || /Nothing called/.test(t)) bad.push(`"${g}" is text, not a gate block Your platform opens`); } }
    return [!bad.length, `${c.route} ${f.name}: ${bad.join('; ') || 'ok'}${bad.length && c.why ? ' — ' + c.why : ''}`];
  },

  async page_text(k, c) { await go(c.route); const t = await text(c.selector || '#app'); const miss = (c.requires || []).filter((re) => !new RegExp(re, 'i').test(t)); return [!miss.length, miss.length ? `${R(c.route)} ${c.selector || ''} never mentions ${miss.join(', ')} — ${c.why || ''}` : 'shown']; },

  // a golden path's start is its template: step 2 names no language the template does not carry
  async cf_language_from_skeletons() { const r = await at('golden-path', 2); if (r) return [false, r]; const lang = await p.$$('.cf-form [data-cff="language"]'); return [!lang.length, lang.length ? 'a language list the template does not carry' : 'no language list: the template picked on step 1 is the start']; },

  // what a golden path bundles must be available along the ladder its services follow: the platform map's availability
  // holds every offering the map names, and no environment offers one the catalog does not declare
  async cf_gp_bundles_available_on_ladder() { const G = await graph(); const decl = await p.evaluate(async () => ((await (await fetch('/api/fleet/entities?kinds=offering&declaration=declared&limit=500')).json()).entities || []).map((x) => x.label));
    const bad = Object.entries(G.avail).flatMap(([e, l]) => l.filter((o) => decl.length && !decl.includes(o)).map((o) => `${e} offers ${o}`));
    return [!bad.length && Object.keys(G.avail).length > 0, bad.length ? `available but not declared: ${bad.join(', ')}` : `${Object.keys(G.avail).length} environments offer only declared offerings`]; },

  // a claim's environments are where the offering is available, never a free list
  async claim_env_options(k, c) { const G = await graph(); await go(`/offerings/${c.offering}/request`);
    const s = await p.evaluate(() => { const lb = document.querySelector('[data-lbx][data-key="env"]'); const sel = document.querySelector('select[name="env"]'); return { opts: lb ? [...lb.querySelectorAll('[role="option"]:not([data-every])')].map((o) => o.dataset.v) : sel ? [...sel.options].map((o) => o.value) : null, free: !!document.querySelector('input[name="env"]') }; });
    const off = real('#' + c.offering).slice(1); const want = G.envs.filter((e) => (G.avail[e] || []).includes(off));
    if (!s.opts) return [!s.free, `Use ${off}: no environment list on the request (${s.free ? 'free text' : 'the request takes the service\'s own environments'}); available in [${want}]`];
    return [s.opts.length > 0 && !s.free, `Use ${off}: the environments of the service are a list [${s.opts}] (the platform map offers ${off} in [${want}]); never free text`]; },

  // a check goes on a step of a named ladder: every diamond on Path to production is one ladder edge, and every edge has one
  async cf_segments_are_ladder_edges() { const G = await graph(); const realE = new Set(G.ladders.flatMap((l) => l.ids.slice(1).map((e, i) => `${l.id}:${l.ids[i]}>${e}`)));
    await go('/build/path'); const offered = await p.$$eval('[data-mgate]', (E) => E.map((e) => e.dataset.mgate));
    const fake = offered.filter((x) => !realE.has(x)); const miss = [...realE].filter((x) => !offered.includes(x));
    return [!fake.length && !miss.length, `steps on no ladder: [${fake.join(', ') || '-'}]; ladder steps with no checks marker: [${miss.join(', ') || '-'}]`]; },

  // the gate panel adds a check to one step: no environment to pick, the step is where it opened
  async gate_offers_no_environment() { const G = await graph(); const l = G.ladders.find((x) => x.path.length > 1); await go(`/build/path?focus=${encodeURIComponent(`env:${l.ids[1]}/gate:${l.id}:${l.ids[0]}>${l.ids[1]}`)}`);
    const n = await p.$$eval('.mt-card [data-cfenv], .mt-card [data-cff="env"], .mt-card [data-cff="envs"]', (E) => E.length); const add = await p.locator('.mt-card [data-gsel]').count();
    return [!n && add > 0, `the checks on ${l.path[0]} → ${l.path[1]}: ${add} Add a check, ${n} environment controls`]; },

  // where an environment runs: one cluster or one environment offering, never both
  async env_target_one() { const r = await envCreate(); if (r) return [false, r]; const cl = p.locator('.mt-card [data-envc-cluster]'); const tag = await cl.evaluate((e) => (e.tagName === 'SELECT' && !e.multiple ? 'select' : e.tagName));
    await cl.evaluate((e) => { const o = [...e.options].map((x) => x.value).find(Boolean); if (o) { e.value = o; e.dispatchEvent(new Event('change', { bubbles: true })); } });
    const offOff = await p.locator('.mt-card [data-envc-off]').isDisabled();
    return [tag === 'select' && offOff, `where it runs: a ${tag} of clusters; choosing one ${offOff ? 'turns off' : 'leaves on'} the environment offering`]; },

  // an environment joins a ladder where a '+' sits on it: every ladder offers it
  async env_ladder_membership(k, c) { const G = await graph(); await go('/build/path'); const lads = await p.$$eval('[data-mins]', (E) => [...new Set(E.map((e) => e.dataset.mins.split('|')[0]))]);
    const got = lads.length > 1 ? 'many' : lads.length ? 'one' : 'none';
    return [got === c.expect && lads.length === G.ladders.filter((l) => l.path.length > 1).length, `'+' on ${lads.length} of ${G.ladders.length} ladders: ${got}, model says ${c.expect}`]; },

  // an environment is stored in the platform map (kind Ladder), with no requesters
  async env_stored_in_map(k, c) { const r = await envCreate(); if (r) return [false, r]; await p.fill('.mt-card [data-envc-name]', 'perf'); await p.click('.mt-card [data-envc-add]'); await p.waitForTimeout(300);
    const y = await mapCode(); const kinds = await p.evaluate(async () => ((await (await fetch('/api/block/list?kind=ladder&pageSize=10')).json()).blocks || []).map((b) => b.kind));
    const hits = (c.forbids || []).filter((re) => new RegExp(re, 'm').test(y)); await p.evaluate(() => sessionStorage.clear());
    return [/\n {2}- name: perf\n/.test(y) && sameKind(kinds[0], c.expect) && !hits.length, `the new environment is in the platform map (${/- name: perf/.test(y) ? 'yes' : 'no'}), whose kind is ${kinds[0]}${hits.length ? `; it has ${hits.join(', ')}` : ''}; model says ${c.expect}`]; },

  async cf_cluster_from_members() { const r = await envCreate(); if (r) return [false, r]; const G = await graph();
    const s = await p.evaluate(() => { const e = document.querySelector('.mt-card [data-envc-cluster]'); return e && { tag: e.tagName, opts: [...e.options].map((o) => o.value).filter(Boolean) }; });
    if (!s) return [false, 'no cluster control for a new environment']; const extra = s.opts.filter((o) => !G.members.includes(o));
    return [!extra.length && s.tag === 'SELECT' && s.opts.length > 0, `cluster control is ${s.tag}; options [${s.opts}] vs joined members [${G.members}]`]; },

  async cf_namespace_pairs_cluster() { const r = await envCreate(); if (r) return [false, r];
    const off = await p.locator('.mt-card [data-envc-ns]').isDisabled(); const cl = p.locator('.mt-card [data-envc-cluster]'); await cl.evaluate((e) => { const o = [...e.options].map((x) => x.value).find(Boolean); if (o) { e.value = o; e.dispatchEvent(new Event('change', { bubbles: true })); } }); const on = !(await p.locator('.mt-card [data-envc-ns]').isDisabled());
    return [off && on, off && on ? 'a namespace always comes with its cluster: the field waits for a cluster' : `namespace field ${off ? '' : 'open '}without a cluster, ${on ? '' : 'closed '}with one`]; },

  async cf_vcluster_names_offering() { const r = await envCreate(); if (r) return [false, r]; const off = !!(await p.$('.mt-card [data-envc-off]')); const quota = !!(await p.$('.mt-card [data-cff="cpu"], .mt-card [data-env-lim]'));
    const bad = []; if (!off) bad.push('the create mode names no environment offering'); if (quota) bad.push('the create mode shows ResourceQuota limits');
    return [!bad.length, bad.join('; ') || 'a new cluster per request names its environment offering and takes its schema']; },

  // where an environment goes on a ladder comes from the platform map: a '+' between every two steps of every ladder
  async cf_env_position_from_graph() { const G = await graph(); await go('/build/path');
    const ins = await p.$$eval('[data-mins]', (E) => E.map((e) => e.dataset.mins));
    const miss = G.ladders.filter((l) => l.path.slice(1).some((_, i) => !ins.includes(`${l.id}|${i + 1}`))).map((l) => l.name);
    return [!miss.length && ins.length > 0, `a '+' between every two steps of every ladder (${ins.length} insert points)${miss.length ? '; missing on: ' + miss.join(', ') : ''}`]; },

  async code_kind_consistent(k, c) { const kinds = await p.evaluate(async () => ((await (await fetch('/api/block/list?kind=policy&pageSize=10')).json()).blocks || []).map((b) => b.kind)); const a = kinds[0];
    const G = await graph(); const gate = G.gates[0]; await go(`/build/path?focus=gb:${gate}`); const zt = await text('.mt-card');
    const z = /\bgate\b/.test(zt) && !/No environment or ladder called|No step into/.test(zt);
    return [sameKind(a, c.expect) && z, `gate blocks are kind ${a}; the ${gate} zoom ${z ? 'opens the same gate block' : 'does not open a gate block'}; model says ${c.expect}`]; },

  // agent access is scoped by environments picked from the platform map, never a namespace nobody picked
  async cf_agent_namespace_picker() { const r = await at('agent', 2); if (r) return [false, r]; const envs = await p.$$eval('.cf-form [data-cfagenv]', (E) => E.map((e) => e.dataset.cfagenv)); const G = await graph();
    const y = await cfYaml(); const ns = (y.match(/namespaces:.*$/m) || [''])[0];
    return [envs.length === G.envs.length && !/namespaces:\s*\[?\s*["']?[a-z]/.test(ns), `agent access picks environments [${envs}] from the platform map [${G.envs}]; Code writes "${ns || 'no namespace'}"`]; },

  async settings_no_second_store(k, c) { await go('/settings'); const t = await p.evaluate(() => document.querySelector('#app')?.textContent || ''); const hit = c.keys.filter((x) => t.includes(x)); return [!hit.length, hit.length ? `Settings also sets ${hit.join(', ')}` : 'no duplicated relation']; },

  async source_types_complete(k, c) { await go('/sources/connect?step=1'); const t = await text('#app'); const miss = c.labels.filter((x) => !new RegExp(x, 'i').test(t)); return [!miss.length, miss.length ? `Connect a data source lacks the types: ${miss.join(', ')}` : 'every source type']; },

  async source_k8s_binds_member() { await go('/sources/connect?step=2&kind=k8s'); const G = await graph(); const s = await p.$$eval('#app label.fld', (L) => L.map((l) => [l.querySelector('span')?.textContent.trim(), l.querySelector('input, select')?.tagName, l.querySelector('select') ? [...l.querySelector('select').options].map((o) => o.value) : null]));
    const memberSel = s.find(([, t, o]) => t === 'SELECT' && o && o.length && o.every((v) => G.members.includes(v))); const free = s.filter(([l, t]) => /endpoint|cluster name/i.test(l || '') && t === 'INPUT').map(([l]) => l);
    return [!!memberSel && !free.length, `kubernetes source form: ${memberSel ? 'member picker' : 'no member picker'} [${s.map((x) => x[0]).join(', ')}]${free.length ? '; free text ' + free.join(', ') : ''}`]; },

  async member_envs_exist() { await go('/sources/add-cluster'); const G = await graph(); const t = await text('#app');
    const named = [...t.matchAll(/environments? ([a-z0-9-]+(?:, [a-z0-9-]+)*)/g)].flatMap((m) => m[1].split(',').map((x) => x.trim())).filter((e) => e && !/^(it|the|a|of|in|on|for|and)$/.test(e));
    const cl = G.memberEnvs;
    const bad = [...new Set(cl.filter((e) => !G.envs.includes(e)))];
    return [!bad.length, bad.length ? `members list environments that are not in the platform map: ${bad.join(', ')} (map: ${G.envs.join(', ')})` : `members list only platform-map environments (${[...new Set(cl)].join(', ')}${named.length ? '' : ''})`]; },

  // where an environment runs: one cluster a joined member is, chosen from a list (Path to production's create mode)
  async placement_targets(k, c) { const r = await envCreate(); if (r) return [false, r]; const G = await graph();
    const s = await p.evaluate(() => { const e = document.querySelector('.mt-card [data-envc-cluster]'); return { tag: e?.tagName, opts: e ? [...e.options].map((o) => o.value).filter(Boolean) : [] }; });
    const extra = s.opts.filter((x) => !G.members.includes(x));
    return [s.tag === 'SELECT' && !extra.length, `placement cluster ${s.tag || 'absent'}: [${s.opts}]${extra.length ? '; not joined members: ' + extra.join(', ') : ''}`]; },

  // a starter's fields are its own schema: the parameters its catalog entry lists
  async starter_field_source(k, c) { const r = await at('offer', 2, { pickItem: { tab: 'starter', id: c.item } }); if (r) return [false, r]; const f = await p.$$eval('.cf-form .cf-res li', (L) => L.map((l) => l.textContent.trim()));
    if (c.field_pattern) { const hit = f.filter((x) => new RegExp(c.field_pattern).test(x)); return [!hit.length, hit.length ? `${c.item} exposes ${hit.join(', ')} — ${c.why}` : `ok [${f.join(', ') || 'the plan reads them'}]`]; }
    const x = f.includes(c.field); return [!x || !(c.forbid_types || []).length, x ? `${c.item}.${c.field} offered — ${c.why}` : 'field absent']; },

  // enum-shape: the rendered Code of every route and every create flow holds identifiers only
  async 'enum-shape'(k, c) {
    const re = new RegExp(c.pattern); const up = c.allow_upstream !== false; const bad = [];
    // the enum fields the product owns: every block-schema property whose enum is identifiers (one that mirrors an upstream
    // API's spelling, like a Kubernetes type, keeps it) and the create forms' own choices (where it runs, agent mode, ingress)
    const keys = new Set(['where', 'mode', 'ingress']); const SCH = new URL('../../../block/schema/', import.meta.url);
    const walk = (o, k) => { if (Array.isArray(o)) return o.forEach((x) => walk(x, k)); if (!o || typeof o !== 'object') return; if (k && Array.isArray(o.enum) && o.enum.every((v) => typeof v !== 'string' || v === '' || /^[a-z]/.test(v))) keys.add(k);
      for (const [kk, v] of Object.entries(o)) walk(v, ['properties', '$defs', 'definitions', 'enum'].includes(kk) ? null : ['items', 'oneOf', 'anyOf', 'allOf'].includes(kk) ? k : kk); };
    for (const fn of fs.readdirSync(SCH).filter((x) => x.endsWith('.json'))) walk(JSON.parse(fs.readFileSync(new URL(fn, SCH), 'utf8')), null);
    const scan = (where, t) => { for (const h of codeEnumHits(t, keys, re, up)) bad.push(`${where} ${h}`); };
    const routes = await crawl(); for (const x of routes) if (x.code) scan(x.r, x.code);
    for (const g of ['offer', 'golden-path', 'agent']) { if (await at(g, 2, { name: 'x1' })) continue; scan(`create ${g}`, await cfYaml()); }
    scan('platform map', await mapCode());
    const u = [...new Set(bad)];
    return [!u.length, u.length ? `${u.slice(0, +(process.env.ES_ALL || 8)).join('; ')}${u.length > 8 ? ` and ${u.length - 8} more` : ''} — ${c.why}` : `the Code of ${routes.length} routes and every create flow hold identifiers only`]; },

  async vocab(k, c) {
    const hit = (t) => c.forbids.filter((w) => (c.case_sensitive ? new RegExp(`(?<![A-Za-z0-9])${w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![A-Za-z0-9])`).test(t) : t.toLowerCase().includes(w.toLowerCase())));
    if (c.route !== '*') { await go(c.route); const h = hit(await text(c.selector || '#app')); return [!h.length, h.length ? `${c.route} says "${h.join('", "')}" — ${c.why}` : 'ok']; }
    const bad = []; const routes = await crawl();
    for (const x of routes) { const h = hit(x.body); if (h.length) bad.push(`${x.r}: "${h.join('", "')}"`); }
    return [!bad.length, bad.length ? `${bad.slice(0, 5).join('; ')} — ${c.why}` : `${routes.length} routes say none of ${c.forbids.join(', ')}`]; },
};

// Where the product keeps a relation in another store than the kind's documents, the check reads that store: the
// vulnerability threshold and scan age are each Stage's own (Settings points to the platform map instead of holding a
// copy), a golden path is a template contract with no ladder or gate in it (its services follow the platform map's
// assignment) and the gate zooms are the demo's gate blocks on the test → prod step.
const ADAPT = {
  'golden-path page_code /golden-paths/go-http-postgres': { file: 'pacto.yaml', requires: [], forbids: ['^\\s*gate:', '^\\s*ladder:'], why: 'the ladder its services follow is the platform map assignment, never a copy in the template' },
  'golden-path page_text /build?focus=gp:go-http-postgres .mt-card': { route: '/golden-paths/go-http-postgres', selector: '#app' },
  'gate page_code /vulnerabilities/CVE-2026-48213': { requires: ['minSeverity: (critical|high|medium|low)', 'maxScanAge: \\d+h'], forbids: ['teams:'], why: 'the vulnerability gate is each Stage\'s own (one store), never by team' },
  'gate page_text /build?focus=env:production/gate:regulated:audit>production .mt-card': { route: '/build/path?focus=env:prod/gate:test>prod:test>prod', requires: ['one of each kind per step', 'already on this step'] },
  'gate page_text /build?focus=gb:no-critical-vulns .mt-card': { route: '/build/path?focus=gb:vuln', requires: ['vulnerabilit', 'on the way into prod in ladder', 'Unknown'] },
  'settings page_code /settings': { file: 'settings.yaml', requires: [], forbids: ['minSeverity', 'severityThreshold', 'maxScanAge', 'scanMaxAge'], why: 'the threshold and the scan age are each Stage\'s own: Settings holds no second store' },
  'settings page_text /build/path/safety?open=security': { requires: ['Security', 'Where the gates sit', 'spec.gates.vulnerabilities'] },
  // a service's Audit log section is on its History tab
  'vulnerability page_text /services/invoices .aud-mini': { route: '/services/invoices?tab=history' },
  // #639 as the real product words it: revisions grouped as In production, Running, Not running, Not affected (VEX) and
  // Unknown with its reason; the Security lens reads each service's evidence; an advisory no SBOM carries is notFound; an
  // exception is the service's acceptVulnerability until a day at most 30 days ahead, signed by a person who owns it
  'vulnerability page_text /vulnerabilities/CVE-2026-48213': { requires: ['In production', 'Running', 'Not running', 'Not affected \\(VEX\\)', 'Unknown: no SBOM', 'consumers', 'never safe'] },
  'vulnerability page_text /vulnerabilities #modebar': { requires: ['Security', 'critical', 'Unknown', 'CVE-2026-48213', 'never clean'] },
  'vulnerability page_text /vulnerabilities/CVE-2026-48213 .aud-mini': { requires: ['Audit log', 'about CVE-2026-48213', 'Open in Audit log'] },
  'vulnerability page_text /vulnerabilities/CVE-2099-00001': { requires: ['CVE-2099-00001', 'No signed SBOM carries it', 'notFound'] },
  // Home's security lens names the open advisories of the running revisions (the advisory row left Home in #600 M16)
  'vulnerability page_text / #home-adv': { route: '/?lens=security', selector: 'main', requires: ['Open advisories', 'in the running revisions'] },
  'sbom page_text /services/invoices #s-sec > summary': { route: '/services/payments-reconciler', selector: '#s-sec', requires: ['SBOM', 'package', 'last scan', 'by (trivy|grype|osv-scanner)'] },
  'sbom page_code /services/invoices': { route: '/services/payments-reconciler', file: 'pacto.yaml', requires: [], forbids: ['sbom: none'], why: 'publish.artifacts[].sbom is the one home of the SBOM a build writes' },
  'scan page_text /sources?focus=src:ci .mt-card': { route: '/sources', selector: '#app', requires: ['SBOMs and scans', 'signed SBOM and scan'] },
  'scan page_text /services/payments-worker #s-sec > summary': { route: '/services/payments-webhooks', selector: '#s-sec', requires: ['last scan \\d{4}-\\d\\d-\\d\\d'] },
  'vulnerability-exception page_code /vulnerabilities/CVE-2026-48213': { requires: ['acceptVulnerability:', 'until:', 'at most 30 days', 'a person who owns the service signs it'] },
  'vulnerability-exception page_text /vulnerabilities/CVE-2026-48213?do=exception .drawer': { requires: ['person', 'an agent writes a draft', 'at most 30 days', 'until it expires'] },
};
const jobs = [];
for (const [kind, spec] of Object.entries(MODEL.kinds)) { if (ONLY && !ONLY.includes(kind)) continue; for (const c of spec.checks || []) jobs.push([kind, { ...c, ...ADAPT[`${kind} ${c.type} ${c.route}${c.selector ? ' ' + c.selector : ''}`] }]); }
for (const c of MODEL.global_checks || []) if (!ONLY || ONLY.includes(c.type)) jobs.push(['vocabulary', c]);
if (!jobs.length) { console.error('domain-model-test: 0 checks selected; refusing to report PASS'); process.exit(1); }
// the platform map is read once, first: graph() opens Path to production to read it, which would leave a create-flow step a check just opened
await graph();
for (const [kind, c] of jobs.filter(([kind], j) => kind === 'vocabulary' || j % SN === SH)) { // the vocabulary checks read this part's routes (crawl)
  const name = c.type + (c.goal ? `(${c.goal}${c.step ? ' step ' + c.step : ''}${c.relation ? ' ' + c.relation : ''})` : c.route ? `(${c.route})` : c.item ? `(${c.item})` : '');
  if (!CHECK[c.type]) { out(false, kind, name, 'no real-build implementation for this check type'); continue; }
  if (process.env.DM_TRACE) console.error(`${((Date.now() - t0) / 1000).toFixed(0)}s ${kind} ${name}`);
  try { const [ok, detail] = await CHECK[c.type](kind, c); out(ok, kind, name, detail); } catch (e) { out(false, kind, name, 'error: ' + e.message.split('\n')[0]); }
}
await b.close();
const fails = res.filter((r) => !r.ok).length;
console.log('domain-model-test against the real build\n' + res.map((r) => r.line).join('\n'));
if (pageErrs.length) console.log('page errors: ' + [...new Set(pageErrs)].slice(0, 5).join(' | '));
console.log(`\n${res.length - fails} passed, ${fails} failed, ${res.length} checks, ${((Date.now() - t0) / 1000).toFixed(1)} s`);
process.exit(fails ? 1 : 0);
