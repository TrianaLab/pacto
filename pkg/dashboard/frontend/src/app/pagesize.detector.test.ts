// R12-19 (RC23) detector: a list whose length grows with the fleet (its members, clusters, services, targets or consumers)
// is drawn through a pager (kit/PagedList) or a cut (.slice), never whole: the large fleet drew about a hundred pending
// clusters down the Sources map. Each debt below is its lane's to page; the list only shrinks.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const WHOLE = /\{#each ([a-zA-Z.?]*(?:members|clusters|services|targets|consumers)[a-zA-Z.?]*) as/g;
const DEBT: Record<string, number> = {
  'views/arrives/CfView.svelte': 1, 'views/entity/SvcLadder.svelte': 1, 'views/entity/ViewCluster.svelte': 1, 'views/delivery/ViewStage.svelte': 2,
  'views/delivery/GateDialog.svelte': 1, 'views/ops/ViewAddCluster.svelte': 1, 'views/ops/ViewConnect.svelte': 2,
};
const count = (s: string) => [...s.matchAll(WHOLE)].length;
it('no fleet-sized list is drawn whole beyond the debt list', () => {
  const bad = files(APP).map((f) => [relative(APP, f), count(readFileSync(f, 'utf8'))] as const).filter(([f, n]) => n > (DEBT[f] ?? 0));
  expect(bad, 'draw it through kit/PagedList or cut it with .slice and a link to the full list').toEqual([]);
});
it('the debt list only shrinks', () => {
  expect(Object.entries(DEBT).filter(([f, n]) => count(readFileSync(join(APP, f), 'utf8')) < n).map(([f]) => f)).toEqual([]);
});
