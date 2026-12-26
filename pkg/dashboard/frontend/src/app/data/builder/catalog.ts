// The catalog as Build and the service builder's Add list show it (unified audit round 7, lane builder; R7-08, RC03): what
// is offered, what waits for review, what Pacto found that nobody offers, the golden paths and the starter catalog's rest,
// each with its figure. A proposal still waiting (a pending offering draft, from the one drafts read) is pending, so it is
// never listed under Not offered yet while Offerings lists it as waiting, and the Add list offers it muted with the
// reason, never leaves it out.
import { STARTER, type Starter } from '../api/arrives.ts';
import type { Catalog, Off, Gp } from '../api/offerings.ts';
import type { BlockDraftList } from '../../../lib/api.ts';
import type { Fact } from '../factRegistry.ts';
import { pendingAll, waits, sending, type Pending } from '../write.ts';
import { running } from '../interaction.ts';
import { covers, hostFor } from '../prereq.ts';
import { FOUND_VERB } from '../flows/found.ts';

// waiting (RC46, R11-07): the one list of what waits for review of kind, by name, with who it waits for: a proposal in the
// server's drafts (every person and tab reads it; R9-09) and a change this tab sent that waits for a person or is not read
// back yet (the write path's registry), each name once. Offerings' Waiting to be offered, Build's catalog and the
// builder's Add list all read it, so no surface counts a local proposal another leaves out. Reactive in a view.
const why = (d: { notPublishable?: string }) => (d.notPublishable ? (d.notPublishable.startsWith('it waits') ? d.notPublishable.slice(3) : 'waits for team platform to review it') : 'waits for your review');
const localWhy = (p: Pending) => (waits(p) ? `waits for ${p.who} to accept it` : 'sent, not visible yet; Pacto reads it again on the next snapshot');
export function waitingOf(l: BlockDraftList | null, kind: 'offering' | 'golden-path'): Map<string, string> {
  const m = new Map(pendingAll().filter((p) => p.kind === kind && p.name && !sending(p) && !running(p)).map((p) => [p.name, localWhy(p)]));
  for (const d of l?.drafts ?? []) if (d.kind === kind && d.name) m.set(d.name, why(d));
  return m;
}
export const waitingOfferings = (l: BlockDraftList | null) => waitingOf(l, 'offering');
// the shelves of The catalog, their rows only: each shelf's figure is a served fact (offerings.declared, drafts.pending,
// catalog.golden) or, for the starter catalog Pacto ships, the one held figure Build draws (catalog.starters)
// pendingRows (R11-07, RC46): the one rule of what waits for review: a proposal of a name not declared yet, whether or not
// it also runs (found). Offerings' Waiting for review and the builder's Add list read it, so their rows agree.
export const pendingRows = (wait: ReadonlyMap<string, string>, declared: ReadonlySet<string>) => [...wait].filter(([n]) => !declared.has(n)).map(([n, why]) => ({ n, why }));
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

// R12-07 (RC86): the one rule of which shared block the builder offers: one the registry holds (a published revision,
// read from the block list: unknown when that list is cut) whose certificates cover every address the service would
// answer at through it (the host rule, in each environment both run in). A gateway whose facts are still unread, whose
// revision Pacto could not read or whose certificate fits none of the service's addresses is not offered: unknown never
// reads as fits. The Add list, ?through= and every future shared-block entry read it.
export type SharedFacts = { envs: readonly string[]; domains?: Readonly<Record<string, string>>; certs?: readonly string[] };
// sharedWhy: why a shared block is not offered to svc ('' when it is): the one sentence its muted entry shows
export function sharedWhy(svc: { name: string; envs: readonly string[] }, held: boolean, gw: SharedFacts | undefined): string {
  if (!held) return 'not offered: the registry holds no published revision of it';
  if (!gw?.certs || !gw.domains) return 'not offered yet: Pacto has not read its certificate and base domains';
  const envs = svc.envs.filter((e) => !gw.envs.length || gw.envs.includes(e));
  if (!envs.length) return `not offered: it runs in none of the environments ${svc.name} runs in`;
  const miss = envs.map((e) => hostFor(svc.name, e, gw.domains![e] ?? '')).filter((h) => !h || !gw.certs!.some((c) => covers(c, h)));
  if (!miss.length) return '';
  const only = gw.certs.length ? `its certificate covers only ${gw.certs.join(', ')}` : 'it has no certificate';
  return miss.some((h) => !h) ? 'not offered: it has no base domain where the service runs' : `not offered: ${only}, not ${miss.join(' or ')}`;
}
export const sharedFits = (svc: { name: string; envs: readonly string[] }, gw: SharedFacts | undefined): boolean => !sharedWhy(svc, true, gw);
export function sharedOffered<T extends { n: string }>(cands: readonly T[], registry: Readonly<Record<string, string>>, facts: Readonly<Record<string, SharedFacts | undefined>>, svc: { name: string; envs: readonly string[] }): (T & { why: string })[] {
  return cands.map((x) => ({ ...x, why: sharedWhy(svc, !!registry[x.n], facts[x.n]) }));
}

// R12-30 (RC37): the one list of what Pacto found that nobody offers, by kind, each kind with its one flow: a release
// that runs or a kind a producer defines (an XRD) is offered through the offer flow; a template a portal holds (such as
// Backstage) is saved as a golden path, never offered as an offering. Build's catalog lists it; a flow that shows found
// items reads the same rows, so no item is listed twice under two flows.
export type FoundKindOf = 'xrd' | 'release' | 'template';
export type FoundItem = { kind: FoundKindOf; n: string; key: string; flow: 'offer' | 'golden-path'; verb: string; acceptable: boolean };
export const FOUND_KIND_SAID: Record<FoundKindOf, string> = { release: 'Running releases', xrd: 'Kinds a producer defines (XRDs)', template: 'Templates in your portal' };
export function foundItems(p: Pick<CatalogParts, 'found' | 'foundGp'> | null): FoundItem[] {
  if (!p) return [];
  return [
    ...p.found.map((o): FoundItem => ({ kind: o.xrd ? 'xrd' : 'release', n: o.n, key: o.key, flow: 'offer', verb: FOUND_VERB.offering, acceptable: true })),
    ...p.foundGp.map((g): FoundItem => ({ kind: 'template', n: g.n, key: g.key, flow: 'golden-path', verb: FOUND_VERB['golden path'], acceptable: !!g.acceptable })),
  ];
}
