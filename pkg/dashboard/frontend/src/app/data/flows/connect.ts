// The Connect form's one applier predicate (unified audit round 9, R9-07, RC05): which cluster and namespace a new
// delivery applier (Argo CD, Flux) may claim, against the applier sources already published, by the server's own rule
// (pkg/block/source.go claimsSame): two applier sources overlap when they name the same cluster and the same namespace,
// or one of them names every namespace ('*'). An applier Pacto only detected on a cluster (the installation's own Argo
// CD) claims no namespace: it is no source block, the server never counts it, so the form never refuses a scope for it.
// Connect reads this for its field message, its default scope, its scope choices and the link to the source that holds
// a scope; pure.
import { hrefFor } from '../../router.ts';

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
// claimsSame: the server's rule, the same cluster and the same namespace, or every namespace on either side
export const claimsSame = (a: Pick<Claim, 'cluster' | 'ns'>, cluster: string, ns: string) => a.cluster === cluster && (a.ns === ns || a.ns === '*' || ns === '*');

// overlapOf: the applier source already claiming where an applier connection of kind would, null when none (self: the
// source being edited, which never overlaps itself)
export function overlapOf(kind: string, cluster: string, ns: string, claims: readonly Claim[], self = ''): Claim | null {
  if (!(APPLIERS as readonly string[]).includes(kind)) return null;
  return claims.find((c) => c.n !== self && claimsSame(c, cluster, ns)) ?? null;
}
// freeScope: the first cluster and namespace the connection may claim, trying the wanted namespace on every cluster, then
// every namespace listed on the wanted cluster first: the form opens on a free choice, never on a refusal it picked; the
// first cluster and the wanted namespace when every pair is held
export function freeScope(kind: string, clusters: readonly string[], nss: readonly string[], want: { cluster?: string; ns: string }, claims: readonly Claim[], self = ''): { cluster: string; ns: string } {
  const cls = want.cluster ? [want.cluster, ...clusters.filter((c) => c !== want.cluster)] : [...clusters];
  for (const ns of [want.ns, ...nss.filter((n) => n !== want.ns)]) for (const c of cls) if (!overlapOf(kind, c, ns, claims, self)) return { cluster: c, ns };
  return { cluster: cls[0] ?? '', ns: want.ns };
}
// takenIn: the namespaces of cluster that the connection may not claim, for the scope's choice list (each is marked taken
// before it is picked)
export const takenIn = (kind: string, cluster: string, nss: readonly string[], claims: readonly Claim[], self = '') => nss.filter((ns) => !!overlapOf(kind, cluster, ns, claims, self));
// unplacedSaid: the appliers whose cluster Pacto cannot read (a source naming no cluster, or one only detected with none),
// said beside the scope so the person knows why none refuses it: what Pacto cannot observe is no overlap, never a
// contradiction (the compliance model's rule); '' when every applier is placed
export const unplacedSaid = (claims: readonly Claim[], detected: readonly { n: string; clusters: readonly string[] }[], self = '') =>
  [...new Set([...claims.filter((c) => !c.cluster).map((c) => c.n), ...detected.filter((d) => !d.clusters.length).map((d) => d.n)])].filter((n) => n !== self).map((n) => `${n}: cluster unknown, not counted as overlapping`).join('; ');
// overlapSaid: the refusal beside the scope, naming the source that claims it, with where to edit it
export const overlapSaid = (o: Claim, cluster: string, ns: string) => `${o.n} already applies on cluster ${cluster}${o.ns === '*' ? ' in every namespace' : `, namespace ${o.ns}`}${ns === '*' && o.ns !== '*' ? ', so this one cannot claim every namespace there' : ''}: one applier per cluster and namespace. Pick another cluster or namespace, or edit ${o.n}.`;
// editHref: the Connect form opened on the source that holds the scope, as Data sources' Fix opens it
export const editHref = (o: Claim) => hrefFor('/sources/connect', { kind: o.kind, step: 2, name: o.n, edit: 1 });
