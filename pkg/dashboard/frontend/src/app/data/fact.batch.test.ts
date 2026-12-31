// One refused key never makes the figures it was batched with unknown (CI round 8: todo.own.* takes no team scope, so
// Home's whole team batch answered 422 and alice read as view-only with every To do part unknown).
import { describe, it, expect, vi, afterEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { forget } from './core.ts';
import { factNow } from './fact.svelte.ts';

afterEach(() => { vi.restoreAllMocks(); forget(); });

describe('fact batches', () => {
  it('asks a refused batch again key by key, so only the refused key is unknown', async () => {
    const spy = vi.spyOn(api, 'facts').mockImplementation(async ({ keys }) => {
      if (String(keys).split(',').includes('bad')) throw new Error('422 this fact takes no team scope');
      return { facts: [{ key: String(keys), total: 3, known: true, rows: [], unit: 'x', scope: {}, asOf: '' }] } as never;
    });
    const [good, bad] = await Promise.all([factNow('good', { team: 'team:a' }), factNow('bad', { team: 'team:a' })]);
    expect(good.state === 'known' && good.total).toBe(3);
    expect(bad.state).toBe('unknown');
    expect(spy.mock.calls.map(([q]) => q.keys)).toEqual(['good,bad', 'good', 'bad']);
  });
});
