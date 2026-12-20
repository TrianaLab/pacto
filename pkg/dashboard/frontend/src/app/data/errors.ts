// How a page words a failed call (frontend-16): one refusal shape for every write path, and one sentence for a read.
import { ApiError } from '../../lib/api.ts';

// cli: the next command a refusal names, when it names one; path: the input it is about (the refusal catalog's path),
// which the screen that raised it maps to its own field (round 9, B4 and B6), never to words of its own
// next: the exact call that clears it, when it names one (a UseNotAllowed's draft on the used service: AskAccess)
export type Refusal = { code: string; message: string; cli?: string; path?: string; next?: { draft?: string; set?: string } };
export const NO_ANSWER = 'Pacto did not answer';
const messageOf = (e: unknown) => (e instanceof Error ? e.message : e == null ? '' : String(e)) || NO_ANSWER;

// whyText is the sentence a failed call reads as (flow audit B3): a chunk that did not load or a network failure reads as
// one plain sentence, and no message ever shows an address (a chunk URL, an API path).
const CHUNK = /dynamically imported module|Importing a module script failed|error loading dynamically imported module|Unable to preload CSS/i;
export const whyText = (e: unknown) => {
  const m = messageOf(e);
  if (CHUNK.test(m)) return 'This part of the dashboard did not load, perhaps because the dashboard was updated. Reload the page.';
  if (/^(TypeError: )?(Failed to fetch|NetworkError|Load failed)/i.test(m)) return `${NO_ANSWER}. Check the connection and try again.`;
  return m.replace(/\b(?:https?:\/\/|\/)[^\s"')]*\.(?:js|css|mjs)\b\S*/g, '').replace(/\s{2,}/g, ' ').trim() || NO_ANSWER;
};

// refusalOf is a refused plan or publish as the page shows it: the code and message the route answers. A dashboard with
// no registry to publish to serves no block routes: it says so, never a bare 404. A 404 that carries a refusal code (a
// subject the kernel does not find) is that refusal, as any other
export const refusalOf = (e: unknown): Refusal => e instanceof ApiError
  ? e.status === 404 && !e.code ? { code: 'NoRegistry', message: 'This dashboard serves no block routes: start it with a registry to plan and publish blocks.' } : { code: e.code || String(e.status), message: messageOf(e), ...(e.cli ? { cli: e.cli } : {}), ...(e.path ? { path: e.path } : {}), ...(e.next ? { next: e.next } : {}) }
  : e && typeof e === 'object' && 'code' in e && 'message' in e ? { code: String(e.code), message: String(e.message) } : { code: 'Unknown', message: messageOf(e) };

// personLine is what only a person clears in a plan, as every page says it: the refusal catalog's words for its codes
// (needsPersonWhy, one source in Go), never the codes themselves (cold test 5, C13). Empty when a plan needs no person.
export const personLine = (p?: { needsPerson?: string[] | null; needsPersonWhy?: string } | null): string =>
  p?.needsPerson?.length ? `Only a person approves this${p.needsPersonWhy ? `: ${p.needsPersonWhy.replace(/\.$/, '')}` : ''}.` : '';
