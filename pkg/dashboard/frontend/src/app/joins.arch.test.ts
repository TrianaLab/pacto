// R18-16 (RC101): a member cluster's join, its approval included, has one home (kit/doors.ts clusterJoinHref). Approving
// ap-dev looped: the Data sources card sent the reader to the cluster page, which sent them to Add a cluster, whose fleet
// list linked ap-dev to the page it was on. Every join address is built by clusterJoinHref; only the home itself (Add a
// cluster) writes its own cl= in place.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const HAND = /add-cluster\?cl=|['"`]\/sources\/add-cluster['"`]\s*,\s*\{\s*cl\b|['"`]#\/sources\/add-cluster['"`]\s*,\s*\{\s*cl\b/;
it('every join address is the one home builder', () => {
  const bad = walk(__dirname).map((f) => relative(__dirname, f)).filter((f) => f !== 'kit/doors.ts' && HAND.test(readFileSync(join(__dirname, f), 'utf8')));
  expect(bad, 'build a join address with kit/doors.ts clusterJoinHref').toEqual([]);
});
it('the home never links a pending member to the page it is on', () => {
  const s = readFileSync(join(__dirname, 'views/ops/ViewAddCluster.svelte'), 'utf8');
  expect(s).not.toMatch(/href=\{wq\(pathOf\(\), \{ cl: clName\(c\) \}\)\}/);
  expect(readFileSync(join(__dirname, 'views/ops/SrcHub.svelte'), 'utf8'), 'a pending member opens its join home, never its cluster page first').toMatch(/clusterPending\(c\) \? clusterJoinHref\(f\.slice\(3\)\)/);
});
