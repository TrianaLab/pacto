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

// waiting: what a pending proposal (the one drafts read, which holds every proposal the write path filed: R9-09) proposes
// of kind, by name, with who it waits for
const why = (d: { notPublishable?: string }) => (d.notPublishable ? (d.notPublishable.startsWith('it waits') ? d.notPublishable.slice(3) : 'waits for team platform to review it') : 'waits for your review');
export function waitingOf(l: BlockDraftList | null, kind: 'offering' | 'golden-path'): Map<string, string> {
  return new Map((l?.drafts ?? []).filter((d) => d.kind === kind && d.name).map((d) => [d.name!, why(d)]));
}
export const waitingOfferings = (l: BlockDraftList | null) => waitingOf(l, 'offering');
// R11-07 (RC46): the one rule of what waits for review: a proposal of an object nobody publishes yet (a found offering
// proposed, a new one). Build's catalog, Offerings and the builder's Add list all count it through here, so the palette's
// "Waiting for review" never reads 1 beside an Offerings page of 2. A published (declared) one is listed as offered.
// ids: the proposal behind each row (draftIds), so every list that shows one offers its one Withdraw (R11-07)
export const waitingRows = (wait: ReadonlyMap<string, string>, items: readonly { n: string; prov?: string }[], ids: ReadonlyMap<string, string> = new Map()) =>
  [...wait].filter(([n]) => !items.some((o) => o.n === n && o.prov === 'declared')).map(([n, why]) => ({ n, why, id: ids.get(n) ?? '' }));
// draftIds: the proposal id of each waiting object of kind, by name
export const draftIds = (l: BlockDraftList | null, kind: 'offering' | 'golden-path'): Map<string, string> => new Map((l?.drafts ?? []).filter((d) => d.kind === kind && d.name && d.id).map((d) => [d.name!, d.id]));
export type CatalogParts = { offered: Counted<Off>; pending: Counted<{ n: string; why: string; id: string }>; found: Counted<Off>; golden: Counted<Gp>; pendingGp: Counted<{ n: string; why: string; id: string }>; foundGp: Counted<Gp>; starters: Counted<Starter> };
export function catalogParts(cat: Catalog | null, drafts: BlockDraftList | null): CatalogParts | null {
  if (!cat) return null;
  const wait = waitingOfferings(drafts), waitGp = waitingOf(drafts, 'golden-path');
  const offered = cat.offerings.filter((o) => o.prov === 'declared');
  const pub = new Set(offered.map((o) => o.n));
  const golden = cat.golden.filter((g) => g.prov === 'declared');
  return {
    offered: counted(offered, 'offering', 'declared', cat.offTotal),
    pending: counted(waitingRows(wait, cat.offerings, draftIds(drafts, 'offering')), 'offering', 'waiting for review'),
    found: counted(cat.offerings.filter((o) => o.prov === 'inferred' && !wait.has(o.n)), 'offering', 'found running'),
    golden: counted(golden, 'golden path', 'declared'),
    // R9-09 (RC03): a golden path proposed waits for review in the catalog too, and is never offered again while it waits
    pendingGp: counted(waitingRows(waitGp, cat.golden, draftIds(drafts, 'golden-path')), 'golden path', 'waiting for review'),
    foundGp: counted(cat.golden.filter((g) => g.prov === 'inferred' && !waitGp.has(g.n)), 'golden path', 'found'),
    starters: counted(STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !pub.has(x.name) && !wait.has(x.name)), 'offering', 'starter catalog'),
  };
}

// R11-13 (RC67): the slots a golden path leaves open that the draft has not filled yet, the one rule the start's line,
// its Choose button and every drawing of the golden path read. A slot is filled by a block the draft holds for the service
// under that name, offering or policy (a data box the golden path brings, a policy it promises, an offering added). A slot
// is named by its reference's last segment, without registry, tag or digest.
export const slotName = (r: string) => r.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '').split('/').pop()!.replace(/:[^:]*$/, '');
export function openSlots(open: readonly string[], filled: readonly { name?: string; offering?: string; policy?: string }[]): string[] {
  const have = new Set(filled.flatMap((n) => [n.name, n.offering, n.policy]).filter((x): x is string => !!x).map(slotName));
  return [...new Set(open.map(slotName))].filter((r) => !have.has(r));
}

export const FACT: Fact = { id: 'builder-catalog', kind: 'count', selector: 'data/builder/catalog.ts#catalogParts', read: 'fleetEntities', surfaces: ['data-bk-off', 'data-bk-found'] };
