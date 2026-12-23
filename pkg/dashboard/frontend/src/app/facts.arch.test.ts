// The facts layer (unified audit round 5, lane sources; RC03 RC02 RC06 RC10 RC12 RC13 RC23 RC33 RC34 RC38 RC46 RC51 RC60
// RC65 RC11 RC37 RC56). A domain fact (a count, a permission, a revision's state, a tally, a gate list, a metric, an event,
// an owner, a draft, a pending operation, a read's completeness) is computed once, in data/, behind one selector, from
// the one server read. This walks every source under src/app outside data/ and fails a file that:
//   raw      imports the raw client (data/api/*, lib/api.ts) or calls fetch itself, instead of a data/ selector;
//   perm     decides a permission itself (canChange, viewOnly, decide, access... from lib/session) instead of the one
//            permission selector (kit/acting.ts);
//   draft    keeps a draft in browser storage outside the one draft store (data/draftStore.ts);
//   tally    counts findings as failing (a "N findings fail" headline sums Can't tell into failing: complianceTally).
// ALLOW names every file that still offends, with its owner lane and why. A lane deletes its entries by moving the file
// onto the selectors; an entry that no longer offends fails too, so the list only shrinks. It must be empty at merge.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === '__snapshots__' || f === 'testdata' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const all = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const).filter(([f]) => !f.startsWith('data/'));

type Rule = 'raw' | 'perm' | 'draft' | 'tally';
const PERM = ['canChange', 'viewOnly', 'decide', 'access', 'changeBlocked', 'ownerOfKind', 'accessOf', 'typeAccess'];
const imports = (s: string) => [...s.matchAll(/import\s+(?:type\s+)?\{([^}]*)\}\s+from\s+'([^']+)'/g)].map((m) => ({ names: m[1].split(',').map((x) => x.trim().replace(/^type\s+/, '').split(/\s+as\s+/)[0]), from: m[2] }));
export function offends(f: string, s: string): Rule[] {
  const out: Rule[] = [];
  const im = imports(s);
  if (im.some((i) => /(^|\/)data\/api\/|(^|\/)api\/[A-Za-z]+\.ts$/.test(i.from) && !/\/kit\//.test(i.from) || /(^|\/)lib\/api(\.ts)?$/.test(i.from)) || /(^|[^.\w])fetch\(/.test(s.replace(/\/\/.*$/gm, ''))) out.push('raw');
  if (f !== 'kit/acting.ts' && im.some((i) => /lib\/session/.test(i.from) && i.names.some((n) => PERM.includes(n)))) out.push('perm');
  if (/(localStorage|sessionStorage)\.(get|set|remove)Item\([^)]*draft/i.test(s) || (/(localStorage|sessionStorage)\.setItem\(/.test(s) && /const \w+ = '[^']*draft[^']*';/i.test(s))) out.push('draft');
  if (/'finding'\)\}\s*fail/.test(s)) out.push('tally');
  return out;
}

// [owner lane, reason, rules]. sources: the facts lane (this file's owner); builder, flows, shell: the lanes that consume it.
type Entry = [lane: 'sources' | 'builder' | 'flows' | 'shell', why: string, rules: Rule[]];
export const ALLOW: Record<string, Entry> = ALLOW_LIST();

describe('the facts layer: one selector per fact (lane sources, round 5)', () => {
  it('no view or component outside data/ re-derives a fact, unless it is on the allowlist', () => {
    const bad = all.flatMap(([f, s]) => { const r = offends(f, s).filter((x) => !(ALLOW[f]?.[2] ?? []).includes(x)); return r.length ? [`${f}: ${r.join(',')}`] : []; });
    expect(bad).toEqual([]);
  });
  it('every allowlist entry still offends (the list only shrinks)', () => {
    const src = new Map(all);
    const stale = Object.entries(ALLOW).flatMap(([f, [, , rules]]) => { const s = src.get(f); if (s === undefined) return [`${f}: gone`]; const now = offends(f, s); return rules.filter((r) => !now.includes(r)).map((r) => `${f}: ${r} no longer offends`); });
    expect(stale).toEqual([]);
  });
  it('every entry names its owner lane and why', () => {
    for (const [f, [lane, why]] of Object.entries(ALLOW)) { expect(['sources', 'builder', 'flows', 'shell'], f).toContain(lane); expect(why.length, f).toBeGreaterThan(10); }
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(offends('views/x/A.svelte', "import { readX } from '../../data/api/entity.ts';")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { api } from '../../lib/api.ts';")).toContain('raw');
    expect(offends('views/x/A.svelte', "const r = await fetch('/api/x');")).toContain('raw');
    expect(offends('views/x/A.svelte', "import { canChange } from '../../lib/session.svelte.ts';")).toContain('perm');
    expect(offends('kit/acting.ts', "import { canChange } from '../lib/session.svelte.ts';")).not.toContain('perm');
    expect(offends('views/x/A.svelte', "localStorage.setItem('my-draft', v)")).toContain('draft');
    expect(offends('views/x/a.ts', "const KEY = 'pacto-canvas-draft';\nlocalStorage.setItem(KEY, v)")).toContain('draft');
    expect(offends('views/x/A.svelte', "{plural(n, 'finding')} fail")).toContain('tally');
    expect(offends('views/x/A.svelte', "import { complianceTally } from '../../data/verdict.ts';")).toEqual([]);
  });
});

function ALLOW_LIST(): Record<string, Entry> {
  return {
    'AgentsDialog.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'Frame.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'PageHeader.svelte': ['shell', 'decides a permission itself; reads the one permission selector (kit/acting.ts)', ['perm']],
    'SignIn.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'hooks.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'iso/scenes.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/AudRow.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/AuditSection.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/ChainOne.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/ChangeFlow.svelte': ['flows', 'decides a permission itself; reads the one permission selector (kit/acting.ts)', ['perm']],
    'kit/Declare.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/DelMenu.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'kit/EntCause.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/FixFlow.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/LogView.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/Metrics.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/OwnerLine.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'kit/PendingDrafts.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/SetupPanel.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/Timeline.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/TimelineFilters.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/TodoRail.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/WhoCan.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'kit/acting.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/del.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/entities.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/homeFigs.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/kit.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'kit/propose.ts': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'main.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/FleetMap.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/FleetTable.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/QSuggest.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'map/focus.svelte.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'palette.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/AvailEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/BuildAdvanced.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/BuildCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/BuildGoldenPage.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/BuildOfferPage.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/BuildPath.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/Bundled.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/CanonEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/CfOther.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/CfStepper.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/CfView.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ConnectionEnv.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/CreateMenu.svelte': ['builder', 'decides a permission itself; reads the one permission selector (kit/acting.ts)', ['perm']],
    'views/arrives/ExceptionForm.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ImplEdit.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/ImportCanonical.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ImportCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/MapReview.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/OpsCard.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ServiceBuilder.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/ShareCatalog.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/VexForm.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ViewBuild.svelte': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/ViewRegistry.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ViewRepo.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/ViewSettings.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/arrives/ViewVuln.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/canvas.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact; keeps the canvas draft outside data/draftStore.ts (draftStore kind canvas, R5-14)', ['raw', 'draft']],
    'views/arrives/index.ts': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/arrives/review.ts': ['builder', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/AggDiff.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/DrawStrip.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/HistorySection.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/PortLines.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/Versions.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/ViewChanges.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/ViewCheckChange.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/ViewExtChanges.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/area.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/changes/changes.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvDecision.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvHistoryView.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvItem.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvNow.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/DlvPublished.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvChip.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvCreate.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvDots.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvGrid.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/EnvPanel.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/delivery/GateBtn.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/GateDialog.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/delivery/GateRule.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LadLine.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LadderPanel.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/delivery/LgMap.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LgNode.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LmCard.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LmMap.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LmNode.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/LmSide.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/TokChip.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/TokDialog.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/ViewDelivery.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/delivery/ViewStage.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/delivery/delivery.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/DataStores.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/EntityPage.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/OpsGroup.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/entity/OwnerEdit.svelte': ['sources', 'decides a permission itself; reads the one permission selector (kit/acting.ts)', ['perm']],
    'views/entity/SecSection.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/SvcChangeLog.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/SvcLadder.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/TeamCard.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewCluster.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewContract.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewContributed.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewDataBox.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/entity/ViewDomain.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewExternal.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewInferred.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewOwner.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewPerson.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/ViewService.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/entity/ViewTarget.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/Wins.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/data.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/entity.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/entity/offline.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/DrillCause.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/FedSection.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/MapList.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/OvFolds.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/RenderBelow.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/RenderDrill.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/RenderOvLead.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/SecLens.svelte': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/ViewHome.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/cause.ts': ['shell', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/home/index.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/Impl.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/PubChip.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/Shape.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/ViewChooser.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/ViewGoldenPath.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/offerings/ViewMyRequests.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/ViewOffering.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/offerings/ViewOfferings.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/ViewRequestResult.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/offerings/index.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/AudCard.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/AudChain.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/CostLens.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/HomeFigs.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/MemberActs.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/ops/Producers.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/SrcHub.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/SrcRepos.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/TouchedLens.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewAddCluster.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact; decides a permission itself; reads the one permission selector (kit/acting.ts)', ['raw', 'perm']],
    'views/ops/ViewAudit.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewConnect.svelte': ['flows', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewMetrics.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewRuns.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ViewSource.svelte': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/area.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
    'views/ops/ops.ts': ['sources', 'reads the raw client; moves onto the data/ selector of its fact', ['raw']],
  };
}
