import { describe, it, expect, beforeEach, vi } from 'vitest';
import { cached, setSnapshot, resetCore } from './core.ts';

describe('the snapshot-keyed cache', () => {
  beforeEach(resetCore);

  it('asks once per key within a snapshot', async () => {
    const ask = vi.fn(async () => 1);
    setSnapshot('s1');
    await cached('k', ask);
    await cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(1);
  });

  it('empties when the snapshot changes, and only then', async () => {
    const ask = vi.fn(async () => 1);
    expect(setSnapshot('s1')).toBe(false); // the first snapshot is no change
    await cached('k', ask);
    expect(setSnapshot('s1')).toBe(false);
    await cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(1);
    expect(setSnapshot('s2')).toBe(true);
    await cached('k', ask);
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it('forgets a failed ask so the next read retries it', async () => {
    const ask = vi.fn().mockRejectedValueOnce(new Error('down')).mockResolvedValueOnce(2);
    await expect(cached('k', ask)).rejects.toThrow('down');
    await expect(cached('k', ask)).resolves.toBe(2);
  });
});
