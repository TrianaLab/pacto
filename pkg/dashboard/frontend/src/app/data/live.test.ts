import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

const overview = vi.fn();
vi.mock('../../lib/api.ts', () => ({
  api: {
    fleetOverview: () => overview(),
    sources: async () => ({ discovering: false }),
    deliveryInbox: async () => ({ heldPage: { total: 2 } }),
    blockDrafts: async () => ({ drafts: [{ id: 'd1' }] }),
    liveStreamURL: () => location.origin + '/api/live/stream',
  },
}));

const { liveTick, forceTick, poll, stopLive, drawsMoves, streamLive, startLive, follow, FOLLOW_EVERY, FOLLOW_FOR } = await import('./live.svelte.ts');
const { live, resetLive, applyUpdates } = await import('../../lib/live.svelte.ts');
const { cached, resetCore } = await import('./core.ts');
const { frame, loadInbox } = await import('./frame.svelte.ts');
const { promptCtx } = await import('../kit/prompts.ts');

const answer = (snapshotId: string, asOf = '2026-11-30T09:40:00Z') => ({
  meta: { snapshotId, asOf, completeness: 'partial', sourceCounts: { available: 11, total: 12 } },
  attention: { actionable: 4, total: 9 },
});

describe('live data from the real poll', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-11-30T10:00:00Z'));
    resetLive();
    resetCore();
    overview.mockReset();
    document.body.innerHTML = '<main><section data-live="x"><input id="b"></section></main>';
    poll.paused = false;
  });
  afterEach(() => {
    stopLive();
    vi.useRealTimers();
  });

  it('fills the frame and the prompts from the overview', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    expect(frame.sources).toEqual({ current: 11, total: 12, down: 1 });
    expect(promptCtx.asOf).toBe('2026-11-30T09:40:00Z');
    expect(promptCtx.completeness).toBe('partial');
    expect(live.asOf).toBe('2026-11-30T09:40:00Z');
  });

  it('empties the answer cache on a new snapshot', async () => {
    const ask = vi.fn(async () => 1);
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    await cached('k', ask);
    await liveTick();
    await cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(1);
    overview.mockResolvedValue(answer('s2'));
    await liveTick();
    await cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it('queues an update while the reader edits a field in a live region, and Refresh lands it', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    const t0 = live.tick;
    document.getElementById('b')!.focus();
    overview.mockResolvedValue(answer('s2'));
    await liveTick();
    expect(live.pending).toBe(1);
    expect(live.tick).toBe(t0);
    applyUpdates();
    expect(live.pending).toBe(0);
    expect(live.tick).toBe(t0 + 1);
  });

  it('announces at most once every 30 seconds', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    overview.mockResolvedValue(answer('s2'));
    await liveTick();
    expect(live.announced).toBe('The page shows the latest data.');
    document.getElementById('b')!.focus();
    overview.mockResolvedValue(answer('s3'));
    vi.setSystemTime(new Date('2026-11-30T10:00:10Z'));
    await liveTick();
    expect(live.announced).toBe('The page shows the latest data.');
    overview.mockResolvedValue(answer('s4'));
    vi.setSystemTime(new Date('2026-11-30T10:00:31Z'));
    await liveTick();
    expect(live.announced).toBe('New data is available. It shows when you leave the field, or press Refresh.');
  });

  it('polls every 10 s, and not at all while paused (?live=0)', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    expect(overview).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(overview).toHaveBeenCalledTimes(2);
    poll.paused = true;
    await liveTick();
    await vi.advanceTimersByTimeAsync(30_000);
    expect(overview).toHaveBeenCalledTimes(3);
    poll.paused = false;
  });

  it('drops the counts when the poll gets no answer, instead of showing them as current', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    overview.mockRejectedValue(new Error('down'));
    await liveTick();
    expect(frame.sources).toBeNull();
    expect(frame.unreachable).toBe(true);
  });

  it('lands a changed answer for the suite hook, and re-applies the same one', async () => {
    overview.mockResolvedValue(answer('s1'));
    await liveTick();
    const t0 = live.tick;
    forceTick(false);
    expect(live.tick).toBe(t0 + 1);
    forceTick(true);
    expect(live.tick).toBe(t0 + 2);
    expect(live.pending).toBe(0);
  });
});

describe('pacto:refresh (cold test 1 B2)', () => {
  it("lands the person's own write at once, even while they edit a field; a host's move waits until they leave it", async () => {
    vi.useFakeTimers();
    resetLive(); resetCore();
    document.body.innerHTML = '<main><section data-live="x"><input id="f"></section></main>';
    overview.mockResolvedValue(answer('s1'));
    poll.paused = true;
    startLive();
    await vi.advanceTimersByTimeAsync(0);
    (document.getElementById('f') as HTMLInputElement).focus();
    const t0 = live.tick;
    window.dispatchEvent(new Event('pacto:refresh'));
    expect(live.tick, 'their own publish lands').toBe(t0 + 1);
    expect(live.pending).toBe(0);
    window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { host: true } }));
    expect(live.tick, "the host's move waits while they type").toBe(t0 + 1);
    expect(live.pending).toBe(1);
    (document.getElementById('f') as HTMLInputElement).blur();
    await vi.runAllTimersAsync();
    expect(live.tick, 'and lands once they leave the field').toBe(t0 + 2);
    expect(live.pending).toBe(0);
    stopLive(); poll.paused = false; vi.useRealTimers();
  });
});

describe('the frame version', () => {
  it('draws one v whether or not the host sends one', async () => {
    const { versionOf } = await import('./frame.svelte.ts');
    expect(versionOf('v4.6.1')).toBe('4.6.1');
    expect(versionOf('4.6.1')).toBe('4.6.1');
    expect(versionOf(undefined)).toBe('');
  });

  it('counts the agent drafts waiting for a person in the Delivery badge, as Needs you lists them', async () => {
    frame.caps = { delivery: true } as never;
    await loadInbox();
    expect(frame.inbox).toBe(3);
  });
});

describe('drawsMoves', () => {
  it('lands a move nobody asked for on Delivery and Home only', () => {
    expect(['#/delivery', '#/delivery/stages', '', '#/', '#/?lens=security'].every(drawsMoves)).toBe(true);
    expect(['#/build', '#/services/payments', '#/metrics'].some(drawsMoves)).toBe(false);
  });
});

describe('streamLive', () => {
  it('reads the page again on each change event, closes a stream the host refuses and opens none while paused', () => {
    const made: { url: string; on: Record<string, () => void>; readyState: number; closed: boolean; onerror?: () => void }[] = [];
    class ES { url: string; on: Record<string, () => void> = {}; readyState = 0; closed = false; onerror?: () => void;
      constructor(u: string) { this.url = u; made.push(this); }
      addEventListener(k: string, f: () => void) { this.on[k] = f; }
      close() { this.closed = true; } }
    poll.paused = false;
    overview.mockResolvedValue(answer('s9'));
    const es = streamLive(ES as never)!;
    expect(made[0].url).toBe(location.origin + '/api/live/stream');
    made[0].on.change();
    expect(overview).toHaveBeenCalled();
    made[0].readyState = 0; made[0].onerror!();
    expect(made[0].closed).toBe(false); // the browser reconnects
    made[0].readyState = 2; made[0].onerror!();
    expect(made[0].closed).toBe(true);
    expect(es).toBe(made[0]);
    expect(streamLive(undefined)).toBeNull();
    // the browser demo serves the API in the tab, where no stream exists: the poll reads alone
    (window as unknown as { __pactoReady?: unknown }).__pactoReady = Promise.resolve();
    expect(streamLive(ES as never)).toBeNull();
    delete (window as unknown as { __pactoReady?: unknown }).__pactoReady;
    poll.paused = true;
    expect(streamLive(ES as never)).toBeNull();
    poll.paused = false;
  });
});

describe('cold test 17 C2: one refresh after a write', () => {
  afterEach(() => { vi.useRealTimers(); poll.paused = false; });
  it('re-reads the page every few seconds after a write until the follow window ends, never while paused', async () => {
    vi.useFakeTimers();
    resetLive(); resetCore(); poll.paused = false;
    const t0 = live.tick;
    follow();
    await vi.advanceTimersByTimeAsync(FOLLOW_EVERY * 3);
    expect(live.tick - t0, 'three re-reads in three periods').toBe(3);
    await vi.advanceTimersByTimeAsync(FOLLOW_FOR);
    const t1 = live.tick;
    await vi.advanceTimersByTimeAsync(FOLLOW_EVERY * 3);
    expect(live.tick, 'it stops once the window ends').toBe(t1);
    poll.paused = true; follow();
    await vi.advanceTimersByTimeAsync(FOLLOW_EVERY * 3);
    expect(live.tick, 'a still page does not follow').toBe(t1);
  });
});
