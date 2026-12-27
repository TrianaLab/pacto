// The finding catalog (#600 M15o): the drill key of every attention item and its finding family. Pure, so the data
// layer, the drill and the browser checks share one list.
import type { ProductAttentionList } from '../../../lib/api.ts';
import { wordOf, valuesOf } from '../states.ts';
type AttItem = NonNullable<ProductAttentionList['items']>[number];
// dimOf: the dimension of a finding, as the drill keys name it (checks:<service>:<dimension>), as the server says it
// (pkg/facts States attention.dimension, RC06); a category it does not list is its own dimension
export const dimOf = (category?: string) => wordOf('attention.dimension', category, category ?? '');
// checkName: a dimension's check, the same name on every page (Readiness, Dependencies in range), as the server names the
// check of a category of that dimension (attention.check); a dimension the server does not name reads its own name
export const checkName = (dim: string) => wordOf('attention.check', valuesOf('attention.check').find((c) => dimOf(c) === dim), dim);
// keyName: the service a fleet service key names. A key in a domain names its domain first, each part escaped
// (registry.pacto.demo%2Fstory/orders); every page names the service by its name (orders), as Home and its address do.
// ponytail: two domains that both hold an orders read as one name here; carry the domain when the fleet holds such a pair
export const keyName = (key: string) => key.slice(key.indexOf('/') + 1).replace(/%2F/g, '/').replace(/%25/g, '%');
// svcOf: the service an item is about, by name, for every subject and drill key the dashboard writes
export const svcOf = (it: AttItem) => { const k = it.service || it.entity?.parentService; return k ? keyName(k) : it.entity?.label || it.label; };
// entPk: the Fix key of an entity's findings (ent:<kind>:<key>) for a page that holds the entity but no item of it (its cause
// link), escaped as the server escapes it (pkg/fleet fixKey: every byte but letters, digits and -_.~), so it is the key
// the item carries
export const entPk = (kind: string, key: string) => `ent:${kind}:${encodeURIComponent(key).replace(/[!'()*]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`)}`;
// drillKey: the drill key of a service's findings (checks:<service>[:<dimension>], the dimension as dimOf names it), the
// grammar the server's Fix key (pkg/fleet fixKey) writes for a service's finding: a page that names a service's findings
// with no attention item of them (a status tile, a palette entry, a blocked Stage) builds its key here, never by hand
export const drillKey = (svc: string, dim?: string) => `checks:${svc}${dim ? `:${dim}` : ''}`;
// rangeKey: the drill key of a service's dependencies outside their range (range:<service>, the server's Fix key of an
// out-of-range finding), naming one dependency when the page knows which (range:<service>:<dependency>)
export const rangeKey = (svc: string, dep?: string) => `range:${svc}${dep ? `:${dep}` : ''}`;
// parseDrill: what a drill or Fix key names, the one reader of the grammar: its type (checks, range, ent, or a drill alias
// such as undecl and gap), its service and dimension, or the entity of an ent: key (its key unescaped)
export function parseDrill(key: string): { type: string; svc: string; dim: string; ent?: { kind: string; key: string } } {
  const [type = '', a = '', b = ''] = key.split(':');
  if (type === 'ent') return { type, svc: '', dim: '', ...(a && b ? { ent: { kind: a, key: decodeURIComponent(b) } } : {}) };
  return { type, svc: a, dim: b };
}
// itemPk: the key of the Fix an item is part of, as the server serves it (AttentionItem.fixKey, the one key todo.fix names
// its rows by, RC02): never worked out here
export const itemPk = (it: AttItem) => it.fixKey;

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
// familyOf: the family a category's cause is told under, as the server says it (pkg/facts States attention.family, RC06);
// a category it does not list is a knowledge gap
export const familyOf = (category?: string): Family => wordOf('attention.family', category, 'knowledge') as Family;
// CATEGORIES: every attention category the server words
export const CATEGORIES = valuesOf('attention.family');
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
export const findingName = (it: Pick<AttItem, 'category' | 'summary' | 'label'>) => (it.category === 'non-compliant' ? `${wordOf('attention.check', 'non-compliant')} fails` : it.summary || it.label);
// readinessScore: the score and minimum a readiness finding's reason states (pkg/fleet status.go words it "readiness scores
// 50, below its minimum of 80"), so the drill says "50 of 80" and never only "no"; null when the reason states none
export const readinessScore = (it: Pick<AttItem, 'reason'>): [number, number] | null => { const m = (it.reason ?? '').match(/scores (\d+),[^.;]*?minimum of (\d+)/); return m ? [+m[1], +m[2]] : null; };
