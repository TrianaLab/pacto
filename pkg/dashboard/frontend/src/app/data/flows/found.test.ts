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
// W5 P2 (#706 C2): a member's lifecycle is drawn on Build > The platform only: a pending one where it joins (Add a cluster),
// a joined one on the Clusters part; the cluster page links there
it('a member cluster is approved or removed only on the platform: Add a cluster and the Clusters part', () => {
  const sites = all.filter(([, s]) => /<MemberActs\b/.test(s)).map(([f]) => f).sort();
  expect(sites).toEqual(['views/ops/SrcHub.svelte', 'views/ops/ViewAddCluster.svelte']);
});

// R9-24 (RC37): one status per found offering, and a proposed one is never counted as still to bring in
it('a found offering has one status wherever it is listed, and a proposed one leaves Bring in', async () => {
  const { foundSaid, PROPOSED } = await import('./found.ts');
  const waits = new Map([['s3-bucket', 'waits for team platform to review it']]);
  expect(foundSaid({ n: 's3-bucket', xrd: true }, waits)).toBe(`${PROPOSED}: it waits for team platform to review it`);
  expect(foundSaid({ n: 'gcs', xrd: true, producer: 'crossplane-5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11' })).toBe('defined by Crossplane in your clusters, not offered yet');
  expect(foundSaid({ n: 'redis', xrd: false })).toBe('found running, not offered yet');
  // the proposed one leaves Bring in on the server: pkg/facts TestOfferingsFoundLeavesOutProposed
});
