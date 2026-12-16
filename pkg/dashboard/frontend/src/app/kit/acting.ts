// The "acting safely" (#600, phase M2): an action button (data-act) opens a confirm dialog with the
// plan and its impact; confirming writes it, with the signed-in person's identity, and a toast offers Undo until it is
// signed. The plan, the write and the undo are the data layer's (delivery plan, decide and cancel, block plan and
// publish); the kit only asks and shows. Nothing is done client-side: until the data layer answers, the plan is empty
// and confirming says it cannot be done here.
import { ui, openDialog, closeDialog, toast } from '../ui.svelte.ts';
import type { ActionPlan } from './prompts.ts';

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

// windowed: a write the undo window holds back. It runs once the window ends; Undo inside it writes nothing, and Undo after
// it asks undoWritten to take it back. Every decision of the app is written this way, whichever page proposes it.
export const WINDOW = 10000;
export function windowed<R>(write: () => Promise<R>, o: { undoWritten?: (r: R) => Promise<unknown>; done?: (r: R) => void; fail?: (e: Error) => void } = {}): Done {
  let undone = false, written: Promise<R> | null = null;
  const t = setTimeout(() => { if (undone) return; written = write(); written.then((r) => o.done?.(r), (e: Error) => o.fail?.(e)); }, WINDOW);
  return { undo: async () => { undone = true; clearTimeout(t); if (written && o.undoWritten) await o.undoWritten(await written); } };
}

let undoFn: Done['undo'];
let actT: ReturnType<typeof setTimeout> | undefined;
export async function confirmAct(id: string, sp: ActionPlan) {
  closeDialog();
  let d: Done;
  try { d = await actions.confirm(id); } catch (e) { toast(`Not done: ${(e as Error).message}`, 6000); return; }
  const done = d.said ?? sp.done;
  // a decision that says when it starts ('Approved by Alice, starting in 10 s') needs no second clock
  if (d.undo) toastAct(/ in 10 s$/.test(done) ? done : `${done}. Signing in 10 s.`, id, d);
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
