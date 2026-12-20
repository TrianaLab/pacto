import { describe, it, expect } from 'vitest';
import { cronWords } from './cron.ts';

describe('cronWords', () => {
  it('says a backup schedule in words, in UTC, and keeps one it cannot word as it is', () => {
    expect(cronWords('0 2 * * *')).toBe('every day at 02:00 UTC');
    expect(cronWords('30 23 * * 0')).toBe('every Sunday at 23:30 UTC');
    expect(cronWords('15 * * * *')).toBe('every hour at minute 15');
    expect(cronWords('0 3 1 * *')).toBe('0 3 1 * *');
    expect(cronWords('')).toBe('');
  });
});
