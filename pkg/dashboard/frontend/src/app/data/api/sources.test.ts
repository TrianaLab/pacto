// W35 (RC37): what Pacto found is listed once, each with one home and one verb.
import { it, expect } from 'vitest';
import { foundOf } from './sources.ts';

it('lists every found cluster and offering once, each with exactly one home and one verb, and no member as found', () => {
  const CL = { hub: { name: 'hub' }, clusters: [{ uid: 'u1', name: 'ap-dev', state: 'pending' }], candidates: [
    { name: 'staging-west', source: 'argocd', match: 'unmatched' }, { name: 'staging-west', source: 'flux', match: 'unmatched' },
    { name: 'ap-dev', source: 'capi', match: 'unmatched' }, { name: 'eu', source: 'argocd', match: 'matched' }] } as never;
  const f = foundOf(CL, [{ n: 'redis', src: 'hub', prov: 'inferred' }, { n: 'redis', prov: 'inferred' }, { n: 'pg', prov: 'declared' }]);
  expect(f.map((x) => `${x.kind}:${x.name}:${x.verb}`)).toEqual(['cluster:staging-west:Join', 'offering:redis:Accept']);
  for (const x of f) expect(x.home).toMatch(/^#\//);
  expect(new Set(f.map((x) => `${x.kind}:${x.name}`)).size).toBe(f.length);
});
