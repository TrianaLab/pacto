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

// R4-08 / R4-33 (RC37): the Clusters tab lists every cluster once, found ones too, each with its source and one home, and
// its count is the rows it lists
import { clusterRows } from './sources.ts';
it('lists the hub, every member and every found cluster once, and counts what it lists', () => {
  const CL = { hub: { name: 'hub' }, clusters: [{ uid: 'u1', name: 'ap-dev', state: 'pending' }, { uid: 'u2', name: 'gone', state: 'removed' }], candidates: [
    { name: 'staging-west', source: 'argocd', match: 'unmatched' }, { name: 'ap-dev', source: 'capi', match: 'unmatched' }] } as never;
  const rows = clusterRows(CL, (n) => `#/clusters/${n}`)!;
  expect(rows.map((r) => `${r.kind}:${r.name}:${r.source}`)).toEqual(['hub:hub:the hub', 'member:ap-dev:cluster join', 'found:staging-west:argocd']);
  expect(new Set(rows.map((r) => r.name)).size).toBe(rows.length);
  expect(rows.find((r) => r.kind === 'found')!.home).toMatch(/^#\/sources\/add-cluster/);
  expect(rows.filter((r) => r.kind !== 'found').every((r) => r.home.startsWith('#/clusters/'))).toBe(true);
  expect(clusterRows(null as never, String)).toBeNull();
});
