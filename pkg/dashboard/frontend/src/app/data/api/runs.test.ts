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

import { obsUrlOf } from './entity.ts';
describe('obsUrlOf (D-76)', () => {
  const rev = (items: { category?: string; evidence?: string }[]) => ({ readiness: { checks: { items } } }) as never;
  it('links the contract observability claim, never another category or a non-URL', () => {
    expect(obsUrlOf(rev([{ category: 'incident-response', evidence: 'https://runbooks.example/a' }, { category: 'observability', evidence: 'https://grafana.example/d/a' }]))).toBe('https://grafana.example/d/a');
    expect(obsUrlOf(rev([{ category: 'observability', evidence: 'see the wiki' }]))).toBe('');
    expect(obsUrlOf({} as never)).toBe('');
  });
  it('else reads a metadata entry named observability, never another key', () => {
    const meta = (items: { key: string; value: string }[]) => ({ metadata: { items } }) as never;
    expect(obsUrlOf(meta([{ key: 'acme.io/tier', value: 'https://x.example' }, { key: 'acme.io/observability', value: 'https://grafana.example/d/b' }]))).toBe('https://grafana.example/d/b');
    expect(obsUrlOf(meta([{ key: 'acme.io/observability-team', value: 'https://x.example' }]))).toBe('');
  });
});
