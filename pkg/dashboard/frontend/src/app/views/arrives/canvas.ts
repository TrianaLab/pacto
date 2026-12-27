// The service builder (#452 Lane M, item 15): one service and its direct neighbours in one environment, placed and
// connected on the service view's isometric scene. The builder holds
// no model of its own: every node and edge compiles to the same block changes the other Build editors plan (a service's
// start, its edit's add_configuration_refs, add_dependencies and attach), and Review and publish plans and publishes them
// as one change set. What may attach to what is the kernel's answer (GET /api/block/attachments), never a list here.
import RULES from '../../../lib/generated/field-rules.json';
import { possessive, withArticle } from '../../kit/words.ts';
import { forms } from '../../kit/match.ts';
import { cronWords } from '../../kit/cron.ts';
import { requestEdit, type Off, type Gp, type Tune } from '../../data/builder/reads.ts';
import type { Refusal } from '../../data/errors.ts';
import { andList, plural } from '../../kit/kit.ts';
import * as store from '../../data/draftStore.ts';
import { pendingRows } from '../../data/builder/catalog.ts';
import { NO_PIT } from '../../kit/vocab.ts';
import { hostFor, hostError, internalIssuer, tlsRecord, tlsVars, type PBlock, type Tls } from '../../data/prereq.ts';
export { tlsVars, type Tls };
import type { BlockChangeBody } from '../../../lib/api.ts';
import { routeSign, teamWords, madeKind } from '../../data/changeFlow.ts';
import { kindOfOffering, nameUnits, type IPlat } from '../../iso/geo.ts';
import { labelOf, unitOf, inSentence, valueWords, type JsonSchema } from '../../kit/SchemaForm.svelte';

// a node is a service (new from a start, or one the fleet runs), an offering a service claims (a ghost until one does)
// or an environment of the platform map
export type Start =
  // doc: the golden path's contract, read once when the start expands it (RC08); every surface reads the draft from it
  | { k: 'golden-path'; ref: string; gp: string; doc?: Record<string, unknown> }
  | { k: 'scratch' }
  // observed: the environments Pacto saw the workload running in, read once by a declare start (RC09): it already runs there
  | { k: 'workload'; workload: string; observed?: string[] }
  | { k: 'repo'; dir: string }
  | { k: 'external'; identity: string }
  | { k: 'existing' };
export type Port = { name: string; port: number; protocol: 'http' | 'grpc' };
export type CNode = {
  id: string; kind: 'service' | 'offering'; name: string;
  // a service: where it starts, its owner team and the interfaces it exposes (a gateway service routes, none of its own)
  start?: Start; owner?: string; ports?: Port[]; gateway?: boolean;
  // a service's business domain, and what its published revision says of its own fields (what an edit is planned against)
  domain?: string; base?: { owner?: string; domain?: string; ports?: Port[] };
  // an offering: its catalog name, the values set in the side panel
  offering?: string; values?: Record<string, string>;
  // published by an earlier Review and publish: drawn live, never planned again
  pub?: boolean;
  // a published offering whose values were changed here: its configuration is written again with them
  changed?: boolean;
  // what a golden path brings: drawn with the draft it starts, written by the golden path's start, never planned here
  tmpl?: string;
  // R5-02 (RC08): a policy the golden path brings (its reference): drawn as a policy beside the service, in the contract the
  // start generates, never a configuration
  policy?: string;
  // a block that produces an address: the public address set here in each environment, by environment (r5 B4)
  hosts?: Record<string, string>;
};
// route: a service's interface sent through a gateway service; dep: a service calls another; claim: a service takes an
// offering; attach: an attachable offering onto a target (an offering node, a service or the room's environment)
// env: on a claim, the names the app reads each output key of the offering's Secret under, where they differ from the default
// cfg: the configuration a published route connection is, by name (cold test 11 C13)
export type CEdge = { id: string; kind: 'route' | 'dep' | 'claim' | 'attach'; from: string; to: string; port?: string; env?: Record<string, string>; pub?: boolean; hosts?: Record<string, string>; cfg?: string };
// scope: the service the builder edits (its name; empty while a new one is being started)
// gone: published connections removed here, by kind, the service they leave and the name they carried (a configuration
// or the service it called), each written as a remove_* edit of that service
// (an offering the service depends on, with no configuration of it, leaves as a dependency: kind dep)
export type Gone = { kind: CEdge['kind']; from: string; name: string };
// id: the draft's own key in the tab (loadCanvas gives every draft one)
// undo: the draft's undo steps, kept with it in this browser (cold test 6, C4); the builder holds them apart from the drawing
// by: the person whose draft it is (their user), so another person signed in to this browser never finds it as theirs
// at: when the draft started (cold test 8 C3)
// rev: the published version of scope the draft edits (RC46, unified audit round 2 V02): '' for a new service; a newer
// published version re-bases it (rebase) before it plans
// untouched: started by a door (a golden path's Use this template) and not changed by the person yet: never kept, so a
// visit leaves no draft behind (V02)
// avail: the offerings this service's draft makes available in an environment (by its id), the one platform map edit the
// builder makes, kept in the service's own draft (R4-03, RC46)
export type Canvas = { id?: string; env: string; scope?: string; by?: string; at?: string; rev?: string; untouched?: boolean; nodes: CNode[]; edges: CEdge[]; gone?: Gone[]; undo?: string[]; avail?: Record<string, string[]> };
// one pair the kernel answers: the attachable offering lands on target (an offering name, service or environment) at input
export type AttachPair = { attachable: string; target: string; input: string; environments?: string[] | null; hint?: boolean };

// V04: the one name rule every form reads (kit/validation.ts), so the builder's Name field and the title it drives agree
// a name no node of the canvas has yet: base, else base-2, base-3, ...
// taken: names held elsewhere (another draft's new service, a service the fleet runs), so two drafts never share a name
export function uniqName(c: Canvas, base: string, taken: readonly string[] = []): string {
  const b = (base.toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-+|-+$/g, '') || 'block').slice(0, 56);
  let n = b, i = 2;
  while (c.nodes.some((x) => x.name === n) || taken.includes(n)) n = `${b}-${i++}`;
  return n;
}
let seq = 0;
const id = (p: string) => `${p}${Date.now().toString(36)}${(seq++).toString(36)}`;

// cold test 13 M2, the one title rule: a name with what it is, the kind dropped where it equals the name ("backup", never
// "backup backup"); wrap: the kind in brackets, for a sentence
// cold test 14 M1, the one title rule: a block reads "name · kind", the kind dropped when the name already says it
// (backup, postgresql-certificate); wrap writes it in brackets inside a sentence instead
export const kindSaid = (name: string, kind = '') => !!kind && kind !== name && !name.endsWith(`-${kind}`);
export const titled = (name: string, kind = '', wrap = false) => (kindSaid(name, kind) ? (wrap ? `${name} (${kind})` : `${name} · ${kind}`) : name);
export const node = (c: Canvas, nid: string) => c.nodes.find((n) => n.id === nid);
export function addNode(c: Canvas, n: Omit<CNode, 'id'>): CNode {
  const x = { ...n, id: id('n') } as CNode;
  c.nodes.push(x);
  return x;
}
// removing a node removes every edge that touches it
export function removeNode(c: Canvas, nid: string) {
  c.nodes = c.nodes.filter((n) => n.id !== nid);
  c.edges = c.edges.filter((e) => e.from !== nid && e.to !== nid);
}
// removing a published connection detaches it: the service it leaves drops that configuration or dependency on publish
export function removeEdge(c: Canvas, eid: string) {
  const e = c.edges.find((x) => x.id === eid);
  c.edges = c.edges.filter((x) => x.id !== eid);
  if (!e?.pub) return;
  const leaves = e.kind === 'attach' ? ownerOf(c, e.from) : e.from, t = node(c, e.kind === 'attach' ? e.from : e.to);
  // assigned, then read back: on a reactive canvas the array assigned is wrapped, and a push on the original is lost
  if (!c.gone) c.gone = [];
  // an offering the service only depends on (drawn from its dependencies, id use:) leaves as a dependency
  if (leaves && t) c.gone.push({ kind: e.id.startsWith('use:') ? 'dep' : e.kind, from: leaves, name: e.kind === 'route' ? e.cfg ?? `${node(c, e.from)?.ports?.find((p) => p.name === e.port)?.protocol === 'grpc' ? 'grpc-route' : 'http-route'}-${t.name}-${e.port}` : t.name });
}

// the service that claims an offering node, if any
export const ownerOf = (c: Canvas, nid: string) => c.edges.find((e) => e.kind === 'claim' && e.to === nid)?.from;
// is an offering attachable (the kernel answers at least one pair for it)
export const attachable = (offering: string | undefined, pairs: readonly AttachPair[]) => !!offering && pairs.some((p) => p.attachable === offering);

// After a publish, what it published is drawn live and planned no more: every service it created, and the edges of every
// service that existed before it. The edges of a service it just created wait for the next round (changesOf later).
export function markPublished(c: Canvas, created: readonly string[]) {
  for (const e of c.edges) if (!created.includes(e.from)) e.pub = true;
  c.gone = (c.gone ?? []).filter((g) => created.includes(g.from));
  for (const n of c.nodes) {
    if (n.kind === 'service') { n.pub = true; if (n.start?.k !== 'existing') n.start = { k: 'existing' }; n.base = { owner: n.owner ?? n.base?.owner, domain: n.domain ?? n.base?.domain, ports: n.ports ?? n.base?.ports }; }
    else if (c.edges.some((e) => e.to === n.id && e.kind === 'claim' && e.pub)) { n.pub = true; delete n.changed; }
  }
}
// the targets an attachable offering node may land on: every node whose target the kernel pairs it with, and the room's
// environment ('env'); everything else dims. A service target needs the pair 'service'; an offering node needs to be
// claimed by a service (the attachment is a value of that service's configuration), and so does the attachable.
export function attachTargets(c: Canvas, nid: string, pairs: readonly AttachPair[]): string[] {
  const a = node(c, nid);
  return a?.offering ? targetsOf(c, a.offering, pairs, nid) : [];
}
// the same for an attachable offering not placed yet (dragged from the palette)
// a published offering the service only depends on (seedRevision's use: box): it holds no configuration of the service,
// so nothing attaches to it
export const dependsOnly = (n: CNode) => !!n.pub && n.id.startsWith('use:');
export function targetsOf(c: Canvas, offering: string, pairs: readonly AttachPair[], except = ''): string[] {
  const mine = pairs.filter((p) => p.attachable === offering);
  const out = c.nodes.filter((t) => t.id !== except && !dependsOnly(t) && !gwCovered(t)?.attach.includes(offering) && mine.some((p) => (t.kind === 'service' ? p.target === 'service' : p.target === t.offering))).map((t) => t.id);
  return mine.some((p) => p.target === 'environment') ? [...out, 'env'] : out;
}
// cold test 11 C4 (moldable attachments): each attachable the kernel's attach pairs let go on block n (a service takes
// the service target) that offered keeps and that is not on n yet, for the block's own actions
export const attachablesOn = (c: Canvas, n: CNode, pairs: readonly AttachPair[], offered: (a: string) => boolean) => dependsOnly(n) ? [] :
  [...new Set(pairs.filter((p) => p.target === (n.kind === 'service' ? 'service' : n.offering)).map((p) => p.attachable))]
    .filter((a) => offered(a) && !gwCovered(n)?.attach.includes(a) && !c.edges.some((e) => e.kind === 'attach' && e.to === n.id && node(c, e.from)?.offering === a));
// the kernel's hint for an attachable: the target a starter catalog recommends, if any
export const hintOf = (offering: string, pairs: readonly AttachPair[]) => pairs.find((p) => p.attachable === offering && p.hint)?.target ?? '';
// cold test 12 C1, the one attach rule (moldable attachments): the blocks on the drawing an attachable may go on, the most
// likely first. The block a person selected, then what holds data (a database, then a cache, queue or bucket: what a
// certificate or a backup protects), then the catalog's hint, then any other block, a service and last the environment.
// From catalog data (the kernel's pairs and each block's family), the same for every attachable.
const LIKELY: Record<string, number> = { 'offering-database': 1, 'offering-cache': 2, 'offering-queue': 2, 'offering-bucket': 2 };
// svc: the service the builder edits (its node id): only what it may change is offered, itself, the blocks it uses or no
// service uses yet and the environment, never another service or a block another service uses
export function rankedTargets(c: Canvas, offering: string, pairs: readonly AttachPair[], offs: readonly Off[], selected = '', except = '', svc = ''): string[] {
  const hint = hintOf(offering, pairs);
  const mine = (id: string) => !svc || id === 'env' || id === svc || (node(c, id)?.kind === 'offering' && [svc, undefined].includes(ownerOf(c, id)));
  const score = (id: string) => {
    if (id === selected) return 0;
    const n = node(c, id);
    if (!n) return 7;
    if (n.kind === 'service') return 5;
    return LIKELY[modelOf(n, offs)] ?? (n.offering === hint ? 3 : 4);
  };
  return targetsOf(c, offering, pairs, except).filter(mine).map((id, i) => ({ id, i, s: score(id) })).sort((a, b) => a.s - b.s || a.i - b.i).map((x) => x.id);
}
// cold test 12 C1: a draft block connected to nothing, which publishing refuses with one instruction: an attachable that
// goes on no block, or another offering no service uses. A block a golden path brings, and one published, never count.
export function unconnectedOf(c: Canvas, pairs: readonly AttachPair[]): CNode[] {
  return c.nodes.filter((n) => n.kind === 'offering' && !n.pub && !n.tmpl && (attachable(n.offering, pairs) ? !c.edges.some((e) => e.kind === 'attach' && e.from === n.id) : !ownerOf(c, n.id)));
}
// cold test 13 C1, the one loose-block record: what a draft block connected to nothing needs, derived from the draft alone
// (never from the moment it was placed), so Your changes, its panel, the status line and publishing say the same after a
// reload. attach: it is an attachable; targets: the blocks on the drawing it may go on, as the Attach to picker ranks
// them, or the service that would use it; text: the one sentence every surface shows.
export type Loose = { node: CNode; attach: boolean; targets: string[]; text: string };
export function looseOf(c: Canvas, pairs: readonly AttachPair[], offs: readonly Off[] = []): Loose[] {
  const svc = c.nodes.find((n) => n.kind === 'service' && n.name === c.scope)?.id ?? '';
  const nm = (id: string) => (id === 'env' ? `the ${c.env} environment` : node(c, id)?.name ?? id);
  return unconnectedOf(c, pairs).map((n) => {
    const attach = attachable(n.offering, pairs);
    const targets = attach ? rankedTargets(c, n.offering ?? '', pairs, offs, '', n.id, svc) : svc ? [svc] : [];
    // what else it may go on that the drawing lacks, so a block on the drawing never hides the catalog's other targets
    const absent = [...new Set(pairs.filter((p) => p.attachable === n.offering && !['service', 'environment'].includes(p.target) && !targets.some((t) => node(c, t)?.offering === p.target)).map((p) => p.target))];
    const text = attach
      ? targets.length ? `${n.name} goes on nothing yet: attach it to ${andOr(targets.map(nm))}${absent.length ? `, or put it on a new ${andOr(absent)}` : ''}.` : `${n.name} goes on nothing yet, and nothing on the drawing takes it: first add ${attachesTo(n.offering, pairs)}.`
      : `No service uses ${n.name} yet: ${svc ? `use it in ${c.scope}` : 'connect a service to it'}, or remove it.`;
    return { node: n, attach, targets, text };
  });
}
export const unconnectedWords = (n: CNode, pairs: readonly AttachPair[], c?: Canvas, offs: readonly Off[] = []) =>
  (c && looseOf(c, pairs, offs).find((l) => l.node.id === n.id)?.text) || (attachable(n.offering, pairs)
    ? `${n.name} goes on nothing yet: it goes on ${attachesTo(n.offering, pairs)}.`
    : `No service uses ${n.name} yet.`);

// connect two blocks, in either order: the kinds of the two ends say who consumes and who provides, never the drag
// direction. An attachable lands on what accepts it (a backup dropped on a service lands on the one data store of that
// service that accepts it, or the canvas offers them: options), a service claims an offering, a service routes one of its
// ports through a gateway service, and a service calls another (that pair alone reads in the order drawn: caller first).
// Answers the edge, or why the two do not connect, in plain words.
// fix: the block whose own panel holds the way forward (its interfaces, say), which the builder offers to select
export type Refused = { why: string; options?: string[]; fix?: string };
export function connect(c: Canvas, from: string, to: string, pairs: readonly AttachPair[], port = ''): CEdge | Refused {
  let a = node(c, from), b = to === 'env' ? null : node(c, to) ?? null;
  if (!a || (!b && to !== 'env') || from === to) return { why: 'Pick two different blocks.' };
  const att = (n: CNode) => n.kind === 'offering' && attachable(n.offering, pairs);
  // the provider second: an attachable is the source, an offering a service claims the target, a gateway the target
  if (b && ((att(b) && !att(a)) || (a.kind === 'offering' && !att(a) && b.kind === 'service') || (a.kind === 'service' && b.kind === 'service' && a.gateway && !b.gateway))) [a, b, from, to] = [b, a, to, from];
  if (c.edges.some((e) => (e.from === from && e.to === to) || (e.from === to && e.to === from))) return { why: 'They are connected already.' };
  let kind: CEdge['kind'];
  if (att(a)) {
    if (b?.kind === 'service' && !attachTargets(c, from, pairs).includes(to)) {
      // a backup on a service goes on what holds that service's state: its claimed blocks that accept it
      const stores = attachTargets(c, from, pairs).filter((t) => t !== 'env' && ownerOf(c, t) === to);
      if (stores.length === 1) to = stores[0];
      else if (stores.length) return { why: `${b.name} has more than one block ${a.name} attaches to: pick one.`, options: stores };
      else return { why: `${a.name} does not attach to ${b.name}: ${notAccepted(a, b, c, pairs)}. ${b.name} claims none of what it attaches to yet.` };
      b = node(c, to)!;
    }
    if (b && dependsOnly(b)) return { why: `${a.name} cannot go on ${b.name}: the service only depends on it and holds none of its settings. Add ${withArticle(b.offering ?? 'block')} of its own to put ${a.name} on.` };
    if (!attachTargets(c, from, pairs).includes(to)) return { why: `${a.name} does not attach to ${b?.name ?? c.env}: ${notAccepted(a, b, c, pairs)}` };
    // the attachment is a value of one service's configurations: the service the target is, or the one that claims it,
    // claims the attachable too
    const own = b ? (b.kind === 'service' ? b.id : ownerOf(c, b.id)) : ownerOf(c, from);
    const was = ownerOf(c, from);
    if (b && !own) return { why: `Connect a service to ${b.name} first: the attachment is a setting of the service that claims it.` };
    if (b && was && was !== own) return { why: `${a.name} is claimed by ${node(c, was)?.name}; attach it to a block of that service, or place another ${a.offering}.` };
    if (own && !was) c.edges.push({ id: id('e'), kind: 'claim', from: own, to: from });
    kind = 'attach';
  } else if (!b) return { why: `${a.name} does not attach to ${c.env}: only an attachable offering, such as a backup, goes on an environment.` };
  else if (a.kind === 'offering' && b.kind === 'offering') return { why: `${a.name} and ${b.name} are both offerings: connect each to the service that uses it.` };
  else if (b.kind === 'offering') { if (ownerOf(c, to) && ownerOf(c, to) !== from) return { why: `${b.name} is claimed by ${node(c, ownerOf(c, to)!)?.name}.` }; kind = 'claim'; }
  else if (b.gateway && a.gateway) return { why: `${a.name} and ${b.name} are both gateways: route a service through one of them.` };
  else if (b.gateway) {
    if (!a.ports?.length) return { why: `${a.name} declares no HTTP or gRPC interface, so ${b.name} has nothing to route. Add one to its pacto.yaml (interfaces, with a port), publish it, then connect it again.`, fix: a.id };
    port ||= (a.ports.find((p) => p.port > 0) ?? a.ports[0]).name;
    const p = a.ports.find((x) => x.name === port);
    // a gateway sends traffic to a port: an interface that names none cannot be routed until it does
    if (p && !p.port) return { why: `${possessive(a.name)} interface ${p.name} declares no port, so ${b.name} cannot route it. Add port: <number> to interfaces.${p.name} in ${possessive(a.name)} pacto.yaml (with pacto_edit or in its repository), publish it, then connect it again.`, fix: a.id };
    kind = 'route';
  }
  else kind = 'dep';
  const e: CEdge = { id: id('e'), kind, from, to, ...(kind === 'route' ? { port } : {}) };
  c.edges.push(e);
  return e;
}
// why an attachable does not land on a target, in the kernel's terms: what the attachable attaches to
function notAccepted(a: CNode, b: CNode | null, c: Canvas, pairs: readonly AttachPair[]): string {
  const to = [...new Set(pairs.filter((p) => p.attachable === a.offering).map((p) => p.target))];
  const what = b ? (b.kind === 'service' ? 'a service' : b.offering) : 'an environment';
  return to.length ? `it attaches to ${andOr(to)}, and ${what} accepts none of it (AttachmentNotAccepted)` : `the catalog declares nothing ${a.offering} attaches to (AttachmentNotAccepted)`;
}
const andOr = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} or ${xs.at(-1)}`);
// what an attachable goes on, in words: any one of its targets, so "bucket or postgresql" (cold test 5 M1)
export const attachesTo = (offering: string | undefined, pairs: readonly AttachPair[]) => andOr([...new Set(pairs.filter((p) => p.attachable === offering).map((p) => p.target))]);
// The values an attachable takes on the target it goes on (cold test 5 C5): a choice of its own that names what the
// target is, by the target's catalog category or family (a backup's databaseNative on a database), is the one that
// target recommends. From catalog data, for every attachable and target.
// ponytail: matched by name; an x-pacto-attach-default annotation in the catalog when a choice and a category differ
export function attachDefaults(a: Pick<Off, 'tune'> | undefined, t: Pick<Off, 'cat' | 'fam'> | undefined): Record<string, string> {
  const words = [t?.cat, t?.fam].filter((w): w is string => !!w).map((w) => w.toLowerCase());
  if (!a || !words.length) return {};
  return Object.fromEntries(a.tune.flatMap((x) => { const v = (x.vals ?? []).find((y) => words.some((w) => y.toLowerCase().startsWith(w))); return v ? [[x.k, v]] : []; }));
}

// the start of a new service as the kernel takes it (block.StartKeys)
export function startBody(n: CNode): Record<string, unknown> | undefined {
  const s = n.start, ifs = (n.ports ?? []).map((p) => ({ name: p.name, port: p.port, protocol: p.protocol }));
  switch (s?.k) {
    case 'golden-path': return { golden_path: s.ref };
    case 'scratch': return { scratch: { interfaces: ifs, ...(n.domain ? { domain: n.domain } : {}) } };
    case 'workload': return { workload: s.workload };
    case 'repo': return { scratch: { dir: s.dir } };
    case 'external': return { external: { identity: s.identity, interfaces: ifs } };
    default: return undefined;
  }
}
export const isNew = (n: CNode) => n.kind === 'service' && !n.pub && !!n.start && n.start.k !== 'existing';

// The edit one service's edges make: each claimed offering as its configuration (named after the node), each route as an
// http-route or grpc-route configuration through the gateway, each service it calls as a dependency, and each attachment
// as the kernel's attach path (the attachable's configuration onto the target's, or onto the service itself).
// refs: the published reference of each service by name; a call to a service with none yet waits for the next round (wait).
// where: the environments the service runs in, those its contract declares and each gateway's facts, read once
export type Where = { envs: readonly string[]; declared: readonly string[]; gws: Readonly<Record<string, GwFacts>> };
// callRange: a service the builder adds to call accepts the major of the version it pins (^2.0.0 for host/x:2.3.1@sha256:...),
// as an offering's own dependency entry does: a ref with no range is a contract the validation refuses (EMPTY_COMPATIBILITY,
// path-graph: Services to call > Review and publish), and an unknown range leaves impact blind to a breaking change
export function callRange(ref: string): { compatibility?: string } {
  const at = ref.split('@')[0], tag = at.slice(at.lastIndexOf('/') + 1).split(':')[1] ?? '';
  const m = /^v?(\d+)\.\d+\.\d+/.exec(tag);
  return m ? { compatibility: `^${m[1]}.0.0` } : {};
}
export function serviceEdit(c: Canvas, s: CNode, offs: readonly Off[], refs: Readonly<Record<string, string>>, where?: Where): { edit: Record<string, unknown>; wait: boolean } {
  const out: Record<string, unknown> = ownEdit(s);
  let wait = false;
  const push = (k: string, v: unknown) => ((out[k] ??= []) as unknown[]).push(v);
  // r5 B4: a block that names a gateway answers at its public address in each environment: written once, and in the
  // values file of each environment where it differs (declaring the service's environments the contract lacks)
  const address = (cfg: string, gw: string, own: Record<string, string> = {}, perEnv = false): string => {
    const hs = addressesOf(s.name, where?.gws[gw], where?.envs ?? [], own, perEnv), top = hs[0]?.host ?? '';
    const apart = hs.slice(1).filter((h) => h.host && h.host !== top);
    for (const h of apart) push('set_environment_values', { environment: h.env, configuration: cfg, values: { host: h.host } });
    // an environment declared here gets its file: the address apart, else the one written once (a declared file must exist)
    if (apart.length) for (const e of (where?.envs ?? []).filter((x) => !where?.declared.includes(x) && !((out.add_environments ?? []) as unknown[]).some((a) => (a as { name: string }).name === x))) {
      push('add_environments', { name: e, file: `environments/${e}.yaml` });
      if (!apart.some((h) => h.env === e)) push('set_environment_values', { environment: e, configuration: cfg, values: { host: top } });
    }
    return top;
  };
  // a host typed in the block's own field answers in every environment, unless an environment's address was set apart
  const withAddress = (t: CNode) => {
    const g = String(t.values?.gateway ?? ''), typed = t.values?.host ?? '';
    if (!g) return t.values ?? {};
    const top = address(t.name, g, { ...Object.fromEntries((where?.envs ?? []).map((e) => [e, typed])), ...t.hosts }, tunable(offs.find((x) => x.n === t.offering), 'host'));
    return top ? { ...t.values, host: top } : t.values ?? {};
  };
  const owned = new Set(c.edges.filter((e) => e.kind === 'claim' && e.from === s.id).map((e) => e.to));
  for (const e of c.edges.filter((x) => x.from === s.id && !x.pub)) {
    const t = node(c, e.to);
    if (!t) continue;
    if (e.kind === 'claim') {
      const o = offs.find((x) => x.n === t.offering);
      if (!o) continue;
      const r = requestEdit(o, withAddress(t));
      for (const d of (r.add_dependencies as unknown[]) ?? []) push('add_dependencies', d);
      const env = Object.fromEntries(Object.entries(e.env ?? {}).filter(([, v]) => v));
      // a catalog row read without its consume entries still names the reference its snippet pins
      const cfgs = (r.add_configuration_refs as Record<string, unknown>[] | undefined) ?? (o.snippet?.ref ? [{ ref: o.snippet.ref, required: true }] : []);
      for (const cfg of cfgs) push('add_configuration_refs', { ...cfg, name: t.name, ...(Object.keys(env).length ? { env } : {}) });
    } else if (e.kind === 'route') {
      const p = s.ports?.find((x) => x.name === e.port);
      const route = p?.protocol === 'grpc' ? 'grpc-route' : 'http-route';
      const o = offs.find((x) => x.n === route);
      const name = `${route}-${t.name}-${e.port}`, host = address(name, t.name, e.hosts, tunable(o, 'host'));
      const values = { ...(host ? { host } : {}), visibility: 'public', gateway: t.name, interface: e.port };
      // a catalog row read without its consume entries still names the reference its snippet pins, as a claim does
      const base = o ? ((requestEdit(o, {}).add_configuration_refs as Record<string, unknown>[] | undefined)?.[0] ?? (o.snippet?.ref ? { ref: o.snippet.ref, required: true } : undefined)) : undefined;
      if (base) push('add_configuration_refs', { ...base, name, values: { ...((base.values as object) ?? {}), ...values } });
    } else if (e.kind === 'dep') { if (refs[t.name]) push('add_dependencies', { name: t.name, ref: refs[t.name], required: true, ...callRange(refs[t.name]) }); else wait = true; }
  }
  // a published offering with changed values is written again: removed and added back with them in the same edit
  for (const e of c.edges.filter((x) => x.kind === 'claim' && x.pub && x.from === s.id)) {
    // (with the names the app reads its keys under, so a value change keeps them and a rename marks it changed, cold test 3 B5)
    const t = node(c, e.to), o = offs.find((x) => x.n === t?.offering), env = Object.fromEntries(Object.entries(e.env ?? {}).filter(([, v]) => v));
    if (!t?.changed || !o) continue;
    const cfgs = (requestEdit(o, withAddress(t)).add_configuration_refs as Record<string, unknown>[] | undefined) ?? [];
    push('remove_configuration_refs', t.name);
    for (const cfg of cfgs) push('add_configuration_refs', { ...cfg, name: t.name, ...(Object.keys(env).length ? { env } : {}) });
  }
  // what was detached here leaves the service on publish
  for (const g of (c.gone ?? []).filter((x) => x.from === s.id)) push(g.kind === 'dep' ? 'remove_dependencies' : 'remove_configuration_refs', g.name);
  // attachments land on this service: those whose attachable or target is a configuration it claims, or the service itself
  for (const e of c.edges.filter((x) => x.kind === 'attach' && !x.pub && owned.has(x.from))) {
    const a = node(c, e.from)!, t = e.to === s.id ? null : node(c, e.to);
    if (e.to !== s.id && (!t || !owned.has(t.id))) continue;
    push('attach', { attachable: a.name, target: t?.name ?? '' });
  }
  return { edit: out, wait };
}

// The service's own fields a person changed here (cold test 5 C12): its owner, domain and interfaces against what its
// published revision says (base), each pacto_edit's field; an interface that changes is removed and added back. A new
// service's fields are its start's (startBody), so they make no second version.
const ifaceKey = (p: Port) => `${p.name}:${p.port}:${p.protocol}`;
export function ownEdit(s: CNode): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  const b = s.base;
  if (!s.pub || !b) return out;
  if (s.owner && s.owner !== b.owner) out.owner = s.owner;
  if (s.domain && s.domain !== b.domain) out.domain = s.domain;
  const was = new Set((b.ports ?? []).map(ifaceKey)), now = new Set((s.ports ?? b.ports ?? []).map(ifaceKey));
  const gone = (b.ports ?? []).filter((p) => !now.has(ifaceKey(p))).map((p) => p.name);
  const add = (s.ports ?? []).filter((p) => !was.has(ifaceKey(p))).map((p) => ({ name: p.name, type: p.protocol === 'grpc' ? 'grpc' : 'openapi', ...(p.port ? { port: p.port } : {}) }));
  if (gone.length) out.remove_interfaces = gone;
  if (add.length) out.add_interfaces = add;
  return out;
}
// cold test 8 M7: an interface the draft changes says what it was ("api (HTTP on port 8081, was 8080)")
const portWords = (p: Port, was?: Port) => {
  const pr = (x: Port) => (x.protocol === 'grpc' ? 'gRPC' : 'HTTP');
  const before = was ? [pr(was) !== pr(p) ? pr(was) : '', was.port !== p.port ? (was.port ? `port ${was.port}` : 'no port') : ''].filter(Boolean).join(' on ') : '';
  return `${p.name} (${pr(p)}${p.port ? ` on port ${p.port}` : ''}${before ? `, was ${before}` : ''})`;
};
// the same edit in words, one sentence a field
function ownItems(s: CNode): ChangeItem[] {
  const e = ownEdit(s);
  const add = (s.ports ?? []).filter((p) => (e.add_interfaces as { name: string }[] | undefined)?.some((x) => x.name === p.name));
  const gone = ((e.remove_interfaces as string[] | undefined) ?? []).filter((n) => !add.some((p) => p.name === n));
  return [...(e.owner ? [`${s.name} is owned by ${e.owner}`] : []), ...(e.domain ? [`${s.name} is in the domain ${e.domain}`] : []),
    ...(add.length ? [`${s.name} offers ${andList(add.map((p) => portWords(p, s.base?.ports?.find((b) => b.name === p.name))))}`] : []), ...(gone.length ? [`${s.name} stops offering ${andList(gone)}`] : [])].map((text) => ({ text }));
}
// The form of a service's own fields, drawn by the shared SchemaForm like every other block's: its name only while it is
// new (a published service's name is its address in the registry), its owner team and its business domain (which a new
// service's start takes only from scratch). A new service's name is required, so its form shows it first, never folded under
// More settings (round 9: a golden path's start said "Name it on the right" with no name field in sight)
// the name rule's shape, served by the server (lib/generated/field-rules.json, pkg/k8sname): a hint the form states, never
// its verdict, which the plan check gives
const NAME_RULE = RULES.namePattern, NAME = { pattern: NAME_RULE, maxLength: RULES.nameMax } as const;
// (each marked tunable: the form's "set once, the same in every environment" speaks of an offering's values, never of these)
const T = { type: 'string', 'x-pacto-tier': 'tunable' } as const;
// teams: the teams the owner is picked from (U04, kit ownerChoices), null when unread
// R7-15: a published service's owner changes through its one Change owner (OwnerEdit), never a second owner field here; a
// new service picks its owner as it is created
export const serviceSchema = (isNewSvc: boolean, domain = true, teams: readonly string[] | null = null): JsonSchema => ({ type: 'object', required: isNewSvc ? ['name', 'owner'] : [], properties: {
  ...(isNewSvc ? { name: { ...T, ...NAME, description: 'What every page and the registry call it. It cannot change once it is published' } } : {}),
  ...(isNewSvc ? { owner: { ...T, ...(teams?.length ? { enum: [...teams] } : { ...NAME, examples: ['payments'] }), description: 'The team that answers for it: its people approve what changes it' } } : {}),
  ...(domain ? { domain: { ...T, pattern: `^(${NAME_RULE.slice(1, -1)})?$`, maxLength: RULES.nameMax, examples: ['payments'], description: 'The business area it belongs to. Home groups services by it, and a call to a service of the same domain needs no address' } } : {}),
} });
// r4 C16: what a service picker takes when focus leaves it: the exact name, else the only name that contains what was typed
export function pickMatch(raw: string, names: readonly string[]): string {
  const v = raw.trim();
  if (!v) return '';
  if (names.includes(v)) return v;
  const m = names.filter((n) => n.includes(v));
  return m.length === 1 ? m[0] : '';
}

// Every block change the canvas makes, in the order the plan reads best (the ordered publish orders them again by kind):
// each new service's start, then each service's edit. A new service's edit needs its first revision published, and a
// call needs the called service's, so they wait for the next round (later).
export function changesOf(c: Canvas, offs: readonly Off[], refs: Readonly<Record<string, string>>, where?: Where): { now: BlockChangeBody[]; later: BlockChangeBody[] } {
  const now: BlockChangeBody[] = [], later: BlockChangeBody[] = [];
  for (const s of c.nodes.filter((n) => n.kind === 'service')) {
    // a new service from a golden path is the golden-path kind's start (block.KindGoldenPath), every other start the service's
    if (isNew(s)) now.push({ kind: s.start!.k === 'golden-path' ? 'golden-path' : 'service', name: s.name, ...(s.owner ? { owner: s.owner } : {}), start: startBody(s)!, origin: 'canvas' } as BlockChangeBody);
    const { edit, wait } = serviceEdit(c, s, offs, refs, s.name === c.scope ? where : undefined);
    if (Object.keys(edit).length || wait) (isNew(s) || wait ? later : now).push({ kind: 'service', name: s.name, edit, origin: 'canvas' } as BlockChangeBody);
  }
  return { now, later };
}

// What the canvas changes, one plain sentence an action, as Review and publish and Your changes list them: an attachment
// and the claim it brings with it are one item, and a claim names the environments it reaches.
// node: the block or connection it is about, which a click on the item selects (cold test 13 C1); act: a loose block's one
// action, Attach to for an attachable (Find, with the words to search, when nothing on the drawing takes it), Use it for
// another offering
export type ChangeItem = { text: string; node?: string; act?: 'attach' | 'find' | 'use'; find?: string };
// was: the values each published block (by name) was published with: an edited one says each field from that value to its
// new one, the same diff the YAML shows (cold test 5 C9)
// pairs: the kernel's attach pairs; given, a loose block says the loose-block record's sentence and carries its action
export function changeItemsOf(c: Canvas, envs: readonly string[] = [], was: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {}, pairs?: readonly AttachPair[], offs: readonly Off[] = []): ChangeItem[] {
  const nm = (nid: string) => (nid === 'env' ? c.env : node(c, nid)?.name ?? nid);
  const starts: Record<Start['k'], string> = { 'golden-path': 'from a golden path', scratch: 'from scratch', workload: 'from a running workload', repo: 'from a repository folder', external: 'as an external system', existing: '' };
  const out: ChangeItem[] = c.nodes.filter(isNew).map((n) => ({ node: n.id, text: `Create service ${n.name} ${starts[n.start!.k]}${n.start!.k === 'golden-path' ? ` ${(n.start as { gp: string }).gp}` : ''}${n.owner ? `, owned by ${n.owner}` : ''}${n.domain ? `, in the domain ${n.domain}` : ''}` }));
  for (const n of c.nodes.filter((x) => x.kind === 'service')) out.push(...ownItems(n).map((x) => ({ ...x, node: n.id })));
  const where = envs.length ? ` in ${andList([...envs])}` : '';
  const draft = c.edges.filter((x) => !x.pub);
  const said = (e: CEdge) => {
    const a = nm(e.from), b = nm(e.to), t = node(c, e.to);
    // the edges of a service this publish creates run right after it, in the same change set
    const after = [e.from, e.kind === 'attach' ? ownerOf(c, e.from) : ''].map((i) => node(c, i ?? '')).find((n) => n && isNew(n));
    const tail = after ? `, right after ${after.name} is created` : '';
    // a new block is its own step (Add ...): its connection says only that the service uses it (cold test 5, C14)
    if (e.kind === 'claim') return t?.kind === 'offering' && !t.pub && !attachable0(c, e.to) ? `${a} uses ${b}${where}${tail}` : `${a} gets ${what(t)}${attachable0(c, e.to) ? '' : where}${tail}`;
    if (e.kind === 'route') return `${a} is reached through ${b} on its ${e.port} interface${tail}`;
    // audit r3 W17: a service this publish creates (a declared workload included) restarts nothing: only a published one does
    if (e.kind === 'dep') return after || isNew(node(c, e.from) ?? ({} as CNode)) ? `${a} calls ${b}${tail}` : `${a} calls ${b} and restarts when you publish${tail}`;
    return e.to === 'env' ? `${node(c, e.from)?.offering ?? a} becomes available in ${b}${tail}` : `${b} gets ${what(node(c, e.from))}${tail}`;
  };
  // cold test 11 C17: one item per thing the person did. A new block and the connection that adds it are one action (its
  // service uses it), and an attachment and the claim it brings are one action; undoing the connection leaves the block
  // listed as waiting for a service to use it
  const adds = new Set<CEdge>();
  for (const n of c.nodes.filter((x) => x.kind === 'offering' && !x.pub && ownerOf(c, x.id) && !attachable0(c, x.id))) {
    const e = draft.find((x) => x.kind === 'claim' && x.to === n.id);
    if (e) adds.add(e);
    const tail = e ? said(e).replace(`${nm(e.from)} uses ${nm(e.to)}`, '') : '';
    out.push({ node: n.id, text: `Add ${what(n)}${e ? ` for ${nm(e.from)}${tail}` : ''}` });
  }
  for (const e of draft) {
    // the claim an attachment brings is said with it, and the claim of a new block with its Add
    if (adds.has(e) || (e.kind === 'claim' && attachable0(c, e.to))) continue;
    out.push({ node: e.kind === 'attach' ? e.from : e.id, text: said(e) });
  }
  for (const n of c.nodes.filter((x) => x.kind === 'offering' && x.pub && x.changed)) out.push({ node: n.id, text: changedText(n, was[n.name], nm(ownerOf(c, n.id) ?? '')) });
  for (const g of c.gone ?? []) out.push({ text: g.kind === 'dep' && !c.nodes.some((n) => n.kind === 'offering' && n.name === g.name) ? `${nm(g.from)} stops calling ${g.name}` : `${nm(g.from)} stops using ${g.name}` });
  if (pairs) for (const l of looseOf(c, pairs, offs)) out.push({ node: l.node.id, act: !l.attach ? 'use' : l.targets.length ? 'attach' : 'find', ...(l.attach && !l.targets.length ? { find: attachesTo(l.node.offering, pairs) } : {}), text: l.text });
  else for (const n of c.nodes.filter((x) => x.kind === 'offering' && !x.pub && !ownerOf(c, x.id))) out.push({ node: n.id, text: `${n.name} waits for a service to use it` });
  return out;
}
// The name the promoter gives a claim of a service's configuration in an environment (delivery.ResourceName, mirrored
// here and pinned by the same cases in canvas.test.ts): <service>-<configuration>-<environment>, with a hash of the
// domain (or of a dashed name) so two services never share one, cut to a DNS label
const dns = (x: string) => x.toLowerCase().replace(/[^a-z0-9-]+/g, '-');
const hex8 = async (x: string) => [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(x)))].slice(0, 4).map((b) => b.toString(16).padStart(2, '0')).join('');
export async function resourceName(domain: string, service: string, configuration: string, environment: string): Promise<string> {
  let n = dns(`${service}-${configuration}-${environment}`).replace(/^-+|-+$/g, '');
  if (domain) n += '-' + (await hex8(`${domain}/${service}`));
  else if (dns(service).includes('-') || dns(configuration).includes('-')) n += '-' + (await hex8(`${service}/${configuration}`));
  return n.length > 63 ? `${n.slice(0, 54).replace(/-+$/, '')}-${await hex8(n)}` : n;
}
// cold test 12 C2, the one TLS record: what a certificate on a block the app connects to changes for the app, read by
// What the app receives (its variables and snippet) and by Review (its workload step), so the two never disagree. The
// certificate issues into the Secret its composition names after its claim (<claim>-tls, tlsSecret); the workload mounts
// its ca.crt at /etc/tls/<name>; the connection gains <PREFIX>SSLROOTCERT and, where the client takes a URI, <PREFIX>TLS_URI.
export const tlsSecret = async (x: Pick<Tls, 'app' | 'cert'>, env: string, domain = '') => `${await resourceName(domain, x.app, x.cert, env)}-tls`;
// cold test 16 B1: one snippet per environment the service runs in, each mounting that environment's Secret by its literal
// name from tlsSecret, the resolver What the app receives reads. Kubernetes expands $(VAR) only in env values, command and
// args, so a volume's secretName never carries one.
export async function tlsSnippets(x: Tls, vars: readonly { name: string; value: string }[], envs: readonly string[], domain = ''): Promise<{ env: string; secret: string; text: string }[]> {
  return Promise.all(envs.map(async (env) => { const secret = await tlsSecret(x, env, domain); return { env, secret, text: tlsSnippet(x, vars, secret) }; }));
}
export function tlsOf(c: Canvas, target: string): Tls[] {
  const t = node(c, target), app = t?.kind === 'offering' ? node(c, ownerOf(c, t.id) ?? '')?.name ?? '' : '';
  if (!t || !app) return [];
  return c.edges.filter((e) => e.kind === 'attach' && e.to === target).flatMap((e) => {
    const a = node(c, e.from), host = a?.values?.host ?? '';
    return a && host ? [tlsRecord(app, a.name, host, a.values?.issuer ?? '', t.name)] : [];
  });
}
// cold test 14 C1: the TLS variable that replaces a plain connection key: an address (uri, url, dsn) by <PREFIX>TLS_URI;
// '' for a key nothing replaces (the password stays, a host or port the TLS URI carries is kept for apps that build their own)
export const replacedBy = (key: string, tlsNames: readonly string[]) => (/^(uri|url|dsn)$/i.test(key) ? tlsNames.find((n) => n.endsWith('TLS_URI')) ?? '' : '');
// the workload change as a snippet to copy: the variables and the ca.crt mount in the container, the Secret's volume in the pod
export function tlsSnippet(x: Tls, vars: readonly { name: string; value: string }[], secret: string): string {
  const vol = `${x.cert}-ca`.slice(0, 63);
  return [`# ${x.app}: in the container that connects to ${x.target}`, 'env:', ...vars.flatMap((v) => [`  - name: ${v.name}`, `    value: ${JSON.stringify(v.value)}`]),
    'volumeMounts:', `  - name: ${vol}`, `    mountPath: /etc/tls/${x.cert}`, '    readOnly: true', `# ${x.app}: in the pod`, 'volumes:', `  - name: ${vol}`, '    secret:', `      secretName: ${secret}`, '      items:', '        - key: ca.crt', '          path: ca.crt'].join('\n');
}
// cold test 12 C3, one naming rule for every attachable: a block attached to another is named <target>-<kind> (on the
// service itself, its kind alone), so what the promoter generates from it, <service>-<block>-<environment>, reads
// <service>-<target>-<kind> (a certificate's Secret payments-webhooks-postgresql-certificate-prod-…-tls)
export const attachName = (svc: string, target: string, offering: string) => (target && target !== svc ? `${target}-${offering}` : offering);
// an edited published block in words: each field from its published value to its new one; with no field changed, what
// changed is the names its service reads it under (cold test 3 B5)
const said = (k: string, v: string) => (!v ? 'not set' : /Millis$/.test(k) && Number.isFinite(Number(v)) ? `${Number(v) / 1000} CPU` : `${valueWords(v)}${unitOf(k) ? ` ${unitOf(k)}` : ''}`);
function changedText(n: CNode, before: Readonly<Record<string, unknown>> | undefined, owner: string): string {
  if (!before) return `Changes the settings of ${n.name}`;
  const now = n.values ?? {}, str = (v: unknown) => (v == null ? '' : String(v));
  const ks = [...new Set([...Object.keys(now), ...Object.keys(before)])].filter((k) => str(before[k]) !== str(now[k]));
  const part = (k: string) => `from ${said(k, str(before[k]))} to ${said(k, str(now[k]))}`;
  if (ks.length === 1) return `Changes ${inSentence(labelOf(ks[0]))} of ${n.name} ${part(ks[0])}`;
  return ks.length ? `Changes ${n.name}: ${andList(ks.map((k) => `${inSentence(labelOf(k))} ${part(k)}`))}` : `Changes how ${owner} reads ${n.name}`;
}
// an offering in a sentence, from the reader's side: "a postgresql database", its own name added only when it differs
// ("a postgresql database named orders-db"), never "postgresql as postgresql"
const NOUN: Record<string, string> = { 'offering-database': 'database', 'offering-cache': 'cache', 'offering-queue': 'queue', 'offering-bucket': 'bucket' };
function what(n: CNode | undefined): string {
  const o = n?.offering ?? n?.name ?? '', noun = NOUN[kindOfOffering(o)];
  const words = noun && !o.includes(noun) ? `${o} ${noun}` : o;
  return `${/^[aeiou]/i.test(words) ? 'an' : 'a'} ${words}${n && n.name !== o ? ` named ${n.name}` : ''}`;
}
// an offering node that is attached to something (the source of an attach edge): its claim is said with the attachment
const attachable0 = (c: Canvas, nid: string) => c.edges.some((x) => x.kind === 'attach' && x.from === nid && !x.pub);
export const sentencesOf = (c: Canvas): string[] => changeItemsOf(c).map((i) => i.text);

// ── cold test 1 (2026-12-14) ──
// a new block's values: its defaults, and the smallest size class its enum offers (a default of large means three
// instances nobody asked for)
const SIZES = ['nano', 'micro', 'xsmall', 'xs', 'small', 's', 'medium', 'm', 'large', 'l', 'xlarge', 'xl', '2xlarge', 'xxl'];
export function defaultsOf(o: Pick<Off, 'tune'>): Record<string, string> {
  return Object.fromEntries(o.tune.flatMap((t) => {
    const sized = /(^|\.)(class|size)$/i.test(t.k) ? (t.vals ?? []).filter((v) => SIZES.includes(v.toLowerCase())).sort((a, b) => SIZES.indexOf(a.toLowerCase()) - SIZES.indexOf(b.toLowerCase()))[0] : undefined;
    const v = sized ?? t.def;
    return v == null ? [] : [[t.k, String(v)]];
  }));
}
// The required values a block written by this publish leaves empty: the review blocks on them, so no review says OK
// while a field is empty. A route through a shared gateway takes the gateway's certificate, login and DNS.
// all: every block, published ones this publish does not write included (the panel says what one lacks as it opens)
export function missingOf(c: Canvas, offs: readonly Off[], all = false): { node: CNode; keys: string[] }[] {
  return c.nodes.flatMap((n) => {
    if (n.kind !== 'offering' || n.tmpl || (n.pub && !n.changed && !all)) return [];
    const o = offs.find((x) => x.n === n.offering);
    const viaGw = o?.fam === 'route' && !!n.values?.gateway;
    const keys = (o?.tune ?? []).filter((t) => t.p?.required && !t.p.sensitive && !(viaGw && /^(tls|auth|dns)\./.test(t.k)) && !String(n.values?.[t.k] ?? t.def ?? '').trim()).map((t) => t.k);
    return keys.length ? [{ node: n, keys }] : [];
  });
}
// reading: the offerings whose consume entries are still being read, never judged before they land
// refs: every published service's reference, given only once the registry's whole service list was read
// edge: the call a NotFound names, so the notice offers its removal beside its words (a notice with no way forward is a dead end)
export function blockedOf(c: Canvas, offs: readonly Off[], pairs?: readonly AttachPair[], reading: readonly string[] = [], refs?: Readonly<Record<string, string>>): (Refusal & { edge?: string }) | null {
  // a call needs the called service's published contract: one the registry holds none of would wait for a publish that
  // never comes, so Review and publish says so instead of doing nothing (a service drawn new here waits for its own)
  const call = refs ? c.edges.find((e) => { const t = e.kind === 'dep' && !e.pub ? node(c, e.to) : undefined; return t?.kind === 'service' && !isNew(t) && !refs[t.name]; }) : undefined;
  const unref = call && node(c, call.to);
  if (call && unref) return { code: 'NotFound', message: `Pacto holds no published contract of ${unref.name} to call: remove the call, or publish ${unref.name} first.`, edge: call.id };
  const loose = pairs ? looseOf(c, pairs, offs) : [];
  // what an attachable goes on is a required value: a loose one is refused as the kernel refuses a missing parameter
  if (loose.length) return { code: 'ParameterRequired', message: loose[0].text };
  // a service started from a running workload names that workload before it plans (the kernel's own refusal, said first)
  const wl = c.nodes.find((n) => n.kind === 'service' && isNew(n) && n.start?.k === 'workload' && !n.start.workload.trim());
  if (wl) return { code: 'ParameterRequired', message: `${wl.name} needs the workload it adopts: select it and type it under Workload as namespace/kind/name, such as shop/Deployment/legacy-billing.` };
  // a block whose offering gives a service no configuration to name (no consume entries, no snippet: an environment
  // offering, which an environment runs on, or one no provider offers yet) would publish no change at all, so Review and
  // publish says what to do instead of doing nothing
  const bare = c.edges.filter((e) => e.kind === 'claim' && !e.pub).map((e) => node(c, e.to)).find((t) => { const o = t && offs.find((x) => x.n === t.offering); if (!t || t.kind !== 'offering' || !o || reading.includes(o.n)) return false; const r = requestEdit(o, {}); return !r.add_configuration_refs && !r.add_dependencies && !o.snippet?.ref; });
  if (bare) return { code: 'ArgumentInvalid', message: `Remove ${bare.name} before you publish: it gives a service no configuration to name` };
  const m = missingOf(c, offs);
  if (!m.length) return null;
  return { code: 'ParameterRequired', message: m.map((x) => `${x.node.name} needs its ${andList(x.keys.map((k) => inSentence(labelOf(k))))}`).join('; ') + `: select ${m.length > 1 ? 'each' : 'it'} and fill ${m.length > 1 || m[0].keys.length > 1 ? 'them' : 'it'} in.` };
}
// whether a block runs today, in plain words: only a published block a target runs does
// undelivered: the version its service published and has not delivered yet, whose blocks run nowhere though the service does
export function runWords(o: { pub: boolean; running: boolean; claimed?: boolean; undelivered?: string }): string {
  if (!o.pub) return 'A draft: nothing runs until you publish';
  if (o.undelivered) return `Published in ${o.undelivered}, not delivered yet`;
  if (o.running) return 'It runs today';
  return o.claimed ? 'Requested: it is created where its service runs' : 'Published, not running yet';
}
// where a published block of the service runs, from the same facts as the service page: a version published and not
// delivered yet says so, and a service that runs elsewhere names where (cold test 2, B1); where it is created is every
// environment its service runs in, never only the one the drawing shows (cold test 12 m7, one scope rule)
export function boxRunWords(o: { owner: string; where: readonly string[]; undelivered: string; live: boolean; env: string }): string {
  const w = o.where;
  if (o.undelivered) return `Published in ${o.owner} ${o.undelivered}, not delivered yet: ${w.length ? `${andList([...w])} still run${w.length > 1 ? '' : 's'} an earlier version` : `${o.owner} runs nowhere yet`}`;
  if (o.live) return `Requested by ${o.owner}: the platform creates it in ${w.length ? andList([...w]) : o.env}`;
  return w.length ? `Published; ${o.owner} runs in ${andList([...w])}, not in ${o.env}` : `Published; ${o.owner} runs in no environment yet`;
}
// The services the Add list offers beside the offerings: the shared gateways first, marked; never the one it edits or
// one already placed, never a name an offering already carries (the platform service behind it) and never a raw key
// (k8s:…/…), which reads as no name at all.
export function otherServicesOf(names: readonly string[], offs: readonly Off[], gws: readonly string[], scope: string, placed: readonly string[]): { n: string; gw: boolean }[] {
  const offered = new Set(offs.map((o) => o.n));
  return names.filter((n) => n !== scope && !placed.includes(n) && !offered.has(n) && !/[:/]/.test(n)).map((n) => ({ n, gw: gws.includes(n) })).sort((a, b) => +b.gw - +a.gw || a.n.localeCompare(b.n));
}
// a route's gateway field picks from the fleet's shared gateways (a free text field let a person type one that is none)
type Sch = { properties?: Record<string, Sch>; enum?: unknown[]; [k: string]: unknown };
export function withGateways(s: Sch, gws: readonly string[]): Sch {
  if (!gws.length || !s.properties?.gateway) return s;
  // the gateway first: the fields it covers depend on it (cold test 3, C8)
  const { gateway, ...rest } = s.properties;
  // it names another block, a gateway service: a choice of the ones that exist, as every such field is (cold test 5 C16)
  return { ...s, properties: { gateway: { ...gateway, enum: [...gws], 'x-pacto-dependency': 'gateway' }, ...rest } };
}
// A field that names another configuration of the service (its schema's x-pacto-dependency, cold test 3 C8) picks from
// the configurations of that offering that exist (namesOf); with none, it keeps the offering it needs, so the form can
// offer to add one. Any offering's schema, never one field by name.
export function withDependencies(s: Sch, tune: readonly Tune[], namesOf: (offering: string) => string[]): Sch {
  for (const t of tune) {
    const dep = t.p?.dependency; if (!dep) continue;
    const ks = t.k.split('.'); let m: Sch | undefined = s;
    for (const k of ks.slice(0, -1)) m = m?.properties?.[k];
    const leaf = m?.properties?.[ks.at(-1)!]; if (!leaf) continue;
    const ns = namesOf(dep);
    m!.properties![ks.at(-1)!] = { ...leaf, 'x-pacto-dependency': dep, ...(ns.length ? { enum: ns } : {}) };
  }
  return s;
}
// cold test 14 C6: a field that names another block (x-pacto-dependency) reads what is attached to its block: the attachment
// writes it on publish, so the form shows that name as its one choice and says so, never "Not set" beside "Backed up by".
// attached: the name of the block of that offering attached to it, '' for none. Any offering's schema, never one field by name.
export function withAttached(s: Sch, tune: readonly Tune[], attached: (offering: string) => string): Sch {
  for (const t of tune) {
    const dep = t.p?.dependency, name = dep ? attached(dep) : ''; if (!name) continue;
    const ks = t.k.split('.'); let m: Sch | undefined = s;
    for (const k of ks.slice(0, -1)) m = m?.properties?.[k];
    const leaf = m?.properties?.[ks.at(-1)!]; if (!leaf) continue;
    m!.properties![ks.at(-1)!] = { ...leaf, enum: [name], default: name, description: `Set by ${name}, which is attached to it. To change it, attach another ${dep} or remove ${name}.` };
  }
  return s;
}
// the version a plan publishes: service.version in its declarations; '' when they name none
// A line scan, never one backtracking regular expression over the whole text (CodeQL js/redos).
export function versionOf(decl: string): string {
  let inService = false;
  for (const line of decl.split('\n')) {
    // cold test 16 M10: a new service's plan writes service as one flow mapping ({name: x, version: 0.1.0, ...})
    if (line.startsWith('service:') && line.includes('{')) { const m = /[{,]\s*version:\s*["']?([^\s"',}]+)/.exec(line); if (m) return m[1]; continue; }
    if (/^service:\s*$/.test(line)) { inService = true; continue; }
    if (!inService) continue;
    if (!/^[ \t]/.test(line)) { if (line.trim()) inService = false; continue; }
    const m = /^[ \t]+version:[ \t]*["']?([^\s"']+)/.exec(line);
    if (m) return m[1];
  }
  return '';
}
// the Secret an offering gives the app, its {name} filled with the configuration's name
export const secretName = (tpl: string, name: string) => tpl.replaceAll('{name}', name);
// a golden-path draft's name: the team and the template (payments-http-service), never a bare svc
export const templateName = (c: Canvas, gp: string, team: string, taken: readonly string[] = []) => uniqName(c, team && !gp.startsWith(team + '-') ? `${team}-${gp}` : gp, taken);

// The builder's drafts (cold test 1 B7, cold test 5 B1): one per service, each under its own id, kept in this browser
// (the one draft store, below) as the demo's publishes and the box positions are, so a reload, a new tab or a browser opened again
// brings the draft back (a tab's sessionStorage lost it while the publishes stayed). The environment picker only scopes
// what the drawing shows, so the environment is no part of the key: a draft opened before the service's environments
// are read is the same draft after. A draft ends only when the person removes everything in it; a new service started at
// Build a service, not yet published, opens again there. A store that does not parse starts over. Each draft is one
// person's (cold test 4's blocks that appear without a click, cold test 8 C3): another person signed in to this browser
// opens their own, so nothing lands in their Your changes that they did not add.
// R5-14 (RC46): each canvas draft lives in the one draft store (data/draftStore.ts) as kind canvas, filed under its canvas
// id, its object the service it edits and its revision the published one it was made on (c.rev); oldest first, as kept
// seq: the stamp of the save that wrote it, so a tab finds out another tab published or changed its draft (draftMoved)
type Drafts = Record<string, Canvas & { seq?: string }>;
const drafts = (): Drafts => Object.fromEntries(store.all().filter((r) => r.kind === 'canvas' && r.value && typeof r.value === 'object').sort((a, b) => a.at - b.at).map((r) => [r.name, r.value as Canvas & { seq?: string }]));
const ok = (d: Canvas | undefined): d is Canvas => !!d && Array.isArray(d.nodes) && Array.isArray(d.edges);
const newId = () => id('cv');
// blankCanvas (R13-10, RC46): a drawing of its own for a new object, with a canvas id no other draft carries, so a new
// service started over a drawing that still holds another service's draft never writes into (or clears) that draft
export const blankCanvas = (env: string, by = ''): Canvas => ({ id: newId(), env, scope: '', by, nodes: [], edges: [] });
// loadCanvas: the draft of service scope, shown in env; with no service (Build a service), the newest draft whose service
// is new and unpublished, else an empty one. Every draft it answers carries its id, which saveCanvas files it under.
// by: the person opening it; a draft kept before drafts named their person is taken by whoever opens it first
// U29: with no service named, nothing is resumed on its own: Build a service asks "Which service?" and offers each
// unfinished new service (newDrafts) to continue
export function loadCanvas(env: string, scope = '', by = ''): Canvas {
  const d = Object.values(drafts()).filter((x) => ok(x) && (x.by ?? by) === by).reverse().find((x) => (x.scope ?? '') === scope);
  if (!d) return { ...blankCanvas(env, by), scope };
  const r: Canvas & { seq?: string } = { ...d, env, by, id: d.id ?? newId() };
  delete r.seq;
  return r;
}
// the new services this person left unfinished, newest first, by name
// R4-03: a name the fleet already lists (published here, in another tab or by another path) is no new service to continue:
// pass the published names and it is left out
export const newDrafts = (by = '', published: readonly string[] = []): string[] => [...new Set(Object.values(drafts()).filter((x) => ok(x) && (x.by ?? by) === by && x.nodes.some((n) => isNew(n) && n.name === x.scope)).reverse().map((x) => x.scope ?? ''))].filter((n) => !!n && !published.includes(n));
// R10-07 (RC46): a draft is keyed to its object and its source. sourceOf: what a new service's draft builds from (the
// golden path it started from, gp:<name>; a workload it describes, workload:<ns/kind/name>; else its start kind), so a
// door that would start a second draft from the same source offers the first back (Continue or Discard) instead.
export const sourceOf = (st: Start | undefined): string => (!st ? '' : st.k === 'golden-path' ? `gp:${st.gp}` : st.k === 'workload' && st.workload ? `workload:${st.workload}` : st.k);
// draftFrom: this person's unfinished new service started from source, by name, or '' when none waits
export const draftFrom = (source: string, by = '', published: readonly string[] = []): string => (!source ? '' : Object.values(drafts()).filter((x) => ok(x) && (x.by ?? by) === by && !published.includes(x.scope ?? '')).reverse().find((x) => x.nodes.some((n) => isNew(n) && n.name === x.scope && sourceOf(n.start) === source))?.scope ?? '');
// RC46 (unified audit round 2 V02), the one draft rule: a draft is what is not published yet. A drawing whose every
// block, connection and service field is the published one holds no draft: publishing clears it, and only then
export const sameJson = (a: unknown, b: unknown) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
const fieldsMoved = (n: CNode) => n.kind === 'service' && !!n.pub && !!n.base && (!sameJson(n.owner ?? n.base.owner, n.base.owner) || !sameJson(n.domain ?? n.base.domain, n.base.domain) || (n.ports !== undefined && n.base.ports !== undefined && !sameJson(n.ports, n.base.ports)));
export const pendingOf = (c: Canvas) => c.nodes.some((n) => !n.pub || n.changed || fieldsMoved(n)) || c.edges.some((e) => !e.pub) || !!c.gone?.length || !!Object.keys(c.avail ?? {}).length;
// saveCanvas files c under its id, as the newest draft, with its newest undo steps; a draft with nothing unpublished left
// in it, and one a door started that the person has not changed yet, is removed. It answers the stamp it wrote.
// ponytail: the newest 20 undo steps are kept, each a whole drawing; keep diffs if a drawing ever outgrows storage
export const saveCanvas = (c: Canvas | null, undo: readonly string[] = []): string => {
  if (!c) return '';
  let seq = id('s');
  const cid = c.id ?? `${c.env}\n${c.scope ?? ''}`, name = canvasName(c);
  // a record an older page filed under this drawing's canvas id moves to the drawing's object (R12-06)
  for (const r of store.all()) if (r.kind === 'canvas' && r.name !== name && (r.name === cid || (r.value as Canvas | null)?.id === cid)) store.clear('canvas', r.name);
  if (name && pendingOf(c) && !c.untouched) store.replace('canvas', name, { rev: c.rev ?? '', value: { ...c, id: cid, seq, ...(undo.length ? { undo: undo.slice(-20) } : {}) }, base: null, asked: null, source: sourceOf(c.nodes.find((n) => n.name === c.scope)?.start) });
  else { if (name) store.clear('canvas', name); seq = ''; } // nothing kept (a door's untouched start, a drawing back at its base, or one of no service yet): no stamp
  // storage off: the draft lives in the page, with no stamp
  return seq && seqOf(cid) === seq ? seq : '';
};
// canvasName (R12-06, RC46): the name a drawing's draft is filed under: the service it edits (its scope), and its person
// when it names one (a draft is its author's: another person in this browser keeps their own). Never the canvas id: a
// drawing of no service yet is kept nowhere, so no list ever names a draft "Your changes to cvmw98bt2dh"
export const canvasObject = (c: Pick<Canvas, 'scope' | 'nodes'>): string => c.scope || (c.nodes ?? []).find((n) => n.kind === 'service' && n.name)?.name || '';
export const canvasName = (c: Pick<Canvas, 'scope' | 'by' | 'nodes'>): string => { const o = canvasObject(c); return o ? (c.by ? `${o}|${c.by}` : o) : ''; };
// canvasKey (RC46): the stored record of drawing c, by its object, source and base (draftStore.recId): the one record a
// Discard of this drawing removes, never another source's draft of the same service
export const canvasKey = (c: Canvas): string => store.recId({ kind: 'canvas', name: canvasName(c), source: sourceOf(c.nodes.find((n) => n.name === c.scope)?.start), rev: c.rev ?? '' });
// the stamp of the stored draft id ('' when none is stored)
export const seqOf = (id = '') => (id ? Object.values(drafts()).find((x) => x.id === id)?.seq ?? '' : '');
// V02: a stale tab never publishes a draft another tab published or changed since this tab last kept it: the stored copy
// is gone, or carries another stamp. A draft this tab never kept (a door's untouched start) has nothing to compare.
export function draftMoved(c: Canvas, seq: string): string {
  if (!seq || !pendingOf(c)) return '';
  const st = seqOf(c.id); if (st === seq) return ''; return st ? 'This draft was changed in another tab or window since you opened it here. Reload to continue from the newest copy.' : 'This draft was published or discarded in another tab or window since you opened it here. Reload to see what is published now.';
}
// V02: a draft of a published service re-bases on a newer published version (another person, tab or agent published
// since it started): every service field the person did not change follows the newest version; what they changed stays
// theirs and plans against the newest. Answers whether it moved. A preview's prerelease (<version>-preview.<id>, its
// .discarded mark) runs the draft's own changes for nobody else: it is no newer version to re-base on.
// newerRev: whether published version a is newer than b (semver, a leading v ignored; a version that is not semver is
// newer only when it differs, so a draft never pins to a base it cannot order)
export function newerRev(a: string, b: string): boolean {
  const p = (v: string) => /^v?(\d+)\.(\d+)\.(\d+)/.exec(v)?.slice(1).map(Number);
  const x = p(a), y = p(b);
  if (!x || !y) return a !== b;
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] > y[i];
  return false;
}
export function rebase(c: Canvas, svc: string, rev: string, now: { owner?: string; domain?: string; ports?: Port[] }): boolean {
  const n = c.nodes.find((x) => x.kind === 'service' && x.name === svc);
  if (!rev || c.rev === rev || rev.includes('-preview.')) return false;
  // R14-08 (RC46): a base only moves forward. A read that still answers an older version (a fleet snapshot taken before
  // the person's own publish landed) is no publish since the draft started: the draft keeps the newer base it holds
  if (c.rev && !newerRev(rev, c.rev)) return false;
  const moved = !!c.rev;
  c.rev = rev;
  if (!n?.base) return moved;
  for (const k of ['owner', 'domain', 'ports'] as const) {
    if (now[k] === undefined) continue;
    if (n[k] === undefined || sameJson(n[k], n.base[k])) (n as Record<string, unknown>)[k] = now[k];
    (n.base as Record<string, unknown>)[k] = now[k];
  }
  return moved;
}
// V02: the draft waiting for service svc in this browser, for its page: when it started and how many blocks and
// connections it changes; null when none waits
export function waitingDraft(svc: string, by = ''): { at?: string; changes: number } | null {
  const d = Object.values(drafts()).find((x) => ok(x) && (x.by ?? by) === by && x.scope === svc && pendingOf(x));
  // the objects its change items name, each once: the count Review and publish says for the same draft (draftChanges)
  return d ? { at: d.at, changes: store.draftChanges(changeItemsOf(d).map((x) => ({ of: x.node }))) } : null;
}

// the palette: every catalog offering (declared ones placeable, found ones shown as not offered yet), every golden path as
// a start, sorted by group and name
// model: the isometric model the item stands as on the room, drawn beside its name
// sum: its one-line summary, the words its Offerings card shows (cold test 2 M1)
// R4-04 (RC02): the Add list reads the one availability answer Offerings reads (an offering you may not request folds
// under Not available to you there), so it never offers what the catalog says you cannot have
export const NOT_YOURS = 'not available to you: ask its team for access from its Offerings page';
export type PaletteItem = { key: string; label: string; group: string; model: string; offering?: string; gp?: Gp; muted?: string; words?: string; sum?: string };
// waiting (R7-08, RC03): offerings a proposal still waits to publish, by name with why: the Add list shows each muted with
// its reason (Show not offered here), never leaves out what Offerings lists as waiting
export function paletteOf(offs: readonly Off[], gps: readonly Gp[], waiting: ReadonlyMap<string, string> = new Map()): PaletteItem[] {
  // R11-07 (RC46): what waits for review is the catalog's one rule (pendingRows): a proposal of a name not declared yet, even
  // one that runs; it is listed once, under Waiting for review, as Offerings counts it
  const pend = pendingRows(waiting, new Set(offs.filter((o) => o.prov !== 'inferred').map((o) => o.n)));
  const waits = new Set(pend.map((x) => x.n));
  const out: PaletteItem[] = offs.filter((o) => !(o.prov === 'inferred' && waits.has(o.n))).map((o) => { const model = offModel(o, o.n), group = groupOf(o); return { key: `off:${o.n}`, label: o.n, sum: o.summary, group, model, offering: o.n, words: [o.n, group, o.fam, o.cat, o.summary, SYN[model], SYN[o.n]].filter(Boolean).join(' ').toLowerCase(), ...(o.prov === 'inferred' ? { muted: 'not offered yet' } : o.requestable === false ? { muted: NOT_YOURS } : {}) }; });
  for (const g of gps) out.push({ key: `gp:${g.n}`, label: g.n, sum: g.summary, group: 'Golden paths', model: 'service', gp: g, ...(g.prov === 'inferred' ? { muted: 'not accepted yet' } : {}) });
  for (const { n, why } of pend) out.push({ key: `wait:${n}`, label: n, group: 'Waiting for review', model: 'offering', muted: `proposed: it ${why}`, words: `${n} waiting proposed` });
  return out.sort((a, b) => a.group.localeCompare(b.group) || a.label.localeCompare(b.label));
}
// the Add list's "attaches" tag in plain words: what attaching means and what the attachable goes on ('' when it does not)
// the Add list's tag on an attachable, from the catalog's pairs (cold test 4, C5): what it attaches to, said on the item
export function attachTag(offering: string | undefined, pairs: readonly AttachPair[]): string {
  const to = attachesTo(offering, pairs);
  return to ? `attaches to ${to}` : '';
}
// cold test 4 C5 / 5 M2: what an Add list entry is, in one line from catalog data: what an attachable goes on; else
// whether the platform creates one for each service (an offering of a catalog interface) or one runs that every service
// that uses it shares (a service that offers it, run by its team): cache and redis read apart
// U41: one entry per goal: with shared gateways on the list, a gateway offering says it makes a new one of your own, so it
// never reads as the way to route through a shared one (shared: how many shared gateways the list offers)
export function factOf(o: Pick<Off, 'n' | 'iface' | 'owner'> & { fam?: string; cat?: string }, pairs: readonly AttachPair[], shared = false): string {
  if (shared && offModel(o as Off, o.n) === 'offering-gateway') return 'Creates a new gateway of your own. To route through a shared one, pick it under Shared gateways';
  // R18-32 (RC25): every entry says when to pick it, from the same record, so cache and redis read apart at a glance
  return attachTag(o.n, pairs) || (o.iface ? 'Pick it when the service needs one of its own: the platform creates one for each service that uses it' : `Pick it to share the one ${o.owner ? `${o.owner} runs` : 'that runs'} with every service that uses it`);
}
export function attachTip(offering: string | undefined, pairs: readonly AttachPair[]): string {
  const to = attachesTo(offering, pairs);
  return to ? `It attaches: drag it onto ${to}, and the platform sets it up there. No service calls it.` : '';
}
// The Add list's search (cold test 2 B5): every word typed is found in the item's name, its group, its interface's
// category and family, its summary or a synonym of what it is ("database" finds postgresql, "tls" the certificate)
const SYN: Record<string, string> = { 'offering-database': 'database db sql relational', 'offering-cache': 'cache key value memory', 'offering-queue': 'queue messaging topic events', 'offering-bucket': 'bucket storage object files', certificate: 'tls ssl https cert', backup: 'restore snapshot', gateway: 'ingress traffic', 'http-route': 'route ingress dns host', 'grpc-route': 'route ingress dns host' };
// nameRank (builder round 10 C15): how closely a name answers the search, for the Add list's order: 0 the name itself, 1
// a name that starts with it, 2 one that holds it, 3 one found only by its group, summary or synonyms
export function nameRank(name: string, q: string): number {
  const n = name.toLowerCase(), w = q.trim().toLowerCase();
  return !w ? 3 : n === w ? 0 : n.startsWith(w) ? 1 : n.includes(w) ? 2 : 3;
}
// where the Services to call group sorts among the offering groups while searching (cold test 11 C5): after an offering
// group whose best match is as good, so the offering of the kind being added comes first ('postgres' finds the
// postgresql offering above postgresql-ha, a service), and before a worse one. null with no search.
export const svcGroupOrder = (names: readonly string[], q: string) => (q.trim() && names.length ? Math.min(...names.map((n) => nameRank(n, q))) + 0.5 : null);
// cold test 12 C1: "bucket or postgresql" (what Find searches for an attachable's targets) finds either: each part split
// on "or" and commas is a search of its own, every word of one part found in the item
export const paletteMatch = (it: PaletteItem, q: string) => q.trim().toLowerCase().split(/\s*(?:,|\bor\b)\s*/).map((p) => p.split(/\s+/).filter(Boolean)).filter((p) => p.length).some((p) => p.every((w) => forms(w).some((f) => (it.words ?? it.label.toLowerCase()).includes(f)))) || !q.trim(); // R5-19: the aliases of the one search rule (kit/match.ts)
const GROUP: Record<string, string> = { network: 'Traffic', networking: 'Traffic', security: 'Security', identity: 'Security', database: 'Data', cache: 'Data', messaging: 'Data', storage: 'Data', data: 'Data', observability: 'Operations', platform: 'Platform', compute: 'Platform', ai: 'AI' };
// an offering's group: its interface's category, else what its name says it is (a catalog entry with no interface yet)
const BY_NAME: [RegExp, string][] = [[/postgres|mysql|database|db$|redis|cache|messag|queue|kafka|nats|object|bucket|store|backup/, 'Data'], [/route|gateway|dns|ingress/, 'Traffic'], [/secur|scan|policy|secret|cert|auth|identity/, 'Security'], [/observ|metric|log|trace/, 'Operations'], [/model|agent|ai/, 'AI']];
// RC25 (V30): the one category of a catalog block, which the Add list groups by and ViewOfferings reads too (lane v)
export const groupOf = (o: Pick<Off, 'n' | 'cat'>) => GROUP[o.cat ?? ''] ?? BY_NAME.find(([re]) => re.test(o.n))?.[1] ?? 'Platform';

// A block change as block-style YAML for the Code view: mappings and lists indented two spaces, a string quoted only
// when YAML would read it as something else.
// ponytail: plain JSON values only (what a change body holds); anchors, multi-line strings and tags never appear
export function toYaml(v: unknown, ind = ''): string {
  const scalar = (x: unknown) => (typeof x === 'string' ? (/^[\w./@:-][\w ./@:-]*$/.test(x) && !/^(true|false|null|yes|no|on|off|~|[-+]?\d[\d._eE+-]*)$/i.test(x) && !/: |:$/.test(x) ? x : JSON.stringify(x)) : JSON.stringify(x));
  if (Array.isArray(v)) return v.length ? v.map((x) => (x && typeof x === 'object' ? `${ind}- ${toYaml(x, ind + '  ').trimStart()}` : `${ind}- ${scalar(x)}`)).join('\n') : `${ind}[]`;
  if (v && typeof v === 'object') {
    const es = Object.entries(v).filter(([, x]) => x !== undefined);
    return es.length ? es.map(([k, x]) => (x && typeof x === 'object' && (Array.isArray(x) ? x.length : Object.keys(x).length) ? `${ind}${k}:\n${toYaml(x, ind + '  ')}` : `${ind}${k}: ${x && typeof x === 'object' ? (Array.isArray(x) ? '[]' : '{}') : scalar(x)}`)).join('\n') : `${ind}{}`;
  }
  return ind + scalar(v);
}

// The canvas draft as the Code view shows it: each change as YAML, and the CLI and MCP calls that plan and publish the
// same set
// made: the files a start generates beside its change (templateFiles), listed after the changes
// R5-02 (RC08): the object a change makes, the one rule every builder surface names a change by (Code's files, its CLI and
// agent lines, Review): the kernel plans a new service from a golden path as kind golden-path with start golden_path, but
// what it makes is a service from that golden path, never a golden path named after the service. The server's draft
// listing reads the same rule (pkg/dashboard objectOf), so Delivery says it too.
export const gpName = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].replace(/:[^/:]*$/, '').split('/').pop() ?? ref;
export function objectOf(c: Pick<BlockChangeBody, 'kind' | 'name' | 'start'>): { kind: string; name: string; origin: string; said: string } {
  const ref = (c.start as { golden_path?: string } | undefined)?.golden_path, name = c.name ?? '';
  if (madeKind(c) !== c.kind && ref) { const g = gpName(ref); return { kind: 'service', name, origin: g, said: `service ${name} from the golden path ${g}` }; }
  return { kind: c.kind, name, origin: '', said: `${c.kind}${name ? ' ' + name : ''}` };
}
const fileOf = (c: BlockChangeBody, i: number) => `${String(i + 1).padStart(2, '0')}-${objectOf(c).kind}-${c.name ?? 'block'}.yaml`;
// a change's CLI and agent call, each under a line that names what it makes in service terms (R5-02): the call itself is the
// one the kernel takes, so it runs as written
// R14-14 (RC96): the kernel's kind golden-path names how the service starts, so the line says it creates a service, never a golden path
const makesLine = (c: BlockChangeBody, i: number) => (objectOf(c).origin ? `# plan ${i + 1}: kind ${c.kind} creates a new ${objectOf(c).said}, not a golden path\n` : '');
export function codeOf(name: string, cs: readonly BlockChangeBody[], made: readonly { name: string; kind: string; text: string }[] = []): { title: string; ref: string; cmd: string; mcp: string; files: { name: string; kind: string; text: string }[] } {
  // audit r3 W18: what a golden path generates comes first, and its change is named as the service it creates
  const files = [...made, ...cs.map((c, i) => ({ name: fileOf(c, i), kind: objectOf(c).origin ? `creates ${objectOf(c).said}` : `${c.kind} change`, text: toYaml(c) }))];
  const plans = cs.map((c, i) => `${makesLine(c, i)}pacto block plan ${c.kind}/${c.name}${c.start ? ` --start '${JSON.stringify(c.start)}'` : ''}${c.edit ? ` --set '${JSON.stringify(c.edit)}'` : ''} -o json > plan-${i + 1}.json`);
  const cmd = cs.length ? [...plans, `pacto block publish ${cs.map((_, i) => `--plan plan-${i + 1}.json`).join(' ')} --change-set <id>`].join('\n') : 'pacto block plan <kind>/<name>';
  // cold test 8 C22: the agent call is the same object as the YAML, laid out to read, never one line cut off
  const mcp = cs.length ? `${cs.map((c, i) => `${makesLine(c, i)}pacto_block_plan ${JSON.stringify(c, null, 2)}`).join('\n')}\npacto_block_publish {"intent_digests": [...], "change_set": "<id>"}` : 'pacto_block_plan';
  return { title: `Build ${name}`, ref: '', cmd, mcp, files: files.length ? files : [{ name: 'changes.yaml', kind: 'draft', text: '# No changes yet: every change you make to the service appears here as its block change.' }] };
}

// R4-06 (RC08): once Pacto planned the draft, Code shows what the plan generates, file for file: the same declarations Review
// shows (ChangeFlow joins each plan's declarations), so Code and Review never show two contracts for one draft. Before a
// plan, Code shows the draft as the builder holds it and says Pacto plans the exact files at Review.
// R5-02: every file the plan generates is listed (the interface documents the contract refers to included), never the
// contract alone with a ref to a file shown nowhere
export type PlannedFiles = { c: BlockChangeBody; plan: { declarations?: string; files?: Record<string, string> | null } | null };
export function plannedCode(name: string, ps: readonly PlannedFiles[]): ReturnType<typeof codeOf> | null {
  const done = ps.filter((p) => p.plan?.declarations);
  if (!done.length) return null;
  const base = codeOf(name, done.map((p) => p.c));
  const files = done.flatMap((p, i) => {
    const o = objectOf(p.c), what = `what Pacto generates for ${o.said}`;
    const extra = Object.entries(p.plan!.files ?? {}).filter(([, t]) => t !== p.plan!.declarations).sort(([a], [b]) => a.localeCompare(b));
    return [{ name: fileOf(p.c, i), kind: what, text: p.plan!.declarations! }, ...extra.map(([f, t]) => ({ name: `${o.name || o.kind}/${f}`, kind: `a file the plan generates for ${o.said}`, text: t }))];
  });
  return { ...base, files };
}

// RC08 (unified audit round 2 V14), the one golden-path expansion: a new service started from a golden path is drawn
// with what the template brings (its interfaces and configurations, expanded into the draft once by the start), and the
// Code view lists the same as the contract the start generates, so the drawing, Code, Review and publish name one set
// Audit r3 W18: the expansion is the golden path's own contract (doc, read once by the start) with the new service's name,
// owner and origin, so its interfaces and policies are the template's, never an empty list the drawing could not route.
export function templateFiles(c: Canvas): { name: string; kind: string; text: string }[] {
  return c.nodes.filter((n) => isNew(n) && n.start?.k === 'golden-path').map((n) => {
    const st = n.start as { gp: string; ref: string; doc?: Record<string, unknown> }, d = st.doc ?? {}, cfgs = c.nodes.filter((x) => x.tmpl && !x.policy && ownerOf(c, x.id) === n.id);
    const was = (d.service ?? {}) as Record<string, unknown>;
    const { template: _t, version: _v, name: _n, owner: _o, ...keep } = was;
    const ifs = Array.isArray(d.interfaces) && d.interfaces.length ? d.interfaces : (n.ports ?? []).map((p) => ({ name: p.name, port: p.port, protocol: p.protocol }));
    const { pactoVersion: _p, service: _s, interfaces: _i, configurations: _c, ...rest } = d;
    return { name: `${n.name}/pacto.yaml`, kind: `the contract the golden path ${st.gp} generates`, text: toYaml({ service: { name: n.name, ...(n.owner ? { owner: { team: n.owner } } : was.owner ? { owner: was.owner } : {}), ...keep, origin: st.ref || st.gp }, interfaces: ifs,
      configurations: cfgs.map((x) => ({ name: x.name, offering: x.offering ?? '', ...(x.values && Object.keys(x.values).length ? { values: x.values } : {}) })), ...rest }) };
  });
}

// R5-29 (RC09): the environments a found workload runs in, by the clusters Pacto saw it in: each environment whose Stages
// run in one of them (a rung's places are <cluster>/<namespace>). The declare flow opens on the first, never on the
// environment most services take.
export const placedIn = (clusters: readonly string[] = [], rungs: readonly { name: string; places?: string[] }[] = []): string[] =>
  rungs.filter((r) => (r.places ?? []).some((p) => clusters.includes(p.split('/')[0]))).map((r) => r.name);

// R5-02 (RC08): what a golden-path start draws from the golden path's contract, read once by the start: each policy it
// brings as a policy block beside the service (the configurations come from its published revision, boxesOf). Adds the
// blocks to c and returns them; a contract with no policies adds none.
export function gpPolicies(c: Canvas, sid: string, gp: string, doc: Record<string, unknown> | undefined): CNode[] {
  const ps = Array.isArray(doc?.policies) ? (doc!.policies as { name?: string; ref?: string }[]) : [];
  return ps.filter((p) => p?.name || p?.ref).flatMap((p) => {
    const name = p.name || gpName(p.ref!), id = `tmpl:${sid}:policy:${name}`;
    if (c.nodes.some((x) => x.id === id)) return [];
    const n: CNode = { id, kind: 'offering', name, pub: true, tmpl: gp, policy: p.ref || name };
    c.nodes.push(n); c.edges.push({ id: `tmplc:${sid}:policy:${name}`, kind: 'claim', from: sid, to: id, pub: true });
    return [n];
  });
}

// The selected block's own code (cold test 3 C12): its definition as the builder holds it, then the change its service
// makes, in the shared Code view; a service's names its owner (team: the one the builder reads when the node carries
// none), the blocks it uses and the services it calls, beside its interfaces (r5 M8)
const listed = (k: string, l: unknown[]) => (l.length ? { [k]: l } : {});
export function blockCodeOf(c: Canvas, n: CNode, cs: readonly BlockChangeBody[], team = ''): ReturnType<typeof codeOf> {
  const own = n.kind === 'offering' ? node(c, ownerOf(c, n.id) ?? '') : n, on = c.edges.find((e) => e.kind === 'attach' && e.from === n.id);
  const def = n.kind === 'offering'
    ? { name: n.name, offering: n.offering, ...(own ? { usedBy: own.name } : {}), ...(on ? { attachedTo: on.to === 'env' ? c.env : node(c, on.to)?.name } : {}), values: n.values ?? {} }
    : { name: n.name, ...(n.owner || team ? { owner: n.owner || team } : {}), ...listed('uses', c.nodes.filter((x) => x.kind === 'offering' && ownerOf(c, x.id) === n.id).map((x) => ({ name: x.name, offering: x.offering ?? '' }))),
      ...listed('calls', c.edges.filter((e) => e.kind === 'dep' && e.from === n.id).map((e) => node(c, e.to)?.name ?? '').filter(Boolean)), interfaces: n.ports ?? [] };
  const mine = cs.filter((x) => x.name === own?.name), k = codeOf(own?.name ?? n.name, mine);
  // cold test 8 C22: a published block the draft changes reads Draft, never "published block" over unpublished values
  return { ...k, title: n.name, ref: '', files: [{ name: `${n.name}.yaml`, kind: !n.pub ? 'draft block' : n.changed || mine.length ? 'draft: differs from the published block' : 'published block', text: toYaml(def) }, ...(mine.length ? k.files : [])] };
}

// ── geometry: free positions and edges routed around boxes ──
export type Pt = { x: number; y: number };
export type Rect = { x: number; y: number; w: number; h: number };
// where a person put each box, per person and environment: view state, never part of what publishes
// in whole cells of the isometric ground (the 2D canvas kept pixels under pacto-canvas-pos, which this key never reads)
const posKey = (who: string, env: string) => `pacto-canvas-iso:${who}:${env}`;
export function loadPos(who: string, env: string): Record<string, Pt> {
  try { const v = JSON.parse(localStorage.getItem(posKey(who, env)) || '{}'); return v && typeof v === 'object' && !Array.isArray(v) ? v : {}; } catch { return {}; }
}
export function savePos(who: string, env: string, p: Record<string, Pt>) {
  try { if (Object.keys(p).length) localStorage.setItem(posKey(who, env), JSON.stringify(p)); else localStorage.removeItem(posKey(who, env)); } catch { /* storage off: the positions live in the page */ }
}

// does the axis-aligned segment a-b cross rect r (inflated by m)
export function segHits(a: Pt, b: Pt, r: Rect, m = 6): boolean {
  const x0 = r.x - m, x1 = r.x + r.w + m, y0 = r.y - m, y1 = r.y + r.h + m;
  if (a.y === b.y) return a.y > y0 && a.y < y1 && Math.max(a.x, b.x) > x0 && Math.min(a.x, b.x) < x1;
  return a.x > x0 && a.x < x1 && Math.max(a.y, b.y) > y0 && Math.min(a.y, b.y) < y1;
}
const hitsAny = (ps: Pt[], obs: readonly Rect[]) => ps.some((p, i) => i > 0 && obs.some((r) => segHits(ps[i - 1], p, r)));
const len = (ps: Pt[]) => ps.reduce((n, p, i) => (i ? n + Math.abs(p.x - ps[i - 1].x) + Math.abs(p.y - ps[i - 1].y) : 0), 0);

// An orthogonal route from box a to box b that crosses no other box: it leaves a and enters b by their facing sides,
// trying a bend in the middle, then bends through the gaps beside every obstacle, and keeps the shortest that is clear
// (the straightest one when none is).
// ponytail: a few candidate bends, not a full visibility graph; a room so packed none is clear draws the shortest
// soft: what it keeps off when it can (cold test 3 M14): name plates, and the connections drawn before it, which it would
// cross; the clear way with the fewest of them wins, the shorter on a tie
export type Soft = { rects?: readonly Rect[]; paths?: readonly Pt[][] };
// does segment a-b cross segment c-d at a right angle (both axis-aligned)
const crosses = (a: Pt, b: Pt, c: Pt, d: Pt) => {
  const hv = a.y === b.y && c.x === d.x ? [[a, b], [c, d]] : a.x === b.x && c.y === d.y ? [[c, d], [a, b]] : null;
  if (!hv) return false;
  const [h, v] = hv;
  return v[0].x > Math.min(h[0].x, h[1].x) && v[0].x < Math.max(h[0].x, h[1].x) && h[0].y > Math.min(v[0].y, v[1].y) && h[0].y < Math.max(v[0].y, v[1].y);
};
// a route's cost: how many soft rectangles it cuts and how many drawn paths it crosses (a layout weight, never a figure)
const penalty = (ps: Pt[], soft: Soft) => ps.reduce((n, p, i) => i ? n + (soft.rects ?? []).reduce((k, r) => k + (segHits(ps[i - 1], p, r, 0) ? 1 : 0), 0) + (soft.paths ?? []).reduce((m, q) => m + q.reduce((k, x, j) => k + (j > 0 && crosses(ps[i - 1], p, q[j - 1], x) ? 1 : 0), 0), 0) : 0, 0);
export function routeEdge(a: Rect, b: Rect, obstacles: readonly Rect[], soft: Soft = {}): Pt[] {
  const same = (r: Rect, q: Rect) => r.x === q.x && r.y === q.y && r.w === q.w && r.h === q.h;
  const obs = obstacles.filter((r) => !sameJson(r, a) && !sameJson(r, b));
  const ac = { x: a.x + a.w / 2, y: a.y + a.h / 2 }, bc = { x: b.x + b.w / 2, y: b.y + b.h / 2 };
  const horiz = Math.abs(bc.x - ac.x) >= Math.abs(bc.y - ac.y) && (b.x > a.x + a.w || a.x > b.x + b.w);
  const cands: Pt[][] = [];
  if (horiz) {
    const s = { x: bc.x > ac.x ? a.x + a.w : a.x, y: ac.y }, e = { x: bc.x > ac.x ? b.x : b.x + b.w, y: bc.y };
    const xs = [(s.x + e.x) / 2, ...obs.flatMap((r) => [r.x - 14, r.x + r.w + 14])].filter((x) => Math.min(s.x, e.x) <= x && x <= Math.max(s.x, e.x));
    for (const x of xs) cands.push([s, { x, y: s.y }, { x, y: e.y }, e]);
    for (const y of [Math.min(a.y, b.y) - 18, Math.max(a.y + a.h, b.y + b.h) + 18, ...obs.flatMap((r) => [r.y - 14, r.y + r.h + 14])]) cands.push([s, { x: s.x + Math.sign(e.x - s.x) * 14, y: s.y }, { x: s.x + Math.sign(e.x - s.x) * 14, y }, { x: e.x - Math.sign(e.x - s.x) * 14, y }, { x: e.x - Math.sign(e.x - s.x) * 14, y: e.y }, e]);
  } else {
    const s = { x: ac.x, y: bc.y > ac.y ? a.y + a.h : a.y }, e = { x: bc.x, y: bc.y > ac.y ? b.y : b.y + b.h };
    const ys = [(s.y + e.y) / 2, ...obs.flatMap((r) => [r.y - 14, r.y + r.h + 14])].filter((y) => Math.min(s.y, e.y) <= y && y <= Math.max(s.y, e.y));
    for (const y of ys) cands.push([s, { x: s.x, y }, { x: e.x, y }, e]);
    for (const x of [Math.min(a.x, b.x) - 18, Math.max(a.x + a.w, b.x + b.w) + 18, ...obs.flatMap((r) => [r.x - 14, r.x + r.w + 14])]) cands.push([s, { x: s.x, y: s.y + Math.sign(e.y - s.y || 1) * 14 }, { x, y: s.y + Math.sign(e.y - s.y || 1) * 14 }, { x, y: e.y - Math.sign(e.y - s.y || 1) * 14 }, { x: e.x, y: e.y - Math.sign(e.y - s.y || 1) * 14 }, e]);
  }
  const score = new Map(cands.map((p) => [p, penalty(p, soft)]));
  const clear = cands.filter((p) => !hitsAny(p, obs)).sort((p, q) => score.get(p)! - score.get(q)! || len(p) - len(q));
  return clear[0] ?? cands[0];
}
// ── the isometric room: models on whole cells of a ground, spaced so a route runs between them ──
// the model a node draws as: a service, a gateway service, an external system, or the offering's family
const offModel = (o: Off | undefined, name = '') => kindOfOffering(`${o?.fam ?? ''} ${o?.cat ?? ''} ${name}`);
export function modelOf(n: CNode, offs: readonly Off[]): string {
  if (n.policy) return 'policy';
  if (n.kind === 'service') return n.start?.k === 'external' ? 'external' : 'service';
  return offModel(offs.find((x) => x.n === n.offering), n.offering);
}
// Tidy up, around the one service the builder edits, each side of it a block on a platform of its own (as the service
// view stands its neighbours on platforms), in the four directions of the isometric view: what calls it above, the
// services and external systems it calls to its right, what it uses below with what attaches to each beside it, and
// anything not connected yet to its left, the nearest a CELL from it. A block is a near-square grid STEP cells apart on
// each ground axis (156 px on screen to the next model beside it, as far as a row spaced them), so a name plate with its
// kind line clears the models next to it and above it (cold test 2 C1, C6), and a large neighbourhood stays a compact
// block instead of one long row in a wide empty drawing (stress.spec.ts at x1000: 7% inked).
export const CELL = 4;
export const NOT_CONNECTED = 'Not connected yet';
// every surface a box of the builder stands on, by side: what calls the service, what it calls, what it uses, the rest
export const SURFACES = ['What calls it', 'What it calls', 'What it uses', NOT_CONNECTED];
const STEP = 6;
const at2 = (r: number, t: number): Pt => ({ x: r + t, y: r - t });
type Side = { label: string; ids: string[]; sx: number; sy: number };
// cold test 5 C3: the way traffic flows on a connection, source first: a caller to what it calls or uses, and a gateway
// into what it routes (a route, and a route block's line to the shared gateway it names, are drawn service to gateway)
export const flowOf = (e: CEdge): [string, string] => (e.kind === 'route' ? [e.to, e.from] : [e.from, e.to]);
function scopeSides(c: Canvas, sid: string): Side[] {
  const placed = new Set([sid]);
  const side = (label: string, ids: string[], sx: number, sy: number): Side => { const own = [...new Set(ids)].filter((id) => !placed.has(id)); own.forEach((id) => placed.add(id)); return { label, ids: own, sx, sy }; };
  // an attachable it uses (a backup, a certificate) stands with what it attaches to, not on its own
  const uses = c.edges.filter((e) => e.from === sid && e.kind === 'claim' && !c.edges.some((x) => x.kind === 'attach' && x.from === e.to)).map((e) => e.to);
  // one rule for every block, by the way traffic flows: what sends traffic into the service or into a block it uses stands
  // on the entry side (a shared gateway with the callers), what the service sends traffic to on the exit sides
  const flows = [...c.edges.filter((e) => e.kind !== 'attach'), ...viaEdges(c)].map(flowOf), mine = new Set([sid, ...uses]);
  const callers = flows.filter(([s, d]) => mine.has(d) && !mine.has(s)).map(([s]) => s);
  const calls = c.edges.filter((e) => e.from === sid && e.kind === 'dep').map((e) => e.to);
  const sides = [side(SURFACES[0], callers, -1, -1), side(SURFACES[1], calls, 1, -1), side(SURFACES[2], uses, 1, 1)];
  // what attaches to something already placed stands right after it on its side (first among what it uses, when it goes
  // on the service itself)
  const own = (id: string) => (id === sid ? sides[2] : sides.find((x) => x.ids.includes(id)));
  for (let pass = 0; pass < 3; pass++) for (const e of c.edges.filter((x) => x.kind === 'attach')) {
    const anchor = own(e.to) ? e.to : e.from, s = own(anchor), free = anchor === e.to ? e.from : e.to;
    if (!s || placed.has(free) || !node(c, free)) continue;
    s.ids.splice(s.ids.indexOf(anchor) + 1, 0, free); placed.add(free);
  }
  sides.push(side(NOT_CONNECTED, c.nodes.map((n) => n.id), -1, 1));
  return sides.filter((s) => s.ids.length);
}
export function scopeLayout(c: Canvas, sid: string): Record<string, Pt> {
  const at: Record<string, Pt> = {};
  if (!node(c, sid)) { c.nodes.forEach((n, i) => (at[n.id] = at2(Math.floor(i / 4) * CELL, ((i % 4) - 1.5) * 2))); return at; }
  at[sid] = { x: 0, y: 0 };
  for (const { ids, sx, sy } of scopeSides(c, sid)) {
    // square shells, so the block a side gets next never moves one already there (cold test 3 C11): the i-th stands on
    // shell s = floor(sqrt(i)), down its outer column then back along its outer row
    ids.forEach((id, i) => { const s = Math.floor(Math.sqrt(i)), j = i - s * s, [col, row] = j <= s ? [s, j] : [2 * s - j, s]; at[id] = { x: sx * (CELL + STEP * col), y: sy * (CELL + STEP * row) }; });
  }
  return at;
}
// The surfaces each side stands on, each named for what is on it, and the one containment rule for every surface: a surface
// spans where its boxes stand now (at, a box a pointer holds included), at least as wide as its name, widened away from
// the service. It grows and shrinks with its boxes, live during a drag and after the drop, so a box is never drawn off
// its surface, and it is never removed while it holds a box (maintainer blockers, 2026-12-17 and 2026-12-20).
const PAD = 1.3;
type Box = { x: number; y: number; w: number; d: number };
function rectOf({ label, ids, sx }: Side, at: Record<string, Pt>): IPlat | null {
  const ps = ids.filter((id) => at[id]).map((id) => at[id]);
  if (!ps.length) return null;
  const x0 = Math.min(...ps.map((p) => p.x)) - PAD, y0 = Math.min(...ps.map((p) => p.y)) - PAD;
  const w = Math.max(...ps.map((p) => p.x)) + PAD - x0, d = Math.max(...ps.map((p) => p.y)) + PAD - y0, need = Math.max(w, nameUnits(label));
  return { x: sx < 0 ? x0 - (need - w) : x0, y: y0, w: need, d, label };
}
export function scopePlats(c: Canvas, sid: string, at: Record<string, Pt>): IPlat[] {
  return node(c, sid) ? scopeSides(c, sid).flatMap((s) => rectOf(s, at) ?? []) : [];
}
const holds = (r: Box, p: Pt) => p.x >= r.x && p.x <= r.x + r.w && p.y >= r.y && p.y <= r.y + r.d;
const cross = (a: Box, b: Box) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.d && b.y < a.y + a.d;
// the surface a box stands on (its side's name), '' for the service itself
export const surfaceOf = (c: Canvas, sid: string, id: string) => (node(c, sid) ? scopeSides(c, sid).find((s) => s.ids.includes(id))?.label ?? '' : '');
// the other surface a box held at p is over, drawn without it: dropping it there moves it to that surface ('' for none)
export function surfaceAt(c: Canvas, sid: string, at: Record<string, Pt>, id: string, p: Pt): string {
  if (!node(c, sid)) return '';
  const rest = { ...at }; delete rest[id];
  return scopeSides(c, sid).find((s) => !s.ids.includes(id) && rectOf(s, rest) && holds(rectOf(s, rest)!, p))?.label ?? '';
}
// where a box dropped at p lands while it keeps its surface: the nearest free cell where its surface, grown or shrunk
// around it, still crosses no other surface and holds no box of another (a box on no surface lands off every surface)
export function placeIn(c: Canvas, sid: string, at: Record<string, Pt>, id: string, p: Pt): Pt {
  const sides = node(c, sid) ? scopeSides(c, sid) : [], own = sides.find((s) => s.ids.includes(id));
  const rest = sides.filter((s) => s !== own).flatMap((s) => rectOf(s, at) ?? []);
  const others = Object.entries(at).filter(([k]) => k !== id), strangers = others.filter(([k]) => !own?.ids.includes(k)).map(([, q]) => q);
  const fits = (q: Pt) => { const r = own ? rectOf(own, { ...at, [id]: q })! : { x: q.x - PAD, y: q.y - PAD, w: 2 * PAD, d: 2 * PAD }; return !rest.some((o) => cross(r, o)) && !(own && strangers.some((o) => holds(r, o))); };
  return freeCell(p, others.map(([, q]) => q), fits);
}
// Moving a box to another surface is the connection that puts it there: what calls the service calls it, what the service
// calls or uses is connected from it, and Not connected yet leaves every connection of the box. Applied to c (a draft
// change, so a person confirms it first on a copy); why: it cannot stand there, and c is then left half changed.
export function moveToSurface(c: Canvas, sid: string, id: string, to: string, pairs: readonly AttachPair[]): Refused | null {
  const n = node(c, id);
  if (!n || !node(c, sid) || id === sid) return { why: 'Pick a block other than the service.' };
  for (const e of c.edges.filter((x) => to === NOT_CONNECTED ? x.from === id || x.to === id : (x.from === id && x.to === sid) || (x.from === sid && x.to === id))) removeEdge(c, e.id);
  if (to !== NOT_CONNECTED) { const r = to === SURFACES[0] ? connect(c, id, sid, pairs) : connect(c, sid, id, pairs); if ('why' in r) return { why: r.why }; }
  return surfaceOf(c, sid, id) === to ? null : { why: `${n.name} cannot stand on ${to}: what it is decides its side.` };
}
// the nearest free cell to p: none of the other models within a cell of it, and fits it when asked
// (cold test 3 C11: within three cells a model and its plate touch the other, so a drop there moves on)
export function freeCell(p: Pt, others: readonly Pt[], fits: (q: Pt) => boolean = () => true): Pt {
  const busy = (q: Pt) => others.some((o) => Math.abs(o.x - q.x) < 3 && Math.abs(o.y - q.y) < 3);
  const r = { x: Math.round(p.x), y: Math.round(p.y) };
  for (let d = 0; d < 60; d++) for (let dx = -d; dx <= d; dx++) for (const dy of [-d + Math.abs(dx), d - Math.abs(dx)]) { const q = { x: r.x + dx, y: r.y + dy }; if (!busy(q) && fits(q)) return q; }
  return r;
}
// a route on the ground between two models, around every other model: routeEdge works in pixels, so the ground is scaled
// by 30 and back
// ponytail: the drawn height of a model hides the ground behind it (toward -x and -y), so its footprint reaches 1.3
// cells back and 0.7 in front; a route that keeps out of it never runs behind a model on screen
// The route ends at the base of the block it goes to (cold test 3 M5: 0.4 cell from its middle, where every model's foot
// stands), so an arrow never stops short of it on the ground. A model's name plate floats above it on screen, which is
// the ground behind it toward -x and -y (about 1.9 cells back, 1.5 either side): o.plates are the models whose plates a
// route keeps off when it can, o.paths the routes drawn before it, in cells.
const GS = 30, BACK = 1.3 * GS, FRONT = 0.7 * GS, FOOT = 0.4 * GS, PL = 1.9 * GS, PLH = 1.5 * GS;
export function groundRoute(a: Pt, b: Pt, others: readonly Pt[], o: { plates?: readonly Pt[]; paths?: readonly number[][][] } = {}): number[][] {
  const end = (p: Pt, r: number): Rect => ({ x: p.x * GS - r, y: p.y * GS - r, w: 2 * r, h: 2 * r });
  const ob = (p: Pt): Rect => ({ x: p.x * GS - BACK, y: p.y * GS - BACK, w: BACK + FRONT, h: BACK + FRONT });
  const plate = (p: Pt): Rect => ({ x: p.x * GS - PL - PLH, y: p.y * GS - PL - PLH, w: 2 * PLH, h: 2 * PLH });
  const soft = { rects: (o.plates ?? []).map(plate), paths: (o.paths ?? []).map((q) => q.map(([x, y]) => ({ x: x * GS, y: y * GS }))) };
  const r = routeEdge(end(a, FRONT), end(b, FRONT), others.map(ob), soft);
  // the last leg runs on to the block's foot
  const [p, q] = r.slice(-2), at = (v: number, c: number) => (v === c ? c : v < c ? c - FOOT : c + FOOT);
  if (p && q) r[r.length - 1] = p.x === q.x ? { x: q.x, y: at(q.y, b.y * GS) } : { x: at(q.x, b.x * GS), y: q.y };
  return r.map((p) => [p.x / GS, p.y / GS]);
}

// Extend: the minutes from now a preview's new end lies at, add minutes past its current end (never earlier than now
// plus add, for one already past its end): an end moved earlier would need a person to retire it
export function extendMinutes(expires: string | undefined, now: number, add: number): number {
  const left = expires ? Math.max(0, Math.ceil((+new Date(expires) - now) / 60000)) : 0;
  return left + add;
}

// ── cold test 2 (2026-12-14) ──
// M2: the variable name an app usually reads a key under: the configuration's name and the key, in capitals
// (postgresql's uri reads POSTGRESQL_URI), never a bare lower-case key; a key already in that form stays
export function envSuggest(cfg: string, key: string): string {
  const up = (s: string) => s.replace(/[^A-Za-z0-9]+/g, '_').replace(/^_|_$/g, '').toUpperCase();
  const p = up(cfg), k = up(key);
  return k.startsWith(p + '_') ? k : `${p}_${k}`;
}
// M3: what an offering gives when nothing is changed, in words: each default its schema sets, with its unit
// C7 (cold test 3): a backup's schedule comes first, in words; a choice reads with the label its schema gives it
// (x-pacto-labels, cold test 11 C16), never its code; a database's own retention is
// its write-ahead log, said once beside what a backup block adds (the agent help's "no second backup"). Every other
// default reads with the label and unit the settings form shows (SchemaForm), its value in words.
// cold test 10 C11: vals, the block's own values, speak over the defaults, so the words never contradict what is picked
export function youGet(o: Pick<Off, 'tune'>, vals: Readonly<Record<string, unknown>> = {}): string {
  const rank = (k: string) => (/(^|\.)schedule$/.test(k) ? 0 : /backupRetentionDays$/.test(k) ? 2 : 1);
  const bucket = typeof vals.backupBucket === 'string' ? vals.backupBucket : '';
  const set = Object.fromEntries(o.tune.flatMap((t) => (vals[t.k] == null || vals[t.k] === '' || typeof vals[t.k] === 'object' ? [] : [[t.k, String(vals[t.k])]])));
  return Object.entries({ ...defaultsOf(o), ...set }).filter(([, v]) => v !== '').sort(([a], [b]) => rank(a) - rank(b)).map(([k, v]) => {
    const leaf = k.split('.').pop() ?? k;
    if (leaf === 'schedule') return `a backup ${cronWords(v)}`;
    if (/Millis$/.test(leaf) && Number.isFinite(Number(v))) return `${Number(v) / 1000} CPU`; // a sentence says 0.5 CPU, the form's unit note reads 1000 = one CPU
    // cold test 11 B3: the write-ahead log is archived only into a backup bucket, the rule the recovery record reads
    // (delivery.ListContinuousLogs): without one the words never promise a moment it cannot return to
    if (leaf === 'backupRetentionDays') return bucket ? `its changes recorded in ${bucket} for ${v} days, so it can return to any moment up to ${v} days back (a backup block adds scheduled copies kept elsewhere)` : `${NO_PIT} (this does not stop you publishing)`; // R18-45 / R18-53: lane s's NO_PIT sentence, said as no blocker; cold test 13 C14, 14 C6: never "no backup" beside an attached backup
    const label = o.tune.find((t) => t.k === k)?.p?.labels?.[v];
    return `${inSentence(labelOf(k))} ${label ? inSentence(label) : valueWords(v)}${unitOf(k) ? ` ${unitOf(k)}` : ''}`;
  }).join(', ');
}
// C4: the host a certificate on target names: a route's own host, else the target under the service under the first
// allowed domain (a wildcard's base); '' when no allowed domain is known, so nothing is guessed
// cold test 13 C4, the one DNS sentence for a certificate's host, read where the host is suggested and where the connection
// shows it: Pacto creates no record, so TLS to it fails until someone adds one, and who does
export const dnsWords = (host: string, target: string) => `Pacto creates no DNS record for ${host}: until your platform team adds one that points it at ${target}, the app cannot reach ${target} by that name and TLS fails. Ask them before you deliver.`;
// cold test 15 B1: every suggestion passes the one host rule (data/prereq.ts hostError) before it is shown, so Pacto never
// offers a host its own check refuses. An issuer trusted only inside the platform gets the name the app already reaches the
// target by (the Service, POSTGRESQL_HOST), which needs no DNS record; any other issuer a host under an allowed domain.
export function hostSuggest(c: Canvas, target: CNode, scope: string, domains: readonly string[], issuer = ''): string {
  const own = Object.entries(target.values ?? {}).find(([k, v]) => /(^|\.)host$/.test(k) && v)?.[1];
  const d = domains[0]?.replace(/^\*\./, '');
  const outside = d ? (target.kind === 'service' ? `${target.name}.${d}` : `${target.name}.${scope}.${d}`) : '';
  // no domain known reads as a list not read, so a target's own host is still offered (the plan judges it)
  return [own, internalIssuer(issuer) ? target.name : '', outside].find((h) => !!h && !hostError(h, issuer, domains.length ? domains : undefined)) ?? '';
}
// C5: the connections the drawing draws: a claim on a block that goes on another (a certificate on the database) is
// drawn as that attachment only, so it never reads as something the service calls or uses
// C8: a block whose values name a shared gateway (values.gateway, the one property a service reference sits on) is drawn
// attached to that gateway when it is on the canvas: drawing only, the plan reads the value itself
export const viaEdges = (c: Canvas): CEdge[] => c.nodes.flatMap((n) => { const g = n.kind === 'offering' && n.values?.gateway, gw = g && c.nodes.find((x) => x.kind === 'service' && x.name === g); return gw ? [{ id: `via:${n.id}`, kind: 'route' as const, from: n.id, to: gw.id, pub: !!n.pub && !n.changed }] : []; });
export const drawnEdges = (c: Canvas): CEdge[] => [...c.edges.filter((e) => !(e.kind === 'claim' && c.edges.some((x) => x.kind === 'attach' && x.from === e.to))), ...viaEdges(c)];
// C6: the connections of the service and of what it uses, each in words, for the side panel's list
const CONN: Record<CEdge['kind'], string> = { route: 'is reached through', dep: 'calls', claim: 'uses', attach: 'is attached to' };
export function connectionsOf(c: Canvas, sid: string): { id: string; text: string }[] {
  const mine = new Set([sid, ...c.edges.filter((e) => e.from === sid && e.kind === 'claim').map((e) => e.to)]);
  return drawnEdges(c).filter((e) => mine.has(e.from) || mine.has(e.to)).map((e) => ({ id: e.id, text: `${node(c, e.from)?.name} ${CONN[e.kind]} ${e.to === 'env' ? c.env : node(c, e.to)?.name}` }));
}

// What a published service uses, drawn live in front of it from its newest published revision: each configuration that
// claims a known offering, each offering it depends on with no configuration of it, and what its configurations attach to
// each other. Keyed by configuration name (cold test 2, C6): a block drawn here that published a configuration becomes its
// box (box:<svc>:<cfg>), its edges with it, so a reopened draft never holds the published copy and the draft copy both.
type Seed = { name: string; offering: string; uses: readonly string[]; values?: Readonly<Record<string, string>> };
export function seedRevision(c: Canvas, svc: CNode, cfgs: readonly Seed[], deps: readonly { name: string; offering?: string }[], known: (offering: string) => boolean) {
  const owned = (f: (n: CNode) => boolean) => c.nodes.find((n) => n.kind === 'offering' && ownerOf(c, n.id) === svc.id && f(n));
  for (const cfg of cfgs) {
    // cold test 11 C13: a configuration that sends one of the service's interfaces through a shared gateway is the route
    // connection it was drawn as, one line to the gateway, never a block of its own beside it
    const g = String(cfg.values?.gateway ?? ''), port = String(cfg.values?.interface ?? '');
    if (g && port) { seedRoute(c, svc, cfg.name, g, port); continue; }
    const id = `box:${svc.name}:${cfg.name}`, n = c.nodes.find((x) => x.id === id) ?? owned((x) => x.name === cfg.name);
    if (n && n.id !== id) { for (const e of c.edges) { if (e.from === n.id) e.from = id; if (e.to === n.id) e.to = id; } n.id = id; }
    // a published box shows the values it was published with (cold test 4, C10): a route keeps its gateway and host, so
    // the drawing after a reload is the one before the publish; a box the draft changed keeps the draft's values
    if (n && (!n.values || (n.pub && !n.changed))) n.values = { ...(cfg.values ?? {}) };
    if (n || !known(cfg.offering)) continue;
    c.nodes.push({ id, kind: 'offering', name: cfg.name, offering: cfg.offering, pub: true, values: { ...(cfg.values ?? {}) } });
    c.edges.push({ id: `claim:${svc.name}:${cfg.name}`, kind: 'claim', from: svc.id, to: id, pub: true });
  }
  for (const d of deps) {
    // the claim has its own id (cold test 3 C12): one shared with its box made selecting the box open the connection
    const id = `use:${svc.name}:${d.name}`, eid = `usec:${svc.name}:${d.name}`, was = c.edges.find((x) => x.id === id);
    if (was) was.id = eid;
    if (c.nodes.some((x) => x.id === id) || cfgs.some((x) => x.offering === d.offering) || owned((x) => x.offering === d.offering)) continue;
    c.nodes.push({ id, kind: 'offering', name: d.name, offering: d.offering, pub: true, values: {} });
    c.edges.push({ id: eid, kind: 'claim', from: svc.id, to: id, pub: true });
  }
  for (const cfg of cfgs) for (const u of cfg.uses) {
    const a = `box:${svc.name}:${u}`, t = `box:${svc.name}:${cfg.name}`;
    // cold test 16 C6: an attachment is keyed by its unordered pair: a target naming its attachment and the attachment
    // naming its target are one connection, drawn once in the direction met first, never once each way
    if (!c.edges.some((x) => x.kind === 'attach' && ((x.from === a && x.to === t) || (x.from === t && x.to === a))) && c.nodes.some((x) => x.id === a) && c.nodes.some((x) => x.id === t)) c.edges.push({ id: `attach:${svc.name}:${u}:${cfg.name}`, kind: 'attach', from: a, to: t, pub: true });
  }
}

// the published route connection cfg names: svc's port through the gateway service g, drawn once (a box an older draft
// drew for it leaves, with its lines)
function seedRoute(c: Canvas, svc: CNode, cfg: string, g: string, port: string) {
  const box = `box:${svc.name}:${cfg}`;
  c.nodes = c.nodes.filter((x) => x.id !== box);
  c.edges = c.edges.filter((x) => x.from !== box && x.to !== box);
  let gw = c.nodes.find((x) => x.kind === 'service' && x.name === g);
  if (!gw) { gw = { id: `stage:${g}`, kind: 'service', name: g, start: { k: 'existing' }, pub: true, gateway: true }; c.nodes.push(gw); }
  const e = c.edges.find((x) => x.kind === 'route' && x.from === svc.id && x.to === gw.id && x.port === port);
  if (e) { if (e.pub) e.cfg = cfg; return; }
  c.edges.push({ id: `route:${svc.name}:${cfg}`, kind: 'route', from: svc.id, to: gw.id, port, pub: true, cfg });
}

// What a route through a gateway service reaches, said from the facts (cold test 2, C8): who owns the gateway, and that its
// owner does not accept the route (the kernel pins the gateway's published version and asks no second person; see
// pkg/block/gateway.go), and, when Pacto reads where both run, that they share no environment.
// whether a gateway and a service share no environment, once Pacto read where both run
export const apartOf = (gw: { envs: readonly string[] }, svc: { envs: readonly string[] }) => !!(gw.envs.length && svc.envs.length && !gw.envs.some((e) => svc.envs.includes(e)));
// What Pacto read of a gateway: its owner team, where its Stages run and its base domain in each (unread: undefined)
export type GwFacts = { owner: string; envs: readonly string[]; running?: readonly string[]; domains?: Readonly<Record<string, string>>; certs?: readonly string[] };
// The one rule of what an environment may set (cold test 11 B2): only a field its offering's schema marks tunable
// (x-pacto-tier, pkg/validation TierNotTunable, the check the fleet runs on every published revision); a field set
// once in the contract keeps one value in every environment. Read from catalog data, the same for every block kind.
export const tunable = (o: { tune: readonly { k: string; p?: { tier?: string } }[] } | undefined, k: string) => o?.tune.find((t) => t.k === k)?.p?.tier === 'tunable';
// The host rule: <service>.<env>.<base> where the host may differ per environment, so no two environments share one; a
// base domain that already names the environment (test.apps.example.io) is not named twice. A host set once in the
// contract is <service>.<base>, the same in every environment. '' with no base domain.
export { hostFor };
// r5 B4: the public address of a block named label in each environment the service runs in: the one set apart for it,
// else the host rule under the gateway's base domain there ('' when the gateway has none or it is unread). perEnv false
// (the host is set once in the contract): every environment lists the one address, the first one set or built.
export function addressesOf(label: string, gw: GwFacts | undefined, envs: readonly string[], own: Readonly<Record<string, string>> = {}, perEnv = true) {
  const lines = envs.map((env) => ({ env, host: own[env] || hostFor(label, env, gw?.domains?.[env] ?? '', perEnv) }));
  if (perEnv) return lines;
  const one = envs.map((e) => own[e]).find(Boolean) || lines.find((l) => l.host)?.host || '';
  return envs.map((env) => ({ env, host: one }));
}
// and the finding of a gateway with no base domain where the route would serve: there is no address to publish
export function domainCheck(route: string, gw: { name: string } & GwFacts, svc: { name: string; envs: readonly string[] }) {
  const miss = gw.domains ? svc.envs.filter((e) => (!gw.envs.length || gw.envs.includes(e)) && !gw.domains![e]) : [];
  if (!miss.length) return null;
  return { code: 'GatewayHasNoBaseDomain', block: true, text: `${gw.name} has no base domain in ${andList(miss)}: ask ${gw.owner ? teamWords(gw.owner) : 'the team that runs it'} to set one.`, fix: `${route} has no public address there until it has one, or route through a gateway that has one.`, href: `#/services/${encodeURIComponent(gw.name)}` };
}
// Where both sides run, checked the moment two services are connected (cold test 4, B2): the same rule the review blocks
// on, said at once; '' when they share an environment or Pacto has not read where one of them runs.
// The fix rides with it: ask the team that owns the other end to run it where the service runs.
export const connectWarn = (to: { name: string; envs: readonly string[]; owner?: string }, svc: { name: string; envs: readonly string[] }) =>
  apartOf(to, svc) ? `${to.name} runs only in ${andList([...to.envs])} and ${svc.name} in ${andList([...svc.envs])}: this connection reaches nothing until they share an environment. Ask ${to.owner ? teamWords(to.owner) : 'the team that runs it'} to run ${to.name} in ${andList([...svc.envs])}.` : '';
// The finding of a route through a gateway that runs nowhere its service runs (cold test 4, B2): the route would answer
// nowhere, so the review says it before the publish and whom to ask.
// ponytail: a warning, not a stop, while the demo's one shared gateway runs only where its own team does; set block: true
// once a person can ask for the gateway in more environments from the dashboard.
export function routeApartCheck(route: string, gw: { name: string; owner: string; envs: readonly string[] }, svc: { name: string; envs: readonly string[] }) {
  if (!apartOf(gw, svc)) return null;
  return { code: 'RouteServesNoEnvironment', block: true, text: `${route} goes through ${gw.name}, which runs only in ${andList([...gw.envs])}, while ${svc.name} runs in ${andList([...svc.envs])}: the route would answer nowhere.`, fix: `${gw.owner ? `Ask ${gw.owner}` : 'Ask the team that runs it'} to run ${gw.name} in ${andList([...svc.envs])}, or pick a gateway that runs there.`, href: `#/services/${encodeURIComponent(gw.name)}` };
}
// sign: false where Who publishes already says why the gateway's team does not sign (the builder's review), so the
// sign-off is said once (cold test 5)
// R18-56 (RC25): what a backup block is, from its own values: what it backs up, when and for how long, the line its
// details panel leads with (never the database's environment variables, which belong to the block it backs up)
export function backupLine(b: Pick<CNode, 'name' | 'values'>, target = ''): string {
  const s = b.values?.schedule ?? '', w = s ? cronWords(s) : '';
  return `${b.name}${target ? ` backs up ${target}` : ' backs up nothing yet'}${s ? `, ${w ? w.replace(/^E/, 'e').replace(/^O/, 'o') : `on the schedule ${s} (UTC)`}` : ''}${b.values?.retentionDays ? `, kept ${b.values.retentionDays} days` : ''}`;
}
// R18-63 (RC25): a shared gateway's Add-list entry says who runs it, why one team runs it for everyone and which hosts its
// certificate covers, from its fleet record (gwFacts), so a newcomer is not surprised that one team holds the company's gateway
export function sharedGwLine(name: string, gw: Partial<GwFacts> | undefined, svc: string): string {
  const who = gw?.owner ? `run by ${gw.owner} so every team's routes share one address and certificate` : 'every team\'s routes share';
  const certs = gw?.certs?.length ? ` (it covers ${andList([...gw.certs])})` : '';
  return `shared gateway, ${who}${certs}: routes ${svc || 'the service'} through it`;
}
export function gatewayNote(gw: { name: string; owner: string; envs: readonly string[] }, svc: { name: string; envs: readonly string[] }, sign = true): string {
  const who = !sign ? '' : gw.owner ? routeSign(gw) : `${gw.name} has no owner Pacto can read; nobody needs to sign the route`;
  const apart = apartOf(gw, svc) ? `${gw.name} runs only in ${andList([...gw.envs])} and ${svc.name} in ${andList([...svc.envs])}: the route serves no environment both run in` : '';
  return [who, apart].filter(Boolean).join('. ');
}

// Where a route answers, the gateway it goes through and whether that gateway's owner must accept it, from its values (host
// guessed when unset; gw and svc once Pacto read where each runs): the builder's review and the request page say it in
// these words (cold test 3, C8).
// r4 C11: what a published route serves, as the service page says it: the environments the service runs in that the
// gateway runs in too, its public address, and the ones it does not serve and why; Can't tell until Pacto read both
// route: what it routes, in words (its interface, never the generated configuration name); envs: where the version that
// has the route runs (cold test 10 C16); host: its address, one for every environment or each environment's own
// said: the route's open prerequisites in one combined status (data/prereq.ts routeSaid): the row never reads OK over them
export function routeStatus(route: string, gw: ({ name: string } & GwFacts) | undefined, envs: readonly string[], host: string | readonly { env: string; host: string }[], said = ''): { tone: string; word: string; what: string } {
  if (!gw || !envs.length || !gw.envs.length) return { tone: 'unknown', word: "Can't tell", what: `routes ${route} through it; Pacto has not read where both run` };
  const serves = envs.filter((e) => gw.envs.includes(e)), not = envs.filter((e) => !serves.includes(e));
  if (!serves.length) return { tone: 'err', word: 'Serves nothing', what: `routes ${route} through it, which runs only in ${andList([...gw.envs])}: it serves none of ${andList([...envs])}` };
  const hs = typeof host === 'string' ? (host ? serves.map((env) => ({ env, host })) : []) : host.filter((h) => h.host && serves.includes(h.env));
  const at = !hs.length ? '' : new Set(hs.map((h) => h.host)).size === 1 ? ` at https://${hs[0].host}/` : ` at ${andList(hs.map((h) => `https://${h.host}/ in ${h.env}`))}`;
  // cold test 17 B2 with r4 C11: an open finding is said in the one combined status, after where the route serves
  if (said) return { tone: 'warn', word: 'Not answering yet', what: `routes ${route} through it${at}: serves ${andList(serves)}; ${said}` };
  return { tone: not.length ? 'warn' : 'ok', word: not.length ? `Serves ${andList(serves)} only` : 'Route', what: `routes ${route} through it${at}: serves ${andList(serves)}${not.length ? `, not ${andList(not)}, where ${gw.name} does not run` : ''}` };
}
// a gateway's base domain in words, as its page says it: one when every environment shares it, else each environment's
export function domainWords(domains: Readonly<Record<string, string>>): string {
  const set = Object.entries(domains).filter(([, d]) => d), none = Object.keys(domains).filter((e) => !domains[e]);
  if (!set.length) return none.length ? 'no base domain' : '';
  const one = new Set(set.map(([, d]) => d)).size === 1 && !none.length;
  return `base domain ${one ? set[0][1] : andList(set.map(([e, d]) => `${d} in ${e}`))}${none.length ? `, none in ${andList(none)}` : ''}`;
}
// host: the one guessed, or each environment's public address (r5 B4), said once when they are the same
export function routeWords(name: string, v: Record<string, unknown>, gw?: { owner: string; envs: readonly string[] }, svc?: { name: string; envs: readonly string[] }, host: string | readonly { env: string; host: string }[] = '', sign = true): string {
  const g = String(v.gateway ?? ''), p = String(v.path ?? '/'), hs = typeof host === 'string' ? [] : host.filter((x) => x.host);
  const h = typeof host === 'string' ? String(v.host ?? '') || host : new Set(hs.map((x) => x.host)).size === 1 ? hs[0].host : '';
  const at = h ? `${name} answers at https://${h}${p}` : hs.length ? `${name} answers at ${andList(hs.map((x) => `https://${x.host}${p} in ${x.env}`))}` : `${name} answers at the host you set on it`;
  const note = g && gw && svc ? gatewayNote({ name: g, ...gw }, svc, sign) : '';
  return g ? `${at} through ${g}.${note ? ` ${note}.` : ''}` : `${at}.`;
}

// A certificate's issuer, said and picked from its name (cold test 3 C4): an internal issuer for a block the app reaches
// inside the cluster, a public one for a host people open, the only one when the installation allows one.
// ponytail: the installation's allowed list names issuers without a description, so the hint reads the name; give each
// allowed issuer a description in the installation list when a name says nothing.
const INTERNAL = /internal|private|cluster/i, PUBLIC = /public|letsencrypt|acme/i;
export const issuerHint = (name: string) => INTERNAL.test(name) ? 'trusted only inside the platform: for connections between blocks in the cluster, such as an app to its database'
  : PUBLIC.test(name) ? 'trusted by browsers and outside clients: for a host people open from the internet' : 'an issuer your platform team allows: ask it which one fits';
export const defaultIssuer = (issuers: readonly string[], inCluster: boolean) => (issuers.length === 1 ? issuers[0] : issuers.find((i) => (inCluster ? INTERNAL : PUBLIC).test(i)) ?? '');

// What the builder's details panel shows for the service it edits (cold test 3 lane J): pick with none, here while it is
// drawn, reading until its read answers, unknown for a name Pacto never had, and gone once a service it had disappears
// (removed from the drawing, or its read answers that Pacto no longer has it), so nothing waits on a read of what no
// longer exists. read: the service's own read (loadIso), missing when it answered "no contract".
export type ScopeState = 'pick' | 'here' | 'reading' | 'unknown' | 'gone';
export const scopeState = (scope: string, drawn: boolean, read: 'pending' | 'found' | 'missing', had: { drawn: boolean; found: boolean }): ScopeState =>
  !scope ? 'pick' : read === 'missing' && (had.found || (!drawn && had.drawn)) ? 'gone' : drawn ? 'here' : read === 'missing' ? 'unknown' : 'reading';
// cold test 14 B3: the blocks of the service the builder edits as the one prerequisite rule reads them (data/prereq.ts):
// each block it uses, with what it goes on by name, the same shape a published revision gives (blocksOfRevision)
// the configuration a route connection publishes as (http-route or grpc-route, by its interface's protocol)
export const routeCfg = (c: Canvas, e: CEdge) => e.cfg ?? `${node(c, e.from)?.ports?.find((p) => p.name === e.port)?.protocol === 'grpc' ? 'grpc-route' : 'http-route'}-${node(c, e.to)?.name ?? ''}-${e.port}`;
// cold test 17 B2: a route connection to a shared gateway is a block too, named as it publishes (the http-route or grpc-route
// configuration), so Review checks its gateway, certificate and DNS as the service page does once it is published.
// hosts: each environment's address of a block or route connection (absent: its host value everywhere)
export function prereqBlocks(c: Canvas, me?: string, hosts?: (x: CNode | CEdge) => Record<string, string> | undefined): PBlock[] {
  const mine = c.nodes.filter((n) => n.kind === 'offering' && (!me || ownerOf(c, n.id) === me || c.edges.some((e) => e.kind === 'attach' && e.from === n.id)));
  const hs = (x: CNode | CEdge) => { const h = hosts?.(x); return h && Object.values(h).some(Boolean) ? { hosts: h } : {}; };
  return [...mine.map((n) => {
    const e = c.edges.find((x) => x.kind === 'attach' && x.from === n.id), t = e && e.to !== 'env' ? node(c, e.to) : undefined;
    return { name: n.name, values: Object.fromEntries(Object.entries(n.values ?? {}).map(([k, v]) => [k, String(v ?? '')])), on: t?.kind === 'offering' ? t.name : '', ...(n.offering ? { offering: n.offering } : {}), ...hs(n) };
  }), ...c.edges.filter((e) => e.kind === 'route' && (!me || e.from === me)).flatMap((e) => {
    const s = node(c, e.from), g = node(c, e.to);
    if (!s || !g) return [];
    const route = s.ports?.find((p) => p.name === e.port)?.protocol === 'grpc' ? 'grpc-route' : 'http-route', h = hosts?.(e);
    return [{ name: routeCfg(c, e), values: { gateway: g.name, visibility: 'public', interface: e.port ?? '', host: Object.values(h ?? {}).find(Boolean) ?? '' }, on: '', offering: route, ...hs(e) }];
  })];
}
// cold test 14 C2: the Attach question the draft keeps asking: the first unattached block (ids, in draft order) not set
// aside, with the targets it may go on; null when none is left or none has a target on the drawing
export function standingPick(ids: Iterable<string>, skip: ReadonlySet<string>, targets: (id: string) => string[]): { from: string; ids: string[] } | null {
  for (const id of ids) { if (skip.has(id)) continue; const ts = targets(id); if (ts.length) return { from: id, ids: ts }; }
  return null;
}

// audit r3 W13: what Plan the upgrade asks of the service the builder opens on, in one sentence every door says the same
export const upgradeSaid = (svc: string, pkg: string, ver?: string, cve?: string | null) =>
  `Plan the upgrade of ${pkg}: bump ${pkg}${ver ? ` to ${ver}` : ''} in ${svc} and rebuild${cve ? `, which fixes ${cve}` : ''}; the next version you publish here carries it through the same gates.`;

// R7-13: the package bump as the bar's target: where it is made and what publishes it, while nothing on the drawing changes
export const upgradeTarget = (svc: string, pkg: string, ver?: string, cve?: string | null) =>
  `Target: bump ${pkg}${ver ? ` to ${ver}` : ''} in ${possessive(svc)} code${cve ? ` to fix ${cve}` : ''}. Nothing on this drawing changes for it: the next version of ${svc} your CI publishes carries it through the same gates.`;
// RC09 (audit r3 W17, B2), the one declare expansion: a declare start (data/api/build.ts declareSeed, read once) becomes the
// service draft every surface reads, the drawing, Code, the agent line, Review and publish: the workload it adopts with
// the environments it was seen running in, the owner a source proposes, each service it was seen calling as a call, and
// each dependency the catalog offers (a data store) as an offering it uses, never as a service it calls.
// isOffering: whether the catalog offers a name; team: the owner when no source proposes one
export function expandDeclare(c: Canvas, s: { name: string; workload: string; owner: string; deps: readonly string[]; observed: readonly string[] }, isOffering: (n: string) => boolean, team = ''): CNode {
  addNode(c, { kind: 'service', name: uniqName(c, s.name), start: { k: 'workload', workload: s.workload, observed: [...s.observed] }, owner: s.owner || team || undefined, ports: [] });
  // read back through the canvas: on a reactive canvas the node pushed is wrapped, and a write to the original is lost
  const me = c.nodes[c.nodes.length - 1];
  for (const d of s.deps) {
    if (isOffering(d)) {
      const id = `use:${me.name}:${d}`;
      if (!c.nodes.some((x) => x.id === id)) { c.nodes.push({ id, kind: 'offering', name: d, offering: d, pub: true, values: {} }); c.edges.push({ id: `usec:${me.name}:${d}`, kind: 'claim', from: me.id, to: id, pub: true }); }
      continue;
    }
    const sid = `stage:${d}`;
    if (!c.nodes.some((x) => x.id === sid)) c.nodes.push({ id: sid, kind: 'service', name: d, start: { k: 'existing' }, pub: true });
    if (!c.edges.some((e) => e.kind === 'dep' && e.from === me.id && e.to === sid)) c.edges.push({ id: id('e'), kind: 'dep', from: me.id, to: sid });
  }
  return me;
}

// ── R14-17 (RC67): the one editor rule for a route that goes through a shared gateway ──
// The shared gateway serves the route's certificate, DNS name and login, so the route's form never asks for them and
// nothing offers to attach them to it; its host is set per environment under Public address. GW_COVERS names each covered
// field with the attachable that would fill it; gwCovered is read by the form (coveredSchema), the panel's sentence, the
// block's Add actions and the Add list's attach targets alike, so no surface offers what another says is covered.
export const GW_COVERS = [
  { field: 'tls', attach: 'certificate', said: 'certificate' },
  { field: 'dns', attach: 'dns-record', said: 'DNS name' },
  { field: 'auth', attach: 'oidc-auth', said: 'login' },
] as const;
export type GwCovered = { gw: string; fields: string[]; attach: string[]; host: boolean; why: string };
// (only a route's form has a gateway field: withGateways adds it to the route family alone)
export function gwCovered(n: Pick<CNode, 'kind' | 'values'> | undefined): GwCovered | null {
  const gw = n?.kind === 'offering' ? String(n.values?.gateway ?? '') : '';
  if (!gw) return null;
  return { gw, fields: GW_COVERS.map((x) => x.field), attach: GW_COVERS.map((x) => x.attach), host: true,
    why: `${gw} is a shared gateway: it serves this route's ${andList(GW_COVERS.map((x) => x.said))}, so they are not asked here and nothing attaches them to this route. Its host is set for each environment under Public address below.` };
}
// coveredSchema: a route's form without what its shared gateway covers (and its host, set under Public address)
export function coveredSchema<S extends { properties?: Record<string, unknown>; required?: string[] }>(sc: S, cov: GwCovered | null): S {
  if (!cov || !sc.properties) return sc;
  const drop = new Set([...cov.fields, ...(cov.host ? ['host'] : [])]);
  return { ...sc, properties: Object.fromEntries(Object.entries(sc.properties).filter(([k]) => !drop.has(k))), required: (sc.required ?? []).filter((k) => !drop.has(k)) };
}
// R14-17 (RC67): the variables a certificate on a block gives the app, one source for the connection panel (ConnectionEnv)
// and the temporary environment's line, so one never says the app receives nothing while the other names POSTGRESQL_SSLROOTCERT
export const tlsVarsOn = (c: Canvas, target: string, offering: string, fam = '') => tlsOf(c, target).flatMap((t) => tlsVars(t, { offering, fam }));
