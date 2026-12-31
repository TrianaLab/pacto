// R9-07: the applier sources Connect reads; whether one overlaps is the server's rule (pkg/block CheckSource)
import { describe, it, expect } from 'vitest';
import { claimsOf, unplacedSaid } from './connect.ts';

const blocks = [
  { name: 'argo-prod', values: { type: 'argocd', cluster: 'eu-prod', namespace: '*' } },
  { name: 'flux-billing', values: { type: 'flux', cluster: 'us-west', namespace: 'billing-core' } },
  { name: 'registry', values: { type: 'oci', ref: 'ghcr.io/x' } },
];
const C = claimsOf(blocks);

describe('connect appliers (R9-07)', () => {
  it('reads only applier sources', () => expect(C.map((c) => c.n)).toEqual(['argo-prod', 'flux-billing']));
  it('says the appliers Pacto cannot place', () => {
    const c = claimsOf([{ name: 'argo-loose', values: { type: 'argocd', namespace: '*' } }]);
    expect(unplacedSaid(c, [{ n: 'argocd', clusters: [] }, { n: 'flux', clusters: ['hub'] }])).toBe('argo-loose: cluster unknown, not counted as overlapping; argocd: cluster unknown, not counted as overlapping');
    expect(unplacedSaid(c, [], 'argo-loose'), 'the source being edited is not said').toBe('');
  });
});
