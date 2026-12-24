// The ops area's logic (#600, phase M9): helpers the Metrics, run records, Audit log and Data sources pages share.
import { countWhere } from '../../data/ax/figures.ts';
import { AUD_KEYS, actWord, srcModel, KIND_OF, type SrcInst, type SrcKind, type SrcData } from '../../data/ax/reads.ts';
import type { components } from '../../../lib/generated/schema';
import { removal, type DelItem } from '../../kit/del.ts';
import { SOURCE_MCP } from '../../kit/vocab.ts';
import { localStamp } from '../../kit/kit.ts';
import { showTeams } from '../../kit/scope.ts';

export type { Stats, StatsRecords, RunRecord, AuditPage, AuditEvent } from '../../data/ax/reads.ts';

type Bucket = components['schemas']['StatsBucket'];

// The label under each bucket, newest last: weeks for weekly buckets, days for daily ones.
export function bucketLabels(B: Bucket[]): string[] {
  const n = B.length;
  const weekly = B.some((b) => b.days >= 7);
  return B.map((_, i) => (weekly ? (i === n - 1 ? 'This week' : `${n - 1 - i}w ago`) : i === n - 1 ? 'Today' : `${n - 1 - i}d ago`));
}

// Seconds as hours, one decimal under ten.
export const hours = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };

// ago(): how long since an ISO time, in the largest whole unit.
export function ago(iso?: string, now = Date.now()): string {
  if (!iso) return 'never';
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  // ago(): minutes, then hours (and days beyond)
  return s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.round(s / 3600)} h ago` : `${Math.floor(s / 86400)} d ago`;
}

// The change failure rate over a window (unified audit round 1, U14, RC13): promotions that failed or were rolled back, of
// the promotions in the window, summed over every environment; rate null when the window holds no promotion, so the
// figure reads "no data in this window", never 0% or a figure from outside it.
type Ratio = { count: number; of: number };
// R7-03 (RC13): the change failures are the server's one count (stats changeFailures: a failed promote and the rollback
// that undid it are one failure), the same set its drill lists; never failed + rolled back summed here, which counted
// one incident twice
export function changeFailure(envs: readonly { failed?: Ratio; changeFailures?: Ratio }[] | null | undefined): { rate: number | null; bad: number; of: number } {
  const of = (envs ?? []).reduce((n, e) => n + (e.failed?.of ?? 0), 0), bad = (envs ?? []).reduce((n, e) => n + (e.changeFailures?.count ?? 0), 0);
  return { rate: of ? Math.round((100 * bad) / of) : null, bad, of };
}
export const NO_DATA = 'No data in this window';
// One set per figure (round 3 W09, RC13): the promotions, the change failures and time to prod all count the run records
// of the window and scope the stats answer reads (svc=, show=), so the tiles, the charts and the drills
// (metric=promotions, metric=changeFailures, metric=leadTime) never count different sets. No promotion in the window
// reads NO_DATA for every one of them; a promotion with no publish record leaves time to prod Unknown.
export type Delivered = { promotions: number | null; cfr: ReturnType<typeof changeFailure>; ttp: number | null };
export function deliveredOf(totals: { environments?: readonly { failed?: Ratio; changeFailures?: Ratio }[] | null } | null | undefined, ttpP50: number | null | undefined): Delivered {
  if (!totals) return { promotions: null, cfr: { rate: null, bad: 0, of: 0 }, ttp: ttpP50 ?? null };
  const cfr = changeFailure(totals.environments);
  return { promotions: cfr.of, cfr, ttp: cfr.of ? ttpP50 ?? null : null };
}

// A run record's gate verdict as the status word key.
export const verdictTone = (v?: string) => (v === 'clear' ? 'ok' : v === 'blocked' ? 'err' : 'unknown');

// ── Audit log ──
type Ev = import('../../data/api/audit.ts').AuditEvent;
export { kindWord, audKind, actWord, audVer, audWhen, actorShort, onBehalf, audObjHref, audSigOf, chainObjs, type ChainObj } from '../../data/ax/reads.ts';

// The AUD_ACTS colour groups for the volume strip.
const ACT_GROUP: Record<string, string> = { published: 'pub', signed: 'pub', imported: 'pub', 'evidence recorded': 'pub', proposed: 'pub', exported: 'pub', 'SBOM attached': 'pub', 'scan attached': 'pub', 'VEX statement recorded': 'pub', approved: 'ok', promoted: 'ok', provisioned: 'ok', 'gate verdict': 'ok', operated: 'ok', 'exception approved': 'ok', restarted: 'ok', froze: 'warn', unfroze: 'ok', scaled: 'ok', 'rotated the secret of': 'ok', 'backed up': 'ok', restored: 'ok', 'rolled back': 'warn', waiting: 'warn', 'changed without a plan': 'warn', 'break-glass requested': 'warn', 'break-glass approved': 'warn', refused: 'err', retired: 'neutral', deleted: 'neutral', 'break-glass revoked': 'neutral', 'break-glass expired': 'neutral' };
export const actGroup = (a?: string) => ACT_GROUP[actWord(a)] ?? 'neutral';
export const AUD_GROUPS: [string, string][] = [['pub', 'published, signed, imported or evidence'], ['ok', 'approved, promoted or provisioned'], ['warn', 'waiting, emergency access or changed without a plan'], ['err', 'refused'], ['neutral', 'retired or deleted']];
export { AUD_SIGS } from '../../data/ax/reads.ts';
// a time as a datetime-local field and the address hold it, on the reader's clock (U39)
export const audIso = (d: Date) => localStamp(d.toISOString()).replace(' ', 'T');
// An audit entry is never removed (#600 M13c2): the record it reports is retired, deprecated or superseded where it lives,
// which appends its own entry. audRetireOf is that place for a record the dashboard retires (a contract, an offering, a
// golden path, the settings); null for one it does not. audSupersededBy is the newer referrer of the same kind about the
// same subject (evidence sent again), which supersedes this one; both stay in the registry.
export function audRetireOf(e: Ev): [label: string, href: string] | null {
  const n = e.object || '', o = encodeURIComponent(n);
  if (!n || e.subject) return null;
  if (/vnd\.pacto\.bundle/.test(e.kind)) return [`Retire or deprecate ${n}`, `#/services/${o}`];
  if (/vnd\.pacto\.block\.offering/.test(e.kind)) return [`Retire ${n}`, `#/offerings/${o}`];
  if (/vnd\.pacto\.block\.golden/.test(e.kind)) return [`Retire ${n}`, `#/golden-paths/${o}`];
  if (/vnd\.pacto\.settings/.test(e.kind)) return ['Change or reset the settings', '#/settings'];
  return null;
}
export const audSupersededBy = (e: Ev, wide: Ev[]): Ev | undefined => (!e.subject ? undefined
  : wide.filter((x) => x.subject === e.subject && x.kind === e.kind && x.digest !== e.digest && x.time > e.time).sort((a, b) => a.time.localeCompare(b.time))[0]);
// The export's file name from the filters
export function audFile(p: URLSearchParams, ext: string, now = new Date()): string {
  const slug = (x: string) => x.toLowerCase().replace(/^agent:/, 'agent-').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 24);
  const lst = (k: string, n: string, f = slug) => { const v = (p.get(k) || '').split(',').filter(Boolean); return v.length ? `${n}-${v.map(f).join('+')}` : ''; };
  const s = (p.get('q') || '').trim();
  // R5-16 (RC33): every filter the query reads names the file, from the one filter list (AUD_KEYS), so a new filter (the
  // environment's prod was dropped) cannot be left out; the range and the Showing scope name it too
  const NAME: Record<string, string> = { reg: 'registry', type: 'type', act: 'action', actor: 'actor', obj: 'object', sig: 'signature', env: 'environment' };
  const parts = [...AUD_KEYS.map(([k]) => lst(k, NAME[k] ?? k, k === 'reg' ? (r) => slug(r.split(/[./]/)[0]) : slug)), p.get('range') ? `range-${slug(p.get('range')!)}` : '', p.get('scope') ? `scope-${slug(p.get('scope')!)}` : p.get('show') ? lst('show', 'showing') : `showing-${showTeams().map(slug).join('+') || 'every-team'}`, s && `match-${slug(s)}`].filter(Boolean);
  return `pacto-audit_${parts.concat([audIso(now).slice(0, 10)]).join('_')}.${ext}`;
}

// ── Data sources ── (the model lives with its read, so the frame's sidebar count reads it without a view)
export { SRC_GROUPS, srcModel, srcConnected, type SrcInst, type SrcKind } from '../../data/ax/reads.ts';

// srcAgg(): a kind's instances in one line, its worst state and its newest read.
export function srcAgg(k: SrcKind) {
  const c = (s: string) => countWhere(k.I, (x) => x.st === s);
  const words: [number, string][] = k.pc ? [[c('ok') + c('partial') + c('unknown'), 'installed'], [c('none'), 'missing']] : [[c('ok'), 'connected'], [c('partial'), 'partial'], [c('unknown'), 'Unknown'], [c('none') + c('found'), 'not connected']];
  const worst = c('partial') || (k.pc && c('none')) ? 'warn' : c('unknown') ? 'unknown' : c('ok') ? 'ok' : 'unknown';
  const reads = k.I.map((x) => x.read).filter((x): x is string => !!x).sort();
  return { n: k.I.length, text: words.filter(([v]) => v).map(([v, w]) => `${v} ${w}`).join(' · '), worst, read: reads.at(-1) };
}
export const srcTitle = (k: SrcKind) => (k.pc ? `${k.t} · on ${countWhere(k.I, (x) => x.st !== 'none')} of ${k.I.length} clusters` : k.I.length > 1 ? `${k.t} · ${k.I.length}` : k.t);
// srcSt(): one instance's state in words.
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
// Edit a source (#600 M13c2): the Connect flow's Choices, prefilled from what the source states and named as it is, so
// Review and publish plans the next version of the same source block; empty for a source no source block declares.
// A snapshot source's id is its kind and its source block's name (pacto-installation:labs is the block labs); the
// block name is what an edit replans and a disconnect deletes.
export const sourceBlockName = (id: string, kind = '') => (kind && id.startsWith(kind + ':') ? id.slice(kind.length + 1) : id);
export function sourceEditHref(s: { id: string; kind: string; ref?: string; cluster?: { name?: string }; namespaces?: string[] | null }): string {
  const kind = KIND_OF[s.kind] ?? (SRC_DOC[s.kind] ? s.kind : '');
  if (!kind) return '';
  const q: Record<string, string> = { kind, step: '2', name: sourceBlockName(s.id, s.kind), edit: '1' };
  if (SRC_DOC[kind].ep && s.ref) q.ep = s.ref;
  if (s.cluster?.name) q.scl = s.cluster.name;
  if (s.namespaces?.length === 1) q.sns = s.namespaces[0];
  return '#/sources/connect?' + new URLSearchParams(q).toString();
}
// An object as YAML lines: JSON values are valid YAML scalars.
const yamlOf = (o: object) => Object.entries(o).filter(([, v]) => v != null && v !== '').map(([k, v]) => `${k}: ${JSON.stringify(v)}`).join('\n');
// The Code view of a source: its SourceState as the server answered it, read-only. JSON values are valid YAML scalars.
export function sourceCode(s: SourceState) {
  const text = yamlOf(s);
  return { title: `source ${s.id}`, ref: `read-only fleet source ${s.id}`, cmd: 'pacto fleet status --output-format json', mcp: 'pacto_fleet_status', files: [{ name: `${s.id}.yaml`, kind: 'fleet source, read-only', text }] };
}

// The Code view of a Connect form: the source block the form describes, as
// pacto block plan reads it. JSON values are valid YAML scalars.
export function connectCode(kind: string, name: string, values: Record<string, unknown>) {
  const text = `kind: source\nname: ${name}\nvalues:\n${Object.entries(values).map(([k, v]) => `  ${k}: ${JSON.stringify(v)}`).join('\n')}`;
  return { title: `data source ${kind}`, ref: `source/${name}, planned when you review it`, cmd: `pacto block plan source/${name} -o yaml`, mcp: SOURCE_MCP, files: [{ name: 'datasource.yaml', kind: 'declaration', text }] };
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
  k8s: { type: 'kubernetes', scope: 'member', token: true, f: [] },
  oci: { type: 'registry', ep: 'ref', f: [] },
  ci: { type: 'ci', ep: 'issuer', f: [['identity', 'Trusted publisher identity', 'repo:<org>/*:ref:refs/heads/main', 'identity']] },
  argocd: { type: 'argocd', ep: 'url', scope: 'ns', token: true, f: [] },
  flux: { type: 'flux', scope: 'ns', f: [] },
  backstage: { type: 'backstage', ep: 'url', token: true, f: [] },
  crossplane: { type: 'crossplane', scope: 'cluster', f: [] },
  tfstate: { type: 'terraform-state', ep: 'url', token: true, f: [] },
  cloud: { type: 'cloud-inventory', ep: 'account', token: true, f: [['regions', 'Regions', 'eu-west-1, us-east-1', 'regions', null, true]] },
  traces: { type: 'grafana', ep: 'url', token: true, f: [['datasource', 'Data source', 'tempo', 'datasource']] },
  // the currency its amounts are in (E104): empty takes the one the OpenCost API reports; the Cost lens names it beside each figure
  opencost: { type: 'cost', ep: 'url', token: true, f: [['clusters', 'Clusters it prices', 'cluster-a, cluster-b', 'clusters'], ['currency', 'Currency', 'an ISO 4217 code', 'currency', null, true]] },
  pacto: { type: 'pacto-installation', ep: 'url', token: 'required', f: [] },
};
const EP_HINT = { url: 'an https:// URL', issuer: 'an https:// URL', ref: 'a registry and path, such as ghcr.io/acme', account: 'aws:, gcp: or azure: and the account, such as aws:123456789012' } as const;
// R7-30 (RC05): the field's own label, which every message about it names (a cloud account is never called an endpoint)
export const EP_LABEL = { url: 'Endpoint', issuer: 'Endpoint', ref: 'Registry', account: 'Cloud account' } as const;
// The endpoint rule the source schema states: an https URL, or a registry host and path; anything else is refused with
// its code before Pacto plans it. Whether the host is allowed is the server's check (HostNotAllowed).
export function connectCheck(ep: string, key: SrcDoc['ep'] = 'url'): { code: string; msg: string } | null {
  if (!key) return null;
  if (!ep.trim()) return { code: 'ParameterRequired', msg: `${EP_LABEL[key]}: type where Pacto reads it from, ${EP_HINT[key]}.` };
  const ok = key === 'ref' ? /^[a-z0-9.-]+(:[0-9]+)?(\/[a-z0-9._-]+)+$/.test(ep.replace(/^oci:\/\//, '')) : key === 'account' ? /^(aws|gcp|azure):\S{1,128}$/.test(ep.trim()) : /^https:\/\/[^\s/]+/.test(ep);
  return ok ? null : { code: 'ParameterOutOfRange', msg: `${EP_LABEL[key]}: use ${EP_HINT[key]}.` };
}
// One validation result for Connect (round 3 W04, RC05): every required field counts, the conditional Secret reference
// too, and each says what is missing in one wording. Review, Publish and the step pills read it (ViewConnect). The
// read-as choice lives under its own page key, auth=static, never the session's as= (round 3 W05, RC52).
export function connectRules(kind: string, p: URLSearchParams, cluster: string): [field: string, failing: boolean, why: string][] {
  const d = SRC_DOC[kind];
  if (!d) return [];
  const ep = d.ep ? connectCheck(p.get('ep') ?? '', d.ep) : null;
  const sec = (p.get('secret') ?? '').trim();
  const needSecret = d.token === 'required' || (!!d.token && p.get('auth') === 'static');
  return [
    ['ep', !!ep, ep?.msg ?? ''],
    ...d.f.filter(([, , , , opts, opt]) => !opt && !opts).map(([f, l]): [string, boolean, string] => [f, !(p.get(f) ?? '').trim(), `Give the ${l.toLowerCase()}.`]),
    ['secret', needSecret && !/^[^/\s]+\/[^/\s]+$/.test(sec), sec ? 'Write the Secret reference as secret-name/key.' : 'Give the Secret reference, as secret-name/key.'],
    ['scl', !!d.scope && !cluster, 'Pick a member cluster.'],
  ];
}
// R8-16 (RC05): what already exists, read once for Connect's one validation result: every name Data sources lists (a
// connected source, an applier or engine the installation runs) and each applier's clusters and namespaces ('*' every one,
// 'the clusters Pacto reads' every cluster). Name, scope and Review all read it, so a taken name or a second applier on
// the same cluster and namespace never reaches Review and publish.
export type Held = { names: string[]; appliers: { n: string; kind: string; clusters: string[]; ns: string[] | '*' }[] };
const APPLIERS = ['argocd', 'flux'];
export function connectHeld(d: SrcData | null | undefined): Held {
  if (!d) return { names: [], appliers: [] };
  const K = srcModel(d);
  const names = [...new Set(K.flatMap((k) => k.I.filter((i) => i.st !== 'none' && i.st !== 'found').map((i) => i.n)))];
  const appliers = K.filter((k) => APPLIERS.includes(k.id)).flatMap((k) => k.I.filter((i) => i.st !== 'none' && i.st !== 'found').map((i) => {
    const cl = i.scope.flatMap((x) => x.match(/^cluster (\S+)/)?.[1] ?? []);
    const ns = i.scope.flatMap((x) => x.match(/ in (.+)$/)?.[1]?.split(', ') ?? []);
    // an applier no read places on a cluster ('the clusters Pacto reads') holds none Pacto knows of: what Pacto cannot
    // observe is no overlap, so it never refuses every scope (the demo's own Argo CD and Flux would refuse each other)
    return { n: i.n, kind: k.id, clusters: i.cl ? [i.cl] : cl, ns: ns.length && !ns.includes('*') ? ns : '*' as const };
  }));
  return { names, appliers };
}
// connectOverlap: the applier already applying where an applier connection would (cluster and namespace), null when none
export function connectOverlap(kind: string, cluster: string, ns: string, h: Held, self = ''): Held['appliers'][number] | null {
  if (!APPLIERS.includes(kind) || SRC_DOC[kind]?.scope !== 'ns') return null;
  return h.appliers.find((a) => a.n !== self && a.clusters.includes(cluster) && (a.ns === '*' || ns === '*' || a.ns.includes(ns))) ?? null;
}
// unplacedSaid: the appliers no read places on a cluster, said beside the scope so a person knows they were not counted
// (what Pacto cannot observe is no overlap, never a refusal); '' when every applier is placed
export const unplacedSaid = (h: Held, self = ''): string => h.appliers.filter((a) => a.n !== self && !a.clusters.length).map((a) => `${a.n}: cluster unknown, not counted as overlapping`).join('; ');
// freeCluster: the first cluster where an applier connection would overlap no applier, so the form never opens on a
// refusal it chose itself; the first cluster when every one overlaps
export const freeCluster = (kind: string, clusters: readonly string[], ns: string, h: Held, self = ''): string => clusters.find((c) => !connectOverlap(kind, c, ns, h, self)) ?? clusters[0] ?? '';
export const overlapSaid = (o: Held['appliers'][number], cluster: string, ns: string) => `${o.n} already applies on cluster ${cluster}${ns === '*' ? '' : `, namespace ${ns}`}${o.ns === '*' ? ' in every namespace' : ''}: one applier per cluster and namespace. Pick another cluster or namespace, or edit ${o.n} from Data sources.`;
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
  if (d.token && (d.token === 'required' || p.get('auth') === 'static') && name?.trim() && key?.trim()) doc.token = { secretKeyRef: { name: name.trim(), key: key.trim() } };
  return doc;
}
// The Connect address fields a published source block fills that the address p does not carry yet: its endpoint and its
// Secret reference (sourceDoc read backwards), so an edit opens the document as it is.
export function sourceQueryOf(kind: string, v: Record<string, unknown>, p: URLSearchParams): Record<string, string> {
  const d = SRC_DOC[kind], out: Record<string, string> = {};
  if (!d) return out;
  const ep = d.ep === 'account' ? (v.provider && v.account ? `${v.provider}:${v.account}` : '') : d.ep ? String(v[d.ep] ?? '') : '';
  if (ep && !p.get('ep')) out.ep = ep;
  const ref = (v.token as { secretKeyRef?: { name?: string; key?: string } } | undefined)?.secretKeyRef;
  if (ref?.name && ref.key && !p.get('secret')) { out.secret = `${ref.name}/${ref.key}`; if (d.token === true) out.read = 'secret'; }
  return out;
}
// The instance's name: the one the address names, else k8s-<member> for a cluster, else the
// first label of the endpoint's host, else the kind's type (a slug Pacto checks).
// A new connection (no name in the address) never takes the name of a source already connected (taken): that
// would plan an edit of the other instance (audit r2 V05, RC47); it gets the next free -2, -3, ...
export function sourceName(kind: string, p: URLSearchParams, member = '', taken: Iterable<string> = []): string {
  const named = p.get('name');
  const base = (named
    || (kind === 'k8s' ? `k8s-${p.get('scl') || member}` : (p.get('ep') ?? '').match(/\/\/([^./:]+)/)?.[1]?.replace(/[^a-z0-9-]/gi, '').toLowerCase())
    || SRC_DOC[kind]?.type || kind).trim();
  const t = new Set(taken);
  if (named || !t.has(base)) return base;
  let i = 2;
  while (t.has(`${base}-${i}`)) i++;
  return `${base}-${i}`;
}
// The SRC_FOUND: what Pacto detected around the installation (inferred provider rows) of a kind no connected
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
// srcUnder(): what the zoom card covers in the map or log under it is hidden (.under), the rest stays as
// context. Run after layout and on resize.
export function zoomUnder() {
  for (const [card, sel] of [['.src-zoom .mt-card', '.src-zoom .srcmap .sg > .h4, .src-zoom .srcmap .src-c, .src-zoom .srcmap .src-n, .src-zoom .srcmap .sm-core'], ['.aud-zoom .mt-card', '.aud-zoom .aud-under .aud-e, .aud-zoom .aud-under h2, .aud-zoom .aud-under h3, .aud-zoom .aud-under .ch-b, .aud-zoom .aud-under .ch-br, .aud-zoom .aud-under .pager, .aud-zoom .aud-under .ch-keys > *']]) {
    const c = document.querySelector(card); if (!c) continue; const R = c.getBoundingClientRect();
    for (const el of document.querySelectorAll(sel)) { const r = el.getBoundingClientRect(); el.classList.toggle('under', r.right > R.left - 8 && r.left < R.right + 8 && r.bottom > R.top - 8 && r.top < R.bottom + 8); }
  }
}
// The Escape on a zoomed page: back to the whole map or log, unless a dialog, a menu or a typed field has it.
export function zoomOutKey(e: KeyboardEvent, focused: boolean) {
  const t = e.target as HTMLElement;
  if (e.key !== 'Escape' || !focused || document.querySelector('#dlg-root .dlg, dialog[open]') || t.closest?.('textarea, .ovm[open], [aria-expanded="true"]') || (t.matches?.('input:not([type=checkbox]):not([type=radio])') && (t as HTMLInputElement).value)) return;
  e.preventDefault();
  const h = location.hash; const i = h.indexOf('?'); const q = new URLSearchParams(i < 0 ? '' : h.slice(i + 1)); q.delete('focus');
  location.replace((i < 0 ? h : h.slice(0, i)) + (q.toString() ? '?' + q : ''));
}

// The Remove from the fleet on a member cluster: the kernel plans deleting the cluster-member block; a member
// with environments placed on it is refused until they move.
// uses: the environments placed on it, which keep it in the fleet until they move; cli: pacto cluster remove, the second way
// Disconnect a data source: the delete of its source block (#600 M13c2), on its page and on its row in the Data sources zoom
export const sourceDel = (id: string, kind = ''): DelItem => ({ key: 'source:' + id, label: 'Disconnect', verb: 'Disconnect', kind: 'data source', name: sourceBlockName(id, kind), usesLabel: 'Impact', sensitive: true, change: { kind: 'source', name: sourceBlockName(id, kind), action: 'delete' },
  uses: [`Pacto stops reading ${id} on its next snapshot`, 'what only it showed becomes unknown, never removed from the record', 'the Audit log keeps every read it made'] });
export const memberDel = (name: string, envs: string[] = [], cli = ''): DelItem => ({ key: `cluster:${name}`, label: 'Remove from the fleet', heading: `Remove ${name} from the fleet`, verb: 'Delete', kind: 'cluster member', name, what: `remove ${name} from the fleet`, uses: envs.map((e) => `environment ${e} is placed on it`), usesLabel: 'What uses it', change: removal('cluster member', name, 'Delete'), ...(cli ? { cli } : {}) });

// trendOf(): the Metrics verdict on a weekly series where lower is better (time to prod): the mean of the newer half of
// the weeks that have a value against the older half. Fewer than two such weeks is Can't tell, never Faster.
export function trendOf(pts: (number | null | undefined)[]): { word: string; pct: number | null; tone: 'ok' | 'warn' | 'unknown' } {
  const v = pts.filter((x): x is number => x != null);
  if (v.length < 2) return { word: "Can't tell yet: too few weeks with a promotion to prod", pct: null, tone: 'unknown' };
  const h = Math.floor(v.length / 2), mean = (a: number[]) => a.reduce((s, x) => s + x, 0) / a.length;
  const old = mean(v.slice(0, h)), now = mean(v.slice(v.length - h));
  const pct = old ? Math.round(((now - old) / old) * 100) : 0;
  if (Math.abs(pct) < 5) return { word: 'About the same', pct, tone: 'ok' };
  return pct < 0 ? { word: `Faster, down ${-pct}%`, pct, tone: 'ok' } : { word: `Slower, up ${pct}%`, pct, tone: 'warn' };
}
