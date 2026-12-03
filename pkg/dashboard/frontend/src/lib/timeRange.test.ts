import { describe, it, expect } from 'vitest';
import { timeBounds, customRange, isoMinute } from './timeRange';

const now = Date.parse('2026-11-27T12:00:00Z');

describe('timeRange', () => {
  it('reads presets, all and a bad value as the default', () => {
    expect(timeBounds('1h', now)).toEqual({ from: now - 3_600_000, to: undefined, custom: false, preset: '1h' });
    expect(timeBounds('all', now)).toEqual({ from: undefined, to: undefined, custom: false, preset: 'all' });
    expect(timeBounds('nonsense', now).preset).toBe('24h');
    expect(timeBounds(undefined, now, '7d').preset).toBe('7d');
  });
  it('round-trips a custom range, open sides included, and refuses a reversed one', () => {
    const from = Date.parse('2026-11-20T08:30:00Z');
    const to = Date.parse('2026-11-21T09:00:00Z');
    expect(customRange(from, to)).toBe('2026-11-20T08:30Z..2026-11-21T09:00Z');
    expect(timeBounds(customRange(from, to), now)).toEqual({ from, to, custom: true });
    expect(timeBounds(customRange(from), now)).toEqual({ from, to: undefined, custom: true });
    expect(timeBounds(customRange(to, from), now).custom).toBe(false);
    expect(timeBounds('..', now).custom).toBe(false);
    expect(timeBounds('x..y', now).custom).toBe(false);
    expect(isoMinute(from)).toBe('2026-11-20T08:30Z');
  });
});
