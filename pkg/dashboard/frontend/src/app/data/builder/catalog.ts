// The catalog as Build and the service builder's Add list show it (unified audit round 7, lane builder; R7-08, RC03): what
// is offered, what waits for review, what Pacto found that nobody offers, the golden paths and the starter catalog's rest,
// each with its figure. A proposal still waiting (a pending offering draft, from the one drafts read) is pending, so it is
// never listed under Not offered yet while Offerings lists it as waiting, and the Add list offers it muted with the
// reason, never leaves it out.
import { STARTER, type Starter } from '../api/arrives.ts';
import type { Catalog, Off, Gp } from '../api/offerings.ts';
import { api, type BlockDraftList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import type { Fact } from '../factRegistry.ts';
import { pendingAll, waits, sending, type Pending } from '../write.ts';
import { running } from '../interaction.ts';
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

// R12-07 (RC86), R15-fields: the one rule of which shared block the builder offers is the server's (GET /api/fleet/gateway-fit,
// pkg/prereq SharedFit): one the registry holds (a published revision, read from the block list) whose certificates cover
// every address the service would answer at through it. fits: the server's answer per gateway ('' offered, else why not;
// absent while it is read). A gateway whose answer is still read is not offered: unknown never reads as fits.
// gatewayFit: the server's answer for one shared gateway and the service it would route to ('' offered, else why not)
// read once per snapshot and question (data/core cached): the builder asks it again on every redraw of its candidates
export const gatewayFit = (svc: string, gateway: string, envs: readonly string[]): Promise<string> => cached(`gwfit:${svc}\n${gateway}\n${envs.join(',')}`, () => api.fleetGatewayFit(svc, gateway, envs)).then((r) => r.why ?? '');
// certHost (cold test 15 B1 and 3 C4, R15-fields): what the server suggests for a certificate: its host (pkg/prereq
// CertHost, '' none), the issuer it is given when none is picked and each allowed issuer in words; none of it when unread
export type CertAnswer = { host: string; issuer: string; issuers: { name: string; internal: boolean; hint: string }[] };
export const certHost = (q: Parameters<typeof api.blockHostSuggestion>[0]): Promise<CertAnswer> =>
  api.blockHostSuggestion(q).then((r) => ({ host: r.host ?? '', issuer: r.issuer ?? '', issuers: r.issuers ?? [] }), () => ({ host: '', issuer: '', issuers: [] }));
// gatewayAddresses (R15-fields): where the service answers through the gateway in each environment, by the server's host
// rule on the same answer (pkg/prereq AddressesOf), and its one address when the host is set once in the contract
export const gatewayAddresses = (svc: string, gateway: string, envs: readonly string[]): Promise<{ addresses: { env: string; host: string }[]; address?: string }> =>
  api.fleetGatewayFit(svc, gateway, envs).then((r) => ({ addresses: r.addresses ?? [], ...(r.address ? { address: r.address } : {}) }));
export function sharedOffered<T extends { n: string }>(cands: readonly T[], registry: Readonly<Record<string, string>>, fits: Readonly<Record<string, string | undefined>>): (T & { why: string })[] {
  return cands.map((x) => ({ ...x, why: !registry[x.n] ? 'not offered: the registry holds no published revision of it' : fits[x.n] ?? 'not offered yet: Pacto is reading whether its certificate covers the service\'s addresses' }));
}

// R12-30 (RC37): the one list of what Pacto found that nobody offers, by kind, each kind with its one flow: a release
// that runs or a kind a producer defines (an XRD) is offered through the offer flow; a template a portal holds (such as
// Backstage) is saved as a golden path, never offered as an offering. Build's catalog lists it; a flow that shows found
// items reads the same rows, so no item is listed twice under two flows.
export type FoundKindOf = 'xrd' | 'release' | 'template';
// said: the kind the server read it from (foundKindOf), becomes: the interface it best implements (served candidates)
// real: the row's line in the real kind's words (glossary found-item): an XRD by the composite kind it defines, a Helm
// release by its chart ('' when the served object names neither)
export type FoundItem = { kind: FoundKindOf; n: string; key: string; flow: 'offer' | 'golden-path'; verb: string; acceptable: boolean; said: string; becomes: string; real: string };
// the glossary's words for a found item's real kind (pkg/glossary found-item: Helm release, Defines)
export const FOUND_WORDS = { release: 'Helm release', defines: 'Defines' } as const;
export const realKindSaid = (o: { n: string; xrd: boolean; source?: string; defines?: string; chart?: string }): string =>
  o.xrd ? (o.defines ? `${FOUND_WORDS.defines} ${o.defines}` : '') : o.chart ? `${FOUND_WORDS.release} ${o.source ? o.source.slice(o.source.lastIndexOf(' ') + 1) : o.n} (chart ${o.chart})` : '';
// W3 P3 (#706 step 5): the kind of a served source object "<kind> <name>" (Fleet.InferredOfferingFacts.from): a name
// holds no space, so the kind is every word before the last; one word alone is the kind
export const foundKindOf = (from: string): string => (from.includes(' ') ? from.slice(0, from.lastIndexOf(' ')) : from);
export function foundItems(p: Pick<CatalogParts, 'found' | 'foundGp'> | null): FoundItem[] {
  if (!p) return [];
  return [
    ...p.found.map((o): FoundItem => ({ kind: o.xrd ? 'xrd' : 'release', n: o.n, key: o.key, flow: 'offer', verb: FOUND_VERB.offering, acceptable: true, said: foundKindOf(o.source ?? ''), becomes: o.candidates?.[0] ?? '', real: realKindSaid(o) })),
    ...p.foundGp.map((g): FoundItem => ({ kind: 'template', n: g.n, key: g.key, flow: 'golden-path', verb: FOUND_VERB['golden path'], acceptable: !!g.acceptable, said: `${g.pub ? `${g.pub} ` : ''}template`, becomes: '', real: '' })),
  ];
}
