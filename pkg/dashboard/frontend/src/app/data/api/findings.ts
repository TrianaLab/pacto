// The finding catalog (#600 M15o): the drill key of every attention item and its finding family. Pure, so the data
// layer, the drill and the browser checks share one list.
import type { ProductAttentionList } from '../../../lib/api.ts';
type AttItem = NonNullable<ProductAttentionList['items']>[number];
// the dimension of a finding, as the drill keys name it (checks:<service>:<dimension>)
export const DIM: Record<string, [dim: string, label: string]> = {
  'non-compliant': ['runtime', 'Runtime conforms'], invalid: ['contract', 'Contract valid'], health: ['health', 'Health'], 'out-of-range': ['deps', 'Dependencies in range'],
  undeclared: ['deps', 'Dependencies in range'], unresolved: ['deps', 'Dependencies in range'], readiness: ['readiness', 'Readiness'], knowledge: ['knowledge', 'Contract complete'],
  stale: ['evidence', 'Evidence current'], unknown: ['evidence', 'Evidence current'], unowned: ['owner', 'Owned'], cluster: ['cluster', 'Cluster reachable'],
  lifecycle: ['lifecycle', 'Lifecycle'], 'golden-path': ['template', 'Golden path current'], provisioning: ['provisioning', 'Provisioned'], 'cross-environment': ['environments', 'Environments agree'],
  vulnerability: ['security', 'No vulnerability at or above the gate floor'],
};
// keyName: the service a fleet service key names. A key in a domain names its domain first, each part escaped
// (registry.pacto.demo%2Fstory/orders); every page names the service by its name (orders), as Home and its address do.
// ponytail: two domains that both hold an orders read as one name here; carry the domain when the fleet holds such a pair
export const keyName = (key: string) => key.slice(key.indexOf('/') + 1).replace(/%2F/g, '/').replace(/%25/g, '%');
// svcOf: the service an item is about, by name, for every subject and drill key the dashboard writes
export const svcOf = (it: AttItem) => { const k = it.service || it.entity?.parentService; return k ? keyName(k) : it.entity?.label || it.label; };
// an item about an entity that is no service (an external system, a source, a cluster) opens a drill keyed by its kind
// and key (ent:<kind>:<key>), so its findings are read by that key and never matched by a name another entity shares
const SVC_KINDS = new Set(['service', 'target', 'revision']);
export const entPk = (kind: string, key: string) => `ent:${kind}:${encodeURIComponent(key)}`;
export const itemPk = (it: AttItem) => (!it.service && it.entity?.kind && !SVC_KINDS.has(it.entity.kind) ? entPk(it.entity.kind, it.entity.key)
  : it.category === 'out-of-range' ? `range:${svcOf(it)}` : `checks:${svcOf(it)}:${(DIM[it.category] ?? [it.category])[0]}`);

// the page an item's name opens: the entity it is about when that is no service (an external system, a source, a cluster,
// an offering), else its service; one map, so Home's rows, the queue and entity pages link a name the same way
const KIND_PAGE: Record<string, string> = { external: 'externals', source: 'sources', cluster: 'clusters', offering: 'offerings', owner: 'teams', domain: 'domains' };
export const itemHref = (it: AttItem) => {
  const pg = !it.service && it.entity?.kind ? KIND_PAGE[it.entity.kind] : undefined;
  const name = pg ? (it.entity!.key.includes(':') ? it.entity!.key.slice(it.entity!.key.indexOf(':') + 1) : it.entity!.key) || it.entity!.label : svcOf(it);
  return `#/${pg ?? 'services'}/${encodeURIComponent(name ?? '')}`;
};

export type Family = 'lifecycle' | 'range' | 'ownership' | 'compliance' | 'readiness' | 'health' | 'evidence' | 'knowledge' | 'cluster' | 'delivery' | 'security';

// the finding catalog: every attention category the server sends (ProductAttentionItem.category) and its family
export const FAMILY: Record<AttItem['category'], Family> = {
  lifecycle: 'lifecycle', 'out-of-range': 'range', undeclared: 'range', unresolved: 'range',
  unowned: 'ownership', 'non-compliant': 'compliance', invalid: 'compliance', 'cross-environment': 'compliance',
  readiness: 'readiness', health: 'health', stale: 'evidence', unknown: 'evidence', knowledge: 'knowledge',
  cluster: 'cluster', provisioning: 'delivery', 'golden-path': 'delivery', adoption: 'delivery', vulnerability: 'security',
};
// what each family is about, in a reader's words: the heading over the cause
export const FAMILY_TITLE: Record<Family, string> = {
  lifecycle: 'A provider it uses is being retired', range: 'A dependency does not fit', ownership: 'Nobody owns it',
  compliance: 'What runs or what is declared is wrong', readiness: 'It is not ready for production', health: 'Its health check fails',
  evidence: 'Pacto cannot confirm it', knowledge: 'Its contract leaves something out', cluster: 'A cluster needs attention', delivery: 'Its delivery needs attention',
  security: 'It runs a version with an open vulnerability',
};
// findingKey: one finding among its service's findings, as a Why? names it (?dk=) so the drill opens that finding and not
// the worst of its dimension (cold test minor 2): its code, the provider it is about and the environment it was seen in
export const findingKey = (it: Pick<AttItem, 'code' | 'provider' | 'entity'>) => [it.code, it.provider?.label, it.entity?.environment].filter(Boolean).join(':');
// findingName (R5-15, RC21): one name per problem on every surface (the drill's box, its cause, the to-do row): a target's
// confirmed drift is the check it fails ("Runtime conforms"), never also "Operational target has confirmed drift" or its
// code; any other finding is named by its summary
export const findingName = (it: Pick<AttItem, 'category' | 'summary' | 'label'>) => (it.category === 'non-compliant' ? `${DIM['non-compliant'][1]} fails` : it.summary || it.label);
// readinessScore: the score and minimum a readiness finding's reason states (pkg/fleet status.go words it "readiness scores
// 50, below its minimum of 80"), so the drill says "50 of 80" and never only "no"; null when the reason states none
export const readinessScore = (it: Pick<AttItem, 'reason'>): [number, number] | null => { const m = (it.reason ?? '').match(/scores (\d+),[^.;]*?minimum of (\d+)/); return m ? [+m[1], +m[2]] : null; };
