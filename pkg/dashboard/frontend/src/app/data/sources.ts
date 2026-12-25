// The Data sources and Clusters figures (unified audit round 9, R8-01 RC12, lane sources). One selector per figure, each
// returning the rows it heads with their count, unit and scope ({rows, total, unit, scope}), so the Sources tab, Home's
// tally, the sidebar's dot, a kind's card, the Clusters tab, its heading and the found-cluster banner never count two
// ways: a data source is one instance Pacto reads (connected, partial or silent), never a kind, and a cluster is the hub
// or a member (joined or pending approval) or one Pacto found and nobody joined yet. A silent source is always named.
import { srcModel, type SrcData, type SrcKind } from './api/ops.ts';
import { is } from './states.ts';
// clusterRows: every cluster once, the hub, each member and each found one (the Clusters page holds the one read whole and
// draws its held figures, clusters.listed and its parts, from these rows)
export { clusterRows, type ClusterRow } from './api/sources.ts';
import { clusterJoined } from './api/fleet.ts';
import { is } from './states.ts';


// sourcesDown: the source instances Pacto reads that did not answer, by name with what they read (each kind's words), so
// Home and the sidebar say what may be missing. It counts nothing: how many sources Pacto reads and how many answered are
// the served sources.fleet and sources.connected (pkg/facts, the snapshot's sourceCounts).
export function sourcesDown(K: readonly SrcKind[]): { down: string[]; affects: string[] } {
  return {
    down: K.flatMap((k) => k.I.filter((x) => x.st === 'unknown').map((x) => x.n.replace(/^[a-z-]+:/, ''))),
    affects: [...new Set(K.filter((k) => k.I.some((x) => x.st === 'unknown')).map((k) => k.g))],
  };
}
export const sourcesDownOf = (d: SrcData) => sourcesDown(srcModel(d));

// a source's status as answering or not (a source page's pill and its Retry)
export const sourceAnswers = (s?: { status?: string } | null) => is('source.status', s?.status, 'available');
// what a source feeds, as a tone: some revisions read, or none (unknown, never a problem)
export const feedsTone = (n?: number | null) => (n ? 'ok' : 'unknown');
// a member that waits for a person to approve it
export { clusterPending as memberPending } from './flows/states.ts';
// the joined clusters a producer may act on: the hub and each approved member, once
export function joinedClusterNames(l: { hub?: { name?: string }; clusters?: { name?: string; uid: string; state?: string }[] | null } | null | undefined): string[] | null {
  if (!l) return null;
  return [...new Set([l.hub?.name, ...(l.clusters ?? []).filter(clusterJoined).map((c) => c.name || c.uid)].filter((x): x is string => !!x))];
}
// the members a producer is missing on
export const missingOn = (d: { clusters?: { member: string; state: string }[] | null } | null | undefined) => (d?.clusters ?? []).filter(isMissing).map((c) => c.member);
// a producer's state on one member is missing
export const isMissing = (c: { state: string }) => is('producerCluster.state', c.state, 'missing');

// the registered facts: count.sources.fleet and count.clusters.fleet (data/figures.ts FIGURES) are these selectors' figures
