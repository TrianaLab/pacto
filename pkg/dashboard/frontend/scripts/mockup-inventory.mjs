// Mechanical inventory of the approved mockup (#600, phase M2): every top-level function of its three scripts, what it
// is, which phase ports it and where the port lives. Builders (functions that return markup) become one Svelte
// component each; logic becomes a module; seeded data is replaced by the data layer's stores (M3); mockup-only
// material retires. A row is "ported" when its target file exists.
//
//   node scripts/mockup-inventory.mjs <path/to/452-post-C-dashboard.approved-2026-11-27.html>
//
// (the approved mockup lives under docs/superpowers/mockups/ in the maintainer's checkout and is not committed)
//
// writes src/app/inventory.json; src/app/inventory.test.ts checks it against the tree.
import { readFileSync, writeFileSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as acorn from 'acorn';

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..');
const SRC = process.argv[2] ?? process.env.MOCKUP;
if (!SRC) throw new Error('usage: node scripts/mockup-inventory.mjs <approved mockup html>');
const lines = readFileSync(SRC, 'utf8').split('\n');

// The three application scripts: [first line, last line] of their bodies (1-based, inside <script>…</script>).
const scripts = [];
for (let i = 0, open = -1; i < lines.length; i++) {
  if (lines[i] === '<script>') open = i + 2;
  else if (lines[i] === '</script>' && open > 0) { scripts.push([open, i]); open = -1; }
}
if (scripts.length !== 3) throw new Error(`expected 3 application scripts, found ${scripts.length}`);

// Section banner (a substring of its title) -> phase and area. The first banner at or above a declaration owns it.
const SECTIONS = [
  ['Vocabulary', 'M2', 'kit'], ['Data: deterministic fleet', 'M3', 'data'], ['Layout: O(n)', 'M4', 'map'], ['State', 'M4', 'map'],
  ['Headline', 'M4', 'map'], ['View math', 'M4', 'map'], ['Rendering', 'M4', 'map'], ['HUD:', 'M4', 'map'], ['Attention rail', 'M4', 'map'],
  ['Modes: only problems', 'M4', 'map'], ['Hit testing', 'M4', 'map'], ['Interaction', 'M4', 'map'], ['Focus mode', 'M4', 'map'],
  ['Selection panel', 'M4', 'map'], ['Hooks for the screenshot', 'retired', 'mockup'], ['Mockup app: router', 'M2', 'kit'],
  ['Linked selection', 'M2', 'kit'], ['Figure kit', 'M2', 'kit'], ['Overview: two headline', 'M4', 'home'], ['Services: aggregate', 'M4', 'home'],
  ['Service page: neighbourhood', 'M5', 'entity'], ['Owners: treemap', 'M5', 'entity'], ['Domains: a dependency', 'M5', 'entity'],
  ['Offerings: a catalog', 'M7', 'offerings'], ['Change analysis', 'M6', 'changes'], ['Delivery: Stage flows', 'M8', 'delivery'],
  ['Metrics', 'M9', 'ops'], ['Data sources: coverage', 'M9', 'ops'], ['What changed (mockup notes)', 'retired', 'mockup'],
  ['Focus diagram', 'M2', 'kit'], ['Drill: one zoomable', 'M4', 'home'], ['Detail pages', 'M5', 'entity'], ['Contract and revision detail', 'M5', 'entity'],
  ['Search palette', 'M4', 'home'], ['Owner page', 'M5', 'entity'], ['Version history', 'M6', 'changes'], ['Contract model bound', 'M5', 'entity'],
  ['Contract page', 'M5', 'entity'], ['Targets (TargetRecord)', 'M5', 'entity'], ['Service page: summary', 'M5', 'entity'],
  ['Run records', 'M9', 'ops'], ['Stage page', 'M8', 'delivery'], ['Data source detail', 'M9', 'ops'], ['Repositories: CI', 'M10', 'arrives'],
  ['One truth per entity', 'M2', 'kit'], ['Scope: Me', 'M2', 'kit'], ['Glossary', 'M2', 'kit'], ['Calm live updates', 'M3', 'live'],
  ['Acting safely', 'M2', 'kit'], ['Command palette (Ctrl', 'M4', 'home'], ['My work: what is broken', 'M4', 'home'], ['Owners: a searchable', 'M4', 'home'],
  ['Create infrastructure', 'M7', 'offerings'], ['The "checks" story', 'M4', 'home'], ['Fleet map: a visible', 'M4', 'home'],
  ['My work, three variants', 'retired', 'mockup'], ['My work, variant d (default): the fleet map itself', 'M4', 'home'], ['Agent prompts', 'M2', 'kit'],
  ['My work, variant d (default): the fleet map scoped', 'M4', 'home'], ['Payoffs, wins', 'M4', 'home'], ['The platform builder', 'M10', 'arrives'],
  ['First run', 'M10', 'arrives'], ['Overview leads with', 'M4', 'home'], ['OCIOps', 'M10', 'arrives'], ['Build from scratch', 'M10', 'arrives'],
  ['Parameter values', 'M10', 'arrives'], ['A producer hosted', 'M10', 'arrives'], ['Agents: one consistent', 'M2', 'kit'], ['Wrap as an offering', 'M10', 'arrives'],
  ['Settings: every', 'M10', 'arrives'], ['Code view: every', 'M2', 'kit'], ['Delivery, redesigned', 'M8', 'delivery'], ['Delivery as a live map', 'M8', 'delivery'],
  ['Starter catalog, complete', 'M10', 'arrives'], ['Touched by Pacto', 'M9', 'ops'], ['Expose the UI', 'M10', 'arrives'], ['Overview absorbs', 'M4', 'home'],
  ['Build: the platform map', 'M10', 'arrives'], ['Code in every builder', 'M10', 'arrives'], ['Command palette, redesigned', 'M4', 'home'],
  ['Pacto observes itself', 'M9', 'ops'], ['Data sources and clusters: one Connect', 'M9', 'ops'], ['State that survives', 'M2', 'kit'],
  ['One page header', 'M2', 'kit'], ['Vulnerabilities', 'M10', 'arrives'], ['Router:', 'M3', 'router'], ['Golden paths', 'M7', 'offerings'],
  ['Federation', 'M10', 'arrives'], ['Data sources: one page', 'M9', 'ops'], ['Several instances', 'M9', 'ops'], ['Cost, read from OpenCost', 'M10', 'arrives'],
  ['One listbox', 'M2', 'kit'], ['Starter `model`', 'M10', 'arrives'], ['Governed day-2', 'M5', 'entity'], ['Producer-first', 'M10', 'arrives'],
  ['Schema-aware authoring', 'M10', 'arrives'], ['Producers Pacto installs', 'M10', 'arrives'], ['Create ▾', 'M10', 'arrives'], ['Create flow', 'M10', 'arrives'],
  ['Gates: every gate', 'M8', 'delivery'], ['One range selector', 'M2', 'kit'], ['Audit log', 'M9', 'ops'],
];
// Mockup-only material the port drops (Architecture 8): seed controls, explorations, simulated live events.
const RETIRED = new Set(['LIVE_EVENTS', 'asOfText', 'viewAboutMockup', 'mockBar']);
// Seed fingerprints: a body that fabricates facts (the seeded fleet, its random source, id arithmetic, simulated storage).
const SEED = /\bS\.base\b|\brng\(|\.id %|\bgenerate\(|\bLIVE_EVENTS\b|\bF\(\)|\bmulberry/;
// Markup: a string or template literal that opens a tag.
const MARKUP = /[`'"][^`'"\n]*<[a-z][a-z0-9-]*[\s>/]/;
// Pure seed accessors the builders read: the data seam the stores (M3) replace.
const DATA_SECTION = new Set(['data']);
// Where the section rule is wrong for one name: already ported by M1, owned by another phase, or seeded data.
const M1 = { ap: 'AgentPrompt.svelte', apPreview: 'PromptDialog.svelte', openAgents: 'AgentsDialog.svelte', openConnect: 'ConnectDialog.svelte',
  openCode: 'CodeDialog.svelte', openDialog: 'Dialog.svelte', closeDialog: 'ui.svelte.ts', ph: 'PageHeader.svelte', pageHeader: 'PageHeader.svelte',
  yhl: 'yaml.ts', openSearch: 'Palette.svelte', closeSearch: 'ui.svelte.ts', palMark: 'Palette.svelte', palIc: 'Palette.svelte', showHelp: 'ShortcutsDialog.svelte',
  toast: 'ui.svelte.ts', setTheme: 'Frame.svelte', setNavC: 'Frame.svelte', refreshCounts: 'Frame.svelte' };
// Helpers the port folds into one component (the mockup's DOM handlers for that component).
for (const n of ['lbxSum', 'lbxBox', 'lbxPlace', 'lbxVis', 'lbxOpen', 'lbxFilter', 'lbxActive', 'lbxPicked', 'lbxApply', 'lbxToggle', 'lbxRefocus']) M1[n] = 'kit/Lbx.svelte';
M1.rselMount = 'kit/Rsel.svelte';
for (const n of ['fitTxt', 'fitW', 'wrap2', 'wrapAt']) M1[n] = 'kit/focus.ts';
for (const n of ['svcLink', 'routeEntity', 'curSel', 'isRel', 'applySel', 'applyPins']) M1[n] = 'kit/selection.ts';
M1.drawFocus = 'kit/Focus.svelte'; M1.tsp = 'kit/Focus.svelte';
// Agent prompts: apText and the spec builders that feed AgentPrompt (some read like builders: a placeholder such as <service> is no tag)
for (const n of ['apComp', 'apCodes', 'connJSON', 'apText', 'apCopy', 'apTeam', 'probSpec', 'readinessSpec', 'decSpec', 'actSpec', 'fixAllSpec', 'pageSpec', 'btnSpec', 'emptySpec', 'ownerPolicySpec', 'envSpec', 'stageSpec', 'writeSpec', 'agtFor']) M1[n] = 'kit/prompts.ts';
// the page post-processors run by installPost, and decorateAP mounts AgentPrompt beside an unwired action
for (const n of ['titleTruncated', 'enhanceSelects', 'enhanceDatalists', 'markScrollers', 'markProblems', 'problemFor', 'decorateAP']) M1[n] = 'kit/post.ts';
for (const n of ['showParam', 'inScope', 'scopeLabel']) M1[n] = 'kit/scope.ts';
M1.actionSpec = 'kit/acting.ts'; M1.toastAct = 'kit/ToastAct.svelte';
// What Svelte itself replaces: the port has no hand-written escaper, query helper, attribute-string builder or morph.
const REPLACED = {
  $: 'Svelte binds elements (bind:this)', esc2: "Svelte's templating escapes every value", ent: 'a data-ent attribute written in the markup',
  ST_NORM: 'Svelte keeps a mounted page across a query change', focusKey: 'Svelte keeps a mounted page across a query change',
  focusKey2: 'Svelte keeps a mounted page across a query change', findByKey: 'Svelte keeps a mounted page across a query change',
  snapState: 'Svelte keeps a mounted page across a query change', restoreState: 'Svelte keeps a mounted page across a query change',
  saveDone: 'the write goes to the server (actions.confirm in kit/acting.ts); no client-side record of what is done',
  anchorTake: 'native CSS scroll anchoring', anchorKeep: 'native CSS scroll anchoring',
  selHref: 'detailHref (the primary click opens the detail page)',
  renderFoci: 'each Focus draws itself when mounted and when its width changes',
  audQ: 'auditQuery in data/api/ops.ts (the server filters)', audIn: 'the server filters the Audit log (get-audit)', audFilter: 'the server filters the Audit log (get-audit)',
  audDayOf: 'the server counts events per day (get-audit buckets)', audRangeTxt: 'rangeTxt in ViewAudit.svelte', audStart: 'AudStrip.svelte reads the first bucket day',
  audRsel: 'AudStrip.svelte mounts the kit range selector', audParse: 'auditQuery in data/api/ops.ts', mix32: 'real digests from the registry (no seeded hashes)', hex64: 'real digests from the registry (no seeded hashes)',
  audNeighbours: 'AudCard.svelte (the chain zoom\'s earlier and later revisions)', audZoomRefs: 'AudCard.svelte (the referrers of a zoomed event)', audChainOne: 'AudChain.svelte (one snippet per object)',
  audSig: 'audSigOf in views/ops/ops.ts',
  runsOf: 'the server lists the run records behind a figure (get-stats-records, readRuns in data/api/ops.ts)',
  mKey: 'keyed {#each} blocks', mSame: 'keyed {#each} blocks', mAttrs: 'keyed {#each} blocks', mKids: 'keyed {#each} blocks', morph: 'keyed {#each} blocks: a live update patches in place',
};
// The Code view's declarations come from the server (fleet-revision-document, 510-S10 block get), never built in the client.
M1.codeDownload = 'CodeDialog.svelte'; M1.codeButton = 'PageHeader.svelte';
for (const n of ['codeFor', 'breakText', 'problemsOf', 'myTeams', 'meTeams', 'pctoCR', 'stageCR', 'ownerPolicy', 'offeringDecl', 'claimDecl', 'ladderDecl', 'adoptDecl', 'chartValues', 'stateOf']) M1[n] = null;
// The data layer and router (M3): the poll's liveTick, the update bar, the page for the address. The live regions re-read
// through the page's own load and Svelte patches them in place; the Code of a route comes with the Code view (M5).
const M3 = { liveTick: 'data/live.svelte.ts', touching: 'data/live.svelte.ts', updBar: 'UpdBar.svelte', renderView: 'RenderView.svelte',
  route: 'router.ts', viewKey: 'router.ts', pageKey: 'router.ts' };
REPLACED.applyRegion = 'the page re-reads through its area load on a live tick and Svelte patches it in place (RenderView.svelte)';
// The changes area (M6): the server answers what the mockup computed in the client.
Object.assign(REPLACED, { chgItem: 'the option markup inside ViewCheckChange.svelte', chgGo: 'go() in ViewCheckChange.svelte', CHG_RECENT: 'readRecent in lib/changeCheck.ts', svcRevisions: 'revisionsOf in data/api/changes.ts (fleet-entities revisions)', fetchWindow: 'loadHistory in data/api/changes.ts (the fleet-history window)' });
const OVERRIDE = {
  liveTick: { phase: 'M3', area: 'live' }, viewGlossary: { phase: 'M10', area: 'arrives' },
  viewKey: { phase: 'M3', area: 'router' }, pageKey: { phase: 'M3', area: 'router' }, routeCode: { phase: 'M5', area: 'entity' }, route: { phase: 'M3', area: 'router' }, renderView: { phase: 'M3', area: 'router' },
  stagesOf: { kind: 'data' }, breakingOf: { kind: 'data' },
};

const banners = [];
lines.forEach((l, i) => { const m = l.match(/^\/\* ─{9,} (.+?)(?: ─+|$)/); if (m && i + 1 >= scripts[0][0]) banners.push([i + 1, m[1]]); });
const sectionOf = (line) => { let b = null; for (const x of banners) if (x[0] <= line) b = x; return b; };
const phaseOf = (title) => {
  if (!title) return ['M2', 'kit'];
  const hit = SECTIONS.filter(([k]) => title.startsWith(k) || title.includes(k)).sort((a, b) => b[0].length - a[0].length)[0];
  if (!hit) throw new Error(`no phase for section "${title}"`);
  return [hit[1], hit[2]];
};

const pascal = (n) => n.replace(/^[$_]+/, '').replace(/(^|[_$-])(\w)/g, (_, __, c) => c.toUpperCase()).replace(/^\w/, (c) => c.toUpperCase());
const dirOf = (area) => (area === 'kit' ? 'kit' : area === 'map' ? 'map' : `views/${area}`);

const rows = [];
const seen = new Map();
for (const [s, e] of scripts) {
  const code = lines.slice(s - 1, e).join('\n');
  const ast = acorn.parse(code, { ecmaVersion: 'latest', sourceType: 'script', locations: true, allowReturnOutsideFunction: true });
  // every identifier of the script, to tell a declaration nothing reads (unused) from one the pages call
  const ids = [];
  (function walk(n) {
    if (!n || typeof n.type !== 'string') return;
    if (n.type === 'Identifier') ids.push([n.name, n.start]);
    for (const k in n) { const v = n[k]; if (Array.isArray(v)) v.forEach(walk); else if (v && typeof v === 'object' && k !== 'loc') walk(v); }
  })(ast);
  const add = (name, node, fnNode) => {
    const line = node.loc.start.line + s - 1;
    const body = code.slice(fnNode.start, fnNode.end);
    const sec = sectionOf(line);
    const o = OVERRIDE[name] ?? {};
    const [phase0, area] = o.phase ? [o.phase, o.area] : phaseOf(sec?.[1]);
    let kind = o.kind ?? (MARKUP.test(body) ? 'builder' : SEED.test(body) || DATA_SECTION.has(area) ? 'data' : 'logic');
    let phase = phase0;
    const uses = ids.filter(([n, at]) => n === name && (at < node.start || at >= node.end)).length;
    if (!uses && kind !== 'data') { kind = 'unused'; phase = 'retired'; }
    if (M1[name] === null) { kind = 'data'; }
    if (REPLACED[name]) { kind = 'replaced'; phase = 'retired'; }
    if (RETIRED.has(name) || phase0 === 'retired') { kind = 'retired'; phase = 'retired'; }
    if (kind === 'data') phase = 'M3';
    const target = kind === 'replaced' ? null : M3[name] ? `src/app/${M3[name]}` : M1[name] ? `src/app/${M1[name]}` : kind === 'builder' ? `src/app/${dirOf(area)}/${pascal(name)}.svelte`
      : kind === 'logic' ? `src/app/${dirOf(area)}/${area === 'kit' ? 'kit' : area}.ts`
      : kind === 'data' ? 'src/app/data (store fed by the SDK)' : null;
    if (M1[name]) phase = M1[name].startsWith('kit/') ? 'M2' : 'M1';
    if (kind === 'data') phase = 'M3';
    const row = { name, line, section: sec?.[1] ?? 'Vocabulary', kind, phase, area, target, seed: SEED.test(body), uses, ...(REPLACED[name] ? { by: REPLACED[name] } : {}) };
    // a name declared again later wins (classic-script semantics); the earlier one is dead code
    if (seen.has(name)) { const prev = seen.get(name); prev.kind = 'dead'; prev.phase = 'retired'; prev.target = null; prev.dead = `redeclared at line ${line}`; }
    seen.set(name, row);
    rows.push(row);
  };
  for (const n of ast.body) {
    if (n.type === 'FunctionDeclaration') add(n.id.name, n, n);
    else if (n.type === 'VariableDeclaration') for (const d of n.declarations) {
      if (d.id.type === 'Identifier' && d.init && /^(ArrowFunctionExpression|FunctionExpression)$/.test(d.init.type)) add(d.id.name, d, d.init);
    }
  }
}

// A builder is ported when its component exists; a logic function when its module names it.
for (const r of rows) {
  if (!r.target || r.kind === 'data') { r.status = r.kind === 'data' ? 'store' : r.kind; continue; }
  const f = join(ROOT, r.target);
  r.status = existsSync(f) && (r.target.endsWith('.svelte') || new RegExp(`\\b${r.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\b`).test(readFileSync(f, 'utf8'))) ? 'ported' : 'pending';
}
writeFileSync(join(ROOT, 'src/app/inventory.json'), JSON.stringify(rows, null, 1) + '\n');
const count = (k) => rows.filter((r) => r.kind === k).length;
console.log(`${rows.length} declarations: ${count('builder')} builders, ${count('logic')} logic, ${count('data')} data, ${count('retired')} retired, ${count('dead')} dead, ${count('unused')} unused, ${count('replaced')} replaced; ${rows.filter((r) => r.status === 'ported').length} ported`);
