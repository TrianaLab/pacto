// Calm live updates (#600 Decision 12): held while the reader touches a live region,
// applied when not, announced at most once every 30 seconds.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { live, observe, applyUpdates, later, touching, resetLive, openedAs } from './live.svelte';

beforeEach(() => {
  resetLive();
  document.body.innerHTML = '<section data-live><button id="in">in</button></section><button id="out">out</button>';
});
afterEach(() => { document.body.innerHTML = ''; });
const focus = (id: string) => (document.getElementById(id) as HTMLElement).focus();

describe('live updates', () => {
  it('lands a changed snapshot in place when the reader is elsewhere', () => {
    observe('s1', '2026-11-26T09:40:00Z', false, 0);
    const t = live.tick;
    focus('out');
    observe('s2', '2026-11-26T09:41:00Z', false, 1000);
    expect(live.tick).toBe(t + 1);
    expect(live.pending).toBe(0);
    expect(live.asOf).toBe('2026-11-26T09:41:00Z');
  });

  it('holds it while focus is inside a live region, and never moves focus', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    expect(touching()).toBe(true);
    const t = live.tick;
    observe('s2', 'b', false, 1000);
    observe('s3', 'c', false, 2000);
    expect(live.tick).toBe(t);
    expect(live.pending).toBe(2);
    expect(document.activeElement?.id).toBe('in');
    applyUpdates();
    expect(live.tick).toBe(t + 1);
    expect(live.pending).toBe(0);
  });

  it('a poll with no new snapshot shows no bar, and lets views re-ask only when untouched', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    const t = live.tick;
    observe('s1', 'a', false, 1000);
    expect(live.tick).toBe(t);
    expect(live.pending).toBe(0);
    focus('out');
    observe('s1', 'a', false, 2000);
    expect(live.tick).toBe(t + 1);
  });

  it('applies what waits once the reader leaves, or when they ask', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    observe('s2', 'b', false, 1000);
    expect(live.pending).toBe(1);
    observe('s2', 'b', true, 2000);
    expect(live.pending).toBe(0);
  });

  it('Later hides the bar until the next change', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    observe('s2', 'b', false, 1000);
    later();
    expect(live.later).toBe(true);
    observe('s3', 'c', false, 2000);
    expect(live.later).toBe(false);
    expect(live.pending).toBe(2);
  });

  it('announces at most one summary every 30 seconds', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    observe('s2', 'b', false, 1000);
    const first = live.announced;
    expect(first).toMatch(/1 update is waiting/);
    observe('s3', 'c', false, 5000);
    expect(live.announced).toBe(first);
    observe('s4', 'd', false, 32_000);
    expect(live.announced).toMatch(/3 updates are waiting/);
  });
});

describe('changed since you opened it', () => {
  it('marks a card only once its data moves away from what the reader first saw', () => {
    const changed = openedAs();
    expect(changed('a', 'v1')).toBe(false);
    expect(changed('a', 'v1')).toBe(false);
    expect(changed('b', 'w1')).toBe(false);
    expect(changed('a', 'v2')).toBe(true);
    // Back to what the reader first saw, the card reads as unchanged again.
    expect(changed('a', 'v1')).toBe(false);
    expect(changed('a', 'v3')).toBe(true);
    // A new page instance starts from what it shows now.
    expect(openedAs()('a', 'v2')).toBe(false);
  });
});
