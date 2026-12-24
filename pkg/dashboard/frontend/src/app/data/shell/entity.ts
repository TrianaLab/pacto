// The shell lane's entity-page facts (unified audit round 6, lane shell): each entity page's load, its data stores, history and
// security reads, one selector per fact over the one server read, memoized there per revision (data/core.ts cached).
export { readTeams, readClusters, readEnvironments } from '../api/fleet.ts';
export { readDataBox, storesOf, boxHref, statusLine, backupFindings, type Store, dataOfferings, dataSummary, waitsIn, dataClaims, boxesOf, routesOf, attachmentsOf, gatewayFacts, prereqsFor, type GatewayFacts, type RouteFacts } from '../api/databox.ts';
export { loadFocus, resolve, type Claim, loadService, loadContract, loadTarget, loadExternal, loadOwner, loadPerson, loadDomain, loadCluster, type EntityModel, type Prov, type Security, evidenceOf, type ClusterModel, type ContractModel, type ContributedModel, type DomainModel, type DomSide, type ExternalModel, targetParts, declareHref, type InferredModel, type OwnerModel, type PersonModel, type ServiceModel, envCounts, useTone, callersOf, serviceNames, certWord, type TargetModel, type Win } from '../api/entity.ts';
export { requestResultHref } from '../api/offerings.ts';
export { compareOf, loadHistory, type HistoryRead, serviceVersions, type VerRow } from '../api/changes.ts';
export { load } from '../api/offline.ts';
export { scanAge } from '../api/vulns.ts';
export { runWord } from '../api/delivery.ts';
export { kindWord } from '../api/audit.ts';

// serviceChanges: a service's declared changes across its revisions with when each reached a Stage, one read per service
// and snapshot (views/entity/SvcChangeLog.svelte)
import { api, isServiceDetail } from '../../../lib/api.ts';
import { cached } from '../core.ts';
export type SvcChange = { kind: string; subject?: string; from?: string; to?: string; fields?: string[] | null; change: string; revision: { label?: string; version?: string; key: string }; reached?: { at: string; environment?: string; stage?: string }[] | null };
export type SvcChanges = { items: SvcChange[]; total: number; times: string; completeness: string };
export const serviceChanges = (key: string): Promise<SvcChanges> => cached(`svc:chg:${key}`, () => api.fleetEntityDetail('service', key, { reached: true })).then((d) => {
  if (!isServiceDetail(d)) throw new Error('Pacto read no service detail');
  const c = d.service.changes;
  return { items: (c.items ?? []) as SvcChange[], total: c.total, times: c.times, completeness: c.completeness };
});
// goldenPathExists (R7-10, RC52): whether a golden path of that name is declared or held by a catalog (gp= on Build a service)
export const goldenPathExists = (name: string): Promise<boolean> => cached(`gp:exists:${name}`, async () => {
  const hit = (r: { entities?: { label: string; key: string }[] | null }) => (r.entities ?? []).some((e) => e.label === name || e.key === name || e.key.split('/').pop() === name);
  if (hit(await api.fleetEntities({ name, template: 'only', limit: 5 }))) return true;
  return hit(await api.fleetEntities({ name, template: 'only', declaration: 'inferred', limit: 5 }));
});

// M-SH1 (facts 'derive'): the states the entity pages draw, each from one selector over the model, never compared in a view
// domainStates: a domain's services with an error (the rows the page lists), how many warn, and the worst one a mark opens
export function domainStates(services: readonly { name: string; state: string }[]) {
  const err = services.filter((s) => s.state === 'err');
  const warnRows = services.filter((s) => s.state === 'warn');
  return { err, warn: warnRows.length, worst: err[0]?.name ?? warnRows[0]?.name };
}
// secState: what a service's vulnerability read says: scanned, no SBOM to scan, or unknown for another reason
export const secState = (s: { status?: string; reason?: string } | null | undefined): 'scanned' | 'no-sbom' | 'unknown' =>
  s?.status === 'scanned' ? 'scanned' : s?.status === 'unknown' && s.reason === 'noSbom' ? 'no-sbom' : 'unknown';
// ownerServices: a team page's services the address's search (sq) and Show filter (sf: problems, inferred or a state) keep
export const ownerServices = <T extends { name: string; state: string }>(services: readonly T[], sq: string, sf: string): T[] =>
  services.filter((v) => (!sq || v.name.includes(sq)) && (!sf || (sf === 'problems' ? v.state === 'err' || v.state === 'warn' : v.state === sf)));
// openPrereqs: the prerequisites still open, of one block when named (a service's header and its data cards read them)
export const openPrereqs = <T extends { state?: string; block?: string }>(ps: readonly T[], block?: string): T[] => ps.filter((p) => p.state === 'open' && (block === undefined || p.block === block));
// declared: a service page's model is a declared contract, not one Pacto only found running
export const declared = (m: { state?: string }): boolean => m.state !== 'inferred';
