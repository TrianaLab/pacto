/**
 * Calm live updates (#600 Decision 12, Doherty; cold test 1 C8). The app keeps its poll and
 * hands every pass to observe(): the new data lands in place at once, unless the reader is
 * editing a field inside a region marked `data-live` (focus in an input, textarea, select or
 * contenteditable there), where a re-read could change what they type into. Then it waits
 * and lands by itself as soon as they leave the field; meanwhile the top bar says "New data
 * available" with Refresh, and never covers the page. Views re-read when `live.tick` moves.
 * A polite live region announces at most one summary every 30 seconds; focus never moves.
 *
 * ponytail: one hold per page, not per region: editing in any live region holds the
 * whole page's re-read. Per-region holds need each region to own its read.
 */

export const live = $state({
  /** Views re-read when it moves. */
  tick: 0,
  /** Snapshot changes waiting until the reader leaves the field they edit. */
  pending: 0,
  /** The asOf of the newest snapshot seen. */
  asOf: '',
  /** The last summary the polite live region read out. */
  announced: '',
  /** cold test 17 C2: the newest record time the page shows (noteShown), so "as of" is never older than a record beside it. */
  shown: '',
  /** R10-18 (RC60): the page's own read state (RenderView): the live region speaks from it, so it never says the page shows the
   *  latest data while the page reads or shows an error. R14-13 (RC60): none is a page that shows no data (Page not found, an
   *  object the address names that is not there), where it says nothing. */
  page: 'ok' as 'ok' | 'busy' | 'error' | 'none',
});
/**
 * noteShown records a record time the page writes (localStamp), and noteAsOf a read's own as-of: the one as-of clock
 * (R4-14, RC34) is the newest of the poll's snapshot, every read and every record shown this session, on every page
 * alike, so two pages read at the same moment say the same "as of" and it never moves back. A time ahead of the clock (an
 * expiry) is no record. It lands after the render that wrote it.
 */
export function noteShown(t: number, now = Date.now()): void {
  if (!Number.isFinite(t) || t > now) return;
  queueMicrotask(() => {
    if (!live.shown || t > Date.parse(live.shown)) live.shown = new Date(t).toISOString();
  });
}
export const noteAsOf = (iso?: string | null, now = Date.now()) => noteShown(Date.parse(iso ?? ''), now);
/** asOfClock: the one as-of every page header reads. */
export const asOfClock = (): string => [live.asOf, live.shown].filter(Boolean).sort((a, b) => Date.parse(b) - Date.parse(a))[0] ?? '';

const ANNOUNCE_EVERY = 30_000;
let snapshot = '';
let announcedAt = -Infinity;

/** typingIn says whether el takes typed text: an input, a textarea, a select or contenteditable. */
export function typingIn(el: Element | null | undefined): boolean {
  return !!el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || (el as HTMLElement).isContentEditable || !!el.closest?.('[contenteditable]:not([contenteditable="false"])'));
}

// the last time a key went to a field (#706): a capture listener records it, so a shortcut never fires on text typed
// right after a field lost focus
let typedAt = -Infinity;
const TYPED_LATELY = 1500;
if (typeof document !== 'undefined') document.addEventListener('keydown', (e) => { if (typingIn(e.composedPath?.()[0] as Element | undefined) || typingIn(e.target as Element | null)) typedAt = performance.now(); }, true);

/** shortcutAllowed is the one rule every single-key shortcut asks first (#706): never with a modifier held, never while
 * the person types (in a field, or a key went to one in the last 1.5 s) and never while a dialog or drawer is open. */
export function shortcutAllowed(e: KeyboardEvent, doc: Document = document): boolean {
  if (e.metaKey || e.ctrlKey || e.altKey) return false;
  if (typingIn(e.composedPath?.()[0] as Element | undefined) || typingIn(e.target as Element | null) || typingIn(doc.activeElement)) return false;
  if (doc.querySelector('[aria-modal="true"], dialog[open], .drawer')) return false;
  return performance.now() - typedAt > TYPED_LATELY;
}

/** editing says whether the reader is editing a field inside a live region. */
export function editing(doc: Document = document): boolean {
  const a = doc.activeElement;
  return !!a && a !== doc.body && typingIn(a) && !!a.closest('[data-live]');
}

function announce(text: string, now: number) {
  if (now - announcedAt < ANNOUNCE_EVERY) return;
  announcedAt = now;
  live.announced = text;
}

// what waits lands once the reader leaves the field: one listener per hold, gone once it lands
let leaving: ((e: FocusEvent) => void) | null = null;
function landOnLeave(doc: Document) {
  if (leaving) return;
  leaving = () => setTimeout(() => { if (!editing(doc) && live.pending) applyUpdates(); }, 0);
  doc.addEventListener('focusout', leaving);
}

/**
 * observe takes one poll's snapshot id and asOf. apply is the reader asking (Refresh, or
 * their own publish): the update lands whatever they do. A poll that brings no new snapshot
 * still lets views re-ask (delivery state moves outside the snapshot) unless the reader is
 * editing a field in a live region.
 */
export function observe(snapshotId: string, asOf: string, apply = false, now = Date.now(), doc: Document = document): void {
  const changed = !!snapshotId && !!snapshot && snapshotId !== snapshot;
  if (snapshotId) snapshot = snapshotId;
  if (asOf) live.asOf = asOf;
  if (apply || !editing(doc)) {
    // R17-14: "the latest data" only once every figure the page asked has its answer (the facts client's busy hook): at scale
    // the footer said it while the figures still read "reading"
    const reading = (globalThis as { __pactoFactsBusy?: () => boolean }).__pactoFactsBusy?.() ?? false;
    const said = live.page === 'error' ? 'Pacto could not read this page; it reads it again with the next update.' : live.page === 'busy' || live.page === 'none' || reading ? '' : 'The page shows the latest data.';
    if ((changed || live.pending) && said) announce(said, now);
    applyUpdates();
    return;
  }
  if (!changed) return;
  live.pending++;
  landOnLeave(doc);
  announce('New data is available. It shows when you leave the field, or press Refresh.', now);
}

/** applyUpdates is the bar's Refresh: what waits lands now. */
export function applyUpdates(): void {
  live.tick++;
  live.pending = 0;
  if (leaving) document.removeEventListener('focusout', leaving);
  leaving = null;
}

/** resetLive is for tests: forget the snapshot and the throttle. */
export function resetLive(): void {
  snapshot = '';
  announcedAt = -Infinity;
  if (leaving) document.removeEventListener('focusout', leaving);
  leaving = null;
  Object.assign(live, { tick: 0, pending: 0, asOf: '', announced: '', shown: '' });
}
