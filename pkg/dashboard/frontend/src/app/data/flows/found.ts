// R7-16 (RC37): what Pacto found running, brought in with one verb per kind from one home. A found cluster is joined on
// Add a cluster, a found source connected on Connect, a found offering or a portal's template offered from Build › The
// catalog, an unclaimed external system owned from its page. Every door that offers to bring one in says FOUND_VERB and
// opens foundHome, so no kind is offered under two verbs (Offer it, Declare, accept) or approved from two pages.
import { detailHref } from '../../kit/kit.ts';
import { clusterJoinHref, DOOR_TITLE } from '../../kit/doors.ts';
export type FoundKind = 'cluster' | 'source' | 'offering' | 'golden path' | 'external system';
export const FOUND_VERB: Record<FoundKind, string> = { cluster: 'Join', source: 'Connect', offering: 'Offer it', 'golden path': 'Save as a golden path' /* R12-30: a portal's template starts services, never offered as an offering */, 'external system': 'Take ownership' };
export function foundHome(kind: FoundKind, name: string): string {
  const n = encodeURIComponent(name);
  return kind === 'cluster' ? clusterJoinHref(name) : kind === 'source' ? `#/build/path/sources/connect?kind=${n}&step=2` : kind === 'offering' ? `#/build/new?goal=offer&step=1&use=${encodeURIComponent('found:' + name)}` : kind === 'golden path' ? `#/build/new?goal=golden-path&step=1&use=${n}` : detailHref('ext', name);
}

// R8-20 (RC37): what Pacto found is listed once. The create flow's Found lists the releases that run; every other offering
// Pacto found is brought in from The catalog, and how many is the served offerings.found (pkg/facts, the found offerings no
// pending draft proposes yet; convergence round 4, item 9), the very figure The catalog's Bring in draws, never counted here.

// R9-24 (RC37): one status of a found offering, said alike wherever it is listed (The catalog, Advanced, the service
// builder's Add list): proposed and waiting, else where it was found (a resource type Crossplane defines, or a release that runs),
// not offered yet. Never two words for one state.
export const PROPOSED = 'proposed, not published';
export function foundSaid(o: { n: string; xrd: boolean; producer?: string; summary?: string }, waiting: ReadonlyMap<string, string> = new Map()): string {
  const w = waiting.get(o.n);
  if (w) return `${PROPOSED}: it ${w}`;
  // the producer is named by its kind of producer, never its installation id (crossplane-5b0c…)
  const where = o.xrd ? 'defined by Crossplane in your clusters' : 'found running'; // plain words: no kind, producer or XRD on a page a newcomer reads
  return `${o.summary ? `${o.summary}: ` : ''}${where}, not offered yet`;
}

// R13-32 (RC37): the one door that imports another installation's catalog (Build › The catalog › Add to the catalog from a
// reference › Import a catalog). Every page that tells a person to import one (Share a catalog, the offer wizard's starters)
// names and links this door, never a path of its own.
export const IMPORT_DOOR = { href: '#/build/catalog?import=catalog', said: `Build › ${DOOR_TITLE.catalog} › Import a catalog` } as const;
