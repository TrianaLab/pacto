/**
 * The Data sources diagram (#600 P31, amendment 26h): Pacto in the centre and what it
 * reads around it, grouped by role. A node is a source KIND with every instance of it
 * (several clusters, two trace backends); a role with no source is not drawn, so the page
 * shows only what this installation reads. Status and last read come from the sources
 * themselves (meta.sources); nothing here is estimated.
 */
import type { components } from './generated/schema';

type SourceState = components['schemas']['Fleet.SourceState'];
type ClusterSummary = components['schemas']['Fleet.ClusterSummary'];

export type Tone = 'ok' | 'warn' | 'err' | 'unknown';

/** The roles, in reading order; a kind no role names lands in Other. */
export const SOURCE_ROLES: { key: string; label: string; kinds: string[] }[] = [
  { key: 'clusters', label: 'Clusters', kinds: ['kubernetes', 'kubernetes-workloads', 'kubernetes-linked', 'member-links', 'target-snapshot', 'target-state', 'detection', 'local'] },
  { key: 'registry', label: 'Registry', kinds: ['oci', 'registry', 'cache', 'index', 'catalog'] },
  { key: 'portals', label: 'Portals', kinds: ['backstage-catalog'] },
  { key: 'provisioning', label: 'Provisioning', kinds: ['crossplane'] },
  { key: 'inventory', label: 'Inventory', kinds: ['terraform', 'aws-resource-explorer', 'gcp-cloud-asset', 'azure-resource-graph'] },
  { key: 'observability', label: 'Observability', kinds: ['mesh', 'traces', 'otlp-receiver', 'mira', 'observation'] },
  { key: 'evidence', label: 'Evidence', kinds: ['evidence-http'] },
];

const RANK: Record<string, number> = { available: 0, stale: 1, partial: 1, unavailable: 2 };

/** toneOf is a source status as a tone: unavailable is an error, stale or partial a warning. */
export function toneOf(status: string | undefined): Tone {
  return status === 'available' ? 'ok' : status === 'unavailable' ? 'err' : status === 'partial' || status === 'stale' ? 'warn' : 'unknown';
}

/** worstStatus is the least healthy of statuses; none is unknown. */
export function worstStatus(statuses: string[]): string {
  return statuses.reduce((w, s) => ((RANK[s] ?? 3) > (RANK[w] ?? -1) ? s : w), '') || 'unknown';
}

export interface KindNode {
  kind: string;
  instances: SourceState[];
  status: string;
  /** The newest successful sync of any instance, or null when none ever synced. */
  lastRead: string | null;
  /** Instances per status, for the node's words: "2 available · 1 partial". */
  counts: { status: string; n: number }[];
}

export interface RoleGroup {
  key: string;
  label: string;
  nodes: KindNode[];
}

function kindNode(kind: string, instances: SourceState[]): KindNode {
  const by = new Map<string, number>();
  for (const s of instances) by.set(s.status, (by.get(s.status) ?? 0) + 1);
  const reads = instances.map((s) => s.lastSuccessfulSync).filter((t): t is string => !!t).sort();
  return {
    kind, instances, status: worstStatus(instances.map((s) => s.status)), lastRead: reads.at(-1) ?? null,
    counts: [...by].sort((a, b) => (RANK[b[0]] ?? 3) - (RANK[a[0]] ?? 3)).map(([status, n]) => ({ status, n })),
  };
}

/** roleGroups groups the sources by role and kind, roles in reading order, kinds by name. */
export function roleGroups(sources: SourceState[]): RoleGroup[] {
  const byKind = new Map<string, SourceState[]>();
  for (const s of sources) byKind.set(s.kind, [...(byKind.get(s.kind) ?? []), s]);
  const roleOf = (k: string) => SOURCE_ROLES.find((r) => r.kinds.includes(k))?.key ?? 'other';
  const roles = [...SOURCE_ROLES, { key: 'other', label: 'Other', kinds: [] }];
  return roles
    .map((r) => ({ key: r.key, label: r.label, nodes: [...byKind].filter(([k]) => roleOf(k) === r.key).sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => kindNode(k, v)) }))
    .filter((g) => g.nodes.length);
}

/**
 * clusterCoverage is what Pacto can see in one cluster: for each role, the worst status
 * of the sources of that role that describe it, or none when no source of the role
 * describes it. A cluster a restricted view cannot read is unknown in every role.
 */
export function clusterCoverage(cluster: ClusterSummary, sources: SourceState[]): { role: string; label: string; status: string }[] {
  const mine = sources.filter((s) => s.cluster?.id && s.cluster.id === cluster.id);
  return SOURCE_ROLES.filter((r) => r.key !== 'registry' && r.key !== 'portals').map((r) => {
    const of = mine.filter((s) => r.kinds.includes(s.kind));
    return { role: r.key, label: r.label, status: cluster.access ? 'unknown' : of.length ? worstStatus(of.map((s) => s.status)) : 'none' };
  });
}

/** The focus of the diagram's zoom, kept in the URL as `focus`: a kind or a cluster. */
export function parseFocus(focus: string): { kind: string } | { cluster: string } | null {
  if (focus.startsWith('kind:')) return { kind: focus.slice(5) };
  if (focus.startsWith('cluster:')) return { cluster: focus.slice(8) };
  return null;
}
