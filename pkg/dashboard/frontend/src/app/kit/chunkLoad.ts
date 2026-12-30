// One rule for a code chunk that no longer exists (cold test round 7, blocker 2): after a redeploy the old page asks for
// assets the server replaced. The first failure reloads the page once without asking; a second one in the same tab says
// that Pacto was updated, with Reload. The raw browser text ("Failed to fetch dynamically imported module …") is never shown.
import { assetReachable, assetStatus } from '../../lib/transport.ts';
import { failureOf, type Failure } from '../data/errors.ts';

const KEY = 'pacto-chunk-reload';

// isChunkError: the messages Chromium, Firefox and WebKit give a dynamic import or a preload whose file is gone
export const isChunkError = (e: unknown): boolean =>
  /dynamically imported module|Importing a module script failed|error loading dynamically imported|Unable to preload CSS|Failed to load module script/i.test(
    String((e as Error)?.message ?? e ?? ''),
  );

// chunkFailed: true when the page reloads (the caller draws nothing); false when it already did once (the page says Pacto was updated)
export function chunkFailed(): boolean {
  let done = false;
  try { done = sessionStorage.getItem(KEY) === '1'; sessionStorage.setItem(KEY, '1'); } catch { done = true; }
  if (done) return false;
  location.reload();
  return true;
}

// chunkOk: a page drew from its chunks, so a later redeploy reloads silently again (never on a timer: a slow engine boot
// would clear the mark before the second failure and reload forever)
export function chunkOk() { try { sessionStorage.removeItem(KEY); } catch { /* storage off */ } }

// reachable: a chunk that failed because the connection did is no update, since a reload would only trade the page for the
// browser's error page. The server still hands out the page's own entry script. A redeploy answers (even 404 for the old file); a
// dropped connection throws, so the chunk is not gone and the person retries instead of losing the page to a reload
async function reachable(): Promise<boolean> {
  const src = document.querySelector<HTMLScriptElement>('script[type="module"][src]')?.src;
  return !src || assetReachable(src);
}

// chunkAt (V33, RC23): what the failed chunk itself answers, so the page reports the real cause: gone (404/410, a redeploy
// replaced it), here (it answers: the load failed for another reason, Try again), unreached (the request itself fails: a
// blocked or dropped connection), or unknown when the message names no file
export async function chunkAt(e: unknown): Promise<'gone' | 'here' | 'unreached' | 'unknown'> {
  const url = String((e as Error)?.message ?? e ?? '').match(/https?:\/\/[^\s"')]+?\.(?:m?js|css)\b/)?.[0];
  if (!url) return 'unknown';
  const st = await assetStatus(url);
  return !st ? 'unreached' : st === 404 || st === 410 ? 'gone' : st < 300 ? 'here' : 'unknown';
}
// retryOnce (#706 M6): an area chunk that fails to load is imported once more before the failure rule (pageFailure) runs,
// so a chunk dropped once on a slow or flaky connection never shows an error page
export async function retryOnce<T>(load: () => Promise<T>): Promise<T> {
  try { return await load(); } catch (e) { if (!isChunkError(e)) throw e; return load(); }
}
// pageFailure: the one failure a page shows for a failed load (data/errors.ts Failure): a chunk error is Pacto updated
// only when the chunk is gone (after the one silent reload); a chunk the connection cannot reach is the connection, and a
// chunk that is there failed for another reason; null: the page reloads
export async function pageFailure(e: unknown): Promise<Failure | null> {
  if (!isChunkError(e)) return failureOf(e);
  const at = await chunkAt(e);
  if (at === 'here') return failureOf(e);
  if (at === 'unreached' || !(await reachable())) return failureOf(e, 'dropped');
  return chunkFailed() ? null : failureOf(e, 'updated');
}

// installChunkLoad: a chunk rejection no page caught (a lazy dialog, a preload) takes the same rule; Vite's preload error
// rejects the import, so it lands here or in the page's own catch, never in both
export function installChunkLoad(updated: () => void, dropped: () => void) {
  addEventListener('unhandledrejection', (e) => {
    if (!isChunkError(e.reason)) return;
    e.preventDefault();
    void chunkAt(e.reason).then(async (at) => { if (at === 'here') return; if (at === 'unreached' || !(await reachable())) dropped(); else if (!chunkFailed()) updated(); });
  });
}

// R14-11 (RC98): a page that throws while it draws (a keyed list with a repeated key, a missing field) is the page's own
// fault: the person reads that in words with Try again, never the framework's message ("https://svelte.dev/e/…"), and
// another page opens as usual (RenderView resets its boundary on every navigation)
export const RENDER_TEXT = 'This page hit an error of its own while drawing it. Try again, or open another page; your unpublished changes stay in this browser.';
export const renderFailure = (): Failure => ({ kind: 'failed', text: RENDER_TEXT, act: 'Try again' });
