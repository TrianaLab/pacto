// R7-16 (RC37), the property over every found-item kind: one verb and one home, and no page offers to bring in a found
// offering or template under another verb (Declare, Accept, Save it as a golden path) or approves a pending cluster
// anywhere but Add a cluster; a copy confirms once (kit/copy.detector.test.ts)
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { FOUND_VERB, foundHome, type FoundKind } from './found.ts';

const APP = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(n) && !/\.test\.ts$/.test(n) ? [p] : []; });
const all = files(APP).map((f) => [relative(APP, f).split('\\').join('/'), readFileSync(f, 'utf8')] as const);

it.each(Object.keys(FOUND_VERB) as FoundKind[])('%s has one verb and one home', (k) => {
  expect(FOUND_VERB[k]).toMatch(/^[A-Z]/);
  expect(foundHome(k, 'x y')).toMatch(/^#\//);
  expect(foundHome(k, 'x y')).toContain('x%20y');
});
it('no page brings in a found offering or template under another verb', () => {
  // kit/words.ts lists the retired words themselves
  const other = all.filter(([f]) => f !== 'kit/words.ts').filter(([, s]) => />(Save it as a golden path|Accept as golden path|Review and accept)</.test(s) || /'Offer it in Build'/.test(s)).map(([f]) => f);
  expect(other).toEqual([]);
});
it('a pending cluster is approved only on Add a cluster (its lifecycle drawn there) and the cluster page', () => {
  const sites = all.filter(([, s]) => /<MemberActs\b/.test(s)).map(([f]) => f).sort();
  // ViewCluster still draws it until the ax lane links it to Add a cluster (R7-16)
  expect(sites.filter((f) => f !== 'views/entity/ViewCluster.svelte')).toEqual(['views/ops/ViewAddCluster.svelte']);
});

// R8-20 (RC37): what Found lists is never counted again in the Bring in line, and the line says where each was found
import { bringInRest } from './found.ts';
it('bringInRest counts only what Found does not list, with its origin', () => {
  const found = [{ id: 'redis' }, { id: 'postgres-legacy' }];
  const inferred = [{ n: 'redis', xrd: false }, { n: 'postgres-legacy', xrd: false }, { n: 's3-bucket', xrd: true }, { n: 'objectstore', xrd: true }, { n: 'memcached', xrd: false }];
  const r = bringInRest(found, inferred);
  expect(r.rows.map((o) => o.n)).toEqual(['s3-bucket', 'objectstore', 'memcached']);
  expect(r.said).toBe('3 other offerings Pacto found (2 XRDs, kinds a producer such as Crossplane defines, and 1 found running) are brought in from The catalog');
  expect(bringInRest(found, inferred.slice(0, 2)).said).toBe('');
});

// R9-24 (RC37): one status per found offering, and a proposed one is never counted as still to bring in
it('a found offering has one status wherever it is listed, and a proposed one leaves Bring in', async () => {
  const { foundSaid, PROPOSED } = await import('./found.ts');
  const waits = new Map([['s3-bucket', 'waits for team platform to review it']]);
  expect(foundSaid({ n: 's3-bucket', xrd: true }, waits)).toBe(`${PROPOSED}: it waits for team platform to review it`);
  expect(foundSaid({ n: 'gcs', xrd: true, producer: 'crossplane-5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11' })).toBe('an XRD, a kind a producer such as Crossplane defines, not offered yet');
  expect(foundSaid({ n: 'redis', xrd: false })).toBe('found running, not offered yet');
  expect(bringInRest([], [{ n: 's3-bucket', xrd: true }, { n: 'gcs', xrd: true }], waits).rows.map((o) => o.n)).toEqual(['gcs']);
});
