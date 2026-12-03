/**
 * The cluster page's model (#600 P22): which cluster a route names, its state as a
 * status part and its targets rolled up by namespace, worst first. Pure, so the page
 * and its tests read the same.
 */
import { complianceState, type PartState } from './status.ts';
import { clusterWord, type ClusterSummary } from './clusters.ts';

/** findCluster resolves a route's name: a cluster UID first, then a display name. */
export function findCluster<T extends { id?: string; name?: string; uid?: string }>(list: T[] | null | undefined, name: string): T | undefined {
  const l = list ?? [];
  return l.find((c) => (c.id ?? c.uid) === name) ?? l.find((c) => c.name === name);
}

/** clusterState is the cluster's one state: complete ok, partial warn, unreachable err; stale and any access mark unknown. */
export function clusterState(c: ClusterSummary | undefined): PartState {
  if (!c) return 'unknown';
  const w = clusterWord(c);
  return w === 'complete' ? 'ok' : w === 'partial' ? 'warn' : w === 'unreachable' ? 'err' : 'unknown';
}

const RANK: Record<PartState, number> = { err: 0, warn: 1, unknown: 2, ok: 3 };

export interface NamespaceRollup { namespace: string; total: number; counts: Record<PartState, number>; state: PartState }

/** namespaceRollup groups targets by namespace (their scope), each with its counts per state, worst namespace first. */
export function namespaceRollup(targets: { scope?: string; status?: string; stale?: boolean }[]): NamespaceRollup[] {
  const m = new Map<string, NamespaceRollup>();
  for (const t of targets) {
    const ns = t.scope || '(no namespace)';
    const r = m.get(ns) ?? { namespace: ns, total: 0, counts: { ok: 0, warn: 0, err: 0, unknown: 0 }, state: 'ok' as PartState };
    const s = t.stale ? 'unknown' : complianceState(t.status);
    r.total++;
    r.counts[s]++;
    if (RANK[s] < RANK[r.state]) r.state = s;
    m.set(ns, r);
  }
  return [...m.values()].sort((a, b) => RANK[a.state] - RANK[b.state] || b.counts[b.state] - a.counts[a.state] || b.total - a.total || a.namespace.localeCompare(b.namespace));
}
