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

// R8-20 (RC37): what Pacto found is listed once. The create flow's Found lists the releases that run; every other offering
// Pacto found (a kind a producer defines, an offering a running release is inferred as) is brought in from The catalog,
// counted without the ones Found already lists, and said with where each was found
export function bringInRest<T extends { n: string; xrd: boolean; producer?: string }>(listed: readonly { id: string }[], inferred: readonly T[]): { rows: T[]; total: number; said: string } {
  const rows = inferred.filter((o) => !listed.some((f) => f.id === o.n));
  const made = rows.filter((o) => o.xrd).length, ran = rows.length - made;
  const from = [made ? `${made} ${made === 1 ? 'kind' : 'kinds'} a producer such as Crossplane defines` : '', ran ? `${ran} found running` : ''].filter(Boolean).join(' and ');
  const said = !rows.length ? '' : `${rows.length === 1 ? '1 other offering' : `${rows.length} other offerings`} Pacto found (${from}) ${rows.length === 1 ? 'is' : 'are'} brought in from The catalog`;
  return { rows, total: rows.length, said };
}
