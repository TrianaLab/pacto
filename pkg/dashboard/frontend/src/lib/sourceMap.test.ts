import { describe, it, expect } from 'vitest';
import { roleGroups, clusterCoverage, worstStatus, toneOf, parseFocus } from './sourceMap.ts';

const src = (id: string, kind: string, status: string, extra: Record<string, unknown> = {}) =>
  ({ id, kind, status, revisionCount: 0, targetCount: 0, ...extra }) as never;

describe('the Data sources diagram model', () => {
  it('groups kinds by role with every instance, and draws no empty role', () => {
    const g = roleGroups([
      src('eu', 'kubernetes', 'available', { lastSuccessfulSync: '2026-11-20T09:00:00Z' }),
      src('us', 'kubernetes', 'partial', { lastSuccessfulSync: '2026-11-20T10:00:00Z' }),
      src('tempo', 'traces', 'available'),
      src('odd', 'something-new', 'stale'),
    ]);
    expect(g.map((r) => r.key)).toEqual(['clusters', 'observability', 'other']);
    const k8s = g[0].nodes[0];
    expect(k8s).toMatchObject({ kind: 'kubernetes', status: 'partial', lastRead: '2026-11-20T10:00:00Z' });
    expect(k8s.instances).toHaveLength(2);
    expect(k8s.counts).toEqual([{ status: 'partial', n: 1 }, { status: 'available', n: 1 }]);
    expect(g[1].nodes[0].lastRead).toBeNull();
  });

  it('takes the worst status, unknown for none, and never reads unknown as fine', () => {
    expect(worstStatus(['available', 'unavailable', 'partial'])).toBe('unavailable');
    expect(worstStatus([])).toBe('unknown');
    expect(toneOf('available')).toBe('ok');
    expect(toneOf('stale')).toBe('warn');
    expect(toneOf('unavailable')).toBe('err');
    expect(toneOf(undefined)).toBe('unknown');
  });

  it('says per role what Pacto sees in a cluster, none where no source describes it', () => {
    const c = { id: 'u1', name: 'eu', status: 'available', targets: 3 } as never;
    const s = [src('eu', 'kubernetes', 'available', { cluster: { id: 'u1' } }), src('mesh', 'mesh', 'partial', { cluster: { id: 'u1' } }), src('far', 'mesh', 'available', { cluster: { id: 'u2' } })];
    const cov = clusterCoverage(c, s);
    expect(cov.find((r) => r.role === 'clusters')?.status).toBe('available');
    expect(cov.find((r) => r.role === 'observability')?.status).toBe('partial');
    expect(cov.find((r) => r.role === 'evidence')?.status).toBe('none');
    // A cluster the reader cannot read is unknown in every role.
    expect(clusterCoverage({ ...(c as object), access: 'no-access' } as never, s).every((r) => r.status === 'unknown')).toBe(true);
  });

  it('reads the zoom focus from the URL', () => {
    expect(parseFocus('kind:traces')).toEqual({ kind: 'traces' });
    expect(parseFocus('cluster:u1')).toEqual({ cluster: 'u1' });
    expect(parseFocus('')).toBeNull();
  });
});
