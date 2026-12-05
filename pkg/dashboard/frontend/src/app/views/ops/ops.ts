// The ops area's logic (#600, phase M9): helpers the Metrics, run records, Audit log and Data sources pages share.
import type { components } from '../../../lib/generated/schema';
import { withQ } from '../../kit/kit.ts';
export type { Stats, StatsRecords, RunRecord, AuditPage, AuditEvent } from '../../data/api/ops.ts';

type Bucket = components['schemas']['StatsBucket'];

// The label under each bucket, newest last: weeks for weekly buckets, days for daily ones.
export function bucketLabels(B: Bucket[]): string[] {
  const n = B.length;
  const weekly = B.some((b) => b.days >= 7);
  return B.map((_, i) => (weekly ? (i === n - 1 ? 'This week' : `${n - 1 - i}w ago`) : i === n - 1 ? 'Today' : `${n - 1 - i}d ago`));
}

// Seconds as hours, one decimal under ten.
export const hours = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };

// The mockup's ago(): how long since an ISO time, in the largest whole unit.
export function ago(iso?: string, now = Date.now()): string {
  if (!iso) return 'never';
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  return s < 60 ? `${s}s ago` : s < 3600 ? `${Math.floor(s / 60)}m ago` : s < 86400 ? `${Math.floor(s / 3600)}h ago` : `${Math.floor(s / 86400)}d ago`;
}

// A run record's gate verdict as the mockup's status word key.
export const verdictTone = (v?: string) => (v === 'clear' ? 'ok' : v === 'blocked' ? 'err' : 'unknown');

// ── Audit log ──
type Ev = import('../../data/api/ops.ts').AuditEvent;
// What an event is, in words, from its artifact type: the media types Pacto stores, else the media type itself.
const KIND_WORDS: [RegExp, string][] = [[/vnd\.pacto\.bundle/, 'contract'], [/vnd\.pacto\.block\.offering/, 'block · offering'], [/vnd\.pacto\.block\.golden/, 'block · golden path'], [/vnd\.pacto\.block\.ladder/, 'block · ladder'], [/vnd\.pacto\.block\.gate/, 'block · gate'], [/vnd\.pacto\.block\./, 'block'], [/vnd\.pacto\.decision/, 'decision'], [/vnd\.pacto\.conformance/, 'evidence'], [/sigstore/, 'signature'], [/vnd\.pacto\.settings/, 'settings'], [/vnd\.pacto\.source/, 'data source'], [/helm/, 'installation chart'], [/cyclonedx|spdx/, 'SBOM'], [/sarif|vnd\.pacto\.scan|vnd\.osv/, 'scan'], [/openvex/, 'VEX'], [/vnd\.pacto\.run/, 'run record'], [/image\.(manifest|index)|docker\.distribution/, 'image']];
export const kindWord = (mt: string) => KIND_WORDS.find(([re]) => re.test(mt))?.[1] ?? mt;
// The mockup's AUD_ACTS colour groups for the volume strip.
const ACT_GROUP: Record<string, string> = { published: 'pub', signed: 'pub', imported: 'pub', 'evidence recorded': 'pub', proposed: 'pub', exported: 'pub', 'SBOM attached': 'pub', 'scan attached': 'pub', 'VEX recorded': 'pub', approved: 'ok', promoted: 'ok', provisioned: 'ok', 'gate verdict': 'ok', operated: 'ok', 'exception approved': 'ok', held: 'warn', 'changed without a plan': 'warn', 'break-glass requested': 'warn', 'break-glass approved': 'warn', refused: 'err', retired: 'neutral', deleted: 'neutral', 'break-glass revoked': 'neutral', 'break-glass expired': 'neutral' };
// The action ids the registry index writes for vulnerability evidence, in the mockup's words; any other action reads as written.
const ACT_WORDS: Record<string, string> = { sbomAttached: 'SBOM attached', scanAttached: 'scan attached', vexAttached: 'VEX recorded' };
export const actWord = (a?: string) => (a ? ACT_WORDS[a] ?? a : 'stored');
export const actGroup = (a?: string) => ACT_GROUP[actWord(a)] ?? 'neutral';
export const AUD_GROUPS: [string, string][] = [['pub', 'published, signed, imported or evidence'], ['ok', 'approved, promoted or provisioned'], ['warn', 'held'], ['err', 'refused'], ['neutral', 'retired or deleted']];
export const AUD_SIGS: [string, string][] = [['verified', 'verified'], ['unsigned', 'unsigned'], ['invalid', 'invalid'], ['untrusted', 'signer not trusted'], ['dangling', 'dangling (subject missing)'], ['unknown', 'unknown (registry unreachable)']];
export const audWhen = (t: string) => t.slice(0, 16).replace('T', ' ');
export const audIso = (d: Date) => d.toISOString().slice(0, 16);
export const actorShort = (a?: string) => (a || 'unknown').replace(/ on behalf of .*/, '');
export const onBehalf = (a?: string) => (a && / on behalf of /.test(a) ? a.split(' on behalf of ')[1] : '');
// Where an event's object lives on the dashboard: a contract's page, an offering, else the service it is about.
export function audObjHref(e: Ev): string {
  const o = encodeURIComponent(e.object || '');
  if (!e.object) return '#/audit';
  if (/vnd\.pacto\.bundle/.test(e.kind)) return `#/services/${o}/contract`;
  if (/vnd\.pacto\.block\.offering/.test(e.kind)) return `#/offerings/${o}`;
  if (/vnd\.pacto\.settings|helm/.test(e.kind)) return '#/settings';
  // a referrer of a settings declaration (its signature, an approval) is a record of the Audit log, not of the page
  if (/(^|\/)pacto-settings$/.test(e.repository)) return withQ('#/audit', { view: 'chain', focus: e.digest });
  if (/vnd\.pacto\.source/.test(e.kind)) return `#/sources/${o}`;
  return `#/services/${o}`;
}
// The mockup's chain objects: per registry repository and object, its revisions (events with no subject) oldest first and
// its referrers, newest object first. The Audit log's Chain view draws them all; an entity's Audit log draws the first.
export type ChainObj = { k: string; name: string; reg: string; kind: string; subj: Ev[]; refs: Ev[]; last: string };
export function chainObjs(events: Ev[]): ChainObj[] {
  const by = new Map<string, ChainObj>();
  for (const e of [...events].sort((a, b) => a.time.localeCompare(b.time))) {
    const k = `${e.registry}/${e.repository}|${e.object || ''}`;
    const o = by.get(k) ?? by.set(k, { k, name: e.object || e.repository, reg: `${e.registry}/${e.repository}`, kind: '', subj: [], refs: [], last: '' }).get(k)!;
    (e.subject ? o.refs : o.subj).push(e);
    if (!e.subject && !o.kind) o.kind = kindWord(e.kind);
    o.last = e.time;
  }
  return [...by.values()].sort((a, b) => b.last.localeCompare(a.last));
}
// The status word of an event's signature, as the mockup's audSig().
export function audSigOf(e: Ev): [tone: string, word: string] {
  if (e.dangling) return ['err', 'dangling: the subject is not in its repository'];
  if (e.verdict === 'verified') return ['ok', `verified by ${/^(repo|project_path):/.test(e.actor || '') ? e.actor : 'keyless ' + actorShort(e.actor)}`];
  if (e.verdict === 'unsigned') return ['unknown', 'unsigned'];
  if (e.verdict === 'untrusted') return ['warn', 'signed, but the signer is not a trusted publisher'];
  if (e.verdict === 'invalid') return ['err', 'invalid: the signature does not match the content'];
  return ['unknown', 'unknown: Pacto could not check the signature'];
}
// The export's file name from the filters, as the mockup's audFile().
export function audFile(p: URLSearchParams, ext: string, now = new Date()): string {
  const slug = (x: string) => x.toLowerCase().replace(/^agent:/, 'agent-').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 24);
  const lst = (k: string, n: string, f = slug) => { const v = (p.get(k) || '').split(',').filter(Boolean); return v.length ? `${n}-${v.map(f).join('+')}` : ''; };
  const s = (p.get('q') || '').trim();
  const parts = [lst('reg', 'registry', (r) => slug(r.split(/[./]/)[0])), lst('type', 'type'), lst('act', 'action'), lst('actor', 'actor'), lst('obj', 'object'), lst('sig', 'signature'), s && `match-${slug(s)}`].filter(Boolean);
  return `pacto-audit_${parts.concat([audIso(now).slice(0, 10)]).join('_')}.${ext}`;
}

// ── Data sources ──
type SrcData = Awaited<ReturnType<typeof import('../../data/api/ops.ts').readSources>>;
type Caps = import('../../../lib/generated/schema').components['schemas']['CapabilitiesOutputBody'];
// One instance of a kind of source: its name, where it reads, what it covers, its state and when it last answered.
export type SrcInst = { n: string; ep: string; scope: string[]; st: 'ok' | 'partial' | 'unknown' | 'found' | 'none'; miss?: string; read?: string; prov?: string; why?: string; cl?: string };
// A node of the map is a kind with its instances.
export type SrcKind = { id: string; t: string; g: string; I: SrcInst[]; pc?: boolean };
// The mockup's SRC_GROUPS: each role and the kinds it holds.
export const SRC_GROUPS: [gid: string, title: string, ids: string[]][] = [['clu', 'Clusters', ['k8s']], ['reg', 'Registry', ['oci']], ['ci', 'CI', ['ci']], ['dlv', 'Delivery', ['flux', 'argocd']], ['por', 'Portals', ['backstage']], ['prv', 'Provisioning', ['crossplane']], ['inv', 'Inventory', ['tfstate', 'cloud']], ['obs', 'Observability', ['traces', 'opencost']], ['ins', 'Pacto installations', ['pacto']]];
// Which snapshot source kinds each node reads.
const KIND_OF: Record<string, string> = { kubernetes: 'k8s', 'kubernetes-workloads': 'k8s', 'kubernetes-linked': 'k8s', mesh: 'k8s', observation: 'k8s', 'target-snapshot': 'k8s', detection: 'k8s', oci: 'oci', local: 'oci', 'evidence-http': 'oci', 'backstage-catalog': 'backstage', traces: 'traces', 'otlp-receiver': 'traces', opencost: 'opencost' };
// The tools installed per cluster (the mockup's SRC_PERCL).
const PERCL = ['opencost'];
const SRC_META: Record<string, [string, string]> = { k8s: ['Kubernetes cluster', 'workloads, mesh edges and egress'], oci: ['Registry (OCI)', 'contracts, blocks and evidence'], ci: ['CI', 'a plan and a publish on every push'], argocd: ['Argo CD', 'what it applies, and candidate clusters'], flux: ['Flux', 'what a Stage applies'], backstage: ['Backstage', 'catalog links and inferred owners'], crossplane: ['Crossplane', 'offerings created as cloud resources'], tfstate: ['Terraform state', 'managed cloud resources and their owners'], cloud: ['Cloud inventory', 'resources no contract declares'], traces: ['Traces', 'observed calls between services'], opencost: ['OpenCost', 'cost per namespace, workload and label'], pacto: ['Pacto installations', 'other installations read into this one'] };
const stOf = (s: string): SrcInst['st'] => (s === 'available' ? 'ok' : s === 'partial' || s === 'stale' ? 'partial' : 'unknown');
export function srcModel(d: SrcData): SrcKind[] {
  const caps = d.caps as Caps | null;
  const I: Record<string, SrcInst[]> = {};
  const add = (id: string, x: SrcInst) => (I[id] ??= []).push(x);
  for (const s of d.providers.meta.sources ?? []) {
    const id = KIND_OF[s.kind];
    if (id) add(id, { n: s.id, ep: s.ref || s.kind, scope: [s.kind + (s.namespaces?.length ? ` in ${s.namespaces.join(', ')}` : '')], st: stOf(s.status), miss: s.error?.message || (s.status === 'stale' ? 'stale' : undefined), read: s.lastSuccessfulSync, cl: s.cluster?.name || (PERCL.includes(id) ? s.id.split(':')[1] : undefined) });
  }
  // an applier or engine covers the clusters it was detected in; how Pacto detected it is the detail, never the line
  // (catalog-26)
  const where = (id: string) => {
    const c = [...new Set((d.providers.providers ?? []).filter((p) => p.name.toLowerCase() === id && p.cluster).map((p) => `cluster ${p.cluster}`))];
    return c.length ? c : ['the clusters Pacto reads'];
  };
  for (const a of caps?.installation?.delivery?.appliers ?? []) add(a.manager, { n: a.manager, ep: '', scope: where(a.manager), why: a.source || undefined, st: 'ok', prov: `${a.mode}, ${a.provenance}` });
  const pv = caps?.installation?.provisioning;
  if (pv?.engine) add(pv.engine, { n: pv.engine, ep: '', scope: where(pv.engine), why: pv.source || undefined, st: 'ok', prov: pv.provenance, read: pv.asOf || undefined });
  for (const s of d.sources) {
    const id = s.type === 'terraform' ? 'tfstate' : s.type === 'cloud-inventory' ? 'cloud' : '';
    if (id) add(id, { n: s.type, ep: '', scope: [s.cluster ? `cluster ${s.cluster}` : 'the clusters Pacto reads'], prov: s.reason || undefined, st: !s.enabled ? 'none' : s.coverage === 'partial' ? 'partial' : 'ok' });
  }
  // the mockup's SRC_PERCL: a tool installed per cluster (OpenCost) is one instance per joined cluster, installed where a
  // source of it reads that cluster and missing elsewhere; a source of a cluster that has not joined is listed too
  const joined = d.clusters ? [d.clusters.hub.name || 'hub', ...(d.clusters.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name || c.uid)] : [];
  for (const id of PERCL) {
    const on = new Map((I[id] ?? []).map((x) => [x.cl || x.n, x] as const));
    if (!joined.length) continue;
    I[id] = [...new Set([...joined, ...on.keys()])].map((c) => on.get(c) ?? { n: c, ep: '', scope: [`cluster ${c}`], st: 'none' });
  }
  return SRC_GROUPS.flatMap(([, , ids]) => ids).map((id) => ({ id, t: SRC_META[id][0], g: SRC_META[id][1], I: I[id] ?? [], pc: PERCL.includes(id) && !!joined.length }));
}
// The mockup's srcAgg(): a kind's instances in one line, its worst state and its newest read.
export function srcAgg(k: SrcKind) {
  const c = (s: string) => k.I.filter((x) => x.st === s).length;
  const words: [number, string][] = k.pc ? [[c('ok') + c('partial') + c('unknown'), 'installed'], [c('none'), 'missing']] : [[c('ok'), 'connected'], [c('partial'), 'partial'], [c('unknown'), 'Unknown'], [c('none') + c('found'), 'not connected']];
  const worst = c('partial') || (k.pc && c('none')) ? 'warn' : c('unknown') ? 'unknown' : c('ok') ? 'ok' : 'unknown';
  const reads = k.I.map((x) => x.read).filter((x): x is string => !!x).sort();
  return { n: k.I.length, text: words.filter(([v]) => v).map(([v, w]) => `${v} ${w}`).join(' · '), worst, read: reads.at(-1) };
}
export const srcConnected = (K: SrcKind[]) => K.filter((k) => k.I.some((x) => x.st === 'ok' || x.st === 'partial')).length;
export const srcTitle = (k: SrcKind) => (k.pc ? `${k.t} · on ${k.I.filter((x) => x.st !== 'none').length} of ${k.I.length} clusters` : k.I.length > 1 ? `${k.t} · ${k.I.length}` : k.t);
// The mockup's srcSt(): one instance's state in words.
export const srcSt = (s: SrcInst['st'], miss?: string): [string, string] => (s === 'ok' ? ['ok', 'connected'] : s === 'partial' ? ['warn', `partial${miss ? ': ' + miss : ''}`] : s === 'found' ? ['unknown', 'found, not connected'] : s === 'unknown' ? ['unknown', `Unknown: unreachable, as of its last read${miss ? ' (' + miss + ')' : ''}`] : ['unknown', 'not connected']);
// One source of the snapshot by id (the meta's list, else the Kubernetes sources Pacto could not read), the detected
// providers it reported and every limitation it carries.
type SourceState = import('../../data/api/ops.ts').SourceState;
export function sourceOf(d: SrcData, id: string) {
  const P = d.providers;
  const s = (P.meta.sources ?? []).find((x) => x.id === id) ?? (P.notRead ?? []).find((x) => x.id === id);
  if (!s) return null;
  const rows = (P.providers ?? []).filter((r) => r.source === id);
  const lims = [...(P.meta.limitations ?? []), ...rows.flatMap((r) => r.limitations ?? [])].filter((l, i, A) => l.source === id && A.findIndex((x) => x.code === l.code && x.source === l.source && x.message === l.message) === i);
  return { s, rows, lims };
}
// An object as YAML lines: JSON values are valid YAML scalars.
const yamlOf = (o: object) => Object.entries(o).filter(([, v]) => v != null && v !== '').map(([k, v]) => `${k}: ${JSON.stringify(v)}`).join('\n');
// The Code view of a source: its SourceState as the server answered it, read-only. JSON values are valid YAML scalars.
export function sourceCode(s: SourceState) {
  const text = yamlOf(s);
  return { title: `source ${s.id}`, ref: `read-only fleet source ${s.id}`, cmd: 'pacto fleet status --output-format json', mcp: 'pacto_fleet_status', files: [{ name: `${s.id}.yaml`, kind: 'fleet source, read-only', text }] };
}

// The Code view of a Connect form (the mockup's codeFor on #/sources/connect): the source block the form describes, as
// pacto block plan reads it. JSON values are valid YAML scalars.
export function connectCode(kind: string, name: string, values: Record<string, unknown>) {
  const text = `kind: source\nname: ${name}\nvalues:\n${Object.entries(values).map(([k, v]) => `  ${k}: ${JSON.stringify(v)}`).join('\n')}`;
  return { title: `data source ${kind}`, ref: `source/${name}, planned when you review it`, cmd: `pacto block plan source/${name} -o yaml`, mcp: 'pacto_block_plan (kind source), then pacto_block_publish', files: [{ name: 'datasource.yaml', kind: 'declaration', text }] };
}

// ── Connect a data source ──
// The source block each Connect kind publishes (pkg/block/schema/source): its type, the field the Endpoint fills, the scope
// it reads (a joined member, a member cluster, or a cluster and namespace an applier deploys to), whether it can read a
// token from a Secret (required: it must), and its other fields [field, label, example, values key, choices]. Examples
// are placeholders, never values: the reader types every value.
// ep 'account' is a cloud account as provider:account (aws:123456789012), the source's provider and account fields; a field
// marked opt is optional (no required mark, left out when empty).
export type SrcDoc = { type: string; ep?: 'url' | 'ref' | 'issuer' | 'account'; scope?: 'member' | 'cluster' | 'ns'; token?: boolean | 'required'; f: [f: string, label: string, example: string, key: string, opts?: string[] | null, opt?: boolean][] };
export const SRC_DOC: Record<string, SrcDoc> = {
  k8s: { type: 'kubernetes', scope: 'member', f: [] },
  oci: { type: 'registry', ep: 'ref', f: [] },
  ci: { type: 'ci', ep: 'issuer', f: [['identity', 'Trusted publisher identity', 'repo:<org>/*:ref:refs/heads/main', 'identity']] },
  argocd: { type: 'argocd', ep: 'url', scope: 'ns', token: true, f: [] },
  flux: { type: 'flux', scope: 'ns', f: [] },
  backstage: { type: 'backstage', ep: 'url', token: true, f: [] },
  crossplane: { type: 'crossplane', scope: 'cluster', f: [] },
  tfstate: { type: 'terraform-state', ep: 'url', token: true, f: [] },
  cloud: { type: 'cloud-inventory', ep: 'account', token: true, f: [['regions', 'Regions', 'eu-west-1, us-east-1', 'regions', null, true]] },
  traces: { type: 'grafana', ep: 'url', token: true, f: [['datasource', 'Data source', 'tempo', 'datasource']] },
  opencost: { type: 'cost', ep: 'url', token: true, f: [['clusters', 'Clusters it prices', 'cluster-a, cluster-b', 'clusters']] },
  pacto: { type: 'pacto-installation', ep: 'url', token: 'required', f: [] },
};
const EP_HINT = { url: 'an https:// URL', issuer: 'an https:// URL', ref: 'a registry and path, such as ghcr.io/acme', account: 'aws:, gcp: or azure: and the account, such as aws:123456789012' } as const;
// The endpoint rule the source schema states: an https URL, or a registry host and path; anything else is refused with
// its code before Pacto plans it. Whether the host is allowed is the server's check (HostNotAllowed).
export function connectCheck(ep: string, key: SrcDoc['ep'] = 'url'): { code: string; msg: string } | null {
  if (!key) return null;
  if (!ep.trim()) return { code: 'ParameterRequired', msg: `Type the endpoint Pacto reads it from: ${EP_HINT[key]}.` };
  const ok = key === 'ref' ? /^[a-z0-9.-]+(:[0-9]+)?(\/[a-z0-9._-]+)+$/.test(ep.replace(/^oci:\/\//, '')) : key === 'account' ? /^(aws|gcp|azure):\S{1,128}$/.test(ep.trim()) : /^https:\/\/[^\s/]+/.test(ep);
  return ok ? null : { code: 'ParameterOutOfRange', msg: `Use ${EP_HINT[key]}.` };
}
// The source document the Connect form describes, from its address: what POST /api/block/plan checks as the values of
// a source block. Empty fields stay out, so the server names each one missing.
export function sourceDoc(kind: string, p: URLSearchParams, member = ''): Record<string, unknown> {
  const d = SRC_DOC[kind];
  if (!d) return {};
  const doc: Record<string, unknown> = { type: d.type };
  const set = (k: string, v: string | null | undefined) => { if (v?.trim()) doc[k] = v.trim(); };
  if (d.ep === 'account') { const [prov, ...acc] = (p.get('ep') ?? '').split(':'); set('provider', prov); set('account', acc.join(':')); }
  else if (d.ep) set(d.ep, d.ep === 'ref' ? (p.get('ep') ?? '').replace(/^oci:\/\//, '') : p.get('ep'));
  if (d.scope === 'member') set('member', p.get('scl') || member);
  if (d.scope === 'cluster' || d.scope === 'ns') set('cluster', p.get('scl') || member);
  if (d.scope === 'ns') set('namespace', p.get('sns') || '*');
  for (const [f, , , k] of d.f) set(k, p.get(f));
  // a list field (clusters, regions) is typed comma separated
  for (const l of ['clusters', 'regions']) if (typeof doc[l] === 'string') doc[l] = (doc[l] as string).split(',').map((x) => x.trim()).filter(Boolean);
  const [name, key] = (p.get('secret') ?? '').split('/');
  if (d.token && (d.token === 'required' || p.get('as') === 'static') && name?.trim() && key?.trim()) doc.token = { secretKeyRef: { name: name.trim(), key: key.trim() } };
  return doc;
}
// The instance's name, as the mockup derives it: the one the address names, else k8s-<member> for a cluster, else the
// first label of the endpoint's host, else the kind's type (a slug Pacto checks).
export const sourceName = (kind: string, p: URLSearchParams, member = '') => (p.get('name')
  || (kind === 'k8s' ? `k8s-${p.get('scl') || member}` : (p.get('ep') ?? '').match(/\/\/([^./:]+)/)?.[1]?.replace(/[^a-z0-9-]/gi, '').toLowerCase())
  || SRC_DOC[kind]?.type || kind).trim();
// The mockup's SRC_FOUND: what Pacto detected around the installation (inferred provider rows) of a kind no connected
// source reads yet, with the cluster it was found in.
const FOUND_KIND: [RegExp, string][] = [[/argo/i, 'argocd'], [/flux/i, 'flux'], [/backstage/i, 'backstage'], [/crossplane/i, 'crossplane'], [/terraform|tfstate/i, 'tfstate'], [/tempo|jaeger|otel|opentelemetry|zipkin/i, 'traces']];
export function srcFound(d: SrcData): { id: string; t: string; where: string }[] {
  const K = srcModel(d);
  const on = new Set(K.filter((k) => k.I.some((x) => x.st === 'ok' || x.st === 'partial')).map((k) => k.id));
  const out = new Map<string, { id: string; t: string; where: string }>();
  for (const r of d.providers.providers ?? []) {
    if (r.provenance !== 'inferred') continue;
    const id = FOUND_KIND.find(([re]) => re.test(r.name))?.[1];
    const k = id && K.find((x) => x.id === id);
    if (k && !on.has(k.id)) out.set(k.id + (r.cluster || ''), { id: k.id, t: k.t, where: r.cluster || '' });
  }
  return [...out.values()];
}

// ── Zoom ──
// The mockup's srcUnder(): what the zoom card covers in the map or log under it is hidden (.under), the rest stays as
// context. Run after layout and on resize.
export function zoomUnder() {
  for (const [card, sel] of [['.src-zoom .mt-card', '.src-zoom .srcmap .sg > .h4, .src-zoom .srcmap .src-c, .src-zoom .srcmap .src-n, .src-zoom .srcmap .sm-core'], ['.aud-zoom .mt-card', '.aud-zoom .aud-under .aud-e, .aud-zoom .aud-under h2, .aud-zoom .aud-under h3, .aud-zoom .aud-under .ch-b, .aud-zoom .aud-under .ch-br, .aud-zoom .aud-under .pager, .aud-zoom .aud-under .ch-keys > *']]) {
    const c = document.querySelector(card); if (!c) continue; const R = c.getBoundingClientRect();
    for (const el of document.querySelectorAll(sel)) { const r = el.getBoundingClientRect(); el.classList.toggle('under', r.right > R.left - 8 && r.left < R.right + 8 && r.bottom > R.top - 8 && r.top < R.bottom + 8); }
  }
}
// The mockup's Escape on a zoomed page: back to the whole map or log, unless a dialog, a menu or a typed field has it.
export function zoomOutKey(e: KeyboardEvent, focused: boolean) {
  const t = e.target as HTMLElement;
  if (e.key !== 'Escape' || !focused || document.querySelector('#dlg-root .dlg, dialog[open]') || t.closest?.('textarea, details.ovm[open], [aria-expanded="true"]') || (t.matches?.('input:not([type=checkbox]):not([type=radio])') && (t as HTMLInputElement).value)) return;
  e.preventDefault();
  const h = location.hash; const i = h.indexOf('?'); const q = new URLSearchParams(i < 0 ? '' : h.slice(i + 1)); q.delete('focus');
  location.replace((i < 0 ? h : h.slice(0, i)) + (q.toString() ? '?' + q : ''));
}
