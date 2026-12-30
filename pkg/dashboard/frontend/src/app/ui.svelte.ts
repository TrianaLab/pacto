// The frame's overlay state: which dialog is open (#dlg-root), whether the palette is open (#search), the toast.
// openDialog/closeDialog/openSearch/closeSearch/toast, as state the Frame renders.
import type { Snippet } from 'svelte';
import type { ActionPlan } from './kit/prompts.ts';
import type { ObjRef } from './kit/acting.ts';
import { sigOf } from './kit/zoom.ts';

export type PromptSpec = { goal: string; text: string; person?: boolean };
export type CodeFile = { name: string; kind: string; text: string; diff?: [string, string][]; nodiff?: boolean };
// read: the files are what Pacto read (a delivery read), not declarations it generates and applies (R6-02)
export type CodeSpec = { title: string; ref: string; digest?: string; cmd: string; mcp: string; files: CodeFile[]; read?: boolean };
// One row of "Agents on this page": a registered MCP tool, what it answers here and its scope.
export type AgentTool = [tool: string, what: string, scope: string];
// state: a short word a result carries beside its kind, such as a published service nothing runs yet (cold test 2, B3)
// signs: running it signs or approves something (a decision waiting for you): never highlighted by default (cold test 11 B1)
// of: the object a part belongs to (a Stage's service), so the object ranks first and is listed with it
export type PaletteItem = { k: string; t: string; s?: string; h: string; mine?: boolean; state?: string; pin?: number; kw?: string; signs?: boolean; of?: string; verb?: string; dec?: boolean };

// a sign-in the host draws itself (SignInDialog): fresh signs the same person in again; done is the publish waiting on it,
// why what it signs ('this removal') and from the control that asked (its dialog or drawer draws the sign-in inside it)
export type SignInReq = { hash: string; fresh: boolean; done?: (ok: boolean) => void; why?: string; from?: Element | null };
export type Dialog =
  | { kind: 'help' }
  | { kind: 'glossary'; term?: string }
  | { kind: 'connect' }
  | { kind: 'agents'; tools: AgentTool[]; page?: PromptSpec }
  | { kind: 'prompt'; spec: PromptSpec }
  | { kind: 'code'; code: CodeSpec; file?: number }
  | { kind: 'act'; id: string; plan: ActionPlan; ref?: ObjRef; phase?: string; by?: string }
  | { kind: 'signin'; req: SignInReq; under: Dialog | null }
  | { kind: 'custom'; label: string; body: Snippet; slide?: boolean };

// act is the toast of an action just confirmed, with its Undo
// drill is true while Home's drill (?drill=) covers the page: the shell behind it is inert, as under a dialog
// tx is what the toast is about (ToastOpt): its link, its button and the state it describes
// signin: a publish's sign-in drawn inside the dialog or drawer (host) whose control asked for it
export const ui = $state<{ dialog: Dialog | null; palette: boolean; drill: boolean; toast: string; tx: ToastOpt; act: { msg: string; id: string } | null; signin: { req: SignInReq; host: HTMLElement } | null }>({ dialog: null, palette: false, drill: false, toast: '', tx: {}, act: null, signin: null });

// The palette's index and its commands: filled by the data layer; the frame only draws and runs them. versions answers
// "name@major" with that service's contract revisions; examples are real names for the no-match hint. query hears every
// keystroke, so the data layer can search the server and add what it finds to items. pending is true from a keystroke
// until that search answered, and failed when it did not answer: the palette never says No match while either holds.
// typed is the query itself, kept here from the moment the palette opens (cold test 11 B1): keys pressed before the palette
// has drawn are buffered into it (Frame), and no load or redraw resets it; enter is an Enter pressed before it drew.
export const palette = $state<{
  items: PaletteItem[];
  query: (q: string) => void;
  run: (h: string) => void;
  versions: (name: string, major: string) => PaletteItem[];
  examples: { service?: string; team?: string; version?: string };
  pending: boolean;
  failed: boolean;
  // R8-10 (RC15): how many objects the last search found in the whole fleet (the server's total), so a list cut short
  // says so ("the first 20 of 9,845")
  total: number;
  // what was typed from the moment the palette opens, before its chunk drew (flow audit B3, cold test 11 B1): the palette
  // starts from it, so no keystroke is lost; enter: an Enter typed before it drew, run once its results settle
  typed: string;
  enter: boolean;
}>({ items: [], query: () => {}, run: () => {}, versions: () => [], examples: {}, pending: false, failed: false, total: 0, typed: '', enter: false });

// Every Agent prompt button on the page, by its data-ap-prev id ("a" copies the focused one's prompt).
export const prompts = new Map<string, PromptSpec>();
let apSeq = 0;
export const apId = () => 'ap' + ++apSeq;

// the opener, its signature (zoom.ts sigOf: a page that redraws under the dialog, a live tick, drops the element itself)
// and where the page was scrolled: closing puts the reader back on the same item at the same place, as a zoom does
let opener: HTMLElement | null = null, openerSig = '', openerY = 0;
const remember = () => {
  if (opener) return;
  opener = document.activeElement as HTMLElement | null; openerSig = sigOf(opener); openerY = scrollY;
};
function restore() {
  // a dialog opened over the closed one (a confirm that opens its result): the first opener waits for that one to close
  if (ui.dialog || ui.palette) return;
  const o0 = opener, sig = openerSig, y = openerY;
  opener = null; openerSig = '';
  const o = o0 && document.contains(o0) ? o0 : sig ? document.querySelector<HTMLElement>(sig) : null;
  // opened from nowhere (a shortcut with nothing focused) or its opener is gone: focus goes to the page, never to <body>
  if (!o || o === document.body) { document.querySelector<HTMLElement>('#main')?.focus({ preventScroll: true }); return; }
  // an item of a closed menu returns focus to the menu's trigger
  const t = o.checkVisibility?.() !== false ? o : (o.closest('.ovm')?.querySelector<HTMLElement>(':scope > button') ?? o.closest('details')?.querySelector<HTMLElement>(':scope > summary') ?? o);
  scrollTo(0, y);
  t.focus({ preventScroll: true });
}

// R12-15 (RC83): a dialog a person typed into never closes silently. Dialog.svelte marks it dirty on input and clean on its
// primary action (a submit, Confirm, Publish); every close (Close, Cancel, Escape, the backdrop: they all reach closeDialog)
// of a dirty dialog asks first, inside the dialog, and closes only on Discard (closeDialog(true)). The one guard for every
// dialog, since every dialog is drawn by Dialog.svelte and closed here.
export const dialogGuard = $state({ dirty: false, asking: false });
export function openDialog(d: Dialog) {
  remember();
  ui.palette = false;
  if (d.kind !== 'signin') { dialogGuard.dirty = false; dialogGuard.asking = false; }
  ui.dialog = d;
}
export function closeDialog(discard = false) {
  if (!ui.dialog) return;
  if (dialogGuard.dirty && !discard) { dialogGuard.asking = true; return; }
  dialogGuard.dirty = false; dialogGuard.asking = false;
  ui.dialog = null;
  queueMicrotask(restore);
}
export function openSearch() {
  remember();
  ui.dialog = null;
  if (!ui.palette) { palette.typed = ''; palette.enter = false; }
  ui.palette = true;
}
// searchFor (V25, RC15): every search input's no-match opens the one palette on what was typed, so a word one list does
// not know is searched everywhere (services, teams, commands, settings and the glossary), never a dead end
export function searchFor(q: string) {
  openSearch();
  palette.typed = q; palette.query(q);
}
export function closeSearch() {
  if (!ui.palette) return;
  ui.palette = false;
  queueMicrotask(restore);
}

// The one toast of the dashboard (cold test 5, C8), in the top bar clear of every page. A toast may link to what it names
// (href), offer one button (act) and say what it is about (about: true while that state holds): it closes as soon as
// that state changes ('Connected' goes when the connection is removed or undone), never outliving what it describes.
// page: the page it was said on (set by toast): a toast with an action belongs to its page and closes when the person
// leaves it (cold test 11 m3: Undo connect followed the person to Delivery and covered its buttons)
export type ToastOpt = { ms?: number; href?: string; act?: [label: string, run: () => void]; about?: () => boolean; page?: string };
let toastT: ReturnType<typeof setTimeout> | undefined;
let bornAt = 0;
export function toast(msg: string, o: number | ToastOpt = {}) {
  // R10-36 (RC-minor): every toast belongs to the page it is said on and clears when the person leaves it; a plain one takes
  // its page once the navigation of the action that said it is done (400 ms), so "Published" said before the move to the
  // published page still shows there, and never follows the person on to another route
  const tx: ToastOpt = { ...(typeof o === 'number' ? { ms: o } : o), page: typeof o === 'object' && o.act ? pathOf() : '' };
  const born = bornAt = Date.now();
  if (!tx.page) setTimeout(() => { if (bornAt === born && ui.toast && !ui.tx.page && typeof location !== 'undefined') ui.tx.page = pathOf(); }, 400);
  ui.act = null;
  ui.toast = msg; ui.tx = tx;
  clearTimeout(toastT);
  // about 5 s with no action (cold test 7 m2). R18-29: a toast with an action (Undo connect) lasts its window, 15 s unless it
  // says, long enough to beat (cold test 6, C13), and closes once the person's next action starts (nextAction)
  toastT = setTimeout(clearToast, tx.ms ?? (tx.act ? 15000 : 5000));
}
// nextAction: a click on a control outside the toast starts the person's next action, which ends a toast's offer (R18-29:
// 'Undo connect' stayed up through the next two steps). The Frame calls it on every click. R4-39/R4-40 (RC63): a plain
// toast ends there too ('Saved the view' lingered over the next step), so one toast and one undo stand at a time; the
// click that said it (the same moment) never ends it.
export function nextAction(target: EventTarget | null) {
  const el = target instanceof Element ? target : null;
  if (!ui.toast || !el || el.closest('#toast') || Date.now() - bornAt < 250) return;
  if (el.closest('button, a[href], [role=button], input[type=submit]')) clearToast();
}
export function clearToast() { clearTimeout(toastT); ui.toast = ''; ui.tx = {}; }
// toastLive: the toast shows while its message stands and what it is about still holds
export const toastLive = () => !!ui.toast && (ui.tx.about?.() ?? true) && (!ui.tx.page || ui.tx.page === (nav.hash.replace(/^#/, '').split('?')[0] || '/'));

// The copy: the clipboard API, else (no permission, an insecure origin) a selected read-only textarea and the
// copy command, so a copy works without clipboard permission.
export async function copyRaw(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const t = document.createElement('textarea'), was = document.activeElement as HTMLElement | null;
    t.value = text; t.setAttribute('readonly', ''); t.style.cssText = 'position:fixed;opacity:0;inset:0';
    // inside the open modal dialog, if any: everything outside a modal is inert, and an inert textarea selects nothing
    (document.activeElement?.closest('dialog[open], [role=dialog]') ?? document.querySelector('dialog[open]') ?? document.body).appendChild(t); t.focus(); t.select();
    let ok = false;
    try { ok = document.execCommand('copy'); } catch { ok = false; }
    t.remove(); was?.focus({ preventScroll: true });
    return ok;
  }
}
// R4-36 (RC57): every copy confirms where the person looks too: the control that copied reads Copied for two seconds
// (data-copied, styles/kit.css), so a copy inside a dialog, which covers the toast, still says it worked
// R7-16 (RC37): a copy confirms once: in place on the control that copied (and to a screen reader through one polite live
// region), else, with no control to mark, in the toast; a failure always says so in the toast
export async function copyText(text: string, msg = 'Prompt copied') {
  const el = document.activeElement instanceof HTMLElement && document.activeElement.closest('button, a, [role=button]') ? document.activeElement : null;
  const ok = await copyRaw(text);
  if (!ok || !el) { toast(ok ? msg : 'Copy failed: open Preview and copy the text'); return; }
  el.setAttribute('data-copied', ''); setTimeout(() => el.removeAttribute('data-copied'), 2000);
  let live = document.getElementById('copy-live');
  if (!live) { live = document.createElement('span'); live.id = 'copy-live'; live.className = 'visually-hidden'; live.setAttribute('aria-live', 'polite'); document.body.append(live); }
  live.textContent = msg;
  // R12-38 (RC-minor): the confirmation is said once and leaves with the mark, never read again on the next page
  setTimeout(() => { if (live.textContent === msg) live.textContent = ''; }, 2000);
}

// The theme (flow audit M1): the person's choice once they made one (saved, or ?theme= in the address, which is saved
// too), else the system's light or dark setting, followed live until they pick. public/host.js applies the same rule
// before first paint.
export const THEME_KEY = 'pacto-theme';
export const themeOf = (saved: string | null, asked: string | null, osDark: boolean): 'light' | 'dark' =>
  asked === 'light' || asked === 'dark' ? asked : saved === 'light' || saved === 'dark' ? saved : osDark ? 'dark' : 'light';

export const pathOf = (hash = location.hash) => hash.replace(/^#/, '').split('?')[0] || '/';
// The address as state: a component that reads the hash query (a listbox's selection, a chip) follows it.
export const nav = $state({ hash: location.hash });
// R12-38 (RC-minor): a copy confirmation belongs to the page it was said on: a new page clears it
addEventListener('hashchange', () => { if (pathOf(nav.hash) !== pathOf()) { const c = document.getElementById('copy-live'); if (c) c.textContent = ''; } nav.hash = location.hash; });
// The tab title (maintainer 2026-12-17 12:45): the page's visible h1 followed by " - Pacto" (Home: "Home - Pacto"), never
// the product name twice. PageHeader sets it from its own h1; the shell calls titleFromPage for a page drawn without one.
export const tabTitle = (h1: string | null | undefined) => { const t = (h1 ?? '').replace(/\s+/g, ' ').trim(); return !t || t === 'Pacto' ? 'Pacto' : `${t} - Pacto`; };
export function titleFromPage() {
  const h = [...document.querySelectorAll<HTMLElement>('#app h1, body > h1')].find((e) => e.checkVisibility?.() ?? true);
  if (h) document.title = tabTitle(h.innerText ?? h.textContent);
}

// The sidebar (#706 4.1): seven entries, mapped to See, Gate and Deliver, in the one order every surface lists them. Frame,
// the shortcuts dialog, views.yaml and the palette read NAV; each label is a glossary dashboard label (kit/names.test.ts).
export type NavGroup = 'See' | 'Gate and deliver' | 'Add and build' | 'Admin';
export const NAV: readonly { route: string; label: string; group: NavGroup }[] = [
  { route: 'home', label: 'Home', group: 'See' },
  { route: 'delivery', label: 'Delivery', group: 'Gate and deliver' },
  { route: 'offerings', label: 'Offerings', group: 'Add and build' },
  { route: 'build', label: 'Build', group: 'Add and build' },
  { route: 'metrics', label: 'Metrics', group: 'Admin' },
  { route: 'audit', label: 'Audit log', group: 'Admin' },
  { route: 'settings', label: 'Settings', group: 'Admin' },
];
// Which sidebar entry a route belongs to: a detail page lights its section (a service, team or person is under Home, a
// Stage under Delivery, a golden path under Offerings; the platform's objects, data sources, clusters and repositories
// included, under Build, whose The platform door links them).
const SECTION_OF: Record<string, string> = {
  services: 'home', teams: 'home', owners: 'home', domains: 'home', externals: 'home', people: 'home', targets: 'home', changes: 'home', vulnerabilities: 'home',
  'golden-paths': 'offerings', interfaces: 'build', adapters: 'build', stages: 'delivery', sources: 'build', clusters: 'build', repositories: 'build',
};
// the sidebar's sections by their key, as the breadcrumb names them: both derive a page's section from navKey
export const SECTION_LABEL: Record<string, string> = Object.fromEntries(NAV.map((n) => [n.route, n.label]));
export function navKey(path: string) {
  const s = path.split('/').filter(Boolean)[0];
  return s ? (SECTION_OF[s] ?? s) : 'home';
}
// routeTitle (R11-35, RC74): a page's title and trail (a part's link is a path: RenderView builds it with hrefFor) from its route record alone, the same in every state (a failed read
// keeps "Decision payments-1-8-0" under Delivery, never "Delivery" over "Delivery"): the object the address names, by the
// noun of its section or of its <section>/<sub> route, else the section
const ROUTE_NOUN: Record<string, string> = { services: 'Service', stages: 'Stage', teams: 'Team', people: 'Person', domains: 'Domain', externals: 'External system', clusters: 'Cluster', offerings: 'Offering', 'golden-paths': 'Golden path', vulnerabilities: 'Vulnerability', targets: 'Target', sources: 'Data source', repositories: 'Repository' };
const ROUTE_SUB_NOUN: Record<string, string> = { 'delivery/decisions': 'Decision', 'build/offer': 'Offering', 'build/golden-paths': 'Golden path', 'offerings/requests': 'Request' };
export function routeTitle(path: string): { title: string; parts: [string, string?][] } {
  const seg = path.split('/').filter(Boolean).map((x) => { try { return decodeURIComponent(x); } catch { return x; } });
  const [a, b, ...rest] = seg, sec = SECTION_LABEL[navKey(path)];
  const sub = a && b ? ROUTE_SUB_NOUN[`${a}/${b}`] : undefined;
  if (sub && rest.length) { const n = rest.at(-1)!; return { title: `${sub} ${n}`, parts: sec ? [[sec, `/${a}`], [n]] : [[n]] }; }
  // R18-11 (RC60): a failed data box page is titled by the box and its service, the trail leads back to that service
  // (never "Service subscriptions data database")
  if (a === 'services' && b && rest[0] === 'data' && rest[1]) return { title: `${rest[1]} of ${b}`, parts: [[b, `/services/${encodeURIComponent(b)}`], [rest[1]]] };
  if (a && b && ROUTE_NOUN[a]) { const n = [b, ...rest].join(' '); return { title: `${ROUTE_NOUN[a]} ${n}`, parts: [[n]] }; }
  return { title: sec ?? 'This page', parts: [] };
}
