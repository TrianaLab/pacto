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
});
let shownOn = '';
/**
 * noteShown records a record time the page writes (localStamp): the page's "as of" is the newest of its read, the poll and
 * these. A time ahead of the clock (an expiry) is no record; another page starts over. It lands after the render that wrote it.
 */
export function noteShown(t: number, now = Date.now()): void {
  if (!Number.isFinite(t) || t > now) return;
  const on = location.hash.split('?')[0];
  queueMicrotask(() => {
    if (on !== shownOn) { shownOn = on; live.shown = ''; }
    if (!live.shown || t > Date.parse(live.shown)) live.shown = new Date(t).toISOString();
  });
}

const ANNOUNCE_EVERY = 30_000;
let snapshot = '';
let announcedAt = -Infinity;

/** typingIn says whether el takes typed text: an input, a textarea, a select or contenteditable. */
export function typingIn(el: Element | null | undefined): boolean {
  return !!el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || (el as HTMLElement).isContentEditable || !!el.closest?.('[contenteditable]:not([contenteditable="false"])'));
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
    if (changed || live.pending) announce('The page shows the latest data.', now);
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
  Object.assign(live, { tick: 0, pending: 0, asOf: '', announced: '', shown: '' }); shownOn = '';
}
