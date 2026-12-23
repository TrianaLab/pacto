// The facts layer (unified audit rounds 5 and 6, lane sources; RC03 RC02 RC06 RC10 RC12 RC13 RC23 RC33 RC34 RC38 RC46
// RC51 RC60 RC65 RC11 RC37 RC56). A domain fact (a count, a permission, a revision's state, a tally, a gate list, a metric,
// an event, an owner, a draft, a pending operation, a read's completeness) is computed once, in data/, behind one selector,
// from the one server read. This walks every source under src/app outside data/ and fails a file that:
//   raw      imports the raw client (data/api/*, lib/api.ts) or calls fetch itself, instead of a data/ selector;
//   perm     decides a permission itself (canChange, viewOnly, decide, access... from lib/session) instead of the one
//            permission selector (kit/acting.ts canAct, re-exported by data/facts.ts);
//   draft    keeps a draft in browser storage outside the one draft store (data/draftStore.ts);
//   tally    counts findings as failing (a "N findings fail" headline sums Can't tell into failing: complianceTally);
//   count    (R6-04, RC12) derives a count from API model rows itself: .filter(..).length, a summing .reduce, or a
//            .length/.size shown as a figure, in a file typed from data/api or lib/api models. A count comes from the
//            selector that also produces the rows it heads ({rows, total, unit, scope}, total computed server-side);
//   derive   (R6-03, RC06) infers one state from another: a ternary or a condition on a model's status, phase, state or
//            verdict word. A revision's per-environment state is read from data/status.ts, never inferred in a view;
//   await    (R6-08, RC60) renders a read's value with a raw {#await} in markup instead of the one read-state component
//            (kit/Waiting, kit/LoadError, kit/Empty through kit/resource.svelte.ts), so loading never claims a figure.
// ALLOW names every file that still offends, with its owner lane (the lane that owns its directory, laneOf) and why. A
// lane deletes its entries by moving the file onto the selectors; an entry that no longer offends fails too, so the list
// only shrinks. It must be empty at merge.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === '__snapshots__' || f === 'testdata' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const all = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const).filter(([f]) => !f.startsWith('data/'));

type Rule = 'raw' | 'perm' | 'draft' | 'tally' | 'count' | 'derive' | 'await';
const PERM = ['canChange', 'viewOnly', 'decide', 'access', 'changeBlocked', 'ownerOfKind', 'accessOf', 'typeAccess'];
// a type-only import is erased at build time, so it reads nothing: it never counts as reading the raw client
const imports = (s: string) => [...s.matchAll(/import\s+(type\s+)?\{([^}]*)\}\s+from\s+'([^']+)'/g)].map((m) => ({ typeOnly: !!m[1], names: m[2].split(',').map((x) => x.trim().replace(/^type\s+/, '').split(/\s+as\s+/)[0]), from: m[3] }));
// a file typed from the server's models (a value or a type from data/api, lib/api or the generated schema)
const typedFromModels = (s: string) => /from\s+'[^']*(data\/api\/|lib\/api(\.ts)?'|lib\/generated)/.test(s);
const uncommented = (s: string) => s.replace(/\/\/.*$/gm, '').replace(/<!--[\s\S]*?-->/g, '');
// the read-state components draw the states themselves
const STATE_PARTS = new Set(['kit/Waiting.svelte', 'kit/LoadError.svelte', 'kit/Empty.svelte', 'kit/Res.svelte', 'kit/Missing.svelte']);
export function offends(f: string, s: string): Rule[] {
  const out: Rule[] = [];
  const im = imports(s);
  const c = uncommented(s);
  if (im.some((i) => !i.typeOnly && /(^|\/)data\/api\/|(^|\/)api\/[A-Za-z]+\.ts$/.test(i.from) && !/\/kit\//.test(i.from) || /(^|\/)lib\/api(\.ts)?$/.test(i.from)) || /(^|[^.\w])fetch\(/.test(s.replace(/\/\/.*$/gm, ''))) out.push('raw');
  if (f !== 'kit/acting.ts' && im.some((i) => /lib\/session/.test(i.from) && i.names.some((n) => PERM.includes(n)))) out.push('perm');
  if (/(localStorage|sessionStorage)\.(get|set|remove)Item\([^)]*draft/i.test(s) || (/(localStorage|sessionStorage)\.setItem\(/.test(s) && /const \w+ = '[^']*draft[^']*';/i.test(s))) out.push('draft');
  if (/'finding'\)\}\s*fail/.test(s)) out.push('tally');
  // a .ts module may count rows (a layout, a word count) only as a figure it shows: there only a filtered row count counts
  const filtered = /(?<!split\([^)]*\))\.filter\([^;\n]*?\)\.length\b/.test(c);
  const shown = /\.reduce\(\s*\(\s*\w+\s*,\s*\w+\s*\)\s*=>\s*\w+\s*\+/.test(c) || /plural\(\s*[\w.?]+\.(length|size)\b/.test(c) || /\{\s*[\w.?]+\.(length|size)\s*\}/.test(c);
  if (typedFromModels(c) && (filtered || (f.endsWith('.svelte') && shown))) out.push('count');
  if (typedFromModels(c) && (/\.(status|phase|state|verdict)\s*===?\s*'[A-Za-z]+'\s*\?/.test(c) || /\.(phase|status)\s*===?\s*'[A-Z][a-z]+'\s*(\|\||&&)/.test(c))) out.push('derive');
  if (!STATE_PARTS.has(f) && /\{#await\s/.test(c)) out.push('await');
  return out;
}

// The lane that owns a file (unified audit round 7 split). sources: the facts lane (this file's owner, the delivery views,
// the read-state and permission kit parts, the boot); shell: the frame, palette, Home and entity pages; builder: the
// builder, canvas, drawings and map; flows: the wizards, Review and publish, offerings and requests; ax: audit, sources,
// metrics, changes and the agent surfaces. A lane adds new selectors only under data/<lane>/.
export type Lane = 'sources' | 'builder' | 'flows' | 'shell' | 'ax';
const SOURCES = new Set(['main.ts', 'hooks.ts', 'kit/acting.ts', 'kit/del.ts', 'kit/DelMenu.svelte', 'kit/WhoCan.svelte', 'kit/TodoRail.svelte', 'kit/kit.ts', 'kit/entities.ts', 'kit/resource.svelte.ts', 'kit/LoadError.svelte', 'kit/Empty.svelte', 'kit/Waiting.svelte', 'views/entity/OpsGroup.svelte', 'views/entity/ViewDataBox.svelte']);
const FLOWS_ARRIVES = /^views\/arrives\/(BuildPath|BuildGoldenPage|CfOther|CfStepper|CfView|ExceptionForm|VexForm|ViewRegistry|ViewRepo|ViewSettings|ViewVuln|AgentLine|index)\./;
const FLOWS_KIT = /^kit\/(ChangeFlow|Declare|FixFlow|SetupPanel|propose|declareFlow)\./;
const AX_KIT = /^kit\/(AudRow|AuditSection|ChainOne|LogView|Metrics|TimelineFilters)\./;
export function laneOf(f: string): Lane {
  if (SOURCES.has(f) || f.startsWith('views/delivery/')) return 'sources';
  if (/^views\/ops\/(ViewAddCluster|ViewConnect)\./.test(f) || f.startsWith('views/offerings/') || FLOWS_ARRIVES.test(f) || FLOWS_KIT.test(f)) return 'flows';
  if (f.startsWith('views/ops/') || f.startsWith('views/changes/') || AX_KIT.test(f)) return 'ax';
  if (f.startsWith('views/arrives/') || f.startsWith('iso/') || f.startsWith('map/') || f === 'kit/PendingDrafts.svelte') return 'builder';
  return 'shell';
}

// [owner lane, reason, rules].
type Entry = [lane: Lane, why: string, rules: Rule[]];
export const ALLOW: Record<string, Entry> = ALLOW_LIST();

describe('the facts layer: one selector per fact (lane sources, rounds 5 and 6)', () => {
  it('no view or component outside data/ re-derives a fact, unless it is on the allowlist', () => {
    const bad = all.flatMap(([f, s]) => { const r = offends(f, s).filter((x) => !(ALLOW[f]?.[2] ?? []).includes(x)); return r.length ? [`${f}: ${r.join(',')}`] : []; });
    expect(bad).toEqual([]);
  });
  it('every allowlist entry still offends (the list only shrinks)', () => {
    const src = new Map(all);
    const stale = Object.entries(ALLOW).flatMap(([f, [, , rules]]) => { const s = src.get(f); if (s === undefined) return [`${f}: gone`]; const now = offends(f, s); return rules.filter((r) => !now.includes(r)).map((r) => `${f}: ${r} no longer offends`); });
    expect(stale).toEqual([]);
  });
  it('every entry names the lane that owns its directory, and why', () => {
    for (const [f, [lane, why]] of Object.entries(ALLOW)) { expect(lane, f).toBe(laneOf(f)); expect(why.length, f).toBeGreaterThan(10); }
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(offends('views/x/A.svelte', "import { readX } from '../../data/api/entity.ts';")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { api } from '../../lib/api.ts';")).toContain('raw');
    expect(offends('views/x/a.ts', "import type { CfDraft } from '../../data/api/arrives.ts';")).not.toContain('raw');
    expect(offends('views/x/A.svelte', "const r = await fetch('/api/x');")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { canChange } from '../../lib/session.svelte.ts';")).toContain('perm');
    expect(offends('kit/acting.ts', "import { canChange } from '../lib/session.svelte.ts';")).not.toContain('perm');
    expect(offends('views/x/A.svelte', "localStorage.setItem('my-draft', v)")).toContain('draft');
    expect(offends('views/x/a.ts', "const KEY = 'pacto-canvas-draft';\nlocalStorage.setItem(KEY, v)")).toContain('draft');
    expect(offends('views/x/A.svelte', "{plural(n, 'finding')} fail")).toContain('tally');
    expect(offends('views/x/A.svelte', "import { complianceTally } from '../../data/verdict.ts';")).toEqual([]);
    // count: a figure derived from model rows outside data/
    const M = "import type { ServiceModel } from '../../data/api/entity.ts';\n";
    expect(offends('views/x/A.svelte', M + 'const n = m.services.filter((s) => s.bad).length;')).toContain('count');
    expect(offends('views/x/A.svelte', M + 'const n = m.rows.reduce((a, r) => a + r.n, 0);')).toContain('count');
    expect(offends('views/x/a.ts', M + 'const area = rows.reduce((a, r) => a + r.v, 0);'), 'a layout sum in a module').not.toContain('count');
    expect(offends('views/x/a.ts', M + "const short = s.split(' ').filter(Boolean).length < 9;"), 'a word count').not.toContain('count');
    expect(offends('views/x/a.ts', M + 'const n = rows.filter((r) => r.bad).length;')).toContain('count');
    expect(offends('views/x/A.svelte', M + "<p>{plural(m.services.length, 'service')}</p>")).toContain('count');
    expect(offends('views/x/A.svelte', M + '<b>{m.items.length}</b>')).toContain('count');
    expect(offends('views/x/A.svelte', 'const n = words.filter((w) => w).length;'), 'not typed from the models').not.toContain('count');
    expect(offends('views/x/A.svelte', M + "<b>{fig.total}</b> {plural(rows.total, 'service')}"), 'the selector total').not.toContain('count');
    // derive: a state inferred from a model's state word
    expect(offends('views/x/A.svelte', M + "const s = r.phase === 'Held' ? 'Approved' : 'Creating';")).toContain('derive');
    expect(offends('views/x/A.svelte', M + "if (op.status === 'Ready' && x) go();")).toContain('derive');
    expect(offends('views/x/A.svelte', M + 'const s = statusOf(r).said;')).not.toContain('derive');
    // await: a raw read in markup, outside the read-state components
    expect(offends('views/x/A.svelte', '{#await readX() then v}{v.n}{/await}')).toContain('await');
    expect(offends('kit/Waiting.svelte', '{#await p}{/await}')).not.toContain('await');
  });
  it('laneOf names the lane of each directory', () => {
    expect([laneOf('views/delivery/ViewStage.svelte'), laneOf('main.ts'), laneOf('views/entity/OpsGroup.svelte')]).toEqual(['sources', 'sources', 'sources']);
    expect([laneOf('views/home/ViewHome.svelte'), laneOf('views/entity/ViewService.svelte'), laneOf('Frame.svelte')]).toEqual(['shell', 'shell', 'shell']);
    expect([laneOf('views/ops/ViewAudit.svelte'), laneOf('views/changes/ViewChanges.svelte'), laneOf('kit/AuditSection.svelte')]).toEqual(['ax', 'ax', 'ax']);
    expect([laneOf('views/offerings/ViewOffering.svelte'), laneOf('views/arrives/BuildPath.svelte'), laneOf('views/ops/ViewAddCluster.svelte')]).toEqual(['flows', 'flows', 'flows']);
    expect([laneOf('views/arrives/ServiceBuilder.svelte'), laneOf('map/FleetMap.svelte'), laneOf('iso/scenes.ts')]).toEqual(['builder', 'builder', 'builder']);
  });
});

function ALLOW_LIST(): Record<string, Entry> {
  return {
    'AgentsDialog.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'Frame.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['raw', 'perm', 'await']],
    'hooks.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'iso/scenes.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/acting.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/AuditSection.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'kit/AudRow.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['raw', 'await']],
    'kit/ChainOne.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'kit/ChangeFlow.svelte': ['flows', 'decides a permission itself; reads canAct (data/facts.ts)', ['perm']],
    'kit/Declare.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/del.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'kit/DelMenu.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts)', ['raw', 'perm']],
    'kit/EntCause.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/entities.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/FixFlow.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/homeFigs.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/kit.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/LogView.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/Metrics.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/OwnerLine.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts)', ['raw', 'perm']],
    'kit/PendingDrafts.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'kit/propose.ts': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts)', ['raw', 'perm']],
    'kit/SetupPanel.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/TimelineFilters.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/TodoRail.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'kit/WhoCan.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts)', ['raw', 'perm']],
    'main.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/FleetMap.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'map/FleetTable.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/focus.svelte.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/QSuggest.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'PageHeader.svelte': ['shell', 'decides a permission itself; reads canAct (data/facts.ts); renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['perm', 'await']],
    'palette.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'RenderView.svelte': ['shell', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
    'Root.svelte': ['shell', 'renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['await']],
    'SignIn.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/AvailEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/BuildAdvanced.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/BuildCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['raw', 'count', 'await']],
    'views/arrives/BuildOfferPage.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/BuildPath.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/Bundled.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/CanonEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/canvas.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; keeps a draft outside data/draftStore.ts; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'draft', 'count']],
    'views/arrives/CfOther.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/CfStepper.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/CfView.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/ConnectionEnv.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/CreateMenu.svelte': ['builder', 'decides a permission itself; reads canAct (data/facts.ts)', ['perm']],
    'views/arrives/ExceptionForm.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/ImplEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/ImportCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/index.ts': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/MapReview.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/OpsCard.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/review.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; infers one state from another; reads data/status.ts', ['raw', 'derive']],
    'views/arrives/ServiceBuilder.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts; renders a raw {#await}; reads through kit/resource.svelte.ts and the read-state components', ['raw', 'perm', 'count', 'derive', 'await']],
    'views/arrives/ShareCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/VexForm.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/ViewBuild.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/ViewRegistry.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/arrives/ViewRepo.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/arrives/ViewSettings.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/arrives/ViewVuln.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/changes/AggDiff.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/changes/area.ts': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/changes.ts': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/DrawStrip.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/changes/HistorySection.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/changes/PortLines.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/changes/Versions.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/changes/ViewChanges.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/changes/ViewCheckChange.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/ViewExtChanges.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/delivery.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvDecision.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/delivery/DlvHistoryView.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvNow.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/delivery/DlvPublished.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/delivery/EnvCreate.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvDots.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/EnvGrid.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/EnvPanel.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/delivery/GateDialog.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'perm', 'count', 'derive']],
    'views/delivery/GateRule.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LadderPanel.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'perm', 'count']],
    'views/delivery/LgMap.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/LgNode.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/LmMap.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/LmNode.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/LmSide.svelte': ['sources', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/delivery/ViewDelivery.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/ViewStage.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/data.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/DataStores.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/entity.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/EntityPage.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/offline.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/OpsGroup.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/OwnerEdit.svelte': ['shell', 'decides a permission itself; reads canAct (data/facts.ts)', ['perm']],
    'views/entity/SecSection.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/entity/SvcChangeLog.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/SvcLadder.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/TeamCard.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/ViewCluster.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/entity/ViewContract.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/entity/ViewDataBox.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'perm', 'count', 'derive']],
    'views/entity/ViewDomain.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/entity/ViewExternal.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/entity/ViewInferred.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/entity/ViewOwner.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/ViewPerson.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/entity/ViewService.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'perm', 'count', 'derive']],
    'views/entity/ViewTarget.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/cause.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/DrillCause.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/FedSection.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/index.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/MapList.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/OvFolds.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/RenderBelow.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/RenderDrill.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/RenderOvLead.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/home/SecLens.svelte': ['shell', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/home/ViewHome.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/offerings/Impl.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/offerings/index.ts': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/PubChip.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/Shape.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/offerings/ViewChooser.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/offerings/ViewGoldenPath.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'perm', 'count', 'derive']],
    'views/offerings/ViewMyRequests.svelte': ['flows', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['count']],
    'views/offerings/ViewOffering.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'perm', 'count', 'derive']],
    'views/offerings/ViewOfferings.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/offerings/ViewRequestResult.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/area.ts': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/AudCard.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/ops/AudChain.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/ops/CostLens.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/ops/HomeFigs.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/MemberActs.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts)', ['raw', 'perm']],
    'views/ops/ops.ts': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/ops/Producers.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/ops/SrcHub.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/ops/SrcRepos.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/TouchedLens.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/ops/ViewAddCluster.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads canAct (data/facts.ts); infers one state from another; reads data/status.ts', ['raw', 'perm', 'derive']],
    'views/ops/ViewAudit.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['raw', 'count', 'derive']],
    'views/ops/ViewConnect.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewMetrics.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact; derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope})', ['raw', 'count']],
    'views/ops/ViewRuns.svelte': ['ax', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewSource.svelte': ['ax', 'derives a count from model rows; reads the count selector that produces the rows ({rows, total, unit, scope}); infers one state from another; reads data/status.ts', ['count', 'derive']],
  };
}
