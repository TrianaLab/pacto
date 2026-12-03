import { describe, it, expect } from 'vitest';
import { findingGroups, matchSentence, coverageWords, severityState } from './targetPage.ts';
import { stageHeadline, flowOf, serviceKeyOf } from './stagePage.ts';
import { namespaceRollup, clusterState, findCluster } from './clusterPage.ts';
import { complianceState } from './status.ts';

describe('target page words', () => {
  it('maps severities to states and groups worst first', () => {
    expect(['error', 'warning', 'info', ''].map(severityState)).toEqual(['err', 'warn', 'ok', 'unknown']);
    expect(findingGroups([{ code: 'W', severity: 'warning' }, { code: 'E', severity: 'error' }, {}]).map((g) => g.code)).toEqual(['E', 'W', 'UNCODED']);
  });
  it('names coverage and never says a digest matches beside a digest finding', () => {
    expect(coverageWords({ evaluated: 1, required: 1 })).toBe('1 of 1 check evaluated');
    expect(coverageWords(null)).toBe('No conformance check applies');
    expect(matchSentence('ambiguous', '', [])).toContain('cannot say which one is running');
    expect(matchSentence('exact', '', [])).toContain('names no revision');
    expect(matchSentence('inferred', '1.0', [{ code: 'IMAGE_DIGEST_MISMATCH' }])).toContain('differs');
  });
});

describe('Stage page words', () => {
  const base = { held: 0, targets: [], complete: true, version: '1.0' };
  it('lets the worst placed target decide, unknown never ok', () => {
    expect(stageHeadline({ ...base, frozen: true, frozenReason: 'incident' }).text).toContain('Frozen: incident');
    expect(stageHeadline({ ...base, held: 2 }).state).toBe('warn');
    expect(stageHeadline(base).state).toBe('unknown');
    expect(stageHeadline({ ...base, targets: [{ key: 'a', status: 'Warning' }] }).state).toBe('warn');
    expect(stageHeadline({ ...base, targets: [{ key: 'a', status: 'Compliant', stale: true }] }).state).toBe('unknown');
    expect(stageHeadline({ ...base, complete: false, targets: [{ key: 'a', status: 'Compliant' }] }).state).toBe('unknown');
    expect(stageHeadline({ ...base, targets: [{ key: 'a', status: 'NonCompliant' }, { key: 'b', status: 'Invalid' }] }).text).toBe('Not compliant on a and 1 more.');
  });
  it('reads the flow from the promotion edges and escapes service keys', () => {
    expect(flowOf([{ from: 'n/a', to: 'n/b' }, { from: 'n/b', to: 'n/c' }], 'n/b')).toEqual({ from: ['n/a'], to: ['n/c'] });
    expect(flowOf(null, 'x')).toEqual({ from: [], to: [] });
    expect(serviceKeyOf('', 'a/b')).toBe('a%2Fb');
    expect(serviceKeyOf('reg%x', 'svc')).toBe('reg%25x/svc');
  });
});

describe('cluster page model', () => {
  it('resolves by uid then name, and states unknown for a cluster it cannot judge', () => {
    expect(findCluster([{ id: 'u', name: 'n' }], 'n')?.id).toBe('u');
    expect(findCluster(null, 'n')).toBeUndefined();
    expect(clusterState(undefined)).toBe('unknown');
    expect(clusterState({ id: 'u', status: 'partial' } as never)).toBe('warn');
    expect(clusterState({ id: 'u', status: 'available', access: 'no-access' } as never)).toBe('unknown');
    expect(complianceState('NotEvaluated')).toBe('unknown');
  });
  it('rolls namespaces worst first', () => {
    expect(namespaceRollup([{ scope: 'a', status: 'Compliant' }, { status: 'NonCompliant' }, { scope: 'a', stale: true }]).map((r) => [r.namespace, r.state]))
      .toEqual([['(no namespace)', 'err'], ['a', 'unknown']]);
  });
});
