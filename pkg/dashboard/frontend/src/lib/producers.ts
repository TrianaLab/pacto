// What makes the offerings (515-S5b), as words the Data sources and offering pages show:
// a producer's state per cluster, what installing it takes at this installation's
// level and the producer an offering names per environment. The data is /api/fleet/producers
// (api.fleetProducers); the #600 port draws it. The UI word is "what makes it";
// "producer" stays the word of the commands it prints.
import type { ProducerList } from './api.ts';
import { shortDigest } from './format.ts';

type Producer = NonNullable<ProducerList['producers']>[number];
type Cluster = NonNullable<Producer['clusters']>[number];
type Identity = NonNullable<Cluster['identity']>;

/** The block's title on Data sources and the offering page. */
export const PRODUCERS_TITLE = 'What makes it';

const STATE_WORDS: Record<Cluster['state'], string> = { installed: 'installed', missing: 'missing', unread: 'not read' };

/** stateChip is a producer's state on one cluster as a named chip: "eu-prod: missing, needed".
 *  An unread inventory is "not read", never installed. */
export function stateChip(c: Cluster): string {
  const needed = c.needed && c.state !== 'installed' ? ', needed' : '';
  return `${c.member}: ${STATE_WORDS[c.state]}${needed}`;
}

/** installText is what installing p on c takes at level: the installer applies a published
 *  producer (platform), a person applies the manifests (govern), an agent follows the prompt
 *  (observe). It never names a credential: the cluster's own credentials stay with the person. */
export function installText(level: ProducerList['level'], p: Producer, c: Cluster): string {
  switch (level) {
    case 'platform':
      return `Once ${p.name} ${p.version} is published the producer installer installs it on ${c.member}; plan it with pacto block plan producer/${p.name}`;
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

/** policyState says whether a policy was generated: unknown kinds fail the check closed. */
export function policyState(id: Identity): string {
  return id.unknown?.length
    ? `No policy: no action row for ${id.unknown.join(' and ')}, so the check fails`
    : 'Generated from the offerings that use it';
}

/** refLabel is a pinned producer ref as "name version · digest", the digest shortened. */
export function refLabel(ref: string): string {
  const [repo, digest = ''] = ref.split('@');
  const name = repo.slice(repo.lastIndexOf('/') + 1).replace(':', ' ');
  return digest ? `${name} · ${shortDigest(digest)}` : name;
}

/** offeringProducers is the producer an offering names per environment, as labels;
 *  empty when it names none. */
export function offeringProducers(list: ProducerList, offering: string): { environment: string; label: string; ref: string }[] {
  const o = list.offerings?.find((x) => x.offering === offering);
  return (o?.producers ?? []).map((e) => ({ environment: e.environment, label: refLabel(e.producer), ref: e.producer }));
}

/** rendersOnWords is where an offering's claims render, in words. */
export function rendersOnWords(r: string): string {
  return r === 'control-plane' ? 'renders on the control plane' : 'renders on the workload cluster';
}
