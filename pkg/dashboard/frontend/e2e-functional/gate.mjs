// The M12b coverage gate (#600). Fails when:
//   - a source item (parity route or action, inventory section, UI OpenAPI operation, CLI command, MCP tool, #452 story,
//     docs job) maps to no use case in use-cases.yaml;
//   - a use case names an item its source does not have (a stale or misspelled reference);
//   - a use case has no "[<id>] happy" or no "[<id>] edge" journey test (playwright test --list), or a test names an
//     unknown use case;
//   - a parity route is missing from the crawler's route list (crawl.mjs crawls every parity route, both widths).
//   - a known() check or a known-defects.yaml entry names an id with no DEFECTS.md row, or a row is checked by nothing;
//   - when a crawl has run (.out/crawl-real-*.json), asym.mjs finds a baseline/page asymmetry no spec and no row covers.
// Usage (from pkg/dashboard/frontend): node e2e-functional/gate.mjs   (PLANS=<dir> re-derives the pinned story list)
import fs from 'fs';
import path from 'path';
import { execFileSync } from 'child_process';
import { fileURLToPath } from 'url';
import * as yaml from 'js-yaml';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const FE = path.join(HERE, '..');
const ROOT = path.join(FE, '..', '..', '..');
const rd = (p) => fs.readFileSync(p, 'utf8');
const CAT = yaml.load(rd(path.join(HERE, 'use-cases.yaml')));
const UCS = CAT.usecases;
const bad = [];

// ---- the sources ----
const MAP = yaml.load(rd(path.join(HERE, 'route-map.yaml')));
const routes = MAP.routes.map((r) => r.id);
const actions = [...new Set(MAP.routes.flatMap((r) => r.actions || []))];
const sections = yaml.load(rd(path.join(HERE, 'sections.yaml'))).sections;
const OAS = JSON.parse(rd(path.join(FE, 'src', 'lib', 'generated', 'openapi.json')));
const srcText = fs.readdirSync(path.join(FE, 'src'), { recursive: true }).filter((f) => /\.(ts|js|svelte)$/.test(f) && !/\.test\.|generated|testkit|fixture/.test(f)).map((f) => rd(path.join(FE, 'src', f))).join('\n').replace(/hrefFor\(['"`][^'"`]*['"`]/g, 'hrefFor('); // an app route built by the router's href builder (hrefFor('/metrics')) is no backend operation
const ops = Object.entries(OAS.paths).flatMap(([p, o]) => Object.values(o).map((v) => ({ id: v.operationId, p }))).filter((o) => srcText.includes(`'${o.p}'`) || srcText.includes(`"${o.p}"`)).map((o) => o.id);
const cliDoc = rd(path.join(ROOT, 'docs', 'cli-reference.md'));
const cli = [...new Set([...cliDoc.matchAll(/^#+ `(pacto [a-z -]+)`/gm)].map((m) => m[1].trim()))];
// a tool the removed-tools table of mcp-reference.md marks Removed is no source item: no server lists it; a deprecated
// alias is none either (R8-33): no goal names it, its new name carries the use case
const mcpRemoved = new Set([...rd(path.join(ROOT, 'docs', 'mcp-reference.md')).matchAll(/^\| `(pacto_[a-z_]*[a-z])` \|.*\| (Removed|Deprecated alias)\b/gm)].map((m) => m[1]));
// an argument the reference names in backticks (pacto_export's pacto_namespace) is no tool
const mcpArguments = new Set(['pacto_namespace']);
// the MCP pages, before and after the docs cut (#494): the reference holds every tool and is required; a page the cut removed is skipped
const mcp = [...new Set(['mcp-reference.md', 'mcp-integration.md', 'mcp-delivery-tools.md', 'fleet-tools.md'].filter((f) => f === 'mcp-reference.md' || fs.existsSync(path.join(ROOT, 'docs', f))).flatMap((f) => [...rd(path.join(ROOT, 'docs', f)).matchAll(/`(pacto_[a-z_]*[a-z])`/g)].map((m) => m[1])))].filter((t) => !mcpRemoved.has(t) && !mcpArguments.has(t));
const stories = CAT.sources.stories.map(String);
const docs = CAT.sources.docs;
// the plans folder is gitignored: when present, the pinned story list must still be the folder's
const PLANS = process.env.PLANS || path.join(ROOT, '..', 'pacto', 'docs', 'superpowers', 'plans');
if (fs.existsSync(PLANS)) {
  const found = new Set();
  for (const f of fs.readdirSync(PLANS)) { const a = f.match(/adoption-(?:w\d+-)?(5[01]\d-S\d+[a-z]?)-/); if (a) found.add(a[1]); const i = f.match(/-(4[5-7]\d)(?:-assessment)?\.md$/); if (i && +i[1] >= 457 && +i[1] <= 473) found.add(i[1]); const m = f.match(/-(493-s\d)\.md$/); if (m) found.add(m[1]); if (/-597\.md$/.test(f)) found.add('597'); }
  for (const s of found) if (!stories.includes(s)) bad.push(`story ${s} is in ${path.relative(ROOT, PLANS)} but not in use-cases.yaml sources.stories`);
}

// ---- each source item maps to a use case, and each reference resolves ----
const pre = (a) => a.replace(/…$/, '').trim();
const has = { routes, ops, cli, mcp, stories, docs };
const total = {}; const covered = {};
const check = (name, items, covers) => { total[name] = items.length; covered[name] = 0; for (const it of items) { if (UCS.some((u) => covers(u, it))) covered[name]++; else bad.push(`${name}: "${it}" maps to no use case`); } };
check('routes', routes, (u, it) => (u.routes || []).includes(it));
check('actions', actions, (u, it) => (u.actions || []).some((a) => pre(it).startsWith(pre(a))));
check('sections', sections, (u, it) => (u.sections || []).some((s) => it.startsWith(s)));
check('ops', ops, (u, it) => (u.ops || []).includes(it));
check('cli', cli, (u, it) => (u.cli || []).includes(it));
check('mcp', mcp, (u, it) => (u.mcp || []).includes(it));
check('stories', stories, (u, it) => (u.stories || []).map(String).includes(it));
check('docs', docs, (u, it) => (u.docs || []).includes(it));
const ids = new Set();
for (const u of UCS) {
  if (ids.has(u.id)) bad.push(`use case ${u.id} is declared twice`); ids.add(u.id);
  if (!/^(write|read|parity)$/.test(u.kind)) bad.push(`${u.id}: kind must be write, read or parity`);
  for (const [k, list] of Object.entries(has)) for (const it of u[k] || []) if (!list.includes(String(it))) bad.push(`${u.id}: ${k} "${it}" is not in its source`);
  for (const s of u.sections || []) if (!sections.some((x) => x.startsWith(s))) bad.push(`${u.id}: section "${s}" matches no inventory section`);
  for (const a of u.actions || []) if (!actions.some((x) => pre(x).startsWith(pre(a)))) bad.push(`${u.id}: action "${a}" matches no parity action`);
}

// ---- every use case has a happy and an edge journey ----
let list = '';
try { list = execFileSync('npx', ['playwright', 'test', '--list', '-c', 'playwright.functional.config.ts'], { cwd: FE, encoding: 'utf8', env: { ...process.env, PW_FUNCTIONAL_LIST: '1' }, maxBuffer: 64 << 20 }); } catch (e) { bad.push(`playwright --list failed: ${(e.stderr || e.message).toString().slice(0, 300)}`); }
const tests = [...list.matchAll(/\[(UC-[A-Z0-9-]+)\] (happy|edge)\b/g)];
const spec = {}; for (const [, id, t] of tests) { (spec[id] ||= new Set()).add(t); if (!ids.has(id)) bad.push(`a journey names unknown use case ${id}`); }
let full = 0;
for (const u of UCS) { const s = spec[u.id] || new Set(); if (s.has('happy') && s.has('edge')) full++; else bad.push(`${u.id}: missing ${['happy', 'edge'].filter((t) => !s.has(t)).join(' and ')} journey`); }

// ---- the crawler covers every parity route and every extra route, each owned by a use case ----
const crawlSrc = rd(path.join(HERE, 'crawl.mjs'));
if (!/MAP\.routes\.filter\(\(r\) => !ONLY/.test(crawlSrc)) bad.push('crawl.mjs no longer crawls every route-map.yaml route');
if (!/MAP\.routes\.push\(\.\.\.yaml\.load\(fs\.readFileSync\(path\.join\(HERE, 'extra-routes\.yaml'\)/.test(crawlSrc)) bad.push('crawl.mjs no longer crawls extra-routes.yaml');
const EXTRA = yaml.load(rd(path.join(HERE, 'extra-routes.yaml'))).routes;
for (const r of EXTRA) { if (routes.includes(r.id) || EXTRA.filter((x) => x.id === r.id).length > 1) bad.push(`extra route ${r.id} is declared twice`); if (!ids.has(r.uc)) bad.push(`extra route ${r.id} names ${r.uc}, which is not a use case`); if (!r.dashboard) bad.push(`extra route ${r.id} needs a dashboard hash`); }

// ---- every expected failure points at one DEFECTS.md row, and every row is still checked ----
const DEFROWS = new Set([...rd(path.join(HERE, 'DEFECTS.md')).matchAll(/^\| (D-[\d.]+) \|/gm)].map((m) => m[1]));
const jdir = path.join(HERE, 'journeys');
const knownIds = fs.readdirSync(jdir).filter((f) => f.endsWith('.ts')).flatMap((f) => [...rd(path.join(jdir, f)).matchAll(/(?:known\(|'text:[^']*': )'(D-[\d.]+)'/g)].map((m) => m[1]));
const KD = yaml.load(rd(path.join(HERE, 'known-defects.yaml'))) || {};
const kdIds = [...(KD.crawler || []), ...(KD.asymmetry || []), ...(KD.console || []), ...(KD.lint || [])].map((k) => k.defect).filter(Boolean);
for (const id of new Set([...knownIds, ...kdIds])) if (!DEFROWS.has(id)) bad.push(`expected failure ${id} has no DEFECTS.md row`);
for (const k of [...(KD.crawler || []), ...(KD.asymmetry || [])]) if (k.spec && !ids.has(k.spec)) bad.push(`known-defects.yaml names ${k.spec}, which is not a use case`); else if (!k.spec && !k.defect) bad.push(`known-defects.yaml entry ${k.match} names neither a defect nor a spec`);
// ---- laundering (blind audit 2026-12-03, suite change 9) ----
const jtext = Object.fromEntries(fs.readdirSync(jdir).filter((f) => f.endsWith('.ts')).map((f) => [f, rd(path.join(jdir, f))]));
// a spec: entry names the literal its use case's journeys assert; the literal must be in a test titled with that use case
const ucText = (uc) => Object.values(jtext).flatMap((t) => t.split(/\n(?=\s*(?:test|test\.describe)\()/)).filter((b) => b.includes(`[${uc}]`) || b.includes(`describe('${uc}'`)).join('\n');
for (const k of [...(KD.crawler || []), ...(KD.asymmetry || [])]) if (k.spec) { if (!k.asserts) bad.push(`known-defects.yaml spec: ${k.spec} entry ${k.match} names no asserts: literal`); else if (!ucText(k.spec).includes(k.asserts)) bad.push(`known-defects.yaml spec: ${k.spec} asserts '${k.asserts}', which no ${k.spec} journey contains`); }
// a defect regex ending in a bare "button:" or "link:" swallows every control of that kind (the D-91 pattern)
for (const k of [...(KD.crawler || []), ...(KD.asymmetry || [])]) if (k.defect && /(button|link|text|select):'?$/.test(k.match.replace(/\$$/, ''))) bad.push(`known-defects.yaml ${k.defect} matches every control of a kind (${k.match}): name the controls`);
// an entry for a blind-audit row names the finding it catches
for (const k of [...(KD.crawler || []), ...(KD.asymmetry || []), ...(KD.console || []), ...(KD.lint || [])]) if (k.defect && +k.defect.slice(2).split('.')[0] >= 105 && !/^[a-z]+-\d+( [a-z]+-\d+)*$/.test(k.finding || '')) bad.push(`known-defects.yaml ${k.defect} names no audit finding (finding: <area>-<n>)`);
for (const k of KD.lint || []) if (!k.defect || k.spec || /UC-/.test(k.match)) bad.push(`known-defects.yaml lint: ${k.match} must name a DEFECTS.md row and a hash path, never a use case`);
// every create goal a journey opens is one the product names (a goal=gp typo can never turn green)
const goals = new Set([...rd(path.join(FE, 'src', 'app', 'data', 'api', 'arrives.ts')).matchAll(/^\s+\['([a-z-]+)', '/gm)].map((m) => m[1]));
for (const [f, t] of Object.entries(jtext)) for (const m of t.matchAll(/goal=([a-z-]+)/g)) if (!goals.has(m[1]) && m[1] !== 'nope') bad.push(`${f} opens goal=${m[1]}, which src/app/data/api/arrives.ts does not name`);
const notes = fs.readdirSync(jdir).filter((f) => f.endsWith('.ts')).map((f) => rd(path.join(jdir, f))).join('\n') + rd(path.join(HERE, 'known-defects.yaml'));
for (const id of DEFROWS) if (!notes.includes(`'${id}'`) && !notes.includes(`'${id}: `) && !notes.includes(`defect: ${id},`) && !notes.includes(`defect: ${id} `)) bad.push(`DEFECTS.md row ${id} is checked by no known() and no known-defects.yaml entry`);
// every blind-audit finding a journey title names, "(home-16, ...)", is bracketed in a DEFECTS.md row or in its list of
// findings whose check passes: a finding the suite checks is never silently unaccounted for
const bracketed = new Set([...rd(path.join(HERE, 'DEFECTS.md')).matchAll(/\[([a-z]+-\d+(?:, [a-z]+-\d+)*)\]/g)].flatMap((m) => m[1].split(', ')));
for (const t of Object.values(jtext)) for (const m of t.matchAll(/\] (?:happy|edge): [^'\n]*?\(([a-z]+-\d+(?:, [a-z]+-\d+)*)\)'/g)) for (const f of m[1].split(', ')) if (!bracketed.has(f)) bad.push(`journey finding ${f} is in no DEFECTS.md row and not in its passing list`);
// the asymmetry report, when a crawl has run here (crawl.sh runs it after every crawl slice)
if (fs.existsSync(path.join(HERE, '.out')) && fs.readdirSync(path.join(HERE, '.out')).some((f) => /^crawl-real-/.test(f))) {
  try { execFileSync('node', [path.join(HERE, 'asym.mjs')], { encoding: 'utf8' }); } catch (e) { bad.push(`asym.mjs: ${(e.stdout || '').split('\n').filter((l) => /^FAIL|^asym:/.test(l)).slice(-6).join(' | ')}`); }
}

for (const b of bad) console.log('FAIL ' + b);
console.log(`expected failures: ${knownIds.length} known() checks over ${new Set(knownIds).size} DEFECTS.md rows; known-defects.yaml crawler ${(KD.crawler || []).length}, asymmetry ${(KD.asymmetry || []).length}`);
const pct = (a, b) => (b ? Math.round((100 * a) / b) : 100);
console.log(Object.keys(total).map((k) => `${k} ${covered[k]}/${total[k]}`).join(', '));
console.log(`use cases ${UCS.length} (write ${UCS.filter((u) => u.kind === 'write').length}, parity ${UCS.filter((u) => u.kind === 'parity').length}, read ${UCS.filter((u) => u.kind === 'read').length}); with happy+edge journeys ${full}/${UCS.length} (${pct(full, UCS.length)}%); journey tests ${tests.length}`);
console.log(`gate: ${bad.length ? 'FAILS ' + bad.length : 'ALL PASS'}`);
process.exit(bad.length ? 1 : 0);
