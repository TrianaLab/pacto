// R8-01 (RC12): the Data sources and Clusters figures come from one selector each, which returns the rows it heads. The
// tab chip, the heading, the list, the Kubernetes card and the banner read the same numbers; a pending member is never
// joined; a silent source is always named; a data source is an instance, never a kind.
import { it, expect } from 'vitest';
import { sourcesDown, clusterRows, joinedClusterNames } from './sources.ts';
import { srcTally } from './frame.svelte.ts';
import type { SrcKind } from './api/ops.ts';

const CL = (members: number, pending: number, found: number) => ({
  hub: { name: 'hub' },
  clusters: [...Array.from({ length: members }, (_, i) => ({ uid: `m${i}`, name: `m${i}`, state: 'approved' })), ...Array.from({ length: pending }, (_, i) => ({ uid: `p${i}`, name: `p${i}`, state: 'pending' })), { uid: 'gone', name: 'gone', state: 'removed' }],
  candidates: Array.from({ length: found }, (_, i) => ({ name: `f${i}`, source: 'argocd', match: 'unmatched' })),
}) as never;

// the Clusters page lists clusterRows whole and draws its held figures from them (SrcHub: clusters.listed and its parts)
it('lists every cluster once, the hub, each member and each found one, a pending member marked', () => {
  for (const [m, p, f] of [[3, 1, 2], [0, 0, 0], [100, 2, 1], [1, 0, 3]]) {
    const rows = clusterRows(CL(m, p, f), (n) => `#/clusters/${n}`)!;
    expect(rows.map((r) => r.kind)).toEqual(['hub', ...Array(m + p).fill('member'), ...Array(f).fill('found')]);
    expect(rows.filter((r) => r.pending === true).map((r) => r.name)).toHaveLength(p);
    expect(new Set(rows.map((r) => r.name)).size, 'each once').toBe(rows.length);
  }
  expect(clusterRows(null as never, String)).toBeNull();
});

// how many sources Pacto reads and how many answered are served (sources.fleet, sources.connected); the read names the
// silent ones and what they read, and Home says the sentence over the served counts
it('names every silent source and what it reads', () => {
  const K: SrcKind[] = [
    { id: 'k8s', t: 'Kubernetes cluster', g: 'workloads', I: [{ n: 'kubernetes:a', ep: '', scope: [], st: 'ok' }, { n: 'mesh:a', ep: '', scope: [], st: 'unknown' }] },
    { id: 'oci', t: 'Registry', g: 'contracts', I: [{ n: 'oci:r', ep: '', scope: [], st: 'ok' }] },
  ];
  const F = sourcesDown(K);
  expect(F).toEqual({ down: ['a'], affects: ['workloads'] });
  expect(srcTally({ total: 4, down: F.down.length, affects: F.affects, names: F.down })).toBe('1 of 4 data sources did not answer (a), so Pacto may miss workloads');
});

it('reads a cluster\'s service marks and joined names from one rule', () => {
  expect(joinedClusterNames({ hub: { name: 'hub' }, clusters: [{ uid: 'u', name: 'a', state: 'approved' }, { uid: 'v', state: 'pending' }, { uid: 'w', name: 'hub', state: 'approved' }] })).toEqual(['hub', 'a']);
  expect(joinedClusterNames(null)).toBeNull();
});
