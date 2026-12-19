// The commit store (cold test 9 B5): a submitted action with Undo is held by a store that outlives the page, and leaving
// the tab commits it, the browser asking first, so a restore or an approval is never dropped in silence.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { windowed, commitOnLeave, commitOnHide, unsettled, WINDOW } from './acting.ts';
import { leaving, dashboardFetch, SentRequest } from '../../lib/transport.ts';

afterEach(() => { vi.useRealTimers(); });

describe('the commit store', () => {
  it('writes once the window ends, and leaving after that asks nothing', async () => {
    vi.useFakeTimers();
    const write = vi.fn(async () => 'ok'), done = vi.fn();
    windowed(write, { done });
    expect(unsettled()).toBe(1);
    vi.advanceTimersByTime(WINDOW);
    expect(write).toHaveBeenCalledTimes(1);
    await vi.runAllTimersAsync();
    expect(done).toHaveBeenCalledWith('ok');
    expect(unsettled()).toBe(0);
    const e = { preventDefault: vi.fn() };
    expect(commitOnLeave(e)).toBe(false);
    expect(e.preventDefault).not.toHaveBeenCalled();
  });

  it('commits a held action at once when the tab goes, asks first, and never writes it twice', async () => {
    vi.useFakeTimers();
    const write = vi.fn(async () => 'ok');
    windowed(write);
    const e = { preventDefault: vi.fn() };
    expect(commitOnLeave(e)).toBe(true);
    expect(e.preventDefault).toHaveBeenCalled();
    expect(write).toHaveBeenCalledTimes(1);
    // still on its way: a second leave asks again, writing nothing more
    expect(commitOnLeave({ preventDefault: vi.fn() })).toBe(true);
    vi.advanceTimersByTime(WINDOW);
    await vi.runAllTimersAsync();
    expect(write).toHaveBeenCalledTimes(1);
    expect(unsettled()).toBe(0);
  });

  it('Undo inside the window writes nothing and puts back what the page showed', async () => {
    vi.useFakeTimers();
    const write = vi.fn(async () => 'ok'), undoHeld = vi.fn(), undoWritten = vi.fn(async () => {});
    const d = windowed(write, { undoHeld, undoWritten });
    await d.undo!();
    expect(undoHeld).toHaveBeenCalled();
    expect(unsettled()).toBe(0);
    expect(commitOnLeave({ preventDefault: vi.fn() })).toBe(false);
    vi.advanceTimersByTime(WINDOW);
    expect(write).not.toHaveBeenCalled();
    expect(undoWritten).not.toHaveBeenCalled();
  });

  it('Undo after a leave committed it takes the written action back', async () => {
    vi.useFakeTimers();
    const undoWritten = vi.fn(async () => {});
    const d = windowed(async () => 'op-1', { undoWritten });
    commitOnLeave({ preventDefault: vi.fn() });
    await d.undo!();
    expect(undoWritten).toHaveBeenCalledWith('op-1');
  });

  it('cold test 12 C14: a tab closed with no beforeunload still writes a held action, as a request the browser finishes after the page', async () => {
    vi.useFakeTimers();
    const seen: boolean[] = [];
    const write = vi.fn(async () => { seen.push(leaving.now); return 'ok'; });
    windowed(write);
    commitOnHide();
    expect(write).toHaveBeenCalledTimes(1);
    expect(seen, 'sent while leaving: a keepalive request').toEqual([true]);
    await vi.runAllTimersAsync();
    expect(leaving.now, 'a person who stays sends plain requests again').toBe(false);
    commitOnHide(); // nothing held: nothing written
    expect(write).toHaveBeenCalledTimes(1);
  });

  it('cold test 12 C14: a write sent while leaving is keepalive, and every request carries the body it was built from', async () => {
    const f = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('{}'));
    try {
      const r = new SentRequest('http://x.local/api/block/preview/discard', { method: 'POST', body: '{"refs":["a"]}' });
      expect(r.sentBody).toBe('{"refs":["a"]}');
      leaving.now = true;
      await dashboardFetch(r);
      expect(f).toHaveBeenLastCalledWith(r, { keepalive: true });
      leaving.now = false;
      await dashboardFetch(r);
      expect(f).toHaveBeenLastCalledWith(r);
    } finally { f.mockRestore(); leaving.now = false; }
  });
});
