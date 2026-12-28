import { describe, it, expect } from 'vitest';
import { zoneName } from '../../lib/format.ts';
import { cronWords } from './cron.ts';

describe('cronWords', () => {
  it('says a backup schedule in words on the reader clock, the weekday moving past midnight, and keeps one it cannot word as it is', () => {
    const now = new Date('2026-11-23T12:00:00Z');
    const at = (h: number, m: number, dow: number) => new Date(Date.UTC(2026, 10, 22 + dow, h, m));
    const hm = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
    const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
    expect(cronWords('0 2 * * *', now)).toBe(`every day at ${hm(at(2, 0, 0))} ${zoneName()}`);
    const s = at(23, 30, 0);
    expect(cronWords('30 23 * * 0', now)).toBe(`every ${DAYS[s.getDay()]} at ${hm(s)} ${zoneName()}`);
    expect(cronWords('15 * * * *', now)).toBe('every hour at minute 15');
    expect(cronWords('0 3 1 2 *', now)).toBe('0 3 1 2 *');
    expect(cronWords('', now)).toBe('');
  });
});
