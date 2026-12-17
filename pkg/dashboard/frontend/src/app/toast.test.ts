// A toast with an action stays until it is dismissed or what it is about changes (cold test 6, C13); a plain one times out.
import { describe, it, expect, vi } from 'vitest';
import { ui, toast, toastLive } from './ui.svelte.ts';

describe('toast', () => {
  it('keeps an action toast past any timer, while what it is about holds', () => {
    vi.useFakeTimers();
    let holds = true;
    toast('Connected', { ms: 100, act: ['Undo connect', () => {}], about: () => holds });
    vi.advanceTimersByTime(60_000);
    expect(ui.toast).toBe('Connected');
    expect(toastLive()).toBe(true);
    holds = false;
    expect(toastLive()).toBe(false);
    toast('Saved', 100);
    vi.advanceTimersByTime(200);
    expect(ui.toast).toBe('');
    vi.useRealTimers();
  });
});
