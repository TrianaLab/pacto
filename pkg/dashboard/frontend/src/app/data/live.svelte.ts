// Live data from the real poll (#600, phase M3): liveTick, fed by fleet-overview instead of simulated events.
// Every 10 s (2 s while Pacto is still discovering) the poll reads the overview, keyed on meta.snapshotId and meta.asOf.
// A new snapshot empties the answer cache; the page re-reads in place unless the reader is editing a field in a live
// region, where it waits until they leave the field (lib/live.svelte.ts holds that state, the top bar's "New data
// available" and the 30 s announcement throttle). ?live=0 keeps the poll paused (the journeys and screenshots read a still page).
import { sameOwner } from '../../lib/team.ts';
import { api } from '../../lib/api.ts';
import { live, observe, editing } from '../../lib/live.svelte.ts';
import { setSnapshot, forget, forgetMoved, onRelanded } from './core.ts';
import { frame, fromOverview, loadFrame } from './frame.svelte.ts';
import { refreshFacts, onMoved } from './fact.svelte.ts';
import { scope as showing, ownerKey } from '../kit/scope.ts';
import { toast } from '../ui.svelte.ts';
import { isOffline } from '../router.ts';
import { bootParam } from './bootParam.ts';
import { pollPaused, type PollState } from './interaction.ts';

export { live, editing };
export const POLL_FAST = 2000;
export const POLL_NORMAL = 10000;

export const poll: PollState = $state({ paused: bootParam('live') === '0', discovering: false });

let timer: ReturnType<typeof setTimeout> | undefined;
let busy = false;
let snapshot = '';
// the snapshot id last handed to observe: a forced tick's stand-in id stays current until the poll sees a real change
let seen = '';
let forced = 0;

function schedule() {
  clearTimeout(timer);
  timer = pollPaused(poll) ? undefined : setTimeout(() => void liveTick(), poll.discovering ? POLL_FAST : POLL_NORMAL);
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
    if (setSnapshot(id)) refreshFacts('todo.');
    if (id !== snapshot) seen = snapshot = id;
    observe(seen, o.meta?.asOf ?? '', asked);
    poll.discovering = !!src?.discovering;
  } catch {
    // an unanswered poll knows nothing current: the counts leave the sidebar instead of standing as if current
    frame.unreachable = true;
    frame.sources = null;
  } finally {
    busy = false;
    schedule();
  }
}

// R14-20 (RC34): a move nobody on the page made (the browser demo's promoters, another person's write on a shared
// dashboard) that changes the reader's own To do (the badge: todo.view over their teams) is said once, in a toast, never a
// silent 18 -> 19. A change within OWN_MS of the reader's own write is theirs: it is said by that write's own toast.
export const OWN_MS = 15000;
let ownAt = 0;
export const markOwn = (now = Date.now()) => { ownAt = now; };
export function announceMoved(key: string, sc: { team?: string }, was: number, now: number, at = Date.now()): string {
  // the reader's own teams, each by the one owner comparison (sameOwner): team:payments-team is the team:payments shown
  const mine = showing.teams.map(ownerKey), read = (sc.team ?? '').split(',').filter(Boolean);
  if (key !== 'todo.view' || read.length !== mine.length || !read.every((k, i) => sameOwner(k, mine[i])) || at - ownAt < OWN_MS) return '';
  // the toast says what moved, never a count: the To do badge is the count's one place (one figure, one place)
  const said = `${now > was ? 'Something new to do' : 'Something left your to-do'}: Pacto read a change nobody on this page made.`;
  toast(said, 8000);
  return said;
}

export function startLive() {
  onMoved((k, sc, was, now) => void announceMoved(k, sc, was, now));
  // pacto:refresh: something moved that the page did not poll for. A page control dispatches it after the person's own
  // write (a publish, a request, a removal): what they did lands at once, wherever they read (cold test 1 B2). A host whose
  // state moves outside the page (the browser demo's promoter after each step) sends it with detail.host: it lands now too,
  // unless the reader is editing a field, where it waits until they leave it.
  window.addEventListener('pacto:refresh', (e) => { const own = !(e as CustomEvent).detail?.host; if (own) markOwn(); forceTick(true, own, !own); refreshFacts('todo.'); follow(); });
  // pacto:identity is a switch of person (the browser demo's Switch person): who the frame names, their teams and the
  // decisions waiting for them are read again with the new identity, then the page.
  window.addEventListener('pacto:identity', () => { void loadFrame().then(() => forceTick(true)); });
  // R8-34 (RC74): an engine that stopped and started again (the browser demo's Try again) holds the same person, so the
  // frame re-reads the one session record (who, their teams, the header) and the page, keeping the scope the reader chose
  window.addEventListener('pacto:recovered', () => { void loadFrame().then(() => forceTick(true)); });
  // pacto:moved is a move nobody on the page asked for (the browser demo's search-indexer and organization promoter, every
  // step): it lands only while Live is on, and only where the moves are drawn: Delivery and Home's Now.
  // ponytail: a route prefix, not a per-view subscription; widen it when another view draws the moves.
  window.addEventListener('pacto:moved', () => { if (!pollPaused(poll) && drawsMoves(location.hash)) { forceTick(true, false, true); refreshFacts('todo.'); } });
  void liveTick();
  streamLive();
}

// streamLive follows GET /api/live/stream (Server-Sent Events): each change event reads the page again now, as the poll's
// next pass would. A host that serves no stream (the browser demo, a static export) or one that drops it leaves the poll as
// the only reader; the browser reconnects a stream the server closes after a while.
export function streamLive(ES: typeof EventSource | undefined = globalThis.EventSource): EventSource | null {
  // the browser demo answers the API in the tab and serves no stream: asking would only log a 404. Its boot.js sets
  // __pactoReady before the app loads (__pactoServe comes only once the engine is up, after the first pass)
  if (pollPaused(poll) || !ES || isOffline() || (window as unknown as { __pactoReady?: unknown }).__pactoReady) return null;
  const es = new ES(api.liveStreamURL());
  es.addEventListener('change', () => void liveTick());
  es.onerror = () => { if (es.readyState === 2) es.close(); };
  return es;
}

// forceTick is the suite's __liveTick(changed): changed lands a new snapshot (the cache empties and the page re-reads),
// unchanged re-applies the same answer; own lands it even while the reader edits a field (their own write). It runs while
// paused too, and never moves focus or remounts the page. moved: a move the host made, which keeps the reads still being
// answered (core.ts forgetMoved) instead of asking them again behind themselves.
export function forceTick(changed: boolean, own = false, moved = false, replay = false) {
  if (changed) {
    if (moved) forgetMoved(replay);
    else forget();
    seen = `${snapshot}~${++forced}`;
  }
  observe(seen, live.asOf, own);
}

// a move replayed once the reads it found on their way have landed (core.ts stale)
onRelanded(() => forceTick(true, false, true, true));

export const stopLive = () => clearTimeout(timer);

// cold test 17 C2: the one refresh every status page subscribes to after a write. A write (the person's own, or a host's
// move) sets things in motion that report later (a database Ready a minute after its delivery), so the page keeps re-reading
// every FOLLOW_EVERY ms for FOLLOW_FOR ms after the newest one, and what lands shows without a reload. A paused poll (?live=0,
// the journeys' still page) does not follow.
export const FOLLOW_EVERY = 5000, FOLLOW_FOR = 120000;
let followEnd = 0, followT: ReturnType<typeof setInterval> | undefined;
export function follow(now = Date.now()) {
  if (pollPaused(poll)) return;
  followEnd = now + FOLLOW_FOR;
  followT ??= setInterval(() => {
    if (Date.now() > followEnd) { clearInterval(followT); followT = undefined; return; }
    forceTick(true, false, true); refreshFacts('todo.');
  }, FOLLOW_EVERY);
}

// drawsMoves says the view at hash draws delivery moves: Delivery, and Home's Now strip.
export const drawsMoves = (hash: string) => hash.startsWith('#/delivery') || hash === '' || hash === '#/' || hash.startsWith('#/?');
