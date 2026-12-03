import { describe, it, expect, beforeEach, vi } from 'vitest';

const api = vi.hoisted(() => ({ statsRecords: vi.fn() }));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { recentRuns } from './entity.ts';
import { resetCore } from '../core.ts';

const rec = (id: string, verdict: string, at: string) => ({ record: { id, kind: 'ci-plan', service: 'orders', version: '1.0.0', newRevision: '1.2.0', recordedAt: at, gate: { verdict }, consumers: { blocking: 1, compatible: 2, unclassified: 0 } } });

describe('recentRuns (D-72)', () => {
  beforeEach(() => { api.statsRecords.mockReset(); resetCore(); });
  it('reads the service gate records per verdict, newest first, five at most', async () => {
    api.statsRecords.mockImplementation(async (q: { metric: string; service: string }) => ({ items: q.metric === 'clear' ? [rec('a', 'clear', '2026-12-01T00:00:00Z'), rec('b', 'clear', '2026-11-01T00:00:00Z')] : q.metric === 'blocked' ? [rec('c', 'blocked', '2026-12-02T00:00:00Z')] : [] }));
    const r = await recentRuns('orders');
    expect(api.statsRecords).toHaveBeenCalledWith({ metric: 'blocked', service: 'orders', limit: 5 });
    expect(r?.map((x) => [x.id, x.verdict, x.consumers])).toEqual([['c', 'blocked', 3], ['a', 'clear', 3], ['b', 'clear', 3]]);
  });
  it('is unknown, never empty, when a read fails', async () => {
    api.statsRecords.mockRejectedValue(new Error('no stats'));
    expect(await recentRuns('orders')).toBeNull();
  });
});
