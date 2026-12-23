// R7-16 (RC37): what Pacto found running, brought in with one verb per kind from one home. A found cluster is joined on
// Add a cluster, a found source connected on Connect, a found offering or a portal's template offered from Build › The
// catalog, an unclaimed external system owned from its page. Every door that offers to bring one in says FOUND_VERB and
// opens foundHome, so no kind is offered under two verbs (Offer it, Declare, accept) or approved from two pages.
export type FoundKind = 'cluster' | 'source' | 'offering' | 'golden path' | 'external system';
export const FOUND_VERB: Record<FoundKind, string> = { cluster: 'Join', source: 'Connect', offering: 'Offer it', 'golden path': 'Offer it', 'external system': 'Take ownership' };
export function foundHome(kind: FoundKind, name: string): string {
  const n = encodeURIComponent(name);
  return kind === 'cluster' ? `#/sources/add-cluster?cl=${n}` : kind === 'source' ? `#/sources/connect?kind=${n}&step=2` : kind === 'offering' ? `#/build/offer/${n}?accept=1` : kind === 'golden path' ? `#/build/new?goal=golden-path&step=1&use=${n}` : `#/externals/${n}`;
}
