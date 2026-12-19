// A toast with an action stays until it is dismissed or what it is about changes (cold test 6, C13); a plain one times out.
import { describe, it, expect, vi } from 'vitest';
import { ui, toast, toastLive, nav } from './ui.svelte.ts';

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
  it('scopes an action toast to the page it was said on (cold test 11 m3)', () => {
    location.hash = '#/build/service/x?env=test'; nav.hash = location.hash;
    toast('Connected', { act: ['Undo connect', () => {}] });
    expect(toastLive()).toBe(true);
    location.hash = '#/delivery'; nav.hash = location.hash;
    expect(toastLive(), 'it never follows the person to another page').toBe(false);
    toast('Proposed', 5000);
    expect(toastLive(), 'a plain toast is not scoped').toBe(true);
    location.hash = '';
  });
});
