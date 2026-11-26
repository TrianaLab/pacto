// The page store reads the lens and the time window from the URL, so every figure on
// a page follows one value.
import { describe, it, expect, afterEach } from 'vitest';
import { pageFilters } from './pageFilters.svelte';

const go = (h: string) => { location.hash = h; window.dispatchEvent(new HashChangeEvent('hashchange')); };
afterEach(() => go(''));

describe('page filters', () => {
  it('reads the lens and the window from the hash query', () => {
    go('#/metrics?window=7d&lens=observed');
    expect(pageFilters.window).toBe('7d');
    expect(pageFilters.lens).toBe('observed');
  });
  it('falls back to Both for an absent or unknown lens, and no window', () => {
    go('#/fleet?lens=sideways');
    expect(pageFilters.lens).toBe('both');
    go('#/fleet');
    expect(pageFilters.lens).toBe('both');
    expect(pageFilters.window).toBe('');
  });
});
