// The applier sources the Connect form reads (unified audit round 9, R9-07): which published applier sources (Argo CD,
// Flux) claim a cluster, so the form can say which ones Pacto cannot place. Whether a new applier overlaps one is the
// server's rule alone (pkg/block/source.go CheckSource, ApplierOverlap), which the form shows through its field check
// (R15-forms): no copy of it lives here. An applier Pacto only detected on a cluster (the installation's own Argo CD)
// claims no namespace: it is no source block, the server never counts it. Pure.
export const APPLIERS = ['argocd', 'flux'] as const;
// Claim: one published applier source, by its block name, its type and the cluster and namespace its values name
export type Claim = { n: string; kind: string; cluster: string; ns: string };
type Block = { name: string; values?: Record<string, unknown> | null };
const str = (v: unknown) => (typeof v === 'string' ? v : '');

// claimsOf: the applier claims of the published source blocks (kind source)
export function claimsOf(blocks: readonly Block[]): Claim[] {
  return blocks.flatMap((b) => {
    const v = b.values ?? {}, kind = str(v.type);
    return (APPLIERS as readonly string[]).includes(kind) ? [{ n: b.name, kind, cluster: str(v.cluster) || str(v.member), ns: str(v.namespace) }] : [];
  });
}
// unplacedSaid: the appliers whose cluster Pacto cannot read (a source naming no cluster, or one only detected with none),
// said beside the scope so the person knows why none refuses it: what Pacto cannot observe is no overlap, never a
// contradiction (the compliance model's rule); '' when every applier is placed
export const unplacedSaid = (claims: readonly Claim[], detected: readonly { n: string; clusters: readonly string[] }[], self = '') =>
  [...new Set([...claims.filter((c) => !c.cluster).map((c) => c.n), ...detected.filter((d) => !d.clusters.length).map((d) => d.n)])].filter((n) => n !== self).map((n) => `${n}: cluster unknown, not counted as overlapping`).join('; ');
