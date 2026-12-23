// The composed-service reads only the pages that act on a stack use (#452 composable blocks): the decision page groups a
// provision's changes under their heads, and Ask for access edits the contract the fleet holds. Apart from entity.ts so
// the first load of the dashboard never carries them.
import { api, isServiceDetail } from '../../../lib/api.ts';
import { ask, cached } from '../core.ts';
import { detail, pageRevision, offeringOfRef } from './entity.ts';

// The contract text of service name's published (else current) revision, as the fleet read it; '' when Pacto could not
// read it. What Ask for access edits when the registry lists no block of the service (the browser demo).
export async function contractOf(name: string): Promise<string> {
  const l = await cached(`svc-key:${name}`, () => api.fleetEntities({ kinds: ['service'], name, limit: 5 })).catch(() => null);
  const key = l?.entities?.find((e) => e.label === name)?.key;
  const d = key ? await detail('service', key).catch(() => null) : null;
  const rev = d && isServiceDetail(d) ? pageRevision(d.service)?.key : undefined;
  return rev ? (await ask('fleetRevisionDocument', rev, 'pacto.yaml').catch(() => null))?.document?.content ?? '' : '';
}
// The title of each configuration of a service, by name: the offering's schema title, else the offering its ref names;
// {} when Pacto could not read the service. What a provision's changes are grouped under (provisionGroups).
export async function configTitles(name: string): Promise<Record<string, string>> {
  const l = await cached(`svc-key:${name}`, () => api.fleetEntities({ kinds: ['service'], name, limit: 5 })).catch(() => null);
  const key = l?.entities?.find((e) => e.label === name)?.key;
  const d = key ? await detail('service', key).catch(() => null) : null;
  if (!d || !isServiceDetail(d)) return {};
  return Object.fromEntries((d.service.configurations?.items ?? []).map((c) => [c.name, c.content?.title || (c.ref ? offeringOfRef(c.ref) : '')] as const).filter(([, t]) => t));
}
// A provision's changes grouped by the head each is a part of (partOf), under the head's title; a part two heads share
// (sharedBy) apart, and a change of no head alone. Heads keep the order their first change has.
type PChange = { configuration: string; partOf?: string; sharedBy?: string[] | null };
export function provisionGroups<C extends PChange>(changes: readonly C[], titles: Record<string, string> = {}): { heads: { head: string; title: string; changes: C[] }[]; shared: C[]; alone: C[] } {
  const heads = new Map<string, C[]>(), shared: C[] = [], alone: C[] = [];
  const isHead = new Set(changes.map((c) => c.partOf).filter(Boolean));
  for (const c of changes) {
    const h = c.sharedBy?.length ? '' : c.partOf || (isHead.has(c.configuration) ? c.configuration : '');
    if (c.sharedBy?.length) shared.push(c); else if (h) (heads.get(h) ?? heads.set(h, []).get(h)!).push(c); else alone.push(c);
  }
  return { heads: [...heads].map(([head, cs]) => ({ head, title: titles[head] || head, changes: cs.sort((a, b) => Number(a.configuration !== head) - Number(b.configuration !== head)) })), shared, alone };
}
