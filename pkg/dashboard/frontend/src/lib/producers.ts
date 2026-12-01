// What makes the offerings (515-S5b), as words the Data sources and offering pages show:
// a producer's state per cluster, what installing it takes at this installation's level,
// its cloud identity and the producer an offering names per environment. The data is
// GET /api/block/get: detail install for a producer (api.blockInstall), detail schema
// for an offering's field help (api.blockSchemaFields) and the summary for an offering's
// producers (api.blockGet); the #600 port draws it. The UI word is "what makes it";
// "producer" stays the word of the commands it prints.
import type { BlockDetail, InstallDetail } from './api.ts';
import { shortDigest } from './format.ts';

type Cluster = NonNullable<InstallDetail['clusters']>[number];
type Identity = NonNullable<Cluster['identity']>;

/** The block's title on Data sources and the offering page. */
export const PRODUCERS_TITLE = 'What makes it';

const STATE_WORDS: Record<Cluster['state'], string> = { installed: 'installed', missing: 'missing', unread: 'not read' };

/** stateChip is a producer's state on one cluster as a named chip: "eu-prod: missing".
 *  An unread inventory is "not read", never installed. */
export function stateChip(c: Cluster): string {
  return `${c.member}: ${STATE_WORDS[c.state]}`;
}

/** installText is what installing d on c takes at d's level: the installer applies a published
 *  producer (platform), a person applies the manifests (govern), an agent follows the prompt
 *  (observe). It never names a credential: the cluster's own credentials stay with the person. */
export function installText(d: InstallDetail, c: Cluster): string {
  switch (d.level) {
    case 'platform':
      return `Once ${d.name} ${d.version} is published the producer installer installs it on ${c.member}; plan it with pacto block plan producer/${d.name}`;
    case 'govern':
      return `Apply the manifests this prints on ${c.member} with that cluster's own credentials: ${c.next}`;
    default:
      return c.prompt;
  }
}

/** identityLine is who the provider runs as on a cluster: cloud, source and principal. */
export function identityLine(id: Identity): string {
  return [id.cloud, id.source, id.principal].filter(Boolean).join(' ');
}

/** policyState says whether a policy was generated: what was not read fails the check closed. */
export function policyState(id: Identity): string {
  return id.unknown?.length
    ? `No policy: ${id.unknown.join(' and ')} was not read, so the check fails`
    : 'Generated from the offerings that use it';
}

/** refLabel is a pinned producer ref as "name version · digest", the digest shortened. */
export function refLabel(ref: string): string {
  const [repo, digest = ''] = ref.split('@');
  const name = repo.slice(repo.lastIndexOf('/') + 1).replace(':', ' ');
  return digest ? `${name} · ${shortDigest(digest)}` : name;
}

/** offeringProducers is the producer an offering names per environment, as labels, from its
 *  summary; a producer a detection observed reads for every environment. Empty when it names none. */
export function offeringProducers(b: BlockDetail): { environment: string; label: string; ref: string }[] {
  return (b.requires ?? [])
    .filter((r) => r.kind === 'producer')
    .flatMap((r) => (r.environments?.length ? r.environments : ['every environment']).map((environment) =>
      ({ environment, label: r.ref ? refLabel(r.ref) : `${r.name} (observed)`, ref: r.ref ?? '' })));
}

/** rendersOnWords is where an offering's claims render, in words. */
export function rendersOnWords(r: string | undefined): string {
  return r === 'control-plane' ? 'renders on the control plane' : 'renders on the workload cluster';
}
