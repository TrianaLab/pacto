import { describe, it, expect, beforeEach, vi } from 'vitest';
import { cached, setSnapshot, resetCore, ask, soft } from './core.ts';
import { readTeams } from './api/fleet.ts';
import { api } from '../../lib/api.ts';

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

describe('ask and soft (frontend-11)', () => {
  beforeEach(() => { resetCore(); vi.restoreAllMocks(); });

  it('fetches identical requests once per snapshot, whatever page asks', async () => {
    const f = vi.spyOn(api, 'fleetClusters').mockResolvedValue({ clusters: [] } as never);
    setSnapshot('s1');
    await Promise.all([ask('fleetClusters'), ask('fleetClusters')]);
    await ask('fleetClusters');
    expect(f).toHaveBeenCalledTimes(1);
    setSnapshot('s2');
    await ask('fleetClusters');
    expect(f).toHaveBeenCalledTimes(2);
  });

  it('keys by the arguments', async () => {
    const f = vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({} as never);
    await ask('deliveryEnvironments', { service: 'a' });
    await ask('deliveryEnvironments', { service: 'b' });
    await ask('deliveryEnvironments', { service: 'a' });
    expect(f).toHaveBeenCalledTimes(2);
  });

  it('a failed read reads null and is asked again on the next call, never remembered as unknown', async () => {
    const f = vi.spyOn(api, 'fleetClusters').mockRejectedValueOnce(new Error('down')).mockResolvedValue({ clusters: [] } as never);
    expect(await soft(ask('fleetClusters'))).toBeNull();
    expect(await soft(ask('fleetClusters'))).toEqual({ clusters: [] });
    expect(f).toHaveBeenCalledTimes(2);
  });

  it('readTeams is null when the owners cannot be read, then retries', async () => {
    const f = vi.spyOn(api, 'fleetEntities').mockRejectedValueOnce(new Error('down')).mockResolvedValue({ entities: [{ key: 'team:a', kind: 'owner', label: 'a', services: 1 }] } as never);
    expect(await readTeams()).toBeNull();
    expect(await readTeams()).toEqual(['a']);
    expect(f).toHaveBeenCalledTimes(2);
  });
});
