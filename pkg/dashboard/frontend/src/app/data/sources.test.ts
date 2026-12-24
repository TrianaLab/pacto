// R8-01 (RC12): the Data sources and Clusters figures come from one selector each, which returns the rows it heads. The
// tab chip, the heading, the list, the Kubernetes card and the banner read the same numbers; a pending member is never
// joined; a silent source is always named; a data source is an instance, never a kind.
import { it, expect } from 'vitest';
import { sourceFigs, sourcesSaid, clusterFigs, clustersSaid, k8sCard, clusterSearch, clusterServices, joinedClusterNames } from './sources.ts';
import { srcTally } from './frame.svelte.ts';
import type { SrcKind } from './api/ops.ts';

const CL = (members: number, pending: number, found: number) => ({
  hub: { name: 'hub' },
  clusters: [...Array.from({ length: members }, (_, i) => ({ uid: `m${i}`, name: `m${i}`, state: 'approved' })), ...Array.from({ length: pending }, (_, i) => ({ uid: `p${i}`, name: `p${i}`, state: 'pending' })), { uid: 'gone', name: 'gone', state: 'removed' }],
  candidates: Array.from({ length: found }, (_, i) => ({ name: `f${i}`, source: 'argocd', match: 'unmatched' })),
}) as never;

it('counts every cluster once, joined apart from pending and found, on every surface that names the figure', () => {
  for (const [m, p, f] of [[3, 1, 2], [0, 0, 0], [100, 2, 1], [1, 0, 3]]) {
    const F = clusterFigs(CL(m, p, f), (n) => `#/clusters/${n}`)!;
    expect(F.total, 'the chip is the rows the list draws').toBe(F.rows.length);
    expect(F.joined + F.pending + F.found).toBe(F.total);
    expect(F.joined, 'the hub and the approved members').toBe(1 + m);
    expect(F.pending).toBe(p);
    expect(F.members).toBe(m + p);
    expect(clustersSaid(F)).toMatch(new RegExp(`^${F.total} cluster`));
    if (p) expect(clustersSaid(F)).toContain(`${p} pending approval`);
    if (p || f) expect(clustersSaid(F)).toContain(`${F.joined} joined`);
    // the Kubernetes card counts clusters, never the sources that read them, and the same clusters the Clusters tab counts
    // (R9-01: the tab read 6 beside the card's 4); found ones are a named part
    expect(k8sCard(F)!.title).toMatch(new RegExp(`· ${F.total}$`));
    expect(k8sCard(F)!.total, 'the card and the Clusters tab: one fact').toBe(F.total);
    if (f) expect(k8sCard(F)!.word).toContain(`${F.found} found`);
    // a search's rows are a subset, and its total their count
    const S = clusterSearch(F, 'm1')!;
    expect(S.total).toBe(S.rows.length);
    expect(S.total).toBeLessThanOrEqual(F.total);
    expect(clusterSearch(F, '')!.total, 'no search keeps every row').toBe(F.total);
  }
  expect(clusterFigs(null as never, String)).toBeNull();
  expect(clustersSaid(null)).toBe('unknown');
});

it('counts data sources as instances, names every silent one, and Home says the same sentence', () => {
  const K: SrcKind[] = [
    { id: 'k8s', t: 'Kubernetes cluster', g: 'workloads', I: [{ n: 'kubernetes:a', ep: '', scope: [], st: 'ok' }, { n: 'mesh:a', ep: '', scope: [], st: 'unknown' }, { n: 'kubernetes:b', ep: '', scope: [], st: 'partial' }] },
    { id: 'oci', t: 'Registry', g: 'contracts', I: [{ n: 'oci:r', ep: '', scope: [], st: 'ok' }] },
    { id: 'opencost', t: 'OpenCost', g: 'cost', I: [{ n: 'c1', ep: '', scope: [], st: 'none' }], pc: true },
    { id: 'flux', t: 'Flux', g: 'applies', I: [] },
  ];
  const F = sourceFigs(K);
  expect(F.total).toBe(F.rows.length);
  expect(F.total, 'a kind with no instance and a missing per-cluster tool are no source').toBe(4);
  expect(F.connected).toBe(3);
  expect(F.down).toEqual(['a']);
  expect(sourcesSaid(F)).toBe('1 of 4 data sources did not answer (a), so Pacto may miss workloads');
  expect(srcTally({ total: F.total, down: F.down.length, affects: F.affects, names: F.down })).toBe('1 of 4 data sources did not answer (a), so Pacto may miss workloads');
  expect(sourcesSaid(sourceFigs([K[1]]))).toBe('all 1 data source answer');
});

it('reads a cluster\'s service marks and joined names from one rule', () => {
  expect(clusterServices([{ name: 'a', state: 'warn' }, { name: 'b', state: 'err' }, { name: 'c', state: 'ok' }])).toEqual({ err: 1, warn: 1, worst: 'b' });
  expect(joinedClusterNames({ hub: { name: 'hub' }, clusters: [{ uid: 'u', name: 'a', state: 'approved' }, { uid: 'v', state: 'pending' }, { uid: 'w', name: 'hub', state: 'approved' }] })).toEqual(['hub', 'a']);
  expect(joinedClusterNames(null)).toBeNull();
});
