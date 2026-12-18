// The commit store (cold test 9 B5): a submitted action with Undo is held by a store that outlives the page, and leaving
// the tab commits it, the browser asking first, so a restore or an approval is never dropped in silence.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { windowed, commitOnLeave, unsettled, WINDOW } from './acting.ts';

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
});
