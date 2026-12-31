// The "acting safely" (#600, phase M2): an action button (data-act) opens a confirm dialog with the
// plan and its impact; confirming writes it, with the signed-in person's identity, and a toast offers Undo until it is
// signed. The plan, the write and the undo are the data layer's (delivery plan, decide and cancel, block plan and
// publish); the kit only asks and shows. Nothing is done client-side: until the data layer answers, the plan is empty
// and confirming says it cannot be done here.
import type { FactRow } from '../data/fact.svelte.ts';
import { mayOfRow, rowText } from '../data/factRows.ts';
import { ui, openDialog, closeDialog, toast } from '../ui.svelte.ts';
import { teamOwnerKey, isTeamKey } from '../../lib/team.ts';
import type { ActionPlan } from './prompts.ts';
import { holding, cancelHold, HOLD_CANCELLED } from '../../lib/transport.ts';
import { PLATFORM, draftAuthors, type Access } from '../../lib/session.svelte.ts';
import { fact, factNow, onLand } from '../data/fact.svelte.ts';
import { OP_VERB, actOf } from '../data/flows/ops.ts';
import { actorWord } from '../../lib/format.ts';
import { builderHref, type BuilderOrigin } from './doors.ts';

// said: what the action became when that differs from the plan's done (a publish that waits for a second signature)
export type Done = { receipt?: string; undo?: () => Promise<unknown>; said?: string };
export const actions: { plan: (id: string) => Promise<ActionPlan | null>; confirm: (id: string) => Promise<Done> } = {
  plan: async () => null,
  confirm: async () => { throw new Error('this action is not available on this dashboard yet'); },
};

export async function actionSpec(id: string): Promise<ActionPlan> {
  // an action no data layer plans is titled in words, never by its raw id (approve:<namespace>/<name>)
  // its owner is the platform's: nothing is planned, so it is asked of the platform team, never of nobody
  return (await actions.plan(id)) ?? { title: 'Pacto has no plan for this action', owner: PLATFORM, plan: [], impact: '', why: 'Pacto read nothing that plans it, so nothing is asked. Open it from Delivery, where Pacto reads it.', signed: false, done: 'Done' };
}

// R17-05 (RC85): the confirm asks the very permission its opener asked (ref, phase, by: the control's data-act-ref and state),
// so a Confirm can never read another owner than the button that opened it (the raise plan named its floor's owners, none
// for pay-agent, and Confirm read "Pacto has not read which team owns it" under a header that names the owner)
export async function openAct(id: string, ref: ObjRef | null = null, state: OpState = {}) {
  try { openDialog({ kind: 'act', id, plan: await actionSpec(id), ...(ref ? { ref, phase: state.phase, by: state.by } : {}) }); } catch (e) { toast(`Could not plan ${id}: ${(e as Error).message}`, 6000); }
}

// windowed: a write with an Undo window (cold test 13 B1). It is sent at once and the server holds it for the window
// (lib/transport.ts holding, dashboard.Holding), so moving to another page, reloading or closing the tab loses nothing
// and needs no flush. Undo inside the window cancels it on the server (undoHeld puts back what the page showed early);
// Undo after it asks undoWritten to take the written action back. Every action of the app with an Undo is written this
// way, whichever page proposes it (Approve, Restore, a rollback, a raise, a discard, the ladder's confirm).
export const WINDOW = 10000;
const cancelled = (e: unknown) => (e as { code?: string })?.code === HOLD_CANCELLED;
export function windowed<R>(write: () => Promise<R>, o: { undoWritten?: (r: R) => Promise<unknown>; undoHeld?: () => void; done?: (r: R) => void; fail?: (e: Error) => void } = {}): Done {
  let idOf!: (id: string | null) => void;
  const hold = new Promise<string | null>((r) => (idOf = r));
  const mine = (id: string) => idOf(id);
  holding.next = mine;
  let written: Promise<R>;
  try { written = write(); } catch (e) { written = Promise.reject(e); }
  // a write that sent nothing held (refused before its request, a static export) frees the hook for the next one
  const settle = () => { if (holding.next === mine) holding.next = null; idOf(null); };
  // cold test 13 C10: once it is written every count reads again (the Home badge from the one to-do selector), never at the next poll
  const d: Done = { undo: async () => {
    const id = await hold;
    if (id && await cancelHold(id)) { o.undoHeld?.(); return; }
    if (o.undoWritten) await o.undoWritten(await written);
  } };
  // R6-01 (RC02): a write refused before or as it is sent takes its "being sent" toast with it, so the refusal is the one
  // thing said, never dropped behind an Undo for something that will not run
  // a caller with no fail of its own still says the refusal (R6-01, R6-11): in words, with the link it carries (the request
  // already waiting), never dropped
  written.then((r) => { settle(); o.done?.(r); window.dispatchEvent(new Event('pacto:refresh')); }, (e: Error & { href?: string }) => { settle(); if (undoFn === d.undo) { clearTimeout(actT); ui.act = null; undoFn = undefined; } if (cancelled(e)) return; if (o.fail) o.fail(e); else toast(e.message, e.href ? { href: e.href, ms: 10_000 } : 10_000); });
  return d;
}

let undoFn: Done['undo'];
let actT: ReturnType<typeof setTimeout> | undefined;
export async function confirmAct(id: string, sp: ActionPlan) {
  closeDialog();
  let d: Done;
  try { d = await actions.confirm(id); } catch (e) { toast(`Not done: ${(e as Error).message}`, 6000); return; }
  const done = d.said ?? sp.done;
  // the toast adds the window sentence itself (ToastAct)
  // R4-19 (RC51): inside the Undo window the toast says what will happen (the plan's title, imperative), never the done
  // words; the done words come once it is sent, with the server's receipt
  if (d.undo) toastAct(pendingWords(sp.title), id, { ...d, receipt: d.receipt ? `${done}. ${d.receipt}` : done });
  else toast(d.receipt ? `${done}. ${d.receipt}` : done, 4000);
}
// pendingWords: a plan's title as what will happen ("Approve: orders 1.2.0 to prod" → "Approve orders 1.2.0 to prod")
export const pendingWords = (title: string) => title.replace(/^([A-Z][a-z]+(?: [a-z]+)?): /, '$1 ');
// The toast of an action just done, with Undo for 10 seconds; then the receipt the server gave, if any.
export function toastAct(msg: string, id: string, d: Done = {}) {
  undoFn = d.undo; ui.act = { msg, id }; clearTimeout(actT);
  actT = setTimeout(() => { ui.act = null; undoFn = undefined; if (d.receipt) toast(d.receipt, 4000); }, 10000);
}
export async function undoAct() {
  const f = undoFn; clearTimeout(actT); ui.act = null; undoFn = undefined; if (!f) return;
  try { await f(); toast('Undone: nothing was signed'); } catch (e) { toast(`Could not undo: ${(e as Error).message}`, 6000); }
}

// Every data-act button on the page opens its confirm dialog. Returns the uninstaller.
export function installActing() {
  const onclick = (e: MouseEvent) => { const a = (e.target as Element).closest<HTMLElement>('[data-act]'); if (!a) return; e.preventDefault(); e.stopPropagation(); if (a.getAttribute('aria-busy') === 'true') return;
    // the plan reads before its dialog opens: the button says it is working at once, and a second press waits
    a.setAttribute('aria-busy', 'true'); void openAct(a.dataset.act!, (a.dataset.actRef || null) as ObjRef | null, { phase: a.dataset.actPhase, by: a.dataset.actBy }).finally(() => a.removeAttribute('aria-busy')); };
  document.addEventListener('click', onclick);
  // R10 R9-05 (RC02): every data-act control on any page is decided before it is pressed, from the one permission result
  let queued = false;
  const o = new MutationObserver(() => { if (queued) return; queued = true; queueMicrotask(() => { queued = false; guardActs(document); }); });
  o.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-act', 'data-act-ref'] });
  guardActs(document);
  // a permission answer that lands (person.may) decides the controls again, as a DOM change does
  const off = onLand(() => { if (queued) return; queued = true; queueMicrotask(() => { queued = false; guardActs(document); }); });
  return () => { document.removeEventListener('click', onclick); o.disconnect(); off(); };
}

// guardActs (R10 R9-05, RC02): a data-act control a person may not use is disabled before it is pressed, its reason as its
// title (actMay: view-only people, agents on a decision); one the person may use again is given back. data-act-ref names
// the object it acts on (an ObjRef), whose owner the server reads. Acts draws the reason and the ask beside its own buttons; this
// covers every other data-act control of every lane, so no confirm opens only to refuse.
// ponytail: a title, not a reason node, on raw data-act buttons (inserting DOM into Svelte blocks breaks them); Acts and
// Act draw the visible reason and ask
export function guardActs(root: ParentNode): number {
  let n = 0;
  for (const b of root.querySelectorAll<HTMLButtonElement>('button[data-act]')) {
    // R10-14: data-act-phase and data-act-by name the object's state, so an operation that does not apply to it is hidden
    const m = actMay(b.dataset.act!, (b.dataset.actRef || null) as ObjRef | null, { phase: b.dataset.actPhase, by: b.dataset.actBy });
    const hidden = m.may === 'refused' && !!m.hidden;
    if (hidden !== b.hidden) b.hidden = hidden;
    if (m.may !== 'allowed') {
      if (!b.disabled) { b.disabled = true; n++; }
      b.dataset.actGuard = m.may === 'loading' ? 'loading' : m.ask || 'denied';
      if (m.may === 'loading') b.setAttribute('aria-busy', 'true'); else b.removeAttribute('aria-busy');
      b.title = m.why;
    } else if (b.dataset.actGuard) { if (b.dataset.actGuard === 'loading') b.removeAttribute('aria-busy'); b.disabled = false; delete b.dataset.actGuard; b.removeAttribute('title'); }
  }
  return n;
}

// ── may(): the one permission result per person, object and action (unified audit round 3, M2, RC02) ──
// Every action control (Act, ActionConfirm), WhoCan, ChangeFlow, the Create and New service doors, to-dos and decision
// sentences read it, so a denied action is disabled or hidden up front, says who can act and offers a working ask:
//   draft           the person's change goes to the owning team as a draft they review (a person on another team, or an agent)
//   access-request  the person may not change it at all (view-only): WhoCan's ask names a member and drafts the request
//   contact         the action takes no draft (a decision, an operation): the owning team is contacted
// who: the team that may act; WhoCan names its members. The rule is the server's: pkg/facts MayOf, served as the fact
// person.may (object <owner>|<verb>), which this module only reads and words; it decides nothing from the session.
// Verb: what an action does to its object. 'local' acts on the page alone (a form step, a plan, a copy): no permission.
// request: ask the owning team to run an operation they decide (a restore or a backup of another team's data box: the
// operation is held for its owners, cold test r7 B1), which anyone who may act may ask and a view-only person or an agent may not
// withdraw (R12-10): a draft is withdrawn by who proposed it (the control's data-act-by), never by its object's owning team
export const VERBS = ['publish', 'edit', 'own', 'declare', 'create', 'decide', 'operate', 'request', 'grant', 'remove', 'withdraw', 'local'] as const;
export type Verb = (typeof VERBS)[number];
// Want: an action on an object, by the team that owns it (empty, null or undefined when Pacto reads no owner: noOwner), or by
// the object itself (ref, R13-01: the server reads its owner, so the page computes none; ref wins over owner)
export type Want = { owner?: string | null | undefined; ref?: ObjRef; verb: Verb; what?: string } | 'local';
// ── ObjRef (R13-01, RC85): the object an action is on, by reference, never by a caller-computed owner ──
// kind:name (service:orders, external:stripe, stage:orders/prod, databox:orders/database, offering:postgresql, cluster:eu),
// team:<name> for what a named team owns (PLATFORM_REF), mine for something new the reader makes. The server reads the
// object's owner (pkg/facts ObjectOwner, served as object.owner and inside person.may), once, and keeps it: every guard,
// reason, header and "Who publishes" line reads that one answer. An object nobody owns is a known value: claimable.
// a template type, so a caller-computed owner string (svc?.team ?? '') does not type-check where a reference goes
export type ObjRef = `${string}:${string}` | 'mine';
export const objRef = (kind: string, name: string): ObjRef => `${kind}:${name}`;
// teamRef: what a team a served record names owns (a decision's deciders, a platform object): never a page's own guess
export const teamRef = (team: string | null | undefined): ObjRef | null => (team ? teamOwnerKey(team) : null);
export const PLATFORM_REF: ObjRef = teamOwnerKey('platform');
export const MINE: ObjRef = 'mine';
// refWhat: the object a reference names, in words (its name), for a reason that names its object
const refWhat = (ref: ObjRef): string => (ref === MINE || isTeamKey(ref) ? 'it' : ref.slice(ref.indexOf(':') + 1).split('/')[0] || 'it');
// refKey: the person.may owner part for a reference ('' when the page names no object: the no-owner rule)
const refKey = (ref: ObjRef | null | undefined): string => (ref ? `@${ref}` : '');
// hidden (R10-14): the operation does not apply to the object's state (Re-approve on a cluster already available, Withdraw
// on a change Pacto proposed): its control is not drawn at all, for everyone, rather than disabled
// loading (R12-01, RC85): the served answer has not landed yet (only before its first answer: the facts client keeps the last
// one through every refresh). A loading control is busy, never refused: it says once what it reads, never view-only or no owner
// May (RC85): a union with no boolean, so no caller can read "not allowed yet" as a refusal: loading is its own state, which
// a control shows as busy (never hidden, never refused, never offering Withdraw); refused carries why and the ask.
// who: the team that may act. The discriminant is m.may (loading, allowed or refused), so reading it is reading the served
// answer, never a state re-derived client-side. tsc fails any .allowed read, and acting.allowed.arch.test.ts fails one on a
// permission answer anywhere outside this module.
export type Ask = '' | 'draft' | 'access-request' | 'contact';
export type May =
  // unknown: Pacto could not get the answer this time (an engine starting again, a read that failed): still loading, never
  // a refusal, and a link (Act with href) still opens its page, whose own action reads the answer (R14-01)
  | { may: 'loading'; why: string; who: string; unknown?: true }
  | { may: 'allowed'; why: ''; who: string }
  | { may: 'refused'; why: string; who: string; ask: Ask; hidden?: boolean };
// when (RC85): the one way a caller reads a permission answer (a May, or WhoCan's Access): a value or a handler for every
// state, so tsc fails a caller that leaves one out and no caller collapses loading into refused (an ask drawn, a form read
// only, a command dropped) or into allowed. acting.when.arch.test.ts fails any m.may compared or switched on outside here.
// A handler receives the answer narrowed to its state (refused: its why and ask).
type Arm<M, K> = ((m: Extract<M, { may: K }>) => unknown) | string | number | boolean | null | undefined | object;
type Out<H> = { [K in keyof H]: H[K] extends (m: never) => infer T ? T : H[K] }[keyof H];
export function when<M extends { may: string }, const H extends { [K in M['may']]: Arm<M, K> }>(m: M, h: H): Out<H> {
  const v = (h as Record<string, unknown>)[m.may];
  return (typeof v === 'function' ? (v as (m: M) => unknown)(m) : v) as Out<H>;
}
// door (RC85, R14-01): whether a way into a page or a dialog that reads the answer again before it acts (Edit in Build, Add
// data, a palette command, Emergency access) is offered: while the answer loads it is (what it opens is busy until it
// lands), never once it is refused
export const door = (m: May): boolean => when(m, { loading: true, allowed: true, refused: false });
// draftTo: the team a refused change goes to as a draft they review ('' when it is allowed, loading or not a draft's)
export const draftTo = (m: May): string => when(m, { loading: '', allowed: '', refused: (r) => (r.ask === 'draft' ? r.who : '') });
// viewOnlyFor: the answer refuses a view-only person, who reads the access request (never true while it loads)
export const viewOnlyFor = (m: May): boolean => m.may === 'refused' && m.ask === 'access-request';
const ALLOWED = (who = ''): May => ({ may: 'allowed', why: '', who });
const refused = (why: string, who: string, ask: Ask, hidden?: boolean): May => (hidden ? { may: 'refused', why, who, ask, hidden } : { may: 'refused', why, who, ask });
export const UNOWNED_WHY = (what: string) => `No team owns ${what} yet: a person on a team takes ownership of it first, then acts on it.`;
export const NO_OWNER_WHY = 'Pacto has not read which team owns it, so who may act on it is unknown: nothing is offered until it does.';
// READING: the one loading reason, naming the object it is about (R12-01: never "who you are" twice, never unnamed)
const READING = (what: string) => `Pacto is still reading who may act on ${what}.`;
// Served: the server's answer for one owner and verb (facts.May): allowed, the ask, the team that may act and the reason's
// kind (change, view, propose, agent, noowner or request); null while it is read, unknown when Pacto cannot tell
type Served = { allowed: boolean; ask: Ask; who: string; why: string; na: string } | null | 'unknown';
// __pactoTestMay: the unit run's stand-in for the server (src/test-may.ts, held to pkg/facts MayOf by the golden
// TestPersonMayGolden writes); the app never sets it, so it always reads the served fact
type MayHook = (owner: string, verb: string, object: string) => string | null | undefined;
// st: an operation on an object in a state (its id, the state word and who proposed it): the server's answer then also says
// why the operation does not apply to that state at all (na, pkg/facts Applies; convergence round 4, item 13, RC02)
function served(owner: string, verb: Verb, st?: { op: string } & OpState): Served {
  const hook = (globalThis as { __pactoTestMay?: MayHook }).__pactoTestMay;
  const tail = st ? `|${st.phase ?? ''}|${st.by ?? ''}` : '', object = tail && tail !== '||' ? `${owner}|${verb}|${st!.op}${tail}` : `${owner}|${verb}`;
  let row: FactRow | string | null | undefined;
  if (hook) row = hook(owner, verb, object);
  else { const f = fact('person.may', { object }); row = f.state === 'loading' ? null : f.state === 'known' ? f.rows[0] : undefined; }
  if (row === null) return null;
  if (row === undefined) return 'unknown';
  const m = mayOfRow(row);
  return { ...m, ask: m.ask as Ask };
}
// mayOf: a served answer in words, for the action want names (what: the object, in words)
export function mayOf(a: Served, want: Exclude<Want, 'local'>): May {
  const who = want.owner ?? '', what = want.what || 'it';
  // R14-01 (RC85): an answer Pacto has not got yet, or could not get this time (an engine starting again, a read that
  // failed), is loading: the control is busy and says once what it reads, never a refusal, view-only or "nothing offered"
  if (a === null) return { may: 'loading', why: READING(what), who };
  if (a === 'unknown') return { may: 'loading', why: READING(what), who, unknown: true };
  if (a.allowed) return ALLOWED(a.who);
  // a removal (Delete, Remove, Retire, Deprecate: verb remove) is offered only to a person the server allows: refused, it
  // is not drawn at all, and the page's owner line asks instead (destructive.hidden.test.ts)
  const r = (why: string, ask: Ask = a.ask, w = a.who) => refused(why, w, ask, want.verb === 'remove');
  switch (a.why) {
    case 'noowner': return r(NO_OWNER_WHY);
    // R13-01: an object Pacto read nobody owns: a person on a team claims it first; never "unknown who may act"
    case 'unowned': return r(UNOWNED_WHY(what));
    // who proposed it in words (an agent's service account reads as the agent, never system:serviceaccount:...)
    case 'author': return r(a.who ? `Only ${actorWord(a.who)}, who proposed it, can withdraw ${what}.` : `Only the person who proposed it can withdraw ${what}.`, '', '');
    // a draft an agent proposed: the team that owns its target withdraws it (pkg/facts MayWithdraw)
    case 'agentdraft': return r(a.who ? `An agent proposed this draft, so team ${a.who}, which owns ${what}, withdraws it.` : `An agent proposed this draft, so the team that owns ${what} withdraws it.`, '');
    // R17-04 (RC02): what the reader would make new (MINE) is anyone's on a team, never only the team "mine" falls back to
    // for a person on none (team platform), so a view-only reader never reads that only platform may plan a change
    case 'view': return r(want.ref === MINE ? `You have view-only access: a person on a team can ${want.verb} ${what}.` : a.who ? `You have view-only access: team ${a.who} can ${want.verb} ${what}.` : `You have view-only access: a person on the owning team can ${want.verb} ${what}.`);
  }
  const agent = a.why === 'agent';
  // R17-04 (RC02): a refused control is disabled, so its reason never says a change goes anywhere (the Build gate's Remove
  // and the add-cluster "I ran it" read "your change goes to them as a draft" while nothing could be sent): the ask beside it
  // (WhoCan: Ask a person or open the team) is the way forward; a control that does send the draft is the enabled propose
  // path (kit/propose.ts), never a refusal
  if (a.ask === 'draft') return r(agent ? 'Agents propose changes; a person publishes them.' : `Only team ${a.who} can ${want.verb} ${what}.`);
  return r(agent ? 'Agents propose; a person decides.' : `Only team ${a.who} can ${want.verb === 'decide' ? 'decide' : 'operate'} ${what}.`);
}
// ownWant: an action on the reader's own team's objects (a new service, a request on one of their services, a declaration
// they own), asked of their team, else of team platform: a view-only person is denied it like any write (r4-act-viewonly).
// R13-01: asked by reference (MINE), so the server names the team from the person, never from the Showing filter
export const ownWant = (verb: Verb, what: string): Want => ({ ref: MINE, verb, what });
// mineTeam: the team that owns what the reader makes new, as the server reads "mine" (pkg/facts ObjectOwner, served as
// object.owner): their first team, else team platform; undefined while it is read or when Pacto cannot tell (never '', which
// a caller would read as no team). A Want is a reference (ownWant), never an owner to read back: a page that needs the team
// itself (a new service's owner) reads it here
export const mineTeam = (): string | undefined => { const f = fact('object.owner', { object: MINE }); return f.state === 'known' ? (f.rows[0] ? rowText(f.rows[0]) : '') : undefined; };
export const may = (want: Want): May => (want === 'local' ? ALLOWED() : mayOf(served(want.ref ? refKey(want.ref) : want.owner ?? '', want.verb), { ...want, what: want.what || (want.ref ? refWhat(want.ref) : '') }));
// accessNow: the reader's access to what owner owns (change, view or none, with who may and why), for WhoCan's ask
export function accessNow(owner: string): Access {
  const a = served(owner, 'publish'), who = a && a !== 'unknown' ? a.who || owner : owner;
  if (a === null || a === 'unknown') return { may: 'loading', why: READING('it'), who };
  if (a.allowed) return { may: 'change', why: '', who };
  if (a.why === 'view') return { may: 'view', why: `You have view-only access. Team ${who} changes it: ask them.`, who };
  return { may: 'propose', why: a.why === 'agent' ? 'Agents propose changes; a person publishes them.' : `Only team ${who} changes it: your change goes to them as a draft they review.`, who };
}
// mayNow: may() for a reader that decides once (the palette's commands, a loader): it waits for the served answer first, so
// a decision taken while person.may loads is never read as a refusal (R12-01)
export async function mayNow(want: Want): Promise<May> {
  if (want !== 'local' && !(globalThis as { __pactoTestMay?: MayHook }).__pactoTestMay) await factNow('person.may', { object: `${want.ref ? refKey(want.ref) : want.owner ?? ''}|${want.verb}` }).catch(() => null);
  return may(want);
}
// wantOf: the action a confirm dialog's id names (approve:<ns>/<name> decides, draft-publish:<id> publishes, op:<verb>:<svc>
// operates), on the owner its plan names
// R10 R9-05: a registered action whose plan names no owner is still asked (owner '': view-only people are denied it); only
// an id no registry names is local
// confirmWant: what a confirm dialog's Confirm asks: the opener's own object when it named one (openAct's ref), else the owner
// its plan names (an action opened from no control: the palette, a discard the page asks for itself)
export function confirmWant(id: string, plan: { owner?: string | null }, ref?: ObjRef | null, state: OpState = {}): Want | { act: string; ref: ObjRef; phase?: string; by?: string } {
  return ref ? { act: id, ref, phase: state.phase, by: state.by } : wantOf(id, plan);
}
export function wantOf(id: string, plan: { owner?: string | null }): Want {
  const spec = actOf(id);
  if (!spec && !plan.owner) return 'local';
  return { owner: plan.owner ?? '', verb: spec?.verb ?? 'publish' };
}
// actMay: the one permission result of a data-act control, before its dialog opens (ref: the object it acts on, whose
// owner the server reads; R13-01). Acts and the acting guard render from it, so no confirm opens for a person it would refuse.
// R11-16 (RC02): one answer per person and object needs the object's owner. On a shared dashboard, where people's access
// differs by team, a registered action whose owner the page does not name is not offered to anyone who may act at all: a
// restricted person is never handed an enabled control the server would refuse (a view-only person still reads their own
// denial and ask). A local dashboard acts as the one person running it, who may change everything.
export function actMay(id: string, ref: ObjRef | null | undefined, state: OpState = {}): May {
  const spec = actOf(id);
  if (!spec && !ref) return ALLOWED();
  const verb: Verb = spec?.verb ?? 'publish', key = refKey(ref), w: Exclude<Want, 'local'> = { ref: ref ?? undefined, verb, what: ref ? refWhat(ref) : '' };
  const na = naOf(key, verb, id, state);
  if (na) return refused(na, '', '', true);
  // withdraw is asked with its author (state.by), the one answer pkg/facts gives per person and draft (R12-10)
  if (verb === 'withdraw') return mayOf(served(key, 'withdraw', { op: id, ...state, by: state.by || draftAuthors.get(id.slice(id.indexOf(':') + 1)) || '' }), w);
  return mayOf(served(key, verb), w);
}
// mayAsk: the person.may object a control's permission is asked by (<owner part>|<verb>), '' for a local step; Act draws
// it as data-may-ask, so the behavioural detector (e2e-functional/fact-divergence.mjs) reads the served answer for the very
// object the control asked about and holds the control's state to it
export function mayAsk(a: Want | { act: string; ref: ObjRef | null | undefined } | { op: string; ref: ObjRef | null | undefined }): string {
  if (a === 'local') return '';
  if ('act' in a) { const spec = actOf(a.act); return !spec && !a.ref ? '' : `${refKey(a.ref)}|${spec?.verb ?? 'publish'}`; }
  if ('op' in a) return `${refKey(a.ref)}|${OP_VERB[a.op] ?? 'operate'}`;
  return `${a.ref ? refKey(a.ref) : a.owner ?? ''}|${a.verb}`;
}
// naOf: the server's word on whether an operation applies to its object's state ('' when it does, or no state is named)
const naOf = (owner: string, verb: Verb, op: string, state: OpState): string => { const a = served(owner, verb, { op, ...state }); return a && a !== 'unknown' ? a.na : ''; };

// mayWithdraw: the one author rule for withdrawing a draft (pkg/facts MayWithdraw, R12-10 extended): by, who proposed it
// (agent:<name> for a draft an agent proposed), withdraws it, and a draft an agent proposed also by the team that owns
// target, the object it changes (its reference, or the owning team)
export const mayWithdraw = (target: { ref?: ObjRef | null; owner?: string }, by: string, what = ''): May =>
  mayOf(served(target.ref ? refKey(target.ref) : target.owner ?? '', 'withdraw', { op: 'withdraw', by }), { owner: target.owner ?? '', verb: 'withdraw', what: what || (target.ref ? refWhat(target.ref) : '') });

// ── canAct(): the one permission per person, object and operation (unified audit round 6, R6-01, RC02) ──
// OP_VERB names the verb of every write operation (data/write.ts WRITE) and every Stage operation (data/stageOps.ts DAY2);
// acting.canact.test.ts fails an operation of either registry missing here, so a new one cannot skip the check. Every
// surface that offers an operation (a banner link, a ?op= route, a header button, the dialog, its toast and done words)
// reads canAct before the flow opens: a denied person gets no enabled control and nothing is sent.
// R9 M-F2: the verbs live in the one operation registry (data/flows/ops.ts OPS), which every surface reads
export { OP_VERB };
// ref (R13-01, RC85): the object the operation is on; the server reads its owner, so no caller passes one and no caller
// says "reading" for it: the one answer is loading until it first lands, then kept through every refresh
// off (R9-05): why the object's state turns the operation off for everyone ('' when it applies: emergency access while
// the setting is off, Restore with no backup): the permission comes first, so a person who may not act still reads who
// can; one who may reads the state, and the control is disabled either way
// refused (R11-16): the server's own answer for this person on this object (the hub's review of who approves members), which
// the result carries like any refusal, so no page passes it around the permission as its own reason
export function canAct(ref: ObjRef | null | undefined, op: string, what = '', o: { off?: string; refused?: string; state?: OpState } = {}): May {
  // R10-14: applicability comes before the permission: an operation the object's state does not take is hidden for everyone
  const na = naOf(refKey(ref), OP_VERB[op] ?? 'operate', op, o.state ?? {});
  if (na) return refused(na, '', '', true);
  // withdraw is the draft author's (state.by, R12-10), whichever team owns the object
  const verb = OP_VERB[op] ?? 'operate', a = verb === 'withdraw' ? served(refKey(ref), verb, { op, ...o.state, by: o.state?.by ?? '' }) : served(refKey(ref), verb);
  const m = mayOf(a, { owner: '', verb, what: what || (ref ? refWhat(ref) : '') });
  // while the permission loads, a state that turns the operation off for everyone is said at once (it refuses nobody in particular)
  if (m.may === 'loading' && o.off) return refused(o.off, '', '');
  if (m.may === 'allowed' && o.refused) return refused(o.refused, m.who, 'contact');
  return m.may === 'allowed' && o.off ? refused(o.off, m.who, '') : m;
}

// ── applicability (R10-14, RC02): whether an operation applies to its object's state at all ──
// phase: the object's state word as the server reads it (a cluster's Available, an operation's Held); by: who proposed it
// ('pacto' for a change Pacto proposed itself). The server answers it with the permission (person.may's na, pkg/facts
// Applies; convergence round 4, item 13): an operation that does not apply is hidden for everyone, so a cluster already
// available offers no Re-approve and a change Pacto proposed offers no Withdraw. No client table decides it.
export type OpState = { phase?: string; by?: string };

// ── the permission answers the builder and the flows ask (R10-14: folded here from data/builder/perm.ts and
// data/flows/perm.ts, which only re-export them, so one module decides every permission) ──
// '\u0000' names no team: a person on a shared dashboard changes it only with a team, a local one always may
const NOBODY = '\u0000';
// mayDraft: whether the person may draw changes to what owner owns at all (the service builder): one who publishes, or one
// whose change goes to the owning team as a draft; never an agent (agents propose through their own tools; a person draws
// here) nor a view-only person, who reads the access request
export function mayDraft(owner: string | null | undefined, what = 'it'): May {
  const m = may({ owner, verb: 'edit', what });
  const a = served(owner ?? '', 'edit');
  if (a && a !== 'unknown' && a.why === 'agent') return refused(`Agents propose changes; a person changes ${what}.`, m.who, '');
  return m.may === 'refused' && m.ask === 'draft' ? ALLOWED(m.who) : m;
}
// mayNew: mayDraft for a new object of the reader's own (ownWant, asked of MINE): an agent proposes, a draft is allowed
export function mayNew(verb: Verb, what: string): May {
  const m = may({ ref: MINE, verb, what });
  const a = served(refKey(MINE), verb);
  if (a && a !== 'unknown' && a.why === 'agent') return refused(`Agents propose changes; a person changes ${what}.`, m.who, '');
  return m.may === 'refused' && m.ask === 'draft' ? ALLOWED(m.who) : m;
}
// isViewOnly: the person changes nothing anywhere (no team). R12-01: while the answer loads it is false, never view-only: a
// loading person is not refused (every control is still guarded by may(), which reads loading as busy)
// R14-01 (RC85): only the server's own "view" answer is view-only; an unknown answer (an empty or failed read) is loading
export const isViewOnly = (): boolean => { const a = served(NOBODY, 'publish'); return a !== null && a !== 'unknown' && a.why === 'view'; };
// writeDoor (R16, RC02): the action of a way into a Review and publish (a wizard's next step, a draft's Accept, ChangeFlow's
// Review): a view-only person reads the one permission answer for what it would publish (refused, with who can and the
// ask, data-may-ask), while anyone else walks through, since what they may not publish goes to its owner as a draft the
// review itself words. Every control worded as a write renders through Act with an action (acting.controls.arch.test.ts).
export const writeDoor = (w: Want): Want => (isViewOnly() ? w : 'local');
// viewOnlyNow: isViewOnly once the served answer has landed, for an async reader that decides once (data/attention): read
// before it lands, isViewOnly says view-only, and a person who may act read as view-only until the next snapshot
export const viewOnlyNow = async (): Promise<boolean> => {
  if (!(globalThis as { __pactoTestMay?: MayHook }).__pactoTestMay) await factNow('person.may', { object: `${NOBODY}|publish` }).catch(() => null);
  return isViewOnly();
};
// blockedWhy: why the person may not change the object ref names, in words ('' when they may): every disabled editor says it
export const blockedWhy = (ref: ObjRef | null, what = ''): string => canAct(ref, 'blockPublish', what).why;
// editDoor (R10-08, RC25), beside the one permission answer it reads so the door words (kit/doors.ts) import no runtime
// state:: a page's door into the builder for its object, from the one permission answer (kit/acting
// may): Change when the person may publish, Propose a change when their change goes to the owning team as a draft (the
// page promises drafts, so the door shows), none for a view-only person or an agent. RC85: while the answer loads the door
// stays, busy (the Act around it reads the same loading answer), so a door never blinks out and back
export function editDoor(svc: string, m: May, origin?: BuilderOrigin): { label: 'Change' | 'Propose a change'; href: string; busy?: true } | null {
  if (!svc) return null;
  const href = builderHref({ svc }, origin);
  return when(m, { loading: { label: 'Change', href, busy: true }, allowed: { label: 'Change', href }, refused: (r) => (r.ask === 'draft' ? { label: 'Propose a change' as const, href } : null) });
}
