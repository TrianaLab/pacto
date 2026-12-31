import { describe, it, expect, beforeEach, vi } from 'vitest';
import { cached, setSnapshot, resetCore, ask, soft, forgetMoved, onRelanded } from './core.ts';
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

// a read a move found on its way answers what was true before the move: once it lands it leaves the cache and the move is
// replayed, so a host that moves no more (a promoter waiting for a person) never leaves the page on the older answer
describe('a read on its way at a move', () => {
  beforeEach(resetCore);

  it('leaves the cache once it lands and replays the move once, and the replay marks nothing stale', async () => {
    const replays = vi.fn(() => forgetMoved(true));
    onRelanded(replays);
    let land!: (v: number) => void;
    const first = cached('k', () => new Promise<number>((ok) => { land = ok; }));
    forgetMoved(); // the move: the read is kept while it is answered
    expect(cached('k', async () => 2)).toBe(first);
    land(1); await first; await Promise.resolve();
    expect(replays).toHaveBeenCalledTimes(1);
    expect(await cached('k', async () => 2)).toBe(2); // asked again after the move
    // a read on its way at the replay itself is not replayed again
    let land2!: (v: number) => void;
    const second = cached('j', () => new Promise<number>((ok) => { land2 = ok; }));
    forgetMoved(true);
    land2(3); await second; await Promise.resolve();
    expect(replays).toHaveBeenCalledTimes(1);
    onRelanded(() => {});
  });
});

