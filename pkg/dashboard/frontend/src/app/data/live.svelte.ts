// Live data from the real poll (#600, phase M3): the mockup's liveTick, fed by fleet-overview instead of simulated events.
// Every 10 s (2 s while Pacto is still discovering) the poll reads the overview, keyed on meta.snapshotId and meta.asOf.
// A new snapshot empties the answer cache; the page re-reads in place when the reader is not touching a live region,
// otherwise the update waits behind the "n updates waiting" bar (lib/live.svelte.ts holds that state and the 30 s
// announcement throttle). Live pauses the poll; ?live=0 starts paused.
import { api } from '../../lib/api.ts';
import { live, observe, touching } from '../../lib/live.svelte.ts';
import { setSnapshot, forget } from './core.ts';
import { frame, fromOverview, loadInbox, loadFrame } from './frame.svelte.ts';
import { isOffline } from '../router.ts';

export { live, touching };
export const POLL_FAST = 2000;
export const POLL_NORMAL = 10000;

export const poll = $state({ paused: new URLSearchParams(location.search).get('live') === '0', discovering: false });

let timer: ReturnType<typeof setTimeout> | undefined;
let busy = false;
let snapshot = '';
// the snapshot id last handed to observe: a forced tick's stand-in id stays current until the poll sees a real change
let seen = '';
let forced = 0;

function schedule() {
  clearTimeout(timer);
  timer = poll.paused ? undefined : setTimeout(() => void liveTick(), poll.discovering ? POLL_FAST : POLL_NORMAL);
}

// liveTick is one pass of the poll. asked: the reader pressed Apply or Refresh, so what is new lands wherever they read.
// A pass still running is never stacked on; an asked pass always runs.
export async function liveTick(asked = false): Promise<void> {
  // an offline export has no fleet to poll: its one contract never moves
  if (isOffline()) return;
  if (busy && !asked) return;
  busy = true;
  try {
    const [o, src] = await Promise.all([api.fleetOverview(), api.sources().catch(() => null)]);
    fromOverview(o);
    const id = o.meta?.snapshotId ?? '';
    if (setSnapshot(id)) void loadInbox();
    if (id !== snapshot) seen = snapshot = id;
    observe(seen, o.meta?.asOf ?? '', asked);
    poll.discovering = !!src?.discovering;
  } catch {
    // an unanswered poll knows nothing current: the counts leave the sidebar instead of standing as if current
    frame.unreachable = true;
    frame.attention = null;
    frame.sources = null;
  } finally {
    busy = false;
    schedule();
  }
}

// setPaused is the Live button: paused stops the poll, resumed reads at once.
export function setPaused(p: boolean) {
  poll.paused = p;
  if (p) clearTimeout(timer);
  else void liveTick();
}

export function startLive() {
  // A host whose state moves outside the page (the browser demo's promoter after each step, or a switch of person)
  // dispatches pacto:refresh: the page reads again now, as a new snapshot would, not at the next poll.
  window.addEventListener('pacto:refresh', () => { forceTick(true); void loadInbox(); });
  // pacto:identity is a switch of person (the browser demo's Switch person): who the frame names, their teams and the
  // decisions waiting for them are read again with the new identity, then the page.
  window.addEventListener('pacto:identity', () => { void loadFrame().then(() => forceTick(true)); });
  // pacto:moved is a move nobody on the page asked for (the browser demo's search-indexer and organization promoter, every
  // step): it lands only while Live is on, and only where the moves are drawn: Delivery and Home's Now.
  // ponytail: a route prefix, not a per-view subscription; widen it when another view draws the moves.
  window.addEventListener('pacto:moved', () => { if (!poll.paused && drawsMoves(location.hash)) { forceTick(true); void loadInbox(); } });
  void liveTick();
}

// forceTick is the suite's __liveTick(changed): changed lands a new snapshot (the cache empties and the page re-reads),
// unchanged re-applies the same answer. It runs while paused too, and never moves focus or remounts the page.
export function forceTick(changed: boolean) {
  if (changed) {
    forget();
    seen = `${snapshot}~${++forced}`;
  }
  observe(seen, live.asOf);
}

export const stopLive = () => clearTimeout(timer);

// drawsMoves says the view at hash draws delivery moves: Delivery, and Home's Now strip.
export const drawsMoves = (hash: string) => hash.startsWith('#/delivery') || hash === '' || hash === '#/' || hash.startsWith('#/?');
