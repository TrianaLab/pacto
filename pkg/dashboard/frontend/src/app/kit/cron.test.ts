import { describe, it, expect, vi, afterEach } from 'vitest';
import { cronWords } from './cron.ts';

describe('cronWords', () => {
  afterEach(() => vi.restoreAllMocks());
  it('says a backup schedule in words, in UTC, and keeps one it cannot word as it is', () => {
    vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(0); // a reader on UTC
    expect(cronWords('0 2 * * *')).toBe('every day at 02:00 UTC');
    expect(cronWords('30 23 * * 0')).toBe('every Sunday at 23:30 UTC');
    expect(cronWords('15 * * * *')).toBe('every hour at minute 15');
    expect(cronWords('0 3 1 * *')).toBe('0 3 1 * *');
    expect(cronWords('')).toBe('');
  });
});

// cold test 16 C7: the schedule reads on the reader's clock, as its runs do, with UTC beside it, and a weekly one names
// the reader's day; the builder's form says it by the same rule
describe('cronWords on the reader\'s clock', () => {
  afterEach(() => vi.restoreAllMocks());
  it('says the local time and day with UTC beside them', async () => {
    vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(-60); // Europe/Madrid in winter
    expect(cronWords('0 2 * * *')).toBe('every day at 03:00 your time (02:00 UTC)');
    expect(cronWords('30 23 * * 0')).toBe('every Monday at 00:30 your time (23:30 UTC)');
    const { cronWords: formWords } = await import('./SchemaForm.svelte');
    expect(formWords('30 23 * * 0')).toBe('Every Monday at 00:30 your time (23:30 UTC)');
  });
});
