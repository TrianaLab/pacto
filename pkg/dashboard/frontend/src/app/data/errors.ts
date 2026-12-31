// How a page words a failed call (frontend-16): one refusal shape for every write path, and one sentence for a read.
import { ApiError } from '../../lib/api.ts';
export { ApiError };

// cli: the next command a refusal names, when it names one; path: the input it is about (the refusal catalog's path),
// which the screen that raised it maps to its own field (round 9, B4 and B6), never to words of its own
// configuration and field: the contract configuration the refusal is about and the key inside its values (R15-fields)
// next: the exact call that clears it, when it names one (a UseNotAllowed's draft on the used service: AskAccess)
export type Refusal = { code: string; message: string; cli?: string; path?: string; configuration?: string; field?: string; next?: { draft?: string; set?: string; service?: string; entry?: string; edit?: string } };
export const NO_ANSWER = 'Pacto did not answer';
const messageOf = (e: unknown) => (e instanceof Error ? e.message : e == null ? '' : String(e)) || NO_ANSWER;

// whyText is the sentence a failed call reads as (flow audit B3): a chunk that did not load or a network failure reads as
// one plain sentence, and no message ever shows an address (a chunk URL, an API path).
// It never guesses a cause it did not check (unified audit round 1, U25): a page that knows whether Pacto was updated or
// the connection dropped draws Failure (failureOf below) instead.
const CHUNK = /dynamically imported module|Importing a module script failed|error loading dynamically imported module|Unable to preload CSS/i;
export const DROPPED_TEXT = `${NO_ANSWER}: the connection dropped. Check it and try again.`;
const NETWORK = /^(TypeError: )?(Failed to fetch|NetworkError|Load failed)/i;
// R9-06 (RC75): a browser's own error (a DOMException such as DataCloneError, or a TypeError a script threw) is a fault of
// the page, never a reason a person can act on: its words ("Failed to execute 'structuredClone' on 'Window'") never reach
// a refusal or a failed load. It reads as PAGE_TEXT instead, with the one fix that works: reload, the draft is kept.
export const PAGE_CODE = 'PageError';
export const PAGE_TEXT = 'Pacto could not prepare this in the page: the page hit an error of its own. Reload the page and try again; your drafts stay in this browser.';
const BROWSER_NAMES = /^(DataCloneError|TypeError|RangeError|ReferenceError|SyntaxError|InvalidStateError|NotSupportedError|SecurityError|QuotaExceededError)$/;
export const browserFault = (e: unknown): boolean => {
  if (e instanceof ApiError || !(e instanceof Error || (typeof DOMException !== 'undefined' && e instanceof DOMException))) return false;
  const m = messageOf(e);
  return !CHUNK.test(m) && !NETWORK.test(m) && ((typeof DOMException !== 'undefined' && e instanceof DOMException) || BROWSER_NAMES.test((e as Error).name) || /Failed to execute '/.test(m));
};
export const whyText = (e: unknown) => {
  const m = messageOf(e);
  if (browserFault(e)) return PAGE_TEXT;
  if (CHUNK.test(m)) return 'A part of this page did not load: its file did not arrive.'; // V33: the button says Try again, once
  if (NETWORK.test(m)) return DROPPED_TEXT;
  return m.replace(/\b(?:https?:\/\/|\/)[^\s"')]*\.(?:js|css|mjs)\b\S*/g, '').replace(/\s{2,}/g, ' ').trim() || NO_ANSWER;
};

// refusalOf is a refused plan or publish as the page shows it: the code and message the route answers. A block route a
// dashboard does not serve answers its refusal too (NoRegistry without a registry to write to, R15-fields): the server
// words it, so a 404 is read as any other refusal
export const refusalOf = (e: unknown): Refusal => browserFault(e) ? { code: PAGE_CODE, message: PAGE_TEXT } : e instanceof ApiError
  ? { code: e.code || String(e.status), message: messageOf(e), ...(e.cli ? { cli: e.cli } : {}), ...(e.path ? { path: e.path } : {}), ...(e.configuration ? { configuration: e.configuration } : {}), ...(e.field ? { field: e.field } : {}), ...(e.next ? { next: e.next } : {}) }
  // anything else never reached the server (a dropped call, a thrown value): it carries no code, since none was served (R15-fields)
  : e && typeof e === 'object' && 'code' in e && 'message' in e ? { code: String(e.code), message: String(e.message) } : { code: '', message: messageOf(e) };

// deliveryAbsent: a call refused because the dashboard serves no delivery (refusal.DeliveryAbsent, code
// DeliveryNotInstalled: profile observe, or delivery.enabled=false). What delivery would add is none, never unknown: the
// platform map still reads from its published document, and Delivery says how to turn it on.
export const deliveryAbsent = (e: unknown): e is ApiError => e instanceof ApiError && e.code === 'DeliveryNotInstalled';

// personLine is what only a person clears in a plan, as every page says it: the refusal catalog's words for its codes
// (needsPersonWhy, one source in Go), never the codes themselves (cold test 5, C13). Empty when a plan needs no person.
export const personLine = (p?: { needsPerson?: string[] | null; needsPersonWhy?: string } | null): string =>
  p?.needsPerson?.length ? `Only a person approves this${p.needsPersonWhy ? `: ${p.needsPersonWhy.replace(/\.$/, '')}` : ''}.` : '';

// Failure is the one shape of a failed load (unified audit round 1, U25, RC23): its real cause in one sentence and the one
// action that fixes it, whose label matches the sentence. kit/LoadError.svelte draws it on every page.
//   updated  Pacto was updated: Reload gets the new version
//   dropped  the connection dropped: Try again
//   failed   anything else, in plain words: Try again
//   slow     Pacto is still starting or building (the browser demo's engine, a large fleet): Try again, never "dropped"
export type Failure = { kind: 'updated' | 'dropped' | 'failed' | 'slow'; text: string; act: 'Reload' | 'Try again' };
export const SLOW_TEXT = 'Pacto is taking longer than usual to answer: it is still starting or building what you asked for.';
// starting: the browser demo still starts its engine (boot.js __pactoReady before __pactoServe), when a failed request is
// the engine not answering yet, never a dropped connection (R12-12: a slow scale load read "the connection dropped")
const starting = () => { const w = globalThis as { __pactoReady?: unknown; __pactoServe?: unknown }; return !!w.__pactoReady && typeof w.__pactoServe !== 'function'; };
const TIMEOUT = /TimeoutError|AbortError|timed out|signal is aborted/i;
export const UPDATED_TEXT = 'Pacto was updated while this page was open. Reload to use the new version.';
// failureOf: what a failure is, when the caller already knows whether the server is reachable and the chunk is gone
export function failureOf(e: unknown, chunk: 'updated' | 'dropped' | null = null): Failure {
  if (chunk === 'updated') return { kind: 'updated', text: UPDATED_TEXT, act: 'Reload' };
  // the page's own fault: the sentence names Reload, so the action is Reload
  if (browserFault(e)) return { kind: 'failed', text: PAGE_TEXT, act: 'Reload' };
  // a read that timed out, or failed while the engine still starts, is slow: the server is there, only late
  if (TIMEOUT.test(`${(e as Error)?.name ?? ''} ${messageOf(e)}`) || (chunk !== 'dropped' && starting() && NETWORK.test(messageOf(e)))) return { kind: 'slow', text: SLOW_TEXT, act: 'Try again' };
  if (chunk === 'dropped' || (NETWORK.test(messageOf(e)) && !CHUNK.test(messageOf(e)))) return { kind: 'dropped', text: DROPPED_TEXT, act: 'Try again' };
  return { kind: 'failed', text: whyText(e).replace(/^./, (c) => c.toUpperCase()), act: 'Try again' };
}

// RETRY_EVENT (R6-08, RC60): every Try again (kit/LoadError, kit/Waiting) dispatches it; the boot (main.ts) reads the
// frame again on it, so the same person, teams and scope come back with the data
export const RETRY_EVENT = 'pacto:retry';
export const retried = () => window.dispatchEvent(new Event(RETRY_EVENT));
