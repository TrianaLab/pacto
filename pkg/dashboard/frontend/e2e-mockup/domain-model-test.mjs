import * as ENV from './env.mjs';
// Domain-model conformance of the release-C mockup: every kind's RELATIONS, not its properties.
// Reads domain-model.yaml next to this file and runs each kind's `checks:` (plus `global_checks:`) against the page BASE names.
//
//   BASE=... SERVE=... node e2e-mockup/domain-model-test.mjs     # the page under test (see env.mjs); source checks read SRC
//   DM_ONLY=gate,environment node ...                            # a subset of kinds
//
// The page is served from SERVE through serve-mem.mjs. Exit code 1 when any check fails.
// ponytail: one page, one context, sequential checks; each check navigates fresh, so order never matters. Runs in well under a minute.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
const HERE = path.dirname(fileURLToPath(import.meta.url));
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const yaml = (await import(NM + 'js-yaml/index.js')).default;
const { memServe } = await import(path.join(HERE, 'serve-mem.mjs'));
const { ROUTES } = await import(path.join(HERE, 'vqa-routes.mjs'));
const MODEL = yaml.load(fs.readFileSync(path.join(HERE, 'domain-model.yaml'), 'utf8'));
const FILE = path.basename(ENV.SRC); // the page source the source checks read (SRC, see env.mjs)
const BASE = `${ENV.PAGE}?live=0`;
const ONLY = process.env.DM_ONLY ? process.env.DM_ONLY.split(',') : null;

const t0 = Date.now();
const b = await chromium.launch(); const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx);
const p = await ctx.newPage(); const pageErrs = []; p.on('pageerror', (e) => pageErrs.push(e.message));
const res = []; const out = (ok, kind, name, detail) => res.push({ ok, line: `${ok ? 'ok  ' : 'FAIL'} ${kind.padEnd(18)} ${name}${detail ? ' :: ' + detail : ''}` });

const go = async (route, settle = 450) => { await p.goto(BASE + '&n=' + Math.random() + '#' + route); await p.waitForTimeout(settle); };
const DEFAULT_PICK = { offer: { tab: 'starter', id: 'postgresql' }, 'golden-path': { tab: 'found', id: null } };
// Open the create flow at a step with a valid draft: the step-1 answer is injected, the rest is the flow's own default.
async function at(goal, step, patch = {}) {
  await go('/', 150);
  const url = await p.evaluate(([g, st, pt, dp]) => {
    sessionStorage.clear();
    const d = { goal: g, touched: {}, tried: {}, ...JSON.parse(JSON.stringify(CF_DEF[g] || {})), s1: true };
    const pk = pt.pickItem || dp; delete pt.pickItem;
    if (pk && (g === 'offer' || g === 'golden-path')) { const L = cfItems(g, pk.tab); const it = (pk.id ? L.find((x) => x.id === pk.id) : L[0]) || L[0]; if (it) cfPick(d, it); }
    Object.assign(d, pt); CFset(d); return `#/build/new?goal=${g}&step=${st}`;
  }, [goal, step, { ...patch }, DEFAULT_PICK[goal] || null]);
  await p.goto(BASE + '&n=' + Math.random() + url); await p.waitForTimeout(450);
  const got = await p.evaluate(() => new URLSearchParams(location.hash.split('?')[1]).get('step'));
  return String(got) === String(step) ? null : `the flow redirected to step ${got}`;
}
// What a step offers for one relation: the controls in the form that set it, and whether they choose one or many.
const DET = {
  environment: { sel: '.cf-form [data-cfenv]' },
  ladder_pick_one: { sel: '.cf-form input[name="cflad"]' },
  skeleton: { sel: '.cf-form [data-cfskel]' },
  offering: { sel: '.cf-form [data-cfoff]' },
  target_kind: { sel: '.cf-form [data-cff="where"]' },
  cluster: { sel: '.cf-form [data-cff="cluster"]' },
  segment: { sel: '.cf-form [data-cff="seg"]' },
  // ladder membership of a new environment: a group labelled "ladder" with controls in it
  ladder_membership: { fn: () => [...document.querySelectorAll('.cf-form fieldset, .cf-form label.fld')].filter((f) => /ladder/i.test((f.querySelector('legend, span')?.textContent) || '')).flatMap((f) => [...f.querySelectorAll('input, select')]) },
};
async function offers(rel) {
  const d = DET[rel]; return p.evaluate(([sel, fn]) => { const els = sel ? [...document.querySelectorAll(sel)] : (0, eval)('(' + fn + ')')(); const vis = els.filter((e) => e.offsetParent !== null || e.closest('details')); const types = [...new Set(vis.map((e) => e.tagName === 'SELECT' ? (e.multiple ? 'multi' : 'select') : e.type))]; return { n: vis.length, types }; }, [d.sel || null, d.fn ? d.fn.toString() : null]);
}
const cardOf = (o) => (!o.n ? 'none' : o.types.every((t) => t === 'radio' || t === 'select') ? 'one' : 'many');
const graph = () => p.evaluate(() => { const L = orgLadder(); const nm = (id) => (L.rungs.find((r) => r.id === id) || {}).name || id; return { envs: L.rungs.map((r) => r.name), ladders: L.ladders.map((l) => ({ id: l.id, name: l.name, path: l.path.map(nm) })), avail: (typeof mGet === 'function' ? mGet().avail : {}), members: typeof MEMBERS !== 'undefined' ? MEMBERS : [] }; });
const docKinds = (y) => [...y.matchAll(/^kind:\s*(\S+)/gm)].map((m) => m[1]);
const codeFiles = (route) => p.evaluate((r) => { const x = codeFor(r.split('?')[0].split('/').filter(Boolean)); return x ? (x.files || []).map((f) => ({ name: f.name || f[0] || '', body: f.body || f.text || f.c || '' })) : null; }, route);
const sizingRe = new RegExp(MODEL.sizing.field_pattern);


// enum-shape: every value a user writes in YAML/JSON is an identifier (lowerCamelCase, no spaces); human wording lives in a label.
// Not identifiers at all, so out of scope: URLs, object refs (namespace/name[:key]), numbers, versions, durations, <placeholders>.
const NOT_IDENT = /^(https?:\/\/|oci:\/\/|\/|<|\$\{)|^[a-z0-9.-]+\/[\w./-]+(:\w+)?$|^\d[\d.]*[a-zA-Z]*$/;
// allow_upstream: values that mirror an upstream API keep its spelling. Keep this list explicit and small.
const UPSTREAM = new Set([
  'Orphan', 'Delete', // Crossplane deletionPolicy
  'Observe', // Crossplane managementPolicies
  'IfNotPresent', 'Always', 'Never', 'ClusterIP', 'NodePort', 'LoadBalancer', // Kubernetes
  'B_Standard_B1ms', 'GP_Standard_D2s_v3', // Azure Database for PostgreSQL SKUs
  'ECDSA', 'RSA', // cert-manager privateKey.algorithm
  'A', 'CNAME', // DNS record types (external-dns)
  'EUR', 'USD', 'GBP', // ISO 4217 currency codes (OpenCost)
]);
const badValue = (v, re, upstream = true) => { v = String(v).trim(); if (v === '') return null; if (/\s/.test(v)) return 'has a space'; if (/^idp$/i.test(v)) return 'says idp (the word is platform)';
  if (NOT_IDENT.test(v) || (upstream && UPSTREAM.has(v))) return null; return re.test(v) ? null : 'is not lowerCamelCase'; };
// Scan a Code view (YAML, flow maps, JSON, CLI flags) for values of enum keys. keys: Set of field names (last dotted segment, lowerCamelCase).
function codeEnumHits(text, keys, re, upstream) {
  const hits = []; const camel = (k) => k.replace(/-([a-z])/g, (m, c) => c.toUpperCase()); const unq = (x) => x.trim().replace(/^(['"])(.*)\1$/, '$2');
  const vals = (raw) => { raw = raw.replace(/\s+#.*$/, '').trim(); return raw.startsWith('[') ? raw.replace(/^\[|\]$/g, '').split(',').map(unq) : [unq(raw)]; };
  const take = (k, raw) => { const key = camel(k.split('.').pop()); if (key === 'idp') hits.push(`key ${k} says idp (the key is platform)`); if (!keys.has(key)) return; for (const v of vals(raw)) { const why = badValue(v, re, upstream); if (why) hits.push(`${k}: "${v}" ${why}`); } };
  for (const line of text.split('\n')) { let m;
    if ((m = line.match(/^\s*-?\s*([A-Za-z][\w.-]*):\s*(\S.*)$/)) && !/^[{]/.test(m[2])) take(m[1], m[2]); else if (m = line.match(/^\s*-?\s*([A-Za-z][\w.-]*):\s*$/)) take(m[1], '');
    for (const f of line.matchAll(/[{,]\s*"?([A-Za-z][\w.-]*)"?:\s*("[^"]*"|'[^']*'|\[[^\]]*\]|[^,}\]]+)/g)) take(f[1], f[2]);
    for (const f of line.matchAll(/--([a-z][\w-]*)[= ]('[^']*'|"[^"]*"|[^\s\\'"]+)/g)) take(f[1], f[2]); }
  return [...new Set(hits)];
}
{ // proof: the rule catches the old values, in a field model and in a rendered Code view, and passes their identifiers
  const re = new RegExp('^[a-z][a-zA-Z0-9.-]*$'), K = new Set(['scope', 'readAs']);
  console.assert(badValue('whole cluster', re) === 'has a space' && badValue('wholeCluster', re) === null && badValue('IfNotPresent', re) === null && badValue('IfNotPresent', re, false), 'enum-shape classifier');
  console.assert(codeEnumHits('spec:\n  scope: "whole cluster"\n  readAs: federatedIdentity', K, re).length === 1 && codeEnumHits('pacto x --scope \'one namespace\'', K, re).length === 1 && codeEnumHits('scope: wholeCluster', K, re).length === 0, 'enum-shape Code scan');
  if (badValue('whole cluster', re) !== 'has a space' || codeEnumHits('scope: "whole cluster"', K, re).length !== 1) throw new Error('enum-shape self-check failed');
}

const CHECK = {
  async cf_offers(k, c) { const r = await at(c.goal, c.step, c.patch); if (r) return [false, r]; const o = await offers(c.relation); const got = cardOf(o); return [got === c.expect, `step ${c.step} offers ${c.relation}: ${got} (${o.n} controls, ${o.types.join('/') || '-'}), model says ${c.expect}`]; },

  async cf_sizes_iff_sizing() { const items = await (async () => { await go('/build', 200); return p.evaluate(() => ['starter', 'found'].flatMap((t) => cfItems('offer', t).map((x) => ({ tab: t, id: x.id })))); })(); const bad = [];
    for (const it of items) { const r = await at('offer', 2, { pickItem: it }); if (r) { bad.push(`${it.id}: ${r}`); continue; }
      const s = await p.evaluate(() => ({ sizes: !!document.querySelector('.cf-form .cf-sizes'), fields: cfFields(CFd()).map((f) => f.n) })); const own = s.fields.some((f) => sizingRe.test(f));
      if (s.sizes !== own) bad.push(`${it.id}: sizes ${s.sizes ? 'shown' : 'absent'} but own schema ${own ? 'has' : 'has no'} sizing field [${s.fields.join(', ')}]`); }
    for (const g of ['environment', 'gate', 'golden-path', 'agent']) { const r = await at(g, 2, { name: 'x1', rules: g === 'gate' ? [{ t: 'approval', n: 2, who: ['role:release-manager'] }] : undefined }); if (!r && await p.$('.cf-form .cf-sizes')) bad.push(`${g}: sizes shown on a kind with no sizing`); }
    return [!bad.length, bad.length ? bad.join('; ') : `${items.length} offer items and 4 other kinds: sizes iff the item's own schema has a sizing field`]; },

  async cf_no_placement_for_offering() { await at('offer', 1, { pickItem: { tab: 'found', id: 'rds-postgres' } }); const n = await p.$$eval('.cf-form .plc, .cf-form [data-plc-in]', (L) => L.length); return [n === 0, n ? 'offering step 1 Advanced has a Placements panel ("Where it runs" + Add placement): an offering is not placed; its producer is installed per member and claims render per rendersOn' : 'no placement on an offering']; },

  async yaml_forbids(k, c) { const r = await at(c.goal, 1, { name: 'x1', ...c.patch }); const y = await p.evaluate(() => cfYaml(CFd())); const hits = c.patterns.filter((re) => new RegExp(re, 'm').test(y)); return [!hits.length, hits.length ? `create-flow Code has ${hits.map((h) => '/' + h + '/').join(', ')}${c.why ? ' — ' + c.why : ''}${r ? ' (' + r + ')' : ''}` : 'Code holds no forbidden relation']; },

  async yaml_kind(k, c) { await at(c.goal, 1, c.patch); const ks = docKinds(await p.evaluate(() => cfYaml(CFd()))); return [ks[0] === c.expect, `create-flow Code prints kind ${ks.join(' + ')}; model says ${c.expect}`]; },

  async page_code(k, c) { await go(c.route); const F = await codeFiles(c.route); if (!F) return [false, `no Code for ${c.route}`]; const f = F.find((x) => x.name === c.file) || F[0]; const bad = [];
    for (const re of c.requires || []) if (!new RegExp(re, 'm').test(f.body)) bad.push(`missing /${re}/`);
    for (const re of c.forbids || []) if (new RegExp(re, 'm').test(f.body)) bad.push(`has /${re}/`);
    if (c.gate_values_are_refs) { const ids = await p.evaluate(() => gateBlocks().map((g) => g.id)); let doc = null; try { doc = yaml.load(f.body.replace(/^#.*$/gm, '')); } catch (e) { bad.push('ladder.yaml does not parse: ' + e.message.split('\n')[0]); }
      for (const l of doc?.spec?.ladders || []) for (const [seg, v] of Object.entries(l.gates || {})) { const vals = Array.isArray(v) ? v : [v]; const notRef = vals.filter((x) => !ids.includes(x)); if (notRef.length) bad.push(`${l.name} ${seg}: "${notRef.join('", "')}" is text, not a gate block ref`); } }
    return [!bad.length, `${c.route} ${f.name}: ${bad.join('; ') || 'ok'}${bad.length && c.why ? ' — ' + c.why : ''}`]; },

  async page_text(k, c) { await go(c.route); const t = await p.evaluate((s) => document.querySelector(s)?.innerText || '', c.selector || '#app'); const miss = (c.requires || []).filter((re) => !new RegExp(re, 'i').test(t)); return [!miss.length, miss.length ? `${c.route} ${c.selector || ''} never mentions ${miss.join(', ')} — ${c.why || ''}` : 'shown']; },

  async cf_language_from_skeletons() { const r = await at('golden-path', 2); if (r) return [false, r]; const s = await p.evaluate(() => ({ lang: (cfFields(CFd()).find((f) => f.n === 'language') || {}).values || [], skel: [...document.querySelectorAll('.cf-form [data-cfskel]:checked')].map((x) => x.dataset.cfskel) }));
    return [JSON.stringify(s.lang) === JSON.stringify(s.skel) && s.skel.length > 0, `language values [${s.lang}] vs offered skeletons [${s.skel}]`]; },

  async cf_gp_bundles_available_on_ladder(k, c) { const r = await at('golden-path', 3, { ladder: c.ladder }); if (r) return [false, r]; const G = await graph(); const L = G.ladders.find((l) => l.id === c.ladder || l.name === c.ladder);
    const chips = await p.$$eval('.cf-form [data-cfoff]', (E) => E.map((e) => e.dataset.cfoff)); const off = chips.filter((o) => !L.path.every((e) => (G.avail[e] || []).includes(o)));
    const seeded = await p.evaluate(() => { const d = mGet(); return Object.entries(d.gp).map(([g, l]) => [g, l]); }); const seedBad = seeded.flatMap(([g, l]) => l.filter((o) => !Object.values(G.avail).some((a) => a.includes(o))).map((o) => `${g} bundles ${o}`));
    return [!off.length, `ladder ${L.name} (${L.path.join(' → ')}): offered ${off.length ? 'but not available along it: ' + off.join(', ') : 'only offerings available along it'}${seedBad.length ? '; seed data: ' + seedBad.join(', ') + ' (available in no environment)' : ''}`]; },

  async gp_use_form(k, c) { await go(c.route); const s = await p.evaluate(() => { const f = [...document.querySelectorAll('#app .card')].find((c) => /Golden path/.test(c.innerText)) || document.querySelector('#app'); const labs = [...f.querySelectorAll('label.fld')].map((l) => [l.querySelector('span')?.textContent.trim(), l.querySelector('input, select')?.tagName]); return { labs, text: f.innerText }; });
    const bad = []; if (!s.labs.some(([l]) => /language|skeleton/i.test(l || ''))) bad.push('no language (skeleton) choice'); if (!/ladder/i.test(s.text)) bad.push('the ladder new services follow is not shown'); if (s.labs.some(([l, t]) => /namespace/i.test(l || '') && t === 'INPUT')) bad.push('free-text Namespace (the namespace comes from the environment placement)');
    return [!bad.length, `golden path "Use in a service": ${bad.join('; ') || 'ok'} [fields: ${s.labs.map((x) => x[0]).join(', ')}]`]; },

  async claim_env_options(k, c) { await go(`/offerings/${c.offering}/create?step=1`); const s = await p.evaluate(() => { const sel = document.querySelector('select[name="env"]') || [...document.querySelectorAll('label.fld')].find((l) => /^Environment/.test(l.querySelector('span')?.textContent || ''))?.querySelector('select'); const svcSel = [...document.querySelectorAll('label.fld')].find((l) => /For service/.test(l.querySelector('span')?.textContent || ''))?.querySelector('select, input');
      const svc = (svcSel?.value || svcSel?.options?.[svcSel.selectedIndex]?.textContent || '').split(' ')[0]; const L = typeof ladderOf === 'function' ? ladderOf(svc) : null; const nm = (id) => (orgLadder().rungs.find((r) => r.id === id) || {}).name || id;
      // the claim takes several environments at once: a multi listbox (shared Listbox) or, in older mockups, a select
      const lb = document.querySelector('[data-lbx][data-key="env"][data-multi]'); const lbOpts = lb ? [...lb.querySelectorAll('[role="option"]:not([data-every])')].map((o) => o.dataset.v) : null;
      return { opts: lbOpts || (sel ? [...sel.options].map((o) => o.value || o.textContent) : []), multi: !!lb, svc, path: L ? L.path.map(nm) : [], ladder: L?.name }; });
    const G = await graph(); const want = s.path.filter((e) => (G.avail[e] || []).includes(c.offering)); const same = JSON.stringify([...s.opts].sort()) === JSON.stringify([...want].sort());
    return [same, `Use ${c.offering} for ${s.svc} (ladder ${s.ladder}): environments offered [${s.opts}], model says available ∩ ladder = [${want}]`]; },

  async cf_segments_are_ladder_edges() { const r = await at('gate', 1, { name: 'g1' }); if (r) return [false, r]; const G = await graph(); const real = new Set(G.ladders.flatMap((l) => l.path.slice(1).map((e, i) => `${l.path[i]}>${e}`)));
    const offered = await p.$$eval('.cf-form [data-cff="seg"]', (E) => E.map((e) => `${(e.closest('label').querySelector('.more')?.textContent || '').replace(/^from\s+/, '')}>${e.value}`)); const fake = offered.filter((x) => !real.has(x)); const miss = [...real].filter((x) => !offered.includes(x));
    return [!fake.length && !miss.length, `segments offered that are on no ladder: [${fake.join(', ') || '-'}]; ladder segments not offered: [${miss.join(', ') || '-'}]; a segment must also name its ladder (dev>staging is on web and regulated)`]; },

  async cf_cluster_from_members() { const r = await at('environment', 1, { where: 'namespace', name: 'perf' }); if (r) return [false, r]; const G = await graph(); const s = await p.evaluate(() => { const e = document.querySelector('.cf-form [data-cff="cluster"]'); if (!e) return null; const dl = (e.getAttribute('list') && document.getElementById(e.getAttribute('list'))) || e.closest('label')?.querySelector('datalist'); const opts = e.tagName === 'SELECT' ? [...e.options].map((o) => o.value) : dl ? [...dl.options].map((o) => o.value) : []; return { tag: e.tagName, type: e.type, list: !!dl, opts }; });
    if (!s) return [false, 'no cluster control for a namespace target']; const extra = s.opts.filter((o) => !G.members.includes(o)); const free = s.tag === 'INPUT';
    return [!extra.length && !free, `cluster control is ${free ? 'free text (combobox over a datalist)' : s.tag}; options [${s.opts}] vs joined members [${G.members}]${extra.length ? '; not members: ' + extra.join(', ') : ''}`]; },

  async cf_namespace_pairs_cluster() { const bad = []; for (const where of ['namespace', 'cluster', 'vcluster']) { await at('environment', 1, { where, name: 'perf' }); const s = await p.evaluate(() => ({ ns: !!document.querySelector('.cf-form [data-cff="ns"]'), cl: !!document.querySelector('.cf-form [data-cff="cluster"]'), y: cfYaml(CFd()) }));
      if (s.ns && !s.cl) bad.push(`${where}: namespace without cluster`); const pl = s.y.split('kind: Placement')[1] || ''; if (/namespace:/.test(pl) && !/cluster:\s*\S/.test(pl)) bad.push(`${where}: Placement has a namespace and no cluster`); }
    return [!bad.length, bad.join('; ') || 'a namespace always comes with its cluster (form and Placement)']; },

  async cf_vcluster_names_offering() { await at('environment', 1, { where: 'vcluster', name: 'pv' }); const ctl = await p.evaluate(() => [...document.querySelectorAll('.cf-form input, .cf-form select')].filter((e) => e.offsetParent !== null && !['where', 'name'].includes(e.dataset.cff)).map((e) => e.dataset.cff || e.name)); await at('environment', 2, { where: 'vcluster', name: 'pv' }); const s2 = await p.evaluate(() => ({ quota: !!document.querySelector('.cf-form [data-cff="cpu"]'), t: document.querySelector('.cf-form')?.innerText || '' }));
    const bad = []; if (!ctl.length) bad.push('step 1 names no environment offering (which vcluster offering, which version) and no host cluster'); if (s2.quota) bad.push(`step 2 shows ResourceQuota limits "${(s2.t.match(/prefilled from [^.]+/) || [''])[0]}" although a vcluster's schema is the vcluster offering's`);
    return [!bad.length, bad.join('; ') || 'ok']; },

  async cf_env_position_from_graph() { const r = await at('environment', 3, { where: 'namespace', name: 'perf' }); if (r) return [false, r]; const G = await graph(); const opts = await p.$$eval('.cf-form [data-cff="after"] option', (O) => O.map((o) => o.value)); const miss = G.envs.filter((e) => !opts.includes(e));
    return [!miss.length && opts.length > 0, `position offers "after" [${opts}] from one flat list; graph environments never offered as upstream: [${miss}]; ladders: ${G.ladders.map((l) => l.name).join(', ')} (no choice of which ladders it joins)`]; },

  async code_kind_consistent(k, c) { await at(c.goal, 1, { name: 'g1', rules: [{ t: 'approval', n: 2, who: ['role:release-manager'] }] }); const a = docKinds(await p.evaluate(() => cfYaml(CFd())))[0]; await go(c.zoom); const z = await p.evaluate(() => (document.querySelector('.mt-card pre.code')?.textContent || '').match(/^kind:\s*(\S+)/m)?.[1] || '');
    return [a === c.expect && z === c.expect, `create flow prints kind ${a}, ${c.zoom} prints kind ${z || '(none)'}; model says ${c.expect}`]; },

  async cf_agent_namespace_picker() { await at('agent', 2, { nsScope: 'one' }); const s = await p.evaluate(() => [...document.querySelectorAll('.cf-form input, .cf-form select')].filter((e) => e.offsetParent !== null).map((e) => e.dataset.cff || e.name || e.type)); const y = await p.evaluate(() => cfYaml(CFd()));
    const picker = s.some((x) => /^(ns|namespace|namespaces)$/.test(x)); return [picker, `"One namespace" chosen; controls [${s}]; Code writes "${(y.match(/namespaces:.*$/m) || [''])[0]}" (a namespace nobody picked)`]; },

  async settings_no_second_store(k, c) { await go('/settings'); const t = await p.evaluate(() => document.querySelector('#app')?.textContent || ''); const hit = c.keys.filter((x) => t.includes(x)); return [!hit.length, hit.length ? `Settings also sets ${hit.join(', ')} (second store of the ladder, gate and agent-access kinds)` : 'no duplicated relation']; },

  async source_types_complete(k, c) { await go('/sources/connect?step=1'); const t = await p.evaluate(() => document.querySelector('#app')?.innerText || ''); const miss = c.labels.filter((x) => !new RegExp(x, 'i').test(t)); return [!miss.length, miss.length ? `Connect a data source lacks the types: ${miss.join(', ')}` : 'every source type']; },

  async source_k8s_binds_member() { await go('/sources/connect?step=2&kind=k8s'); const G = await graph(); const s = await p.evaluate(() => [...document.querySelectorAll('#app label.fld')].map((l) => [l.querySelector('span')?.textContent.trim(), l.querySelector('input, select')?.tagName, l.querySelector('select') ? [...l.querySelector('select').options].map((o) => o.value) : null]));
    const memberSel = s.find(([, t, o]) => t === 'SELECT' && o && o.length && o.every((v) => G.members.includes(v))); const free = s.filter(([l, t]) => /endpoint|cluster name/i.test(l || '') && t === 'INPUT').map(([l]) => l);
    return [!!memberSel && !free.length, `kubernetes source form: ${memberSel ? 'member picker' : 'no member picker'}${free.length ? '; free text ' + free.join(', ') + ' (joining a cluster is the cluster-member kind; a kubernetes source binds a member ref)' : ''}`]; },

  async member_envs_exist() { await go('/sources/add-cluster'); const G = await graph(); const t = await p.evaluate(() => document.querySelector('#app')?.innerText || ''); const named = [...t.matchAll(/· environments ([a-z0-9-]+(?:, [a-z0-9-]+)*)/g)].flatMap((m) => m[1].split(',').map((x) => x.trim())).filter(Boolean); const bad = [...new Set(named.filter((e) => !G.envs.includes(e)))];
    return [!bad.length, bad.length ? `members list environments that are not in the platform map: ${bad.join(', ')} (map: ${G.envs.join(', ')})` : 'members list only real environments']; },

  async placement_targets(k, c) { await go(c.route); const G = await graph(); const s = await p.evaluate(() => { const i = document.querySelector('[data-plc-in]'); return { free: i?.tagName === 'INPUT', opts: [...document.querySelectorAll('#plc-targets option')].map((o) => o.value) }; });
    const cl = [...new Set(s.opts.map((o) => o.split('/')[0]))]; const extra = cl.filter((x) => x !== 'vcluster' && !G.members.includes(x)); const vc = s.opts.filter((o) => o.startsWith('vcluster/'));
    const bad = []; if (extra.length) bad.push(`targets on clusters that are not joined members: ${extra.join(', ')} (members: ${G.members.join(', ')})`); if (vc.length) bad.push(`"${vc[0]}" names no environment offering`); if (s.free) bad.push('Add placement is free text');
    return [!bad.length, bad.join('; ') || 'ok']; },

  async starter_field_source(k, c) { await go('/build', 200); const f = await p.evaluate((id) => { const it = cfItems('offer', 'starter').find((x) => x.id === id); if (!it) return null; const d = { goal: 'offer', touched: {}, tried: {}, ...JSON.parse(JSON.stringify(CF_DEF.offer)) }; cfPick(d, it); return cfFields(d).map((x) => ({ n: x.n, type: x.type })); }, c.item);
    if (!f) return [false, `no starter ${c.item}`];
    if (c.field_pattern) { const hit = f.filter((x) => new RegExp(c.field_pattern).test(x.n)).map((x) => x.n); return [!hit.length, hit.length ? `${c.item} exposes ${hit.join(', ')} — ${c.why}` : 'ok']; }
    const x = f.find((y) => y.n === c.field); return [!x || !c.forbid_types.includes(x.type), x ? `${c.item}.${c.field} is ${x.type} — ${c.why}` : 'field absent']; },


  // enum-shape (route '*'): field models (mockup source literals plus the live settings and create-flow models) and the rendered Code of every route and every create flow.
  async 'enum-shape'(k, c) {
    const re = new RegExp(c.pattern); const up = c.allow_upstream !== false; const bad = []; const keys = new Set();
    const src = ENV.srcText();
    const lits = (s) => [...s.matchAll(/'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"/g)].map((m) => (m[1] ?? m[2]).replace(/\\'/g, "'"));
    const lineOf = (i) => src.slice(0, i).split('\n').length; const flag = (where, v) => { const why = badValue(v, re, up); if (why) bad.push(`${where}: "${v}" ${why}`); };
    for (const m of src.matchAll(/values:\s*\[([^\]]*)\]/g)) for (const v of lits(m[1])) flag(`source line ${lineOf(m.index)} values`, v); // every literal choice list, named or not
    for (const m of src.matchAll(/(?:\bn:\s*|\bkey:\s*|F2\()'([\w.-]+)'(?:(?!F2\(|\b(?:n|key):\s*')[^}]){0,600}?values:\s*\[[^\]]*\][\s}]*(?:,\s*(?:val|def):\s*('(?:[^'\\]|\\.)*'|\[[^\]]*\]))?/g)) { // the field it belongs to, and its default
      keys.add(m[1].split('.').pop()); for (const v of m[2] ? lits(m[2]) : []) flag(`source line ${lineOf(m.index)} ${m[1]} default`, v); }
    await go('/settings', 300);
    const live = await p.evaluate(() => { const L = SETI.filter((it) => it.ctl.values).map((it) => ({ n: it.key, vals: [...it.ctl.values, ...[].concat(it.val)] }));
      for (const g of Object.keys(CF_DEF)) { try { const d = { goal: g, touched: {}, tried: {}, ...JSON.parse(JSON.stringify(CF_DEF[g])), s1: true }; for (const f of cfFields(d)) if (f.type === 'enum' && f.values) L.push({ n: f.n, vals: [...f.values, ...String(f.def ?? '').split(/,\s*/)] }); } catch (e) {} }
      return L; });
    for (const f of live) { keys.add(f.n.split('.').pop()); for (const v of f.vals) { const why = badValue(v, re, up); if (why) bad.push(`model ${f.n}: "${v}" ${why}`); } }
    const scan = (where, t) => { for (const h of codeEnumHits(t, keys, re, up)) bad.push(`${where} ${h}`); };
    for (const r of ROUTES) { await go(r.replace(/^#/, ''), 200); const C = await p.evaluate(() => { try { const x = codeFor(pathOf().split('/').filter(Boolean).map(decodeURIComponent)); return x && [x.cmd || '', String(x.mcp || ''), ...(x.files || []).map((f) => f.text || '')].join('\n'); } catch (e) { return null; } }); if (C) scan(r, C); }
    for (const g of await p.evaluate(() => Object.keys(CF_DEF))) { if (await at(g, 1, { name: 'x1' })) continue; scan(`create ${g}`, await p.evaluate(() => cfYaml(CFd()))); }
    const u = [...new Set(bad)];
    return [!u.length, u.length ? `${u.slice(0, +(process.env.ES_ALL || 8)).join('; ')}${u.length > +(process.env.ES_ALL || 8) ? ` and ${u.length - 8} more` : ''} — ${c.why}` : `${keys.size} enum fields; field models and the Code of ${ROUTES.length} routes and every create flow hold identifiers only`]; },

  // route '*' = every route the VQA crawl knows (rendered body text) plus the mockup source with data: URIs removed, so states no route reaches count too.
  // case_sensitive: true matches the word exactly with word edges ("IDP" fails, "IdP" and "cognito-idp" pass); otherwise a case-insensitive substring.
  async vocab(k, c) {
    const hit = (t) => c.forbids.filter((w) => (c.case_sensitive ? new RegExp(`(?<![A-Za-z0-9])${w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![A-Za-z0-9])`).test(t) : t.toLowerCase().includes(w.toLowerCase())));
    if (c.route !== '*') { await go(c.route); const t = await p.evaluate((s) => [...document.querySelectorAll(s)].map((e) => e.innerText).join('\n'), c.selector || '#app'); const h = hit(t); return [!h.length, h.length ? `${c.route} says "${h.join('", "')}" — ${c.why}` : 'ok']; }
    const bad = []; const src = ENV.srcText().replace(/data:[^)"'\s]+/g, ''); const hs = hit(src); if (hs.length) bad.push(`source: "${hs.join('", "')}"`);
    for (const r of ROUTES) { await go(r.replace(/^#/, ''), 250); const h = hit(await p.evaluate((s) => [...document.querySelectorAll(s)].map((e) => e.innerText).join('\n'), c.selector || 'body')); if (h.length) bad.push(`${r}: "${h.join('", "')}"`); }
    return [!bad.length, bad.length ? `${bad.slice(0, 5).join('; ')}${bad.length > 5 ? ` and ${bad.length - 5} more` : ''} — ${c.why}` : `${ROUTES.length} routes and the source say none of ${c.forbids.join(', ')}`]; },
};

const jobs = [];
for (const [kind, spec] of Object.entries(MODEL.kinds)) { if (ONLY && !ONLY.includes(kind)) continue; for (const c of spec.checks || []) jobs.push([kind, c]); }
for (const c of MODEL.global_checks || []) if (!ONLY || ONLY.includes(c.type)) jobs.push(['vocabulary', c]); // DM_ONLY=enum-shape runs one global check
if (!jobs.length) { console.error(`domain-model-test: 0 checks selected${ONLY ? " (ONLY=" + ONLY.join(",") + ")" : ""}; refusing to report PASS`); process.exit(1); }
for (const [kind, c] of jobs) {
  const name = c.type + (c.goal ? `(${c.goal}${c.step ? ' step ' + c.step : ''}${c.relation ? ' ' + c.relation : ''})` : c.route ? `(${c.route})` : c.item ? `(${c.item})` : '');
  if (!CHECK[c.type]) { out(false, kind, name, 'no implementation for this check type'); continue; }
  try { const [ok, detail] = await CHECK[c.type](kind, c); out(ok, kind, name, detail); } catch (e) { out(false, kind, name, 'error: ' + e.message.split('\n')[0]); }
}
await b.close();
const fails = res.filter((r) => !r.ok).length;
console.log(`domain-model-test against ${FILE}\n` + res.map((r) => r.line).join('\n'));
if (pageErrs.length) console.log('page errors: ' + [...new Set(pageErrs)].slice(0, 5).join(' | '));
console.log(`\n${res.length - fails} passed, ${fails} failed, ${res.length} checks, ${((Date.now() - t0) / 1000).toFixed(1)} s`);
process.exit(fails ? 1 : 0);
