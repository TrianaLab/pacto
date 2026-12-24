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
import { pendingAll, type Pending } from '../write.ts';

// waiting (RC46, R11-07): the one list of what waits for review of kind, by name, with who it waits for: a proposal in the
// server's drafts (every person and tab reads it; R9-09) and a change this tab sent that waits for a person or is not read
// back yet (the write path's registry), each name once. Offerings' Waiting to be offered, Build's catalog and the
// builder's Add list all read it, so no surface counts a local proposal another leaves out. Reactive in a view.
const why = (d: { notPublishable?: string }) => (d.notPublishable ? (d.notPublishable.startsWith('it waits') ? d.notPublishable.slice(3) : 'waits for team platform to review it') : 'waits for your review');
const localWhy = (p: Pending) => (p.state === 'waits' ? `waits for ${p.who} to accept it` : 'sent, not visible yet; Pacto reads it again on the next snapshot');
export function waitingOf(l: BlockDraftList | null, kind: 'offering' | 'golden-path'): Map<string, string> {
  const m = new Map(pendingAll().filter((p) => p.kind === kind && p.name && p.state !== 'sending' && p.state !== 'running').map((p) => [p.name, localWhy(p)]));
  for (const d of l?.drafts ?? []) if (d.kind === kind && d.name) m.set(d.name, why(d));
  return m;
}
export const waitingOfferings = (l: BlockDraftList | null) => waitingOf(l, 'offering');
// pendingRows (R11-07, RC46): the one rule of what waits for review: a proposal of a name not declared yet, whether or not
// it also runs (found). Offerings' Waiting for review and the builder's Add list read it, so their figures agree.
export const pendingRows = (wait: ReadonlyMap<string, string>, declared: ReadonlySet<string>) => [...wait].filter(([n]) => !declared.has(n)).map(([n, why]) => ({ n, why }));
export type CatalogParts = { offered: Counted<Off>; pending: Counted<{ n: string; why: string }>; found: Counted<Off>; golden: Counted<Gp>; pendingGp: Counted<{ n: string; why: string }>; foundGp: Counted<Gp>; starters: Counted<Starter> };
export function catalogParts(cat: Catalog | null, drafts: BlockDraftList | null): CatalogParts | null {
  if (!cat) return null;
  const wait = waitingOfferings(drafts), waitGp = waitingOf(drafts, 'golden-path');
  const offered = cat.offerings.filter((o) => o.prov === 'declared');
  const pub = new Set(offered.map((o) => o.n));
  const golden = cat.golden.filter((g) => g.prov === 'declared');
  const pubGp = new Set(golden.map((g) => g.n));
  return {
    offered: counted(offered, 'offering', 'declared', cat.offTotal),
    pending: counted(pendingRows(wait, pub), 'offering', 'waiting for review'),
    found: counted(cat.offerings.filter((o) => o.prov === 'inferred' && !wait.has(o.n)), 'offering', 'found running'),
    golden: counted(golden, 'golden path', 'declared'),
    // R9-09 (RC03): a golden path proposed waits for review in the catalog too, and is never offered again while it waits
    pendingGp: counted(pendingRows(waitGp, pubGp), 'golden path', 'waiting for review'),
    foundGp: counted(cat.golden.filter((g) => g.prov === 'inferred' && !waitGp.has(g.n)), 'golden path', 'found'),
    starters: counted(STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !pub.has(x.name) && !wait.has(x.name)), 'offering', 'starter catalog'),
  };
}

export const FACT: Fact = { id: 'builder-catalog', kind: 'count', selector: 'data/builder/catalog.ts#catalogParts', read: 'fleetEntities', surfaces: ['data-bk-off', 'data-bk-found'] };
