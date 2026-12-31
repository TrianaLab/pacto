// The one write path (unified audit round 3, M1: RC03 and RC51). Every operation that changes something goes through
// write(op, ...args), never api.<op> directly (write.test.ts fails a file that does). write():
//   (a) registers a pending entry on the object the operation changes, which its state, counts and Audit section read
//       (pendingOf) and which survives a reload (sessionless: localStorage, keyed by object);
//   (b) waits for read-back: the cache empties (core.forget) and the read every view uses (blockList, the service's page,
//       blockDrafts, the operation record) is polled until it reflects the change, or a bounded wait says not visible yet;
//   (c) returns the changed object, whether it shows yet and, for a change that waits, who must accept it;
//   (d) emits onWritten(op, obj, result), so a draft of that object clears (draftStore) and every count reads again.
// The registry below is the list of write operations; READ_ONLY names every POST of lib/api.ts that writes nothing. A
// POST in neither fails write.test.ts, so a new operation cannot skip the pipeline.
import { decisionKey } from './factRows.ts';
import { createSubscriber } from 'svelte/reactivity';
import { api, ApiError } from '../../lib/api.ts';
import { forget, ask } from './core.ts';
import { untilServed } from './blockFlow.svelte.ts';
import { session } from '../../lib/session.svelte.ts';
import { isViewOnly } from '../kit/acting.ts';
import { ownerOfKind } from './flows/perm.ts';
import { plain } from './plain.ts';
import { is } from './states.ts';
import * as I from './interaction.ts';
import type { PendingState } from './interaction.ts';

type Api = typeof api;
type Args<K extends keyof Api> = Api[K] extends (...a: infer A) => unknown ? A : never;
type Res<K extends keyof Api> = Api[K] extends (...a: never[]) => Promise<infer R> ? R : never;

// Obj: what a write changes. keys are every address its views read it under (service:orders, databox:orders/db,
// stage:prod/orders, draft:<id>), so a data box and its service both show a pending restore.
// opHeld, opConcluded: an operation's phase as the server answers it (held for a person, concluded): read here once
export const opHeld = (s: { phase?: string }) => is('operation.phase', s.phase, 'held');
export const opConcluded = (s: { phase?: string }) => is('operation.phase', s.phase, 'concluded');
// waits, sending: a pending write's state (waiting for the owners, still being sent): this browser's own interaction state
export { waits, sending } from './interaction.ts';
export type Obj = { kind: string; name: string; keys: string[] };
// Pending: a write not yet visible where every view reads, or a change that waits for someone else (who) to accept it.
export type Pending = { id: string; op: string; kind: string; name: string; keys: string[]; at: number; state: PendingState; who: string; draft?: string; ref?: string; sig?: string; oper?: string; verb?: string; body?: unknown };
export type Outcome<R> = { result: R; obj: Obj; visible: boolean; pending: Pending | null };

// Spec: how one operation names its object, reads itself back and what stays pending. readBack answers true once the
// read every view uses shows the change; pending answers what waits after it (a draft for team X), null when nothing does.
type Spec<K extends keyof Api> = {
  obj: (a: Args<K>, r?: Res<K>) => Obj;
  readBack: (a: Args<K>, r: Res<K>, known: Obj | null) => Promise<boolean>;
  // running: an operation that runs with no person to wait for (R6-11): it stays on its object until its record concludes
  pending: (a: Args<K>, r: Res<K>) => { who: string; draft?: string; ref?: string; oper?: string; running?: boolean } | null;
  // prep: what only a read before the write knows (the block a draft changes, which its id does not say)
  prep?: (a: Args<K>) => Promise<Obj | null>;
  // verb (R8-15, RC51): what the operation does, in a word every pending row says (Restore, Backup), never the object alone
  verb?: (a: Args<K>) => string;
};

// the team a change of kind waits for: the one kind rule (lib/session ownerOfKind)
const ownerOf = (kind: string, owner?: string) => ownerOfKind(kind, owner);
const o = (kind: string, name: string, ...more: string[]): Obj => ({ kind, name, keys: [`${kind}:${name}`, ...more] });
const refObj = (ref = ''): Obj => { const m = ref.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '').match(/([^/:]+)(?::[^/:]+)?$/); return o('block', m?.[1] ?? ref); };
const svc = (key = '') => key.replace(/^service:/, '');
const gone = (c: { action?: string }) => c.action === 'delete' || c.action === 'retire';
const blockObj = (b: { kind: string; name?: string; edit?: unknown }) => o(b.kind, b.name ?? b.kind);
// the store answered: a read that does not fail after the cache emptied (an operation that names no single revision)
const reads = (f: () => Promise<unknown>) => Promise.resolve().then(f).then(() => true, () => false);
const draftOf = async (id: string) => ((await Promise.resolve().then(() => api.blockDrafts({})).catch(() => null))?.drafts ?? []).find((d) => d.id === id);
const draftObj = async (id: string): Promise<Obj | null> => { const d = await draftOf(id); return d ? o(d.kind, d.name ?? d.kind, `draft:${id}`) : null; };
const draftListed = async (id: string) => ((await Promise.resolve().then(() => api.blockDrafts({})).catch(() => null))?.drafts ?? []).some((d) => d.id === id);
const opRead = (ns: string, name: string) => Promise.resolve().then(() => api.deliveryOperation(ns, name)).catch(() => null);
// opUntil: the operation reads back once its status says so: a controller records an approval or a cancel on the
// operation's status after the write answers, so one read right after it said NotConfirmed on a live cluster (B7)
export async function opUntil(ns: string, name: string, done: (s: OpStatus | undefined) => boolean, wait = 500): Promise<boolean> {
  for (let i = 0; i < 16; i++) {
    if (done(opStatus(await opRead(ns, name))?.status)) return true;
    await new Promise((ok) => setTimeout(ok, wait));
  }
  return false;
}
type OpStatus = { phase?: string; approvals?: unknown[] | null; plan?: { floor?: { owners?: string[] | null } | null } | null };
const opStatus = (r: unknown) => ((r as { operation?: { status?: OpStatus; metadata?: { name?: string; namespace?: string } } })?.operation ?? null);
// R8-15 (RC51): a backup names its backup configuration (nightly), never the data box it backs up (database): the box's
// page says which configuration backs it up (boxOf), so a backup asked there is pending on that box too, as its record is
const boxes = new Map<string, string>();
export const boxOf = (svc: string, backupConf: string, box: string) => { if (svc && backupConf && box) boxes.set(`${svc}/${backupConf}`, box); };
const reqObj = (b: { namespace: string; stage?: string; service?: string; type?: string; restore?: { configuration?: string }; params?: { restore?: { configuration?: string } } }) => {
  const conf = b.restore?.configuration ?? b.params?.restore?.configuration ?? '';
  const box = b.service && conf ? boxes.get(`${b.service}/${conf}`) : '';
  const keys = [b.stage ? `stage:${b.namespace}/${b.stage}` : '', b.service && conf ? `databox:${b.service}/${conf}` : '', box ? `databox:${b.service}/${box}` : ''].filter(Boolean);
  return b.service ? o('service', b.service, ...keys) : o('stage', b.stage ?? b.namespace, ...keys);
};

// R4-01 (RC03): an exception published or withdrawn reads back once the advisory's affected list (what Exceptions in force,
// the revision drawer and the gate read) shows it on the service, or no longer shows it; an unreadable list is not visible
type Exc = { id: string; until?: string; withdraw?: boolean };
const excOf = (b: object): Exc | null => ((b as { acceptVulnerability?: Exc }).acceptVulnerability ?? null);
export async function excServed(svc: string, v: Exc, wait = 250): Promise<boolean> {
  for (let i = 0; i < 8; i++) {
    const a = await Promise.resolve().then(() => api.fleetAffected(v.id)).catch(() => null);
    const mine = (a?.items ?? []).filter((it) => it.service === svc);
    const has = mine.some((it) => it.exception && it.exception.id === v.id && (!v.until || it.exception.until === v.until));
    if (a && (v.withdraw ? !mine.some((it) => it.exception?.id === v.id) : has)) return true;
    await new Promise((ok) => setTimeout(ok, wait));
  }
  return false;
}

// untilGone: the block list (a service: its page) no longer serves the version a removal took away, or the block at all
export async function untilGone(kind: string, name: string, version: string, wait = 250): Promise<boolean> {
  for (let i = 0; i < 8; i++) {
    if (kind === 'service') {
      const d = await Promise.resolve().then(() => api.fleetEntityDetail('service', name)).then((x) => x, (e) => ((e as { status?: number })?.status === 404 ? 'gone' : null));
      const pub = d && d !== 'gone' && 'service' in d ? d.service?.publishedRevision : undefined;
      if (d === 'gone' || (d && (!pub || (version && !pub.label?.endsWith(version) && !pub.key?.includes(`@${version}`))))) return true;
    } else {
      const l = await Promise.resolve().then(() => api.blockList({ kind, q: name, pageSize: 50 })).catch(() => null);
      if (l && !(l.blocks ?? []).some((x) => x.name === name && (!version || bareRef(x.ref).endsWith(`:${version}`)))) return true;
    }
    await new Promise((ok) => setTimeout(ok, wait));
  }
  return false;
}
const bareRef = (r = '') => r.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '');
// previewEnv: the preview environment a preview revision declares (<version>-preview.<id>[.<n>] runs in preview-<id>)
export const previewEnv = (ref = '') => { const m = bareRef(ref).match(/-preview\.([a-z0-9]+)/i); return m ? `preview-${m[1]}` : ''; };
// previewServed: the preview's state reads an end at or after expires
export async function previewServed(env: string, expires: string, wait = 250): Promise<boolean> {
  const want = Date.parse(expires);
  if (!env || Number.isNaN(want)) return false;
  for (let i = 0; i < 8; i++) {
    const st = await Promise.resolve().then(() => api.blockPreviewState(env)).catch(() => null);
    if (st?.expires && Date.parse(st.expires) >= want) return true;
    await new Promise((ok) => setTimeout(ok, wait));
  }
  return false;
}

// r13 (UC-OFFER-ACCEPT): a declaration names its object as what it declares (an accepted offering is an offering, a
// catalog's golden path a golden path) under the name it was written as: the serviceKey of an inferred workload names no
// service. It reads back where the fleet serves the declared contract (an offering is a service contract naming it) at
// the version it wrote (tag): the fleet keys a revision by its content digest, never the pushed manifest's.
const declKind = (b: { serviceKey: string; offeringAcceptance?: unknown }) => (b.offeringAcceptance ? 'offering' : b.serviceKey.startsWith('template:') ? 'golden-path' : 'service');
const declName = (b: { serviceKey: string; name?: string }, published = '') => b.name || (published ? refObj(published).name : svc(b.serviceKey));
const declServed = (b: { serviceKey: string; name?: string; offeringAcceptance?: unknown }, published: string, tag = '') => (declKind(b) === 'golden-path'
  ? untilServed('golden-path', declName(b, published), published)
  : untilServed('service', declName(b, published), tag ? `${bareRef(published)}:${tag}` : published));

// r13 (r5 B2): a discard publishes each preview revision again without its environment, and the block list never serves
// a preview revision (R5-17): it reads back once the preview's own state no longer names a revision it discarded, or the
// fleet no longer holds the environment (404). An unreadable state has not shown it.
const digestOf = (r = '') => r.match(/sha256:[0-9a-f]+/)?.[0] ?? bareRef(r);
export async function previewGone(env: string, refs: string[], wait = 250): Promise<boolean> {
  if (!env) return false;
  const was = new Set(refs.map(digestOf));
  for (let i = 0; i < 8; i++) {
    const st = await Promise.resolve().then(() => api.blockPreviewState(env)).then((x) => x, (e) => ((e as { status?: number })?.status === 404 ? 'gone' : null));
    if (st === 'gone' || st === undefined || (st && !(st.refs ?? []).some((r) => !was.size || was.has(digestOf(r))))) return true; // no answer at all: nothing runs there
    await new Promise((ok) => setTimeout(ok, wait));
  }
  return false;
}

export const WRITE = {
  blockPublish: {
    obj: ([b]) => blockObj(b),
    // an exception reads back from the advisory's own list (Exceptions in force, the gate): never from the block list
    // a removal reads back once the block list no longer serves what it removed; a nameless block (the settings) by the
    // repository its reference names. No branch answers true without a read (P1).
    readBack: async ([b], r) => r.draft || (excOf(b) && b.name ? excServed(b.name, excOf(b)!) : gone(b) && b.name ? untilGone(b.kind, b.name, (b as { version?: string }).version ?? '') : untilServed(b.kind, b.name || refObj(r.ref).name, r.ref)),
    pending: ([b], r) => (r.draft ? { who: ownerOf(b.kind, (b as { owner?: string }).owner) || 'the owning team', ref: r.ref } : null),
  },
  blockPublishSet: {
    obj: ([b]) => blockObj(b.changes?.[0] ?? { kind: 'block' }),
    // a block the set published twice (a combined offering's blocks, then its golden path) reads back its last revision:
    // the earlier one is never the newest again
    readBack: async (_a, r) => {
      const all = (r.steps ?? []).filter((s) => is('publishStep.status', s.status, 'published') && s.name && s.ref);
      return (await Promise.all(all.filter((s, i) => !all.slice(i + 1).some((y) => y.kind === s.kind && y.name === s.name)).map((s) => untilServed(s.kind, s.name!, s.ref!)))).every(Boolean);
    },
    pending: () => null,
  },
  blockPreview: {
    obj: (_a, r) => o('environment', (r as { environment?: string } | undefined)?.environment ?? 'preview'),
    readBack: async (_a, r) => !(r as { environment?: string }).environment || reads(() => api.blockPreviewState((r as { environment: string }).environment)),
    pending: () => null,
  },
  blockPreviewDiscard: {
    obj: ([refs, , env]) => (refs[0] ? refObj(refs[0]) : o('environment', env ?? '')),
    // r13 (as extend, R5-17): a discard reads back once the preview's own state says it is gone; the service's published
    // revision never names the .discarded preview revision it writes, so reading it there said "make it again" every time
    readBack: async ([refs, , env]) => previewGone(previewEnv(refs[0]) || (env ?? ''), refs),
    pending: () => null,
  },
  blockPreviewExtend: {
    obj: ([refs]) => refObj(refs[0]),
    // R5-17 (RC51): an extend reads back once the preview's own state (the end time its page shows) reaches the new end;
    // the block list never serves a preview revision, so reading it there said "make it again" over an extend that worked
    readBack: async ([refs], r) => previewServed(previewEnv(refs[0]), (r as { expires?: string }).expires ?? ''),
    pending: () => null,
  },
  blockDraftPublish: {
    obj: ([id], r) => { const b = refObj(r?.ref); return { ...b, keys: [...b.keys, `draft:${id}`] }; },
    prep: ([id]) => draftObj(id),
    // a draft published reads back once it leaves the drafts list and its block serves the published revision
    readBack: async ([id], r, known) => !(await draftListed(id)) && (!known || !r.ref || !!r.draft || untilServed(known.kind, known.name, r.ref)),
    pending: (_a, r) => (r.draft ? { who: 'a second person', ref: r.ref } : null),
  },
  blockDraftAsk: {
    obj: ([b], r) => ({ ...blockObj(b), keys: [...blockObj(b).keys, ...(r?.id ? [`draft:${r.id}`] : [])] }),
    readBack: async (_a, r) => draftListed(r.id),
    pending: ([b], r) => ({ who: ownerOf(b.kind, (b as { owner?: string }).owner) || 'the owning team', draft: r.id }),
  },
  blockDraftWithdraw: {
    obj: ([id]) => o('draft', id),
    prep: ([id]) => draftObj(id),
    readBack: async ([id]) => !(await draftListed(id)),
    pending: () => null,
  },
  fleetAcceptExecute: {
    obj: ([b]) => o('service', svc(b.serviceKey)),
    readBack: async ([b], r) => !r.record || !!r.draft || untilServed('service', svc(b.serviceKey), r.record),
    pending: ([b], r) => (r.draft ? { who: `the owners of ${svc(b.serviceKey)}`, draft: r.draft } : null),
  },
  // an inferred offering's acceptance publishes an offering named by its repository, never the inferred service its key names
  fleetDeclareAccept: {
    obj: ([b], r) => o(declKind(b), declName(b, r?.published)),
    readBack: async ([b], r) => !r.published || !!r.draft || declServed(b, r.published, r.tag),
    // R9-09: an offering or golden path accepted as a draft waits for the team that owns that kind (team platform), named
    // as a team; a service's for the owners of the service, by its name, never by its inferred key
    pending: ([b], r) => (r.draft ? { who: declKind(b) === 'service' ? `the owners of ${declName(b, r.published)}` : teamSaid(ownerOf(declKind(b))) } : null),
  },
  fleetCreateServiceAccept: {
    obj: ([b]) => o('service', (b as { name?: string }).name ?? 'service'),
    readBack: async ([b], r) => !r.published || untilServed('service', (b as { name?: string }).name ?? '', r.published),
    pending: (_a, r) => (r.draft ? { who: 'a second person', ref: r.published } : null),
  },
  deliveryPropose: {
    obj: ([b]) => reqObj(b),
    verb: ([b]) => (b.type ?? '').split('/').pop() ?? '',
    // R6-11 (RC51): a backup or restore asked on a Stage names no service, so its data box is read from the Stage the one
    // environments read names: the request is then pending on the data box too, in its page and its Audit section
    prep: async ([b]) => { const conf = b.restore?.configuration ?? ''; if (!conf || (b as { service?: string }).service) return null; const e = await ask('deliveryEnvironments', {}); const r = (e.environments ?? []).find((x) => x.namespace === b.namespace && x.stage === b.stage); return r?.service ? reqObj({ ...b, service: r.service }) : null; },
    // #706 B8: a request that names its service and environment, not its Stage, is read back where its operation was made
    readBack: async ([b], r) => { const m = opStatus(r)?.metadata; return !m?.name || !!(await opRead(m.namespace || b.namespace, m.name)); },
    // R6-11 (RC51): an operation not concluded is part of its object until its record concludes: one a person decides waits
    // for its owners, one that runs on its own is running, so the object's page, counts and Audit section show it pending
    pending: ([b], r) => { const s = opStatus(r)?.status; const owners = s?.plan?.floor?.owners ?? []; const n = opStatus(r)?.metadata?.name; if (!s || opConcluded(s)) return null; const oper = n ? { oper: `${opStatus(r)?.metadata?.namespace || b.namespace}/${n}` } : {}; return opHeld(s) && owners.length ? { who: owners.join(', '), ...oper } : { who: '', running: true, ...oper }; },
  },
  deliveryDecide: {
    obj: ([ns, name]) => o('operation', decisionKey(ns, name)),
    readBack: async ([ns, name]) => opUntil(ns, name, (s) => !s || opConcluded(s) || !!s.approvals?.length),
    pending: () => null,
  },
  deliveryCancel: {
    obj: ([ns, name]) => o('operation', decisionKey(ns, name)),
    readBack: async ([ns, name]) => opUntil(ns, name, (s) => !s || opConcluded(s)),
    pending: () => null,
  },
  deliveryLadderConfirm: {
    obj: () => o('ladder', 'platform-map'),
    readBack: async () => reads(() => api.deliveryEnvironments({})),
    pending: () => null,
  },
  fleetClusterApprove: {
    obj: ([uid, , name]) => o('cluster', name || uid),
    readBack: async () => reads(() => api.fleetClusters()),
    pending: () => null,
  },
} satisfies { [K in keyof Api]?: Spec<K> };
// every POST of lib/api.ts that writes nothing: it plans, checks, projects or re-reads (write.test.ts holds the list whole)
export const READ_ONLY = ['fleetImpactByIdentity', 'fleetAccept', 'fleetDeclare', 'blockCheck', 'fieldCheck', 'versionOrder', 'blockPlan', 'blockDraftPlan', 'blockDraftAskPlan', 'fleetCreateService', 'auditVerify', 'deliveryPlan', 'signInWithToken', 'signOut'] as const;
export type WriteOp = keyof typeof WRITE;

// ── the pending registry ──
const KEY = 'pacto.pending';
const DAY = 86_400_000;
let list: Pending[] = [];
// R11-02: an entry kept as 'sending' by an earlier page load is a request that page was sending when it closed: nothing
// sends it now, so it is dropped rather than shown as being sent for a day (what reached Pacto shows as its own state)
try { list = (JSON.parse(globalThis.localStorage?.getItem(KEY) || '[]') as Pending[]).filter((p) => Date.now() - p.at < DAY && !I.sending(p)); } catch { list = []; }
const bells = new Set<() => void>();
const sub = createSubscriber((update) => { bells.add(update); return () => bells.delete(update); });
const save = (next: Pending[]) => { list = next; try { globalThis.localStorage?.setItem(KEY, JSON.stringify(list)); } catch { /* the page keeps it */ } for (const b of bells) b(); };
const put = (p: Pending) => save([...list.filter((x) => x.id !== p.id), p]);
const drop = (id: string) => save(list.filter((x) => x.id !== id));
// pendingOf: what waits on an object, by any key it is read under (service:orders, databox:orders/db). Reactive in a view.
export function pendingOf(key: string): Pending[] { sub(); return list.filter((p) => p.keys.includes(key)); }
// pendingBody (R10-33, RC03): the change that waits on an object for another team, as it was sent (the proposed values),
// kept with its pending entry across reloads: the one overlay a view lays over the published state, so a page reloaded
// after a proposal still shows each proposed value marked as waiting, never a banner about marks that are gone
export const pendingBody = (key: string): unknown => pendingOf(key).filter((p) => I.waits(p) && p.body !== undefined).sort((a, b) => b.at - a.at)[0]?.body ?? null;
// waitsOn: the team a change to an object waits for, from the same store ('' when nothing waits)
export const waitsOn = (key: string): string => pendingOf(key).find(I.waits)?.who ?? '';
export function pendingAll(): Pending[] { sub(); return list; }
// pendingSaid: one sentence for a pending entry, the words the object's state, counts and Audit section show
// R8-15 (RC51): an operation's row names its verb first (Restore of bookings-api), so a row never reads as the object alone
const subjectOf = (p: Pending) => (p.verb ? `${p.verb.charAt(0).toUpperCase()}${p.verb.slice(1).replace(/-/g, ' ')} of ${p.name}` : p.name);
export const pendingSaid = (p: Pending) => { const n = subjectOf(p); return I.waits(p) ? `${n}: waits for ${p.who} to accept it` : I.running(p) ? `${n}: running; its record lands in the Audit log once it is done` : I.sending(p) ? `${n}: being sent` : `${n}: sent, not visible yet; Pacto reads it again on the next snapshot`; };

// ── written events ──
type Heard = (op: string, obj: Obj, result: unknown) => void;
const ears = new Set<Heard>();
export function onWritten(f: Heard): () => void { ears.add(f); return () => ears.delete(f); }

let seq = 0;
// sigOf: what makes two calls of an operation the same request: its arguments, less the plan digest a fresh plan renews
const sigOf = (op: string, args: unknown[]) => op + ':' + JSON.stringify(args, (k, v) => (k === 'intentDigest' ? undefined : v));
// R5-17 (RC51): a request the same as one still waiting (for a person, or on its way) is never sent twice: write() refuses
// it with AlreadyWaiting, naming the one that waits, so two identical restores never become two rows
export const ALREADY_CODE = 'AlreadyWaiting';
export const VIEW_ONLY_SAID = 'You have view-only access, so Pacto sent nothing. Ask a member of the owning team, or ask for access.';
// where a pending change is opened: an operation's decision page, else its object's page; a kind with no page of its own
// (a ladder, a gate, an environment, a draft) is listed on Build (round 4, item 18: `${kind}s` named pages that do not exist)
const OBJ_PAGE: Record<string, string> = { service: '#/services/', stage: '#/stages/', cluster: '#/clusters/', offering: '#/offerings/', 'golden-path': '#/golden-paths/', interface: '#/interfaces/', adapter: '#/adapters/' };
export const pendingHref = (p: Pending): string => (p.oper ? `#/delivery/decisions/${p.oper.split('/').map(encodeURIComponent).join('/')}` : OBJ_PAGE[p.kind] ? OBJ_PAGE[p.kind] + encodeURIComponent(p.name) : '#/build');
export const alreadySaid = (p: Pending) => `The same request already waits: ${pendingSaid(p)}. Open it there instead of asking again.`;
export const waitingLike = (op: string, args: unknown[]): Pending | null => { const sig = sigOf(op, args); return list.find((p) => p.sig === sig && I.inFlight(p)) ?? null; };
// write: the one way to call a write operation (see the top of this file). It throws what the operation throws, and the
// pending entry of a refused write is removed, so a refusal never shows as waiting.
export async function write<K extends WriteOp>(op: K, ...raw: Args<K>): Promise<Outcome<Res<K>>> {
  const spec = WRITE[op] as unknown as Spec<K>;
  // R9-06 (RC75): what is written is plain data, copied here, so no reactive proxy a page holds reaches a clone or a post
  const args = raw.map(plain) as Args<K>;
  // R6-01 (RC02): a person who may change nothing (view-only) sends nothing, whichever surface asked: the refusal is
  // thrown before any request, so no operation of the registry can leak a write past a control that forgot to check
  if (session.loaded && isViewOnly()) throw new ApiError(403, VIEW_ONLY_SAID, 'AccessDenied');
  const dup = waitingLike(op, args);
  // R6-11 (RC51): the refusal links to the request already waiting (its decision, else its object's page)
  if (dup) throw Object.assign(new ApiError(409, alreadySaid(dup), ALREADY_CODE), { href: pendingHref(dup) });
  const sig = sigOf(op, args);
  const id = `${op}:${Date.now()}:${seq++}`;
  // registered before any await, so a second identical call made meanwhile finds it (AlreadyWaiting)
  const guess = spec.obj(args);
  const verb = (() => { try { return spec.verb?.(args) || undefined; } catch { return undefined; } })();
  put({ id, op, kind: guess.kind, name: guess.name, keys: guess.keys, at: Date.now(), state: 'sending', who: '', sig, ...(verb ? { verb } : {}) });
  const known = spec.prep ? await spec.prep(args).catch(() => null) : null;
  const first = known ?? guess;
  if (known) put({ id, op, kind: first.kind, name: first.name, keys: first.keys, at: Date.now(), state: 'sending', who: '', sig, ...(verb ? { verb } : {}) });
  let result: Res<K>;
  try { result = await (api[op] as unknown as (...a: Args<K>) => Promise<Res<K>>)(...args); } catch (e) { drop(id); throw e; }
  // a server answer missing what the spec reads (an older host) never turns a written change into an error
  const safe = <T>(f: () => T, or: T): T => { try { return f(); } catch { return or; } };
  const obj = known ?? safe(() => spec.obj(args, result), first);
  forget();
  // ponytail: one bound for the whole read-back (10 s); a read that never answers counts as not visible yet
  let stop: ReturnType<typeof setTimeout> | undefined;
  const visible = await Promise.race([spec.readBack(args, result, known).catch(() => false), new Promise<boolean>((ok) => (stop = setTimeout(() => ok(false), 10_000)))]);
  clearTimeout(stop);
  const waits = safe(() => spec.pending(args, result), null);
  let pending: Pending | null = null;
  if (waits || !visible) { pending = { id, op, kind: obj.kind, name: obj.name, keys: obj.keys, at: Date.now(), state: waits?.running ? 'running' : waits ? 'waits' : 'not visible yet', who: waits?.who ?? '', sig, ...(verb ? { verb } : {}), ...(waits?.draft ? { draft: waits.draft } : {}), ...(waits?.oper ? { oper: waits.oper } : {}), ...((waits?.ref ?? (result as { ref?: string } | null)?.ref) ? { ref: waits?.ref ?? (result as { ref: string }).ref } : {}), ...(waits && !waits.running && !waits.oper ? { body: args[0] } : {}) }; put(pending); }
  else drop(id);
  // R9-09 (RC03): a write of an object that shows and leaves nothing waiting (it published, or withdrew what waited)
  // resolves every proposal of that object filed in another store, so a withdrawn or accepted one leaves every list
  if (!waits && visible) save(list.filter((p) => !(p.id !== id && I.waits(p) && !p.draft && !p.oper && p.kind === obj.kind && p.name === obj.name)));
  forget();
  for (const f of ears) { try { f(op, obj, result); } catch { /* one listener never stops another */ } }
  // R13-13 (RC83): a write saved what the forms held: the one dirty-form guard (kit/keep.ts) lets them close
  if (typeof window !== 'undefined') { window.dispatchEvent(new Event('pacto:written')); window.dispatchEvent(new Event('pacto:refresh')); }
  return { result, obj, visible, pending };
}

// reconcile reads every pending entry back again (on each refresh, at most once in 5 s): a draft resolves once it is no
// longer listed (published or withdrawn), anything else once the object reads back; an entry older than a day is dropped.
let last = 0;
export async function reconcile(now = Date.now()): Promise<void> {
  if (now - last < 5000) return;
  last = now;
  for (const p of [...list]) {
    if (now - p.at > DAY) { drop(p.id); continue; }
    // a write the tab closed on: its answer never came back, so after a minute it is not visible yet
    if (I.sending(p)) { if (now - p.at > 60_000) put({ ...p, state: 'not visible yet' }); continue; }
    if (p.draft) { if (!(await draftListed(p.draft))) drop(p.id); continue; }
    // an operation that waited for a person resolves once its record concluded (decided, cancelled, expired) or is gone
    if (p.oper) { const [ns, ...n] = p.oper.split('/'); const r = await opRead(ns, n.join('/')); const st = opStatus(r)?.status; if (!r || !st || opConcluded(st)) drop(p.id); continue; }
    if (p.state === 'not visible yet' && p.ref && (await untilServed(p.kind, p.name, p.ref, api.blockList, 0).catch(() => false))) drop(p.id);
  }
}
if (typeof window !== 'undefined') window.addEventListener('pacto:refresh', () => void reconcile());
// R4-02 (RC59): another tab of this browser wrote since this tab read the store (the browser demo's per-change base,
// boot.js): this tab's next write is refused with StaleTab, so it says so at once and offers Reload, the one way back
export const STALE_SAID = 'Another tab or window changed this demo since this tab loaded. Reload this tab to see it before you change anything.';
if (typeof window !== 'undefined') window.addEventListener('pacto:stale', () => void import('../ui.svelte.ts').then((u) => u.toast(STALE_SAID, { ms: 60_000, act: ['Reload', () => location.reload()] })));
export const resetPending = () => { save([]); last = 0; };
// send: write(), answering only the operation's own result, for a caller that reads its outcome from pendingOf. A caller of
// send says what the result says (a receipt, a toast, a done state), so a write that reads back nowhere and waits for nobody
// throws NotConfirmed instead (R4-01, RC03): no caller can say done before the store every view reads shows it. The
// pending entry stays (not visible yet), so the object's views say it is on its way.
export const NOT_CONFIRMED = 'Pacto sent it, but does not read it back yet, so it may not have changed anything. It shows as not visible yet where the object is listed; open it in a moment, and if the change is not there, make it again.';
export const send = async <K extends WriteOp>(op: K, ...args: Args<K>): Promise<Res<K>> => {
  const w = await write(op, ...args);
  if (!w.visible && !w.pending?.who) throw new ApiError(202, NOT_CONFIRMED, 'NotConfirmed');
  return w.result;
};
// said: the one gate a success sentence passes (P1): the sentence when the outcome shows or waits for someone named, else
// the not-confirmed words. Every view that says a write's done state from write()'s Outcome says it through here.
// R5-01 (RC03): a change that waits for a person is never said done, even when its draft reads back: the waits sentence wins
export const said = <R>(o: Outcome<R>, done: string): string => { const p = o.pending; return (p && I.waits(p) && p.who ? `${o.obj.name}: waits for ${p.who} to accept it.` : o.visible ? done : p?.who ? `${o.obj.name}: waits for ${p.who} to accept it.` : NOT_CONFIRMED); };

// the registered facts (factRegistry.ts): what waits on an object (pending operations), and that success is said only
// after the change reads back from the store every view reads
import type { Fact } from './factRegistry.ts';
import { teamSaid } from './api/identity.ts';
export const FACTS: readonly Fact[] = [
  { id: 'pending.ops', kind: 'pending', selector: 'data/write.ts#pendingOf', read: '', surfaces: ['data-pending'] },
];
