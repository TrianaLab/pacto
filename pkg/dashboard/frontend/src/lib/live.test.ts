// Calm live updates (#600 Decision 12, cold test 1 C8): applied at once unless the reader is
// editing a field inside a live region; then held and applied by itself once they leave it.
// Announced at most once every 30 seconds.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { live, observe, applyUpdates, editing, typingIn, resetLive } from './live.svelte';

beforeEach(() => {
  resetLive();
  document.body.innerHTML = '<section data-live><button id="in">in</button><input id="field"><div id="ce" contenteditable="true"><b id="ceb">x</b></div></section><button id="out">out</button><input id="outfield">';
});
afterEach(() => { document.body.innerHTML = ''; vi.useRealTimers(); });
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

  it('lands it while the reader only points at or focuses a button in a live region (C8: nothing waits for no reason)', () => {
    observe('s1', 'a', false, 0);
    focus('in');
    const t = live.tick;
    observe('s2', 'b', false, 1000);
    expect(live.tick).toBe(t + 1);
    expect(live.pending).toBe(0);
  });

  it('holds it while the reader edits a field in a live region, and never moves focus', () => {
    observe('s1', 'a', false, 0);
    focus('field');
    expect(editing()).toBe(true);
    const t = live.tick;
    observe('s2', 'b', false, 1000);
    observe('s3', 'c', false, 2000);
    expect(live.tick).toBe(t);
    expect(live.pending).toBe(2);
    expect(document.activeElement?.id).toBe('field');
    applyUpdates();
    expect(live.tick).toBe(t + 1);
    expect(live.pending).toBe(0);
  });

  it('a field outside every live region holds nothing', () => {
    observe('s1', 'a', false, 0);
    focus('outfield');
    const t = live.tick;
    observe('s2', 'b', false, 1000);
    expect(live.tick).toBe(t + 1);
  });

  it('lands what waits by itself once the reader leaves the field', async () => {
    vi.useFakeTimers();
    observe('s1', 'a', false, 0);
    focus('field');
    observe('s2', 'b', false, 1000);
    const t = live.tick;
    expect(live.pending).toBe(1);
    focus('out');
    await vi.runAllTimersAsync();
    expect(live.pending).toBe(0);
    expect(live.tick).toBe(t + 1);
  });

  it('a poll with no new snapshot shows nothing, and lets views re-ask only when the reader is not editing', () => {
    observe('s1', 'a', false, 0);
    focus('field');
    const t = live.tick;
    observe('s1', 'a', false, 1000);
    expect(live.tick).toBe(t);
    expect(live.pending).toBe(0);
    focus('out');
    observe('s1', 'a', false, 2000);
    expect(live.tick).toBe(t + 1);
  });

  it('applies what waits when they ask', () => {
    observe('s1', 'a', false, 0);
    focus('field');
    observe('s2', 'b', false, 1000);
    expect(live.pending).toBe(1);
    observe('s2', 'b', true, 2000);
    expect(live.pending).toBe(0);
  });

  it('announces at most one summary every 30 seconds, in plain words', () => {
    observe('s1', 'a', false, 0);
    focus('field');
    observe('s2', 'b', false, 1000);
    const first = live.announced;
    expect(first).toBe('New data is available. It shows when you leave the field, or press Refresh.');
    observe('s3', 'c', false, 5000);
    expect(live.announced).toBe(first);
    focus('out');
    observe('s4', 'd', false, 32_000);
    expect(live.announced).toBe('The page shows the latest data.');
  });

  it('typingIn knows every field that takes typed text', () => {
    expect(typingIn(document.getElementById('field'))).toBe(true);
    expect(typingIn(document.getElementById('ceb'))).toBe(true);
    expect(typingIn(document.getElementById('in'))).toBe(false);
    expect(typingIn(null)).toBe(false);
    const sel = document.createElement('select'), ta = document.createElement('textarea');
    expect(typingIn(sel) && typingIn(ta)).toBe(true);
  });
});

// R10-18 (RC60): the live region speaks from the page's read state: never "the latest data" while the page reads or shows
// an error
describe('the live region follows the read state (R10-18)', () => {
  afterEach(() => { live.page = 'ok'; resetLive(); });
  it.each([['ok', /latest data/], ['error', /could not read/], ['busy', /^$/], ['none', /^$/]] as const)('%s', (page, said) => {
    resetLive(); live.announced = '';
    observe('s1', '2026-12-24T00:00:00Z', true, 1_000_000);
    live.page = page;
    observe('s2', '2026-12-24T00:01:00Z', true, 2_000_000);
    expect(live.announced).toMatch(said);
  });
});
