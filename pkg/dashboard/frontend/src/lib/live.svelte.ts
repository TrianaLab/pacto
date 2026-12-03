/**
 * Calm live updates (#600 Decision 12, Doherty). The app keeps its poll and hands every
 * pass to observe(): when the fleet's snapshot changed and the reader is touching a
 * region marked `data-live` (focus inside it or the pointer over it), the new data waits
 * behind the "n updates · Apply" bar and nothing moves under the reader; anywhere else it
 * lands in place. Views re-read when `live.tick` moves. A polite live region announces
 * at most one summary every 30 seconds; focus never moves.
 *
 * ponytail: one hold per page, not per region: touching any live region holds the
 * whole page's re-read. Per-region holds need each region to own its read.
 */

export const live = $state({
  /** Views re-read when it moves. */
  tick: 0,
  /** Snapshot changes waiting behind the bar. */
  pending: 0,
  /** The asOf of the newest snapshot seen. */
  asOf: '',
  /** The reader chose Later: the bar stays hidden until the next change. */
  later: false,
  /** The last summary the polite live region read out. */
  announced: '',
});

const ANNOUNCE_EVERY = 30_000;
let snapshot = '';
let announcedAt = -Infinity;

/** touching says whether the reader is inside a live region: focus in it, or the pointer over it. */
export function touching(doc: Document = document): boolean {
  const a = doc.activeElement;
  if (a && a !== doc.body && a.closest('[data-live]')) return true;
  return doc.querySelector('[data-live]:hover') !== null;
}

function announce(text: string, now: number) {
  if (now - announcedAt < ANNOUNCE_EVERY) return;
  announcedAt = now;
  live.announced = text;
}

/**
 * observe takes one poll's snapshot id and asOf. apply is the reader asking (Refresh):
 * the update lands whatever they touch. A poll that brings no new snapshot still lets
 * views re-ask (delivery state moves outside the snapshot) unless the reader is touching
 * a live region.
 */
export function observe(snapshotId: string, asOf: string, apply = false, now = Date.now(), doc: Document = document): void {
  const changed = !!snapshotId && !!snapshot && snapshotId !== snapshot;
  if (snapshotId) snapshot = snapshotId;
  if (asOf) live.asOf = asOf;
  if (apply || !touching(doc)) {
    live.tick++;
    if (changed || live.pending) announce('The page shows the latest data.', now);
    live.pending = 0;
    live.later = false;
    return;
  }
  if (!changed) return;
  live.pending++;
  live.later = false;
  announce(`${live.pending} ${live.pending === 1 ? 'update is' : 'updates are'} waiting. Apply them when you are ready.`, now);
}

/** applyUpdates is the bar's Apply: the waiting updates land now. */
export function applyUpdates(): void {
  live.tick++;
  live.pending = 0;
  live.later = false;
}

/** later hides the bar until the next change; the updates keep waiting. */
export function later(): void {
  live.later = true;
}

/**
 * openedAs remembers what each card showed when the reader opened the page, so a card
 * whose data moves while it is open can say "Changed since you opened it". It returns
 * changed(key, version): false the first time a key is seen, true once its version
 * differs from that first one. One per page instance; reopening the page starts over.
 */
export function openedAs(): (key: string, version: string) => boolean {
  const first = new Map<string, string>();
  return (key, version) => {
    const was = first.get(key);
    if (was === undefined) first.set(key, version);
    return was !== undefined && was !== version;
  };
}

/** resetLive is for tests: forget the snapshot and the throttle. */
export function resetLive(): void {
  snapshot = '';
  announcedAt = -Infinity;
  Object.assign(live, { tick: 0, pending: 0, asOf: '', later: false, announced: '' });
}
