// The catalog as Build and the service builder's Add list show it (unified audit round 7, lane builder; R7-08, RC03): what
// is offered, what waits for review, what Pacto found that nobody offers, the golden paths and the starter catalog's rest,
// each with its figure. A proposal still waiting (a pending offering draft, from the one drafts read) is pending, so it is
// never listed under Not offered yet while Offerings lists it as waiting, and the Add list offers it muted with the
// reason, never leaves it out.
import { STARTER, type Starter } from '../api/arrives.ts';
import type { Catalog, Off, Gp } from '../api/offerings.ts';
import type { BlockDraftList } from '../../../lib/api.ts';
import { counted, type Counted } from '../facts.registry.ts';
import type { Fact } from '../factRegistry.ts';

// waiting: the offerings a pending draft proposes, by name, with who it waits for
export function waitingOfferings(l: BlockDraftList | null): Map<string, string> {
  return new Map((l?.drafts ?? []).filter((d) => d.kind === 'offering' && d.name).map((d) => [d.name!, d.notPublishable ? 'waits for team platform to review it' : 'waits for your review']));
}
export type CatalogParts = { offered: Counted<Off>; pending: Counted<{ n: string; why: string }>; found: Counted<Off>; golden: Counted<Gp>; foundGp: Counted<Gp>; starters: Counted<Starter> };
export function catalogParts(cat: Catalog | null, drafts: BlockDraftList | null): CatalogParts | null {
  if (!cat) return null;
  const wait = waitingOfferings(drafts);
  const offered = cat.offerings.filter((o) => o.prov === 'declared');
  const pub = new Set(offered.map((o) => o.n));
  return {
    offered: counted(offered, 'offering', 'declared', cat.offTotal),
    pending: counted([...wait].filter(([n]) => !pub.has(n)).map(([n, why]) => ({ n, why })), 'offering', 'waiting for review'),
    found: counted(cat.offerings.filter((o) => o.prov === 'inferred' && !wait.has(o.n)), 'offering', 'found running'),
    golden: counted(cat.golden.filter((g) => g.prov === 'declared'), 'golden path', 'declared'),
    foundGp: counted(cat.golden.filter((g) => g.prov === 'inferred'), 'golden path', 'found'),
    starters: counted(STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !pub.has(x.name) && !wait.has(x.name)), 'offering', 'starter catalog'),
  };
}

export const FACT: Fact = { id: 'builder-catalog', kind: 'count', selector: 'data/builder/catalog.ts#catalogParts', read: 'fleetEntities', surfaces: ['data-bk-off', 'data-bk-found'] };
