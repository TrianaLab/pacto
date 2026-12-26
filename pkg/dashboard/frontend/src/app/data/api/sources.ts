// What Pacto found and nobody took on yet (unified audit round 3, W35, RC37): the clusters a hub candidate names that are
// no member, and the offerings a cluster runs that nobody accepted. foundOf lists each once, from the one source each is
// read from, with its one home and its one verb: a cluster is joined from Add a cluster, an offering accepted from Build's
// New offering. Data sources, Add a cluster, a source's page and Adopt read it, so no page lists a found item a second
// time under another verb.
import { foundClusters, clusterMembers } from './ops.ts';
import { clusterPending } from '../flows/states.ts';
import { cfAcceptHref } from './arrives.ts';
import { withQ } from '../../kit/kit.ts';

type Clusters = Parameters<typeof foundClusters>[0];
export type Found = { kind: 'cluster' | 'offering'; name: string; where: string; home: string; verb: 'Join' | 'Accept' };
export function foundOf(CL: Clusters, offerings: readonly { n: string; src?: string; prov?: string }[] | null = null): Found[] {
  const seen = new Set<string>(), out: Found[] = [];
  const add = (f: Found) => { const k = `${f.kind}:${f.name}`; if (!seen.has(k)) { seen.add(k); out.push(f); } };
  for (const c of foundClusters(CL)) { const name = c.displayName || c.name; add({ kind: 'cluster', name, where: c.source, home: withQ('#/sources/add-cluster', { cl: name }), verb: 'Join' }); }
  for (const o of offerings ?? []) if (o.prov !== 'declared') add({ kind: 'offering', name: o.n, where: o.src ?? '', home: cfAcceptHref('offer', o.n), verb: 'Accept' });
  return out;
}

// clusterRows (R4-08, R4-33, RC37): every cluster once, from the one clusters read, with what it is (the hub, a member, or
// found and not joined yet), where Pacto read it and its one home: a member's page, or Add a cluster for a found one. The
// Clusters tab lists these rows and counts them, so a tab and a card never count clusters two ways.
// pending: a member that waits for a person to approve it (never counted as joined)
export type ClusterRow = { name: string; kind: 'hub' | 'member' | 'found'; source: string; home: string; uid?: string; pending?: boolean };
export function clusterRows(CL: Clusters, pageOf: (name: string) => string): ClusterRow[] | null {
  if (!CL) return null;
  const rows: ClusterRow[] = [{ name: CL.hub.name || 'hub', kind: 'hub', source: 'the hub', home: pageOf(CL.hub.name || 'hub') }];
  for (const c of clusterMembers(CL)) rows.push({ name: c.name || c.uid, kind: 'member', source: 'cluster join', home: pageOf(c.name || c.uid), uid: c.uid, pending: clusterPending(c) });
  for (const f of foundOf(CL).filter((x) => x.kind === 'cluster')) rows.push({ name: f.name, kind: 'found', source: f.where, home: f.home });
  return rows;
}
