// The catalog as Build and the service builder's Add list show it (unified audit round 7, lane builder; R7-08, RC03): what
// is offered, what waits for review, what Pacto found that nobody offers, the golden paths and the starter catalog's rest,
// each with its figure. A proposal still waiting (a pending offering draft, from the one drafts read) is pending, so it is
// never listed under Not offered yet while Offerings lists it as waiting, and the Add list offers it muted with the
// reason, never leaves it out.
import { STARTER, type Starter } from '../api/arrives.ts';
import type { Catalog, Off, Gp } from '../api/offerings.ts';
import type { BlockDraftList } from '../../../lib/api.ts';
import type { Fact } from '../factRegistry.ts';

// waiting: what a pending proposal (the one drafts read, which holds every proposal the write path filed: R9-09) proposes
// of kind, by name, with who it waits for
const why = (d: { notPublishable?: string }) => (d.notPublishable ? (d.notPublishable.startsWith('it waits') ? d.notPublishable.slice(3) : 'waits for team platform to review it') : 'waits for your review');
export function waitingOf(l: BlockDraftList | null, kind: 'offering' | 'golden-path'): Map<string, string> {
  return new Map((l?.drafts ?? []).filter((d) => d.kind === kind && d.name).map((d) => [d.name!, why(d)]));
}
export const waitingOfferings = (l: BlockDraftList | null) => waitingOf(l, 'offering');
// the shelves of The catalog, their rows only: each shelf's figure is a served fact (offerings.declared, drafts.pending,
// catalog.golden) or, for the starter catalog Pacto ships, the one held figure Build draws (catalog.starters)
export type CatalogParts = { offered: Off[]; found: Off[]; golden: Gp[]; foundGp: Gp[]; starters: Starter[] };
export function catalogParts(cat: Catalog | null, drafts: BlockDraftList | null): CatalogParts | null {
  if (!cat) return null;
  const wait = waitingOfferings(drafts), waitGp = waitingOf(drafts, 'golden-path');
  const offered = cat.offerings.filter((o) => o.prov === 'declared');
  const pub = new Set(offered.map((o) => o.n));
  const golden = cat.golden.filter((g) => g.prov === 'declared');
  return {
    offered,
    found: cat.offerings.filter((o) => o.prov === 'inferred' && !wait.has(o.n)),
    golden,
    // R9-09 (RC03): a golden path proposed waits for review in the catalog (the served drafts.pending), never found again
    foundGp: cat.golden.filter((g) => g.prov === 'inferred' && !waitGp.has(g.n)),
    starters: STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !pub.has(x.name) && !wait.has(x.name)),
  };
}

export const FACT: Fact = { id: 'builder-catalog', kind: 'count', selector: 'data/builder/catalog.ts#catalogParts', read: 'fleetEntities', surfaces: ['data-bk-off', 'data-bk-found'] };
