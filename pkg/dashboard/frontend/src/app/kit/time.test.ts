import { describe, it, expect } from 'vitest';
import { localStamp, localClock, isoStamp, dateOnly } from './kit.ts';

// U39 (RC34): one time formatter; a UTC time of day reads on the reader's clock, and an export states its zone
describe('the one time formatter', () => {
  const at = new Date('2026-11-23T12:00:00Z');
  const local = (iso: string) => localStamp(iso).slice(11);
  it('reads a UTC time of day on the reader clock, the way localStamp writes a time', () => {
    expect(localClock('Backs up every day at 02:00 UTC.', at)).toBe(`Backs up every day at ${local('2026-11-23T02:00:00Z')}.`);
    expect(localClock('no time here', at)).toBe('no time here');
  });
  it('writes an export time with its offset, and a date one way', () => {
    const s = isoStamp('2026-11-23T02:00:00Z');
    expect(s).toMatch(/^2026-11-2[23]T\d\d:00:00[+-]\d\d:\d\d$/);
    expect(new Date(s).toISOString()).toBe('2026-11-23T02:00:00.000Z');
    expect(dateOnly('2026-11-23T12:00:00Z')).toBe(localStamp('2026-11-23T12:00:00Z').slice(0, 10));
  });
});
