// The one draft store (unified audit round 3, M4, RC46). Every draft a person edits (the platform map, a create flow, an
// agent grant, the canvas) is kept here, keyed by the kind and name of what it edits, with the published revision it was
// made on (base) and the state already asked for (asked). It holds every edit; a publish of that object clears it and an
// ask marks everything asked, through the one write path (data/write.ts onWritten); opened over a newer published base it
// is re-based keeping every edit, or refused when a rebase cannot carry them. The unsaved count is the edits not yet asked:
// a diff of the draft against the ask, else against the base. Nothing else keeps a draft in localStorage or
// sessionStorage (draftStore.test.ts fails a file that does).
import { onWritten, type WriteOp } from './write.ts';
import { fixture } from './bootParam.ts';
import { plain } from './plain.ts';
import { samePerson } from '../../lib/format.ts';

// target: the object a publish of the draft writes (the platform map is ladder/platform-map), which onWritten matches
export type Target = { kind: string; name: string };
// proposal: the id of the proposal an ask of this draft produced (R6-10, RC46), so a removal names or withdraws it
// proposedAt: when the ask that produced proposal was sent (R7-09): the proposal's deadline is fixed from it, never from now
// fleet: the fleet the draft was made in (fleetId); a draft of another fleet is never read, so never replayed onto it
// source (R9-10, RC46): what the draft builds from (a create flow's pick, run:postgresql); a save from another source is a
// new draft, never the old one's base, ask or proposal
// createdAt (R10-34, RC34): when the draft was started, set by its first edit and never rewritten by a later one, a rebase
// or a re-save; every "Started" and "Kept since" reads it (startedAt), while at is the newest edit
export type DraftRec<T> = { kind: string; name: string; target: Target; rev: string; base: T | null; value: T; asked: T | null; stale?: boolean; at: number; createdAt?: number; proposal?: string; proposedAt?: number; fleet?: string; source?: string };
// R13 (convergence round 1, item 11, RC46): a draft is stored under its object, its source and the base revision it was made
// on (recKey: the record's JSON identity after the fleet part), so a draft from another source is a second draft beside the
// first, never written over it. A draft kept under kind:name alone (a key whose identity is no JSON array) is moved in once.
const PFX = 'pacto.draft:';
// R8-06 (RC46, RC23): the fleet this page reads, the fixture's id as the browser demo's boot.js parsed it (bootParam.ts
// fixture: its scale, state, cluster, org and story; live=0 only pauses the same fleet). The default fleet is ''. Every
// draft is filed under its fleet, so the scale fleet never replays a draft made on the small one (payments-webhooks drawn with another fleet's
// boxes) and a draft made there is refused here, never opened.
export const fleetId = (): string => fixture().id;
const fleetPart = () => { const f = fleetId(); return f ? `${encodeURIComponent(f)}|` : ''; };
type Keyed = { kind: string; name: string; source?: string; rev: string };
const recKey = (r: Keyed) => `${PFX}${fleetPart()}${JSON.stringify([r.kind, r.name, r.source ?? '', r.rev ?? ''])}`;
// whether a stored key is this fleet's (its fleet part, before the record's JSON, names it)
// idOf: a stored key's identity, past the fleet part ('' for another fleet's key)
const idOf = (k: string): string => {
  const rest = k.slice(PFX.length), bar = rest.indexOf('|'), open = rest.search(/[[:]/);
  const fleeted = bar >= 0 && (open < 0 || bar < open);
  return (fleeted ? decodeURIComponent(rest.slice(0, bar)) : '') === fleetId() ? (fleeted ? rest.slice(bar + 1) : rest) : '';
};
const store = (): Storage | null => { try { return globalThis.localStorage ?? null; } catch { return null; } };
const parse = <T>(raw: string | null): DraftRec<T> | null => { try { const r = JSON.parse(raw || 'null') as DraftRec<T> | null; return r && typeof r.kind === 'string' && typeof r.name === 'string' && 'value' in r ? r : null; } catch { return null; } };

// drafts: every stored draft of kind and name (and source, when named), newest first
function drafts<T>(kind: string, name: string, source?: string): DraftRec<T>[] {
  return (all() as DraftRec<T>[]).filter((r) => r.kind === kind && r.name === name && (source === undefined || (r.source ?? '') === source)).sort((a, b) => b.at - a.at);
}
// sourced (R13-10, RC46): the stored draft a save from source continues: that source's, else the same object's draft saved
// before its source was known (no source: a drawing's first save, made before its start was set), which the save then moves
// under the source, so one draft never stands as two records
const sourced = <T>(kind: string, name: string, source: string): DraftRec<T> | null => read<T>(kind, name, source) ?? (source ? read<T>(kind, name, '') : null);
// read: the newest draft of kind and name, of that source when one is named
export function read<T>(kind: string, name: string, source?: string): DraftRec<T> | null { return drafts<T>(kind, name, source)[0] ?? null; }
// watch: a page that shows a draft's count (an unsaved bar, Pending drafts) is told of every change to the store, so what
// the one write path did to a draft (an ask marked it asked, a publish cleared it) shows at once (R8-06: "2 unsaved
// changes" stood after Send). Answers the release.
const watchers = new Set<() => void>();
export function watch(f: () => void): () => void { watchers.add(f); return () => { watchers.delete(f); }; }
const told = () => { for (const f of watchers) f(); };
// a value's own start stamp (a canvas keeps when it started as at, an ISO time), else undefined
const startOf = (v: unknown): number | undefined => { const t = (v as { at?: unknown } | null)?.at; const n = typeof t === 'string' ? Date.parse(t) : NaN; return Number.isFinite(n) ? n : undefined; };
// put: r written under its own key (object, source, base); prev, the record it replaces, leaves its key when that moved (a
// rebase names a new base). drop: r removed.
const put = <T>(r: DraftRec<T>, prev?: Keyed | null) => {
  queueMicrotask(told);
  try {
    const was = prev ?? read<T>(r.kind, r.name, r.source ?? '');
    if (prev && recKey(prev) !== recKey(r)) store()?.removeItem(recKey(prev));
    store()?.setItem(recKey(r), JSON.stringify({ ...r, createdAt: startOf(r.value) ?? (was && (was as DraftRec<T>).source === r.source ? (was as DraftRec<T>).createdAt ?? (was as DraftRec<T>).at : undefined) ?? r.createdAt ?? r.at, fleet: fleetId() }));
  } catch { /* storage off: the draft lives for this page */ }
};
const drop = (r: Keyed) => { queueMicrotask(told); try { store()?.removeItem(recKey(r)); } catch { /* storage off */ } };

// R12-06 (RC46): a draft is created only by a person's input. A page that opens (a declare link redirected to the builder,
// a wizard's step address, a door's start) writes no draft of its own: the store creates a record only once an input event
// (a pointer, a key, a typed or pasted value) reached this page since its address last changed. A record that exists is
// updated whatever moves it (a rebase, an ask, a publish clearing it). __pactoDraftsFree: the unit run's switch, set by
// src/test-setup.ts so a test that saves a draft by hand needs no event (draftStore.input.test.ts turns it off).
let inputSince = false, carry = false;
if (typeof window !== 'undefined') {
  for (const t of ['pointerdown', 'keydown', 'input', 'change', 'paste', 'drop']) window.addEventListener(t, () => { inputSince = true; }, true);
  window.addEventListener('hashchange', () => { inputSince = carry; carry = false; });
}
// go (R16-07, RC46): the page moves its own address in answer to the person's input (the builder's picker: Enter on a
// service name opens that service's builder with the door's add=): that input stays the input of the address it opens,
// so what the door adds is kept as the draft the page says it is, never drawn as one and lost on leaving. An address
// opened with no input (a pasted or old link) still creates nothing.
export function go(hash: string): void {
  const to = hash.startsWith('#') ? hash : `#${hash}`;
  if (location.hash !== to) carry = inputSince;
  location.hash = to;
}
export const mayCreate = (): boolean => inputSince || !!(globalThis as { __pactoDraftsFree?: boolean }).__pactoDraftsFree;
// the proposal an earlier ask of the draft produced, and when, which every later edit of it keeps
const linkOf = (r: DraftRec<unknown> | null) => (r?.proposal ? { proposal: r.proposal, ...(r.proposedAt ? { proposedAt: r.proposedAt } : {}) } : {});
// save: an edit. The first edit records the base it was made on; later edits keep it (and what was asked).
// source: what the draft builds from; a save naming another source than the stored draft's starts a new draft (R9-10)
// blank (RC46, R11-07): what the form holds before any input (a create flow's empty start). A draft is created only by a
// real input: a first save whose value is its start (blank, else the published value it edits) writes nothing, so opening
// a wizard, a step's address or an editor prefilled with what is published keeps no draft.
// twin (RC46, R10-07): a save under another name for the same object and source writes the draft that already holds them,
// so one object and source is one draft, never two
// SaveOpts (RC46): every save names the published base it edits and the source it builds from, required by the type, so no
// caller keeps a draft that is not keyed to object, source and base (keyed.property.test.ts reads every call site)
// KEPT: the event a save fires, the dirty-form guard's word that the draft store holds the input typed
export const KEPT = 'pacto:kept';
export type SaveOpts<T> = { base: { rev: string; value?: T | null }; source: string; target?: Target; blank?: T };
export function save<T>(kind: string, name0: string, edit: T, o: SaveOpts<T>): DraftRec<T> {
  const { base, source, blank } = o;
  const target = o.target ?? DRAFT_KINDS[kind]?.(name0, edit) ?? { kind, name: name0 };
  // R9-06 (RC75): a draft is plain data from the moment it is kept (data/plain.ts), never the page's reactive state
  const value = plain(edit);
  const name = twinOf(kind, name0, target, source, value)?.name ?? name0;
  // R13 (item 11): the stored draft of this object and SOURCE; a draft from another source stays beside it, untouched
  const stored = sourced<T>(kind, name, source);
  if (!stored && (revOf(value) === revOf(plain(base.value ?? blank ?? null)) || !mayCreate())) return { kind, name, target, rev: base.rev, base: plain(base.value) ?? null, value, asked: null, at: Date.now() };
  // R9-10 (RC46): a draft is keyed to object, source and base revision: another source is another draft
  const was = stored;
  // R7-09 (RC46): a page still holding what was just sent (a wizard's state, a builder's canvas) saving it again does not
  // bring it back: the proposal holds it, so no bar or wizard offers to send it a second time. An edit after it is new.
  const s = sentOf(target);
  if (!was && s && s.kind === kind && s.name === name && s.hash === revOf(value)) return { kind, name, target, rev: base.rev, base: null, value, asked: value, at: Date.now(), createdAt: s.at, proposal: s.proposal, proposedAt: s.at };
  const r: DraftRec<T> = { kind, name, target, rev: was?.rev ?? base.rev, base: was ? was.base : plain(base.value) ?? null, value, asked: was?.asked ?? null, at: Date.now(), createdAt: was?.createdAt ?? was?.at ?? Date.now(), ...linkOf(was), source };
  put(r, was);
  // R15-forms (H5): what the person typed is kept now: the form they type in holds nothing a close drops (kit/keep.ts)
  if (typeof window !== 'undefined') window.dispatchEvent(new Event(KEPT));
  return r;
}
// open: the draft to show over what is published now (rev, value). A draft made on that revision is returned as is; one
// made on an older revision is re-based with rebase(from, draft, to), keeping every edit, and an ask planned on the old
// revision starts again; a rebase that answers null cannot carry the edits: the draft is kept, marked stale, and refused.
export function open<T>(kind: string, name: string, now: { rev: string; value: T }, rebase?: (from: T, draft: T, to: T) => T | null): { value: T; state: 'published' | 'draft' | 'rebased' | 'refused' } {
  const r = read<T>(kind, name);
  if (!r) return { value: now.value, state: 'published' };
  if (!r.rev || r.rev === now.rev) { if (!r.rev) put({ ...r, rev: now.rev, base: r.base ?? now.value }, r); return { value: r.value, state: 'draft' }; }
  const next = rebase && r.base != null ? rebase(r.base, r.value, now.value) : null;
  if (next == null) { put({ ...r, stale: true }, r); return { value: r.value, state: 'refused' }; }
  put({ ...r, rev: now.rev, base: now.value, value: next, asked: null, stale: false, at: Date.now(), createdAt: r.createdAt ?? r.at }, r);
  return { value: next, state: 'rebased' };
}
// asked: an ask holds the draft as it is now; it stays the draft the next edit and ask build on, with nothing unsaved
// (source: that source's draft; none names every source's)
export function asked(kind: string, name: string, source?: string): void { for (const r of drafts(kind, name, source)) put({ ...r, asked: r.value }, r); }
export function clear(kind: string, name: string, source?: string): void { for (const r of drafts(kind, name, source)) drop(r); }
// recId: one record's identity (its object, source and base revision): the key a list of drafts keys its rows by, so two
// drafts of one object from two sources are two rows; recordOf: the record under that key; clearKey: exactly that record gone
export const recId = (r: Keyed): string => JSON.stringify([r.kind, r.name, r.source ?? '', r.rev ?? '']);
export const recordOf = (key: string): DraftRec<unknown> | null => all().find((r) => recId(r) === key) ?? null;
export function clearKey(key: string): void { const r = recordOf(key); if (r) drop(r); }
// restore: a removed draft put back whole (the Undo of removeDraft, data/facts.ts)
export function restore<T>(r: DraftRec<T>): void { put(r, r); }
// unsaved: the edits not yet asked, as diff names them, each once: the draft against the ask, else against the base
export function unsaved<T>(kind: string, name: string, diff: (from: T | null, to: T) => string[], source?: string): string[] {
  const r = read<T>(kind, name, source);
  return r ? diff(r.asked ?? r.base, r.value) : [];
}
// the canvas drafts kept before the store, every canvas under one key by its id (R5-14), are moved in once
const LEGACY_CANVAS = 'pacto-canvas-draft';
function adoptLegacy(s: Storage) {
  const raw = s.getItem(LEGACY_CANVAS); if (raw == null) return;
  s.removeItem(LEGACY_CANVAS);
  try { for (const [id, v] of Object.entries(JSON.parse(raw) as Record<string, { nodes?: unknown; rev?: string }>)) if (v && Array.isArray(v.nodes)) put({ kind: 'canvas', name: id, target: DRAFT_KINDS.canvas(id, v), rev: v.rev ?? '', base: null, value: v, asked: null, at: Date.now() }); } catch { /* a store that does not parse starts over */ }
}
// the drafts kept under kind:name alone (before item 11) are moved in once, each under its object, source and base
function adoptOld(s: Storage) {
  const old: string[] = [];
  for (let i = 0; i < s.length; i++) { const k = s.key(i); if (k?.startsWith(PFX) && idOf(k) && !idOf(k).startsWith('[')) old.push(k); }
  for (const k of old) { const r = parse(s.getItem(k)); s.removeItem(k); if (r) s.setItem(recKey(r), JSON.stringify(r)); }
}
export function all(): DraftRec<unknown>[] {
  const s = store(); if (!s) return [];
  try { adoptLegacy(s); adoptOld(s); } catch { /* storage off */ }
  const out: DraftRec<unknown>[] = [];
  for (let i = 0; i < s.length; i++) { const k = s.key(i); if (k?.startsWith(PFX) && idOf(k).startsWith('[')) { const r = parse(s.getItem(k)); if (r) out.push(r); } }
  return out;
}
// R8-06 (RC46): a start that would hide or replace a draft answers it first. shadowed: the open drafts a new start of kind
// for target would hide: the same object's draft, or, with no object yet (a new service, a new offering), every draft of
// that kind of an object that is not published (made on no revision). The start offers each back (continue it) and starts
// a new one only once the person confirms; nothing is replaced silently.
export function shadowed(kind: string, target?: Target): DraftRec<unknown>[] {
  return all().filter((r) => r.kind === kind && (target ? mine(r, target) : !r.rev)).sort((a, b) => b.at - a.at);
}
// onObject: the drafts in this browser that edit obj, not sent yet, for its page (kit/PendingDrafts lists them beside the
// server's proposals, so leaving the builder never hides a draft)
export const onObject = (obj: Target): DraftRec<unknown>[] => all().filter((r) => mine(r, obj) && unsent(r));
// unsent (R16-07, RC46): whether a draft holds an edit no ask holds yet. A draft kept after its ask (the platform map stays
// the open draft the next ask adds to) with nothing new is sent: every list of drafts "not sent yet" reads this one rule,
// so Build never offers the map just sent as unsent beside its own proposal
export const unsent = (r: Pick<DraftRec<unknown>, 'asked' | 'value'>): boolean => r.asked == null || revOf(r.asked) !== revOf(r.value);
// DRAFT_KINDS: every kind a draft is kept for, with the object a publish of it writes. draftStore.test.ts drives every one
// through edit, ask, edit and publish, so a new kind cannot skip the rules.
const cfTarget = (g: string, v: unknown): Target => ({ kind: g === 'offer' ? 'offering' : g === 'agent' ? 'agent-access' : g, name: String((v as { name?: string } | null)?.name ?? '') });
export const DRAFT_KINDS: Record<string, (name: string, value: unknown) => Target> = {
  'platform-map': () => ({ kind: 'ladder', name: 'platform-map' }),
  'platform-map-code': () => ({ kind: 'ladder', name: 'platform-map' }),
  wizard: cfTarget,
  // R12-06 (RC46): the canvas draft is filed under the service it edits (views/arrives/canvas.ts canvasName), never its canvas
  // id; its object is that service: its scope, else the service it draws (a new service), else the name it is filed under
  canvas: (name, v) => { const c = v as { scope?: string; nodes?: { kind?: string; name?: string }[] } | null; return { kind: 'service', name: c?.scope || c?.nodes?.find((n) => n.kind === 'service' && n.name)?.name || name.split('|')[0] }; },
};
// R6-10 (RC46): what an ask does to a draft of each kind. keep: it stays the open draft the next ask adds to, nothing
// unsaved (the platform map, a create flow); sent: the proposal now holds it on the server and the next ask joins that
// open proposal (blockFlow plans a proposal on top of it), so the draft leaves this browser and the unsaved bar, and the
// proposal is listed once, in Pending drafts. draftStore.test.ts drives every kind through it.
// R7-09 (RC46): a create flow (offer, golden path, agent access) is sent: reopening it after Send starts a new one, never
// the sent one with Continue enabled. The platform map stays the open draft the next gate adds to, its unsaved count and
// its Review listing only what is not asked yet (edPending).
export const ASK_EFFECT: Record<string, 'keep' | 'sent'> = { 'platform-map': 'keep', 'platform-map-code': 'keep', wizard: 'sent', canvas: 'sent' };
// the one write path tells the store what was written: a publish of a draft's target clears it; an ask marks it asked.
// R4-03 (P3): every registered write operation says what it does to the draft of the object it writes, typed over the
// registry, so a new operation cannot leave a draft behind (draftStore.test.ts drives each)
export const DRAFT_EFFECT: Record<WriteOp, 'clear' | 'asked' | 'none'> = {
  blockPublish: 'clear', blockPublishSet: 'clear', blockDraftPublish: 'clear', fleetDeclareAccept: 'clear', fleetCreateServiceAccept: 'clear', fleetAcceptExecute: 'clear',
  blockDraftAsk: 'asked',
  // a preview runs the draft for nobody else; withdrawing an asked draft, a decision, an operation and a confirmation write no draft's object
  blockPreview: 'none', blockPreviewDiscard: 'none', blockPreviewExtend: 'none', blockDraftWithdraw: 'none', deliveryPropose: 'none', deliveryDecide: 'none', deliveryCancel: 'none', deliveryLadderConfirm: 'none', fleetClusterApprove: 'none',
};
// proposal: the id the ask answered, linked to the draft it produced (sent() keeps it for the removal that names it)
// R12-18 (RC03): a send of an object also takes the unnamed drafts of the same editor (the same kind and record name: a
// create flow's goal) that a publish of that kind of object would have made, kept from before the name was typed: Build
// never lists "Your draft offering, not named yet" after the offering was sent
export function heard(op: string, obj: { kind: string; name: string }, proposal = ''): void {
  const fx = DRAFT_EFFECT[op as WriteOp] ?? 'none';
  // R18-05 (RC46): withdrawing a proposal (its id is the write's answer; obj is the object the draft edits, or the draft
  // itself when that does not read) ends what it held: the kept draft it was asked from (the platform map's) goes with it,
  // so the map draws the published view again, never the withdrawn change
  if (op === 'blockDraftWithdraw') { const id = proposal || obj.name; for (const r of all().filter((x) => x.proposal && x.proposal === id)) drop(r); }
  const hit = all().filter((r) => r.target?.kind === obj.kind && r.target.name === obj.name);
  const editors = new Set(hit.map((r) => `${r.kind}\u0000${r.name}`));
  const unnamed = fx === 'none' ? [] : all().filter((r) => !r.target?.name && r.target?.kind === obj.kind && editors.has(`${r.kind}\u0000${r.name}`));
  for (const r of unnamed) drop(r);
  for (const r of hit) {
    if (fx === 'asked') { if (ASK_EFFECT[r.kind] === 'sent') sent(r.kind, r.name, proposal, Date.now(), r.source ?? ''); else { asked(r.kind, r.name, r.source ?? ''); if (proposal) link(r.kind, r.name, proposal, r.source ?? ''); } }
    else if (fx === 'clear') drop(r);
  }
  if (fx === 'clear' || op === 'blockDraftWithdraw') forgetSent(obj);
}
// link: the proposal an ask of the draft produced, kept on it so its removal names or withdraws that proposal
export function link(kind: string, name: string, proposal: string, source?: string): void { const r = read(kind, name, source); if (r) put({ ...r, proposal, proposedAt: r.proposal === proposal && r.proposedAt ? r.proposedAt : Date.now() }, r); }
// sent: the draft went out as proposal id; the proposal holds it now, so it leaves this browser (and every unsaved bar and
// wizard). The last one sent is remembered per object across reloads, with when it was sent (proposedAt), the proposal it
// produced and what it held, so a builder that still draws it says where it went (lastSent) and a page saving the same
// state again does not bring it back (save).
type Sent = { kind: string; name: string; proposal: string; at: number; hash: string };
const SENT = 'pacto.sent';
// the sent list is the fleet's own, as the drafts are
const sentKey = () => SENT + (fleetId() ? `|${fleetId()}` : '');
const sentMap = (): Record<string, Sent> => { try { return JSON.parse(store()?.getItem(sentKey()) || '{}') as Record<string, Sent>; } catch { return {}; } };
const tk = (obj: Target) => `${obj.kind}:${obj.name}`;
export const sentOf = (obj: Target): Sent | null => sentMap()[tk(obj)] ?? null;
export function sent(kind: string, name: string, proposal = '', at = Date.now(), source?: string): void {
  const r = read(kind, name, source);
  if (r) { const m = sentMap(); m[tk(r.target)] = { kind, name, proposal: proposal || 'sent', at, hash: revOf(r.value) }; try { store()?.setItem(sentKey(), JSON.stringify(m)); } catch { /* storage off */ } drop(r); }
}
export const lastSent = (obj: Target): string => sentOf(obj)?.proposal ?? '';
// forgetSent: the proposal of obj was published or withdrawn, so the same state may be drafted again
export function forgetSent(obj: Target): void { const m = sentMap(); if (!m[tk(obj)]) return; delete m[tk(obj)]; try { store()?.setItem(sentKey(), JSON.stringify(m)); } catch { /* storage off */ } }
// keyOf: a draft's one identity, the object it edits and the published revision it was made on (kind:name@rev). A builder
// shows a draft only when its key names the builder's own object (mine).
export const keyOf = (r: Pick<DraftRec<unknown>, 'target' | 'rev' | 'source'>) => `${identityOf(r)}@${r.rev}`;
// identityOf (RC46): the object a draft edits and the source it builds from: one draft per identity (the revision it was
// made on moves with a rebase, so it is the key's suffix, never a second draft)
export const identityOf = (r: Pick<DraftRec<unknown>, 'target' | 'source'>) => `${r.target.kind}:${r.target.name}${r.source ? `#${r.source}` : ''}`;
// twinOf: the stored draft of kind, under another name, that already edits target from source for the same person (a
// draft is its author's: another person in this browser keeps their own, cold test 8 C3; an unnamed new object has no
// identity yet, so it has no twin)
const byOf = (v: unknown) => String((v as { by?: unknown } | null)?.by ?? '');
function twinOf(kind: string, name: string, target: Target, source: string | undefined, value: unknown): DraftRec<unknown> | null {
  if (!target.name) return null;
  const id = identityOf({ target, source }), by = byOf(value);
  return all().find((r) => r.kind === kind && r.name !== name && identityOf(r) === id && (by ? samePerson(byOf(r.value), by) : !byOf(r.value))) ?? null;
}
export const mine = (r: Pick<DraftRec<unknown>, 'target'>, obj: Target) => r.target.kind === obj.kind && r.target.name === obj.name;
onWritten((op, obj, res) => heard(op, obj, String((res as { id?: string } | null)?.id ?? '')));
// replace: a draft written whole (its base and ask as well), for a store that edits all three at once (the platform map)
// source (RC46): what it builds from, as save's: required, so the draft is keyed to object, source and base
export function replace<T>(kind: string, name0: string, r: { rev: string; value: T; base: T | null; asked: T | null; source: string } | null): void {
  if (!r) return clear(kind, name0);
  const name = twinOf(kind, name0, DRAFT_KINDS[kind]?.(name0, r.value) ?? { kind, name: name0 }, r.source, r.value)?.name ?? name0;
  const was = sourced<T>(kind, name, r.source);
  if (!was && !mayCreate()) return;
  put({ kind, name, target: DRAFT_KINDS[kind]?.(name, r.value) ?? was?.target ?? { kind, name }, ...linkOf(was), ...plain(r), at: Date.now() }, was);
}
// revOf: a short, stable name for a published value a draft is made on (the platform map has no revision of its own)
export function revOf(v: unknown): string { let h = 5381; const s = JSON.stringify(v) ?? ''; for (let i = 0; i < s.length; i++) h = ((h << 5) + h + s.charCodeAt(i)) | 0; return (h >>> 0).toString(36); }

// startedAt: the one time a draft was started (R10-34): the value's own start stamp (a canvas keeps when it started as at),
// else createdAt, else at for a draft stored before createdAt existed
export const startedAt = (r: { at: number; createdAt?: number; value?: unknown }): number => startOf(r.value) ?? r.createdAt ?? r.at;

// draftObjects, draftChanges (R7-21 RC64, R11-07 RC46): the one count of what a draft changes, its objects each once. A
// change item names the object it is about (of: a block, a connection, a wizard's one planned change); an item that names
// none is an object of its own. Review and publish's button and drawer, the unsaved bar, the canvas page's draft line and the
// palette all read this, so a panel never says 1 beside a bar of 3. draftObjects is the list, one entry per object, its
// items under it.
export function draftObjects<T extends { of?: string }>(items: readonly T[]): { s: T; i: number }[][] {
  const m = new Map<string, { s: T; i: number }[]>();
  items.forEach((s, i) => { const k = s.of ?? `\u0000${i}`; m.set(k, [...(m.get(k) ?? []), { s, i }]); });
  return [...m.values()];
}
export const draftChanges = (items: readonly { of?: string }[]): number => draftObjects(items).length;
