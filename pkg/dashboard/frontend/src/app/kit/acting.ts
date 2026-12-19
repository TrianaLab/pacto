// The "acting safely" (#600, phase M2): an action button (data-act) opens a confirm dialog with the
// plan and its impact; confirming writes it, with the signed-in person's identity, and a toast offers Undo until it is
// signed. The plan, the write and the undo are the data layer's (delivery plan, decide and cancel, block plan and
// publish); the kit only asks and shows. Nothing is done client-side: until the data layer answers, the plan is empty
// and confirming says it cannot be done here.
import { ui, openDialog, closeDialog, toast } from '../ui.svelte.ts';
import type { ActionPlan } from './prompts.ts';
import { leaving } from '../../lib/transport.ts';

// said: what the action became when that differs from the plan's done (a publish that waits for a second signature)
export type Done = { receipt?: string; undo?: () => Promise<unknown>; said?: string };
export const actions: { plan: (id: string) => Promise<ActionPlan | null>; confirm: (id: string) => Promise<Done> } = {
  plan: async () => null,
  confirm: async () => { throw new Error('this action is not available on this dashboard yet'); },
};

export async function actionSpec(id: string): Promise<ActionPlan> {
  // an action no data layer plans is titled in words, never by its raw id (approve:<namespace>/<name>)
  return (await actions.plan(id)) ?? { title: 'Pacto has no plan for this action', plan: [], impact: '', why: 'Pacto read nothing that plans it, so nothing is asked. Open it from Delivery, where Pacto reads it.', signed: false, done: 'Done' };
}

export async function openAct(id: string) {
  try { openDialog({ kind: 'act', id, plan: await actionSpec(id) }); } catch (e) { toast(`Could not plan ${id}: ${(e as Error).message}`, 6000); }
}

// windowed: a write the undo window holds back. It runs once the window ends; Undo inside it writes nothing (undoHeld puts
// back what the page showed early), and Undo after it asks undoWritten to take it back. Every action of the app with an
// Undo is written this way, whichever page proposes it (Approve, Restore, a rollback, a raise, the ladder's confirm).
// cold test 9 B5: the commit store owns each held write, never the page or its toast. It lives as long as the tab, so
// moving to another page keeps the clock running; leaving the tab (a reload, a new address, closing it) commits every held
// write at once and the browser asks first while they are on their way (commitOnLeave, installed by Frame).
export const WINDOW = 10000;
const held = new Map<number, () => void>();
let seq = 0, inFlight = 0;
// whether a submitted action is still held or on its way: leaving the tab now would lose it unless it commits
export const unsettled = () => held.size + inFlight;
// commitHeld writes every held action now, as if its window ended (a person leaves the tab)
export const commitHeld = () => { for (const fire of [...held.values()]) fire(); };
export function windowed<R>(write: () => Promise<R>, o: { undoWritten?: (r: R) => Promise<unknown>; undoHeld?: () => void; done?: (r: R) => void; fail?: (e: Error) => void } = {}): Done {
  let undone = false, written: Promise<R> | null = null;
  const id = ++seq;
  const fire = () => {
    if (!held.delete(id) || undone) return;
    clearTimeout(t); inFlight++;
    written = write();
    written.then((r) => { inFlight--; o.done?.(r); }, (e: Error) => { inFlight--; o.fail?.(e); });
  };
  held.set(id, fire);
  const t = setTimeout(fire, WINDOW);
  return { undo: async () => {
    undone = true; clearTimeout(t); held.delete(id);
    if (!written) { o.undoHeld?.(); return; }
    if (o.undoWritten) await o.undoWritten(await written);
  } };
}
// commitOnLeave is the browser's beforeunload: every held action is written now, and while any is unsettled the browser
// asks before the tab goes, so a submitted action is never dropped in silence
export function commitOnLeave(e: Pick<Event, 'preventDefault'>): boolean {
  if (!unsettled()) return false;
  leave(); e.preventDefault();
  return true;
}
// commitOnHide is the browser's pagehide (cold test 12 C14): a tab closed with no beforeunload (a closed window, a
// script, a phone that drops the page) still writes every held action, as keepalive requests the browser finishes after
// the page is gone. The same rule covers every write with an Undo window.
export function commitOnHide(): void {
  if (held.size) leave();
}
// leave commits every held write as keepalive requests; a person who stays (who cancels the browser's question) sends
// plain requests again once those are on their way
const leave = () => { leaving.now = true; commitHeld(); setTimeout(() => (leaving.now = false), 0); };

let undoFn: Done['undo'];
let actT: ReturnType<typeof setTimeout> | undefined;
export async function confirmAct(id: string, sp: ActionPlan) {
  closeDialog();
  let d: Done;
  try { d = await actions.confirm(id); } catch (e) { toast(`Not done: ${(e as Error).message}`, 6000); return; }
  const done = d.said ?? sp.done;
  // the toast adds the window sentence itself (ToastAct)
  if (d.undo) toastAct(done, id, d);
  else toast(d.receipt ? `${done}. ${d.receipt}` : done, 4000);
}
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
    a.setAttribute('aria-busy', 'true'); void openAct(a.dataset.act!).finally(() => a.removeAttribute('aria-busy')); };
  document.addEventListener('click', onclick);
  return () => document.removeEventListener('click', onclick);
}
