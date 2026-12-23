// H5 (R4-26, RC24): every empty, error and not-found state is the one component (kit/Empty, NotFound on top of it), which
// requires a reason (why) and offers an action, or a failed read drawn with the one LoadError (its cause and Try again).
// This walks every component, so a new hand-drawn empty state fails here; the debt list only shrinks.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '../..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
// ponytail: the views that still draw an empty state of their own, by owning lane, each to move onto kit/Empty
const DEBT: Record<string, number> = {
  'app/kit/ChangeFlow.svelte': 1, 'app/views/arrives/BuildCatalog.svelte': 1, 'app/views/arrives/BuildPath.svelte': 1, 'app/views/arrives/ServiceBuilder.svelte': 1, 'app/views/arrives/ViewVuln.svelte': 1,
  'app/views/changes/HistorySection.svelte': 1, 'app/views/changes/ViewChanges.svelte': 2, 'app/views/changes/ViewExtChanges.svelte': 1, 'app/views/entity/EntityPage.svelte': 1, 'app/views/entity/ViewContract.svelte': 1,
  'app/views/entity/ViewInferred.svelte': 1, 'app/views/entity/ViewOwner.svelte': 1, 'app/views/home/OvFolds.svelte': 1, 'app/views/offerings/ViewMyRequests.svelte': 1, 'app/views/offerings/ViewOfferings.svelte': 2,
  'app/views/ops/AudChain.svelte': 1, 'app/views/ops/AudStrip.svelte': 1, 'app/views/ops/CostLens.svelte': 3, 'app/views/ops/SrcRepos.svelte': 2, 'app/views/ops/TouchedLens.svelte': 1, 'app/views/ops/ViewAddCluster.svelte': 1,
  'app/views/ops/ViewAudit.svelte': 1, 'app/views/ops/ViewMetrics.svelte': 6, 'app/views/ops/ViewRuns.svelte': 2,
};
// a hand-drawn state: class="empty" on an element whose content is not the one LoadError
const own = (s: string) => [...s.matchAll(/class="empty"[^>]*>([\s\S]{0,400})/g)].filter((m) => !/^<b>[^<]*<\/b>\s*<LoadError\b/.test(m[1].trim())).length;

describe('one empty, error and not-found state (H5, RC24)', () => {
  const all = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const).filter(([f]) => f !== 'app/kit/Empty.svelte');
  it('no component draws an empty state of its own beyond the debt list', () => {
    const bad = all.map(([f, s]) => [f, own(s)] as const).filter(([f, n]) => n > (DEBT[f] ?? 0)).map(([f, n]) => `${f}: ${n}`);
    expect(bad, 'draw it with kit/Empty (title, why, act)').toEqual([]);
  });
  it('the debt list only shrinks', () => {
    const fixed = Object.entries(DEBT).filter(([f, n]) => own(all.find(([x]) => x === f)?.[1] ?? '') < n).map(([f]) => f);
    expect(fixed, 'lower or remove these in DEBT').toEqual([]);
  });
  it('Empty requires its reason, and NotFound keeps the trail and the title and offers a search for the name', () => {
    expect(readFileSync(join(SRC, 'app/kit/Empty.svelte'), 'utf8')).toMatch(/why: string;/);
    const nf = readFileSync(join(SRC, 'app/kit/NotFound.svelte'), 'utf8');
    expect(nf).toMatch(/<Crumb /); expect(nf).toMatch(/<PageHeader /); expect(nf).toMatch(/searchFor\(name\)/);
    const rv = readFileSync(join(SRC, 'app/RenderView.svelte'), 'utf8');
    expect(rv, 'a failed page keeps its title').toMatch(/errTitle\(res\.route\)/);
  });
});
