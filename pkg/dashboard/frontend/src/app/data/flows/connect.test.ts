// R9-07 (RC05): the Connect predicate is the server's claimsSame (pkg/block/source.go), over every cluster x namespace pair
import { describe, it, expect } from 'vitest';
import { claimsOf, overlapOf, freeScope, takenIn, claimsSame, unplacedSaid } from './connect.ts';

const blocks = [
  { name: 'argo-prod', values: { type: 'argocd', cluster: 'eu-prod', namespace: '*' } },
  { name: 'flux-billing', values: { type: 'flux', cluster: 'us-west', namespace: 'billing-core' } },
  { name: 'registry', values: { type: 'oci', ref: 'ghcr.io/x' } },
];
const C = claimsOf(blocks);
const clusters = ['hub', 'eu-prod', 'us-west'], nss = ['*', 'billing-core', 'shop'];

describe('connect overlap (R9-07)', () => {
  it('reads only applier sources', () => expect(C.map((c) => c.n)).toEqual(['argo-prod', 'flux-billing']));
  it('agrees with the server rule on every cluster and namespace', () => {
    for (const cl of clusters) for (const ns of nss) {
      const want = C.find((c) => c.cluster === cl && (c.ns === ns || c.ns === '*' || ns === '*'));
      expect(overlapOf('argocd', cl, ns, C)?.n ?? null, `${cl}/${ns}`).toBe(want?.n ?? null);
      if (want) expect(claimsSame(want, cl, ns)).toBe(true);
    }
  });
  it('a namespace of a cluster another applier holds one namespace of stays free', () => {
    expect(overlapOf('argocd', 'us-west', 'shop', C)).toBeNull();
    expect(overlapOf('argocd', 'us-west', '*', C)?.n).toBe('flux-billing');
  });
  it('the default scope is free, and the source being edited never overlaps itself', () => {
    expect(freeScope('argocd', clusters, nss, { ns: '*' }, C)).toEqual({ cluster: 'hub', ns: '*' });
    expect(freeScope('argocd', ['us-west'], nss, { ns: '*' }, C)).toEqual({ cluster: 'us-west', ns: 'shop' });
    expect(overlapOf('argocd', 'eu-prod', 'shop', C, 'argo-prod')).toBeNull();
    expect(takenIn('argocd', 'us-west', nss, C)).toEqual(['*', 'billing-core']);
  });
  it('a kind that is no applier never overlaps', () => expect(overlapOf('oci', 'eu-prod', '*', C)).toBeNull());
  it('an applier whose cluster Pacto cannot read is said as not counted, beside the scope (round 9 decision)', () => {
    const c = [{ n: 'argo-loose', kind: 'argocd', cluster: '', ns: '*' }, { n: 'argo-prod', kind: 'argocd', cluster: 'eu-prod', ns: '*' }];
    expect(overlapOf('flux', 'eu-west', '*', c), 'no cluster, no overlap').toBeNull();
    expect(unplacedSaid(c, [{ n: 'argocd', clusters: [] }, { n: 'flux', clusters: ['hub'] }])).toBe('argo-loose: cluster unknown, not counted as overlapping; argocd: cluster unknown, not counted as overlapping');
    expect(unplacedSaid(c, [], 'argo-loose'), 'the source being edited is not said').toBe('');
  });
});
