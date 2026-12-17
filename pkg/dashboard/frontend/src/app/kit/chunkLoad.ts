// One rule for a code chunk that no longer exists (cold test round 7, blocker 2): after a redeploy the old page asks for
// assets the server replaced. The first failure reloads the page once without asking; a second one in the same tab says
// "Pacto was updated. Reload". The raw browser text ("Failed to fetch dynamically imported module …") is never shown.
export const UPDATED = 'Pacto was updated. Reload';
const KEY = 'pacto-chunk-reload';

// isChunkError: the messages Chromium, Firefox and WebKit give a dynamic import or a preload whose file is gone
export const isChunkError = (e: unknown): boolean =>
  /dynamically imported module|Importing a module script failed|error loading dynamically imported|Unable to preload CSS|Failed to load module script/i.test(
    String((e as Error)?.message ?? e ?? ''),
  );

// chunkFailed: true when the page reloads (the caller draws nothing); false when it already did once (show UPDATED)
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

// pageError: the one text a page shows for a failed load: chunk errors become UPDATED (after the one silent reload)
export const pageError = (e: unknown): string => (isChunkError(e) ? (chunkFailed() ? '' : UPDATED) : (e as Error)?.message || 'Pacto did not answer');

// installChunkLoad: a chunk rejection no page caught (a lazy dialog, a preload) takes the same rule; Vite's preload error
// rejects the import, so it lands here or in the page's own catch, never in both
export function installChunkLoad(updated: () => void) {
  addEventListener('unhandledrejection', (e) => { if (isChunkError(e.reason)) { e.preventDefault(); if (!chunkFailed()) updated(); } });
}
