// The entity pages' data (#600, phase M5): services, inferred services, contract revisions, targets, externals, owners,
// people, domains and clusters, read through the facade over the generated SDK and mapped into the props the entity
// pages take. One truth per entity: the page header, the status strip and the body read the same statusOf answer
// (the server's entityStatus). A figure the API does not answer stays out or reads unknown; nothing is seeded.
//
// The dashboard's addresses stay canonical: a segment containing ':' is a key as-is, otherwise it is an exact-name lookup
// through fleet-entities (a label, a key or the last path step of an inferred workload's key). Two matches open the
// search list; none is the not-found state. A revision v/<version> resolves through fleet-history's jump.
import { sevOf } from '../verdict.ts';
import { readEnvironments, readClusters } from './fleet.ts';
import { readCost, type Cost } from './ops.ts';
import { readAuditAbout } from './audit.ts';
import { stageFile, isoDlv, envOrderOf, byEnvOrder, type IsoDlv } from './delivery.ts';
import { envName, knowPlatform } from '../envName.svelte.ts';
import { api, ApiError, isServiceDetail, isRevisionDetail, isTargetDetail, isOwnerDetail, isDomainDetail, type ServiceEntityDetail, type RevisionEntityDetail, type TargetEntityDetail, type OwnerEntityDetail, type DomainEntityDetail, type NarrowedEntityDetail, type ProductEntityRef, type EntityKind, type ProductAttentionList, type HistoryWindow, type TeamAnswer, type PersonAnswer, type ProductMeta, type AuditPage, type FeedEvent, type ServiceErrorBudgets, type RevisionCompare, type DeliveryEnvironments, type FleetMapFocusAnswer } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { ask, cached } from '../core.ts';
// The revision a service page builds every section from: the newest published (fleet ServiceDetailData.PublishedRevision),
// whether or not anything runs it yet; what runs is read from its targets beside it. A server that predates it answers the
// current revision.
export type Revs = { publishedRevision?: { key?: string; version?: string }; currentRevision?: { key?: string; version?: string } };
export const pageRevision = (s: Revs) => s.publishedRevision ?? s.currentRevision;
import { DIM, itemPk, itemHref, svcOf } from './findings.ts';
import type { Status, Dim } from '../../kit/Strip4.svelte';
import type { Problem } from '../../kit/prompts.ts';
import type { CodeSpec } from '../../ui.svelte.ts';
import { plural, complianceTone } from '../../kit/kit.ts';
// the offering a configuration reference names: its repository's last segment
export const offeringOfRef = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].split(':')[0].split('/').pop() ?? '';
import type { HistoryRead } from './changes.ts';

type Ref = components['schemas']['ProductRef'];
type EntityStatus = components['schemas']['Fleet.EntityStatus'];

// ── name resolution ──────────────────────────────────────────────────────────
export type Resolved = { key: string; ref?: ProductEntityRef } | { candidates: ProductEntityRef[] } | null;

const lastStep = (key: string) => decodeURIComponent(key).split('/').pop() ?? key;
// matchName keeps the entities a name in the address names exactly: its key (a key always wins), else its label, else an inferred
// workload's last key step.
export const matchName = (name: string, list: ProductEntityRef[]) => {
  for (const f of [(e: ProductEntityRef) => e.key === name, (e: ProductEntityRef) => e.label === name, (e: ProductEntityRef) => lastStep(e.key) === name]) { const hit = list.filter(f); if (hit.length) return hit; }
  return [];
};

// resolve is the one name resolver (frontend-10). A segment holding ':' is a key as is, unless the caller needs the
// entity's ref (withRef), when it is looked up like a name.
export async function resolve(kind: EntityKind, seg: string, o: { withRef?: boolean } = {}): Promise<Resolved> {
  if (seg.includes(':') && kind !== 'target' && !o.withRef) return { key: seg };
  const ans = await cached(`ents:${kind}:${seg}`, () => api.fleetEntities({ name: seg, kinds: [kind], limit: 50 }));
  const hits = matchName(seg, ans.entities ?? []);
  if (hits.length === 1) return { key: hits[0].key, ref: hits[0] };
  return hits.length ? { candidates: hits } : null;
}

// detail reads one entity's answer; a 404 is "not found" (null), anything else is the page's error.
export async function detail(kind: EntityKind, key: string): Promise<NarrowedEntityDetail | null> {
  try {
    return await cached(`det:${kind}:${key}`, () => api.fleetEntityDetail(kind, key));
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}

// ── one truth: the status strip ──────────────────────────────────────────────
// The server's states map to the tones; anything unrecognised is unknown, never fine.
export const tone = (s?: string): Dim['s'] => (s === 'ok' ? 'ok' : s === 'warn' || s === 'warning' ? 'warn' : s === 'err' || s === 'error' ? 'err' : 'unknown');
const RANK: Record<string, number> = { err: 3, warn: 2, unknown: 1, ok: 0 };
const worse = (a: Dim, b: Dim) => (RANK[b.s] > RANK[a.s] ? b : a);

// finish names the worst dimension and its reason, the headline every zone reads
function finish(dims: Status['dims']): Status {
  const order = ['contract', 'runtime', 'deps', 'health'] as const;
  const wd = order.reduce<(typeof order)[number] | null>((w, k) => (dims[k].s !== 'ok' && (!w || RANK[dims[k].s] > RANK[dims[w].s]) ? k : w), null);
  return { dims, worst: wd ? dims[wd].s : 'ok', wd, headline: wd ? dims[wd].r : 'Every dimension checks out' };
}
// statusOf folds the server's entityStatus into the four dimensions. Readiness is part of Contract valid, as
// the page says under its completeness ring; a dimension the server does not report is unknown.
export function statusOf(es: EntityStatus | undefined): Status | null {
  if (!es?.parts?.length) return null;
  const part = (n: string): Dim | null => { const p = es.parts!.find((x) => x.name === n); return p ? { s: tone(p.state), r: p.reason || '' } : null; };
  const none: Dim = { s: 'unknown', r: 'Pacto does not report this yet' };
  const c = part('contract'), rd = part('readiness');
  // a readiness section the contract does not declare says nothing about whether the contract is valid
  const rdOf = es.parts!.find((x) => x.name === 'readiness')?.code === 'MISSING_READINESS' ? null : rd;
  const dims = { contract: c && rdOf ? worse(c, rdOf) : c || rdOf || none, runtime: part('runtime') || none, deps: part('dependencies') || none, health: part('health') || none };
  return finish(dims);
}
// withFindings: the service's own findings worsen the dimension they are about (a dependency error turns Dependencies
// red), so the strip never reads Can't tell or fine beside a Problem the same page lists. Readiness is part of Contract.
const FDIM: Record<string, keyof Status['dims']> = { contract: 'contract', readiness: 'contract', runtime: 'runtime', deps: 'deps', health: 'health' };
export function withFindings(st: Status | null, problems: Pick<Problem, 'dim' | 'sev' | 'text' | 'pk'>[]): Status | null {
  if (!st) return st;
  const dims = { ...st.dims };
  for (const p of problems) { const k = FDIM[p.dim], s = tone(p.sev); if (k && RANK[s] > RANK[dims[k].s]) dims[k] = { s, r: p.text, pk: p.pk }; }
  return finish(dims);
}

// useTone: how a dependency reads on the service page's Uses, from the same findings and the same tone the strip's
// Dependencies fit reads (withFindings), so Uses never says Problem beside a strip that says warnings (cold test 5 C6).
// A finding that names the dependency decides; without one its range does; null when neither says (the caller's
// fallback: a claim's phase, else Can't tell).
const USE_WORD: Record<string, string> = { err: 'Problem', warn: 'Warning' };
export function useTone(problems: readonly Pick<Problem, 'dim' | 'sev' | 'ref'>[], name: string, range = ''): [string, string] | null {
  const s = problems.filter((x) => x.dim === 'deps' && x.ref?.name === name).map((x) => tone(x.sev)).filter((t) => USE_WORD[t]).sort((a, b) => RANK[b] - RANK[a])[0];
  if (s) return [s, USE_WORD[s]];
  return range === 'out-of-range' ? ['err', 'Problem'] : range === 'in-range' ? ['ok', 'OK'] : null;
}

// The list state of an entity, from the server's compliance word.

// ── problems ─────────────────────────────────────────────────────────────────
type AttentionItem = NonNullable<ProductAttentionList['items']>[number];
// toProblem turns one attention item into the problem row: the reason in words, its drill and its next step. The drill key
// is the finding catalog's (findings.ts itemPk), the one Home, the drill and the browser checks use.
export function toProblem(it: AttentionItem, team?: string): Problem {
  const svc = svcOf(it) || '';
  const reason = it.reason || it.summary || it.label || '';
  // a finding that names a provider is about a dependency (a range that excludes the provider's successor is a lifecycle
  // finding of the dependency): it reads on Dependencies
  const dim = it.provider ? 'deps' : (DIM[it.category ?? ''] ?? [it.category ?? 'contract'])[0];
  // two targets of one service can report the same reason: the row names its target so the two read apart
  const where = it.entity?.kind === 'target' ? ` (${it.entity.label})` : '';
  return { v: { name: svc, team }, pk: itemPk(it), href: itemHref(it), text: (reason.startsWith(svc) ? reason : `${svc} ${reason}`) + where, sev: sevOf(it), dim, src: it.source, ...(it.provider?.label ? { ref: { name: it.provider.label } } : {}) };
}
// limit 1 reads only the worst item (the server sorts worst first): a tone, never a list.
export async function problemsOf(q: { service?: string; ownerKey?: string; businessDomain?: string }, team?: string, limit = 50): Promise<{ list: Problem[]; total: number }> {
  const ans = await cached(`att:${JSON.stringify(q)}:${limit}`, () => api.fleetAttention({ ...q, limit }));
  const list = (ans.items ?? []).filter((i) => i.severity !== 'info').map((i) => toProblem(i, team));
  // the count is the rows shown; past one page it is the server's total, which may include notes
  return { list, total: ans.truncated ? (ans.total ?? list.length) : list.length };
}

// ── the Code view: the server's own pacto.yaml ───────────────────────────────
// codeFor reads the pacto.yaml of one revision; the Code view shows it byte for byte. An entity with no declaration of its
// own (an owner, a domain, a cluster) says so: nothing is published for it yet.
// The bundle's other documents (its interface files) follow as more files, so the bundle downloads whole; one the server
// cannot read is left out rather than shown empty.
export async function codeFor(title: string, revKey: string | undefined, cmd: string, more: string[] = []): Promise<CodeSpec> {
  if (!revKey) return arrivesCode(title, cmd);
  const doc = await ask('fleetRevisionDocument', revKey, 'pacto.yaml');
  const docs = await Promise.all([...new Set(more)].map((path) => ask('fleetRevisionDocument', revKey, path).catch(() => null)));
  const digest = revKey.includes('@') ? revKey.slice(revKey.indexOf('@') + 1) : undefined;
  return { title, ref: doc.revision?.label ?? revKey, digest, cmd, mcp: 'pacto_fleet_get', files: [{ name: doc.document.path, kind: 'contract', text: doc.document.content }, ...docs.flatMap((x) => (x ? [{ name: x.document.path, kind: 'interface', text: x.document.content }] : []))] };
}
// The read-only entity export: a page with no declaration of its own (a cluster, a domain, an external system, a
// person) exports what Pacto reads of it as YAML, titled by its kind.
const yv = (v: string | number) => (typeof v === 'number' || /^[\w./@:-]+$/.test(v) ? String(v) : JSON.stringify(v));
export const entityCode = (k: string, n: string, cmd: string, fields: [string, string | number | string[]][]): CodeSpec => ({
  title: `${k} ${n}`, ref: `read-only fleet entity ${k}/${n}`, cmd, mcp: 'pacto_fleet_get',
  files: [{ name: `${n}.yaml`, kind: 'fleet entity, read-only', text: fields.map(([f, v]) => (Array.isArray(v) ? `${f}:${v.length ? v.map((x) => `\n  - ${yv(x)}`).join('') : ' []'}` : `${f}: ${yv(v)}`)).join('\n') }],
});
export const arrivesCode = (title: string, cmd: string): CodeSpec => ({ title, ref: title, cmd, mcp: 'pacto_fleet_get', files: [{ name: 'declaration.yaml', kind: 'not published yet', text: `# Pacto read ${title} from what runs; no declaration of it is published yet.` }] });

// ── what every entity page shares: its Audit log, its claims, what Pacto did ─────────────
// audSection: the newest five events of the Audit log about the object (a service by name, a team, domain or
// cluster through its services). A failed read is null, which the section says is unknown; never an empty log.
export type Aud = { page: AuditPage | null; objs: string[]; label: string; match?: string };
export async function audAbout(objs: string[], label: string, match?: string): Promise<Aud> {
  const o = [...new Set(objs)].filter(Boolean).slice(0, 50);
  const page = await readAuditAbout(o.length ? o : [label], { match });
  return { page, objs: o.length ? o : [label], label, match };
}

// A claim is a dependency on a provider of a platform offering. Its phase is the provisioning status
// that provider reports for this consumer (fleet-entities consumes= and phase=); none reported is unknown.
// pin: the provider's current version and digest, the revision the claim resolves to ('' when Pacto read none)
export type Claim = { offering: string; provider: string; phase: string; required: boolean; compatibility: string; version?: string; digest?: string };
const PHASES = ['ready', 'provisioning', 'requested', 'failed', 'deleting'] as const;
export async function claimsOf(deps: Dep[], svcKey: string, name: string): Promise<Claim[]> {
  const cs = deps.filter((d) => d.offering && !d.unresolved);
  return Promise.all(cs.map(async (d) => {
    const hits = await Promise.all(PHASES.map((ph) => cached(`claim:${d.offering}:${ph}:${name}`, () => api.fleetEntities({ kinds: ['service'], consumes: d.offering, phase: ph, text: name, limit: 5 })).then((a) => (a.entities ?? []).some((e) => e.key === svcKey)).catch(() => false)));
    const i = hits.indexOf(true);
    const pd = d.key ? await detail('service', d.key).catch(() => null) : null;
    const cur = pd && isServiceDetail(pd) ? pd.service.currentRevision : undefined;
    const digest = cur?.key?.includes('@sha256:') ? cur.key.slice(cur.key.indexOf('@') + 1) : '';
    return { offering: d.offering!, provider: d.name, phase: i < 0 ? 'unknown' : PHASES[i], required: d.required, compatibility: d.compatibility, version: cur?.version ?? '', digest };
  }));
}

// winsOf: what Pacto did in the last 24 hours, each line opening the real record. Promotions and approvals
// come from the fleet feed; a golden path and a claimed offering from the contract. Nothing here is estimated.
export type Win = { t: string; s: string; h: string };
export async function feedAbout(names: string[]): Promise<FeedEvent[] | null> {
  const ans = await cached('feed:24h', () => api.fleetFeed({ window: '24h', pageSize: 200 })).catch(() => null);
  if (!ans) return null;
  const N = new Set(names);
  return (ans.events ?? []).filter((e) => N.has(e.entity.parentService || e.entity.label));
}
export function winsOf(ev: FeedEvent[] | null, o: { origin?: { path: string; revision: string }; claims?: string[]; offerings?: { offering: string; services: number }[] }): Win[] {
  const W: Win[] = [];
  const pro = (ev ?? []).filter((e) => e.type === 'promotion'); if (pro.length) W.push({ t: `${plural(pro.length, 'promotion')} went through the gate`, s: `Newest: ${pro[0].text}`, h: '#/audit' });
  const acc = (ev ?? []).filter((e) => e.type === 'approval'); if (acc.length) W.push({ t: `${plural(acc.length, 'approval')} recorded with a signed record`, s: `Newest: ${acc[0].text}`, h: '#/audit' });
  if (o.origin) W.push({ t: `Created from the golden path ${o.origin.path} ${o.origin.revision}`.trim(), s: 'It started with a valid contract, CI and the offerings the path requests', h: `#/golden-paths/${encodeURIComponent(o.origin.path)}` });
  if (o.claims?.length) W.push({ t: `Requested ${o.claims.join(', ')} through offerings`, s: 'Each claim is a contract change with an impact check; no ticket', h: `#/offerings/${encodeURIComponent(o.claims[0])}` });
  const top = (o.offerings ?? []).filter((x) => x.services).sort((a, b) => b.services - a.services)[0];
  if (top) W.push({ t: `${plural(top.services, 'service')} requested ${top.offering} through its offering`, s: 'Infrastructure through a request with closed parameters; no ticket', h: `#/offerings/${encodeURIComponent(top.offering)}` });
  return W;
}

// A row the kit's Table takes: it may be muted (an inferred row).
type Row = { _muted?: boolean };

// ── per kind ─────────────────────────────────────────────────────────────────
export type Meta = { asOf?: string; completeness?: string };
const metaOf = (m?: ProductMeta): Meta => ({ asOf: m?.asOf, completeness: m?.completeness });
export const refName = (r?: Ref) => r?.label ?? r?.key ?? '';
// The cluster and namespace of a target key (<cluster uid>/<namespace>/<Kind>/<name>) and the cluster's name from its label.
// a key a source writes in fewer segments (an evidence target's demo/kubernetes/checkout) still names its workload: its
// last segment, so a link to the target never draws empty
export const targetParts = (key: string, label = '') => { const [cl = '', ns = '', kind = '', ...rest] = key.split('/'); return { cl, ns, kind, name: rest.join('/') || key.split('/').pop() || key, clusterName: label.split(' / ')[0] || cl }; };
// workloadOf: the running workload a service nobody declared is, as the builder's workload start reads it
// (namespace/kind/name, from its k8s:<cluster/ns/kind/name> key); '' when Pacto cannot tell (no such name, more than one,
// or a key that names no workload)
export async function workloadOf(name: string): Promise<string> {
  const r = await resolve('service', name).catch(() => null);
  const k = r && 'key' in r ? r.key : '';
  if (!k.startsWith('k8s:')) return '';
  const [, ns, kind, ...rest] = decodeURIComponent(k.slice(4)).split('/');
  return ns && kind && rest.length ? `${ns}/${kind}/${rest.join('/')}` : '';
}

// The server's range verdict (satisfied, unsatisfied, unknown) in the page's words, so the glyph and the filter counts agree
export const rangeOf = (s?: string) => (s === 'satisfied' ? 'in-range' : s === 'unsatisfied' ? 'out-of-range' : 'unknown');
// owner and version: the provider's owner and current version, read on the service page only
export type Dep = Row & { key?: string; name: string; ext: boolean; required: boolean; compatibility: string; rangeStatus: string; recon: 'both' | 'declared' | 'observed'; status?: string; unresolved?: boolean; offering?: string; owner?: string; version?: string; domain?: string;
  // claim: what the contract declares for it (its ref, pacto.lock pin, behavioural requirements), read on the contract page
  claim?: components['schemas']['Fleet.DeclaredClaim'] };
export type ServiceModel = {
  kind: 'service'; name: string; key: string; team: string;
  // a golden path's template: its page offers Use this template, which starts a service from it in the builder
  // version and revKey: the newest published revision every section is built from (pageRevision); undelivered: that
  // version when it is newer than every version a target runs ('' when something runs it)
  // revisions: how many versions of it are published (a retire of the only one removes the service)
  template?: boolean; domain: string; version: string; revKey?: string; undelivered?: string; summary: string; revisions?: number;
  // a gateway service: the routes other services send through it (fleet routesBehind), each said under Is called by
  routedBy?: { service: string; route: string }[];
  // the contact routes the service declares (Edit owner starts from them); truncated when Pacto lists only some
  contacts: { type: string; value: string; purpose: string }[]; contactsTruncated: boolean;
  status: Status | null; state: string; meta: Meta;
  consumers: (Row & { name: string; state: string; domain?: string; compatibility?: string; recon?: Dep['recon'] })[]; hiddenConsumers: number; deps: Dep[];
  // the isometric neighbourhood's graph read (ringOf): callers a source observed that no contract declares, and one more
  // hop on each side; absent where the page did not read it
  seenCallers?: (RingNode & { recon: 'observed' })[]; far?: Far | null;
  // the owner the graph read of each neighbour by name, so the fleet view grouped by team groups the neighbourhood too
  owners?: Record<string, string>;
  // the environments each neighbour runs in, from the fleet view's focus read (#600 M15r): the focus groups by environment
  runsIn?: Record<string, string[]>;
  // env: the environment the target reports ('' unknown); version, match, findings and first: what it runs (version '' when no
  // revision you can see is linked to it, match '' when none is)
  targets: (Row & { key: string; name: string; cluster: string; ns: string; state: string; comp: string; env: string; version: string; match: string; findings: number; first: string })[];
  completeness: [string, string][]; sources: { key: string; label: string; status: string }[]; capabilities: string[];
  limitations: { code: string; source: string; message: string }[]; origin?: { path: string; revision: string; digest: string; behind?: { newest: string; upgrade: string } };
  offering?: string; problems: Problem[]; problemsTotal: number; code: CodeSpec;
  // the current revision's environments; null when Pacto could not read that revision
  envs: Env[] | null; envTotal: number;
  // its claims, its software inventory (null: the current revision carries none Pacto can read), the Audit log about it,
  // what Pacto did for it in the last 24 hours
  claims: Claim[]; sbom: Prov['sbom']; aud: Aud; wins: Win[];
  // the workload the current revision declares, what one of its targets runs (null: no target Pacto could read) and the
  // environments its Stages run in (null: the delivery read did not answer)
  workload: string; observed: TargetModel | null; stages: string[] | null;
  // its Stages, their clusters and the ladder they follow with its gates, for the isometric scenes (null: the delivery
  // read did not answer)
  dlv?: IsoDlv | null;
  // the ladders its Stages follow (null: the delivery read did not answer)
  ladders: Pick<components['schemas']['DeliveryLadder'], 'id' | 'name' | 'provenance' | 'source'>[] | null;
  // the newest CI gate records of the service (clear, blocked or unverified); null when Pacto read no run records
  runs: Run[] | null;
  // each Stage's error budget the promoter last read; null when Pacto could not ask (unknown, never a pass)
  budgets: ServiceErrorBudgets | null;
  // the service's 30-day cost from the OpenCost sources (fleet-cost by service): null when Pacto could not read it
  cost: Cost | null;
  // where runtime details live: the contract's own observability readiness claim (a URL it declares), never a provider Pacto reads
  obsUrl: string;
  // the worst running revision's vulnerability state (else the newest's); null when no source read vulnerability evidence
  security: Security | null;
  // a composed service (#452 composable blocks): its configurations folded under their heads (stackOf); absent when nothing
  // folds and no required need is empty
  stack?: Stack;
  // the services whose newest revision sends to it through a use (fleet sendsHere): where each runs and its tenant
  sendsHere?: SendsHere[];
};
// One configuration of a composed service: the title of the offering it claims (its schema's title, else the offering its
// ref names) and its provisioning phase, the worst any environment reports ('Unknown' when none does, never Ready)
export type StackCfg = { name: string; title: string; offering: string; phase: string };
// heads: each head with its parts; shared: each part two or more heads need, which folds under none of them; empty: each
// required need a configuration leaves unset, with the offering it needs and the service's other configurations of that
// offering, which could fill it (the sheet's Use <existing>)
export type Stack = { heads: (StackCfg & { parts: StackCfg[] })[]; shared: (StackCfg & { heads: string[] })[]; empty: { configuration: string; path: string; offering: string; existing: string[] }[] };
export type SendsHere = components['schemas']['Fleet.UseConsumer'];
// The contract text of service name's published (else current) revision, as the fleet read it; '' when Pacto could not
// read it. What Ask for access edits when the registry lists no block of the service (the browser demo).
export async function contractOf(name: string): Promise<string> {
  const l = await cached(`svc-key:${name}`, () => api.fleetEntities({ kinds: ['service'], name, limit: 5 })).catch(() => null);
  const key = l?.entities?.find((e) => e.label === name)?.key;
  const d = key ? await detail('service', key).catch(() => null) : null;
  const rev = d && isServiceDetail(d) ? pageRevision(d.service)?.key : undefined;
  return rev ? (await ask('fleetRevisionDocument', rev, 'pacto.yaml').catch(() => null))?.document?.content ?? '' : '';
}
// The title of each configuration of a service, by name: the offering's schema title, else the offering its ref names;
// {} when Pacto could not read the service. What a provision's changes are grouped under (provisionGroups).
export async function configTitles(name: string): Promise<Record<string, string>> {
  const l = await cached(`svc-key:${name}`, () => api.fleetEntities({ kinds: ['service'], name, limit: 5 })).catch(() => null);
  const key = l?.entities?.find((e) => e.label === name)?.key;
  const d = key ? await detail('service', key).catch(() => null) : null;
  if (!d || !isServiceDetail(d)) return {};
  return Object.fromEntries((d.service.configurations?.items ?? []).map((c) => [c.name, c.content?.title || (c.ref ? offeringOfRef(c.ref) : '')] as const).filter(([, t]) => t));
}
// A provision's changes grouped by the head each is a part of (partOf), under the head's title; a part two heads share
// (sharedBy) apart, and a change of no head alone. Heads keep the order their first change has.
type PChange = { configuration: string; partOf?: string; sharedBy?: string[] | null };
export function provisionGroups<C extends PChange>(changes: readonly C[], titles: Record<string, string> = {}): { heads: { head: string; title: string; changes: C[] }[]; shared: C[]; alone: C[] } {
  const heads = new Map<string, C[]>(), shared: C[] = [], alone: C[] = [];
  const isHead = new Set(changes.map((c) => c.partOf).filter(Boolean));
  for (const c of changes) {
    const h = c.sharedBy?.length ? '' : c.partOf || (isHead.has(c.configuration) ? c.configuration : '');
    if (c.sharedBy?.length) shared.push(c); else if (h) (heads.get(h) ?? heads.set(h, []).get(h)!).push(c); else alone.push(c);
  }
  return { heads: [...heads].map(([head, cs]) => ({ head, title: titles[head] || head, changes: cs.sort((a, b) => Number(a.configuration !== head) - Number(b.configuration !== head)) })), shared, alone };
}
const PH_RANK: Record<string, number> = { Failed: 0, Unknown: 1, Requested: 2, Provisioning: 2, Deleting: 2, Ready: 3 };
// stackOf reads the fold the fleet answers (ServiceParts) with each configuration's offering title and phase; null when
// the service folds nothing and leaves no need empty
export function stackOf(s: Pick<ServiceEntityDetail['service'], 'parts' | 'configurations' | 'consumedOfferings'>): Stack | null {
  const P = s.parts;
  if (!P || (!Object.keys(P.head ?? {}).length && !Object.keys(P.shared ?? {}).length && !P.empty?.length)) return null;
  const phase = new Map<string, string>();
  for (const u of s.consumedOfferings?.items ?? []) {
    const one = (u.requested ?? []).length === 1 ? u.requested![0].entry : '';
    // the worst phase any environment reports: Ready only when every report says so
    for (const p of u.provisioning ?? []) { const c = p.entry || one, was = phase.get(c); if (c && (was === undefined || PH_RANK[p.phase] < PH_RANK[was])) phase.set(c, p.phase); }
  }
  const cfgs = new Map((s.configurations?.items ?? []).map((c) => [c.name, c]));
  const cfg = (name: string): StackCfg => { const c = cfgs.get(name); const offering = c?.ref ? offeringOfRef(c.ref) : ''; return { name, title: c?.content?.title || offering || name, offering, phase: phase.get(name) ?? 'Unknown' }; };
  const head = P.head ?? {}, shared = P.shared ?? {};
  const heads = [...new Set([...Object.values(head), ...Object.values(shared).flatMap((h) => h ?? [])])].sort();
  return { heads: heads.map((h) => ({ ...cfg(h), parts: Object.keys(head).filter((p) => head[p] === h).sort().map(cfg) })),
    shared: Object.keys(shared).sort().map((p) => ({ ...cfg(p), heads: shared[p] ?? [] })),
    empty: (P.empty ?? []).map((e) => ({ ...e, existing: [...cfgs.values()].filter((c) => c.name !== e.configuration && c.ref && offeringOfRef(c.ref) === e.offering).map((c) => c.name).sort() })) };
}
export type Security = { version: string; status: string; reason: string; packages: number; format: string; open: { critical: number; high: number; medium: number; low: number; unknown: number }; notAffected: number; exceptions: number; lastScan: string; scanner: string; sbomRef: string;
  // the open vulnerabilities, most severe first (at most 20): the package each is in and the version that fixes it
  findings: { id: string; pkg: string; version: string; sev: string; fix: string }[] };
// securityOf: the service's worst running revision's security summary, else its newest revision's
export function securityOf(s: ServiceEntityDetail['service']): Security | null {
  const r = s.security?.running?.[0] ?? s.security?.newest;
  if (!r) return null;
  const x = r.security;
  return { version: r.revision.version ?? '', status: x.status, reason: x.reason ?? '', packages: x.packages, format: [SBOM_FORMAT[x.sbomFormat ?? ''] ?? '', x.sbomFormat ? x.sbomVersion : ''].filter(Boolean).join(' '), open: x.open, notAffected: x.vex?.notAffected ?? 0, exceptions: x.exceptions, lastScan: x.lastScan ?? '', scanner: x.scanner ?? '', sbomRef: x.sbomRef ?? '',
    findings: (x.findings ?? []).map((f) => ({ id: f.id, pkg: f.package, version: f.version ?? '', sev: f.severity, fix: f.fixedIn ?? '' })) };
}

// obsUrlOf: the first observability URL the contract declares: the evidence of its observability readiness claim, else
// a metadata entry whose key names observability, when it is an http(s) URL
export const obsUrlOf = (r: RevisionEntityDetail['revision']): string =>
  [...((r.readiness as { checks?: { items?: { category?: string; evidence?: string }[] } } | undefined)?.checks?.items ?? []).map((c) => c.category === 'observability' ? c.evidence ?? '' : ''),
    ...((r.metadata as { items?: { key?: string; value?: string }[] } | undefined)?.items ?? []).map((m) => /(^|[/.])observability$/.test(m.key ?? '') ? m.value ?? '' : '')].find((e) => /^https?:\/\//.test(e)) ?? '';
export type Run = { id: string; kind: string; rev: string; at: string; verdict: string; outcome: string; consumers: number | null };
export type ServiceExtras = { budgets?: ServiceErrorBudgets | null; cost?: Cost | null; claims: Claim[]; aud: Aud; wins: Win[]; observed?: TargetModel | null; stages?: string[] | null; dlv?: IsoDlv | null; ladders?: ServiceModel['ladders']; runs?: Run[] | null };
// recentRuns: the five newest gate records of one service, one read per verdict; any read that fails makes it unknown
export async function recentRuns(name: string): Promise<Run[] | null> {
  const reads = await Promise.all(['clear', 'blocked', 'unverified'].map((metric) => cached(`runs:${name}:${metric}`, () => api.statsRecords({ metric: metric as 'clear', service: name, limit: 5 })).catch(() => null)));
  if (reads.some((r) => !r)) return null;
  return reads.flatMap((r) => r!.items ?? []).map(({ record: x }) => ({ id: x.id, kind: x.kind, rev: x.newRevision || x.version || '', at: x.recordedAt, verdict: x.gate?.verdict ?? 'unknown', outcome: x.outcome || x.classification || '', consumers: x.consumers ? x.consumers.blocking + x.consumers.compatible + x.consumers.unclassified : null }))
    .sort((a, b) => b.at.localeCompare(a.at)).slice(0, 5);
}
type Contacts = { items?: { type?: string; value?: string; purpose?: string }[] | null; truncated?: boolean } | undefined;
export const contactsOf = (cs: Contacts) => ({ contacts: (cs?.items ?? []).map((c) => ({ type: c.type ?? 'other', value: c.value ?? '', purpose: c.purpose ?? '' })), contactsTruncated: !cs || !!cs.truncated });
// One more hop and the observed callers (#600 M15n2), from the fleet map's focus read, the graph the fleet map draws: its
// callers a source observed that no contract declares (and so no dependents list holds), and the callers of its callers
// and the dependencies of its dependencies, with the calls between them. Each column states its true total.
export type RingNode = { name: string; key?: string; state?: string; domain?: string; inferred?: boolean; external?: boolean; href?: string };
export type Far = { callers: RingNode[]; callees: RingNode[]; callersTotal: number; calleesTotal: number; links: [string, string][] };
// serviceNames is the fleet's services as every count and picker of them says it (cold test 5 C6): each name once,
// with more when the read stopped before the end, so no screen counts entity rows as services. null: it did not answer.
// total: the services the fleet holds, as the read's total states it (names when the read reached the end)
export type ServiceNames = { names: string[]; owners: Record<string, string>; domains: Record<string, string>; more: boolean; total: number };
export async function serviceNames(): Promise<ServiceNames | null> {
  const r = await api.fleetEntities({ kinds: ['service'], limit: 500 }).catch(() => null);
  if (!r) return null;
  const ents = r.entities ?? [];
  return { names: [...new Set(ents.map((e) => e.label))].sort(), owners: Object.fromEntries(ents.filter((e) => e.owner).map((e) => [e.label, e.owner!])),
    domains: Object.fromEntries(ents.filter((e) => e.businessDomain).map((e) => [e.label, e.businessDomain!])), more: (r.total ?? ents.length) > ents.length, total: Math.max(r.total ?? 0, ents.length) };
}
// serviceWords (builder round 10 C18): the one count of services every door reads, saying what it counts: the ones the
// person's teams own (what they can change) of the fleet's; a person on no team (a local dashboard) changes them all
export function serviceWords(sn: ServiceNames, teams: readonly string[]): string {
  const fleet = sn.more ? sn.total : sn.names.length, mine = new Set(teams.map((t) => t.replace(/^team-/, '')));
  if (!mine.size) return `${fleet.toLocaleString('en-US')} ${fleet === 1 ? 'service' : 'services'} to change`;
  const yours = Object.values(sn.owners).filter((o) => mine.has(o.replace(/^team-/, ''))).length;
  return `${yours.toLocaleString('en-US')} your team can change · ${fleet.toLocaleString('en-US')} in the fleet`;
}
// teamDomain is the business domain a new service of team starts in (cold test 5 C12): the one most of the team's
// services are in, '' when none of them names one
export function teamDomain(sn: ServiceNames | null | undefined, team: string): string {
  const n = new Map<string, number>();
  for (const [s, o] of Object.entries(sn?.owners ?? {})) { const d = sn?.domains[s]; if (o === team && d) n.set(d, (n.get(d) ?? 0) + 1); }
  return [...n].sort((a, b) => b[1] - a[1])[0]?.[0] ?? '';
}
// callersOf is who calls a service, as every count and list of its callers says it (cold test 5 C6): the services that
// declare it, then the ones that route through it when it is a gateway, each once
export const callersOf = (m: Pick<ServiceModel, 'consumers'> & { routedBy?: ServiceModel['routedBy'] }): { name: string; how: string }[] =>
  [...m.consumers.map((c) => ({ name: c.name, how: '' })), ...(m.routedBy ?? []).filter((r, i, A) => !m.consumers.some((c) => c.name === r.service) && A.findIndex((x) => x.service === r.service) === i).map((r) => ({ name: r.service, how: `route ${r.route}` }))];
export function ringOf(m: Pick<ServiceModel, 'consumers'>, a: FleetMapFocusAnswer): { seenCallers: NonNullable<ServiceModel['seenCallers']>; far: Far; owners: Record<string, string>; runsIn: Record<string, string[]> } {
  const dom = new Map<string, string>(); const nm = new Map<string, string>();
  for (const e of a.edges ?? []) for (const r of [e.from, e.to]) { if (r.businessDomain) dom.set(r.key, r.businessDomain); nm.set(r.key, refName(r)); }
  const col = (hop: number) => a.columns?.find((c) => c.hop === hop);
  const node = (n: NonNullable<NonNullable<FleetMapFocusAnswer['columns']>[number]['nodes']>[number]): RingNode => ({ name: n.label || n.name, key: n.key, state: n.inferred ? 'inferred' : complianceTone(n.status), domain: n.businessDomain || dom.get(n.key), inferred: !!n.inferred, ...(n.external ? { external: true } : {}) });
  const known = new Set(m.consumers.map((c) => c.name));
  const seenCallers = (col(-1)?.nodes ?? []).map(node).filter((n) => !known.has(n.name)).map((n) => ({ ...n, recon: 'observed' as const }));
  const far = col(-2), farR = col(2);
  const owners: Record<string, string> = {}, runsIn: Record<string, string[]> = {};
  for (const n of [a.focus, ...(a.columns ?? []).flatMap((c) => c.nodes ?? [])]) { if (!n) continue; if (n.owner) owners[n.label || n.name] = n.owner; if (n.environments?.length) runsIn[n.label || n.name] = n.environments; }
  return { owners, runsIn, seenCallers, far: { callers: (far?.nodes ?? []).map(node), callees: (farR?.nodes ?? []).map(node), callersTotal: far?.total ?? 0, calleesTotal: farR?.total ?? 0,
    links: (a.edges ?? []).map((e) => [nm.get(e.from.key) ?? e.from.key, nm.get(e.to.key) ?? e.to.key] as [string, string]) } };
}
// withRing adds ringOf to a service model; a failed read leaves the declared neighbourhood as it is, never a guess
async function withRing<T extends ServiceModel>(m: T): Promise<T> {
  const a = await cached(`ring:${m.key}`, () => api.fleetMapFocus({ service: m.key, hops: 2 })).catch(() => null);
  return a ? { ...m, ...ringOf(m, a) } : m;
}
export function serviceModel(d: ServiceEntityDetail, ref: ProductEntityRef | undefined, problems: { list: Problem[]; total: number }, code: CodeSpec, rev?: NarrowedEntityDetail | null, x: ServiceExtras = { claims: [], aud: { page: null, objs: [], label: '' }, wins: [] }): ServiceModel {
  const rv = rev && isRevisionDetail(rev) ? rev.revision : null;
  const s = d.service, name = d.entity.label || d.entity.key, key = d.entity.key;
  const rel = s.relationships?.items ?? [];
  const deps: Dep[] = rel.filter((r) => r.relation === 'dependency' && r.from?.key === key && r.to).map((r) => {
    const c = r.declaredClaims?.items?.[0];
    return { key: r.to!.key, name: refName(r.to), ext: r.to!.kind === 'external', required: c?.required ?? true, compatibility: c?.compatibility ?? '', rangeStatus: rangeOf(c?.rangeStatus), recon: r.expected && r.observed ? 'both' : r.expected ? 'declared' : 'observed', status: r.to!.status, offering: r.to!.offering, domain: r.to!.businessDomain };
  });
  for (const u of s.unresolvedDependencies?.items ?? []) deps.push({ name: (u as { name?: string }).name ?? '', ext: false, required: true, compatibility: (u as { compatibility?: string }).compatibility ?? '', rangeStatus: 'unresolved', recon: 'declared', unresolved: true });
  const o = s.origin;
  // a service carries no contact routes (only a revision does: fleet OwnershipInfo.Contacts), so Edit owner starts from the
  // current revision's; with no revision read they are unknown and Edit owner leaves them as they are
  return {
    ...contactsOf(rv?.ownership?.contacts ?? s.ownership?.contacts),
    kind: 'service', name, key, template: !!d.entity.template, team: s.ownership?.owner ?? '', // the business domain, the one the lists show; s.domain is the registry path, never a domain
    domain: d.entity.businessDomain || '', version: pageRevision(s)?.version ?? '', revKey: pageRevision(s)?.key, revisions: s.revisions?.total,
    routedBy: (s.routesBehind ?? []).map((r) => ({ service: r.service, route: r.route })),
    // a version that runs is delivered, whatever revision key it carries (cold test 11 C14: one rule, from where versions run)
    undelivered: s.publishedRevision && s.currentRevision && s.publishedRevision.version !== s.currentRevision.version ? s.publishedRevision.version ?? '' : '',
    summary: ref?.summary ?? '', status: withFindings(statusOf(d.entityStatus), problems.list), state: complianceTone(d.entity.status), meta: metaOf(d.meta),
    // each caller with the range it accepts and whether a contract declares the call, a source observed it or both
    consumers: (s.dependents?.items ?? []).map((c) => { const r = rel.find((x) => x.relation === 'dependency' && x.to?.key === key && x.from?.key === c.key); return { name: refName(c), state: complianceTone(c.status), domain: c.businessDomain, compatibility: r?.declaredClaims?.items?.[0]?.compatibility ?? '', recon: r ? (r.expected && r.observed ? 'both' : r.expected ? 'declared' : 'observed') : undefined }; }), hiddenConsumers: s.hiddenDependents ?? 0, deps,
    targets: (s.deployments?.items ?? []).map((t) => { const p = targetParts(t.key, t.label); return { key: t.key, name: p.name, cluster: p.clusterName, ns: p.ns, state: complianceTone(t.status), comp: t.status ?? 'Unknown', env: envName(t.environment ?? ''), version: t.running?.version ?? '', match: t.running?.match ?? '', findings: t.running?.findings ?? 0, first: t.running?.firstFinding ?? '' }; }),
    completeness: (s.contractCompleteness?.sections ?? []).map((x) => [x.section, x.state]),
    sources: (s.sources?.items ?? []).map((x) => ({ key: x.key, label: x.label || x.key, status: x.status ?? 'unknown' })), capabilities: (s.capabilities?.items ?? []) as string[],
    limitations: (s.limitations?.items ?? []).map((l) => { const x = l as { code?: string; source?: string; message?: string }; return { code: x.code ?? '', source: x.source ?? '', message: x.message ?? '' }; }),
    // goldenPath and revision are entity refs: the path's name and the revision's version, never the object itself
    origin: o?.goldenPath ? { path: refName(o.goldenPath), revision: o.revision?.version ?? '', digest: o.digest || '', ...(o.behind ? { behind: { newest: o.behind.newest, upgrade: o.behind.upgrade } } : {}) } : undefined,
    offering: ref?.offering, problems: problems.list, problemsTotal: problems.total, code,
    envs: rv ? envsOf(rv) : null, envTotal: rv?.environments?.total ?? 0,
    claims: x.claims, sbom: rv ? provOf(rv).sbom : null, aud: x.aud, wins: x.wins,
    workload: rv?.workload ?? '', observed: x.observed ?? null, stages: x.stages ?? null, dlv: x.dlv ?? null, ladders: x.ladders ?? null, runs: x.runs ?? null, budgets: x.budgets ?? null, cost: x.cost ?? null, obsUrl: rv ? obsUrlOf(rv) : '',
    security: securityOf(s),
    ...(((st) => (st ? { stack: st } : {}))(stackOf(s))), ...(s.sendsHere?.length ? { sendsHere: s.sendsHere } : {}),
  };
}

export type InferredModel = {
  kind: 'inferred'; name: string; key: string; label: string; scope: string; workload: string; image: string; meta: Meta;
  sources: { key: string; label: string; status: string }[]; fields: { path: string; accept: string; value: string; source: string; accepted: boolean }[];
  // what Pacto saw, by kind of evidence: the workload a cluster source observed and
  // each catalog record a source outside every contract reports, with the source that read it
  seen: { label: string; sub: string; src: string; how: 'observed' | 'inferred' }[];
  declare: components['schemas']['DeclareAnswer'] | null; code: CodeSpec; aud: Aud; consumers?: number;
};
// a proposed service field as the page names it: service.owner team:x is owner.team x; it stays out of the contract
// until accepted, so it reads proposed (on) by default
const svcFields = (declare: InferredModel['declare'], field: 'service.owner' | 'service.domain') => (declare?.plan?.fields ?? []).filter((f) => f.field === field).map((f) => {
  const [kind, name] = f.field === 'service.owner' && f.value.includes(':') ? f.value.split(/:(.*)/s) : ['', f.value];
  return { path: kind ? `owner.${kind}` : f.field, accept: f.field, value: name, source: f.source, accepted: true };
});
// a catalog source's id names its tool (backstage-catalog), an owner file's its file (acme-billing-codeowners): the
// figure names the tool or the file
const srcKind = (id: string) => (/^backstage\b/.test(id) ? 'Backstage' : /codeowners$/i.test(id) ? 'CODEOWNERS' : id);
function seenOf(s: ServiceEntityDetail['service'], name: string, ref: ProductEntityRef | undefined, kind: string, tools: Map<string, string>): InferredModel['seen'] {
  const out: InferredModel['seen'] = [];
  if (kind) out.push({ label: 'Workload', sub: `${kind} ${ref?.scope ? ref.scope + '/' : ''}${name}`, src: s.sources?.items?.find((x) => x.status === 'available')?.key ?? s.sources?.items?.[0]?.key ?? '', how: 'observed' });
  // each observed call, by the tool that saw it: the
  // source's provider row that reads observed edges, else the source's own name
  const lab = new Map((s.sources?.items ?? []).map((x) => [x.key, x.label || x.key]));
  // an edge to or from a workload no contract describes is inferred from what was seen, so it draws dashed; one node per
  // source, naming its first call and how many more it saw
  const end = (r: Parameters<typeof refName>[0]) => { const l = refName(r); return l.startsWith('k8s:') ? l.slice(l.lastIndexOf('/') + 1) : l; };
  const by = new Map<string, { first: string; n: number; observed: boolean }>();
  for (const e of s.relationships?.items ?? []) if (e.observed || e.inferred) for (const o of e.observationSources?.items ?? []) {
    const g = by.get(o.source);
    if (g) { g.n++; g.observed ||= e.observed; } else by.set(o.source, { first: `${end(e.from)} → ${end(e.to)}`, n: 1, observed: e.observed });
  }
  for (const [src, g] of by) out.push({ label: tools.get(src) ?? lab.get(src) ?? src, sub: g.n > 1 ? `${g.first} and ${plural(g.n - 1, 'more edge')}` : g.first, src, how: g.observed ? 'observed' : 'inferred' });
  // the owner a source outside every contract reports, by the source that read it,
  // then the business domain a catalog reports
  const o = s.ownership?.inferred;
  if (o) out.push({ label: srcKind(o.source), sub: o.where || o.value, src: o.source, how: 'inferred' });
  const f = s.inferredBusinessDomain;
  if (f) out.push({ label: srcKind(f.source), sub: `system ${f.value}`, src: f.source, how: 'inferred' });
  return out;
}
export function inferredModel(d: ServiceEntityDetail, name: string, ref: ProductEntityRef | undefined, declare: InferredModel['declare'], code: CodeSpec, aud: Aud = { page: null, objs: [name], label: name }, tools = new Map<string, string>()): InferredModel {
  const s = d.service;
  const w = s.workload as { kind?: string; image?: string } | undefined;
  return {
    kind: 'inferred', name, key: d.entity.key, label: d.entity.label, scope: ref?.scope ?? '', workload: w?.kind ?? ref?.secondary ?? '', image: w?.image ?? ref?.image ?? '', meta: metaOf(d.meta),
    sources: (s.sources?.items ?? []).map((x) => ({ key: x.key, label: x.label || x.key, status: x.status ?? 'unknown' })),
    seen: seenOf(s, name, ref, w?.kind ?? ref?.secondary ?? '', tools),
    // what a contract would say: the owner a label or catalog proposes, each range the cluster read proposes and the
    // domain a catalog proposes, in their order; a range nobody proposes stays unknown and comes first, so the
    // figure's cap never hides its mark
    fields: [...svcFields(declare, 'service.owner'), ...[...(declare?.plan?.ranges ?? [])].sort((a, b) => +!!a.proposed - +!!b.proposed).map((r) => ({ path: `dependencies.${r.dependency}`, accept: r.dependency, value: r.proposed || r.compatibility, source: r.observed ? `observed ${r.observed}` : 'no version observed', accepted: !!r.proposed })), ...svcFields(declare, 'service.domain')],
    // its consumers: those a contract declares, else the callers Pacto saw (a service nobody declared has no declared ones)
    declare, code, aud, consumers: s.dependents?.total || new Set((s.relationships?.items ?? []).filter((e) => e.to?.key === d.entity.key).map((e) => e.from?.key)).size,
  };
}

// A service a platform producer contributed as a signed inferred record: who told Pacto, where the record lives and
// what it says the service calls. It never clears a gate; a declared contract with the same name replaces it.
export type ContributedModel = {
  kind: 'contributed'; name: string; key: string; meta: Meta; producer: string; ref: string; repository: string; keyId: string;
  asOf: string; readAt: string; stale: boolean; newerRefused: string; calls: string[]; code: CodeSpec;
};
export function contributedModel(d: ServiceEntityDetail, name: string, code: CodeSpec): ContributedModel {
  const c = d.service.contribution!;
  return {
    kind: 'contributed', name, key: d.entity.key, meta: metaOf(d.meta), producer: c.producer, ref: c.ref, repository: c.repository, keyId: c.keyId ?? '',
    asOf: c.asOf ?? '', readAt: c.readAt ?? '', stale: !!c.stale, newerRefused: c.newerRefused ?? '', calls: (d.service.calls?.items ?? []).map(refName), code,
  };
}

export async function loadService(name: string) {
  const r = await resolve('service', name);
  if (!r || 'candidates' in r) return { name, candidates: r && 'candidates' in r ? r.candidates : [] };
  const d = await detail('service', r.key);
  if (!d || !isServiceDetail(d)) return { name, candidates: [] };
  if (d.entity.declaration === 'inferred' && d.service.contribution) return { model: contributedModel(d, name, arrivesCode(name, `pacto fleet get service:${d.entity.key}`)) };
  if (d.entity.declaration === 'inferred') {
    // the declaration plan writes nothing: it is what a contract would say, and the Code view shows its YAML
    const declare = await cached(`declare:${d.entity.key}`, () => api.fleetDeclare({ serviceKey: d.entity.key })).catch(() => null);
    const cmd = declare?.command || `pacto block plan service --start workload:${name}`;
    const code: CodeSpec = declare?.plan ? { title: `service ${name}`, ref: declare.plan.bundleRepo, cmd, mcp: 'pacto_fleet_explain', files: [{ name: 'pacto.yaml', kind: 'proposed contract, not published', text: declare.plan.contract.text }] } : arrivesCode(name, cmd);
    // the tool each source reads observed calls with (Istio for the mesh source), by its provider row
    const prov = await cached('providers', () => api.fleetProviders()).catch(() => null);
    const tools = new Map((prov?.providers ?? []).filter((p) => p.usedFor?.includes('observed-edges')).map((p) => [p.source, p.name]));
    return { model: inferredModel(d, name, r.ref, declare, code, await audAbout([name], name), tools) };
  }
  const cur = pageRevision(d.service)?.key;
  const pre = serviceModel(d, r.ref, { list: [], total: 0 }, arrivesCode(name, ''));
  const [problems, code, rev, claims, aud, ev] = await Promise.all([problemsOf({ service: d.entity.key }, d.service.ownership?.owner), serviceCode(name, r.key), cur ? detail('revision', cur).catch(() => null) : null,
    claimsOf(pre.deps, d.entity.key, name), audAbout([name], name), feedAbout([name])]);
  const wins = winsOf(ev, { origin: pre.origin, claims: claims.map((c) => c.offering) });
  // what runs: the first target's observed runtime; where it is delivered: its Stages' environments (one read each, cached)
  // each Stage's error budget the promoter last read (null: Pacto could not ask, so unknown, never a pass)
  const [t0, dlv, runs, budgets, order] = await Promise.all([pre.targets[0] ? detail('target', pre.targets[0].key).catch(() => null) : null, readEnvironments({ service: name }).catch(() => null), recentRuns(name),
    cached(`budgets:${r.key}`, () => api.fleetServiceBudgets(r.key)).then((b) => b ?? null, () => null), platformOrder()]);
  // what the service cost over 30 days, read for its owner's services (a failed read is unknown, never zero)
  const owner = d.service.ownership?.owner;
  const cost = await readCost('service', '30d', owner ? [owner] : []).catch(() => null);
  const observed = t0 && isTargetDetail(t0) ? targetModel(t0) : null;
  const stages = stagesOf(dlv, name, order);
  // the ladders the delivery read lists for this one service: the ones its Stages follow
  const ladders = dlv ? (dlv.ladders ?? []).filter((l) => l.services > 0).map((l) => ({ id: l.id, name: l.name, provenance: l.provenance, source: l.source })) : null;
  // each provider's owner and current version, as the figure names a dependency (one cached read each)
  const provs = await Promise.all(pre.deps.map((x) => (x.key && !x.ext ? detail('service', x.key).catch(() => null) : null)));
  const sm = serviceModel(d, r.ref, problems, code ?? arrivesCode(name, `pacto fleet get service:${name}`), rev, { claims, aud, wins, observed, stages, dlv: isoDlv(dlv, name, pre.targets, order), ladders, runs, budgets, cost });
  sm.deps = sm.deps.map((x) => { const pd = provs[pre.deps.findIndex((y) => y.key && y.key === x.key)]; return pd && isServiceDetail(pd) ? { ...x, owner: pd.service.ownership?.owner ?? '', version: pd.service.currentRevision?.version ?? '' } : x; });
  return { model: await withRing(sm) };
}

// The service as the isometric neighbourhood draws it (#600 M15e), from reads its page already made: its detail and its
// delivery read. The offerings it consumes are its dependencies on an offering; whether each claim is ready is not read
// here, so it is unknown.
export function isoModel(d: ServiceEntityDetail, dlv: DeliveryEnvironments | null, order?: string[]): ServiceModel {
  const pre = serviceModel(d, undefined, { list: [], total: 0 }, arrivesCode('', ''));
  const claims = pre.deps.filter((x) => x.offering && !x.unresolved).map((x) => ({ offering: x.offering!, provider: x.name, phase: 'unknown', required: x.required, compatibility: x.compatibility }));
  return { ...pre, claims, stages: stagesOf(dlv, pre.name, order), dlv: isoDlv(dlv, pre.name, pre.targets, order) };
}
// the environments a service's Stages deliver, in the delivery read's order: the service's own environments, which every
// page and the builder's review name (cold test 2, C1); null when the delivery read did not answer
// in the platform's one environment order (cold test 5 C6)
export const stagesOf = (dlv: DeliveryEnvironments | null, name: string, platform?: string[]): string[] | null => (dlv ? byEnvOrder([...new Set((dlv.environments ?? []).filter((e) => e.service === name).map((e) => e.environment))], platform ?? envOrderOf(dlv)) : null);
// platformOrder is the platform's one environment order, from the unscoped environments read every page shares
export const platformOrder = (): Promise<string[] | undefined> => readEnvironments().then((e) => { const o = envOrderOf(e); knowPlatform(o); return o; }, () => undefined);
// loadIso reads one declared service for an isometric scene (Home's Details, the Stage page); null when it is not one
export async function loadIso(name: string): Promise<ServiceModel | null> {
  const r = await resolve('service', name).catch(() => null);
  if (!r || 'candidates' in r) return null;
  const d = await detail('service', r.key).catch(() => null);
  if (!d || !isServiceDetail(d) || d.entity.declaration === 'inferred') return null;
  const [dlv, order] = await Promise.all([readEnvironments({ service: name }).catch(() => null), platformOrder()]);
  return withRing(isoModel(d, dlv, order));
}

// A model with no contract is still a model (#600 M15n3): an inferred service or an external system draws its
// neighbourhood from the graph Pacto reads, the callers and dependencies it observed, with no owner, version or delivery.
// null when Pacto reads neither.
const bare = (p: Pick<ServiceModel, 'name' | 'key' | 'consumers' | 'deps'> & Partial<ServiceModel>): ServiceModel => ({
  kind: 'service', team: '', domain: '', version: '', summary: '', contacts: [], contactsTruncated: false, status: null, state: 'inferred', meta: {} as Meta, hiddenConsumers: 0,
  targets: [], completeness: [], sources: [], capabilities: [], limitations: [], problems: [], problemsTotal: 0, code: arrivesCode('', ''), envs: null, envTotal: 0, claims: [], sbom: null as unknown as ServiceModel['sbom'],
  aud: { page: null, objs: [], label: '' }, wins: [], workload: '', observed: null, stages: null, dlv: null, ladders: null, runs: null, budgets: null, cost: null, obsUrl: '', security: null, ...p });
export async function loadFocus(name: string): Promise<ServiceModel | null> {
  const m = await loadIso(name); if (m) return m;
  const s = await resolve('service', name).catch(() => null);
  if (s && !('candidates' in s)) {
    const a = await cached(`ring:${s.key}`, () => api.fleetMapFocus({ service: s.key, hops: 2 })).catch(() => null);
    if (!a) return null;
    const col = (h: number) => a.columns?.find((c) => c.hop === h)?.nodes ?? [];
    const node = (n: (typeof a.focus)) => ({ name: n.label || n.name, key: n.key, state: n.inferred ? 'inferred' : complianceTone(n.status), inferred: !!n.inferred });
    const consumers = col(-1).map((n) => ({ ...node(n), recon: 'observed' as const }));
    const deps: Dep[] = col(1).map((n) => ({ key: n.key, name: n.label || n.name, ext: !!n.external, required: false, compatibility: '', rangeStatus: 'unknown', recon: 'observed', status: n.status }));
    const base = bare({ name, key: s.key, consumers, deps, domain: a.group || '', meta: a.meta as Meta });
    return { ...base, ...ringOf(base, a), seenCallers: [] };
  }
  const x = await resolve('external', name).catch(() => null);
  if (!x || 'candidates' in x) return null;
  const nb = await cached(`nb:ext:${x.key}`, () => api.fleetNeighborhood({ kind: 'external', key: x.key, direction: 'both', depth: 1, maxNodes: 40 })).catch(() => null);
  if (!nb) return null;
  const consumers = (nb.edges ?? []).filter((e) => e.to?.key === x.key && e.from).map((e) => ({ name: e.from!.label || e.from!.key, key: e.from!.key, state: 'unknown', domain: e.from!.businessDomain || undefined, recon: 'observed' as const }));
  return bare({ name, key: x.key, consumers, deps: [], state: 'ok', meta: nb.meta as Meta, team: 'external system' });
}

// The service's Code as its page and its Changes page show it (codeFor(['services', name]) on both): the
// current revision's contract with its drift, then its Stages. null for a key that is not a declared service.
export async function serviceCode(name: string, key: string): Promise<CodeSpec | null> {
  const d = await detail('service', key).catch(() => null);
  if (!d || !isServiceDetail(d) || d.entity.declaration === 'inferred') return null;
  const cmd = `pacto fleet get service:${name}`;
  const cur = pageRevision(d.service)?.key;
  const [code, dlv, rev] = await Promise.all([codeFor(name, cur, cmd).catch(() => arrivesCode(name, cmd)), readEnvironments({ service: name }).catch(() => null), cur ? detail('revision', cur).catch(() => null) : null]);
  const deployments = d.service.deployments?.items ?? [];
  const id = rev && isRevisionDetail(rev) ? (rev.revision as { identity?: { requestedRef?: string; resolvedRef?: string } }).identity : undefined;
  return withDrift(withStageFiles(withPactoCR(code, name, id?.requestedRef || id?.resolvedRef || '', deployments[0]?.key), name, dlv), deployments);
}

// The service.yaml: the Pacto resource the operator reconciles for the service, its contract by the reference
// Pacto read it from and its first workload as the target (none: a reference-only contract). A contract read from no
// reference has no resource to show.
function withPactoCR(code: CodeSpec, name: string, ref: string, target?: string): CodeSpec {
  const f0 = code.files[0];
  if (!ref || !f0 || f0.kind !== 'contract') return code;
  const t = target ? targetParts(target) : null;
  const text = `apiVersion: pacto.trianalab.io/v1\nkind: Pacto\nmetadata:\n  name: ${name}${t?.ns ? `\n  namespace: ${t.ns}` : ''}\nspec:\n  contractRef:\n    oci: ${ref.replace(/^oci:\/\//, "")}${t?.name ? `\n  target:\n    workloadRef:\n      kind: ${t.kind}\n      name: ${t.name}` : ''}`;
  return { ...code, files: [f0, { name: 'service.yaml', kind: 'Pacto CR', text }, ...code.files.slice(1)] };
}

// the Code of a service and of its contract: the contract, then the Stages of its first two environments (one per
// environment: a Stage placed on several clusters is listed once per cluster), as the delivery read reports them
// The Code diff: the contract against what runs, read from the first target of the service that reports a
// finding (its workload and cluster, what the contract asks at the finding's path and what the cluster reports); a
// service whose targets all conform has nothing to diff, and a failed read leaves the diff out rather than invent one.
async function withDrift(code: CodeSpec, deployments: { key: string; label?: string; status?: string }[]): Promise<CodeSpec> {
  const f0 = code.files[0];
  if (!f0 || f0.kind !== 'contract') return code;
  const t = deployments.find((x) => x.status === 'NonCompliant' || x.status === 'Warning');
  if (!t) return deployments.length ? { ...code, files: [{ ...f0, nodiff: true }, ...code.files.slice(1)] } : code;
  const d = await detail('target', t.key).catch(() => null);
  const m = d && isTargetDetail(d) ? targetModel(d) : null;
  const f = m?.findings[0];
  if (!m || !f) return code;
  const diff: [string, string][] = [[' ', `# ${m.tkind}/${m.name} in ${m.cluster}`], ['-', `${f.path || f.code}   # desired by the contract`], ['+', `${f.message}   # live: ${f.code}`]];
  return { ...code, files: [{ ...f0, diff }, ...code.files.slice(1)] };
}

function withStageFiles(code: CodeSpec, name: string, dlv: Awaited<ReturnType<typeof api.deliveryEnvironments>> | null): CodeSpec {
  return { ...code, files: [...code.files, ...(dlv?.environments ?? []).filter((e, i, A) => e.service === name && A.findIndex((x) => x.service === name && x.environment === e.environment) === i).slice(0, 2).map((e) => ({ ...stageFile(name, e), name: `stage-${e.environment}.yaml` }))] };
}

// ── contract and revision ────────────────────────────────────────────────────
type RevisionDetail = RevisionEntityDetail;
export type ContractModel = {
  kind: 'contract'; name: string; version: string; revKey: string; current: boolean; valid: boolean; meta: Meta; status: Status | null;
  team: string; digest: string; pactoVersion: string; completeness: [string, string][];
  // the contact routes the revision declares (Change owner starts from them); truncated when Pacto lists only some
  contacts: { type: string; value: string; purpose: string }[]; contactsTruncated: boolean;
  ifaces: (Row & { name: string; type: string; ref: string; visibility: string; ops: number | null })[];
  // the operations derived from the interface documents (a bounded preview: opsShown of the ops counts)
  operations: { iface: string; method: string; path: string; summary: string; mutating: boolean }[];
  deps: Dep[]; hiddenDeps: number; configs: { name: string; ref: string; schema: string; required: boolean }[];
  findings: { severity: string; code: string; path: string; message: string }[]; stages: { name: string; status: string }[];
  readiness: { score: number; minScore: number; expires: string; expired: boolean } | null;
  metadata: { key: string; value: string }[]; history: HistoryWindow | null; code: CodeSpec;
  envs: Env[]; envTotal: number; keys: CfgKey[]; props: CfgProp[]; prov: Prov; breaks: { reason: string; consumer: string; expires: string }[]; breaksHidden: number;
  accepted: { field: string; signer: string; state: string }[]; fields: Field[] | null; fieldsHidden: number;
  // the breaks accepted on this bundle; null when no source read its acceptance records (unknown, never none)
  acceptedBreaks: { provider: string; version: string; signer: string; state: string; reason: string }[] | null; acceptedBreaksHidden: number; acceptedWhy: string;
  // the Audit log about this revision (name@version) and the service's consumers (a retire refuses while one accepts it)
  aud: Aud; consumers: number;
  // the service the revision belongs to, as its isometric neighbourhood draws it (null: not a declared service)
  svc?: ServiceModel | null;
  // workload and state as declared, the workload kind the targets running this revision report, the capabilities and
  // their checks, the custom checks and policies, what Pacto cannot see, and where the contract publishes
  workload: string; observed: string[]; state: { type: string; scope: string; durability: string; criticality: string } | null;
  capabilities: { type: string; ref: string; binding: string; check: 'covered' | 'failing' | 'unknown' | ''; producer: string }[];
  checks: { name: string; file: string }[]; policies: { name: string; ref: string }[];
  limitations: { code: string; source: string; message: string }[]; limitationsTotal: number;
  publish: { bundle: string; deploy: string } | null;
};
// One environment of a revision: its values file, lifetime and owner, and the configuration paths the file sets (paths only,
// never values). Its status is the server's check of the file.
export type Env = { name: string; file: string; lifetime: string; expires: string; expired: boolean; status: string; findings: number; owner: { team: string; dri: string }; sets: string[] };
// A configuration key with its declared value; a value that is a ${...} reference or a secret store path (such as
// vault://secret/acme/<service>/password) is a secret ref, never shown resolved.
export type CfgKey = { key: string; block: string; value: string; secretRef: boolean };
// the SBOM format as its specification names it; the server answers spdx or cyclonedx
const SBOM_FORMAT: Record<string, string> = { spdx: 'SPDX', cyclonedx: 'CycloneDX' };
export type Prov = { source: string; sig: components['schemas']['Fleet.BundleSignature'] | null; ownerRight: { allowed: boolean; message: string } | null; signers: string[]; referrers: { type: string; digest: string }[] | null; referrersWhy: string; checkedAt: string; sbom: { format: string; packages: number; licenses: { id: string; n: number }[]; other: number } | null };
export type Field = { path: string; prov: 'declared' | 'accepted' | 'attested' | 'inferred'; by: string; asOf: string; value: string };
const ENV_ST: Record<string, string> = { pass: 'ok', fail: 'err', unverified: 'warn', skip: 'unknown' };
export const isSecretRef = (v: string) => /^(\$\{[^}]+\}|vault:\/\/\S+)$/.test(v);
// A configuration key as the configuration's schema describes it: its type, schema default,
// whether it is required and what it is for, with the secret reference its value names (metadata only, never resolved).
export type CfgProp = { key: string; block: string; type: string; def: string; required: boolean; description: string; secretRef: string };
export function cfgProps(r: { configurations?: { items?: unknown[] | null } }): CfgProp[] {
  return (r.configurations?.items ?? []).flatMap((c0) => {
    const c = c0 as { name?: string; values?: { items?: { key?: string; value?: string }[] | null }; content?: { properties?: { key?: string; value?: string; type?: string; required?: boolean; description?: string }[] | null } };
    const vals = new Map((c.values?.items ?? []).map((v) => [v.key ?? '', v.value ?? '']));
    const props = c.content?.properties ?? [];
    const ref = (k: string) => (isSecretRef(vals.get(k) ?? '') ? vals.get(k)! : '');
    return [...props.map((x) => ({ key: x.key ?? '', block: c.name ?? '', type: x.type ?? '', def: x.value && x.value !== '(any)' ? x.value : '', required: !!x.required, description: x.description ?? '', secretRef: ref(x.key ?? '') })),
      ...[...vals.keys()].filter((k) => !props.some((x) => x.key === k)).map((k) => ({ key: k, block: c.name ?? '', type: '', def: '', required: false, description: '', secretRef: ref(k) }))];
  });
}
export function fieldsOf(f?: components['schemas']['Fleet.FieldsPreview']): Field[] | null {
  return f ? (f.items ?? []).map((x) => ({ path: x.field, prov: x.provenance, by: x.by || x.source || '', asOf: x.asOf ?? '', value: x.value })) : null;
}
// The fields a revision's pacto.yaml itself carries, when Pacto reports no provenance for it (a revision no declaration or
// inferred record produced, or an earlier one): its owner and each dependency's compatibility are declared there, or
// accepted where an acceptance record attached to the bundle names the field.
export function declaredFields(r: RevisionDetail['revision'], revKey: string): Field[] {
  const acc = new Map((r.provenance?.bundle?.acceptances?.ranges ?? []).flatMap((a) => (a.fields ?? []).map((f) => [f, a.signer ?? ''] as const)));
  const row = (path: string, value: string): Field => (acc.has(path) ? { path, prov: 'accepted', by: acc.get(path)!, asOf: '', value } : { path, prov: 'declared', by: `pacto.yaml of ${revKey}`, asOf: '', value });
  return [...(r.ownership?.owner ? [row('service.owner', r.ownership.owner)] : []),
    ...(r.dependencies?.items ?? []).map((x) => row(`dependencies[${refName(x.to)}].compatibility`, x.declaredClaims?.items?.[0]?.compatibility || 'unknown'))];
}
export function contractModel(d: RevisionDetail, name: string, history: HistoryWindow | null, code: CodeSpec, fields?: components['schemas']['Fleet.FieldsPreview'], aud: Aud = { page: null, objs: [name], label: name }): ContractModel {
  const r = d.revision, revKey = d.entity.key;
  const deps: Dep[] = (r.dependencies?.items ?? []).map((x) => { const c = x.declaredClaims?.items?.[0]; return { name: refName(x.to), ext: x.to?.kind === 'external', required: c?.required ?? true, compatibility: c?.compatibility ?? '', rangeStatus: rangeOf(c?.rangeStatus), recon: x.expected && x.observed ? 'both' : x.expected ? 'declared' : 'observed', status: x.to?.status, offering: x.to?.offering, claim: c ?? undefined }; });
  const acc = r.provenance?.bundle?.acceptances;
  const rd = r.readiness as { score?: number; minScore?: number; expires?: string; expired?: boolean } | undefined;
  return {
    kind: 'contract', name, version: r.version ?? '', revKey, current: !!r.current, valid: !!r.valid, meta: metaOf(d.meta), status: statusOf(d.entityStatus),
    team: r.ownership?.owner ?? '', digest: r.identity?.digest ?? '', pactoVersion: r.pactoVersion ?? '',
    ...contactsOf(r.ownership?.contacts),
    completeness: (r.contractCompleteness?.sections ?? []).map((x) => [x.section, x.state]),
    ifaces: (r.interfaces?.items ?? []).map((i) => { const x = i as { name?: string; type?: string; ref?: string; visibility?: string; operationsKnown?: boolean; operations?: { total?: number } }; return { name: x.name ?? '', type: x.type ?? '', ref: x.ref ?? '', visibility: x.visibility ?? '', ops: x.operationsKnown ? (x.operations?.total ?? 0) : null }; }),
    deps, hiddenDeps: r.hiddenDependencies ?? 0,
    operations: (r.interfaces?.items ?? []).flatMap((i) => ((i as { operations?: { items?: { name?: string; interface?: string; method?: string; path?: string; summary?: string; mutating?: boolean }[] } }).operations?.items ?? []).map((o) => ({ iface: o.interface || (i as { name?: string }).name || '', method: (o.method || '').toUpperCase(), path: o.path || o.name || '', summary: o.summary ?? '', mutating: !!o.mutating }))),
    configs: (r.configurations?.items ?? []).map((c) => { const x = c as { name?: string; ref?: string; schema?: string; required?: boolean }; return { name: x.name ?? '', ref: x.ref ?? '', schema: x.schema ?? '', required: !!x.required }; }),
    findings: (r.validation?.items ?? []).map((f) => { const x = f as { severity?: string; code?: string; contractPath?: string; message?: string }; return { severity: x.severity ?? 'unknown', code: x.code ?? '', path: x.contractPath ?? '', message: x.message ?? '' }; }),
    stages: ((r.stages ?? []) as { name?: string; status?: string }[]).map((s) => ({ name: s.name ?? '', status: s.status ?? '' })),
    readiness: rd && rd.score != null ? { score: rd.score, minScore: rd.minScore ?? 0, expires: rd.expires ?? '', expired: !!rd.expired } : null,
    metadata: ((r.metadata?.items ?? []) as { key?: string; value?: string }[]).map((m) => ({ key: m.key ?? '', value: m.value ?? '' })), history, code,
    envs: envsOf(r), envTotal: r.environments?.total ?? 0,
    props: cfgProps(r as never),
    keys: (r.configurations?.items ?? []).flatMap((c) => (c.values?.items ?? []).map((v) => ({ key: v.key ?? '', block: c.name, value: v.value ?? '', secretRef: isSecretRef(v.value ?? '') }))),
    prov: provOf(r),
    breaks: (r.breaks?.items ?? []).map((b) => ({ reason: b.reason, consumer: b.consumer, expires: b.expires ?? '' })), breaksHidden: r.breaks?.hidden ?? 0,
    accepted: [...(r.declaration?.accepted ?? []).map((f) => ({ field: f, signer: r.declaration?.signer?.subject ?? 'unsigned', state: r.declaration?.signatureChecked ? 'verified' : 'unverified' })),
      ...(acc?.ranges ?? []).flatMap((a) => (a.fields ?? []).map((f) => ({ field: f, signer: a.signer ?? 'unsigned', state: a.state })))],
    acceptedBreaks: acc ? (acc.breaks ?? []).map((a) => ({ provider: lastStep(a.provider ?? ''), version: a.version ?? '', signer: a.signer ?? 'unsigned', state: a.state, reason: a.reason ?? '' })) : null,
    acceptedBreaksHidden: acc?.hiddenBreaks ?? 0, acceptedWhy: acc?.unavailable ?? '',
    fields: fieldsOf(fields) ?? declaredFields(r, revKey), fieldsHidden: fields?.hidden ?? 0, aud, consumers: 0,
    workload: r.workload ?? '', observed: [...new Set((r.exactTargets?.items ?? []).map((t) => targetParts(t.key, t.label).kind).filter(Boolean))],
    state: r.state?.type ? { type: r.state.type, scope: r.state.persistenceScope ?? '', durability: r.state.persistenceDurability ?? '', criticality: r.state.dataCriticality ?? '' } : null,
    capabilities: (r.capabilities?.items ?? []).map((c) => ({ type: c.type ?? '', ref: c.ref ?? '', binding: c.binding ? [c.binding.type, c.binding.interface, c.binding.path].filter(Boolean).join(' ') : '', check: c.check?.state ?? '', producer: c.check?.producer ?? '' })),
    checks: (r.checks ?? []).map((c) => ({ name: c.name, file: c.file })), policies: (r.policies?.items ?? []).map((x) => ({ name: x.name, ref: x.ref ?? x.schema ?? '' })),
    limitations: (r.limitations?.items ?? []).map((l) => ({ code: l.code, source: l.source ?? '', message: l.message })), limitationsTotal: r.limitations?.total ?? 0,
    publish: r.publish ? { bundle: r.publish.bundle, deploy: r.publish.deploy ?? '' } : null,
  };
}
// envCounts: the Environments fold's summary (#600 M15h), one section for both: the environments its targets report
// (observed), the targets that report none, then the ones the contract declares (null: the revision was not read, so
// unknown) and how many expired. It never reads 0 while the service runs somewhere.
export function envCounts(declared: number | null, targets: { env: string }[], expired: number): string {
  const obs = new Set(targets.map((t) => t.env).filter(Boolean)).size, none = targets.filter((t) => !t.env).length;
  return [obs ? `${obs} observed` : '', none ? `${none} ${none === 1 ? 'target reports' : 'targets report'} no environment` : '', declared == null ? 'declared unknown' : `${declared} declared`, expired ? `${expired} expired` : ''].filter(Boolean).join(' · ');
}
export const envsOf = (r: RevisionDetail['revision']): Env[] => (r.environments?.items ?? []).map((e) => ({ name: e.name, file: e.file, lifetime: e.lifetime, expires: e.expires ?? '', expired: !!e.expired, status: ENV_ST[e.status] ?? 'unknown', findings: e.findings?.total ?? 0, owner: { team: e.owner?.team ?? '', dri: e.owner?.dri ?? '' }, sets: (e.sets ?? []).map((x) => `${x.configuration}/${x.path}`) }));
function provOf(r: RevisionDetail['revision']): Prov {
  const b = r.provenance?.bundle, sb = r.sbom;
  return {
    source: r.provenance?.source ?? '', sig: b?.signature ?? null, ownerRight: b?.ownerRight ? { allowed: b.ownerRight.allowed, message: b.ownerRight.message ?? '' } : null,
    signers: (b?.signers ?? []).map((x) => x.subject), checkedAt: b?.checkedAt ?? '',
    referrers: b && !b.referrersUnavailable ? (b.referrers?.items ?? []).map((x) => ({ type: x.artifactType, digest: x.digest })) : null, referrersWhy: b?.referrersUnavailable ?? (b ? '' : 'Pacto read this revision without its bundle'),
    sbom: sb ? { format: [SBOM_FORMAT[sb.format ?? ''] ?? sb.format ?? 'unknown format', sb.version].filter(Boolean).join(' '), packages: sb.packages, licenses: (sb.licenses ?? []).map((l) => ({ id: l.license, n: l.count })), other: sb.otherLicensed ?? 0 } : null,
  };
}

export async function loadContract(name: string, version?: string) {
  const r = await resolve('service', name);
  if (!r || 'candidates' in r) return { name, candidates: r && 'candidates' in r ? r.candidates : [] };
  const hist = await cached(`hist:${r.key}:${version ?? ''}`, () => api.fleetHistory({ service: r.key, ...(version ? { jump: version } : {}) })).catch(() => null);
  let revKey: string | undefined;
  if (version) revKey = hist?.jumped?.version === version ? hist.jumped.key : undefined;
  const s = await detail('service', r.key);
  const svc = s && isServiceDetail(s) ? s.service : undefined;
  // a service nobody declared exists but has no contract: its page says so and offers to declare it
  if (s?.entity.declaration === 'inferred') return { model: { kind: 'nocontract' as const, name } };
  if (!version) revKey = svc ? pageRevision(svc)?.key : undefined;
  if (!revKey) return { name, version, candidates: [] };
  const d = await detail('revision', revKey);
  if (!d || !isRevisionDetail(d)) return { name, version, candidates: [] };
  // the Code view of a contract is titled by the service and carries the whole bundle
  const ifaceRefs = (d.revision.interfaces?.items ?? []).map((i) => (i as { ref?: string }).ref ?? '').filter((x) => x && !/^[a-z]+:\/\//.test(x));
  const [code0, dlv] = await Promise.all([codeFor(name, revKey, `pacto fleet get revision:${name}@${d.revision.version ?? ''}`, ifaceRefs), readEnvironments({ service: name }).catch(() => null)]);
  const code = await withDrift(withStageFiles(code0, name, dlv), svc?.deployments?.items ?? []);
  // field provenance describes the current revision only; an earlier revision's is unknown
  const ver = d.revision.version ?? '';
  const [aud, order] = await Promise.all([audAbout([name], `${name} ${ver}`.trim(), ver ? `${name}@${ver}` : undefined), platformOrder()]);
  const cm = contractModel(d, name, hist, code, svc?.currentRevision?.key === revKey ? svc.fields : undefined, aud);
  // the current revision reads the same observed workload as the service page: its targets' kinds, when no target
  // matches this revision's digest exactly
  const observed = cm.observed.length || !cm.current ? cm.observed : [...new Set((svc?.deployments?.items ?? []).map((t) => targetParts(t.key, t.label).kind).filter(Boolean))];
  return { model: { ...cm, observed, consumers: svc?.dependents?.total ?? 0, svc: s && isServiceDetail(s) ? isoModel(s, dlv, order) : null } };
}

// ── target ───────────────────────────────────────────────────────────────────
type TargetDetail = TargetEntityDetail;
export type TargetModel = {
  kind: 'target'; key: string; name: string; tkind: string; cluster: string; ns: string; comp: string; meta: Meta;
  service: string; version: string; revisionMatch: string; stale: boolean; quarantined: boolean;
  findings: { severity: string; code: string; path: string; message: string }[]; coverage: { evaluated: number; required: number } | null;
  runtime: { key: string; value: string }[]; labels: { key: string; value: string }[]; limitations: { code: string; message: string }[];
  evidenceAt: string; source: string;
};
export function targetModel(d: TargetDetail): TargetModel {
  const t = d.target, p = targetParts(d.entity.key, d.entity.label);
  const kv = (x?: { items?: { key?: string; value?: string }[] | null }) => (x?.items ?? []).map((i) => ({ key: i.key ?? '', value: i.value ?? '' }));
  return {
    kind: 'target', key: d.entity.key, name: p.name, tkind: t.kind ?? p.kind, cluster: t.cluster?.name ?? p.clusterName, ns: t.scope ?? p.ns, comp: t.compliance ?? 'Unknown', meta: metaOf(d.meta),
    service: refName(t.service), version: t.revision?.version ?? '', revisionMatch: t.linkState ?? t.identity?.identityClass ?? 'unknown', stale: !!t.stale, quarantined: !!t.quarantined,
    findings: (t.findings?.items ?? []).map((f) => { const x = f as { severity?: string; code?: string; contractPath?: string; message?: string }; return { severity: x.severity ?? 'unknown', code: x.code ?? '', path: x.contractPath ?? '', message: x.message ?? '' }; }),
    coverage: t.coverage ? { evaluated: t.coverage.evaluated ?? 0, required: t.coverage.required ?? 0 } : null,
    runtime: kv(t.observedRuntime), labels: kv(t.labels),
    limitations: ((t.limitations?.items ?? []) as { code?: string; message?: string }[]).map((l) => ({ code: l.code ?? '', message: l.message ?? '' })),
    evidenceAt: t.evidenceAt ?? '', source: t.source ?? '',
  };
}
export async function loadTarget(seg: string[]) {
  const key = seg.join('/');
  const d = await detail('target', key);
  if (!d || !isTargetDetail(d)) return { key, candidates: [] };
  return { model: targetModel(d) };
}

// ── external ─────────────────────────────────────────────────────────────────
export type ExternalModel = { kind: 'external'; name: string; label: string; cls: string; meta: Meta; consumers: (Row & { name: string; prov: string; state: string })[]; owner: string; vendor: { owner: string; service: string } | null; sources: { kind: string; service: string; prov: string; match: string }[]; change: { from: string; to: string; checked: boolean } | null; code: CodeSpec };
// an entity's findings by kind and key (an external system, a source), read for the page's Why? and its drill
export const drillEntAttention = (kind: string, key: string) => cached(`drill:att:${kind}:${key}`, () => api.fleetAttention({ kind: kind as never, key, limit: 100 }));
export async function loadExternal(name: string) {
  // the findings read the header's Why? draws (kit/EntCause) is asked with the page's own, so the header draws once
  const [d] = await Promise.all([detail('external', name).catch((e) => { if (e instanceof ApiError && e.status === 404) return null; throw e; }), drillEntAttention('external', name).catch(() => null)]);
  if (!d || d.entity.kind !== 'external') return { name, candidates: [] };
  const x = d.external as unknown as { external?: { label?: string; class?: string; sources?: { kind?: string; service?: string; provenance?: string; match?: string }[]; claim?: { owner?: string }; vendor?: { owner?: string; service?: string }; provider?: { change?: { from?: string; to?: string; checked?: boolean } } }; consumers?: { service?: Ref; provenance?: string }[] };
  const e = x.external ?? {};
  const ch = e.provider?.change;
  const model: ExternalModel = {
    kind: 'external', name, label: e.label || d.entity.label, cls: e.class || d.entity.secondary || '', meta: metaOf(d.meta),
    consumers: (x.consumers ?? []).map((c) => ({ name: refName(c.service), prov: c.provenance ?? 'declared', state: complianceTone(c.service?.status) })),
    // the owner is the claim's (U43): the record carries no owner of its own, so reading one read nobody and a claimed
    // system said Unclaimed; a contract owned by the vendor (external/stripe) is a link, never an owner
    owner: e.claim?.owner ?? '', vendor: e.vendor?.owner ? { owner: e.vendor.owner, service: e.vendor.service ?? '' } : null,
    sources: (e.sources ?? []).map((s) => ({ kind: s.kind ?? '', service: s.service ?? '', prov: s.provenance ?? '', match: s.match ?? '' })),
    change: ch?.from && ch.to ? { from: ch.from, to: ch.to, checked: !!ch.checked } : null, code: entityCode('external', name, `pacto fleet get external:${name}`, [['kind', 'ExternalSystem'], ['name', name], ...(e.class ? [['class', e.class] as [string, string]] : []), ['owner', e.claim?.owner || (e.vendor?.owner ? `${e.vendor.owner} (the vendor)` : 'unknown')], ['consumers', (x.consumers ?? []).map((c) => refName(c.service))]]),
  };
  return { model };
}

// ── owner and person ─────────────────────────────────────────────────────────
type OwnerDetail = OwnerEntityDetail;
export type OwnerModel = {
  kind: 'owner'; name: string; key: string; meta: Meta; status: Status | null;
  services: (Row & { name: string; state: string; domain: string })[]; servicesTotal: number; domains: string[]; err: number; warn: number;
  team: TeamAnswer | null; problems: Problem[]; problemsTotal: number; code: CodeSpec; aud: Aud; wins: Win[];
  // the Stages its services are delivered through (service and environment); null when the delivery read did not answer
  stages: { svc: string; env: string }[] | null;
  // the repositories that publish its contracts (the repository kind); null when the read did not answer
  repos: string[] | null;
  // the environment each Stage delivers to, by namespace/stage: what a held placement applies to
  stageEnv?: Record<string, string>;
  // the clusters each Stage's environment is placed on, by namespace/stage: the clusters a confirmed placement applies to
  placement?: Record<string, string[]>;
  // the environment after each one on the installation's ladders: what stays gated when an environment promotes on its own
  nextEnv?: Record<string, string>;
};
export function ownerModel(d: OwnerDetail, team: TeamAnswer | null, problems: { list: Problem[]; total: number }, aud: Aud = { page: null, objs: [], label: d.entity.label }, wins: Win[] = [], stages: OwnerModel['stages'] = null, repos: OwnerModel['repos'] = null): OwnerModel {
  const sv = (d.owner.services?.items ?? []).map((s) => ({ name: refName(s), state: complianceTone(s.status), domain: s.businessDomain ?? '' }));
  return {
    kind: 'owner', name: d.entity.label, key: d.entity.key, meta: metaOf(d.meta), status: statusOf(d.entityStatus), services: sv, servicesTotal: d.owner.services?.total ?? sv.length,
    domains: [...new Set(sv.map((s) => s.domain).filter(Boolean))],
    // one truth: the header counts the states the cards draw
    err: sv.filter((s) => s.state === 'err').length, warn: sv.filter((s) => s.state === 'warn').length,
    team, problems: problems.list, problemsTotal: problems.total, code: arrivesCode(d.entity.label, `pacto fleet get owner:${d.entity.key}`), aud, wins, stages, repos,
  };
}
export async function loadOwner(name: string) {
  const r = await resolve('owner', name);
  if (!r || 'candidates' in r) return { name, candidates: r && 'candidates' in r ? r.candidates : [] };
  const d = await detail('owner', r.key);
  if (!d || !isOwnerDetail(d)) return { name, candidates: [] };
  const team = await cached(`team:${r.key}`, () => api.fleetTeam(r.key)).catch(() => null);
  const names = (d.owner.services?.items ?? []).map(refName);
  const [problems, aud, ev, dlv, rp] = await Promise.all([problemsOf({ ownerKey: r.key }, d.entity.label), audAbout(names, d.entity.label), feedAbout(names), readEnvironments().catch(() => null),
    cached(`repos:${r.key}`, () => api.fleetEntities({ kinds: ['repository'], ownerKey: r.key, limit: 30 })).catch(() => null)]);
  const wins = winsOf(ev, { offerings: (team?.relations?.offerings ?? []).map((o) => ({ offering: o.offering ?? '', services: o.services ?? 0 })) });
  const N = new Set(names), seen = new Set<string>();
  const stages = dlv ? (dlv.environments ?? []).filter((e) => N.has(e.service) && !seen.has(e.service + '/' + e.environment) && seen.add(e.service + '/' + e.environment)).map((e) => ({ svc: e.service, env: e.environment })) : null;
  const stageEnv = Object.fromEntries((dlv?.environments ?? []).map((e) => [`${e.namespace}/${e.stage}`, e.environment]));
  // a held promote's placement: the clusters its service's environment is placed on, read for that service
  const held = (team?.pending ?? []).filter((x) => /\/promote$/.test(x.type)).flatMap((x) => { const e = (dlv?.environments ?? []).find((y) => y.namespace === x.namespace && y.stage === x.stage); return e ? [e] : []; });
  const placement = Object.fromEntries((await Promise.all(held.map(async (e) => {
    const sd = await readEnvironments({ service: e.service }).catch(() => null);
    const m = (sd?.members ?? []).find((x) => x.service?.name === e.service && x.environment === e.environment);
    return [`${e.namespace}/${e.stage}`, (m?.placement?.clusters ?? []).map((c) => c.name || c.uid)] as [string, string[]];
  }))).filter(([, c]) => c.length));
  const nextEnv = Object.fromEntries((dlv?.ladders ?? []).flatMap((l) => (l.stations ?? []).slice(0, -1).map((st, i) => [st, l.stations![i + 1]])));
  return { model: { ...ownerModel(d, team, problems, aud, wins, stages, rp ? (rp.entities ?? []).map((e) => e.label) : null), stageEnv, placement, nextEnv, code: await ownerCode(d.entity.label, d.entity.key, team) } };
}
// The ownerpolicy.yaml: who counts as the team and what its owner policy lets them do, as Pacto reads them (the
// team answer). Its digest is the SHA-256 of that text, so two reads that differ show different digests.
export async function ownerCode(team: string, key: string, ans: TeamAnswer | null): Promise<CodeSpec> {
  const ms = ans?.members ?? [];
  const text = `kind: OwnerPolicy\nteam: ${yv(team)}\nmembers:${ms.length ? '' : ' []'}\n${ms.map((m) => `  - identity: ${yv(m.identity)}\n    role: ${m.role}${m.issuer ? `\n    issuer: ${yv(m.issuer)}` : ''}${m.subject ? `\n    subject: ${yv(m.subject)}` : ''}\n    sources: [${(m.sources ?? []).join(', ')}]`).join('\n')}${ms.length ? '\n' : ''}approvals:${ans?.approvals?.length ? '' : ' []'}\n${(ans?.approvals ?? []).map((a) => `  - ${JSON.stringify(a)}`).join('\n')}`.trimEnd();
  const digest = crypto.subtle ? 'sha256:' + [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)))].map((b) => b.toString(16).padStart(2, '0')).join('') : undefined;
  return { title: team, ref: ans ? "the installation's owner policy and the team's contracts" : 'nothing Pacto could read', digest, cmd: `pacto fleet get owner:${key} -o yaml`, mcp: 'pacto_fleet_get', files: [{ name: 'ownerpolicy.yaml', kind: 'OwnerPolicy', text }] };
}
// probs: each team's worst open problem, by owner key, read as the one worst item; a
// team whose read fails has none
export type PersonModel = { kind: 'person'; id: string; ans: PersonAnswer; code: CodeSpec; probs?: Record<string, Problem> };
export async function loadPerson(id: string) {
  try {
    const ans = await cached(`person:${id}`, () => api.fleetPerson(id));
    const SEVR: Record<string, number> = { err: 2, warn: 1 };
    const probs: Record<string, Problem> = {};
    await Promise.all((ans.teams ?? []).slice(0, 7).map(async (t) => {
      const r = await problemsOf({ ownerKey: t.ownerKey }, t.label, 1).catch(() => null);
      const w = (r?.list ?? []).filter((x) => SEVR[x.sev]).sort((a, b) => SEVR[b.sev] - SEVR[a.sev])[0];
      if (w) probs[t.ownerKey] = w;
    }));
    return { model: { kind: 'person', id, ans, code: entityCode('person', id, `pacto fleet get person:${id}`, [['kind', 'Person'], ['id', id], ['teams', (ans.teams ?? []).map((t) => t.label)]]), probs } as PersonModel };
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return { name: id, candidates: [] };
    throw e;
  }
}

// ── domain and cluster ───────────────────────────────────────────────────────
type DomainDetail = DomainEntityDetail;
// one domain a domain calls or is called by; key is empty for services with no domain or one Pacto cannot tell (the label
// names which), so there is no domain page to link
export type DomSide = { name: string; key: string; n: number; bad: number };
// teams: the teams that carry it, most services first; key is empty for its services with no identified or an unknown owner
export type DomainModel = { kind: 'domain'; name: string; meta: Meta; status: Status | null; services: { name: string; state: string }[]; servicesTotal: number; calledBy: DomSide[]; calls: DomSide[]; teams: { name: string; key: string; n: number }[]; code: CodeSpec; aud: Aud };
export function domainModel(d: DomainDetail, aud: Aud = { page: null, objs: [], label: d.entity.label }): DomainModel {
  const dm = d.domain;
  type Link = { domain?: string; label?: string; dependencies?: number; problems?: number };
  const rel = dm.relations as { callers?: Link[]; callees?: Link[]; teams?: { owner?: string; label?: string; services?: number }[] } | undefined;
  const side = (a?: Link[]) => (a ?? []).map((x) => ({ name: x.label || x.domain || '', key: x.domain ?? '', n: x.dependencies ?? 0, bad: x.problems ?? 0 }));
  const sv = (dm.services?.items ?? []).map((s) => ({ name: refName(s), state: complianceTone(s.status) }));
  return {
    kind: 'domain', name: d.entity.label, meta: metaOf(d.meta), status: statusOf(d.entityStatus), services: sv, servicesTotal: dm.services?.total ?? sv.length,
    calledBy: side(rel?.callers), calls: side(rel?.callees), teams: (rel?.teams ?? []).map((t) => ({ name: t.owner ? t.label ?? '' : t.label === 'Owner unknown' ? 'Owner unknown' : 'No owner declared', key: t.owner ?? '', n: t.services ?? 0 })), code: entityCode('domain', d.entity.label, `pacto fleet get domain:${d.entity.key}`, [['kind', 'Domain'], ['name', d.entity.label], ['services', dm.services?.total ?? sv.length], ['teams', (dm.owners?.items ?? []).map(refName)]]), aud,
  };
}
export async function loadDomain(name: string) {
  const r = await resolve('domain', name);
  if (!r || 'candidates' in r) return { name, candidates: r && 'candidates' in r ? r.candidates : [] };
  const d = await detail('domain', r.key);
  if (!d || !isDomainDetail(d)) return { name, candidates: [] };
  return { model: domainModel(d, await audAbout((d.domain.services?.items ?? []).map(refName), d.entity.label)) };
}

// The "Coverage by kind of evidence": what a cluster's sources report, in the words of the evidence (workloads,
// edges, traces, egress, evidence, catalog) rather than the source kinds; a kind Pacto has no word for keeps its name.
const EVIDENCE: [string, string[]][] = [['workloads', ['kubernetes-workloads', 'kubernetes-linked']], ['edges', ['mesh']], ['traces', ['traces', 'otlp-receiver', 'mira']], ['egress', ['observation']], ['evidence', ['evidence-http', 'target-snapshot', 'target-state']], ['catalog', ['backstage-catalog']], ['targets', ['kubernetes']], ['detected tools', ['detection']]];
export const evidenceOf = (kinds: string[]): string[] => [...EVIDENCE.filter(([, k]) => k.some((x) => kinds.includes(x))).map(([w]) => w), ...new Set(kinds.filter((x) => !EVIDENCE.some(([, k]) => k.includes(x))))];
// srcs are the data sources that report the cluster (fleet-providers' meta), null when Pacto could not read them.
export type ClusterSrc = { id: string; label: string; kind: string; status: string; lastSuccessfulSync: string };
export type ClusterModel = { kind: 'cluster'; name: string; state: string; status: string; role: string; asOf: string; environments: string[]; services: { name: string; state: string }[]; servicesTotal: number; meta: Meta; code: CodeSpec | null; aud: Aud; srcs: ClusterSrc[] | null;
  // found: what runs here that no contract describes (unified audit round 1, U10, RC09), each with its one declare door; null: unread
  found: { name: string; what: string }[] | null; foundTotal: number;
  // a member's join: its uid, the key it joined with and the registry its record lives in, for the person-signed decisions
  join?: { uid: string; keyID: string; repo: string; canApprove: boolean } };
// a found workload's label (k8s:<cluster>/<namespace>/<Kind>/<name>) reads as its name and what it is, where
export const foundOf = (es: readonly { label: string; secondary?: string; scope?: string }[]) => es.map((e) => { const p = e.label.split('/'); return { name: p.at(-1) ?? e.label, what: [e.secondary || p.at(-2), e.scope || p.at(-3)].filter(Boolean).join(' in ') }; });
export async function loadCluster(name: string) {
  const joins = await readClusters().catch(() => null);
  name ||= joins?.hub?.name ?? ''; // no name: the hub
  const hub = joins?.hub?.name === name || joins?.hub?.uid === name;
  const c = joins?.clusters?.find((x) => x.name === name || x.uid === name);
  if (!hub && !c) return { name, candidates: [] };
  const uid = hub ? joins!.hub!.uid : c!.uid;
  const [ents, found, prov] = await Promise.all([
    cached(`ents:cluster:${uid}`, () => api.fleetEntities({ kinds: ['service'], cluster: uid, limit: 50 } as never)).catch(() => null),
    cached(`ents:cluster-found:${uid}`, () => api.fleetEntities({ kinds: ['service'], cluster: uid, declaration: 'inferred', limit: 50 } as never)).catch(() => null),
    cached('providers', () => api.fleetProviders()).catch(() => null),
  ]);
  const srcs = prov ? (prov.meta.sources ?? []).filter((x) => x.cluster?.id === uid).map((x) => ({ id: x.id, label: x.cluster?.name ? x.id.replace(x.cluster.id, x.cluster.name) : x.id, kind: x.kind, status: x.status, lastSuccessfulSync: x.lastSuccessfulSync ?? '' })) : null;
  const model: ClusterModel = {
    kind: 'cluster', name, role: hub ? 'hub' : 'member', state: hub ? 'approved' : c!.state ?? 'unknown', status: hub ? 'available' : c!.status ?? 'unknown',
    asOf: (hub ? joins!.asOf : c!.snapshotAsOf) ?? '', environments: hub ? [] : (c!.environments ?? []).map((e) => e.name ?? ''),
    services: (ents?.entities ?? []).map((e) => ({ name: e.label, state: complianceTone(e.status) })), servicesTotal: ents?.total ?? 0,
    found: found ? foundOf(found.entities ?? []) : null, foundTotal: found?.total ?? 0, meta: metaOf(ents?.meta),
    code: entityCode('cluster', name, `pacto fleet get cluster:${name}`, [['kind', 'Cluster'], ['name', name], ['role', hub ? 'hub' : 'member'], ['services', ents?.total ?? 0]]), aud: await audAbout((ents?.entities ?? []).map((e) => e.label), name), srcs,
    ...(hub ? {} : { join: { uid, keyID: c!.keyID ?? '', repo: joins?.repository ?? '', canApprove: !!joins?.canApprove } }),
  };
  return { model };
}

// Every answer an entity page draws, by kind (EntityPage's VIEWS): nocontract is a service with no contract yet.
export type EntityModel = ServiceModel | InferredModel | ContributedModel | (ContractModel & { cmp?: RevisionCompare; cmpErr?: { a: string; b: string; why: string }; hread?: HistoryRead | null })
  | TargetModel | ExternalModel | OwnerModel | PersonModel | DomainModel | ClusterModel | { kind: 'nocontract'; name: string };
